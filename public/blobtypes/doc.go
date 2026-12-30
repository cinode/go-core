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

// Package blobtypes lists all blob types known to the public layer and the
// generic validation errors shared by all of them.
//
// Type-specific logic lives in sub-packages:
//   - staticpublic: content-addressed blobs (name = sha256 of the content)
//   - dynamicblobpublic: signed, updatable blobs (name derived from ed25519 public key and nonce)
package blobtypes
