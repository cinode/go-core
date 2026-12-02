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
	"errors"
	"io"

	"github.com/cinode/go-core/blob"
	"github.com/cinode/go-core/blobtypes/dynamiclink"
)

func (ds *datastore) openDynamicLink(ctx context.Context, name *blob.Name) (io.ReadCloser, error) {
	rc, err := ds.s.OpenReadStream(ctx, name)
	if err != nil {
		return nil, err
	}

	dl, err := dynamiclink.FromPublicData(name, rc)
	if err != nil {
		rc.Close()
		return nil, err
	}

	return struct {
		io.Reader
		io.Closer
	}{
		Reader: dl.GetPublicDataReader(),
		Closer: rc,
	}, nil
}

// newLinkGreaterThanCurrent checks whether the new link should replace the
// one currently stored (if any)
func (ds *datastore) newLinkGreaterThanCurrent(
	ctx context.Context,
	name *blob.Name,
	newLink *dynamiclink.PublicReader,
) (
	bool, error,
) {
	rc, err := ds.s.OpenReadStream(ctx, name)
	if errors.Is(err, ErrNotFound) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	defer rc.Close()

	dl, err := dynamiclink.FromPublicData(name, rc)
	if err != nil {
		return false, err
	}

	return newLink.GreaterThan(dl), nil
}

func (ds *datastore) updateDynamicLink(ctx context.Context, name *blob.Name, updateStream io.Reader) error {
	ws, err := ds.s.OpenWriteStream(ctx, name)
	if err != nil {
		return err
	}
	tx := writeTx{w: ws}
	defer tx.rollback()

	// Start parsing the update link - it will raise an error if link can not be validated
	updatedLink, err := dynamiclink.FromPublicData(name, updateStream)
	if err != nil {
		return err
	}

	greater, err := ds.newLinkGreaterThanCurrent(ctx, name, updatedLink)
	if err != nil {
		return err
	}

	// Update the link if the new one turns out to be a better choice
	if !greater {
		return nil
	}

	// Copy the data to the storage backend, this will also additionally
	// validate the data from the link (signature)
	_, err = io.Copy(ws, updatedLink.GetPublicDataReader())
	if err != nil {
		return err
	}

	// Only now confirm the update - a successful close replaces
	// the current link with the updated one
	return tx.commit()
}
