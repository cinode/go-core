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

// Package static implements the public-layer logic of static blobs.
//
// A static blob is immutable, its name is built from the sha256 hash
// of the blob content (which in cinode is always the ciphertext, the
// public layer never sees plaintext):
//
//	name = scrambledTypeByte || sha256(content)
//
// Validation only requires recomputing the hash, no keys are needed.
package static

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"hash"
	"io"

	"github.com/cinode/go-core/blob"
	"github.com/cinode/go-core/blobtypes"
)

// HashSize is the size of the hash part of a static blob name
const HashSize = sha256.Size

// NewHasher returns the hash function used to name static blobs
func NewHasher() hash.Hash { return sha256.New() }

// NameFromHash builds static blob name from an already computed content hash
func NameFromHash(h []byte) (*blob.Name, error) {
	if len(h) != HashSize {
		return nil, blob.ErrInvalidBlobName
	}
	return blob.NameFromHashAndType(h, blobtypes.Static)
}

// NameFromData computes the name of a static blob with given content
func NameFromData(data []byte) *blob.Name {
	h := sha256.Sum256(data)
	n, err := blob.NameFromHashAndType(h[:], blobtypes.Static)
	if err != nil {
		// Can not happen - hash size is always valid
		panic(err) //nolint:forbidigo // unreachable: sha256 hash size is always valid
	}
	return n
}

// NameFromReader computes the name of a static blob with content read from r
func NameFromReader(r io.Reader) (*blob.Name, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return nil, err
	}
	return NameFromHash(h.Sum(nil))
}

// Validate checks whether given data is a valid content of a static blob
// with given name.
func Validate(name *blob.Name, data []byte) error {
	if name.Type() != blobtypes.Static {
		return blobtypes.ErrUnknownBlobType
	}
	h := sha256.Sum256(data)
	if subtle.ConstantTimeCompare(h[:], name.Hash()) != 1 {
		return blobtypes.ErrValidationFailed
	}
	return nil
}

type validatingReader struct {
	r        io.Reader
	hasher   hash.Hash
	expected []byte
	failed   bool
}

func (v *validatingReader) Read(b []byte) (int, error) {
	if v.failed {
		return 0, blobtypes.ErrValidationFailed
	}

	n, err := v.r.Read(b)
	v.hasher.Write(b[:n])

	if err == io.EOF && !bytes.Equal(v.expected, v.hasher.Sum(nil)) {
		v.failed = true
		return n, blobtypes.ErrValidationFailed
	}

	return n, err
}

// NewValidatingReader wraps given reader with a reader that checks the
// static blob content while it is being read.
//
// The validation result can only be known once the whole content is read.
// If the data does not match the blob name, the final Read call returns
// blobtypes.ErrValidationFailed instead of io.EOF. Consumers must therefore
// treat the data as untrusted until io.EOF is received.
func NewValidatingReader(name *blob.Name, r io.Reader) io.Reader {
	return &validatingReader{
		r:        r,
		hasher:   sha256.New(),
		expected: name.Hash(),
	}
}
