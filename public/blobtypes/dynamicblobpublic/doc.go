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

// Package dynamicblobpublic implements the public-layer part of dynamic blobs.
//
// A dynamic blob is an updatable blob. Its name is derived from the
// publisher's ed25519 public key and a nonce:
//
//	name = scrambledTypeByte || sha256(0x00 || publicKey || nonce)
//
// The public dataset (what public nodes store and exchange) is:
//
//	reserved byte (0x00)
//	ed25519 public key  (32 bytes)
//	nonce               (uint64, big endian)
//	signature           (64 bytes, ed25519)
//	content version     (uint64, big endian)
//	iv                  (1 byte length + bytes)
//	encrypted blob data (until EOF)
//
// The signature covers:
//
//	sha256(0x00 || len(name) || name || contentVersion || len(iv) || iv || encryptedBlobData)
//
// Public nodes can fully validate the dataset without knowing the
// encryption key. When two valid datasets exist for the same blob name,
// GreaterThan gives a deterministic total order (forward progress rule):
// higher content version wins, ties are resolved by comparing
// sha256(signature).
//
// Encryption of the blob data, the key validation block and IV derivation
// belong to the private layer and are not part of this package.
package dynamicblobpublic
