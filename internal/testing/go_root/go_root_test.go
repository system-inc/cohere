package go_root

import (
	"go/build"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// The root found is the toolchain's: it holds the runtime's source, which a standard-library import reads through
// go/build.
func TestTheRootFoundHoldsTheRuntimeSource(test *testing.T) {
	test.Parallel()
	root := GoRoot(test)
	information, statError := os.Stat(filepath.Join(root, "src", "runtime", "extern.go"))
	if statError != nil || !information.Mode().IsRegular() {
		test.Fatalf("the root found, %s, holds no src/runtime/extern.go: %v", root, statError)
	}
}

// A go on the path that is a script is asked for its root, at the file system's root, and its answer is checked: one
// that refuses to run in the test's own directory answers all the same, one that answers no root is refused naming it,
// and one that fails is refused with its own words (#dfrzt8p).
//
// Not parallel: it sets the process's own `PATH` and `GOROOT`, and go/build's root.
func TestAScriptThatRunsGoIsAskedForItsRoot(test *testing.T) {
	if runtime.GOOS == "windows" {
		test.Skip("the scripts are /bin/sh scripts, and Windows runs none")
	}
	root := GoRoot(test)
	working, workingError := os.Getwd()
	if workingError != nil {
		test.Fatal(workingError)
	}
	held := build.Default.GOROOT
	build.Default.GOROOT = ""
	test.Cleanup(func() { build.Default.GOROOT = held })
	test.Setenv("GOROOT", "")
	for _, row := range []struct {
		name    string
		script  string
		refusal string
	}{
		{name: "one held out of the test's directory", script: "[ \"$(pwd -P)\" != \"$(cd '" + working +
			"' && pwd -P)\" ] || exit 97\nexec '" + filepath.Join(root, "bin", "go") + "' \"$@\"\n"},
		{name: "one that answers no root", script: "echo /no/root/here\n", refusal: "/no/root/here"},
		{name: "one that fails", script: "echo 'no go for you' >&2\nexit 97\n", refusal: "no go for you"},
	} {
		directory := test.TempDir()
		if writeError := executable_testing.WriteFile(filepath.Join(directory, "go"), []byte("#!/bin/sh\n"+row.script),
			0o755); writeError != nil {
			test.Fatal(writeError)
		}
		test.Setenv("PATH", directory)
		found, findError := Find()
		if row.refusal == "" {
			if findError != nil || !sameDirectory(test, found, root) {
				test.Errorf("%s: the root found is %q (%v), want %s", row.name, found, findError, root)
			}
		} else if findError == nil || !strings.Contains(findError.Error(), row.refusal) {
			test.Errorf("%s: the root found is %q (%v), want it refused saying %q", row.name, found, findError,
				row.refusal)
		}
	}
}

// sameDirectory is whether first and second name one directory, however each is spelled.
func sameDirectory(test *testing.T, first string, second string) bool {
	test.Helper()
	firstInformation, firstError := os.Stat(first)
	secondInformation, secondError := os.Stat(second)
	if firstError != nil || secondError != nil {
		return false
	}
	return os.SameFile(firstInformation, secondInformation)
}

// A directory is a root only with a go in its bin and the runtime's source: one lacking either is refused, naming
// what is missing, never taken.
func TestARootWithoutItsGoOrItsRuntimeIsRefused(test *testing.T) {
	test.Parallel()
	goName := "go"
	if runtime.GOOS == "windows" {
		goName = "go.exe"
	}
	root := test.TempDir()
	if checkError := checkRoot(root, "the fixture"); checkError == nil ||
		!strings.Contains(checkError.Error(), filepath.Join(root, "bin", goName)) {
		test.Errorf("an empty directory was not refused for its missing go: %v", checkError)
	}
	if makeError := os.MkdirAll(filepath.Join(root, "bin"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(filepath.Join(root, "bin", goName), nil, 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	if checkError := checkRoot(root, "the fixture"); checkError == nil ||
		!strings.Contains(checkError.Error(), filepath.Join(root, "src", "runtime")) {
		test.Errorf("a directory with a go but no runtime source was not refused for it: %v", checkError)
	}
	if makeError := os.MkdirAll(filepath.Join(root, "src", "runtime"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if checkError := checkRoot(root, "the fixture"); checkError != nil {
		test.Errorf("a directory with a go and the runtime's source was refused: %v", checkError)
	}
}
