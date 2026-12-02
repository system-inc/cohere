package load_analyzed

import (
	"maps"
	"path/filepath"
	"sync"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/check/checker"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/load/load_testing"
)

// Each analyzed package carries its module, as go/packages' NeedModule gave it, so a rule that reads pass.Module, as
// the utils-folder rule does, reads the module the package is in, the one beside it a pattern names included. clean
// is loaded as load's own tests load it, with its census, in a load of this test's own, since the analysis lets go of
// the dependencies' syntax.
func TestAnAnalyzerReadsEachPackagesModule(test *testing.T) {
	test.Parallel()

	root := writtenFixture(test, load_testing.FixtureFiles)
	census, censusError := load_testing.GoFilesUnder(filepath.Join(root, "clean"))
	if censusError != nil {
		test.Fatal(censusError)
	}
	clean, loadError := load.Packages(filepath.Join(root, "clean"), []string{"./...", "example.com/outside"},
		load_testing.CleanEnvironment, census)
	if loadError != nil {
		test.Fatalf("loading the fixtures: %v", loadError)
	}
	var lock sync.Mutex
	modules := map[string]string{}
	reader := &analysis.Analyzer{
		Name: "modulereader",
		Doc:  "modulereader records each package's module path.",
		Run: func(pass *analysis.Pass) (any, error) {
			lock.Lock()
			defer lock.Unlock()
			if pass.Module != nil {
				modules[pass.Pkg.Path()] = pass.Module.Path
			}
			return nil, nil
		},
	}
	_, analyzeError := checker.Analyze([]*analysis.Analyzer{reader}, clean.Packages, nil)
	if analyzeError != nil {
		test.Fatal(analyzeError)
	}
	want := map[string]string{
		"example.com/clean/p":      "example.com/clean",
		"example.com/clean/p_test": "example.com/clean",
		"example.com/clean/plain":  "example.com/clean",
		"example.com/clean/q":      "example.com/clean",
		"example.com/clean/tagged": "example.com/clean",
		"example.com/outside":      "example.com/outside",
	}
	if !maps.Equal(modules, want) {
		test.Fatalf("want the modules\n%v\ngot\n%v", want, modules)
	}
}
