/*
Copyright © 2026 Bartłomiej Święcki (byo)

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package conformance_test

// Caller side of the write stream contract: the validating datastore is the
// caller of storage backend write streams. Those tests run the datastore
// conformance suite over a storage backend wrapper that fails the test if
// the datastore breaks a rule of the WriteCloseCanceller contract:
//
//   - rule 1: every opened stream is finished with Close or Cancel,
//   - rule 5: methods of a single stream are never called concurrently,
//   - after the deciding Close or Cancel the caller does not Write or Close
//     again (a Cancel after a failed Close is fine, rollback is idempotent).

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/cinode/go-core/internal/cutl"
	"github.com/cinode/go-core/public/blob"
	"github.com/cinode/go-core/public/datastore"
	"github.com/cinode/go-core/public/datastore/conformance"
)

type contractCheckingBackend struct {
	datastore.StorageBackend
	streams []*contractCheckingStream
	mu      sync.Mutex
}

type contractCheckingStream struct {
	datastore.WriteCloseCanceller
	mu       sync.Mutex
	inUse    bool
	finished bool
}

// enter marks the stream as used by a method call, reporting concurrent
// calls, it returns whether the stream was already finished
func (s *contractCheckingStream) enter(method string, finishes, mustNotBeFinished bool) func() {
	s.mu.Lock()
	defer s.mu.Unlock()

	cutl.PanicIf(s.inUse, fmt.Sprintf("rule 5 violated: concurrent call to %s", method))
	cutl.PanicIf(mustNotBeFinished && s.finished, fmt.Sprintf("rule 5 violated: %s called on a finished stream", method))

	s.inUse = true
	s.finished = s.finished || finishes

	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.inUse = false
	}
}

func (s *contractCheckingStream) isFinished() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.finished
}

func (s *contractCheckingStream) Write(b []byte) (int, error) {
	defer s.enter("Write", false, true)()
	return s.WriteCloseCanceller.Write(b)
}

func (s *contractCheckingStream) Close() error {
	defer s.enter("Close", true, true)()
	return s.WriteCloseCanceller.Close()
}

func (s *contractCheckingStream) Cancel() {
	defer s.enter("Cancel", true, false)()
	s.WriteCloseCanceller.Cancel()
}

func (b *contractCheckingBackend) OpenWriteStream(
	ctx context.Context,
	name *blob.Name,
) (datastore.WriteCloseCanceller, error) {
	w, err := b.StorageBackend.OpenWriteStream(ctx, name)
	if err != nil {
		return nil, err
	}
	s := &contractCheckingStream{WriteCloseCanceller: w}
	b.mu.Lock()
	b.streams = append(b.streams, s)
	b.mu.Unlock()
	return s, nil
}

func newContractCheckingBackend(t *testing.T, st datastore.StorageBackend) *contractCheckingBackend {
	b := &contractCheckingBackend{StorageBackend: st}
	t.Cleanup(func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		for _, s := range b.streams {
			cutl.PanicIf(!s.isFinished(), "rule 1 violated: write stream was never finished")
		}
	})
	return b
}

func TestDatastoreFollowsWriteStreamContract(t *testing.T) {
	conformance.RunDatastoreTests(t, func(t *testing.T) *datastore.DS {
		return datastore.New(newContractCheckingBackend(t, datastore.NewMemoryStorageBackend()))
	})
	conformance.RunDatastoreTests(t, func(t *testing.T) *datastore.DS {
		return datastore.New(newContractCheckingBackend(t, newUnlockedMemory()))
	})
}
