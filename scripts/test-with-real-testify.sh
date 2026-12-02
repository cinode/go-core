#!/usr/bin/env bash
#
# Copyright © 2026 Bartłomiej Święcki (byo)
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#
# Runs the go-core test suite against the real github.com/stretchr/testify
# instead of the internal picotestify subset.
#
# go-core must not have any requirement in its go.mod (not even a test-only
# one), and a `replace` can only swap whole modules, not a package inside
# go-core. Thus the swap is done on a throw-away copy of the module:
#
#   1. copy the module (without nested modules) into a temporary directory,
#   2. rewrite imports internal/picotestify/{assert,require} -> testify,
#   3. add testify to the copy's go.mod (optionally pointing it to a local
#      checkout through `replace`, see TESTIFY_REPLACE),
#   4. run `go vet` and `go test` there.
#
# This proves that picotestify stays a compatible subset of testify (same
# names, argument order and semantics used by our tests) and that none of
# our tests pass only because of a picotestify bug.
#
# Environment:
#   TESTIFY_VERSION  testify version to test against (default below)
#   TESTIFY_REPLACE  optional local path to a testify checkout, added as
#                    `replace github.com/stretchr/testify => $TESTIFY_REPLACE`
#   KEEP_TMP=1       keep the temporary copy for inspection

set -euo pipefail

TESTIFY_VERSION="${TESTIFY_VERSION:-v1.12.1}"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if ! grep -qx 'module github.com/cinode/go-core' "$ROOT/go.mod" 2>/dev/null; then
	echo "$ROOT does not look like the go-core module root" >&2
	exit 1
fi
TMP="$(mktemp -d)"
if [[ "${KEEP_TMP:-}" != "1" ]]; then
	trap 'rm -rf "$TMP"' EXIT
else
	echo "Temporary copy kept in $TMP"
fi

# Copy the module, skip VCS data and nested modules (they have their own go.mod)
(
	cd "$ROOT"
	find . -name go.mod -not -path ./go.mod -printf '%h\n' | sed 's#^\./##' >"$TMP/.nested"
	tar --exclude=.git --exclude-from="$TMP/.nested" -cf - .
) | (cd "$TMP" && tar -xf -)
rm -f "$TMP/.nested"

cd "$TMP"

# The dependency policy test (depcheck_test.go) is meaningless here.
# From picotestify only the black-box tests (package *_test) are kept, they
# are compiled against testify (`go vet`), which proves the whole picotestify
# API used there exists in testify with compatible signatures. The suite tests are also run.
# assert/require tests are not run: they check picotestify implementation
# details that intentionally differ from testify (Helper() called also on
# success, invalid Regexp pattern fails instead of panicking).
rm -f depcheck_test.go
find internal/picotestify -name '*.go' -print0 | while IFS= read -r -d '' f; do
	grep -q '^package .*_test$' "$f" || rm "$f"
done

grep -rl --include='*.go' 'github.com/cinode/go-core/internal/picotestify/' . |
	xargs -r sed -i 's#github.com/cinode/go-core/internal/picotestify/#github.com/stretchr/testify/#g'

if grep -rq --include='*.go' 'internal/picotestify' .; then
	echo "Leftover picotestify references:" >&2
	grep -rn --include='*.go' 'internal/picotestify' . >&2
	exit 1
fi

go mod edit -require="github.com/stretchr/testify@${TESTIFY_VERSION}"
if [[ -n "${TESTIFY_REPLACE:-}" ]]; then
	go mod edit -replace="github.com/stretchr/testify=$(cd "$ROOT" && realpath "$TESTIFY_REPLACE")"
fi
go mod tidy

echo "Testing go-core against $(go list -m github.com/stretchr/testify)"
go vet ./...
go test -count=1 "$@" $(go list ./... | grep -vE '/internal/picotestify/(assert|require)$')
