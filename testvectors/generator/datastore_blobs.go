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

package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"go/format"
	"os"
	"path/filepath"
	"text/template"

	"github.com/cinode/go-core/internal/cutl"
	"github.com/cinode/go-core/public/base58"
)

type blobData struct {
	Name     string
	Data     string
	Expected string
}

func staticBlob(data string) blobData {
	content := []byte(data)
	hash := sha256.Sum256(content)

	// Independent implementation of the blob name: type byte (0x01 - static)
	// xor-ed with all hash bytes, followed by the hash
	name := append([]byte{0x01}, hash[:]...)
	for _, b := range hash {
		name[0] ^= b
	}

	return blobData{
		Name:     base58.Encode(name),
		Data:     base58.Encode(content),
		Expected: base58.Encode(content),
	}
}

func dynamicBlob(data string, version uint64, seed int) blobData {
	baseSeed := []byte{
		byte((seed >> 8) & 0xff), byte(seed & 0xff),
		// That's some random byte sequence, fixed here to ensure we're regenerating the same dataset
		0x7b, 0x7c, 0x99, 0x35, 0x7f, 0xed, 0x93, 0xd3,
	}

	pseudoRandBuffer := []byte{}
	for i := range byte(5) {
		h := sha256.Sum256(append([]byte{i}, baseSeed...))
		pseudoRandBuffer = append(pseudoRandBuffer, h[:]...)
	}

	// Same consumption of the random stream as the reference publisher:
	// ed25519 seed followed by the nonce
	privKey := ed25519.NewKeyFromSeed(pseudoRandBuffer[:ed25519.SeedSize])
	nonce := binary.BigEndian.Uint64(pseudoRandBuffer[ed25519.SeedSize:])
	content := []byte(data)

	dataset, name, _, _ := genAll(gp{
		privKey:        &privKey,
		nonce:          &nonce,
		contentVersion: &version,
		blobData:       &content,
	})

	// Encrypted blob data follows the header:
	// reserved(1) + pubKey(32) + nonce(8) + signature(64) + version(8) + ivLen(1) + iv
	const ivLenOffset = 1 + ed25519.PublicKeySize + 8 + ed25519.SignatureSize + 8
	eblob := dataset[ivLenOffset+1+int(dataset[ivLenOffset]):]

	return blobData{
		Name:     base58.Encode(name),
		Data:     base58.Encode(dataset),
		Expected: base58.Encode(eblob),
	}
}

//go:embed datastore_blobs.go.tpl
var datastoreBlobsTemplate string

func generateDatastoreBlobsCode() []byte {
	tmpl := template.Must(template.New("datastore_blobs").Parse(datastoreBlobsTemplate))

	buf := bytes.NewBuffer(nil)
	err := tmpl.Execute(buf, map[string]any{
		"TestBlobs": []blobData{
			staticBlob("Test"),
			staticBlob("Test1"),
			staticBlob(""),
			dynamicBlob("Test", 0, 0),
			dynamicBlob("Test1", 1, 1),
			dynamicBlob("", 2, 2),
		},
		"DynamicBlobPropagationData": []blobData{
			dynamicBlob("Test1", 10000, 999),
			dynamicBlob("Test2", 20000, 999),
			dynamicBlob("Test3", 20000, 999),
		},
	})
	cutl.PanicIfError(err)

	code, err := format.Source(buf.Bytes())
	cutl.PanicIfError(err)

	return code
}

func generateDatastoreBlobs() {
	err := os.WriteFile(filepath.Join(outDir, "datastore_blobs.go"), generateDatastoreBlobsCode(), 0o644)
	cutl.PanicIfError(err)
}
