package registry

import (
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/settings/carried_sets"
	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/go_types"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// ruleTypes is the export data of every package outside cohere that the option walks import: the standard
// library, the TypeScript checker and its shims, the modules they need. The walks read cohere's own packages
// from source and these from this product, which the first walk that asks builds in this process's own
// temporary directory, and TestMain removes once the tests have run (#aceh84x).
var ruleTypes = go_types.Product{
	Name:      "lint rules",
	Directory: "../../..",
	Patterns: []string{
		"./internal/typescript_language/rules/...",
		"./internal/typescript_language/registry/testdata/option_decoding",
		"./internal/typescript_language/registry/testdata/option_reads",
	},
}

// TestMain keeps the machine's Go configuration from every go command the tests start, the product's build and each
// walk's go list among them: a Go cache of the process's own with no cache program, no `GOFLAGS` and no go env file
// (own_go_cache). And it removes the lint rules types product once the tests have run, since a plain `go test` has a
// temporary directory that outlives the process.
func TestMain(suite *testing.M) {
	// These tests read the rule sets cohere carries, which a program installs at its start.
	carried_sets.Install()
	goCacheError := own_go_cache.Seal()
	if goCacheError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, goCacheError)
		os.Exit(2)
	}
	code := suite.Run()
	fixtureCopiesError := fixture_copy.Remove()
	if fixtureCopiesError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, fixtureCopiesError)
		os.Exit(2)
	}
	if removeProductsError := go_types.RemoveProducts(); removeProductsError != nil {
		// Ignored: the exit code below says the run failed whether or not this line reaches standard error.
		fmt.Fprintln(os.Stderr, removeProductsError)
		code = max(code, 1)
	}

	os.Exit(code)
}

// ruleExports is ruleTypes found once per test binary.
var ruleExports = sync.OnceValues(ruleTypes.Find)

// loadRules loads the packages matching patterns from moduleRoot with their syntax and types, and fails
// the test on any error in any package read from source, naming each, so a walk never reads a partial tree.
func loadRules(test *testing.T, moduleRoot string, patterns ...string) []*go_types.Package {
	test.Helper()
	exports, ruleExportsError := ruleExports()
	if ruleExportsError != nil {
		test.Fatal(ruleExportsError)
	}
	loaded, loadError := go_types.Load(go_types.Configuration{Directory: moduleRoot, Exports: exports}, patterns...)
	if loadError != nil {
		test.Fatalf("loading %v: %v", patterns, loadError)
	}
	if problems := loaded.ErrorsAnywhere(); len(problems) > 0 {
		for _, problem := range problems {
			test.Log(problem)
		}
		test.Fatalf("%d errors loading %v, so the walk would read a partial tree", len(problems), patterns)
	}
	return loaded.Roots
}
