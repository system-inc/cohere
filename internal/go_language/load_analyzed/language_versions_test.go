package load_analyzed

import (
	"go/types"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/loopclosure"
	"golang.org/x/tools/go/analysis/passes/printf"

	"github.com/system-inc/cohere/internal/go_language/check/checker"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/load/load_testing"
)

// The standard library is in no module, so it is checked at the go command's language version too, and printf's
// search for wrappers through interface methods, gated on go1.26, runs over it: testing.TB's printf-shaped methods
// carry the wrapper facts the importer of testing reads. Checked with no version, every file of testing read as of
// unknown version under x/tools v0.53, the gate stayed shut, and no method of the interface carried one.
func TestTheStandardLibraryIsCheckedAtTheGoCommandsLanguage(test *testing.T) {
	test.Parallel()
	directory := filepath.Join(load_testing.ExtractedArchive(test, "no_module.txtar"), "module")
	environment := []string{"GOWORK=off"}
	answer, answerError := load.ReadGoEnvironment(directory, environment, nil, nil)
	if answerError != nil {
		test.Fatal(answerError)
	}
	loaded, loadError := load.PackagesCached(directory, []string{"./..."}, environment, nil,
		load.Caching{GoEnvironment: answer})
	if loadError != nil {
		test.Fatal(loadError)
	}
	if len(loaded.Packages) != 1 {
		test.Fatalf("want the one package to analyze, got %d", len(loaded.Packages))
	}
	reaches := loaded.Packages[0]
	load_testing.RequireFileVersions(test, reaches, "go1.27")
	testingPackage := reaches.Imports["testing"]
	if testingPackage == nil || testingPackage.Module != nil {
		test.Fatalf("want testing imported, in no module, got %+v", testingPackage)
	}
	load_testing.RequireFileVersions(test, testingPackage, answer.ToolchainLanguage())

	graph, analyzeError := checker.Analyze([]*analysis.Analyzer{printf.Analyzer}, loaded.Packages, nil)
	if analyzeError != nil {
		test.Fatal(analyzeError)
	}
	var wrappers []string
	for _, action := range graph.Roots {
		if action.Err != nil {
			test.Fatalf("printf did not finish on %s: %v", action.Package.ID, action.Err)
		}
		for _, fact := range action.AllObjectFacts() {
			if method, isMethod := fact.Object.(*types.Func); isMethod &&
				strings.HasPrefix(method.FullName(), "(testing.TB).") {
				wrappers = append(wrappers, method.FullName())
			}
		}
	}
	for _, want := range []string{"(testing.TB).Errorf", "(testing.TB).Logf"} {
		found := false
		for _, wrapper := range wrappers {
			found = found || wrapper == want
		}
		if !found {
			test.Errorf("want printf's wrapper fact on %s, got the facts on testing.TB %q", want, wrappers)
		}
	}
}

// A module whose go.mod has no go line, as a go.work may use, is listed with no go version, and checked at go1.16, as
// cmd/go compiles and vets it, so its file is known to share one variable across a loop's iterations, and loopclosure
// reports the goroutine that captures it, as go vet does. Checked with no version, the file read as of unknown version
// under x/tools v0.53, and loopclosure judged nothing.
func TestAModuleWithNoGoLineIsCheckedAtGo116(test *testing.T) {
	test.Parallel()
	directory := load_testing.ExtractedArchive(test, "no_go_line.txtar")
	loaded, loadError := load.Packages(directory, []string{"example.com/legacy"},
		[]string{"GOWORK=" + filepath.Join(directory, "go.work")}, nil)
	if loadError != nil {
		test.Fatal(loadError)
	}
	if len(loaded.Packages) != 1 {
		test.Fatalf("want the one package to analyze, got %d", len(loaded.Packages))
	}
	legacy := loaded.Packages[0]
	if legacy.Module == nil || legacy.Module.GoVersion != "" {
		test.Fatalf("want legacy listed in a module with no go version, got %+v", legacy.Module)
	}
	load_testing.RequireFileVersions(test, legacy, "go1.16")

	graph, analyzeError := checker.Analyze([]*analysis.Analyzer{loopclosure.Analyzer}, loaded.Packages, nil)
	if analyzeError != nil {
		test.Fatal(analyzeError)
	}
	var found []string
	for _, action := range graph.Roots {
		if action.Err != nil {
			test.Fatalf("loopclosure did not finish on %s: %v", action.Package.ID, action.Err)
		}
		for _, diagnostic := range action.Diagnostics {
			found = append(found, action.Package.Fset.Position(diagnostic.Pos).String()+": "+diagnostic.Message)
		}
	}
	// go vet's own words for the fixture: legacy/legacy.go:8:8: loop variable value captured by func literal.
	want := filepath.Join(directory, "legacy", "legacy.go") + ":8:8: loop variable value captured by func literal"
	if len(found) != 1 || found[0] != want {
		test.Fatalf("want loopclosure's one finding\n%s\ngot\n%q", want, found)
	}
}
