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

package static

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"testing/iotest"

	"github.com/cinode/go-core/blob"
	"github.com/cinode/go-core/blobtypes"
	"github.com/cinode/go-core/internal/picotestify/require"
)

// Golden vectors, those ensure the naming scheme never changes.
var goldenNames = []struct {
	data string
	name string
}{
	{"Test", "KDc2ijtWc9mGxb5hP29YSBgkMLH8wCWnVimpvP3M6jdAk"},
	{"Test1", "BG8WaXMAckEfbCuoiHpx2oMAS4zAaPqAqrgf5Q3YNzmHx"},
	{"", "2GLoj4Bk7SvjQngCT85gxWRu2DXCCjs9XWKsSpM85Wq3Ve"},
}

func TestGoldenNames(t *testing.T) {
	for _, g := range goldenNames {
		t.Run(g.name, func(t *testing.T) {
			n := NameFromData([]byte(g.data))
			require.Equal(t, g.name, n.String())
			require.Equal(t, blobtypes.Static, n.Type())

			n2, err := NameFromReader(bytes.NewReader([]byte(g.data)))
			require.NoError(t, err)
			require.True(t, n.Equal(n2))

			h := NewHasher()
			h.Write([]byte(g.data))
			n3, err := NameFromHash(h.Sum(nil))
			require.NoError(t, err)
			require.True(t, n.Equal(n3))

			require.NoError(t, Validate(n, []byte(g.data)))
			require.ErrorIs(t, Validate(n, []byte(g.data+"x")), blobtypes.ErrValidationFailed)
		})
	}
}

func TestNameFromHashInvalid(t *testing.T) {
	_, err := NameFromHash([]byte{1, 2, 3})
	require.ErrorIs(t, err, blob.ErrInvalidBlobName)
}

func TestNameFromReaderError(t *testing.T) {
	injected := errors.New("injected")
	_, err := NameFromReader(iotest.ErrReader(injected))
	require.ErrorIs(t, err, injected)
}

func TestValidateWrongType(t *testing.T) {
	n, err := blob.NameFromHashAndType(make([]byte, HashSize), blobtypes.DynamicLink)
	require.NoError(t, err)
	require.ErrorIs(t, Validate(n, nil), blobtypes.ErrUnknownBlobType)
}

func TestValidatingReader(t *testing.T) {
	data := []byte("Hello world")
	name := NameFromData(data)

	t.Run("valid", func(t *testing.T) {
		got, err := io.ReadAll(NewValidatingReader(name, bytes.NewReader(data)))
		require.NoError(t, err)
		require.Equal(t, data, got)
	})

	t.Run("valid, byte by byte", func(t *testing.T) {
		got, err := io.ReadAll(NewValidatingReader(name, iotest.OneByteReader(bytes.NewReader(data))))
		require.NoError(t, err)
		require.Equal(t, data, got)
	})

	t.Run("every single bit flip is detected", func(t *testing.T) {
		for i := range len(data) * 8 {
			corrupted := bytes.Clone(data)
			corrupted[i/8] ^= 1 << (i % 8)
			_, err := io.ReadAll(NewValidatingReader(name, bytes.NewReader(corrupted)))
			require.ErrorIs(t, err, blobtypes.ErrValidationFailed)
		}
	})

	t.Run("truncation is detected", func(t *testing.T) {
		for i := range len(data) {
			_, err := io.ReadAll(NewValidatingReader(name, bytes.NewReader(data[:i])))
			require.ErrorIs(t, err, blobtypes.ErrValidationFailed)
		}
	})

	t.Run("reads after failure keep failing", func(t *testing.T) {
		r := NewValidatingReader(name, bytes.NewReader(nil))
		_, err := io.ReadAll(r)
		require.ErrorIs(t, err, blobtypes.ErrValidationFailed)
		_, err = r.Read(make([]byte, 10))
		require.ErrorIs(t, err, blobtypes.ErrValidationFailed)
	})

	t.Run("underlying error is propagated", func(t *testing.T) {
		injected := errors.New("injected")
		_, err := io.ReadAll(NewValidatingReader(name, iotest.ErrReader(injected)))
		require.ErrorIs(t, err, injected)
	})
}
