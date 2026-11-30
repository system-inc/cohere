package notices

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/testing/listed_directories"
)

// compiledModulesChildVariable names the fixture module TestCompiledModulesChild lists, and
// compiledModulesWantedVariable a module it must find there, when it names one.
const (
	compiledModulesChildVariable  = "COHERE_COMPILED_MODULES_CHILD"
	compiledModulesWantedVariable = "COHERE_COMPILED_MODULES_WANTED"
)

// The notices judge which modules our packages import from their import lines, which go list reads and nothing in
// this process opens but CompiledModules' Open, so a package of ours that starts importing a module go.mod already
// requires moves what the test is keyed on (#pp8rm6e). With each package's directory only stated, an edit in place
// adding the import moved nothing, and TestTheCommittedNoticesAreCurrent would replay its pass on stale notices.
func TestAnImportAddedInPlaceMovesWhatTheNoticesAreKeyedOn(test *testing.T) {
	test.Parallel()
	fixture := compiledModulesFixture(test, map[string]string{"main.go": "package main\n\nfunc main() {}\n"})
	mainFile := filepath.Join(fixture, "command", "cohere", "main.go")
	// The run before the edit is the one whose cached result the edit must not replay: cmd/go looks it up by the
	// reads that run logged, read again against the tree as it stands.
	log := compiledModulesReads(test, fixture, "")
	before := listed_directories.KeyedReads(log, fixture)
	writeFixtureFile(test, mainFile, "package main\n\nimport _ \"example.com/other\"\n\nfunc main() {}\n")
	after := listed_directories.KeyedReads(log, fixture)
	// The fixture's own proof: the child fails unless the edit did bring the module into the graph.
	compiledModulesReads(test, fixture, "example.com/other")
	if after == before {
		test.Errorf("an import of a required module added in place to %s moved nothing CompiledModules read:\n%s",
			mainFile, after)
	}
}

// A file of ours that every target's constraints leave out imports nothing the notices credit, until its constraint
// flipped in place builds it, with no file added or removed: so the files left out are opened, and the flip moves
// what the test is keyed on (#pp8rm6e).
func TestAConstraintFlippedInPlaceMovesWhatTheNoticesAreKeyedOn(test *testing.T) {
	test.Parallel()
	fixture := compiledModulesFixture(test, map[string]string{
		"main.go":     "package main\n\nfunc main() {}\n",
		"excluded.go": "//go:build ignore\n\npackage main\n\nimport _ \"example.com/other\"\n",
	})
	excludedFile := filepath.Join(fixture, "command", "cohere", "excluded.go")
	log := compiledModulesReads(test, fixture, "")
	before := listed_directories.KeyedReads(log, fixture)
	writeFixtureFile(test, excludedFile, "package main\n\nimport _ \"example.com/other\"\n")
	after := listed_directories.KeyedReads(log, fixture)
	// The child fails unless the flip did bring the module into the graph.
	compiledModulesReads(test, fixture, "example.com/other")
	if after == before {
		test.Errorf("%s's constraint flipped in place, so it is built and imports a module now, and nothing "+
			"CompiledModules read moved:\n%s", excludedFile, after)
	}
}

// TestCompiledModulesChild is the child the tests above read, and does nothing in any other run.
// Not parallel: it is the whole of the child's run, which logs everything the process reads.
func TestCompiledModulesChild(test *testing.T) {
	fixture := os.Getenv(compiledModulesChildVariable)
	if fixture == "" {
		return
	}
	modules, compiledModulesError := CompiledModules(fixture, os.Environ())
	if compiledModulesError != nil {
		test.Fatal(compiledModulesError)
	}
	wanted := os.Getenv(compiledModulesWantedVariable)
	if wanted != "" && !slices.ContainsFunc(modules, func(module Module) bool { return module.Path == wanted }) {
		test.Fatalf("the fixture imports %s, and CompiledModules found %v", wanted, modules)
	}
}

// compiledModulesReads runs TestCompiledModulesChild on fixture, wanting the module wanted names when it names one,
// and returns its log of what it read.
func compiledModulesReads(test *testing.T, fixture string, wanted string) string {
	test.Helper()
	log := filepath.Join(test.TempDir(), "testlog")
	child := exec.Command(os.Args[0], "-test.run=^TestCompiledModulesChild$", "-test.testlogfile="+log)
	// The fixture alone: no go.work above it, no proxy to reach, no toolchain to fetch, no flags of the run's.
	child.Env = append(os.Environ(), compiledModulesChildVariable+"="+fixture,
		compiledModulesWantedVariable+"="+wanted, "GOWORK=off", "GOPROXY=off",
		"GOTOOLCHAIN=local", "GOFLAGS=")
	if output, childError := child.CombinedOutput(); childError != nil {
		test.Fatalf("the child that lists %s failed: %v\n%s", fixture, childError, output)
	}
	contents, readError := os.ReadFile(log)
	if readError != nil {
		test.Fatal(readError)
	}
	return string(contents)
}

// compiledModulesFixture is a module whose command/cohere holds files, each name in it with its contents, and that
// requires example.com/other, replaced by a module beside it, as one in the module cache lies outside the
// repository: its directory is nothing Open reads, so only an edit in the fixture can move the key.
func compiledModulesFixture(test *testing.T, files map[string]string) string {
	test.Helper()
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	fixture := filepath.Join(root, "fixture")
	writeFixtureFile(test, filepath.Join(fixture, "go.mod"), "module example.com/fixture\n\ngo 1.27\n\n"+
		"require example.com/other v0.0.0\n\nreplace example.com/other => ../other\n")
	writeFixtureFile(test, filepath.Join(root, "other", "go.mod"), "module example.com/other\n\ngo 1.27\n")
	writeFixtureFile(test, filepath.Join(root, "other", "other.go"), "package other\n")
	for name, contents := range files {
		writeFixtureFile(test, filepath.Join(fixture, "command", "cohere", name), contents)
	}
	return fixture
}

// writeFixtureFile writes contents to path in place, its directory made first.
func writeFixtureFile(test *testing.T, path string, contents string) {
	test.Helper()
	if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}
