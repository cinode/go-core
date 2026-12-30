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
	"crypto/sha256"
	"fmt"
	"hash"
	"io"

	"github.com/cinode/go-core/public/blob"
	"github.com/cinode/go-core/public/blobtypes"
	"github.com/cinode/go-core/public/internal/errreader"
)

const (
	// ReservedByteValue is the only accepted value of reserved bytes in the format
	ReservedByteValue byte = 0

	// Domain separation prefixes for data signed with the link's private key.
	// All signatures created with the dynamic link key MUST start with a
	// distinct prefix so that a signature created for one purpose can never be
	// reused for another one.

	// SignaturePrefixLinkData prefixes data signed to authenticate link data (public layer)
	SignaturePrefixLinkData byte = 0x00
	// SignaturePrefixEncryptionKeyGeneration prefixes data signed to derive
	// the encryption key (private layer, kept here to keep all prefixes in one place)
	SignaturePrefixEncryptionKeyGeneration byte = 0x01
)

// Public represents public link static data
//
// That identity corresponds to a single blob name
type Public struct {
	publicKey ed25519.PublicKey
	nonce     uint64
}

// NewPublic creates link's public identity from a public key and a nonce
func NewPublic(publicKey ed25519.PublicKey, nonce uint64) (Public, error) {
	if len(publicKey) != ed25519.PublicKeySize {
		return Public{}, ErrInvalidDynamicLinkPublicKey
	}
	return Public{
		publicKey: bytes.Clone(publicKey),
		nonce:     nonce,
	}, nil
}

// PublicKey returns a copy of link's ed25519 public key
func (d *Public) PublicKey() ed25519.PublicKey { return bytes.Clone(d.publicKey) }

// Nonce returns link's nonce
func (d *Public) Nonce() uint64 { return d.nonce }

// BlobName returns the name of the blob for this public identity
func (d *Public) BlobName() *blob.Name {
	hasher := sha256.New()

	storeByte(hasher, ReservedByteValue)
	storeBuff(hasher, d.publicKey)
	storeUint64(hasher, d.nonce)

	bn, _ := blob.NameFromHashAndType(hasher.Sum(nil), blobtypes.DynamicLink)
	return bn
}

// PublicReader can be used to read publicly available information
// from given public data stream (or validate and stream the data out)
// The data can only be read once due to a streaming nature (it read
// the data on-the-fly from another reader).
type PublicReader struct {
	r         io.Reader
	iv        []byte
	signature []byte
	Public
	contentVersion uint64
}

// ContentVersion returns the version of the link content
func (d *PublicReader) ContentVersion() uint64 { return d.contentVersion }

// IV returns a copy of the initialization vector used to encrypt link data
func (d *PublicReader) IV() []byte { return bytes.Clone(d.iv) }

// Signature returns a copy of the link data signature
func (d *PublicReader) Signature() []byte { return bytes.Clone(d.signature) }

// FromPublicData creates an encrypted dynamic link data (public part) from given io.Reader
//
// Invalid links are rejected - i.e. if there's any error while reading the data
// or when the validation of the link fails for whatever reason.
//
// Note: the signature can only be validated once the whole dataset is read,
// for that reason signature errors are reported while reading from the
// reader returned by GetEncryptedLinkReader or GetPublicDataReader.
func FromPublicData(name *blob.Name, r io.Reader) (*PublicReader, error) {
	dl := PublicReader{
		publicKey: make([]byte, ed25519.PublicKeySize),
		signature: make([]byte, ed25519.SignatureSize),
	}

	// 1. Static data independent from the linked blob

	reserved, err := readByte(r, "reserved byte")
	if err != nil {
		return nil, err
	}
	if reserved != ReservedByteValue {
		return nil, fmt.Errorf(
			"%w: %d, expected 0",
			ErrInvalidDynamicLinkDataReservedByte, reserved,
		)
	}

	err = readBuff(r, dl.publicKey, "public key")
	if err != nil {
		return nil, err
	}

	dl.nonce, err = readUint64(r, "nonce")
	if err != nil {
		return nil, err
	}

	if !dl.BlobName().Equal(name) {
		return nil, ErrInvalidDynamicLinkDataBlobName
	}

	// 2. Structures related to dynamic link data

	err = readBuff(r, dl.signature, "signature")
	if err != nil {
		return nil, err
	}

	// after signature, all bytes from the data stream are used in
	// signature validation
	encryptedLinkDataHasher := dl.toSignDataHasherPrefilled()
	r = io.TeeReader(r, encryptedLinkDataHasher)

	dl.contentVersion, err = readUint64(r, "content version")
	if err != nil {
		return nil, err
	}

	dl.iv, err = readDynamicSizeBuff(r, "iv")
	if err != nil {
		return nil, err
	}

	// Starting from validations at this point, errors are returned while reading.
	// This is to prepare for future improvements when real streaming is
	// introduced where those validations cal only be performed
	// after the whole data is read

	elink, err := func() ([]byte, error) {
		elink, err := io.ReadAll(r)
		if err != nil {
			return nil, err
		}

		if !ed25519.Verify(
			dl.publicKey,
			encryptedLinkDataHasher.Sum(nil),
			dl.signature,
		) {
			return nil, ErrInvalidDynamicLinkDataSignature
		}

		return elink, nil
	}()

	if err != nil {
		dl.r = errreader.New(err)
	} else {
		dl.r = bytes.NewReader(elink)
	}

	return &dl, nil
}

// NewSigned creates new link dataset from already encrypted link data,
// signing it with the private key.
//
// This is the only way to produce a valid public dataset, the encryption
// of link data itself is done outside of the public layer.
func NewSigned(
	privKey ed25519.PrivateKey,
	nonce uint64,
	contentVersion uint64,
	iv []byte,
	encryptedLinkData []byte,
) (*PublicReader, error) {
	if len(privKey) != ed25519.PrivateKeySize {
		return nil, ErrInvalidDynamicLinkPrivateKey
	}
	if len(iv) > MaxDynamicSizeBuffLen {
		return nil, fmt.Errorf("%w: iv", ErrInvalidDynamicLinkDataBlockSize)
	}

	pr := PublicReader{
		// A valid private key always produces a valid public key,
		// Public() returns a fresh copy of the key bytes
		Public: Public{
			publicKey: privKey.Public().(ed25519.PublicKey),
			nonce:     nonce,
		},
		contentVersion: contentVersion,
		iv:             bytes.Clone(iv),
	}

	signatureHasher := pr.toSignDataHasherPrefilled()
	storeUint64(signatureHasher, pr.contentVersion)
	storeDynamicSizeBuff(signatureHasher, pr.iv)
	storeBuff(signatureHasher, encryptedLinkData)

	pr.signature = ed25519.Sign(privKey, signatureHasher.Sum(nil))
	pr.r = bytes.NewReader(bytes.Clone(encryptedLinkData))

	return &pr, nil
}

// GetEncryptedLinkReader returns the reader for the encrypted link data.
//
// The reader can only be taken once. If the signature of the data is invalid,
// the reader will return an error.
func (d *PublicReader) GetEncryptedLinkReader() io.Reader {
	// Sanity check - the reader can only be taken once
	defer func() { d.r = nil }()
	if d.r == nil {
		panic("Reader can only be fetched once") //nolint:forbidigo // API misuse by the caller (programming error)
	}
	return d.r
}

// GetPublicDataReader returns the reader for the whole public dataset
// (the same that FromPublicData consumes).
//
// It consumes the encrypted link reader thus can only be called once.
func (d *PublicReader) GetPublicDataReader() io.Reader {
	// Preamble - static link data
	w := bytes.NewBuffer(nil)

	storeByte(w, ReservedByteValue)
	storeBuff(w, d.publicKey)
	storeUint64(w, d.nonce)

	// Preamble - dynamic link data
	storeBuff(w, d.signature)
	storeUint64(w, d.contentVersion)
	storeDynamicSizeBuff(w, d.iv)

	return io.MultiReader(
		bytes.NewReader(w.Bytes()), // Preamble
		d.GetEncryptedLinkReader(), // Main link data
	)
}

func (d *PublicReader) toSignDataHasherPrefilled() hash.Hash {
	h := sha256.New()

	storeByte(h, SignaturePrefixLinkData)
	storeDynamicSizeBuff(h, d.BlobName().Bytes())

	return h
}

// GreaterThan implements the forward progress rule: it returns true if this
// link dataset should replace d2.
//
// The order is total and deterministic for datasets of the same blob name:
// a higher content version wins, equal versions are ordered by sha256 of
// the signature.
func (d *PublicReader) GreaterThan(d2 *PublicReader) bool {
	// First step - compare versions
	if d.contentVersion > d2.contentVersion {
		return true
	}
	if d.contentVersion < d2.contentVersion {
		return false
	}

	// Second step - compare hashed signatures.

	hs1 := sha256.Sum256(d.signature)
	hs2 := sha256.Sum256(d2.signature)

	return bytes.Compare(hs1[:], hs2[:]) > 0
}
