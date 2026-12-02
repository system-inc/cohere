package load_analyzed

import (
	"fmt"
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/printf"

	"github.com/system-inc/cohere/internal/go_language/check/checker"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/load/load_testing"
)

// Every declaration of net and os/user that reaches C comes without it, functions without their bodies and
// package-level variables without their initial values, so an analyzer that walks every expression of the
// dependencies for its facts, as printf does, finishes on each, where the faked package "C" would stop it.
func TestPrintfFinishesOverNetAndOsUserForLinux(test *testing.T) {
	test.Parallel()

	root := writtenFixture(test, load_testing.CgoFixtureFiles())
	// A load of its own, which no other test reads, since the analysis lets go of the dependencies' syntax.
	linux, loadError := load.Packages(filepath.Join(root, "linux"), []string{"./..."}, load_testing.CgoEnvironment,
		nil)
	if loadError != nil {
		test.Fatalf("loading the linux fixture: %v", loadError)
	}
	// A copy whose panic is its error, so a body the load left in fails this test and not the whole binary.
	recovering := *printf.Analyzer
	recovering.Run = func(pass *analysis.Pass) (result any, runError error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				runError = fmt.Errorf("it panicked with %v", recovered)
			}
		}()
		return printf.Analyzer.Run(pass)
	}
	graph, analyzeError := checker.Analyze([]*analysis.Analyzer{&recovering}, linux.Packages, nil)
	if analyzeError != nil {
		test.Fatal(analyzeError)
	}
	ran := 0
	for action := range graph.All() {
		ran++
		if action.Err != nil {
			test.Errorf("%s did not finish on %s: %v", action.Analyzer.Name, action.Package.ID, action.Err)
		}
	}
	if ran < 2 {
		test.Fatalf("printf ran on %d packages, want it on the dependencies too", ran)
	}
}
