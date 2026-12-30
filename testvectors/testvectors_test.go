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

package testvectors_test

import (
	"bytes"
	"io"
	"io/fs"
	"strings"
	"testing"

	"github.com/cinode/go-core/internal/picotestify/require"
	"github.com/cinode/go-core/public/blobtypes"
	"github.com/cinode/go-core/public/blobtypes/dynamicblobpublic"
	"github.com/cinode/go-core/public/blobtypes/staticpublic"
	"github.com/cinode/go-core/testvectors"
)

func TestEmbedded(t *testing.T) {
	require.NotEmpty(t, testvectors.TestCases)
	require.Len(t, testvectors.TestCasesByName, len(testvectors.TestCases))

	for name, tc := range testvectors.TestCasesByName {
		require.Equal(t, tc.Name, name)
		require.NotEmpty(t, tc.Description)
		require.NotEmpty(t, tc.BlobName)
		if !tc.ValidPublicly || !tc.ValidPrivately {
			require.NotEmpty(t, tc.GoErrorContains, name)
		}
		if !tc.ValidPublicly {
			require.False(t, tc.ValidPrivately, "publicly invalid vector can not be valid privately")
		}
	}

	// Test case name must match file name
	n := 0
	err := fs.WalkDir(testvectors.FS(), "data", func(path string, d fs.DirEntry, err error) error {
		require.NoError(t, err)
		if d.IsDir() {
			return nil
		}
		name := strings.TrimSuffix(strings.TrimPrefix(path, "data/"), ".json")
		require.NotNil(t, testvectors.TestCasesByName[name], path)
		n++
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, len(testvectors.TestCases), n)
}

func TestDatastoreBlobs(t *testing.T) {
	require.NotEmpty(t, testvectors.DatastoreBlobs)

	for _, b := range testvectors.DatastoreBlobs {
		t.Run(b.Name.String(), func(t *testing.T) {
			switch b.Name.Type() {
			case blobtypes.Static:
				require.NoError(t, staticpublic.Validate(b.Name, b.Data))
				require.Equal(t, b.Data, b.Expected)
			case blobtypes.DynamicBlob:
				pr, err := dynamicblobpublic.FromPublicData(b.Name, bytes.NewReader(b.Data))
				require.NoError(t, err)
				eblob, err := io.ReadAll(pr.GetEncryptedBlobDataReader())
				require.NoError(t, err)
				require.Equal(t, b.Expected, eblob)
			default:
				t.Fatalf("unexpected blob type %v", b.Name.Type())
			}
		})
	}
}

func TestDynamicBlobPropagation(t *testing.T) {
	var prev *dynamicblobpublic.PublicReader
	for _, b := range testvectors.DynamicBlobPropagation {
		require.True(t, b.Name.Equal(testvectors.DynamicBlobPropagation[0].Name))
		pr, err := dynamicblobpublic.FromPublicData(b.Name, bytes.NewReader(b.Data))
		require.NoError(t, err)
		if prev != nil {
			require.True(t, pr.GreaterThan(prev))
			require.False(t, prev.GreaterThan(pr))
		}
		prev = pr
	}
}
