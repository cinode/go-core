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

package testvectors

import (
	"github.com/cinode/go-core/internal/cutl"
	"github.com/cinode/go-core/public/base58"
	"github.com/cinode/go-core/public/blob"
)

// DatastoreBlob is a valid blob dataset that can be stored in a datastore
type DatastoreBlob struct {
	// Name of the blob
	Name *blob.Name
	// Data is the dataset to be sent to the Update method of the datastore
	Data []byte
	// Expected is the content of the blob visible after reading the dataset
	// through the public layer (for static blobs - the data itself,
	// for dynamic links - the encrypted link data).
	Expected []byte
}

func b58(s string) []byte {
	ret, err := base58.Decode(s)
	cutl.PanicIfError(err)
	return ret
}

func nameFromString(s string) *blob.Name {
	ret, err := blob.NameFromString(s)
	cutl.PanicIfError(err)
	return ret
}

// DatastoreBlobs contains a set of valid static and dynamic link blobs.
//
// Generated with the testvectors/generator tool (separate module), do not edit
//
//nolint:lll // test data vectors
var DatastoreBlobs = []DatastoreBlob{
{{- range .TestBlobs }}
	{
		nameFromString("{{ .Name }}"),
		b58("{{ .Data }}"),
		b58("{{ .Expected }}"),
	},
{{- end }}
}

// DynamicLinkPropagation contains consecutive versions of the same dynamic link,
// each next one must win over all previous ones when applying the forward
// progress rule.
//
//nolint:lll // test data vectors
var DynamicLinkPropagation = []DatastoreBlob{
{{- range .DynamicLinkPropagationData }}
	{
		nameFromString("{{ .Name }}"),
		b58("{{ .Data }}"),
		b58("{{ .Expected }}"),
	},
{{- end }}
}
