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
	"embed"
	"encoding/json"
	"strings"

	"github.com/cinode/go-core/internal/cutl"
)

//go:embed data/*
var testVectorsData embed.FS

// TestCases contains all embedded test cases, sorted by name
var TestCases = loadTestCases("data")

// loadTestCases recursively loads test cases from given embedded directory,
// in lexical order of paths
func loadTestCases(dir string) []*TestCase {
	entries, err := testVectorsData.ReadDir(dir)
	cutl.PanicIfError(err)

	var testCases []*TestCase
	for _, e := range entries {
		path := dir + "/" + e.Name()

		switch {
		case e.IsDir():
			testCases = append(testCases, loadTestCases(path)...)
		case strings.HasSuffix(path, ".json"):
			testCases = append(testCases, loadTestCase(path))
		}
	}
	return testCases
}

func loadTestCase(path string) *TestCase {
	data, err := testVectorsData.ReadFile(path)
	cutl.PanicIfError(err)

	testCase := TestCase{}

	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	cutl.PanicIfError(dec.Decode(&testCase))

	testCase.Details = strings.Join(testCase.DetailsLines, "\n")

	return &testCase
}

// TestCasesByName contains all embedded test cases indexed by their names
var TestCasesByName = func() map[string]*TestCase {
	testCasesByName := make(map[string]*TestCase)
	for _, tc := range TestCases {
		testCasesByName[tc.Name] = tc
	}
	return testCasesByName
}()

// FS returns the raw embedded JSON files (rooted at "data")
func FS() embed.FS { return testVectorsData }
