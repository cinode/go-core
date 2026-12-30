# go-core

[![Coverage Status](https://coveralls.io/repos/github/cinode/go-core/badge.svg?branch=main)](https://coveralls.io/github/cinode/go-core?branch=main)
[![codecov](https://codecov.io/gh/cinode/go-core/graph/badge.svg)](https://codecov.io/gh/cinode/go-core)

Go implementation of the Cinode protocol core: the pure, deterministic,
cryptographic structure of Cinode blobs, independent of any transport or
storage.

* **Zero dependencies** – the module uses the Go standard library only
  (`go list -m all` prints just `github.com/cinode/go-core`), so the code
  deciding whether a blob is valid can not be affected by third-party code.
* **Transport-agnostic** – nothing here knows how blobs are stored or
  exchanged. Storage and transport implementations live outside of this
  module and plug into the generic interfaces defined here.

## Packages

| Package | Content |
|---|---|
| `public/blob` | Blob identities: `Name` (scrambled type byte + hash, base58 for humans), `Type`, and opaque `Key`, `IV`, `AuthInfo` containers |
| `public/base58` | Base58 encoding |
| `public/blobtypes` | Registry of blob types and shared validation errors |
| `public/blobtypes/static` | Static blobs: name derived from the content hash, validation |
| `public/blobtypes/dynamiclinkpublic` | Dynamic links (public layer): dataset format, ed25519 signatures, validation, deterministic forward-progress ordering |
| `public/datastore` | Concrete `DS` validating every blob on top of a `StorageBackend`, and an in-memory backend |
| `public/datastore/conformance` | Conformance suites for `DS` and `StorageBackend` implementations |
| `testvectors` | Language-independent JSON test vectors and datastore test blobs |

## Test vectors

`testvectors/data` contains JSON vectors (valid and invalid datasets with
the expected results) that can be consumed by implementations in any
language. They are produced by an independent implementation in the nested
module `testvectors/generator`, which is the only place allowed to use an
external dependency (`golang.org/x/crypto`).

## Development

```sh
go test ./...                                             # the core
go list -m all                                            # must print only github.com/cinode/go-core
(cd testvectors/generator && go test ./... && go run .)   # regenerate / check test vectors
./scripts/test-with-real-testify.sh                       # run the tests against testify
```

The dependency policy (standard library allow-list, no OS access even in
tests, no third-party imports) is enforced by `depcheck_test.go`,
golangci-lint (`depguard`, `forbidigo`) and CI.
