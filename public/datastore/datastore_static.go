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
	"io"

	"github.com/cinode/go-core/public/blob"
	"github.com/cinode/go-core/public/blobtypes"
	"github.com/cinode/go-core/public/blobtypes/staticpublic"
)

func (ds *DS) openStatic(ctx context.Context, name *blob.Name) (io.ReadCloser, error) {
	rc, err := ds.s.OpenReadStream(ctx, name)
	if err != nil {
		return nil, err
	}

	return struct {
		io.Reader
		io.Closer
	}{
		Reader: staticpublic.NewValidatingReader(name, rc),
		Closer: rc,
	}, nil
}

func (ds *DS) updateStatic(ctx context.Context, name *blob.Name, updateStream io.Reader) error {
	ws, err := ds.s.OpenWriteStream(ctx, name)
	if err != nil {
		return err
	}
	tx := writeTx{w: ws}
	defer tx.rollback()

	hasher := staticpublic.NewHasher()
	_, err = io.Copy(ws, io.TeeReader(updateStream, hasher))
	if err != nil {
		return err
	}

	n, err := staticpublic.NameFromHash(hasher.Sum(nil))
	if err != nil || !n.Equal(name) {
		return blobtypes.ErrValidationFailed
	}

	return tx.commit()
}
