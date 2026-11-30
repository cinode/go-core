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
)

// WriteCloseCanceller is a write stream of a storage backend.
//
// Data written becomes visible only after a successful Close call.
// Cancel discards the data. Implementations must tolerate Cancel being called
// after a failed Close call.
type WriteCloseCanceller interface {
	io.WriteCloser
	Cancel()
}

// StorageBackend is a raw, non-validating blob storage medium.
//
// It does not interpret the data in any way, all validation is done by the
// datastore created with New. That way storage implementations do not need
// to know anything about blob formats and cryptography.
type StorageBackend interface {
	// Kind returns a short, human-readable name of the storage kind
	// (e.g. "Memory"). It is informational only and never interpreted
	// by the core.
	Kind() string

	// Address returns an opaque, human-readable identifier of the storage
	// instance. It is informational only and never interpreted by the core.
	Address() string

	// OpenReadStream opens blob data for reading, must return ErrNotFound
	// if blob does not exist
	OpenReadStream(ctx context.Context, name *blob.Name) (io.ReadCloser, error)

	// OpenWriteStream starts writing new blob data. At most one write stream
	// may be opened for a given blob at a time, ErrUploadInProgress must be
	// returned otherwise (the name is kept for compatibility, it means
	// "another write in progress").
	OpenWriteStream(ctx context.Context, name *blob.Name) (WriteCloseCanceller, error)

	// Exists checks whether the blob exists (partially written blobs do not exist)
	Exists(ctx context.Context, name *blob.Name) (bool, error)

	// Delete removes the blob, must return ErrNotFound if blob does not exist
	Delete(ctx context.Context, name *blob.Name) error
}
