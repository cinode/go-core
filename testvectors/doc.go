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

// Package testvectors contains language-independent conformance test vectors
// for the cinode public layer (and the private-layer part of dynamic links).
//
// The vectors are stored as JSON files under data/ and embedded into the
// package. Implementations in other languages can consume the JSON files
// directly. Each test case states whether the dataset must be accepted by
// the public layer (ValidPublicly - without encryption keys) and by the
// private layer (ValidPrivately - with the encryption key, decrypting to
// DecryptedDataset).
//
// Additionally the package exposes a small set of blobs used by datastore
// conformance tests (DatastoreBlobs, DynamicLinkPropagation).
package testvectors
