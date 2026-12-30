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
	"github.com/cinode/go-core/public/blobtypes/dynamicblobpublic"
)

// OpenDynamicBlob opens a dynamic blob and returns its parsed public-layer
// reader together with a closer for the underlying stream.
//
// This avoids parsing the public header and verifying the signature twice when
// a higher layer needs access to the parsed PublicReader.
func (ds *DS) OpenDynamicBlob(
	ctx context.Context,
	name *blob.Name,
) (*dynamicblobpublic.PublicReader, io.Closer, error) {
	if name.Type() != blobtypes.DynamicBlob {
		return nil, nil, blobtypes.ErrUnknownBlobType
	}

	rc, err := ds.s.OpenReadStream(ctx, name)
	if err != nil {
		return nil, nil, err
	}

	db, err := dynamicblobpublic.FromPublicData(name, rc)
	if err != nil {
		_ = rc.Close()
		return nil, nil, err
	}

	return db, rc, nil
}

// newBlobGreaterThanCurrent checks whether the new blob should replace the
// one currently stored (if any)
func (ds *DS) newBlobGreaterThanCurrent(
	ctx context.Context,
	name *blob.Name,
	newBlob *dynamicblobpublic.PublicReader,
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

	db, err := dynamicblobpublic.FromPublicData(name, rc)
	if err != nil {
		return false, err
	}

	return newBlob.GreaterThan(db), nil
}

func (ds *DS) updateDynamicBlob(ctx context.Context, name *blob.Name, updateStream io.Reader) error {
	ws, err := ds.s.OpenWriteStream(ctx, name)
	if err != nil {
		return err
	}
	tx := writeTx{w: ws}
	defer tx.rollback()

	// Start parsing the update blob - it will raise an error if blob can not be validated
	updatedBlob, err := dynamicblobpublic.FromPublicData(name, updateStream)
	if err != nil {
		return err
	}

	greater, err := ds.newBlobGreaterThanCurrent(ctx, name, updatedBlob)
	if err != nil {
		return err
	}

	// Update the blob if the new one turns out to be a better choice
	if !greater {
		return nil
	}

	// Copy the data to the storage backend, this will also additionally
	// validate the data from the blob (signature)
	_, err = io.Copy(ws, updatedBlob.GetPublicDataReader())
	if err != nil {
		return err
	}

	// Only now confirm the update - a successful close replaces
	// the current blob with the updated one
	return tx.commit()
}
