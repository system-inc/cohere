// Package go_root finds the Go toolchain's root for a test, in this process, so a test that needs `GOROOT` starts no
// `go env` to read one value.
//
// go/build's own root is empty in a test binary built with `-trimpath`, as steward builds every one, unless the
// `GOROOT` variable is set, and go test sets none. What go test does set is `PATH`, with the toolchain's bin first
// (cmd/go's base.AppendPATH), so the go found there sits in the root's bin. A root found that way is checked before
// it is used: one that holds no go in its bin or no runtime source is refused, never guessed past.
//
// One go is asked after all, with `go env GOROOT`: with no `GOROOT` set, a go on the path that is a script, which has
// no root behind it. A whole tree reader's -race run finds such a go first, the witness that holds its go child out of
// the tree, and its wrapper hands it no `GOROOT` (#dfrzt8p). Every other test finds the root in process.
//
// It reads the toolchain's cgo setting and C compiler in process too (CgoEnabled, CCompiler), by cmd/go's own rules,
// and gives a test the standard library's importer, looking each path up from outside the module (Importer).
package go_root

import (
	"errors"
	"fmt"
	"go/build"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Find returns the toolchain's root: go/build's when it has one, and otherwise the parent of the bin holding the go
// on the path, its symbolic links resolved, or what that go answers when it is a script (askedRoot). Each is checked to
// be a root (checkRoot). It is for TestMain, which has
// no test to fail; a test calls GoRoot.
func Find() (string, error) {
	if build.Default.GOROOT != "" {
		return build.Default.GOROOT, checkRoot(build.Default.GOROOT, "go/build's GOROOT")
	}
	goExecutable, lookPathError := exec.LookPath("go")
	if lookPathError != nil {
		return "", fmt.Errorf("go/build has no GOROOT and no go is on the path to find it by: %w", lookPathError)
	}
	// Looked at before its links are followed or a root is guessed from its folder: a script may lie in any folder, so
	// the guess is no root's, and a whole tree reader's proof refuses its reads wherever the reader's test log keeps
	// them (test_log.Trim drops them from a passing run's).
	script, scriptError := isScript(goExecutable)
	if scriptError != nil {
		return "", fmt.Errorf("reading the go on the path, %s: %w", goExecutable, scriptError)
	}
	if script {
		return askedRoot(goExecutable)
	}
	resolvedExecutable, resolveError := filepath.EvalSymlinks(goExecutable)
	if resolveError != nil {
		return "", fmt.Errorf("resolving the go on the path, %s: %w", goExecutable, resolveError)
	}
	root := filepath.Dir(filepath.Dir(resolvedExecutable))
	return root, checkRoot(
		root,
		"the root of the go on the path ("+goExecutable+", resolved to "+resolvedExecutable+")",
	)
}

// isScript is whether the file at path is a script, one that opens with `#!`, rather than a program of its own.
func isScript(path string) (bool, error) {
	file, openError := os.Open(path)
	if openError != nil {
		return false, openError
	}
	// Ignored: the file is only read, so its close loses nothing.
	defer file.Close()
	opening := make([]byte, len("#!"))
	_, readError := io.ReadFull(file, opening)
	if errors.Is(readError, io.EOF) || errors.Is(readError, io.ErrUnexpectedEOF) {
		return false, nil
	}
	return string(opening) == "#!", readError
}

// askedRoot is the root goExecutable, a script that runs go, answers with `go env GOROOT`. It runs at the file system's
// root, so a script that refuses a go started in the tree, as the witness does, answers wherever the test stands.
func askedRoot(goExecutable string) (string, error) {
	command := exec.Command(goExecutable, "env", "GOROOT")
	command.Dir = filepath.VolumeName(goExecutable) + string(filepath.Separator)
	var said strings.Builder
	command.Stderr = &said
	answer, runError := command.Output()
	if runError != nil {
		return "", fmt.Errorf("asking the go on the path, the script %s, for its root: %w: %s", goExecutable, runError,
			strings.TrimSpace(said.String()))
	}
	root := strings.TrimSpace(string(answer))
	return root, checkRoot(root, "the root that the go on the path, the script "+goExecutable+", answers")
}

// GoRoot returns Find's root, or fails the test naming what was looked at.
func GoRoot(test testing.TB) string {
	test.Helper()
	root, findError := Find()
	if findError != nil {
		test.Fatalf("finding the Go toolchain's root: %v", findError)
	}
	return root
}

// checkRoot refuses a root that holds no go in its bin or no runtime source, saying which, and what the root was
// taken from.
func checkRoot(root string, takenFrom string) error {
	goName := "go"
	if runtime.GOOS == "windows" {
		goName = "go.exe"
	}
	goExecutable := filepath.Join(root, "bin", goName)
	if information, statError := os.Stat(goExecutable); statError != nil || !information.Mode().IsRegular() {
		return fmt.Errorf("%s is %s, which holds no %s", takenFrom, root, goExecutable)
	}
	runtimeSource := filepath.Join(root, "src", "runtime")
	if information, statError := os.Stat(runtimeSource); statError != nil || !information.IsDir() {
		return fmt.Errorf("%s is %s, which holds no directory %s", takenFrom, root, runtimeSource)
	}
	return nil
}
