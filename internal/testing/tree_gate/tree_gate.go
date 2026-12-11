// Package tree_gate is what a package whose tests read cohere's tree uses to run those tests apart (#unexpl1,
// #y9x94tc): the skip that closes such a test unless its gate is 1, and the read of which of the package's tests reach
// the one function of its test files that spells the tree's root, which the package's guard holds to its list of
// names. Go's test cache reruns a package whenever a path it read inside the module changes, so a test that reads the
// tree's root reruns its whole package on a new file at the root; gated, the package's other tests read no root and
// replay, and steward runs the gated ones apart, keyed by what they judge (command/steward's
// whole_tree_readers.Readers).
package tree_gate

import (
	"fmt"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// SkipUnlessOpen skips test unless the variable gate names is 1, which opens the tests that read cohere's tree: their
// package runs in Tests with the gate unset, under go's own key, and steward runs them apart with the gate at 1.
func SkipUnlessOpen(test testing.TB, gate string) {
	test.Helper()
	skipUnless(test, gate, os.Getenv(gate))
}

// skipUnless skips test unless value, the gate's, is 1 (SkipUnlessOpen).
func skipUnless(test testing.TB, gate string, value string) {
	test.Helper()
	if value != "1" {
		test.Skip("it reads cohere's tree, which steward runs apart with " + gate + " at 1, keyed by what it reads " +
			"(#y9x94tc)")
	}
}

// NamesUnheld is each way the tests of directory's test files that reach rootHelper, the one function of them that
// spells cohere's root, differ from names, the list steward runs apart with their gate open, each said as a finding:
// a test that reaches it and names leaves out would skip in Tests and never run keyed, and a name no such test has
// would run nothing. Empty when the two agree.
func NamesUnheld(directory string, rootHelper string, names []string) ([]string, error) {
	reaching, readError := TestsReaching(directory, rootHelper)
	if readError != nil {
		return nil, readError
	}
	var found []string
	for _, name := range reaching {
		if !slices.Contains(names, name) {
			found = append(found, fmt.Sprintf("%s reaches %s, which the names leave out, so it would skip in Tests "+
				"and never run keyed", name, rootHelper))
		}
	}
	for _, name := range names {
		if !slices.Contains(reaching, name) {
			found = append(found, fmt.Sprintf("the names hold %s, which no test reaching %s has, so steward would "+
				"run a test that reads no tree, or none", name, rootHelper))
		}
	}
	return found, nil
}

// TestsReaching is the top-level tests of directory's test files whose calls reach rootHelper, sorted: a test reaches
// it when its body, or a function or package variable its body names, through any chain of the test files'
// declarations, names rootHelper. It reads syntax alone, so it errs toward reaching: a name is read as the declaration
// of that name in its package wherever it appears, a local that shadows one included, and a selector's name as every
// method of that name the test files declare. It errs the other way only where no name shows the call: a function
// reached through an interface's method, or a value of a function type handed in from outside the test files. An
// error says the files didn't parse or no test file declares rootHelper, so a guard over the wrong directory fails.
func TestsReaching(directory string, rootHelper string) ([]string, error) {
	paths, globError := filepath.Glob(filepath.Join(directory, "*_test.go"))
	if globError != nil {
		return nil, globError
	}
	graph := declarationGraph{callees: map[string][]string{}}
	fileSet := token.NewFileSet()
	for _, path := range paths {
		file, parseError := parser.ParseFile(fileSet, path, nil, parser.SkipObjectResolution)
		if parseError != nil {
			return nil, parseError
		}
		graph.add(file)
	}
	helpers := graph.declaring(rootHelper)
	if len(helpers) == 0 {
		return nil, fmt.Errorf("no test file of %s declares %s", directory, rootHelper)
	}
	var reaching []string
	for _, declaration := range slices.Sorted(maps.Keys(graph.callees)) {
		_, name, _ := strings.Cut(declaration, ".")
		if !isTestName(name) {
			continue
		}
		if graph.reaches(declaration, helpers) {
			reaching = append(reaching, name)
		}
	}
	slices.Sort(reaching)
	return slices.Compact(reaching), nil
}

// isTestName reports whether name is a top-level test's, as go test reads one: Test, then nothing or a character that
// isn't a lower-case letter. TestMain runs the tests rather than being one.
func isTestName(name string) bool {
	rest, isTest := strings.CutPrefix(name, "Test")
	if !isTest || name == "TestMain" {
		return false
	}
	first, _ := utf8.DecodeRuneInString(rest)
	return rest == "" || !unicode.IsLower(first)
}
