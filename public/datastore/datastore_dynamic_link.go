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

	"github.com/cinode/go-core/public/blob"
	"github.com/cinode/go-core/public/blobtypes"
	"github.com/cinode/go-core/public/blobtypes/dynamiclinkpublic"
)

// OpenDynamicLink opens a dynamic link blob and returns its parsed public-layer
// reader together with a closer for the underlying stream.
//
// This avoids parsing the public header and verifying the signature twice when
// a higher layer needs access to the parsed PublicReader.
func (ds *DS) OpenDynamicLink(
	ctx context.Context,
	name *blob.Name,
) (*dynamiclinkpublic.PublicReader, io.Closer, error) {
	if name.Type() != blobtypes.DynamicLink {
		return nil, nil, blobtypes.ErrUnknownBlobType
	}

	rc, err := ds.s.OpenReadStream(ctx, name)
	if err != nil {
		return nil, nil, err
	}

	dl, err := dynamiclinkpublic.FromPublicData(name, rc)
	if err != nil {
		_ = rc.Close()
		return nil, nil, err
	}

	return dl, rc, nil
}

// newLinkGreaterThanCurrent checks whether the new link should replace the
// one currently stored (if any)
func (ds *DS) newLinkGreaterThanCurrent(
	ctx context.Context,
	name *blob.Name,
	newLink *dynamiclinkpublic.PublicReader,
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

	dl, err := dynamiclinkpublic.FromPublicData(name, rc)
	if err != nil {
		return false, err
	}

	return newLink.GreaterThan(dl), nil
}

func (ds *DS) updateDynamicLink(ctx context.Context, name *blob.Name, updateStream io.Reader) error {
	ws, err := ds.s.OpenWriteStream(ctx, name)
	if err != nil {
		return err
	}
	tx := writeTx{w: ws}
	defer tx.rollback()

	// Start parsing the update link - it will raise an error if link can not be validated
	updatedLink, err := dynamiclinkpublic.FromPublicData(name, updateStream)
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
