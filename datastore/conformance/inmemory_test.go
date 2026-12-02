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

package conformance_test

import (
	"testing"

	"github.com/cinode/go-core/datastore"
	"github.com/cinode/go-core/datastore/conformance"
)

func TestInMemoryDatastore(t *testing.T) {
	conformance.RunDatastoreTests(t, func(t *testing.T) datastore.DS {
		return datastore.InMemory()
	})
}

func TestInMemoryStorageBackend(t *testing.T) {
	conformance.RunStorageBackendTests(t, func(t *testing.T) datastore.StorageBackend {
		return datastore.NewMemoryStorageBackend()
	})
}

func TestDatastoreOverMemoryBackend(t *testing.T) {
	conformance.RunDatastoreTests(t, func(t *testing.T) datastore.DS {
		return datastore.New(datastore.NewMemoryStorageBackend())
	})
}
