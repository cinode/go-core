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

// Package conformance contains test suites that every datastore and storage
// backend implementation must pass, including implementations living
// outside of the core. The in-memory implementation is tested with the same
// suites.
//
// The package only depends on the standard library testing package.
package conformance

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"sync"
	"testing"

	"github.com/cinode/go-core/internal/cutl"
	"github.com/cinode/go-core/internal/picotestify/require"
	"github.com/cinode/go-core/public/blob"
	"github.com/cinode/go-core/public/blobtypes"
	"github.com/cinode/go-core/public/blobtypes/dynamicblobpublic"
	"github.com/cinode/go-core/public/datastore"
	"github.com/cinode/go-core/testvectors"
)

var (
	emptyBlobNameStatic      = mustName(sha256.New().Sum(nil), blobtypes.Static)
	emptyBlobNameDynamicBlob = mustName(sha256.New().Sum(nil), blobtypes.DynamicBlob)

	emptyBlobNamesOfAllTypes = []*blob.Name{
		emptyBlobNameStatic,
		emptyBlobNameDynamicBlob,
	}
)

func mustName(h []byte, t blob.Type) *blob.Name {
	return cutl.Must(blob.NameFromHashAndType(h, t))
}

// DatastoreFactory creates a new, empty datastore for a single test
type DatastoreFactory func(t *testing.T) *datastore.DS

type dsTest struct {
	fn   func(t *testing.T, ds *datastore.DS)
	name string
}

var dsTests = []dsTest{
	{testOpenNonExisting, "OpenNonExisting"},
	{testOpenInvalidBlobType, "OpenInvalidBlobType"},
	{testBlobValidationFailed, "BlobValidationFailed"},
	{testSaveSuccessful, "SaveSuccessful"},
	{testErrorWhileUpdating, "ErrorWhileUpdating"},
	{testErrorWhileOverwriting, "ErrorWhileOverwriting"},
	{testDeleteNonExisting, "DeleteNonExisting"},
	{testDeleteExisting, "DeleteExisting"},
	{testKind, "Kind"},
	{testAddress, "Address"},
	{testSimultaneousReads, "SimultaneousReads"},
	{testSimultaneousUpdates, "SimultaneousUpdates"},
	{testDynamicBlobPropagation, "DynamicBlobPropagation"},
	{testDynamicBlobRejectsInvalidUpdate, "DynamicBlobRejectsInvalidUpdate"},
}

// RunDatastoreTests runs the whole datastore conformance suite, each test
// gets a fresh datastore instance created with newDS.
func RunDatastoreTests(t *testing.T, newDS DatastoreFactory) {
	t.Helper()
	for _, tc := range dsTests {
		t.Run(tc.name, func(t *testing.T) {
			tc.fn(t, newDS(t))
		})
	}
	for _, tc := range concurrencyTests {
		t.Run(tc.name, func(t *testing.T) {
			tc.fn(t, newDS)
		})
	}
}

func update(t *testing.T, ds *datastore.DS, b testvectors.DatastoreBlob) {
	t.Helper()
	err := ds.Update(t.Context(), b.Name, bytes.NewReader(b.Data))
	require.NoError(t, err)
}

// readBlob reads the whole content of a blob, safe to use from any goroutine
func readBlob(ctx context.Context, ds *datastore.DS, name *blob.Name) ([]byte, error) {
	r, err := ds.Open(ctx, name)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(r)
	return data, errors.Join(err, r.Close())
}

func readAll(t *testing.T, ds *datastore.DS, name *blob.Name) []byte {
	t.Helper()
	data, err := readBlob(t.Context(), ds, name)
	require.NoError(t, err)
	return data
}

func exists(t *testing.T, ds *datastore.DS, name *blob.Name) bool {
	t.Helper()
	exists, err := ds.Exists(t.Context(), name)
	require.NoError(t, err)
	return exists
}

func testOpenNonExisting(t *testing.T, ds *datastore.DS) {
	for _, name := range emptyBlobNamesOfAllTypes {
		t.Run(blobtypes.ToName(name.Type()), func(t *testing.T) {
			r, err := ds.Open(t.Context(), name)
			require.ErrorIs(t, err, datastore.ErrNotFound)
			require.Nil(t, r)
		})
	}
}

func testOpenInvalidBlobType(t *testing.T, ds *datastore.DS) {
	bn := mustName(sha256.New().Sum(nil), blob.NewType(0xFF))

	r, err := ds.Open(t.Context(), bn)
	require.ErrorIs(t, err, blobtypes.ErrUnknownBlobType)
	require.Nil(t, r)

	err = ds.Update(t.Context(), bn, bytes.NewBuffer(nil))
	require.ErrorIs(t, err, blobtypes.ErrUnknownBlobType)
}

func testBlobValidationFailed(t *testing.T, ds *datastore.DS) {
	for _, name := range emptyBlobNamesOfAllTypes {
		t.Run(blobtypes.ToName(name.Type()), func(t *testing.T) {
			err := ds.Update(t.Context(), name, bytes.NewReader([]byte("test")))
			require.ErrorIs(t, err, blobtypes.ErrValidationFailed)
			require.False(t, exists(t, ds, name))
		})
	}
}

func testSaveSuccessful(t *testing.T, ds *datastore.DS) {
	for _, b := range testvectors.DatastoreBlobs {
		t.Run(b.Name.String(), func(t *testing.T) {
			require.False(t, exists(t, ds, b.Name))

			update(t, ds, b)
			require.True(t, exists(t, ds, b.Name))

			// Overwrite with the same data must be fine
			update(t, ds, b)
			require.True(t, exists(t, ds, b.Name))

			// Overwrite with wrong data must fail
			err := ds.Update(t.Context(), b.Name, bytes.NewReader(append([]byte{0x00}, b.Data...)))
			require.ErrorIs(t, err, blobtypes.ErrValidationFailed)
			require.True(t, exists(t, ds, b.Name))

			// Data read back must be the same as written,
			// failed overwrite must not affect it
			require.Equal(t, b.Data, readAll(t, ds, b.Name))
		})
	}
}

// failingReader returns the first half of the data, then fails
// with the error returned from onFail
type failingReader struct {
	onFail func() error
	data   []byte
}

func newFailingReader(data []byte, onFail func() error) *failingReader {
	return &failingReader{data: data[:len(data)/2], onFail: onFail}
}

func (f *failingReader) Read(b []byte) (int, error) {
	if len(f.data) == 0 {
		return 0, f.onFail()
	}
	n := copy(b, f.data)
	f.data = f.data[n:]
	return n, nil
}

func testErrorWhileUpdating(t *testing.T, ds *datastore.DS) {
	for _, b := range testvectors.DatastoreBlobs {
		t.Run(b.Name.String(), func(t *testing.T) {
			errRet := errors.New("test error")
			err := ds.Update(t.Context(), b.Name, newFailingReader(b.Data, func() error { return errRet }))
			require.ErrorIs(t, err, errRet)
			require.False(t, exists(t, ds, b.Name))
		})
	}
}

func testErrorWhileOverwriting(t *testing.T, ds *datastore.DS) {
	for _, b := range testvectors.DatastoreBlobs {
		t.Run(b.Name.String(), func(t *testing.T) {
			update(t, ds, b)

			errRet := errors.New("cancel")

			// Old data must still be there while the update is in progress,
			// the check result is verified once Update returns
			var existsDuringUpdate bool
			var existsErr error
			err := ds.Update(t.Context(), b.Name, newFailingReader(b.Data, func() error {
				existsDuringUpdate, existsErr = ds.Exists(t.Context(), b.Name)
				return errRet
			}))
			require.ErrorIs(t, err, errRet)
			require.NoError(t, existsErr)
			require.True(t, existsDuringUpdate)
			require.True(t, exists(t, ds, b.Name))
			require.Equal(t, b.Data, readAll(t, ds, b.Name))
		})
	}
}

func testDeleteNonExisting(t *testing.T, ds *datastore.DS) {
	b := testvectors.DatastoreBlobs[0]
	update(t, ds, b)

	err := ds.Delete(t.Context(), testvectors.DatastoreBlobs[1].Name)
	require.ErrorIs(t, err, datastore.ErrNotFound)

	require.True(t, exists(t, ds, b.Name))
}

func testDeleteExisting(t *testing.T, ds *datastore.DS) {
	b := testvectors.DatastoreBlobs[0]
	update(t, ds, b)
	require.True(t, exists(t, ds, b.Name))

	err := ds.Delete(t.Context(), b.Name)
	require.NoError(t, err)
	require.False(t, exists(t, ds, b.Name))

	r, err := ds.Open(t.Context(), b.Name)
	require.ErrorIs(t, err, datastore.ErrNotFound)
	require.Nil(t, r)

	data, err := readBlob(t.Context(), ds, b.Name)
	require.ErrorIs(t, err, datastore.ErrNotFound)
	require.Nil(t, data)

	// Blob can be re-added after deletion
	update(t, ds, b)
	require.Equal(t, b.Data, readAll(t, ds, b.Name))
}

func testKind(t *testing.T, ds *datastore.DS) {
	require.NotEmpty(t, ds.Kind())
}

func testAddress(t *testing.T, ds *datastore.DS) {
	requireValidAddress(t, ds.Address())
}

// addressFormat is the format of addresses required by the interfaces:
// <scheme>://<location>, scheme as defined in RFC 3986
const addressFormat = `^[a-zA-Z][a-zA-Z0-9+.-]*://`

func requireValidAddress(t *testing.T, address string) {
	t.Helper()
	require.Regexp(t, addressFormat, address)
}

func testSimultaneousReads(t *testing.T, ds *datastore.DS) {
	const threadCnt = 10
	const readCnt = 200

	for _, b := range testvectors.DatastoreBlobs {
		update(t, ds, b)
	}

	type readResult struct {
		err            error
		expected, data []byte
	}
	results := make([][]readResult, threadCnt)

	wg := sync.WaitGroup{}
	for i := range threadCnt {
		wg.Go(func() {
			for n := range readCnt {
				b := testvectors.DatastoreBlobs[(i+n)%len(testvectors.DatastoreBlobs)]
				data, err := readBlob(t.Context(), ds, b.Name)
				results[i] = append(results[i], readResult{err: err, expected: b.Data, data: data})
			}
		})
	}
	wg.Wait()

	for _, threadResults := range results {
		require.Len(t, threadResults, readCnt)
		for _, r := range threadResults {
			require.NoError(t, r.err)
			require.Equal(t, r.expected, r.data)
		}
	}
}

func testSimultaneousUpdates(t *testing.T, ds *datastore.DS) {
	const threadCnt = 3

	b := testvectors.DatastoreBlobs[0]
	wg := sync.WaitGroup{}
	errs := make([]error, threadCnt)

	for i := range threadCnt {
		wg.Go(func() {
			errs[i] = ds.Update(t.Context(), b.Name, bytes.NewReader(b.Data))
		})
	}

	wg.Wait()

	// Simultaneous updates may be rejected, at least one must succeed
	succeeded := 0
	for _, err := range errs {
		requireUploadInProgressOrNil(t, err)
		if err == nil {
			succeeded++
		}
	}
	require.NotZero(t, succeeded)

	require.True(t, exists(t, ds, b.Name))
	require.Equal(t, b.Data, readAll(t, ds, b.Name))
}

func readDynamicBlobData(t *testing.T, ds *datastore.DS) []byte {
	t.Helper()
	name := testvectors.DynamicBlobPropagation[0].Name

	r, err := ds.Open(t.Context(), name)
	require.NoError(t, err)

	db, err := dynamicblobpublic.FromPublicData(name, r)
	require.NoError(t, err)

	eblob, err := io.ReadAll(db.GetEncryptedBlobDataReader())
	require.NoError(t, err)

	err = r.Close()
	require.NoError(t, err)

	return eblob
}

func testDynamicBlobPropagation(t *testing.T, ds *datastore.DS) {
	data := testvectors.DynamicBlobPropagation
	for i, step := range []struct{ update, expect int }{
		{0, 0},
		{1, 1},
		{0, 1},
		{2, 2},
		{1, 2},
		{0, 2},
	} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			update(t, ds, data[step.update])
			require.Equal(t, data[step.expect].Expected, readDynamicBlobData(t, ds))
		})
	}
}

func testDynamicBlobRejectsInvalidUpdate(t *testing.T, ds *datastore.DS) {
	data := testvectors.DynamicBlobPropagation
	update(t, ds, data[0])

	// Corrupt the newest version, it must not replace the older valid one
	corrupted := bytes.Clone(data[2].Data)
	corrupted[len(corrupted)-1] ^= 0x01
	err := ds.Update(t.Context(), data[2].Name, bytes.NewReader(corrupted))
	require.ErrorIs(t, err, blobtypes.ErrValidationFailed)

	require.Equal(t, data[0].Expected, readDynamicBlobData(t, ds))
}
