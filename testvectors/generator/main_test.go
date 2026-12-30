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

package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/cinode/go-core/public/blobtypes"
	"github.com/cinode/go-core/public/blobtypes/dynamiclinkpublic"
	"github.com/cinode/go-core/testvectors"
)

// TestGeneratedVectorsMatchEmbedded regenerates all vectors into a temporary
// directory and ensures they are byte-for-byte identical to the ones
// embedded in the testvectors package (and that there are no extra/missing files).
func TestGeneratedVectorsMatchEmbedded(t *testing.T) {
	origOutDir := outDir
	outDir = t.TempDir()
	t.Cleanup(func() { outDir = origOutDir })

	generateAll()

	generated := map[string][]byte{}
	err := filepath.WalkDir(filepath.Join(outDir, "data"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(outDir, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		generated[filepath.ToSlash(rel)] = data
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	embedded := map[string][]byte{}
	err = fs.WalkDir(testvectors.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(testvectors.FS(), path)
		embedded[path] = data
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(generated) == 0 {
		t.Fatal("no vectors generated")
	}
	for name, data := range generated {
		emb, found := embedded[name]
		if !found {
			t.Errorf("generated vector %s is not embedded in the testvectors package", name)
			continue
		}
		if !bytes.Equal(data, emb) {
			t.Errorf("generated vector %s differs from the embedded one", name)
		}
	}
	for name := range embedded {
		if _, found := generated[name]; !found {
			t.Errorf("embedded vector %s is not produced by the generator", name)
		}
	}

	genBlobs, err := os.ReadFile(filepath.Join(outDir, "datastore_blobs.go"))
	if err != nil {
		t.Fatal(err)
	}
	embBlobs, err := os.ReadFile(filepath.Join(origOutDir, "datastore_blobs.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(genBlobs, embBlobs) {
		t.Error("generated datastore_blobs.go differs from the one in the testvectors package, run `go run .`")
	}
}

// TestDatastoreBlobsAcceptedByCore cross-checks the independent implementation
// of the generator with the go-core public layer validation.
func TestDatastoreBlobsAcceptedByCore(t *testing.T) {
	for _, b := range append(append([]testvectors.DatastoreBlob{}, testvectors.DatastoreBlobs...), testvectors.DynamicLinkPropagation...) {
		if b.Name.Type() != blobtypes.DynamicLink {
			continue
		}
		dl, err := dynamiclinkpublic.FromPublicData(b.Name, bytes.NewReader(b.Data))
		if err != nil {
			t.Fatalf("blob %s rejected by core: %v", b.Name, err)
		}
		if !bytes.Equal(dl.BlobName().Bytes(), b.Name.Bytes()) {
			t.Fatalf("blob name mismatch for %s", b.Name)
		}
	}
}
