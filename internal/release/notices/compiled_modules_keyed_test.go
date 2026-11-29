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
//
// The required module lies beside the fixture, as one in the module cache lies outside the repository, so its
// directory is nothing Open reads and only the edited file can move the key.
func TestAnImportAddedInPlaceMovesWhatTheNoticesAreKeyedOn(test *testing.T) {
	test.Parallel()
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	fixture := filepath.Join(root, "fixture")
	mainFile := filepath.Join(fixture, "command", "cohere", "main.go")
	for path, contents := range map[string]string{
		filepath.Join(fixture, "go.mod"): "module example.com/fixture\n\ngo 1.27\n\n" +
			"require example.com/other v0.0.0\n\nreplace example.com/other => ../other\n",
		mainFile:                                 "package main\n\nfunc main() {}\n",
		filepath.Join(root, "other", "go.mod"):   "module example.com/other\n\ngo 1.27\n",
		filepath.Join(root, "other", "other.go"): "package other\n",
	} {
		writeFixtureFile(test, path, contents)
	}
	before := listed_directories.KeyedReads(compiledModulesReads(test, fixture, ""), fixture)
	writeFixtureFile(test, mainFile, "package main\n\nimport _ \"example.com/other\"\n\nfunc main() {}\n")
	// The fixture's own proof rides along: the child fails unless the edit did bring the module into the graph.
	after := listed_directories.KeyedReads(compiledModulesReads(test, fixture, "example.com/other"), fixture)
	if after == before {
		test.Errorf("an import of a required module added in place to %s moved nothing CompiledModules read:\n%s",
			mainFile, after)
	}
}

// TestCompiledModulesChild is TestAnImportAddedInPlaceMovesWhatTheNoticesAreKeyedOn's child, and does nothing in any
// other run.
// Not parallel: it is the whole of the child's run, which logs everything the process reads.
func TestCompiledModulesChild(test *testing.T) {
	fixture := os.Getenv(compiledModulesChildVariable)
	if fixture == "" {
		return
	}
	modules, compiledModulesError := CompiledModules(fixture)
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
