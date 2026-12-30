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

	"github.com/cinode/go-core/internal/cutl"
	"github.com/cinode/go-core/internal/picotestify/require"
	"github.com/cinode/go-core/public/blob"
	"github.com/cinode/go-core/public/blobtypes"
	"github.com/cinode/go-core/public/datastore"
)

// StorageBackendFactory creates a new, empty storage backend for a single test
type StorageBackendFactory func(t *testing.T) datastore.StorageBackend

type sbTest struct {
	fn   func(t *testing.T, st datastore.StorageBackend)
	name string
}

var sbTests = []sbTest{
	{testStorageKind, "KindAndAddress"},
	{testStorageOpenFailureNotFound, "OpenFailureNotFound"},
	{testStorageSaveOpenSuccess, "SaveOpenSuccess"},
	{testStorageSaveOpenCancelSuccess, "SaveOpenCancelSuccess"},
	{testStorageDelete, "Delete"},
	{testStorageSimultaneousSaves, "SimultaneousSaves"},
	{testStorageSaveWhileDeleting, "SaveWhileDeleting"},
	{testStorageCancelAfterDelete, "CancelAfterDelete"},
	{testStorageDeleteWhileReading, "DeleteWhileReading"},
	{testStorageOverwriteWhileReading, "OverwriteWhileReading"},
	{testStorageSingleCallFinishesStream, "SingleCallFinishesStream"},
	{testStorageCallsAfterFinish, "CallsAfterFinishDoNotChangeOutcome"},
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
	newDS := func(t *testing.T) *datastore.DS { return datastore.New(newStorage(t)) }
	for _, tc := range concurrencyTests {
		t.Run(tc.name, func(t *testing.T) {
			tc.fn(t, newDS)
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
	requireValidAddress(t, st.Address())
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

// requireUploadInProgressOrNil checks the result of a write that may be
// rejected because of another write of the same blob in progress
func requireUploadInProgressOrNil(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		require.ErrorIs(t, err, datastore.ErrUploadInProgress)
	}
}

// Simultaneous writes of the same blob may be rejected with
// ErrUploadInProgress, but at least one of them must succeed
func testStorageSimultaneousSaves(t *testing.T, st datastore.StorageBackend) {
	const data = "simultaneous"
	name := sbName(data)

	w1, err := st.OpenWriteStream(t.Context(), name)
	require.NoError(t, err)
	_, err = w1.Write([]byte(data))
	require.NoError(t, err)

	// Second write while the first one is in progress
	succeeded := 0
	w2, err := st.OpenWriteStream(t.Context(), name)
	requireUploadInProgressOrNil(t, err)
	if err == nil {
		_, err = w2.Write([]byte(data))
		require.NoError(t, err)
		err = w2.Close()
		requireUploadInProgressOrNil(t, err)
		if err == nil {
			succeeded++
		}
	}

	err = w1.Close()
	requireUploadInProgressOrNil(t, err)
	if err == nil {
		succeeded++
	}

	require.NotZero(t, succeeded)
	require.Equal(t, []byte(data), sbRead(t, st, name))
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

func sbName(s string) *blob.Name {
	h := sha256.Sum256([]byte(s))
	return cutl.Must(blob.NameFromHashAndType(h[:], blobtypes.Static))
}

// A write canceled after the blob was deleted must not bring it back
func testStorageCancelAfterDelete(t *testing.T, st datastore.StorageBackend) {
	name := sbName("cancel after delete")
	sbWrite(t, st, name, "old")

	w, err := st.OpenWriteStream(t.Context(), name)
	require.NoError(t, err)
	_, err = w.Write([]byte("new"))
	require.NoError(t, err)

	require.NoError(t, st.Delete(t.Context(), name))
	w.Cancel()

	require.False(t, sbExists(t, st, name))
	r, err := st.OpenReadStream(t.Context(), name)
	require.ErrorIs(t, err, datastore.ErrNotFound)
	require.Nil(t, r)
}

// openHalfRead writes the blob, opens it for reading and reads half of it
func openHalfRead(
	t *testing.T,
	st datastore.StorageBackend,
	name *blob.Name,
	data string,
) (r io.ReadCloser, half []byte) {
	t.Helper()
	sbWrite(t, st, name, data)
	r, err := st.OpenReadStream(t.Context(), name)
	require.NoError(t, err)
	half = make([]byte, len(data)/2)
	_, err = io.ReadFull(r, half)
	require.NoError(t, err)
	return r, half
}

// requireFinishRead finishes an already opened half-read and checks the full content
func requireFinishRead(t *testing.T, r io.ReadCloser, half []byte, data string) {
	t.Helper()
	rest, err := io.ReadAll(r)
	require.NoError(t, err)
	require.NoError(t, r.Close())
	require.Equal(t, data, string(half)+string(rest))
}

// Deleting a blob that is being read succeeds immediately, the reader still
// gets the complete old content
func testStorageDeleteWhileReading(t *testing.T, st datastore.StorageBackend) {
	const data = "content being read while deleted"
	name := sbName(data)
	r, half := openHalfRead(t, st, name, data)

	require.NoError(t, st.Delete(t.Context(), name))
	require.False(t, sbExists(t, st, name))

	// The blob can be written again while the old reader is still open
	sbWrite(t, st, name, "new")
	require.Equal(t, []byte("new"), sbRead(t, st, name))

	requireFinishRead(t, r, half, data)
}

// Overwriting a blob that is being read succeeds immediately, the reader
// still gets the complete old content
func testStorageOverwriteWhileReading(t *testing.T, st datastore.StorageBackend) {
	const data = "content being read while overwritten"
	name := sbName(data)
	r, half := openHalfRead(t, st, name, data)

	sbWrite(t, st, name, "new")
	require.Equal(t, []byte("new"), sbRead(t, st, name))

	requireFinishRead(t, r, half, data)
}

// finishMethods are the two ways of finishing a write stream
var finishMethods = []struct {
	finish func(t *testing.T, w datastore.WriteCloseCanceller)
	name   string
	commit bool
}{
	{func(t *testing.T, w datastore.WriteCloseCanceller) {
		t.Helper()
		require.NoError(t, w.Close())
	}, "Close", true},
	{func(t *testing.T, w datastore.WriteCloseCanceller) {
		t.Helper()
		w.Cancel()
	}, "Cancel", false},
}

func sbWrite(t *testing.T, st datastore.StorageBackend, name *blob.Name, data string) {
	t.Helper()
	w, err := st.OpenWriteStream(t.Context(), name)
	require.NoError(t, err)
	_, err = w.Write([]byte(data))
	require.NoError(t, err)
	require.NoError(t, w.Close())
}

// Contract rule 3: a single Close or Cancel call must be enough to finish
// the stream, including releasing the upload lock.
func testStorageSingleCallFinishesStream(t *testing.T, st datastore.StorageBackend) {
	for _, m := range finishMethods {
		t.Run(m.name, func(t *testing.T) {
			name := sbName("single call " + m.name)

			w, err := st.OpenWriteStream(t.Context(), name)
			require.NoError(t, err)
			_, err = w.Write([]byte("data"))
			require.NoError(t, err)

			m.finish(t, w)
			require.Equal(t, m.commit, sbExists(t, st, name))

			// No other call was made, the stream must not hold the lock anymore
			w2, err := st.OpenWriteStream(t.Context(), name)
			require.NoError(t, err)
			_, err = w2.Write([]byte("data2"))
			require.NoError(t, err)
			require.NoError(t, w2.Close())
			require.Equal(t, []byte("data2"), sbRead(t, st, name))
		})
	}
}

// Contract rule 4: any call after the deciding Close or Cancel must not
// change the outcome nor affect other (newer) streams of the same blob.
// Values returned from such calls are not checked - they are not specified.
func testStorageCallsAfterFinish(t *testing.T, st datastore.StorageBackend) {
	for _, first := range finishMethods {
		for _, second := range finishMethods {
			t.Run(first.name+" then "+second.name, func(t *testing.T) {
				name := sbName("calls after finish " + first.name + second.name)

				// Previous content, must survive a rollback
				sbWrite(t, st, name, "old")

				w1, err := st.OpenWriteStream(t.Context(), name)
				require.NoError(t, err)
				_, err = w1.Write([]byte("new"))
				require.NoError(t, err)
				first.finish(t, w1)

				expected := []byte("old")
				if first.commit {
					expected = []byte("new")
				}
				require.Equal(t, expected, sbRead(t, st, name))

				// A newer stream of the same blob
				w2, err := st.OpenWriteStream(t.Context(), name)
				require.NoError(t, err)
				_, err = w2.Write([]byte("newer"))
				require.NoError(t, err)

				// Late calls on the finished stream, results are ignored on purpose
				_, _ = w1.Write([]byte("garbage"))
				if second.commit {
					_ = w1.Close()
				} else {
					w1.Cancel()
				}

				// The outcome of the first call is unchanged
				require.Equal(t, expected, sbRead(t, st, name))

				// The newer stream can still commit its data
				require.NoError(t, w2.Close())
				require.Equal(t, []byte("newer"), sbRead(t, st, name))
			})
		}
	}
}
