//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

// The gate runs the same for every landing, whatever the caller's shell sets: `GOFLAGS` carries only the pool's -p,
// -buildvcs=false and -trimpath, and every other variable is kept. A caller's -tags or the like once changed what a
// gate tested.
func TestTheGateIgnoresTheCallersGoFlags(test *testing.T) {
	test.Parallel()
	environment := gateEnvironment([]string{"HOME=/home/test", "GOFLAGS=-trimpath -buildvcs=false -tags=extra -p=2"})
	want := []string{"HOME=/home/test", "GOFLAGS=-p=2 -buildvcs=false " + trimpathFlag}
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

// The gate checks the docs data, so a change that leaves an example stale is refused where it's made, not at the next
// release (#h31rcf0). The fixture's generator stands in for cohere's: -check fails while documentation/data/example.txt
// is stale, and passes once it is fresh. A tree with no generator has no docs data, and checks nothing. This runs the
// real go.
// Not parallel: the check writes the package-wide streams.
func TestTheGateRefusesStaleDocsData(test *testing.T) {
	fixture := newRepositoryFixture(test)
	worktreeA := fixture.worktree("a")
	// The real go: the stand-in's directory comes off the front of PATH.
	environment := func() []string {
		return gateEnvironment(append(fixture.environment, "PATH="+os.Getenv("PATH"), "GOWORK=off"))
	}
	if code, checked := checkDocsData(worktreeA, environment); code != 0 || checked {
		test.Errorf("a tree with no generator checked its docs data, exit %d, checked %t", code, checked)
	}
	writeFiles(test, worktreeA, map[string]string{
		"go.mod": "module example.com/root\n\ngo 1.21\n",
		"internal/documentation_data/tools/generate/main.go": "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\n" +
			"func main() {\n\tcontents, _ := os.ReadFile(\"documentation/data/example.txt\")\n" +
			"\tif string(contents) != \"fresh\\n\" {\n" +
			"\t\tfmt.Println(\"stale: documentation/data/example.txt\")\n\t\tos.Exit(1)\n\t}\n}\n",
		"documentation/data/example.txt": "stale\n",
	})
	if code, checked := checkDocsData(worktreeA, environment); code == 0 || !checked {
		test.Errorf("a stale example was not refused, exit %d, checked %t", code, checked)
	}
	writeFiles(test, worktreeA, map[string]string{"documentation/data/example.txt": "fresh\n"})
	if code, checked := checkDocsData(worktreeA, environment); code != 0 || !checked {
		test.Errorf("a fresh example was refused, exit %d, checked %t", code, checked)
	}
}

// cohere has its docs data generator where the gate looks for it, so moving it fails here rather than
// quietly turning the gate's docs check off.
func TestCohereHasTheDocsDataGeneratorTheGateRuns(test *testing.T) {
	test.Parallel()
	if _, statError := os.Stat(filepath.Join("..", "..", docsDataGenerator, "main.go")); statError != nil {
		test.Fatalf("the landing gate runs %s, and it is not in this module: %v", docsDataGenerator, statError)
	}
}
