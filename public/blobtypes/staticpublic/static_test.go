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

package staticpublic

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"testing/iotest"

	"github.com/cinode/go-core/internal/picotestify/require"
	"github.com/cinode/go-core/public/blob"
	"github.com/cinode/go-core/public/blobtypes"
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
	n, err := blob.NameFromHashAndType(make([]byte, HashSize), blobtypes.DynamicBlob)
	require.NoError(t, err)
	require.ErrorIs(t, Validate(n, nil), blobtypes.ErrUnknownBlobType)
}

func TestValidatingReader(t *testing.T) {
	const (
		// Size of the large input, much bigger than a single read and not
		// aligned to typical buffer sizes
		largeInputSize = 8*1024 + 7
		// Multipliers generating deterministic, non-repeating large input
		largeInputMul = 31
		largeInputDiv = 251

		// Inputs up to this size have every single bit flipped, for larger
		// ones only selected bits are flipped
		maxSizeForAllBitFlips = 600

		// Byte appended to the data to change the content
		extraByte = 0x00

		// Size of the buffer used to read again after a failure
		readAfterFailureBuffSize = 10

		// String repeated for 600 bytes input
		repeatStr = "Hello,"
	)

	large := make([]byte, largeInputSize)
	for i := range large {
		large[i] = byte(i*largeInputMul + i/largeInputDiv)
	}

	inputs := []struct {
		name string
		data []byte
	}{
		{"empty", []byte{}},
		{"single zero byte", []byte{0x00}},
		{"short", []byte("Hello world")},
		{"600 bytes", bytes.Repeat([]byte(repeatStr), 1+maxSizeForAllBitFlips/len(repeatStr))[:maxSizeForAllBitFlips]},
		{"multi-KB", large},
	}

	// Different chunking of the underlying reader, the result must not depend on it
	readers := []struct {
		wrap func(io.Reader) io.Reader
		name string
	}{
		{func(r io.Reader) io.Reader { return r }, "plain"},
		{iotest.OneByteReader, "one byte"},
		{iotest.HalfReader, "half"},
		{iotest.DataErrReader, "data with EOF"},
	}

	// Positions of bits to flip, for short inputs all of them are checked
	bitsToFlip := func(data []byte) []int {
		if len(data) <= maxSizeForAllBitFlips {
			ret := make([]int, len(data)*8)
			for i := range ret {
				ret[i] = i
			}
			return ret
		}
		// First and last bits of the first and the last byte, and the middle one
		last := len(data)*8 - 1
		return []int{0, 1, 7, last / 2, last - 7, last}
	}

	for _, in := range inputs {
		name := NameFromData(in.data)

		t.Run(in.name, func(t *testing.T) {
			for _, rd := range readers {
				t.Run(rd.name, func(t *testing.T) {
					t.Run("valid", func(t *testing.T) {
						got, err := io.ReadAll(NewValidatingReader(name, rd.wrap(bytes.NewReader(in.data))))
						require.NoError(t, err)
						require.Equal(t, in.data, got)
					})

					t.Run("invalid hash, data is still delivered", func(t *testing.T) {
						// Name of different content - the data itself is not
						// corrupted but does not match the name
						otherName := NameFromData(append(bytes.Clone(in.data), extraByte))
						got, err := io.ReadAll(NewValidatingReader(otherName, rd.wrap(bytes.NewReader(in.data))))
						require.ErrorIs(t, err, blobtypes.ErrValidationFailed)
						require.Equal(t, in.data, got)
					})
				})
			}

			t.Run("every bit flip is detected", func(t *testing.T) {
				for _, bit := range bitsToFlip(in.data) {
					corrupted := bytes.Clone(in.data)
					corrupted[bit/8] ^= 1 << (bit % 8)
					got, err := io.ReadAll(NewValidatingReader(name, bytes.NewReader(corrupted)))
					require.ErrorIs(t, err, blobtypes.ErrValidationFailed)
					require.Equal(t, corrupted, got)
				}
			})

			t.Run("every truncation is detected", func(t *testing.T) {
				for i := range len(in.data) {
					_, err := io.ReadAll(NewValidatingReader(name, bytes.NewReader(in.data[:i])))
					require.ErrorIs(t, err, blobtypes.ErrValidationFailed)
				}
			})

			t.Run("extension is detected", func(t *testing.T) {
				_, err := io.ReadAll(NewValidatingReader(name, bytes.NewReader(append(bytes.Clone(in.data), extraByte))))
				require.ErrorIs(t, err, blobtypes.ErrValidationFailed)
			})
		})
	}

	t.Run("reads after failure keep failing", func(t *testing.T) {
		r := NewValidatingReader(NameFromData([]byte("Hello world")), bytes.NewReader(nil))
		_, err := io.ReadAll(r)
		require.ErrorIs(t, err, blobtypes.ErrValidationFailed)
		_, err = r.Read(make([]byte, readAfterFailureBuffSize))
		require.ErrorIs(t, err, blobtypes.ErrValidationFailed)
	})

	t.Run("underlying error is propagated", func(t *testing.T) {
		injected := errors.New("injected")
		_, err := io.ReadAll(NewValidatingReader(NameFromData([]byte("Hello world")), iotest.ErrReader(injected)))
		require.ErrorIs(t, err, injected)
	})
}
