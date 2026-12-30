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

// Deterministic concurrency tests of the validating datastore built over
// a storage backend. Updates are paused in the middle of their data stream
// (blocked on a channel) and report reaching that point, so other
// operations are executed at an exact moment of the paused update. The
// ordering does not depend on the scheduler nor on how the storage backend
// works internally (local, remote, own goroutines or connection pools).

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/cinode/go-core/internal/picotestify/require"
	"github.com/cinode/go-core/public/blobtypes"
	"github.com/cinode/go-core/public/blobtypes/staticpublic"
	"github.com/cinode/go-core/public/datastore"
	"github.com/cinode/go-core/testvectors"
)

// concurrencyTests are a part of both the storage backend suite (run
// through datastore.New) and the datastore suite, those tests create fresh
// datastores for each of their sub-tests
var concurrencyTests = []struct {
	fn   func(t *testing.T, newDS DatastoreFactory)
	name string
}{
	{testConcurrentUpdateInProgress, "ConcurrentUpdateInProgress"},
	{testConcurrentUpdateFailureReleasesLock, "ConcurrentUpdateFailureReleasesLock"},
	{testConcurrentOverwriteKeepsOldContentVisible, "ConcurrentOverwriteKeepsOldContentVisible"},
	{testConcurrentOlderBlobUpdateIsIgnored, "ConcurrentOlderBlobUpdateIsIgnored"},
	{testConcurrentDeleteDuringUpdate, "ConcurrentDeleteDuringUpdate"},
	{testConcurrentUpdatesAtLeastOneSucceeds, "ConcurrentUpdatesAtLeastOneSucceeds"},
	{testConcurrentCorruptedUpdateDoesNotReplace, "ConcurrentCorruptedUpdateDoesNotReplace"},
}

// pausedReader returns the first pauseAt bytes of the data, then blocks
// until a value is sent to resume. A nil value continues with the rest of
// the data, a non-nil error is returned from Read instead.
//
// The reached channel is closed once the reader blocks.
type pausedReader struct {
	resume  chan error
	reached chan struct{}
	data    []byte
	pauseAt int
	paused  bool
}

func newPausedReader(data []byte, pauseAt int) *pausedReader {
	return &pausedReader{
		data:    data,
		pauseAt: pauseAt,
		resume:  make(chan error),
		reached: make(chan struct{}),
	}
}

func (p *pausedReader) Read(b []byte) (int, error) {
	if !p.paused && p.pauseAt == 0 {
		p.paused = true
		close(p.reached)
		if err := <-p.resume; err != nil {
			return 0, err
		}
		p.pauseAt = len(p.data)
	}
	if len(p.data) == 0 {
		return 0, io.EOF
	}
	n := copy(b, p.data[:p.pauseAt])
	p.data = p.data[n:]
	p.pauseAt -= n
	return n, nil
}

// pausedUpdate starts an update paused after half of the data,
// once it returns, the update is guaranteed to hold the upload lock
// and wait inside the paused reader
type pausedUpdate struct {
	r    *pausedReader
	err  error
	done chan struct{}
}

func startPausedUpdate(t *testing.T, ds *datastore.DS, b testvectors.DatastoreBlob) *pausedUpdate {
	t.Helper()
	u := &pausedUpdate{
		r:    newPausedReader(b.Data, len(b.Data)/2),
		done: make(chan struct{}),
	}
	go func() {
		defer close(u.done)
		u.err = ds.Update(t.Context(), b.Name, u.r)
	}()
	select {
	case <-u.r.reached:
	case <-u.done:
	}
	// paused is set before reached is closed, and is never set if the
	// update finished without reading the data
	require.True(t, u.r.paused, "update finished before reaching the pause point")
	return u
}

// finish resumes the update with given read result and waits for the update to finish
func (u *pausedUpdate) finish(readErr error) error {
	u.r.resume <- readErr
	<-u.done
	return u.err
}

func testConcurrentUpdateInProgress(t *testing.T, newDS DatastoreFactory) {
	for _, b := range testvectors.DatastoreBlobs {
		t.Run(b.Name.String(), func(t *testing.T) {
			ds := newDS(t)
			otherData := []byte("other blob")
			other := testvectors.DatastoreBlob{Name: staticpublic.NameFromData(otherData), Data: otherData}

			u := startPausedUpdate(t, ds, b)

			// Partially written blob does not exist yet
			exists, err := ds.Exists(t.Context(), b.Name)
			require.NoError(t, err)
			require.False(t, exists)
			_, err = readBlob(t.Context(), ds, b.Name)
			require.ErrorIs(t, err, datastore.ErrNotFound)

			// Another update of the same blob may be rejected, if it is not,
			// its data must be fully visible
			err = ds.Update(t.Context(), b.Name, bytes.NewReader(b.Data))
			requireUploadInProgressOrNil(t, err)
			secondSucceeded := err == nil
			if secondSucceeded {
				data, err := readBlob(t.Context(), ds, b.Name)
				require.NoError(t, err)
				require.Equal(t, b.Data, data)
			}

			// Other blobs are not affected
			require.NoError(t, ds.Update(t.Context(), other.Name, bytes.NewReader(other.Data)))

			// Finish the paused update, at least one of the updates must succeed
			err = u.finish(nil)
			requireUploadInProgressOrNil(t, err)
			require.True(t, err == nil || secondSucceeded, "none of the updates succeeded")
			data, err := readBlob(t.Context(), ds, b.Name)
			require.NoError(t, err)
			require.Equal(t, b.Data, data)
		})
	}
}

func testConcurrentUpdateFailureReleasesLock(t *testing.T, newDS DatastoreFactory) {
	for _, b := range testvectors.DatastoreBlobs {
		t.Run(b.Name.String(), func(t *testing.T) {
			ds := newDS(t)
			u := startPausedUpdate(t, ds, b)

			injected := errors.New("injected")
			require.ErrorIs(t, u.finish(injected), injected)

			exists, err := ds.Exists(t.Context(), b.Name)
			require.NoError(t, err)
			require.False(t, exists)

			// Lock is released, next update succeeds
			require.NoError(t, ds.Update(t.Context(), b.Name, bytes.NewReader(b.Data)))
		})
	}
}

func testConcurrentOverwriteKeepsOldContentVisible(t *testing.T, newDS DatastoreFactory) {
	blobs := testvectors.DynamicBlobPropagation
	ds := newDS(t)
	require.NoError(t, ds.Update(t.Context(), blobs[0].Name, bytes.NewReader(blobs[0].Data)))

	// Reader opened before the update
	r, err := ds.Open(t.Context(), blobs[0].Name)
	require.NoError(t, err)

	u := startPausedUpdate(t, ds, blobs[2])

	// While the newer version is being written, the old one is visible
	data, err := readBlob(t.Context(), ds, blobs[0].Name)
	require.NoError(t, err)
	require.Equal(t, blobs[0].Data, data)

	require.NoError(t, u.finish(nil))

	// Reader opened before the update still sees consistent old data
	data, err = io.ReadAll(r)
	require.NoError(t, err)
	require.NoError(t, r.Close())
	require.Equal(t, blobs[0].Data, data)

	// New readers see the new version
	data, err = readBlob(t.Context(), ds, blobs[2].Name)
	require.NoError(t, err)
	require.Equal(t, blobs[2].Data, data)
}

func testConcurrentOlderBlobUpdateIsIgnored(t *testing.T, newDS DatastoreFactory) {
	blobs := testvectors.DynamicBlobPropagation
	ds := newDS(t)
	require.NoError(t, ds.Update(t.Context(), blobs[2].Name, bytes.NewReader(blobs[2].Data)))

	u := startPausedUpdate(t, ds, blobs[0])
	require.NoError(t, u.finish(nil))

	data, err := readBlob(t.Context(), ds, blobs[2].Name)
	require.NoError(t, err)
	require.Equal(t, blobs[2].Data, data)
}

func testConcurrentDeleteDuringUpdate(t *testing.T, newDS DatastoreFactory) {
	for _, commit := range []bool{true, false} {
		t.Run(fmt.Sprintf("commit: %v", commit), func(t *testing.T) {
			for _, b := range testvectors.DatastoreBlobs {
				t.Run(b.Name.String(), func(t *testing.T) {
					ds := newDS(t)
					require.NoError(t, ds.Update(t.Context(), b.Name, bytes.NewReader(b.Data)))

					u := startPausedUpdate(t, ds, b)

					// Delete while the update is in progress removes the current content
					require.NoError(t, ds.Delete(t.Context(), b.Name))
					exists, err := ds.Exists(t.Context(), b.Name)
					require.NoError(t, err)
					require.False(t, exists)

					if !commit {
						// Canceled update must not bring back the deleted content
						injected := errors.New("injected")
						require.ErrorIs(t, u.finish(injected), injected)
						_, err = readBlob(t.Context(), ds, b.Name)
						require.ErrorIs(t, err, datastore.ErrNotFound)
						return
					}

					// The update in progress commits its data afterwards
					require.NoError(t, u.finish(nil))
					data, err := readBlob(t.Context(), ds, b.Name)
					require.NoError(t, err)
					require.Equal(t, b.Data, data)
				})
			}
		})
	}
}

func testConcurrentUpdatesAtLeastOneSucceeds(t *testing.T, newDS DatastoreFactory) {
	const updaters = 8
	for _, b := range testvectors.DatastoreBlobs {
		t.Run(b.Name.String(), func(t *testing.T) {
			ds := newDS(t)

			readers := make([]*pausedReader, updaters)
			errs := make([]error, updaters)
			done := make([]chan struct{}, updaters)
			for i := range updaters {
				// Pause before sending any data: the update holds the
				// upload lock (if it got it) when the reader is blocked
				readers[i] = newPausedReader(b.Data, 0)
				done[i] = make(chan struct{})
				go func() {
					defer close(done[i])
					errs[i] = ds.Update(t.Context(), b.Name, readers[i])
				}()
			}

			// Each update either waits for data or was rejected. The first
			// update to open its write stream can not be rejected, at least
			// one update must be waiting.
			var waiting []*pausedReader
			for i := range updaters {
				select {
				case <-readers[i].reached:
					waiting = append(waiting, readers[i])
				case <-done[i]:
				}
			}
			require.NotEmpty(t, waiting)
			for _, r := range waiting {
				r.resume <- nil
			}
			for i := range updaters {
				<-done[i]
			}

			succeeded := 0
			for _, err := range errs {
				requireUploadInProgressOrNil(t, err)
				if err == nil {
					succeeded++
				}
			}
			require.NotZero(t, succeeded)

			data, err := readBlob(t.Context(), ds, b.Name)
			require.NoError(t, err)
			require.Equal(t, b.Data, data)
		})
	}
}

func testConcurrentCorruptedUpdateDoesNotReplace(t *testing.T, newDS DatastoreFactory) {
	blobs := testvectors.DynamicBlobPropagation
	ds := newDS(t)
	require.NoError(t, ds.Update(t.Context(), blobs[0].Name, bytes.NewReader(blobs[0].Data)))

	corrupted := testvectors.DatastoreBlob{
		Name: blobs[2].Name,
		Data: bytes.Clone(blobs[2].Data),
	}
	corrupted.Data[len(corrupted.Data)-1] ^= 0x01

	u := startPausedUpdate(t, ds, corrupted)
	require.ErrorIs(t, u.finish(nil), blobtypes.ErrValidationFailed)

	data, err := readBlob(t.Context(), ds, blobs[0].Name)
	require.NoError(t, err)
	require.Equal(t, blobs[0].Data, data)
}
