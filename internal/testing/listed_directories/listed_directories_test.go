package listed_directories

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// openChildVariable names the pattern and the workspace TestOpenChild hands Open.
const openChildVariable = "COHERE_LISTED_DIRECTORIES_OPEN_CHILD"

// A package a pattern names outright is keyed by its directory's stat, so an edit to a file in it moves nothing Open
// read, and a file added there moves the directory's stat (#pp8rm6e). Before, Open opened the directory, which keys
// every entry's size and time, and a test that type-checks command/cohere reran on an edit to a test file there.
func TestAListedDirectoryIsStatedNotOpened(test *testing.T) {
	test.Parallel()
	workspace := fixtureModule(test)
	before := KeyedReads(childReads(test, "./alpha", workspace), workspace)
	writeFile(test, filepath.Join(workspace, "alpha", "alpha.go"), "package alpha\n\n// An edit.\n")
	edited := KeyedReads(childReads(test, "./alpha", workspace), workspace)
	if edited != before {
		test.Errorf("an edit to a file in a listed directory moved what Open read, so its test reruns on an edit it "+
			"never judges:\nbefore:\n%s\nafter:\n%s", before, edited)
	}
	writeFile(test, filepath.Join(workspace, "alpha", "added.go"), "package alpha\n")
	added := KeyedReads(childReads(test, "./alpha", workspace), workspace)
	if added == edited {
		test.Errorf("a file added to a listed directory moved nothing Open read, so its test replays a pass:\n%s",
			added)
	}
}

// A `/...` pattern judges which packages exist below it, so its walk opens every directory it looks in, one with no
// package among them. A stat there would miss a file renamed to a .go name on a tree whose directory times are laid
// fixed, as an integration lays them, where only the directory's entries move.
func TestAWildcardOpensEveryDirectoryItsWalkLooksIn(test *testing.T) {
	test.Parallel()
	workspace := fixtureModule(test)
	contents := childReads(test, "./...", workspace)
	opened, stated := []string{}, []string{}
	for line := range strings.SplitSeq(contents, "\n") {
		if path, isOpen := strings.CutPrefix(line, "open "); isOpen {
			opened = append(opened, path)
		}
		if path, isStat := strings.CutPrefix(line, "stat "); isStat {
			stated = append(stated, path)
		}
	}
	for _, directory := range []string{"", "alpha", "beta", "beta/gamma"} {
		path := filepath.Join(workspace, directory)
		if !slices.Contains(opened, path) {
			test.Errorf("the walk of ./... looks in %q, and Open never opened it (it stated %v)", directory, stated)
		}
	}
}

// TestOpenChild is the child the tests above read, and does nothing in any other run.
// Not parallel: it is the whole of the child's run, which logs everything the process reads.
func TestOpenChild(test *testing.T) {
	pattern, workspace, isChild := strings.Cut(os.Getenv(openChildVariable), ":")
	if !isChild {
		return
	}
	// The fixture holds a listing for these two alone, so any other would read nothing the parent could judge.
	if pattern != "./alpha" && pattern != "./..." {
		test.Fatalf("the child has no listing of %q", pattern)
	}
	// What go list would say of the fixture, so Open reads as a loader's listing hands it.
	packages := []Package{
		{ImportPath: "example.com/fixture/alpha", Directory: filepath.Join(workspace, "alpha"), Root: true,
			MainModule: true, MainGoMod: filepath.Join(workspace, "go.mod")},
	}
	if pattern == "./..." {
		packages = append(packages, Package{ImportPath: "example.com/fixture/beta/gamma",
			Directory: filepath.Join(workspace, "beta", "gamma"), Root: true, MainModule: true,
			MainGoMod: filepath.Join(workspace, "go.mod")})
	}
	Open(workspace, []string{pattern}, packages)
}

// childReads runs TestOpenChild on pattern in workspace and returns its log of what it read.
func childReads(test *testing.T, pattern string, workspace string) string {
	test.Helper()
	log := filepath.Join(test.TempDir(), "testlog")
	child := exec.Command(os.Args[0], "-test.run=^TestOpenChild$", "-test.testlogfile="+log)
	child.Env = append(os.Environ(), openChildVariable+"="+pattern+":"+workspace)
	if output, childError := child.CombinedOutput(); childError != nil {
		test.Fatalf("the child that opens %s failed: %v\n%s", pattern, childError, output)
	}
	contents, readError := os.ReadFile(log)
	if readError != nil {
		test.Fatal(readError)
	}
	return string(contents)
}

// fixtureModule is a module of two packages, alpha and beta/gamma, with beta a directory of no package between them,
// at its path with symbolic links followed, as Open's log names it.
func fixtureModule(test *testing.T) string {
	test.Helper()
	workspace, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	for name, contents := range map[string]string{
		"go.mod":              "module example.com/fixture\n\ngo 1.27\n",
		"alpha/alpha.go":      "package alpha\n",
		"beta/notes.txt":      "a directory with no Go file, where a new package would appear\n",
		"beta/gamma/gamma.go": "package gamma\n",
	} {
		writeFile(test, filepath.Join(workspace, name), contents)
	}
	return workspace
}

// writeFile writes contents to path in place, its directory made first.
func writeFile(test *testing.T, path string, contents string) {
	test.Helper()
	if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}
