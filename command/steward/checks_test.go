//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

// capturedTerminal runs say with os.Stdout and os.Stderr both writing to one file of the test's own, as a terminal
// shows a check's child and the package's streams together, and returns what was written there. Never from a parallel
// test: os.Stdout, os.Stderr and the streams that follow them are the process's.
func capturedTerminal(test *testing.T, say func()) string {
	test.Helper()
	terminal, createError := os.Create(filepath.Join(test.TempDir(), "terminal"))
	if createError != nil {
		test.Fatal(createError)
	}
	// What the streams already hold is the real terminal's, so it goes there before they follow the file.
	streams.Show(streams.Output)
	streams.Show(streams.Errors)
	keptOutput, keptErrors := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = terminal, terminal
	func() {
		defer func() {
			streams.Show(streams.Output)
			streams.Show(streams.Errors)
			os.Stdout, os.Stderr = keptOutput, keptErrors
		}()
		say()
	}()
	if closeError := terminal.Close(); closeError != nil {
		test.Fatal(closeError)
	}
	written, readError := os.ReadFile(terminal.Name())
	if readError != nil {
		test.Fatal(readError)
	}
	return string(written)
}

// The landing's body names what the integrate job tested by module, as its report does: a lone module as the module,
// and a go.work's modules by count and directory, never the package patterns, which in cohere run to about 900
// characters of shim paths. A module inside a submodule is no module tested, so it is not named.
func TestTheLandingNamesTheModulesItTested(test *testing.T) {
	test.Parallel()
	if named := testedNamed(project.Workspace{Modules: []project.Module{{Directory: "."}}}); named !=
		"go test of the module" {
		test.Errorf("a lone module is named %q, want %q", named, "go test of the module")
	}
	workspace := project.Workspace{
		FromWorkspace: true,
		Modules:       []project.Module{{Directory: "."}, {Directory: "inner"}, {Directory: "shims/typescript"}},
		InSubmodule:   []string{"library/mod"},
	}
	if named, want := testedNamed(workspace), "go test of 3 modules from go.work (., inner, shims/typescript)"; named !=
		want {
		test.Errorf("a go.work's modules are named %q, want %q", named, want)
	}
}

// The gate runs the same for every landing, whatever the caller's shell sets: `GOFLAGS` carries only -buildvcs=false
// and -trimpath, and every other variable is kept. A caller's -tags or the like once changed what a gate tested, and
// its -p stays out as the pool's does, on each go command's line instead (goShareArguments).
func TestTheGateIgnoresTheCallersGoFlags(test *testing.T) {
	test.Parallel()
	environment := gateEnvironment([]string{"HOME=/home/test", "GOFLAGS=-trimpath -buildvcs=false -tags=extra -p=2"})
	want := []string{"HOME=/home/test", "GOFLAGS=-buildvcs=false " + trimpathFlag}
	if !slices.Equal(environment, want) {
		test.Errorf("the gate's environment is %q, want %q", environment, want)
	}
}

// The gate builds Go in a worktree whose submodule is a symlink, as most of the house's are made. git status
// refuses that tree, so a go build stamping VCS fails "error obtaining VCS status", and every test that
// builds a binary failed: cache's land at 04:15 on 2026-10-06, after a full gate. This runs the real go, not
// the fixture's stand-in, which is how a test of a symlinked submodule through the stand-in missed it.
func TestTheGateBuildsGoInATreeWhoseSubmoduleIsASymlink(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := test.TempDir()
	fixture.git(library, "init", "-q", "-b", "main")
	fixture.commit(library, "first.txt")
	for file, contents := range map[string]string{
		"go.mod":  "module example.com/stamp\n\ngo 1.21\n",
		"main.go": "package main\n\nfunc main() {}\n",
	} {
		if writeError := os.WriteFile(
			filepath.Join(fixture.repository, file),
			[]byte(contents),
			0o644,
		); writeError != nil {
			test.Fatal(writeError)
		}
	}
	fixture.git(fixture.repository, "add", "go.mod", "main.go")
	fixture.git(fixture.repository, "-c", "protocol.file.allow=always", "submodule", "add", "-q", library, "library")
	fixture.git(fixture.repository, "commit", "-q", "-m", "a module, and library pinned")
	worktreeA := fixture.worktree("a")
	fixture.git(worktreeA, "merge", "-q", "--no-edit", "main")
	if removeError := os.RemoveAll(filepath.Join(worktreeA, "library")); removeError != nil {
		test.Fatal(removeError)
	}
	if symlinkError := os.Symlink(
		filepath.Join(fixture.repository, "library"),
		filepath.Join(worktreeA, "library"),
	); symlinkError != nil {
		test.Fatal(symlinkError)
	}

	// The real go, with whatever flags the caller's shell had, through the gate's environment.
	caller := []string{"GOFLAGS=-trimpath -p=2", "GOWORK=off"}
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, "GOFLAGS=") && !strings.HasPrefix(variable, "GOWORK=") {
			caller = append(caller, variable)
		}
	}
	build := exec.Command("go", "build", "-o", filepath.Join(test.TempDir(), "stamp"), ".")
	build.Dir, build.Env = build_inputs.OutsideModule(test, worktreeA), gateEnvironment(caller)
	if output, outputError := build.CombinedOutput(); outputError != nil {
		test.Errorf(
			"the gate's go build failed in a worktree with a symlinked submodule (%v):\n%s",
			outputError,
			output,
		)
	}
}

// The gate checks the documentation, so a change that leaves an example stale is refused where it's made, not at the
// next release (#h31rcf0). The fixture's generator stands in for cohere's: -check fails while
// documentation/generated/example.txt is stale, and passes once it is fresh. The refusal names the recapture command,
// and the generator's words the stale example. A tree with no generator has no documentation, and checks nothing. This
// runs the real go.
// Not parallel: the check writes the package-wide streams, and the test swaps os.Stdout and os.Stderr to read them.
func TestTheGateRefusesStaleDocumentation(test *testing.T) {
	fixture := newRepositoryFixture(test)
	worktreeA := fixture.worktree("a")
	// The real go: the stand-in's directory comes off the front of `PATH`.
	environment := func() []string {
		return gateEnvironment(append(fixture.environment, "PATH="+os.Getenv("PATH"), "GOWORK=off"))
	}
	if code, checked := checkDocumentation(worktreeA, environment, nil); code != 0 || checked {
		test.Errorf("a tree with no generator checked its documentation, exit %d, checked %t", code, checked)
	}
	writeFiles(test, worktreeA, map[string]string{
		"go.mod": "module example.com/root\n\ngo 1.21\n",
		"internal/documentation_data/tools/generate/main.go": "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\n" +
			"func main() {\n\tcontents, _ := os.ReadFile(\"documentation/generated/example.txt\")\n" +
			"\tif string(contents) != \"fresh\\n\" {\n" +
			"\t\tfmt.Println(\"stale: documentation/generated/example.txt\")\n\t\tos.Exit(1)\n\t}\n}\n",
		"documentation/generated/example.txt": "stale\n",
	})
	code, checked := 0, false
	said := capturedTerminal(test, func() { code, checked = checkDocumentation(worktreeA, environment, nil) })
	if code == 0 || !checked {
		test.Errorf("a stale example was not refused, exit %d, checked %t:\n%s", code, checked, said)
	}
	// The refusal says why and how to fix it, and the generator's own words name the stale example.
	for _, want := range []string{"the documentation is stale, so nothing landed", documentationRecapture,
		"stale: documentation/generated/example.txt"} {
		if !strings.Contains(said, want) {
			test.Errorf("the refusal lacks %q:\n%s", want, said)
		}
	}
	writeFiles(test, worktreeA, map[string]string{"documentation/generated/example.txt": "fresh\n"})
	if code, checked := checkDocumentation(worktreeA, environment, nil); code != 0 || !checked {
		test.Errorf("a fresh example was refused, exit %d, checked %t", code, checked)
	}
}

// cohere has its documentation generator where the gate looks for it, so moving it fails here rather than
// quietly turning the gate's documentation check off.
func TestCohereHasTheDocumentationGeneratorTheGateRuns(test *testing.T) {
	test.Parallel()
	if _, statError := os.Stat(filepath.Join("..", "..", documentationGenerator, "main.go")); statError != nil {
		test.Fatalf("the landing gate runs %s, and it is not in this module: %v", documentationGenerator, statError)
	}
}

// A generator that can't be read is a documentation check that couldn't run, never a tree with none to check: here a
// file stands where the generator's directory goes, so reading it fails for a reason other than its absence.
// Not parallel: the check writes the package-wide streams, and the test swaps os.Stdout and os.Stderr to read them.
func TestTheDocumentationCheckFailsWhereItsGeneratorCantBeRead(test *testing.T) {
	tree := test.TempDir()
	writeFiles(test, tree, map[string]string{"internal/documentation_data/tools": "a file, not a directory\n"})
	code, checked := 0, false
	said := capturedTerminal(test, func() {
		code, checked = checkDocumentation(tree, func() []string { return os.Environ() }, nil)
	})
	if code == 0 || !checked || !strings.Contains(said, "the documentation wasn't checked: reading ") {
		test.Errorf("an unreadable generator passed as none to check, exit %d, checked %t:\n%s", code, checked, said)
	}
}
