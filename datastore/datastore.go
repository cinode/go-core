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
	"context"
	"io"

	"github.com/cinode/go-core/blob"
	"github.com/cinode/go-core/blobtypes"
)

type datastore struct {
	s StorageBackend
}

var _ DS = (*datastore)(nil)

// New creates a validating datastore on top of given storage backend.
//
// All data written to the datastore is validated before it is committed to
// the storage backend, all data read from the storage is validated while
// reading.
func New(s StorageBackend) DS {
	return &datastore{s: s}
}

// InMemory constructs an in-memory datastore
//
// The content is lost if the datastore is destroyed (either by garbage collection
// or by program termination)
func InMemory() DS {
	return New(NewMemoryStorageBackend())
}

func (ds *datastore) Kind() string {
	return ds.s.Kind()
}

func (ds *datastore) Address() string {
	return ds.s.Address()
}

func (ds *datastore) Open(ctx context.Context, name *blob.Name) (io.ReadCloser, error) {
	switch name.Type() {
	case blobtypes.Static:
		return ds.openStatic(ctx, name)
	case blobtypes.DynamicLink:
		return ds.openDynamicLink(ctx, name)
	default:
		return nil, blobtypes.ErrUnknownBlobType
	}
}

func (ds *datastore) Update(ctx context.Context, name *blob.Name, updateStream io.Reader) error {
	switch name.Type() {
	case blobtypes.Static:
		return ds.updateStatic(ctx, name, updateStream)
	case blobtypes.DynamicLink:
		return ds.updateDynamicLink(ctx, name, updateStream)
	default:
		return blobtypes.ErrUnknownBlobType
	}
}

func (ds *datastore) Exists(ctx context.Context, name *blob.Name) (bool, error) {
	return ds.s.Exists(ctx, name)
}

func (ds *datastore) Delete(ctx context.Context, name *blob.Name) error {
	return ds.s.Delete(ctx, name)
}

// writeTx wraps write stream ensuring it is either committed or canceled,
// but never both
type writeTx struct {
	w         WriteCloseCanceller
	committed bool
}

func (t *writeTx) commit() error {
	err := t.w.Close()
	if err == nil {
		t.committed = true
	}
	return err
}

func (t *writeTx) rollback() {
	if !t.committed {
		t.w.Cancel()
	}
}
