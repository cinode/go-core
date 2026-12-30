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

package dynamicblobpublic_test

import (
	"bytes"
	"io"
	"testing"

	"github.com/cinode/go-core/internal/picotestify/require"
	"github.com/cinode/go-core/public/blob"
	"github.com/cinode/go-core/public/blobtypes/dynamicblobpublic"
	"github.com/cinode/go-core/testvectors"
)

// TestVectorsPublicScope checks all embedded test vectors against the public
// layer validation. Private scope (decryption) is validated by the private
// layer implementation.
func TestVectorsPublicScope(t *testing.T) {
	require.NotEmpty(t, testvectors.TestCases)

	for _, tc := range testvectors.TestCases {
		t.Run(tc.Name, func(t *testing.T) {
			err := func() error {
				bn, err := blob.NameFromBytes(tc.BlobName)
				if err != nil {
					return err
				}
				pr, err := dynamicblobpublic.FromPublicData(bn, bytes.NewReader(tc.UpdateDataset))
				if err != nil {
					return err
				}
				_, err = io.ReadAll(pr.GetEncryptedBlobDataReader())
				return err
			}()

			if tc.ValidPublicly {
				require.NoError(t, err, tc.Details)
			} else {
				require.ErrorContains(t, err, tc.GoErrorContains, tc.Details)
			}
		})
	}
}

// TestVectorsReSerialization ensures that publicly valid datasets
// re-serialize to exactly the same bytes.
func TestVectorsReSerialization(t *testing.T) {
	for _, tc := range testvectors.TestCases {
		if !tc.ValidPublicly {
			continue
		}
		t.Run(tc.Name, func(t *testing.T) {
			bn, err := blob.NameFromBytes(tc.BlobName)
			require.NoError(t, err)
			pr, err := dynamicblobpublic.FromPublicData(bn, bytes.NewReader(tc.UpdateDataset))
			require.NoError(t, err)
			data, err := io.ReadAll(pr.GetPublicDataReader())
			require.NoError(t, err)
			require.Equal(t, tc.UpdateDataset, data)
		})
	}
}
