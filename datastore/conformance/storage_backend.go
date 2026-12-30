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

package conformance

import (
	"crypto/sha256"
	"fmt"
	"io"
	"testing"

	"github.com/cinode/go-core/blob"
	"github.com/cinode/go-core/blobtypes"
	"github.com/cinode/go-core/datastore"
	"github.com/cinode/go-core/internal/picotestify/require"
)

// StorageBackendFactory creates a new, empty storage backend for a single test
type StorageBackendFactory func(t *testing.T) datastore.StorageBackend

type sbTest struct {
	fn   func(t *testing.T, st datastore.StorageBackend)
	name string
}

var sbTests = []sbTest{
	{testStorageKind, "Kind"},
	{testStorageOpenFailureNotFound, "OpenFailureNotFound"},
	{testStorageSaveOpenSuccess, "SaveOpenSuccess"},
	{testStorageSaveOpenCancelSuccess, "SaveOpenCancelSuccess"},
	{testStorageDelete, "Delete"},
	{testStorageTooManySimultaneousSaves, "TooManySimultaneousSaves"},
	{testStorageSaveWhileDeleting, "SaveWhileDeleting"},
	{testStorageCancelAfterClose, "CancelAfterCloseIsHarmless"},
}

// RunStorageBackendTests runs the whole storage backend conformance suite,
// each test gets a fresh storage backend created with newStorage.
//
// A storage backend passing this suite can be used with datastore.New and
// the resulting datastore should pass RunDatastoreTests.
func RunStorageBackendTests(t *testing.T, newStorage StorageBackendFactory) {
	t.Helper()
	for _, tc := range sbTests {
		t.Run(tc.name, func(t *testing.T) {
			tc.fn(t, newStorage(t))
		})
	}
}

func sbExists(t *testing.T, st datastore.StorageBackend, name *blob.Name) bool {
	t.Helper()
	exists, err := st.Exists(t.Context(), name)
	require.NoError(t, err)
	return exists
}

func sbRead(t *testing.T, st datastore.StorageBackend, name *blob.Name) []byte {
	t.Helper()
	r, err := st.OpenReadStream(t.Context(), name)
	require.NoError(t, err)

	b, err := io.ReadAll(r)
	require.NoError(t, err)

	require.NoError(t, r.Close())
	return b
}

func testStorageKind(t *testing.T, st datastore.StorageBackend) {
	require.NotEmpty(t, st.Kind())
	require.NotEmpty(t, st.Address())
}

func testStorageOpenFailureNotFound(t *testing.T, st datastore.StorageBackend) {
	r, err := st.OpenReadStream(t.Context(), emptyBlobNameStatic)
	require.ErrorIs(t, err, datastore.ErrNotFound)
	require.Nil(t, r)
}

func testStorageSaveOpenSuccess(t *testing.T, st datastore.StorageBackend) {
	require.False(t, sbExists(t, st, emptyBlobNameStatic))

	w, err := st.OpenWriteStream(t.Context(), emptyBlobNameStatic)
	require.NoError(t, err)

	require.False(t, sbExists(t, st, emptyBlobNameStatic))

	n, err := w.Write([]byte("Hello world!"))
	require.NoError(t, err)
	require.Equal(t, 12, n)

	err = w.Close()
	require.NoError(t, err)

	require.True(t, sbExists(t, st, emptyBlobNameStatic))
	require.Equal(t, []byte("Hello world!"), sbRead(t, st, emptyBlobNameStatic))
}

func testStorageSaveOpenCancelSuccess(t *testing.T, st datastore.StorageBackend) {
	require.False(t, sbExists(t, st, emptyBlobNameStatic))

	w, err := st.OpenWriteStream(t.Context(), emptyBlobNameStatic)
	require.NoError(t, err)

	require.False(t, sbExists(t, st, emptyBlobNameStatic))

	n, err := w.Write([]byte("Hello world!"))
	require.NoError(t, err)
	require.Equal(t, 12, n)

	require.False(t, sbExists(t, st, emptyBlobNameStatic))

	w.Cancel()

	require.False(t, sbExists(t, st, emptyBlobNameStatic))

	r, err := st.OpenReadStream(t.Context(), emptyBlobNameStatic)
	require.ErrorIs(t, err, datastore.ErrNotFound)
	require.Nil(t, r)

	// After cancellation, new upload must be possible
	w, err = st.OpenWriteStream(t.Context(), emptyBlobNameStatic)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	require.True(t, sbExists(t, st, emptyBlobNameStatic))
}

func testStorageDelete(t *testing.T, st datastore.StorageBackend) {
	blobNames := make([]*blob.Name, 0, 3)

	for _, d := range []string{"first", "second", "third"} {
		h := sha256.Sum256([]byte(d))
		bn, err := blob.NameFromHashAndType(h[:], blobtypes.Static)
		require.NoError(t, err)

		blobNames = append(blobNames, bn)

		err = st.Delete(t.Context(), bn)
		require.ErrorIs(t, err, datastore.ErrNotFound)

		w, err := st.OpenWriteStream(t.Context(), bn)
		require.NoError(t, err)

		require.False(t, sbExists(t, st, bn))

		n, err := w.Write([]byte(d))
		require.NoError(t, err)
		require.Equal(t, len(d), n)

		err = w.Close()
		require.NoError(t, err)

		require.True(t, sbExists(t, st, bn))
	}

	const toDelete = 1
	err := st.Delete(t.Context(), blobNames[toDelete])
	require.NoError(t, err)

	err = st.Delete(t.Context(), blobNames[toDelete])
	require.ErrorIs(t, err, datastore.ErrNotFound)

	for i := range blobNames {
		t.Run(fmt.Sprintf("exists test %d", i), func(t *testing.T) {
			require.Equal(t, i != toDelete, sbExists(t, st, blobNames[i]))
		})
	}
}

func testStorageTooManySimultaneousSaves(t *testing.T, st datastore.StorageBackend) {
	// Start the first writer
	w1, err := st.OpenWriteStream(t.Context(), emptyBlobNameStatic)
	require.NoError(t, err)

	// Any attempt to update while the update is in progress should fail now
	w2, err := st.OpenWriteStream(t.Context(), emptyBlobNameStatic)
	require.ErrorIs(t, err, datastore.ErrUploadInProgress)
	require.Nil(t, w2)

	// Finish the original ingestion
	err = w1.Close()
	require.NoError(t, err)

	// We should be able to successfully read the ingested data
	require.Equal(t, []byte{}, sbRead(t, st, emptyBlobNameStatic))
}

func testStorageSaveWhileDeleting(t *testing.T, st datastore.StorageBackend) {
	w, err := st.OpenWriteStream(t.Context(), emptyBlobNameStatic)
	require.NoError(t, err)

	err = w.Close()
	require.NoError(t, err)

	require.True(t, sbExists(t, st, emptyBlobNameStatic))

	w, err = st.OpenWriteStream(t.Context(), emptyBlobNameStatic)
	require.NoError(t, err)

	err = st.Delete(t.Context(), emptyBlobNameStatic)
	require.NoError(t, err)

	require.False(t, sbExists(t, st, emptyBlobNameStatic))

	err = w.Close()
	require.NoError(t, err)

	require.True(t, sbExists(t, st, emptyBlobNameStatic))
}

// Calling Cancel after a successful Close must neither remove the blob nor
// break uploads started later by other writers.
func testStorageCancelAfterClose(t *testing.T, st datastore.StorageBackend) {
	w1, err := st.OpenWriteStream(t.Context(), emptyBlobNameStatic)
	require.NoError(t, err)
	_, err = w1.Write([]byte("data1"))
	require.NoError(t, err)
	require.NoError(t, w1.Close())

	w2, err := st.OpenWriteStream(t.Context(), emptyBlobNameStatic)
	require.NoError(t, err)

	// Late cancel of the first writer
	w1.Cancel()

	require.True(t, sbExists(t, st, emptyBlobNameStatic))
	require.Equal(t, []byte("data1"), sbRead(t, st, emptyBlobNameStatic))

	// Second writer must still hold the upload lock
	w3, err := st.OpenWriteStream(t.Context(), emptyBlobNameStatic)
	require.ErrorIs(t, err, datastore.ErrUploadInProgress)
	require.Nil(t, w3)

	_, err = w2.Write([]byte("data2"))
	require.NoError(t, err)
	require.NoError(t, w2.Close())
	require.Equal(t, []byte("data2"), sbRead(t, st, emptyBlobNameStatic))
}
