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

package datastore

import (
	"bytes"
	"context"
	"io"
	"sync"

	"github.com/cinode/go-core/public/blob"
)

// MemoryAddress is the Address of in-memory storage backends
const MemoryAddress = "memory://"

type memory struct {
	// All known blobs
	bmap map[string][]byte

	// Currently locked blobs (write in progress)
	block map[string]*memoryWriteCloser

	// Mutex to blobs
	rw sync.RWMutex
}

var _ StorageBackend = (*memory)(nil)

// NewMemoryStorageBackend creates a new, empty in-memory storage backend
func NewMemoryStorageBackend() StorageBackend {
	return &memory{
		bmap:  make(map[string][]byte),
		block: make(map[string]*memoryWriteCloser),
	}
}

func (m *memory) Kind() string {
	return "Memory"
}

func (m *memory) Address() string {
	return MemoryAddress
}

func (m *memory) OpenReadStream(ctx context.Context, name *blob.Name) (io.ReadCloser, error) {
	m.rw.RLock()
	defer m.rw.RUnlock()

	b, ok := m.bmap[name.String()]
	if !ok {
		return nil, ErrNotFound
	}

	return io.NopCloser(bytes.NewReader(b)), nil
}

type memoryWriteCloser struct {
	m *memory
	b *bytes.Buffer
	n string

	// finished is set once Close or Cancel was called, methods of a single
	// stream are never called concurrently thus no locking is needed
	finished bool
}

func (w *memoryWriteCloser) Write(b []byte) (int, error) {
	if w.finished {
		return 0, errStreamFinished
	}
	return w.b.Write(b)
}

// release removes the upload lock held by this writer.
//
// The lock is guaranteed to be still owned by this writer: it is only
// removed here and release is called at most once (guarded by the finished
// flag). Must be called with the memory lock held.
func (w *memoryWriteCloser) release() {
	delete(w.m.block, w.n)
}

func (w *memoryWriteCloser) Cancel() {
	if w.finished {
		return
	}
	w.finished = true

	w.m.rw.Lock()
	defer w.m.rw.Unlock()

	w.release()
}

func (w *memoryWriteCloser) Close() error {
	if w.finished {
		return errStreamFinished
	}
	w.finished = true

	w.m.rw.Lock()
	defer w.m.rw.Unlock()

	w.release()
	w.m.bmap[w.n] = w.b.Bytes()
	return nil
}

func (m *memory) OpenWriteStream(ctx context.Context, name *blob.Name) (WriteCloseCanceller, error) {
	m.rw.Lock()
	defer m.rw.Unlock()

	ns := name.String()

	if _, found := m.block[ns]; found {
		return nil, ErrUploadInProgress
	}

	w := &memoryWriteCloser{
		b: bytes.NewBuffer(nil),
		n: ns,
		m: m,
	}
	m.block[ns] = w

	return w, nil
}

func (m *memory) Exists(ctx context.Context, n *blob.Name) (bool, error) {
	m.rw.RLock()
	defer m.rw.RUnlock()

	_, ok := m.bmap[n.String()]
	return ok, nil
}

func (m *memory) Delete(ctx context.Context, n *blob.Name) error {
	m.rw.Lock()
	defer m.rw.Unlock()

	_, ok := m.bmap[n.String()]
	if !ok {
		return ErrNotFound
	}

	delete(m.bmap, n.String())
	return nil
}
