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

// Package datastore defines the public-layer DS and StorageBackend
// interface. DS validates all blobs on top of a pluggable storage
// backend.
//
// The core only ships an in-memory storage backend. Any other storage or
// transport is implemented outside of the core as a StorageBackend (raw,
// non-validating storage plugged in with New). Implementations should pass
// the suites from the conformance package.
package datastore

import (
	"context"
	"io"

	"github.com/cinode/go-core/internal/cutl"
	"github.com/cinode/go-core/public/blob"
	"github.com/cinode/go-core/public/blobtypes"
)

// DS is the public-layer datastore implementation that validates all
// blobs on top of a StorageBackend.
//
// Stored data is split into small chunks called blobs. Each blob has its
// unique name. The name is used to perform cryptographic verification
// of the blob data (e.g. it must match the digest of data for static blobs).
//
// The blob content (in case of blobs other than the static blob) can be updated
// over time. The rule of forward progress is that if there are two or more
// valid datasets for a single blob, performing update of that blob
// with those datasets must be deterministic and always result with a single
// final dataset.
//
// A zero-value DS is invalid; construct one with New or InMemory.
type DS struct {
	s StorageBackend
}

// New creates a validating DS on top of given storage backend.
//
// All data written to the datastore is validated before it is committed to
// the storage backend, all data read from the storage is validated while
// reading. Panics if s is nil.
func New(s StorageBackend) *DS {
	cutl.PanicIf(s == nil, "datastore: nil storage backend")
	return &DS{s: s}
}

// InMemory constructs an in-memory DS.
//
// The content is lost if the datastore is destroyed (either by garbage collection
// or by program termination).
func InMemory() *DS {
	return New(NewMemoryStorageBackend())
}

// Kind returns a short, human-readable name of the datastore kind
// (e.g. "Memory"). It is informational only and never interpreted
// by the core.
func (ds *DS) Kind() string {
	return ds.s.Kind()
}

// Address returns a human-readable identifier of the datastore
// instance in the form <scheme>://<location>. The scheme follows RFC 3986
// (a letter followed by letters, digits, '+', '-' or '.') and tells what
// kind of datastore the address refers to, the format of the location
// (possibly empty) depends on the scheme. The core never interprets the
// address, tools may use it to open the same datastore again.
func (ds *DS) Address() string {
	return ds.s.Address()
}

// Open returns a read stream for given blob name or an error. In case blob
// is not found in datastore, returned error must be of ErrNotFound type.
//
// The blob may be detected to be invalid (not passing the validation),
// in that case, either the Open call or the Read method from the returned
// reader will return blobtypes.ErrValidationFailed error.
//
// If a non-nil error is returned, the reader will be nil. Otherwise it
// is necessary to call Close on the returned reader once done with it.
func (ds *DS) Open(ctx context.Context, name *blob.Name) (io.ReadCloser, error) {
	switch name.Type() {
	case blobtypes.Static:
		return ds.openStatic(ctx, name)
	case blobtypes.DynamicLink:
		dl, closer, err := ds.OpenDynamicLink(ctx, name)
		if err != nil {
			return nil, err
		}
		return struct {
			io.Reader
			io.Closer
		}{
			Reader: dl.GetPublicDataReader(),
			Closer: closer,
		}, nil
	default:
		return nil, blobtypes.ErrUnknownBlobType
	}
}

// Update retrieves an update for given blob. The data is read from given
// reader until it returns either EOF, ending successful save, or any other
// error which will cancel the save - in such case this error will be
// returned from this function. If the data does not pass validation,
// blobtypes.ErrValidationFailed will be returned.
func (ds *DS) Update(ctx context.Context, name *blob.Name, updateStream io.Reader) error {
	switch name.Type() {
	case blobtypes.Static:
		return ds.updateStatic(ctx, name, updateStream)
	case blobtypes.DynamicLink:
		return ds.updateDynamicLink(ctx, name, updateStream)
	default:
		return blobtypes.ErrUnknownBlobType
	}
}

// Exists checks whether blob of given name exists in the datastore.
func (ds *DS) Exists(ctx context.Context, name *blob.Name) (bool, error) {
	return ds.s.Exists(ctx, name)
}

// Delete removes the blob of given name from the datastore.
//
// If the blob does not exist in datastore, ErrNotFound error is returned.
func (ds *DS) Delete(ctx context.Context, name *blob.Name) error {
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
