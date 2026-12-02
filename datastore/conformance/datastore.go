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
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"sync"
	"testing"

	"github.com/cinode/go-core/blob"
	"github.com/cinode/go-core/blobtypes"
	"github.com/cinode/go-core/blobtypes/dynamiclink"
	"github.com/cinode/go-core/datastore"
	"github.com/cinode/go-core/internal/picotestify/assert"
	"github.com/cinode/go-core/internal/picotestify/require"
	"github.com/cinode/go-core/testvectors"
)

var (
	emptyBlobNameStatic      = mustName(sha256.New().Sum(nil), blobtypes.Static)
	emptyBlobNameDynamicLink = mustName(sha256.New().Sum(nil), blobtypes.DynamicLink)

	emptyBlobNamesOfAllTypes = []*blob.Name{
		emptyBlobNameStatic,
		emptyBlobNameDynamicLink,
	}
)

func mustName(h []byte, t blob.Type) *blob.Name {
	n, err := blob.NameFromHashAndType(h, t)
	if err != nil {
		panic(err) //nolint:forbidigo // test helper, hash size is always valid
	}
	return n
}

// DatastoreFactory creates a new, empty datastore for a single test
type DatastoreFactory func(t *testing.T) datastore.DS

type dsTest struct {
	fn   func(t *testing.T, ds datastore.DS)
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
	{testDynamicLinkPropagation, "DynamicLinkPropagation"},
	{testDynamicLinkRejectsInvalidUpdate, "DynamicLinkRejectsInvalidUpdate"},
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
}

func update(t *testing.T, ds datastore.DS, b testvectors.DatastoreBlob) {
	t.Helper()
	err := ds.Update(t.Context(), b.Name, bytes.NewReader(b.Data))
	require.NoError(t, err)
}

func readAll(t *testing.T, ds datastore.DS, name *blob.Name) []byte {
	t.Helper()
	r, err := ds.Open(t.Context(), name)
	require.NoError(t, err)

	data, err := io.ReadAll(r)
	require.NoError(t, err)

	err = r.Close()
	require.NoError(t, err)
	return data
}

func exists(t *testing.T, ds datastore.DS, name *blob.Name) bool {
	t.Helper()
	exists, err := ds.Exists(t.Context(), name)
	require.NoError(t, err)
	return exists
}

func testOpenNonExisting(t *testing.T, ds datastore.DS) {
	for _, name := range emptyBlobNamesOfAllTypes {
		t.Run(blobtypes.ToName(name.Type()), func(t *testing.T) {
			r, err := ds.Open(t.Context(), name)
			require.ErrorIs(t, err, datastore.ErrNotFound)
			require.Nil(t, r)
		})
	}
}

func testOpenInvalidBlobType(t *testing.T, ds datastore.DS) {
	bn := mustName(sha256.New().Sum(nil), blob.NewType(0xFF))

	r, err := ds.Open(t.Context(), bn)
	require.ErrorIs(t, err, blobtypes.ErrUnknownBlobType)
	require.Nil(t, r)

	err = ds.Update(t.Context(), bn, bytes.NewBuffer(nil))
	require.ErrorIs(t, err, blobtypes.ErrUnknownBlobType)
}

func testBlobValidationFailed(t *testing.T, ds datastore.DS) {
	for _, name := range emptyBlobNamesOfAllTypes {
		t.Run(blobtypes.ToName(name.Type()), func(t *testing.T) {
			err := ds.Update(t.Context(), name, bytes.NewReader([]byte("test")))
			require.ErrorIs(t, err, blobtypes.ErrValidationFailed)
			require.False(t, exists(t, ds, name))
		})
	}
}

func testSaveSuccessful(t *testing.T, ds datastore.DS) {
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

// helperReader returns data from given buffer, calling hooks on each read and on EOF
type helperReader struct {
	buf    io.Reader
	onRead func() error
}

func (h *helperReader) Read(b []byte) (n int, err error) {
	if err := h.onRead(); err != nil {
		return 0, err
	}
	return h.buf.Read(b)
}

func testErrorWhileUpdating(t *testing.T, ds datastore.DS) {
	for _, b := range testvectors.DatastoreBlobs {
		t.Run(b.Name.String(), func(t *testing.T) {
			errRet := errors.New("test error")
			err := ds.Update(t.Context(), b.Name, &helperReader{
				buf:    bytes.NewReader(b.Data),
				onRead: func() error { return errRet },
			})
			require.ErrorIs(t, err, errRet)
			require.False(t, exists(t, ds, b.Name))
		})
	}
}

func testErrorWhileOverwriting(t *testing.T, ds datastore.DS) {
	for _, b := range testvectors.DatastoreBlobs {
		t.Run(b.Name.String(), func(t *testing.T) {
			update(t, ds, b)

			errRet := errors.New("cancel")

			err := ds.Update(t.Context(), b.Name, &helperReader{
				buf: bytes.NewReader(b.Data),
				onRead: func() error {
					require.True(t, exists(t, ds, b.Name))
					return errRet
				},
			})
			require.ErrorIs(t, err, errRet)
			require.True(t, exists(t, ds, b.Name))
			require.Equal(t, b.Data, readAll(t, ds, b.Name))
		})
	}
}

func testDeleteNonExisting(t *testing.T, ds datastore.DS) {
	b := testvectors.DatastoreBlobs[0]
	update(t, ds, b)

	err := ds.Delete(t.Context(), testvectors.DatastoreBlobs[1].Name)
	require.ErrorIs(t, err, datastore.ErrNotFound)

	require.True(t, exists(t, ds, b.Name))
}

func testDeleteExisting(t *testing.T, ds datastore.DS) {
	b := testvectors.DatastoreBlobs[0]
	update(t, ds, b)
	require.True(t, exists(t, ds, b.Name))

	err := ds.Delete(t.Context(), b.Name)
	require.NoError(t, err)
	require.False(t, exists(t, ds, b.Name))

	r, err := ds.Open(t.Context(), b.Name)
	require.ErrorIs(t, err, datastore.ErrNotFound)
	require.Nil(t, r)

	// Blob can be re-added after deletion
	update(t, ds, b)
	require.Equal(t, b.Data, readAll(t, ds, b.Name))
}

func testKind(t *testing.T, ds datastore.DS) {
	require.NotEmpty(t, ds.Kind())
}

func testAddress(t *testing.T, ds datastore.DS) {
	require.NotEmpty(t, ds.Address())
}

func testSimultaneousReads(t *testing.T, ds datastore.DS) {
	const threadCnt = 10
	const readCnt = 200

	for _, b := range testvectors.DatastoreBlobs {
		update(t, ds, b)
	}

	wg := sync.WaitGroup{}
	for i := range threadCnt {
		wg.Go(func() {
			for n := range readCnt {
				b := testvectors.DatastoreBlobs[(i+n)%len(testvectors.DatastoreBlobs)]

				r, err := ds.Open(t.Context(), b.Name)
				if !assert.NoError(t, err) {
					return
				}

				data, err := io.ReadAll(r)
				assert.NoError(t, err)
				assert.Equal(t, b.Data, data)
				assert.NoError(t, r.Close())
			}
		})
	}

	wg.Wait()
}

func testSimultaneousUpdates(t *testing.T, ds datastore.DS) {
	const threadCnt = 3

	b := testvectors.DatastoreBlobs[0]
	wg := sync.WaitGroup{}

	for range threadCnt {
		wg.Go(func() {
			err := ds.Update(t.Context(), b.Name, bytes.NewReader(b.Data))
			if errors.Is(err, datastore.ErrUploadInProgress) {
				// TODO: We should be able to handle this case
				return
			}
			assert.NoError(t, err)

			exists, err := ds.Exists(t.Context(), b.Name)
			assert.NoError(t, err)
			assert.True(t, exists)
		})
	}

	wg.Wait()

	require.True(t, exists(t, ds, b.Name))
	require.Equal(t, b.Data, readAll(t, ds, b.Name))
}

func readDynamicLinkData(t *testing.T, ds datastore.DS) []byte {
	t.Helper()
	name := testvectors.DynamicLinkPropagation[0].Name

	r, err := ds.Open(t.Context(), name)
	require.NoError(t, err)

	dl, err := dynamiclink.FromPublicData(name, r)
	require.NoError(t, err)

	elink, err := io.ReadAll(dl.GetEncryptedLinkReader())
	require.NoError(t, err)

	err = r.Close()
	require.NoError(t, err)

	return elink
}

func testDynamicLinkPropagation(t *testing.T, ds datastore.DS) {
	data := testvectors.DynamicLinkPropagation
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
			require.Equal(t, data[step.expect].Expected, readDynamicLinkData(t, ds))
		})
	}
}

func testDynamicLinkRejectsInvalidUpdate(t *testing.T, ds datastore.DS) {
	data := testvectors.DynamicLinkPropagation
	update(t, ds, data[0])

	// Corrupt the newest version, it must not replace the older valid one
	corrupted := bytes.Clone(data[2].Data)
	corrupted[len(corrupted)-1] ^= 0x01
	err := ds.Update(t.Context(), data[2].Name, bytes.NewReader(corrupted))
	require.ErrorIs(t, err, blobtypes.ErrValidationFailed)

	require.Equal(t, data[0].Expected, readDynamicLinkData(t, ds))
}
