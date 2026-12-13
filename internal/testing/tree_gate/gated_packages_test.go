package tree_gate

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/repository"
)

// gatedModule is a module whose test files call SkipUnlessOpen every way a file can name this package and a gate: by
// its own name and a constant of a package it imports, under a name the import gives it and a constant of a package
// whose clause names it apart from its directory, by a dot import and a constant of the file's own package, an
// external test package's, which its internal package declares otherwise, and by a string literal, twice. Beside them
// are a call whose gate is read from the environment and one naming a constant spelled as a sum, each no constant
// string, and the calls that are none of this package's: this package's own test file, calling it by its bare name; a
// package of another path that is also named tree_gate; and a fixture below testdata. Its registry holds a gated
// entry by an imported constant, one by a constant of its own package, and one with no gate.
var gatedModule = map[string]string{
	"internal/testing/tree_gate/tree_gate.go": "package tree_gate\n",
	"internal/testing/tree_gate/own_test.go": `package tree_gate

import "testing"

func TestOwn(test *testing.T) { SkipUnlessOpen(test, "COHERE_OWN_TREE_TESTS") }
`,
	"gated/tree_tests/tree_tests.go": "package tree_tests\n\nconst Gate = \"COHERE_GATED_TREE_TESTS\"\n",
	"gated/gated_test.go": `package gated

import (
	"testing"

	"github.com/system-inc/cohere/gated/tree_tests"
	"github.com/system-inc/cohere/internal/testing/tree_gate"
)

func TestReadsTheTree(test *testing.T) { tree_gate.SkipUnlessOpen(test, tree_tests.Gate) }
`,
	"gated/testdata/fixture_test.go": `package fixture

import (
	"testing"

	"github.com/system-inc/cohere/internal/testing/tree_gate"
)

func TestFixture(test *testing.T) { tree_gate.SkipUnlessOpen(test, "COHERE_FIXTURE_TREE_TESTS") }
`,
	"renamed/names/names.go": "package tree_names\n\nconst (\n\tOther = \"COHERE_OTHER\"\n\tGate  = " +
		"\"COHERE_RENAMED_TREE_TESTS\"\n)\n",
	"renamed/renamed_test.go": `package renamed

import (
	"testing"

	gate "github.com/system-inc/cohere/internal/testing/tree_gate"
	"github.com/system-inc/cohere/renamed/names"
)

func TestReadsTheTree(test *testing.T) { gate.SkipUnlessOpen(test, tree_names.Gate) }
`,
	"local/local.go": "package local\n\nconst gate = \"COHERE_INTERNAL_PACKAGES\"\n",
	"local/local_test.go": `package local_test

import (
	"testing"

	. "github.com/system-inc/cohere/internal/testing/tree_gate"
)

const gate = "COHERE_LOCAL_TREE_TESTS"

func TestReadsTheTree(test *testing.T) { SkipUnlessOpen(test, gate) }
`,
	"literal/literal_test.go": `package literal

import (
	"testing"

	"github.com/system-inc/cohere/internal/testing/tree_gate"
)

func TestReadsTheTree(test *testing.T) { tree_gate.SkipUnlessOpen(test, "COHERE_LITERAL_TREE_TESTS") }

func TestReadsItAgain(test *testing.T) { tree_gate.SkipUnlessOpen(test, "COHERE_LITERAL_TREE_TESTS") }
`,
	"unresolved/unresolved_test.go": `package unresolved

import (
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/testing/tree_gate"
)

const computed = "COHERE_" + "COMPUTED"

func TestFromTheEnvironment(test *testing.T) { tree_gate.SkipUnlessOpen(test, os.Getenv("COHERE_GATE")) }

func TestComputed(test *testing.T) { tree_gate.SkipUnlessOpen(test, computed) }
`,
	"other/other_test.go": `package other

import (
	"testing"

	"example.com/tree_gate"
)

func TestOther(test *testing.T) { tree_gate.SkipUnlessOpen(test, "COHERE_OTHER_TREE_TESTS") }
`,
	"registry/reader.go": `package registry

import gated_tree_tests "github.com/system-inc/cohere/gated/tree_tests"

const literalGate = "COHERE_LITERAL_TREE_TESTS"

var Readers = []Reader{
	{Directory: "gated", Gate: gated_tree_tests.Gate},
	{Directory: "ungated"},
	{Directory: "literal", Gate: literalGate},
}
`,
}

// plantedModule is files written into a directory of the test's own, its root.
func plantedModule(test *testing.T, files map[string]string) string {
	test.Helper()
	module := test.TempDir()
	for name, contents := range files {
		path := filepath.Join(module, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o600); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return module
}

// Every call of SkipUnlessOpen a test file makes through the name it imports this package by is read with its gate,
// each package and gate once, whichever way the file names them; a gate that reads as no constant string is said by
// its file; and a call that is none of this package's, or no test's, is not read.
func TestEveryCallOpeningAGateIsReadWithItsGate(test *testing.T) {
	test.Parallel()
	module := plantedModule(test, gatedModule)
	opened, unresolved, openedError := Opened(module, repository.OurTestFiles(test, module))
	if openedError != nil {
		test.Fatal(openedError)
	}
	want := []GatedPackage{
		{Directory: "gated", Gate: "COHERE_GATED_TREE_TESTS"},
		{Directory: "literal", Gate: "COHERE_LITERAL_TREE_TESTS"},
		{Directory: "local", Gate: "COHERE_LOCAL_TREE_TESTS"},
		{Directory: "renamed", Gate: "COHERE_RENAMED_TREE_TESTS"},
	}
	if !slices.Equal(opened, want) {
		test.Errorf("the calls read as %v, want %v", opened, want)
	}
	if len(unresolved) != 2 || !strings.Contains(unresolved[0], "unresolved_test.go") ||
		!strings.Contains(unresolved[0], `os.Getenv("COHERE_GATE")`) ||
		!strings.Contains(unresolved[1], "computed, which reads as no constant string") {
		test.Errorf("the gates read as no constant string were said %q, want the environment's and the sum's",
			unresolved)
	}
}

// The registry's gated entries are read in its order, each gate resolved, and an entry with no gate is left out.
func TestTheRegistrysGatedEntriesAreReadInOrder(test *testing.T) {
	test.Parallel()
	module := plantedModule(test, gatedModule)
	registered, registeredError := Registered(module, filepath.Join(module, "registry", "reader.go"))
	if registeredError != nil {
		test.Fatal(registeredError)
	}
	want := []GatedPackage{
		{Directory: "gated", Gate: "COHERE_GATED_TREE_TESTS"},
		{Directory: "literal", Gate: "COHERE_LITERAL_TREE_TESTS"},
	}
	if !slices.Equal(registered, want) {
		test.Errorf("the registry read as %v, want %v", registered, want)
	}
}

// A registry the reading can't follow is refused in words naming what it found, never read as fewer entries.
func TestARegistryItCantReadIsRefused(test *testing.T) {
	test.Parallel()
	for source, refusal := range map[string]string{
		"package registry\n":                                            "declares no Readers",
		"package registry\n\nvar Readers = readers()\n":                 "is no list literal",
		"package registry\n\nvar Readers = []Reader{entry}\n":           "its 1, that is no literal",
		"package registry\n\nvar Readers = []Reader{{Directory: name}}": "whose Directory is no string literal",
		"package registry\n\nvar Readers = []Reader{{Directory: \"a\", Gate: gate()}}": "entry of a names the gate " +
			"gate(), which reads as no constant string",
		"package registry\n\nvar Readers = []Reader{}\n\nvar Readers = []Reader{}\n": "declares Readers twice",
	} {
		module := plantedModule(test, map[string]string{"reader.go": source})
		_, registeredError := Registered(module, filepath.Join(module, "reader.go"))
		if registeredError == nil || !strings.Contains(registeredError.Error(), refusal) {
			test.Errorf("the registry %q was refused as %v, want %q", source, registeredError, refusal)
		}
	}
}

// The two sides are held to each other both ways: a package opened that the list holds no entry of with its gate, or
// holds twice, and an entry no call opens, are each said by the package, the gate and the side it is missing from;
// sides that agree say nothing.
func TestTheGatedPackagesAndTheListAreHeldBothWays(test *testing.T) {
	test.Parallel()
	gated := GatedPackage{Directory: "gated", Gate: "COHERE_GATED_TREE_TESTS"}
	literal := GatedPackage{Directory: "literal", Gate: "COHERE_LITERAL_TREE_TESTS"}
	if found := Unheld([]GatedPackage{gated, literal}, []GatedPackage{literal, gated}); len(found) != 0 {
		test.Errorf("sides that agree were refused: %q", found)
	}
	moved := GatedPackage{Directory: "literal", Gate: "COHERE_MOVED_TREE_TESTS"}
	found := Unheld([]GatedPackage{gated, literal}, []GatedPackage{gated, gated, moved})
	want := []string{
		"literal's tests skip unless COHERE_LITERAL_TREE_TESTS is 1, and the list of whole tree readers holds no " +
			"entry of literal with that gate, so they skip in Tests and run nowhere: add one",
		"the list of whole tree readers holds 2 entries of gated with the gate COHERE_GATED_TREE_TESTS, want one",
		"the list of whole tree readers' entry of literal names the gate COHERE_MOVED_TREE_TESTS, and no test " +
			"file of literal calls SkipUnlessOpen with it, so its keyed run would run tests that never read the gate",
	}
	if !slices.Equal(found, want) {
		test.Errorf("sides off every way said %q, want %q", found, want)
	}
}
