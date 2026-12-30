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

	"github.com/cinode/go-core/public/blob"
)

// WriteCloseCanceller is a write stream of a storage backend.
//
// The stream is finished either with Close, which commits the written data,
// or with Cancel, which discards it. The first of those calls is the deciding
// one. The following rules apply to a single stream instance:
//
//  1. The caller must always finish the stream by calling either Close
//     (commit) or Cancel (rollback).
//  2. Close returning nil guarantees the complete data is committed:
//     subsequent reads see it until the blob is written again or deleted.
//     An error returned from Close finishes the stream, the caller must
//     treat it as a failure. The outcome is however unknown: the data may
//     not be committed or may be fully committed (e.g. a remote storage
//     committed the data but the confirmation was lost). The result must
//     never be inconsistent - either the previous content (or no blob) or
//     the complete new content is visible, nothing in between.
//  3. The implementation must work correctly if exactly one call to either
//     Close or Cancel is made - it must not rely on any further call (e.g.
//     Cancel after a failed Close) to release resources such as the upload
//     lock or temporary data.
//  4. Any call made after the deciding Close or Cancel (including Write)
//     must not change the outcome decided by the first call, nor affect any
//     other stream (e.g. a newer write of the same blob). Values returned
//     from such calls are not specified and callers must not rely on them.
//  5. Methods of a single stream are never called concurrently.
//
// The rules only concern a single stream, other methods of the storage
// backend may be called concurrently with the stream methods.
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

	// Address returns a human-readable identifier of the storage
	// instance in the form <scheme>://<location>. The scheme follows RFC 3986
	// (a letter followed by letters, digits, '+', '-' or '.') and tells what
	// kind of storage the address refers to, the format of the location
	// (possibly empty) depends on the scheme. The core never interprets the
	// address, tools may use it to open the same storage again.
	Address() string

	// OpenReadStream opens blob data for reading, must return ErrNotFound
	// if blob does not exist
	OpenReadStream(ctx context.Context, name *blob.Name) (io.ReadCloser, error)

	// OpenWriteStream starts writing new blob data.
	//
	// Multiple writes of the same blob may happen simultaneously. To keep the
	// implementation simple, a backend may reject a write while another write
	// of the same blob is in progress by returning ErrUploadInProgress (from
	// OpenWriteStream or Close). That is a tolerated simplification, not the
	// target behavior: at least one of simultaneous writes of a blob must
	// succeed, and the blob content must always be the complete data of one
	// of the committed writes. Future versions of the contract may require
	// all simultaneous writes of valid blobs to succeed.
	OpenWriteStream(ctx context.Context, name *blob.Name) (WriteCloseCanceller, error)

	// Exists checks whether the blob exists (partially written blobs do not exist)
	Exists(ctx context.Context, name *blob.Name) (bool, error)

	// Delete removes the blob, must return ErrNotFound if blob does not exist
	Delete(ctx context.Context, name *blob.Name) error
}
