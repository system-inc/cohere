package go_types

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// loadFixture writes a module of one package with no imports, so loading it reads nothing beyond it.
func loadFixture(test *testing.T) (string, string) {
	test.Helper()
	directory := test.TempDir()
	if writeError := os.WriteFile(
		filepath.Join(directory, "go.mod"),
		[]byte("module example.com/fixture\n\ngo 1.21\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	file := filepath.Join(directory, "fixture.go")
	if writeError := os.WriteFile(file, []byte("package fixture\n\nvar Count int = 1\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	return directory, file
}

// A load that is stopped returns why and begins no package after: stopped before it lists, it runs no go, and stopped
// once it has listed, it checks nothing of what it listed. Its listing is kept for no other load, so the next one over
// the same module, which nothing stops, reads it whole.
func TestAStoppedLoadBeginsNothingAndLeavesTheNextWhole(test *testing.T) {
	test.Parallel()

	directory, _ := loadFixture(test)
	why := errors.New("another check refused")
	stopping, stop := context.WithCancelCause(test.Context())
	prepared, prepareError := prepare(stopping, Configuration{Directory: directory, Tests: true}, []string{"."})
	if prepareError != nil {
		test.Fatal(prepareError)
	}
	stop(why)
	loaded, stoppedError := prepared.load(stopping)
	if loaded != nil || !errors.Is(stoppedError, why) || len(prepared.checked) != 0 {
		test.Errorf("a load stopped once listed returned %v (%v) having checked %d packages, want why and none", loaded,
			stoppedError, len(prepared.checked))
	}
	// A module nothing has listed yet, so a listing kept from the stopped load would be the one the next load reads.
	unlisted, _ := loadFixture(test)
	if loaded, stoppedError = LoadUntil(stopping, Configuration{Directory: unlisted},
		"."); loaded != nil || !errors.Is(stoppedError, why) {
		test.Errorf("a load stopped before it listed returned %v (%v), want why", loaded, stoppedError)
	}
	whole, loadError := Load(Configuration{Directory: unlisted}, ".")
	if loadError != nil || len(whole.Roots) != 1 {
		test.Errorf("the load after the stopped ones read %v (%v), want the fixture whole", whole, loadError)
	}
}

// A load checks as many packages at once as its width says, and as many as the process has cores with none.
func TestALoadIsHeldToItsWidth(test *testing.T) {
	test.Parallel()

	if held := cap((&loader{configuration: Configuration{Width: 3}}).slots()); held != 3 {
		test.Errorf("a load of width 3 checks %d packages at once", held)
	}
	if held := cap((&loader{}).slots()); held < 1 {
		test.Errorf("a load of no width checks %d packages at once", held)
	}
}

// An overlay is what the load reads in place of a file: a type error that exists only in the overlay is
// reported, and the file on disk, which has none, is not what was read.
func TestALoadReadsTheOverlayInPlaceOfTheFile(test *testing.T) {
	test.Parallel()

	directory, file := loadFixture(test)
	clean, loadError := Load(Configuration{Directory: directory}, ".")
	if loadError != nil {
		test.Fatal(loadError)
	}
	if len(clean.Roots) != 1 || len(clean.Roots[0].Errors) > 0 || clean.Roots[0].TypeInformation == nil {
		test.Fatalf("the fixture did not load clean from disk: %+v", clean.Roots)
	}
	if clean.Roots[0].Types.Scope().Lookup("Count") == nil {
		test.Fatal("the fixture's Count was not in its types")
	}

	planted, loadError := Load(Configuration{
		Directory: directory,
		Overlay:   map[string][]byte{file: []byte("package fixture\n\nvar Count int = \"text\"\n")},
	}, ".")
	if loadError != nil {
		test.Fatal(loadError)
	}
	if problems := planted.ErrorsAnywhere(); len(problems) != 1 ||
		!strings.Contains(problems[0].Error(), "fixture.go") {
		test.Fatalf("a type error only the overlay holds was not reported: %v", problems)
	}
}

// go list answers from the disk, so an overlay naming a file no source package holds would be read by
// nothing: it is refused by name rather than ignored.
func TestAnOverlayNoSourcePackageReadsIsRefused(test *testing.T) {
	test.Parallel()

	directory, _ := loadFixture(test)
	added := filepath.Join(directory, "added.go")
	_, loadError := Load(
		Configuration{Directory: directory, Overlay: map[string][]byte{added: []byte("package fixture\n")}},
		".",
	)
	if loadError == nil || !strings.Contains(loadError.Error(), added) {
		test.Fatalf("an overlay naming a file the load does not read was not refused by name: %v", loadError)
	}
}

// writeFiles writes each relative path's contents under directory.
func writeFiles(test *testing.T, directory string, files map[string]string) {
	test.Helper()
	for name, contents := range files {
		path := filepath.Join(directory, filepath.FromSlash(name))
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
}

// A package's tests are checked as go test builds them: the external tests see one p, so a value of p's type
// made by a package that imports p passes to a function only p's in-package test files declare, which it
// could not if that package were checked against p without its tests. And a test function go test would
// refuse to build a main for is named.
func TestTestsAreCheckedAsGoTestBuildsThem(test *testing.T) {
	test.Parallel()

	directory := test.TempDir()
	writeFiles(test, directory, map[string]string{
		"go.mod":              "module example.com/variants\n\ngo 1.21\n",
		"p/p.go":              "package p\n\ntype T struct{ N int }\n",
		"p/export_test.go":    "package p\n\nfunc Hidden(t T) int { return t.N }\n",
		"p/p_test.go":         "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/variants/p\"\n\t\"example.com/variants/q\"\n)\n\nfunc TestHidden(t *testing.T) { _ = p.Hidden(q.Make()) }\n",
		"q/q.go":              "package q\n\nimport \"example.com/variants/p\"\n\nfunc Make() p.T { return p.T{N: 1} }\n",
		"q/signature_test.go": "package q\n\nfunc TestWrongSignature(count int) {}\n",
	})
	loaded, loadError := Load(Configuration{Directory: directory, Tests: true}, "./...")
	if loadError != nil {
		test.Fatal(loadError)
	}
	problems := loaded.ErrorsAnywhere()
	if len(problems) != 1 || !strings.Contains(problems[0].Error(), "wrong signature for TestWrongSignature") {
		test.Fatalf("want only TestWrongSignature's signature named, got %v", problems)
	}
	variants := map[string]bool{}
	for _, loadedPackage := range loaded.Source {
		variants[loadedPackage.ImportPath] = true
	}
	for _, want := range []string{
		"example.com/variants/p [example.com/variants/p.test]",
		"example.com/variants/q [example.com/variants/p.test]",
		"example.com/variants/p_test [example.com/variants/p.test]",
	} {
		if !variants[want] {
			test.Errorf("%s was not checked", want)
		}
	}
}

// A command holding a default.pgo is checked once, against the packages every other package sees. Under go's
// default -pgo=auto, go list prints each package the command imports a second time, as
// `testing [example.com/profiled/command]`, and the command's tests resolved against those copies: a *testing.T
// from one was not a testing.TB of the other (#r6sqd2c, cohere's own release profile). The profile's bytes are
// never parsed by a listing, which is why any bytes stand in for one here.
func TestACommandWithAProfileIsCheckedAgainstOnePackageGraph(test *testing.T) {
	test.Parallel()

	directory := test.TempDir()
	writeFiles(test, directory, map[string]string{
		"go.mod":               "module example.com/profiled\n\ngo 1.21\n",
		"command/default.pgo":  "not read by a listing\n",
		"command/main.go":      "package main\n\nimport \"example.com/profiled/library\"\n\nfunc main() { _ = library.Name() }\n",
		"command/main_test.go": "package main\n\nimport (\n\t\"testing\"\n\n\t\"example.com/profiled/helper\"\n)\n\nfunc TestName(t *testing.T) { helper.Expect(t) }\n",
		"library/library.go":   "package library\n\nimport \"testing\"\n\nvar _ = testing.Short\n\nfunc Name() string { return \"name\" }\n",
		"helper/helper.go":     "package helper\n\nimport \"testing\"\n\nfunc Expect(test testing.TB) { test.Helper() }\n",
	})
	loaded, loadError := Load(Configuration{Directory: directory, Tests: true}, "./...")
	if loadError != nil {
		test.Fatal(loadError)
	}
	if problems := loaded.ErrorsAnywhere(); len(problems) > 0 {
		test.Fatalf("a command with a default.pgo did not check clean: %v", problems)
	}
	for _, loadedPackage := range loaded.Source {
		if strings.Contains(loadedPackage.ImportPath, "[example.com/profiled/command]") {
			test.Fatalf("%s is a profiled copy, so the load listed the graph twice", loadedPackage.ImportPath)
		}
	}
}

// A package is checked at the language version cohere's loader checks it at (#0dqtgdd): a module's at its go line, a
// module with no go line at go1.16, as cmd/go compiles and vets it, and the standard library's, in no module, at the
// go command's own language, so a test loading through here sees the file versions production sees.
func TestEachPackageIsCheckedAtTheLanguageGoChecksItAt(test *testing.T) {
	test.Parallel()
	environment, environmentError := goEnvironmentValues(test.Context(), test.TempDir(), nil)
	if environmentError != nil {
		test.Fatal(environmentError)
	}
	toolchain := goLanguage(environment["GOVERSION"])
	if toolchain == "" {
		test.Fatalf("the go command's GOVERSION %q names no language", environment["GOVERSION"])
	}
	versioned, _ := loadFixture(test)
	lineless := test.TempDir()
	for name, contents := range map[string]string{
		"go.mod":     "module example.com/lineless\n",
		"fixture.go": "package fixture\n\nvar Count int = 1\n",
	} {
		if writeError := os.WriteFile(filepath.Join(lineless, name), []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	for _, testCase := range []struct {
		directory, pattern, want string
	}{
		{versioned, ".", "go1.21"},
		{lineless, ".", "go1.16"},
		{versioned, "errors", toolchain},
	} {
		loaded, loadError := Load(Configuration{Directory: testCase.directory}, testCase.pattern)
		if loadError != nil {
			test.Fatal(loadError)
		}
		if len(loaded.Roots) != 1 || loaded.Roots[0].TypeInformation == nil {
			test.Fatalf("%s loaded no one root with its types: %+v", testCase.pattern, loaded.Roots)
		}
		for file, fileVersion := range loaded.Roots[0].TypeInformation.FileVersions {
			if fileVersion != testCase.want {
				test.Errorf("%s's %s is checked at %q, want %q", testCase.pattern,
					loaded.Roots[0].FileSet.Position(file.Pos()).Filename, fileVersion, testCase.want)
			}
		}
	}
	for goVersion, want := range map[string]string{
		"go1.27.4":                "go1.27",
		"devel go1.28-abc123 Tue": "go1.28",
		"go1.27.4 X:greenteagc":   "go1.27",
		"":                        "",
	} {
		if got := goLanguage(goVersion); got != want {
			test.Errorf("GOVERSION %q names %q, want %q", goVersion, got, want)
		}
	}
}
