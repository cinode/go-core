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

import "errors"

var (
	// ErrNotFound will be used when blob with given name was not found in datastore
	ErrNotFound = errors.New("not found")

	// ErrUploadInProgress may be returned when another write of the same blob
	// is already in progress. Rejecting such writes is a tolerated
	// simplification of storage backends, at least one of simultaneous
	// writes must succeed, see StorageBackend.OpenWriteStream.
	ErrUploadInProgress = errors.New("another write of the same blob is already in progress")

	// errStreamFinished is returned by the in-memory storage backend when a write
	// stream is used after it was already finished with Close or Cancel. It is
	// intentionally not exported: values returned from such calls are not a part
	// of the WriteCloseCanceller contract.
	errStreamFinished = errors.New("operation on a finished stream")
)
