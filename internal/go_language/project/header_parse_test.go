package project

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	copiedbuild "github.com/system-inc/cohere/internal/go_language/load/build"
)

// bodyMovedHeader is a header go/build's import reader reads and go/parser does not: two imports on one line in
// parentheses. Parsed whole, the file sends go/parser's recovery past the header, to the next statement keyword, and
// then into the import spec loop, which takes a string it lands on in a body as an import path (#7b9japd).
const bodyMovedHeader = "package p\n\nimport (\"os\" \"fmt\")\n\n"

// The builds, the cgo reading and an unbuilt file's reason are read from the header readGoInfo keeps alone, so they
// never move when only a body moves, though go/parser's recovery from a header it rejects walks into the bodies and
// reads a string there as an import, "C" or an internal package (#7b9japd).
func TestBuildsForReadOnlyTheHeaderGoBuildReads(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name string
		// file is the file whose body moves, the one census file named by format, whose `%q` is the body's string.
		file    string
		format  string
		others  map[string]string
		modules []Module
		// strings are the body's strings: the first one recovery would read as an import, the second one no
		// reading of the file names.
		strings [2]string
	}{
		{
			name:    "a go statement's argument read as cgo",
			file:    "native_linux.go",
			format:  bodyMovedHeader + "var x = []string{\"x\", %[1]q}\n\nfunc f() {\n\tgo g(1, %[1]q)\n}\n",
			others:  map[string]string{"main.go": "package p\n"},
			strings: [2]string{"C", "D"},
		},
		{
			name:    "a call's argument after a for statement read as cgo",
			file:    "native_linux.go",
			format:  bodyMovedHeader + "func f() {\n\tfor {\n\t}\n\tg(\"x\", %q)\n}\n",
			others:  map[string]string{"main.go": "package p\n"},
			strings: [2]string{"C", "D"},
		},
		{
			name: "a go statement's argument read as an internal import",
			file: "rules/oracle.go",
			format: "//go:build lintoracle\n\npackage main\n\nimport (\"os\" \"fmt\")\n\n" +
				"func f() {\n\tgo g(1, %q)\n}\n",
			others:  map[string]string{"rules/build_test.go": "package assertions\n"},
			modules: []Module{{Directory: ".", Path: "example.com/adamic"}},
			strings: [2]string{"example.com/cohere/internal/lint/rule", "example.com/cohere/lint/rule"},
		},
	} {
		var spans [2]int
		var importsCReadings [2]bool
		var builds [2][]string
		var unbuilt [2]map[string]string
		for index, bodyString := range testCase.strings {
			files := maps.Clone(testCase.others)
			files[testCase.file] = fmt.Sprintf(testCase.format, bodyString)
			census := censusOf(test, files)
			census.Modules = testCase.modules
			moved := filepath.Join(census.Root, filepath.FromSlash(testCase.file))
			read, readError := readSource(moved, os.ReadFile)
			if readError != nil {
				test.Fatal(readError)
			}
			// The fixture holds the case only while its span ends on the body's first byte, the one that ends
			// readGoInfo's loop over the imports, so all the body but that byte is past it.
			end, whole := copiedbuild.HeaderSpan(read.contents)
			if bodyStart := bytes.Index(read.contents, []byte(")\n\n")) + len(")\n\n"); whole || end != bodyStart+1 {
				test.Fatalf("%s: the header span of %q ends at %d, whole %v, and holds the body", testCase.name,
					read.contents, end, whole)
			}
			spans[index], importsCReadings[index] = end, read.importsC
			builtBy, unbuiltFiles := buildsFor(test, census, testHost, testPorts)
			builds[index] = labels(builtBy)
			unbuilt[index] = map[string]string{}
			for _, each := range unbuiltFiles {
				relative, relativeError := filepath.Rel(census.Root, each.File)
				if relativeError != nil {
					test.Fatal(relativeError)
				}
				unbuilt[index][filepath.ToSlash(relative)] = each.Reason
			}
		}
		if spans[0] != spans[1] {
			test.Fatalf("%s: the header spans end at %d and %d, so more than the body moved", testCase.name, spans[0],
				spans[1])
		}
		if importsCReadings[0] || importsCReadings[1] {
			test.Errorf("%s: the file reads as importing \"C\", %v, which only its body names", testCase.name,
				importsCReadings)
		}
		if !slices.Equal(builds[0], builds[1]) {
			test.Errorf("%s: the builds are %q with %q in the body and %q with %q", testCase.name, builds[0],
				testCase.strings[0], builds[1], testCase.strings[1])
		}
		if !maps.Equal(unbuilt[0], unbuilt[1]) {
			test.Errorf("%s: unbuilt are %v with %q in the body and %v with %q", testCase.name, unbuilt[0],
				testCase.strings[0], unbuilt[1], testCase.strings[1])
		}
	}
}
