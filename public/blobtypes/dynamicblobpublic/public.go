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

	// Domain separation prefixes for data signed with the blob's private key.
	// All signatures created with the dynamic blob key MUST start with a
	// distinct prefix so that a signature created for one purpose can never be
	// reused for another one.

	// SignaturePrefixBlobData prefixes data signed to authenticate blob data (public layer)
	SignaturePrefixBlobData byte = 0x00
	// SignaturePrefixEncryptionKeyGeneration prefixes data signed to derive
	// the encryption key (private layer, kept here to keep all prefixes in one place)
	SignaturePrefixEncryptionKeyGeneration byte = 0x01
)

// Public represents public blob static data
//
// That identity corresponds to a single blob name
type Public struct {
	publicKey ed25519.PublicKey
	nonce     uint64
}

// NewPublic creates blob's public identity from a public key and a nonce
func NewPublic(publicKey ed25519.PublicKey, nonce uint64) (Public, error) {
	if len(publicKey) != ed25519.PublicKeySize {
		return Public{}, ErrInvalidDynamicBlobPublicKey
	}
	return Public{
		publicKey: bytes.Clone(publicKey),
		nonce:     nonce,
	}, nil
}

// PublicKey returns a copy of blob's ed25519 public key
func (d *Public) PublicKey() ed25519.PublicKey { return bytes.Clone(d.publicKey) }

// Nonce returns blob's nonce
func (d *Public) Nonce() uint64 { return d.nonce }

// BlobName returns the name of the blob for this public identity
func (d *Public) BlobName() *blob.Name {
	hasher := sha256.New()

	storeByte(hasher, ReservedByteValue)
	storeBuff(hasher, d.publicKey)
	storeUint64(hasher, d.nonce)

	bn, _ := blob.NameFromHashAndType(hasher.Sum(nil), blobtypes.DynamicBlob)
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

// ContentVersion returns the version of the blob content
func (d *PublicReader) ContentVersion() uint64 { return d.contentVersion }

// IV returns a copy of the initialization vector used to encrypt blob data
func (d *PublicReader) IV() []byte { return bytes.Clone(d.iv) }

// Signature returns a copy of the blob data signature
func (d *PublicReader) Signature() []byte { return bytes.Clone(d.signature) }

// FromPublicData creates an encrypted dynamic blob data (public part) from given io.Reader
//
// Invalid blobs are rejected - i.e. if there's any error while reading the data
// or when the validation of the blob fails for whatever reason.
//
// Note: the signature can only be validated once the whole dataset is read,
// for that reason signature errors are reported while reading from the
// reader returned by GetEncryptedBlobDataReader or GetPublicDataReader.
func FromPublicData(name *blob.Name, r io.Reader) (*PublicReader, error) {
	db := PublicReader{
		publicKey: make([]byte, ed25519.PublicKeySize),
		signature: make([]byte, ed25519.SignatureSize),
	}

	// 1. Static data independent from the blob content

	reserved, err := readByte(r, "reserved byte")
	if err != nil {
		return nil, err
	}
	if reserved != ReservedByteValue {
		return nil, fmt.Errorf(
			"%w: %d, expected 0",
			ErrInvalidDynamicBlobDataReservedByte, reserved,
		)
	}

	err = readBuff(r, db.publicKey, "public key")
	if err != nil {
		return nil, err
	}

	db.nonce, err = readUint64(r, "nonce")
	if err != nil {
		return nil, err
	}

	if !db.BlobName().Equal(name) {
		return nil, ErrInvalidDynamicBlobDataBlobName
	}

	// 2. Structures related to dynamic blob data

	err = readBuff(r, db.signature, "signature")
	if err != nil {
		return nil, err
	}

	// after signature, all bytes from the data stream are used in
	// signature validation
	encryptedBlobDataHasher := db.toSignDataHasherPrefilled()
	r = io.TeeReader(r, encryptedBlobDataHasher)

	db.contentVersion, err = readUint64(r, "content version")
	if err != nil {
		return nil, err
	}

	db.iv, err = readDynamicSizeBuff(r, "iv")
	if err != nil {
		return nil, err
	}

	// Starting from validations at this point, errors are returned while reading.
	// This is to prepare for future improvements when real streaming is
	// introduced where those validations cal only be performed
	// after the whole data is read

	eblob, err := func() ([]byte, error) {
		eblob, err := io.ReadAll(r)
		if err != nil {
			return nil, err
		}

		if !ed25519.Verify(
			db.publicKey,
			encryptedBlobDataHasher.Sum(nil),
			db.signature,
		) {
			return nil, ErrInvalidDynamicBlobDataSignature
		}

		return eblob, nil
	}()

	if err != nil {
		db.r = errreader.New(err)
	} else {
		db.r = bytes.NewReader(eblob)
	}

	return &db, nil
}

// NewSigned creates new blob dataset from already encrypted blob data,
// signing it with the private key.
//
// This is the only way to produce a valid public dataset, the encryption
// of blob data itself is done outside of the public layer.
func NewSigned(
	privKey ed25519.PrivateKey,
	nonce uint64,
	contentVersion uint64,
	iv []byte,
	encryptedBlobData []byte,
) (*PublicReader, error) {
	if len(privKey) != ed25519.PrivateKeySize {
		return nil, ErrInvalidDynamicBlobPrivateKey
	}
	if len(iv) > MaxDynamicSizeBuffLen {
		return nil, fmt.Errorf("%w: iv", ErrInvalidDynamicBlobDataBlockSize)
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
	storeBuff(signatureHasher, encryptedBlobData)

	pr.signature = ed25519.Sign(privKey, signatureHasher.Sum(nil))
	pr.r = bytes.NewReader(bytes.Clone(encryptedBlobData))

	return &pr, nil
}

// GetEncryptedBlobDataReader returns the reader for the encrypted blob data.
//
// The reader can only be taken once. If the signature of the data is invalid,
// the reader will return an error.
func (d *PublicReader) GetEncryptedBlobDataReader() io.Reader {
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
// It consumes the encrypted blob data reader thus can only be called once.
func (d *PublicReader) GetPublicDataReader() io.Reader {
	// Preamble - static blob data
	w := bytes.NewBuffer(nil)

	storeByte(w, ReservedByteValue)
	storeBuff(w, d.publicKey)
	storeUint64(w, d.nonce)

	// Preamble - dynamic blob data
	storeBuff(w, d.signature)
	storeUint64(w, d.contentVersion)
	storeDynamicSizeBuff(w, d.iv)

	return io.MultiReader(
		bytes.NewReader(w.Bytes()),     // Preamble
		d.GetEncryptedBlobDataReader(), // Main blob data
	)
}

func (d *PublicReader) toSignDataHasherPrefilled() hash.Hash {
	h := sha256.New()

	storeByte(h, SignaturePrefixBlobData)
	storeDynamicSizeBuff(h, d.BlobName().Bytes())

	return h
}

// GreaterThan implements the forward progress rule: it returns true if this
// blob dataset should replace d2.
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
