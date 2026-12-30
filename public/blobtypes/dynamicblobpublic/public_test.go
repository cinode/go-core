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

package dynamicblobpublic

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	math_rand "math/rand"
	"sort"
	"testing"
	"testing/iotest"

	"github.com/cinode/go-core/internal/picotestify/require"
	"github.com/cinode/go-core/public/blob"
	"github.com/cinode/go-core/public/blobtypes"
)

type testBlob struct {
	priv  ed25519.PrivateKey
	nonce uint64
}

func newTestBlob(t *testing.T) *testBlob {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	var nonce [8]byte
	_, err = rand.Read(nonce[:])
	require.NoError(t, err)
	return &testBlob{priv: priv, nonce: uint64(nonce[0])<<56 | uint64(nonce[7])}
}

func (l *testBlob) public(t *testing.T) Public {
	t.Helper()
	p, err := NewPublic(l.priv.Public().(ed25519.PublicKey), l.nonce)
	require.NoError(t, err)
	return p
}

func (l *testBlob) name(t *testing.T) *blob.Name {
	t.Helper()
	p := l.public(t)
	return p.BlobName()
}

func (l *testBlob) sign(t *testing.T, version uint64, data []byte) *PublicReader {
	t.Helper()
	iv := make([]byte, 24)
	_, err := rand.Read(iv)
	require.NoError(t, err)
	pr, err := NewSigned(l.priv, l.nonce, version, iv, data)
	require.NoError(t, err)
	return pr
}

func (l *testBlob) dataset(t *testing.T, version uint64, data []byte) []byte {
	t.Helper()
	ds, err := io.ReadAll(l.sign(t, version, data).GetPublicDataReader())
	require.NoError(t, err)
	return ds
}

func TestNewPublic(t *testing.T) {
	_, err := NewPublic(make([]byte, ed25519.PublicKeySize-1), 0)
	require.ErrorIs(t, err, ErrInvalidDynamicBlobPublicKey)
	require.ErrorIs(t, err, blobtypes.ErrValidationFailed)

	key := make([]byte, ed25519.PublicKeySize)
	p, err := NewPublic(key, 1234)
	require.NoError(t, err)
	require.Equal(t, uint64(1234), p.Nonce())
	require.Equal(t, ed25519.PublicKey(key), p.PublicKey())

	// Must keep own copy of the key
	key[0] = 1
	require.NotEqual(t, ed25519.PublicKey(key), p.PublicKey())

	bn := p.BlobName()
	require.Equal(t, blobtypes.DynamicBlob, bn.Type())

	p2, err := NewPublic(make([]byte, ed25519.PublicKeySize), 1235)
	require.NoError(t, err)
	require.False(t, bn.Equal(p2.BlobName()))
}

func TestNewSigned(t *testing.T) {
	l := newTestBlob(t)

	t.Run("invalid private key", func(t *testing.T) {
		_, err := NewSigned(l.priv[:10], l.nonce, 0, nil, nil)
		require.ErrorIs(t, err, ErrInvalidDynamicBlobPrivateKey)
	})

	t.Run("iv too large", func(t *testing.T) {
		_, err := NewSigned(l.priv, l.nonce, 0, make([]byte, MaxDynamicSizeBuffLen+1), nil)
		require.ErrorIs(t, err, ErrInvalidDynamicBlobDataBlockSize)
	})

	t.Run("max iv size", func(t *testing.T) {
		pr, err := NewSigned(l.priv, l.nonce, 0, make([]byte, MaxDynamicSizeBuffLen), nil)
		require.NoError(t, err)
		pr2, err := FromPublicData(l.name(t), pr.GetPublicDataReader())
		require.NoError(t, err)
		_, err = io.ReadAll(pr2.GetEncryptedBlobDataReader())
		require.NoError(t, err)
	})

	t.Run("accessors", func(t *testing.T) {
		iv := []byte{1, 2, 3}
		pr, err := NewSigned(l.priv, l.nonce, 77, iv, []byte("data"))
		require.NoError(t, err)
		require.Equal(t, uint64(77), pr.ContentVersion())
		require.Equal(t, iv, pr.IV())
		require.Len(t, pr.Signature(), ed25519.SignatureSize)
		require.True(t, pr.BlobName().Equal(l.name(t)))
		require.Equal(t, l.nonce, pr.Nonce())

		// Input buffers must not be referenced
		iv[0] = 0xFF
		require.Equal(t, []byte{1, 2, 3}, pr.IV())

		// Returned buffers must be copies
		pr.IV()[0] = 0xFF
		pr.Signature()[0] ^= 0xFF
		pr2, err := FromPublicData(l.name(t), pr.GetPublicDataReader())
		require.NoError(t, err)
		data, err := io.ReadAll(pr2.GetEncryptedBlobDataReader())
		require.NoError(t, err)
		require.Equal(t, []byte("data"), data)
	})
}

func TestFromPublicData(t *testing.T) {
	t.Run("Ensure we don't crash on truncated data", func(t *testing.T) {
		for i := range 1000 {
			data := make([]byte, i)
			db, err := FromPublicData(&blob.Name{}, bytes.NewReader(data))
			require.ErrorIs(t, err, ErrInvalidDynamicBlobData)
			require.Nil(t, db)
		}
	})

	t.Run("Every truncation of a valid dataset is rejected", func(t *testing.T) {
		l := newTestBlob(t)
		data := l.dataset(t, 0, []byte("Hello world"))
		for i := range len(data) {
			db, err := FromPublicData(l.name(t), bytes.NewReader(data[:i]))
			if err == nil {
				_, err = io.ReadAll(db.GetEncryptedBlobDataReader())
			}
			require.ErrorIs(t, err, ErrInvalidDynamicBlobData, i)
		}
	})

	t.Run("Every single bit flip of a valid dataset is rejected", func(t *testing.T) {
		l := newTestBlob(t)
		data := l.dataset(t, 0, []byte("Hello world"))
		for i := range len(data) * 8 {
			corrupted := bytes.Clone(data)
			corrupted[i/8] ^= 1 << (i % 8)
			db, err := FromPublicData(l.name(t), bytes.NewReader(corrupted))
			if err == nil {
				_, err = io.ReadAll(db.GetEncryptedBlobDataReader())
			}
			require.ErrorIs(t, err, ErrInvalidDynamicBlobData, i)
		}
	})

	t.Run("Do not accept the blob if reserved byte is not zero", func(t *testing.T) {
		data := []byte{0xFF, 0, 0, 0}
		db, err := FromPublicData(&blob.Name{}, bytes.NewReader(data))
		require.ErrorIs(t, err, ErrInvalidDynamicBlobData)
		require.ErrorIs(t, err, ErrInvalidDynamicBlobDataReservedByte)
		require.Nil(t, db)
	})

	t.Run("Do not accept too large iv block", func(t *testing.T) {
		l := newTestBlob(t)
		data := l.dataset(t, 0, nil)
		ivLenOffset := 1 + ed25519.PublicKeySize + 8 + ed25519.SignatureSize + 8
		data[ivLenOffset] = 0x80
		db, err := FromPublicData(l.name(t), bytes.NewReader(data))
		require.ErrorIs(t, err, ErrInvalidDynamicBlobDataBlockSize)
		require.Nil(t, db)
	})

	t.Run("fail when reading blob data", func(t *testing.T) {
		l := newTestBlob(t)
		// Non-empty blob data, otherwise no read error could be injected
		// while reading the encrypted blob data
		data := l.dataset(t, 0, []byte("Hello world, this is encrypted blob data"))

		injectedErr := errors.New("test")

		for validBytes := range data {
			t.Run(fmt.Sprint(validBytes), func(t *testing.T) {
				rdr := io.MultiReader(
					bytes.NewReader(data[:validBytes]),
					iotest.ErrReader(injectedErr),
				)

				db, err := FromPublicData(l.name(t), rdr)
				if err == nil {
					// Error is not returned directly from the method but
					// will appear later while trying to read the blob data
					_, err = io.ReadAll(db.GetEncryptedBlobDataReader())
					require.ErrorIs(t, err, injectedErr)
				} else {
					require.ErrorIs(t, err, injectedErr)
					require.Nil(t, db)
				}
			})
		}
	})

	t.Run("valid blob serialization and deserialization", func(t *testing.T) {
		l := newTestBlob(t)
		pr := l.sign(t, 12, []byte("Hello"))

		db2, err := FromPublicData(l.name(t), pr.GetPublicDataReader())
		require.NoError(t, err)
		require.Equal(t, l.priv.Public().(ed25519.PublicKey), db2.PublicKey())
		require.Equal(t, l.nonce, db2.Nonce())
		require.Equal(t, uint64(12), db2.ContentVersion())
		require.Equal(t, pr.IV(), db2.IV())
		require.Equal(t, pr.Signature(), db2.Signature())

		data, err := io.ReadAll(db2.GetEncryptedBlobDataReader())
		require.NoError(t, err)
		require.Equal(t, []byte("Hello"), data)
	})

	t.Run("invalid signature", func(t *testing.T) {
		// Valid signature can only be created by the owner of the private key
		// If the signature does not match, there's an indication that someone tries
		// to fake signature expecting validating nodes to accept it
		l := newTestBlob(t)
		pr := l.sign(t, 0, nil)
		pr.signature[len(pr.signature)/2] ^= 0x01 // Flipping just a single bit in the signature

		db2, err := FromPublicData(l.name(t), pr.GetPublicDataReader())
		require.NoError(t, err)

		_, err = io.ReadAll(db2.GetEncryptedBlobDataReader())
		require.ErrorIs(t, err, ErrInvalidDynamicBlobData)
		require.ErrorIs(t, err, ErrInvalidDynamicBlobDataSignature)
	})

	t.Run("signature from a different key", func(t *testing.T) {
		// Attacker re-signs the data with own key but keeps the victim's public key
		victim := newTestBlob(t)
		attacker := newTestBlob(t)
		attacker.nonce = victim.nonce

		data := attacker.dataset(t, 1000, []byte("evil"))
		copy(data[1:], victim.priv.Public().(ed25519.PublicKey))

		db, err := FromPublicData(victim.name(t), bytes.NewReader(data))
		require.NoError(t, err)
		_, err = io.ReadAll(db.GetEncryptedBlobDataReader())
		require.ErrorIs(t, err, ErrInvalidDynamicBlobDataSignature)
	})

	t.Run("invalid blob name", func(t *testing.T) {
		// The blob data itself can be correct, but the authenticity is also
		// validated through the blob name.
		keyPair1 := newTestBlob(t)
		keyPair2 := newTestBlob(t)
		keyPair2.nonce = keyPair1.nonce

		nonce1 := newTestBlob(t)
		nonce2 := &testBlob{priv: nonce1.priv, nonce: nonce1.nonce + 1}

		for _, d := range []struct {
			db1  *testBlob
			db2  *testBlob
			name string
		}{
			// changing key pair must generate different blob name.
			// Otherwise one could potentially reuse existing blob name
			// and swap out to own key pair
			{name: "key pair mismatch", db1: keyPair1, db2: keyPair2},
			{name: "nonce mismatch", db1: nonce1, db2: nonce2},
		} {
			t.Run(d.name, func(t *testing.T) {
				db1data := d.db1.dataset(t, 0, nil)

				db3, err := FromPublicData(d.db2.name(t), bytes.NewReader(db1data))
				require.ErrorIs(t, err, ErrInvalidDynamicBlobData)
				require.ErrorIs(t, err, ErrInvalidDynamicBlobDataBlobName)
				require.Nil(t, db3)

				// Just as a sanity check - with correct blob name it must work
				db4, err := FromPublicData(d.db1.name(t), bytes.NewReader(db1data))
				require.NoError(t, err)
				require.NotNil(t, db4)
			})
		}
	})
}

func TestGetEncryptedBlobDataReaderOnlyOnce(t *testing.T) {
	l := newTestBlob(t)
	pr := l.sign(t, 0, nil)
	_ = pr.GetEncryptedBlobDataReader()
	require.Panics(t, func() { pr.GetEncryptedBlobDataReader() })
}

func TestGreaterThan(t *testing.T) {
	const testSize = 100
	const versions = 10
	const reSortingCount = 10

	blobs := make([]*PublicReader, testSize)

	{
		// Generate dataset, blobs will have the same blob name different contents,
		// versions do overlap
		baseBlob := newTestBlob(t)

		for i := range testSize {
			data := make([]byte, 16)
			_, err := rand.Read(data)
			require.NoError(t, err)

			pr := baseBlob.sign(t, uint64(i%versions), data)

			db, err := FromPublicData(baseBlob.name(t), pr.GetPublicDataReader())
			require.NoError(t, err)

			blobs[i] = db
		}
	}

	// Sort blobs, if the order is not deterministic (strict ordering),
	// there may be a panic or infinite loop here,
	// both cases will be caught by test runtime
	sort.Slice(blobs, func(i, j int) bool {
		return blobs[j].GreaterThan(blobs[i])
	})

	// Check elements in the sorter blobs array
	for i := 1; i < len(blobs); i++ {
		require.True(t, blobs[i].GreaterThan(blobs[i-1]))
		require.False(t, blobs[i-1].GreaterThan(blobs[i]))

		// Versions must be deterministically ordered
		require.GreaterOrEqual(t, blobs[i].contentVersion, blobs[i-1].contentVersion)
	}

	// Irreflexive
	for _, l := range blobs {
		require.False(t, l.GreaterThan(l))
	}

	// Try sorting the array multiple times, the result must always be the same
	rnd := math_rand.New(math_rand.NewSource(int64(blobs[0].nonce)))

	for range reSortingCount {
		blobsCopy := make([]*PublicReader, len(blobs))
		copy(blobsCopy, blobs)

		rnd.Shuffle(len(blobsCopy), func(i, j int) { blobsCopy[i], blobsCopy[j] = blobsCopy[j], blobsCopy[i] })

		require.NotEqual(t, blobs, blobsCopy)

		sort.Slice(blobsCopy, func(i, j int) bool {
			return blobsCopy[j].GreaterThan(blobsCopy[i])
		})

		require.Equal(t, blobs, blobsCopy)
	}
}

func TestPublicReaderGetPublicDataReader(t *testing.T) {
	l := newTestBlob(t)
	pr := l.sign(t, 0, []byte("Hello world"))

	data, err := io.ReadAll(pr.GetPublicDataReader())
	require.NoError(t, err)

	pr2, err := FromPublicData(pr.BlobName(), bytes.NewReader(data))
	require.NoError(t, err)

	data2, err := io.ReadAll(pr2.GetPublicDataReader())
	require.NoError(t, err)

	require.Equal(t, data2, data)
}

func FuzzFromPublicData(f *testing.F) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		f.Fatal(err)
	}
	pr, err := NewSigned(priv, 1, 2, []byte{1, 2, 3}, []byte("seed"))
	if err != nil {
		f.Fatal(err)
	}
	name := pr.BlobName()
	seed, err := io.ReadAll(pr.GetPublicDataReader())
	if err != nil {
		f.Fatal(err)
	}
	f.Add(seed)
	f.Add([]byte{})
	f.Add([]byte{0})

	f.Fuzz(func(t *testing.T, data []byte) {
		db, err := FromPublicData(name, bytes.NewReader(data))
		if err != nil {
			if !errors.Is(err, blobtypes.ErrValidationFailed) {
				t.Fatalf("unexpected error type: %v", err)
			}
			return
		}
		_, err = io.ReadAll(db.GetEncryptedBlobDataReader())
		if err == nil && !bytes.Equal(data, seed) {
			t.Fatalf("accepted a dataset different from the only validly signed one")
		}
	})
}
