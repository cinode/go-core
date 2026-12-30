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

// Command generator regenerates test vectors hosted in the testvectors package.
//
// It is a separate go module so that it can use third-party libraries
// (golang.org/x/crypto for XChaCha20) without adding any dependency to the
// main go-core module.
//
// Usage (from the testvectors/generator directory):
//
//	go run . [-out ..]
package main

import (
	"flag"
	"fmt"
	"os"
)

// outDir is the testvectors directory, data/ and datastore_blobs.go are written there
var outDir = ".."

func generateAll() {
	generateJSONTestVectorsForDynamicLinks()
	generateDatastoreBlobs()
}

func main() {
	flag.StringVar(&outDir, "out", outDir, "output directory (the testvectors package directory)")
	flag.Parse()

	generateAll()

	fmt.Fprintln(os.Stdout, "Test vectors generated in", outDir)
}
