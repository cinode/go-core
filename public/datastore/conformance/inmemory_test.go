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

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"

	"github.com/cinode/go-core/public/blob"
	"github.com/cinode/go-core/public/datastore"
	"github.com/cinode/go-core/public/datastore/conformance"
)

func TestInMemoryDatastore(t *testing.T) {
	conformance.RunDatastoreTests(t, func(t *testing.T) *datastore.DS {
		return datastore.InMemory()
	})
}

func TestInMemoryStorageBackend(t *testing.T) {
	conformance.RunStorageBackendTests(t, func(t *testing.T) datastore.StorageBackend {
		return datastore.NewMemoryStorageBackend()
	})
}

func TestDatastoreOverMemoryBackend(t *testing.T) {
	conformance.RunDatastoreTests(t, func(t *testing.T) *datastore.DS {
		return datastore.New(datastore.NewMemoryStorageBackend())
	})
}

// unlockedMemory is a minimal storage backend that never rejects
// simultaneous writes of the same blob, the last committed write wins.
// It ensures the conformance suite accepts backends without upload locks.
type unlockedMemory struct {
	blobs map[string][]byte
	mu    sync.RWMutex
}

type unlockedMemoryWriter struct {
	m        *unlockedMemory
	name     string
	buf      bytes.Buffer
	finished bool
}

func (w *unlockedMemoryWriter) Write(b []byte) (int, error) {
	if w.finished {
		return 0, errors.New("finished")
	}
	return w.buf.Write(b)
}

func (w *unlockedMemoryWriter) Close() error {
	if w.finished {
		return errors.New("finished")
	}
	w.finished = true
	w.m.mu.Lock()
	defer w.m.mu.Unlock()
	w.m.blobs[w.name] = w.buf.Bytes()
	return nil
}

func (w *unlockedMemoryWriter) Cancel() { w.finished = true }

func (m *unlockedMemory) Kind() string    { return "UnlockedMemory" }
func (m *unlockedMemory) Address() string { return "unlocked-memory://" }

func (m *unlockedMemory) OpenReadStream(_ context.Context, name *blob.Name) (io.ReadCloser, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	data, found := m.blobs[name.String()]
	if !found {
		return nil, datastore.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (m *unlockedMemory) OpenWriteStream(_ context.Context, name *blob.Name) (datastore.WriteCloseCanceller, error) {
	return &unlockedMemoryWriter{m: m, name: name.String()}, nil
}

func (m *unlockedMemory) Exists(_ context.Context, name *blob.Name) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, found := m.blobs[name.String()]
	return found, nil
}

func (m *unlockedMemory) Delete(_ context.Context, name *blob.Name) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, found := m.blobs[name.String()]; !found {
		return datastore.ErrNotFound
	}
	delete(m.blobs, name.String())
	return nil
}

func newUnlockedMemory() *unlockedMemory {
	return &unlockedMemory{blobs: map[string][]byte{}}
}

func TestUnlockedStorageBackend(t *testing.T) {
	conformance.RunStorageBackendTests(t, func(t *testing.T) datastore.StorageBackend {
		return newUnlockedMemory()
	})
}

func TestDatastoreOverUnlockedBackend(t *testing.T) {
	conformance.RunDatastoreTests(t, func(t *testing.T) *datastore.DS {
		return datastore.New(newUnlockedMemory())
	})
}
