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

package dynamiclinkpublic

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

type testLink struct {
	priv  ed25519.PrivateKey
	nonce uint64
}

func newTestLink(t *testing.T) *testLink {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	var nonce [8]byte
	_, err = rand.Read(nonce[:])
	require.NoError(t, err)
	return &testLink{priv: priv, nonce: uint64(nonce[0])<<56 | uint64(nonce[7])}
}

func (l *testLink) public(t *testing.T) Public {
	t.Helper()
	p, err := NewPublic(l.priv.Public().(ed25519.PublicKey), l.nonce)
	require.NoError(t, err)
	return p
}

func (l *testLink) name(t *testing.T) *blob.Name {
	t.Helper()
	p := l.public(t)
	return p.BlobName()
}

func (l *testLink) sign(t *testing.T, version uint64, data []byte) *PublicReader {
	t.Helper()
	iv := make([]byte, 24)
	_, err := rand.Read(iv)
	require.NoError(t, err)
	pr, err := NewSigned(l.priv, l.nonce, version, iv, data)
	require.NoError(t, err)
	return pr
}

func (l *testLink) dataset(t *testing.T, version uint64, data []byte) []byte {
	t.Helper()
	ds, err := io.ReadAll(l.sign(t, version, data).GetPublicDataReader())
	require.NoError(t, err)
	return ds
}

func TestNewPublic(t *testing.T) {
	_, err := NewPublic(make([]byte, ed25519.PublicKeySize-1), 0)
	require.ErrorIs(t, err, ErrInvalidDynamicLinkPublicKey)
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
	require.Equal(t, blobtypes.DynamicLink, bn.Type())

	p2, err := NewPublic(make([]byte, ed25519.PublicKeySize), 1235)
	require.NoError(t, err)
	require.False(t, bn.Equal(p2.BlobName()))
}

func TestNewSigned(t *testing.T) {
	l := newTestLink(t)

	t.Run("invalid private key", func(t *testing.T) {
		_, err := NewSigned(l.priv[:10], l.nonce, 0, nil, nil)
		require.ErrorIs(t, err, ErrInvalidDynamicLinkPrivateKey)
	})

	t.Run("iv too large", func(t *testing.T) {
		_, err := NewSigned(l.priv, l.nonce, 0, make([]byte, MaxDynamicSizeBuffLen+1), nil)
		require.ErrorIs(t, err, ErrInvalidDynamicLinkDataBlockSize)
	})

	t.Run("max iv size", func(t *testing.T) {
		pr, err := NewSigned(l.priv, l.nonce, 0, make([]byte, MaxDynamicSizeBuffLen), nil)
		require.NoError(t, err)
		pr2, err := FromPublicData(l.name(t), pr.GetPublicDataReader())
		require.NoError(t, err)
		_, err = io.ReadAll(pr2.GetEncryptedLinkReader())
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
		data, err := io.ReadAll(pr2.GetEncryptedLinkReader())
		require.NoError(t, err)
		require.Equal(t, []byte("data"), data)
	})
}

func TestFromPublicData(t *testing.T) {
	t.Run("Ensure we don't crash on truncated data", func(t *testing.T) {
		for i := range 1000 {
			data := make([]byte, i)
			dl, err := FromPublicData(&blob.Name{}, bytes.NewReader(data))
			require.ErrorIs(t, err, ErrInvalidDynamicLinkData)
			require.Nil(t, dl)
		}
	})

	t.Run("Every truncation of a valid dataset is rejected", func(t *testing.T) {
		l := newTestLink(t)
		data := l.dataset(t, 0, []byte("Hello world"))
		for i := range len(data) {
			dl, err := FromPublicData(l.name(t), bytes.NewReader(data[:i]))
			if err == nil {
				_, err = io.ReadAll(dl.GetEncryptedLinkReader())
			}
			require.ErrorIs(t, err, ErrInvalidDynamicLinkData, i)
		}
	})

	t.Run("Every single bit flip of a valid dataset is rejected", func(t *testing.T) {
		l := newTestLink(t)
		data := l.dataset(t, 0, []byte("Hello world"))
		for i := range len(data) * 8 {
			corrupted := bytes.Clone(data)
			corrupted[i/8] ^= 1 << (i % 8)
			dl, err := FromPublicData(l.name(t), bytes.NewReader(corrupted))
			if err == nil {
				_, err = io.ReadAll(dl.GetEncryptedLinkReader())
			}
			require.ErrorIs(t, err, ErrInvalidDynamicLinkData, i)
		}
	})

	t.Run("Do not accept the link if reserved byte is not zero", func(t *testing.T) {
		data := []byte{0xFF, 0, 0, 0}
		dl, err := FromPublicData(&blob.Name{}, bytes.NewReader(data))
		require.ErrorIs(t, err, ErrInvalidDynamicLinkData)
		require.ErrorIs(t, err, ErrInvalidDynamicLinkDataReservedByte)
		require.Nil(t, dl)
	})

	t.Run("Do not accept too large iv block", func(t *testing.T) {
		l := newTestLink(t)
		data := l.dataset(t, 0, nil)
		ivLenOffset := 1 + ed25519.PublicKeySize + 8 + ed25519.SignatureSize + 8
		data[ivLenOffset] = 0x80
		dl, err := FromPublicData(l.name(t), bytes.NewReader(data))
		require.ErrorIs(t, err, ErrInvalidDynamicLinkDataBlockSize)
		require.Nil(t, dl)
	})

	t.Run("fail when reading link data", func(t *testing.T) {
		l := newTestLink(t)
		// Non-empty link data, otherwise no read error could be injected
		// while reading the encrypted link data
		data := l.dataset(t, 0, []byte("Hello world, this is encrypted link data"))

		injectedErr := errors.New("test")

		for validBytes := range data {
			t.Run(fmt.Sprint(validBytes), func(t *testing.T) {
				rdr := io.MultiReader(
					bytes.NewReader(data[:validBytes]),
					iotest.ErrReader(injectedErr),
				)

				dl, err := FromPublicData(l.name(t), rdr)
				if err == nil {
					// Error is not returned directly from the method but
					// will appear later while trying to read the link data
					_, err = io.ReadAll(dl.GetEncryptedLinkReader())
					require.ErrorIs(t, err, injectedErr)
				} else {
					require.ErrorIs(t, err, injectedErr)
					require.Nil(t, dl)
				}
			})
		}
	})

	t.Run("valid link serialization and deserialization", func(t *testing.T) {
		l := newTestLink(t)
		pr := l.sign(t, 12, []byte("Hello"))

		dl2, err := FromPublicData(l.name(t), pr.GetPublicDataReader())
		require.NoError(t, err)
		require.Equal(t, l.priv.Public().(ed25519.PublicKey), dl2.PublicKey())
		require.Equal(t, l.nonce, dl2.Nonce())
		require.Equal(t, uint64(12), dl2.ContentVersion())
		require.Equal(t, pr.IV(), dl2.IV())
		require.Equal(t, pr.Signature(), dl2.Signature())

		data, err := io.ReadAll(dl2.GetEncryptedLinkReader())
		require.NoError(t, err)
		require.Equal(t, []byte("Hello"), data)
	})

	t.Run("invalid signature", func(t *testing.T) {
		// Valid signature can only be created by the owner of the private key
		// If the signature does not match, there's an indication that someone tries
		// to fake signature expecting validating nodes to accept it
		l := newTestLink(t)
		pr := l.sign(t, 0, nil)
		pr.signature[len(pr.signature)/2] ^= 0x01 // Flipping just a single bit in the signature

		dl2, err := FromPublicData(l.name(t), pr.GetPublicDataReader())
		require.NoError(t, err)

		_, err = io.ReadAll(dl2.GetEncryptedLinkReader())
		require.ErrorIs(t, err, ErrInvalidDynamicLinkData)
		require.ErrorIs(t, err, ErrInvalidDynamicLinkDataSignature)
	})

	t.Run("signature from a different key", func(t *testing.T) {
		// Attacker re-signs the data with own key but keeps the victim's public key
		victim := newTestLink(t)
		attacker := newTestLink(t)
		attacker.nonce = victim.nonce

		data := attacker.dataset(t, 1000, []byte("evil"))
		copy(data[1:], victim.priv.Public().(ed25519.PublicKey))

		dl, err := FromPublicData(victim.name(t), bytes.NewReader(data))
		require.NoError(t, err)
		_, err = io.ReadAll(dl.GetEncryptedLinkReader())
		require.ErrorIs(t, err, ErrInvalidDynamicLinkDataSignature)
	})

	t.Run("invalid blob name", func(t *testing.T) {
		// The link data itself can be correct, but the authenticity is also
		// validated through the blob name.
		keyPair1 := newTestLink(t)
		keyPair2 := newTestLink(t)
		keyPair2.nonce = keyPair1.nonce

		nonce1 := newTestLink(t)
		nonce2 := &testLink{priv: nonce1.priv, nonce: nonce1.nonce + 1}

		for _, d := range []struct {
			dl1  *testLink
			dl2  *testLink
			name string
		}{
			// changing key pair must generate different blob name.
			// Otherwise one could potentially reuse existing blob name
			// and swap out to own key pair
			{name: "key pair mismatch", dl1: keyPair1, dl2: keyPair2},
			{name: "nonce mismatch", dl1: nonce1, dl2: nonce2},
		} {
			t.Run(d.name, func(t *testing.T) {
				dl1data := d.dl1.dataset(t, 0, nil)

				dl3, err := FromPublicData(d.dl2.name(t), bytes.NewReader(dl1data))
				require.ErrorIs(t, err, ErrInvalidDynamicLinkData)
				require.ErrorIs(t, err, ErrInvalidDynamicLinkDataBlobName)
				require.Nil(t, dl3)

				// Just as a sanity check - with correct blob name it must work
				dl4, err := FromPublicData(d.dl1.name(t), bytes.NewReader(dl1data))
				require.NoError(t, err)
				require.NotNil(t, dl4)
			})
		}
	})
}

func TestGetEncryptedLinkReaderOnlyOnce(t *testing.T) {
	l := newTestLink(t)
	pr := l.sign(t, 0, nil)
	_ = pr.GetEncryptedLinkReader()
	require.Panics(t, func() { pr.GetEncryptedLinkReader() })
}

func TestGreaterThan(t *testing.T) {
	const testSize = 100
	const versions = 10
	const reSortingCount = 10

	links := make([]*PublicReader, testSize)

	{
		// Generate dataset, links will have the same blob name different contents,
		// versions do overlap
		baseLink := newTestLink(t)

		for i := range testSize {
			data := make([]byte, 16)
			_, err := rand.Read(data)
			require.NoError(t, err)

			pr := baseLink.sign(t, uint64(i%versions), data)

			dl, err := FromPublicData(baseLink.name(t), pr.GetPublicDataReader())
			require.NoError(t, err)

			links[i] = dl
		}
	}

	// Sort links, if the order is not deterministic (strict ordering),
	// there may be a panic or infinite loop here,
	// both cases will be caught by test runtime
	sort.Slice(links, func(i, j int) bool {
		return links[j].GreaterThan(links[i])
	})

	// Check elements in the sorter links array
	for i := 1; i < len(links); i++ {
		require.True(t, links[i].GreaterThan(links[i-1]))
		require.False(t, links[i-1].GreaterThan(links[i]))

		// Versions must be deterministically ordered
		require.GreaterOrEqual(t, links[i].contentVersion, links[i-1].contentVersion)
	}

	// Irreflexive
	for _, l := range links {
		require.False(t, l.GreaterThan(l))
	}

	// Try sorting the array multiple times, the result must always be the same
	rnd := math_rand.New(math_rand.NewSource(int64(links[0].nonce)))

	for range reSortingCount {
		linksCopy := make([]*PublicReader, len(links))
		copy(linksCopy, links)

		rnd.Shuffle(len(linksCopy), func(i, j int) { linksCopy[i], linksCopy[j] = linksCopy[j], linksCopy[i] })

		require.NotEqual(t, links, linksCopy)

		sort.Slice(linksCopy, func(i, j int) bool {
			return linksCopy[j].GreaterThan(linksCopy[i])
		})

		require.Equal(t, links, linksCopy)
	}
}

func TestPublicReaderGetPublicDataReader(t *testing.T) {
	l := newTestLink(t)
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
		dl, err := FromPublicData(name, bytes.NewReader(data))
		if err != nil {
			if !errors.Is(err, blobtypes.ErrValidationFailed) {
				t.Fatalf("unexpected error type: %v", err)
			}
			return
		}
		_, err = io.ReadAll(dl.GetEncryptedLinkReader())
		if err == nil && !bytes.Equal(data, seed) {
			t.Fatalf("accepted a dataset different from the only validly signed one")
		}
	})
}
