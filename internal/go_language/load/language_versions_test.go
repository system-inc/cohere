package load

import (
	"go/types"
	"go/version"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/loopclosure"
	"golang.org/x/tools/go/analysis/passes/printf"
	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/txtar"

	"github.com/system-inc/cohere/internal/go_language/check/checker"
)

// The language version a package in no module is checked at is the go command's, read off its `GOVERSION` as go env
// reports it: a release, a development toolchain's and one built with experiments each name their minor version, and
// an answer that names none gives none, as go/packages' gocommand.GoVersion reads the same go's release tags.
func TestTheToolchainLanguageIsTheGoCommandsMinorVersion(test *testing.T) {
	test.Parallel()
	cases := map[string]string{
		"go1.26.1":                             "go1.26",
		"go1.27":                               "go1.27",
		"go1.28rc1":                            "go1.28",
		"go1.27.4 X:jsonv2":                    "go1.27",
		"devel go1.28-6e4b1e3d Tue Dec 1 2026": "go1.28",
		"":                                     "",
		"devel":                                "",
	}
	for goVersion, want := range cases {
		answer := &GoEnvironment{answer: map[string]string{"GOVERSION": goVersion}}
		if found := answer.toolchainLanguage(); found != want {
			test.Errorf("want %q of the go command at %q, got %q", want, goVersion, found)
		}
	}
}

// A package in no module, one under `GOPATH` in `GOPATH` mode, is checked at the language version of the go command
// that answered its listing, as cmd/go compiles it and v0.53's go/packages checks it, so each of its files is recorded
// at that version, which an analyzer gated on one reads as known. The answer's `GOVERSION` is what decides it, never
// the release cohere-go was built with: handed an answer that names another go, the file reads as that go's.
func TestAPackageInNoModuleIsCheckedAtTheGoCommandsLanguage(test *testing.T) {
	test.Parallel()
	directory := filepath.Join(extractedFixture(test, "no_module.txtar"), "gopath")
	environment := []string{"GOPATH=" + directory, "GO111MODULE=off", "GOWORK=off"}
	answer, answerError := ReadGoEnvironment(directory, environment, nil, nil)
	if answerError != nil {
		test.Fatal(answerError)
	}
	if !version.IsValid(answer.toolchainLanguage()) {
		test.Fatalf("the go command's `GOVERSION` %q names no language version, so this proves nothing",
			answer.value("GOVERSION"))
	}
	other := *answer
	other.answer = maps.Clone(answer.answer)
	other.answer["GOVERSION"] = "go1.21.13"
	for _, each := range []struct {
		answer *GoEnvironment
		want   string
	}{
		{answer: answer, want: answer.toolchainLanguage()},
		{answer: &other, want: "go1.21"},
	} {
		loaded, loadError := PackagesCached(directory, []string{"plain"}, environment, nil,
			Caching{GoEnvironment: each.answer})
		if loadError != nil {
			test.Fatal(loadError)
		}
		if len(loaded.Roots) != 1 || loaded.Roots[0].Module != nil {
			test.Fatalf("want plain alone, in no module, got %d roots", len(loaded.Roots))
		}
		requireFileVersions(test, loaded.Roots[0], each.want)
	}
}

// The standard library is in no module, so it is checked at the go command's language version too, and printf's
// search for wrappers through interface methods, gated on go1.26, runs over it: testing.TB's printf-shaped methods
// carry the wrapper facts the importer of testing reads. Checked with no version, every file of testing read as of
// unknown version under x/tools v0.53, the gate stayed shut, and no method of the interface carried one.
func TestTheStandardLibraryIsCheckedAtTheGoCommandsLanguage(test *testing.T) {
	test.Parallel()
	directory := filepath.Join(extractedFixture(test, "no_module.txtar"), "module")
	environment := []string{"GOWORK=off"}
	answer, answerError := ReadGoEnvironment(directory, environment, nil, nil)
	if answerError != nil {
		test.Fatal(answerError)
	}
	loaded, loadError := PackagesCached(directory, []string{"./..."}, environment, nil,
		Caching{GoEnvironment: answer})
	if loadError != nil {
		test.Fatal(loadError)
	}
	if len(loaded.Packages) != 1 {
		test.Fatalf("want the one package to analyze, got %d", len(loaded.Packages))
	}
	reaches := loaded.Packages[0]
	requireFileVersions(test, reaches, "go1.27")
	testingPackage := reaches.Imports["testing"]
	if testingPackage == nil || testingPackage.Module != nil {
		test.Fatalf("want testing imported, in no module, got %+v", testingPackage)
	}
	requireFileVersions(test, testingPackage, answer.toolchainLanguage())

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
	directory := extractedFixture(test, "no_go_line.txtar")
	loaded, loadError := Packages(directory, []string{"example.com/legacy"},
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
	requireFileVersions(test, legacy, "go1.16")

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

// extractedFixture is the txtar archive name under testdata extracted into a directory of its own, which it returns.
func extractedFixture(test *testing.T, name string) string {
	test.Helper()
	archive, parseError := txtar.ParseFile(filepath.Join("testdata", name))
	if parseError != nil {
		test.Fatal(parseError)
	}
	files, filesError := txtar.FS(archive)
	if filesError != nil {
		test.Fatal(filesError)
	}
	directory := test.TempDir()
	if copyError := os.CopyFS(directory, files); copyError != nil {
		test.Fatal(copyError)
	}
	return directory
}

// requireFileVersions fails unless every file of loaded's syntax is recorded at want.
func requireFileVersions(test *testing.T, loaded *packages.Package, want string) {
	test.Helper()
	if len(loaded.Syntax) == 0 {
		test.Fatalf("%s has no syntax to read the versions of", loaded.ID)
	}
	for _, file := range loaded.Syntax {
		if found := loaded.TypesInfo.FileVersions[file]; found != want {
			test.Errorf("want %s's %s at %q, got %q", loaded.ID, loaded.Fset.File(file.Pos()).Name(), want, found)
		}
	}
}
