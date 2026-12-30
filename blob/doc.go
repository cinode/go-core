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

// Package blob contains the most basic primitives of the cinode protocol:
// blob names and blob types, and opaque containers for keys, IVs and
// update authorization data.
//
// A blob name is a short byte sequence (encoded as base58 for humans) that
// identifies a blob and at the same time carries enough information to
// cryptographically validate the blob's content without any secret keys.
// The first byte of the name is the blob type XOR-ed with all hash bytes
// ("scrambled type byte"), the rest of the name is the type-specific hash.
package blob
