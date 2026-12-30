/*
Copyright © 2025 Bartłomiej Święcki (byo)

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

package blob

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	"github.com/cinode/go-core/internal/picotestify/assert"
	"github.com/cinode/go-core/internal/picotestify/require"
	"github.com/cinode/go-core/shared/base58"
)

func TestBlobName(t *testing.T) {
	for _, h := range [][]byte{
		{0}, {1}, {2}, {0xFE}, {0xFF},
		{0, 0, 0, 0},
		{1, 2, 3, 4, 5, 6},
		sha256.New().Sum(nil),
	} {
		for _, bt := range []Type{
			{t: 0x00},
			{t: 0x01},
			{t: 0x02},
			{t: 0xFE},
			{t: 0xFF},
		} {
			t.Run(fmt.Sprintf("%v:%v", bt, h), func(t *testing.T) {
				bn, err := NameFromHashAndType(h, bt)
				assert.NoError(t, err)
				assert.NotEmpty(t, bn)
				assert.Greater(t, len(bn.bn), len(h))
				assert.Equal(t, h, bn.Hash())
				assert.Equal(t, bt, bn.Type())

				s := bn.String()
				bn2, err := NameFromString(s)
				require.NoError(t, err)
				require.Equal(t, bn, bn2)
				require.True(t, bn.Equal(bn2))

				b := bn.Bytes()
				bn3, err := NameFromBytes(b)
				require.NoError(t, err)
				require.Equal(t, bn, bn3)
				require.True(t, bn.Equal(bn3))
			})
		}
	}

	_, err := NameFromString("!@#")
	require.ErrorIs(t, err, ErrInvalidBlobName)

	_, err = NameFromString("")
	require.ErrorIs(t, err, ErrInvalidBlobName)

	_, err = NameFromHashAndType(nil, Type{t: 0x00})
	require.ErrorIs(t, err, ErrInvalidBlobName)
}

func TestNameLengthBounds(t *testing.T) {
	// Maximum valid name: 127 bytes of 0xFF encodes to exactly maxNameEncodedLen chars.
	maxBytes := bytes.Repeat([]byte{0xFF}, maxNameBytes)
	maxName, err := NameFromBytes(maxBytes)
	require.NoError(t, err)
	encodedMax := maxName.String()
	require.Equal(t, maxNameEncodedLen, len(encodedMax))

	decodedMax, err := NameFromString(encodedMax)
	require.NoError(t, err)
	require.True(t, maxName.Equal(decodedMax))

	// Maximum valid all-zero name: 127 zero bytes encode to 127 '1's.
	zeroName, err := NameFromBytes(make([]byte, maxNameBytes))
	require.NoError(t, err)
	decodedZero, err := NameFromString(zeroName.String())
	require.NoError(t, err)
	require.True(t, zeroName.Equal(decodedZero))

	// Exact 128-byte minimum (0x01 followed by 127 zero bytes) encodes to 174 chars,
	// passing the string length pre-check and exercising NameFromBytes's upper bound.
	min128 := make([]byte, maxNameBytes+1)
	min128[0] = 0x01
	encodedMin128 := base58.Encode(min128)
	require.Equal(t, maxNameEncodedLen, len(encodedMin128))

	for _, s := range []string{
		// Under/at maxNameEncodedLen but decoding to > maxNameBytes.
		strings.Repeat("1", maxNameBytes+1),
		strings.Repeat("z", maxNameEncodedLen),
		encodedMin128,
		// Over maxNameEncodedLen: rejected immediately before base58.Decode.
		strings.Repeat("1", maxNameEncodedLen+1),
		strings.Repeat("z", maxNameEncodedLen+1),
		strings.Repeat("z", 1_000_000),
		// Non-ASCII and invalid UTF-8 inputs.
		"żółć",
		"\xff",
	} {
		n, err := NameFromString(s)
		require.Nil(t, n)
		require.ErrorIs(t, err, ErrInvalidBlobName)
	}

	// NameFromBytes bounds: empty and > maxNameBytes.
	for _, b := range [][]byte{
		nil,
		{},
		make([]byte, maxNameBytes+1),
	} {
		n, err := NameFromBytes(b)
		require.Nil(t, n)
		require.ErrorIs(t, err, ErrInvalidBlobName)
	}

	// NameFromHashAndType bounds: empty, max (0x7E), and over max (0x7F).
	maxHashName, err := NameFromHashAndType(make([]byte, maxNameBytes-1), Type{t: 0x01})
	require.NoError(t, err)
	require.Equal(t, maxNameBytes, len(maxHashName.Bytes()))

	n, err := NameFromHashAndType(make([]byte, maxNameBytes), Type{t: 0x01})
	require.Nil(t, n)
	require.ErrorIs(t, err, ErrInvalidBlobName)
}
