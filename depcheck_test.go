/*
Copyright © 2025 Bartłomiej Święcki (byo)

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

package gocore_test

import (
	"embed"
	"go/parser"
	"go/token"
	"io/fs"
	"strconv"
	"strings"
	"testing"
)

// moduleFiles contains all files of the go-core module.
//
// The '*' pattern recursively embeds every non-hidden file and directory in
// the module root, so new top-level packages are covered automatically.
// Files and directories starting with '.' or '_' are skipped (.git, .github,
// they are not built by go either) and so are directories with their own
// go.mod (nested modules such as testvectors/generator, those are not a part
// of the go-core module graph). The CI no-dependencies job ensures there are
// no other nested modules.
//
//go:embed [^._]*
var moduleFiles embed.FS

const modulePath = "github.com/cinode/go-core"

// Standard library packages allowed in production (non-test) code.
// Adding anything here (especially I/O, OS, unsafe or reflection-heavy
// packages) requires a conscious decision.
var allowedProduction = map[string]bool{
	"bytes":           true,
	"context":         true,
	"crypto/ed25519":  true,
	"crypto/sha256":   true,
	"crypto/subtle":   true,
	"embed":           true,
	"encoding/binary": true,
	"encoding/json":   true,
	"errors":          true,
	"fmt":             true,
	"hash":            true,
	"io":              true,
	"math/big":        true,
	"strings":         true,
	"sync":            true,
}

// Directories with test helpers that are allowed to use the testing package
var testHelperDirs = []string{
	"public/datastore/conformance/",
	"internal/picotestify/",
}

var allowedInTestHelpers = map[string]bool{
	"testing": true,
	"reflect": true,
	"regexp":  true,
	"cmp":     true,
}

// Packages forbidden everywhere, including tests: go-core (and its tests)
// must be pure - no I/O, OS, process or unsafe access.
var forbiddenEverywhere = map[string]bool{
	"net":           true,
	"net/http":      true,
	"os":            true,
	"os/exec":       true,
	"os/signal":     true,
	"path/filepath": true,
	"plugin":        true,
	"runtime/cgo":   true,
	"syscall":       true,
	"unsafe":        true,
}

func isStdlib(p string) bool {
	first, _, _ := strings.Cut(p, "/")
	return !strings.Contains(first, ".")
}

func checkGoMod(t *testing.T) {
	gomod, err := moduleFiles.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gomod), "module "+modulePath+"\n") {
		t.Fatalf("unexpected go.mod content, module %s expected", modulePath)
	}
	for line := range strings.SplitSeq(string(gomod), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "require") {
			t.Errorf("go.mod must not contain any requirements, found: %q", line)
		}
	}
}

func checkImport(t *testing.T, file, imp string) {
	isTest := strings.HasSuffix(file, "_test.go")
	isTestHelper := false
	for _, dir := range testHelperDirs {
		if strings.HasPrefix(file, dir) {
			isTestHelper = true
		}
	}

	switch {
	case forbiddenEverywhere[imp]:
		t.Errorf("%s: import of %q is forbidden in go-core (including tests)", file, imp)
	case imp == modulePath || strings.HasPrefix(imp, modulePath+"/"):
		if !isTest && !isTestHelper && strings.HasPrefix(imp, modulePath+"/internal/picotestify") {
			t.Errorf("%s: test helper %q imported in production code", file, imp)
		}
	case !isStdlib(imp):
		t.Errorf("%s: import of a third-party package %q", file, imp)
	case isTest:
		// Tests may use other standard library packages
	case allowedProduction[imp]:
	case isTestHelper && allowedInTestHelpers[imp]:
	default:
		t.Errorf("%s: import of %q is not allowed in go-core production code", file, imp)
	}
}

func TestDependencyPolicy(t *testing.T) {
	checkGoMod(t)

	fset := token.NewFileSet()
	checkedProduction, checkedTests := 0, 0
	moduleImports := map[string][]string{}
	err := fs.WalkDir(moduleFiles, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") {
			return nil
		}

		data, err := moduleFiles.ReadFile(name)
		if err != nil {
			return err
		}
		f, err := parser.ParseFile(fset, name, data, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			checkImport(t, name, p)
			dir := "."
			if idx := strings.LastIndex(name, "/"); idx != -1 {
				dir = name[:idx]
			}
			shared := dir == "shared" || strings.HasPrefix(dir, "shared/")
			// Tests are not imported by other packages, but shared tests themselves
			// must respect the same isolation rule.
			if (shared || !strings.HasSuffix(name, "_test.go")) && strings.HasPrefix(p, modulePath+"/") {
				moduleImports[dir] = append(moduleImports[dir], strings.TrimPrefix(p, modulePath+"/"))
			}
		}

		if strings.HasSuffix(name, "_test.go") {
			checkedTests++
		} else {
			checkedProduction++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	checkSharedIsolation(t, moduleImports)

	t.Logf("checked %d production and %d test files", checkedProduction, checkedTests)
	if checkedProduction < 30 || checkedTests < 15 {
		t.Fatalf("too few files checked (%d production, %d tests), is the embed pattern correct?",
			checkedProduction, checkedTests)
	}
}

// TestNestedModulesNotEmbedded ensures nested modules are not a part of the
// checked file set (they are allowed to have dependencies).
func TestNestedModulesNotEmbedded(t *testing.T) {
	if _, err := fs.Stat(moduleFiles, "testvectors/generator"); err == nil {
		t.Fatal("testvectors/generator must be a separate module and not be embedded")
	}
	if _, err := fs.Stat(moduleFiles, "testvectors/data"); err != nil {
		t.Fatal("testvectors/data should be embedded")
	}
}

// checkSharedIsolation ensures shared packages (including their tests) never
// depend on the public, private, or publisher layers, directly or through
// other packages. Every layer may import shared packages.
func checkSharedIsolation(t *testing.T, imports map[string][]string) {
	var stack []string
	for pkg := range imports {
		if pkg == "shared" || strings.HasPrefix(pkg, "shared/") {
			stack = append(stack, pkg)
		}
	}
	visited := map[string]bool{}
	for len(stack) > 0 {
		pkg := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if visited[pkg] {
			continue
		}
		visited[pkg] = true
		for _, dep := range imports[pkg] {
			top, _, _ := strings.Cut(dep, "/")
			switch top {
			case "public", "private", "publisher":
				t.Errorf("shared packages must not import public, private, or publisher: %q imports %q", pkg, dep)
			default:
				stack = append(stack, dep)
			}
		}
	}
}
