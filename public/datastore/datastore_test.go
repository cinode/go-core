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
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/cinode/go-core/internal/picotestify/require"
	"github.com/cinode/go-core/public/blob"
	"github.com/cinode/go-core/public/blobtypes"
	"github.com/cinode/go-core/testvectors"
)

var emptyBlobNameStatic = func() *blob.Name {
	n, err := blob.NameFromHashAndType(sha256.New().Sum(nil), blobtypes.Static)
	if err != nil {
		panic(err)
	}
	return n
}()

type mockStore struct {
	StorageBackend   // Panics on methods not overridden
	fOpenReadStream  func(ctx context.Context, name *blob.Name) (io.ReadCloser, error)
	fOpenWriteStream func(ctx context.Context, name *blob.Name) (WriteCloseCanceller, error)
}

func (s *mockStore) OpenReadStream(ctx context.Context, name *blob.Name) (io.ReadCloser, error) {
	return s.fOpenReadStream(ctx, name)
}

func (s *mockStore) OpenWriteStream(ctx context.Context, name *blob.Name) (WriteCloseCanceller, error) {
	return s.fOpenWriteStream(ctx, name)
}

type mockWriteCloseCanceller struct {
	fWrite  func([]byte) (int, error)
	fClose  func() error
	fCancel func()
}

func (m *mockWriteCloseCanceller) Write(b []byte) (int, error) { return m.fWrite(b) }
func (m *mockWriteCloseCanceller) Close() error                { return m.fClose() }
func (m *mockWriteCloseCanceller) Cancel()                     { m.fCancel() }

func TestDatastoreWriteFailure(t *testing.T) {
	t.Run("error on opening write stream", func(t *testing.T) {
		errRet := errors.New("error")
		ds := New(&mockStore{
			fOpenWriteStream: func(ctx context.Context, name *blob.Name) (WriteCloseCanceller, error) {
				return nil, errRet
			},
		})

		for _, b := range testvectors.DatastoreBlobs {
			err := ds.Update(t.Context(), b.Name, bytes.NewReader(b.Data))
			require.ErrorIs(t, err, errRet)
		}
	})

	t.Run("error on closing write stream", func(t *testing.T) {
		for _, b := range testvectors.DatastoreBlobs {
			t.Run(b.Name.String(), func(t *testing.T) {
				errRet := errors.New("error")

				closeCalled := false
				cancelCalled := false
				ds := New(&mockStore{
					fOpenWriteStream: func(ctx context.Context, name *blob.Name) (WriteCloseCanceller, error) {
						return &mockWriteCloseCanceller{
							fWrite: func(b []byte) (int, error) {
								require.False(t, closeCalled)
								return len(b), nil
							},
							fClose: func() error {
								require.False(t, closeCalled)
								require.False(t, cancelCalled)
								closeCalled = true
								return errRet
							},
							fCancel: func() {
								require.True(t, closeCalled)
								require.False(t, cancelCalled)
								cancelCalled = true
							},
						}, nil
					},
					fOpenReadStream: func(ctx context.Context, name *blob.Name) (io.ReadCloser, error) {
						return nil, ErrNotFound
					},
				})

				err := ds.Update(t.Context(), b.Name, bytes.NewReader(b.Data))
				require.ErrorIs(t, err, errRet)

				// Failed Close call will be followed by a Cancel call
				require.True(t, closeCalled)
				require.True(t, cancelCalled)
			})
		}
	})

	t.Run("no cancel after successful close", func(t *testing.T) {
		for _, b := range testvectors.DatastoreBlobs {
			t.Run(b.Name.String(), func(t *testing.T) {
				closeCalled := false
				ds := New(&mockStore{
					fOpenWriteStream: func(ctx context.Context, name *blob.Name) (WriteCloseCanceller, error) {
						return &mockWriteCloseCanceller{
							fWrite: func(b []byte) (int, error) { return len(b), nil },
							fClose: func() error { closeCalled = true; return nil },
							fCancel: func() {
								t.Error("Cancel must not be called after a successful Close")
							},
						}, nil
					},
					fOpenReadStream: func(ctx context.Context, name *blob.Name) (io.ReadCloser, error) {
						return nil, ErrNotFound
					},
				})

				err := ds.Update(t.Context(), b.Name, bytes.NewReader(b.Data))
				require.NoError(t, err)
				require.True(t, closeCalled)
			})
		}
	})
}

func TestDatastoreReadFailure(t *testing.T) {
	errRet := errors.New("error")
	ds := New(&mockStore{
		fOpenReadStream: func(ctx context.Context, name *blob.Name) (io.ReadCloser, error) {
			return nil, errRet
		},
		fOpenWriteStream: func(ctx context.Context, name *blob.Name) (WriteCloseCanceller, error) {
			return &mockWriteCloseCanceller{
				fWrite:  func(b []byte) (int, error) { return len(b), nil },
				fClose:  func() error { return nil },
				fCancel: func() {},
			}, nil
		},
	})

	for _, b := range testvectors.DatastoreBlobs {
		r, err := ds.Open(t.Context(), b.Name)
		require.ErrorIs(t, err, errRet)
		require.Nil(t, r)
	}

	// Dynamic link update must compare with the current version
	dl := testvectors.DynamicLinkPropagation[0]
	err := ds.Update(t.Context(), dl.Name, bytes.NewReader(dl.Data))
	require.ErrorIs(t, err, errRet)
}

type closeTracker struct {
	io.Reader
	closed bool
}

func (c *closeTracker) Close() error { c.closed = true; return nil }

func TestDatastoreDetectCorruptedStorage(t *testing.T) {
	t.Run("static", func(t *testing.T) {
		mem := NewMemoryStorageBackend()
		mem.(*memory).bmap[emptyBlobNameStatic.String()] = []byte("I should not be here")
		ds := New(mem)

		r, err := ds.Open(t.Context(), emptyBlobNameStatic)
		require.NoError(t, err)

		_, err = io.ReadAll(r)
		require.ErrorIs(t, err, blobtypes.ErrValidationFailed)

		err = r.Close()
		require.NoError(t, err)
	})

	t.Run("dynamic link", func(t *testing.T) {
		dl := testvectors.DynamicLinkPropagation[0]
		var rc *closeTracker
		ds := New(&mockStore{
			fOpenReadStream: func(ctx context.Context, name *blob.Name) (io.ReadCloser, error) {
				rc = &closeTracker{Reader: bytes.NewReader([]byte{0xFF})}
				return rc, nil
			},
			fOpenWriteStream: func(ctx context.Context, name *blob.Name) (WriteCloseCanceller, error) {
				return &mockWriteCloseCanceller{
					fWrite:  func(b []byte) (int, error) { return len(b), nil },
					fClose:  func() error { return nil },
					fCancel: func() {},
				}, nil
			},
		})

		r, err := ds.Open(t.Context(), dl.Name)
		require.ErrorIs(t, err, blobtypes.ErrValidationFailed)
		require.Nil(t, r)
		require.True(t, rc.closed)

		// Corrupted current version must not be silently overwritten
		err = ds.Update(t.Context(), dl.Name, bytes.NewReader(dl.Data))
		require.ErrorIs(t, err, blobtypes.ErrValidationFailed)
	})
}

func TestMemoryKindAndAddress(t *testing.T) {
	ds := InMemory()
	require.Equal(t, "Memory", ds.Kind())
	require.Equal(t, MemoryAddress, ds.Address())
}

func TestMemoryFinishedStream(t *testing.T) {
	for _, closeFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("close first: %v", closeFirst), func(t *testing.T) {
			m := NewMemoryStorageBackend()
			w, err := m.OpenWriteStream(t.Context(), emptyBlobNameStatic)
			require.NoError(t, err)

			if closeFirst {
				require.NoError(t, w.Close())
			} else {
				w.Cancel()
			}

			// The reference implementation reports any use of a finished stream
			n, err := w.Write([]byte("data"))
			require.ErrorIs(t, err, errStreamFinished)
			require.Equal(t, 0, n)

			err = w.Close()
			require.ErrorIs(t, err, errStreamFinished)

			w.Cancel()

			exists, err := m.Exists(t.Context(), emptyBlobNameStatic)
			require.NoError(t, err)
			require.Equal(t, closeFirst, exists)
		})
	}
}

func TestNewNilBackendPanics(t *testing.T) {
	require.Panics(t, func() {
		New(nil)
	})
}

func TestOpenDynamicLink(t *testing.T) {
	ds := InMemory()
	dl := testvectors.DynamicLinkPropagation[0]

	_, _, err := ds.OpenDynamicLink(t.Context(), emptyBlobNameStatic)
	require.ErrorIs(t, err, blobtypes.ErrUnknownBlobType)

	_, _, err = ds.OpenDynamicLink(t.Context(), dl.Name)
	require.ErrorIs(t, err, ErrNotFound)

	require.NoError(t, ds.Update(t.Context(), dl.Name, bytes.NewReader(dl.Data)))

	pr, closer, err := ds.OpenDynamicLink(t.Context(), dl.Name)
	require.NoError(t, err)
	data, err := io.ReadAll(pr.GetPublicDataReader())
	require.NoError(t, err)
	require.NoError(t, closer.Close())
	require.Equal(t, dl.Data, data)
}
