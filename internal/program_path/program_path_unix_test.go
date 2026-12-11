//go:build unix

// The stand-in tools here are files with and without an execute bit, which only Unix reads as executable or not.

package program_path

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// lookupFixture is a `PATH` of three directories, absolute, and a relative one, holding tools a lookup must tell
// apart: one in the first and the last directory, one only in the second, one with no execute bit, one that is a
// directory, and one only in the relative directory, which Go refuses.
func lookupFixture(test *testing.T) (string, string) {
	test.Helper()
	root := test.TempDir()
	first, second, third := filepath.Join(root, "first"), filepath.Join(root, "second"), filepath.Join(root, "third")
	files := map[string]os.FileMode{
		filepath.Join(first, "both"):              0o755,
		filepath.Join(third, "both"):              0o755,
		filepath.Join(second, "middle"):           0o755,
		filepath.Join(first, "unexecutable"):      0o644,
		filepath.Join(root, "relative", "nearby"): 0o755,
	}
	for path, mode := range files {
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte("#!/bin/sh\n"), mode); writeError != nil {
			test.Fatal(writeError)
		}
	}
	if makeError := os.MkdirAll(filepath.Join(second, "folder"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	searchPath := strings.Join([]string{first, second, "relative", third}, string(os.PathListSeparator))
	return root, searchPath
}

// lookupNames are the names lookupFixture tells apart, each found, refused or missing, and one with a separator.
var lookupNames = []string{"both", "middle", "unexecutable", "folder", "nearby", "missing", "./relative/nearby"}

// Find answers as Go's own exec.LookPath does, name for name, on the same `PATH` and from the same
// directory: the found path, or an error that is exec.ErrDot exactly where Go's is.
//
// Not parallel: exec.LookPath reads the process's `PATH` and resolves a relative directory against the process's own,
// so this test sets both, which test.Setenv and test.Chdir refuse in a parallel test and put back after.
func TestFindFindsWhatGosLookPathFinds(test *testing.T) {
	root, searchPath := lookupFixture(test)
	test.Chdir(root)
	test.Setenv("PATH", searchPath)
	for _, name := range lookupNames {
		want, wantError := exec.LookPath(name)
		got, gotError := Find(runtime.GOOS, searchPath, "", name)
		if got != want || (gotError == nil) != (wantError == nil) ||
			errors.Is(gotError, exec.ErrDot) != errors.Is(wantError, exec.ErrDot) {
			test.Errorf("looking up %s answered %q, %v, and exec.LookPath %q, %v", name, got, gotError, want,
				wantError)
		}
	}
}

// InEnvironment gives the process's own answer for a nil environment, and otherwise reads the `PATH` the slice names,
// never the process's, and the last of a variable named twice.
//
// Not parallel: the nil case compares with exec.LookPath, which reads the process's `PATH`, so this sets it.
func TestInEnvironmentReadsThePathOfTheEnvironmentItIsGiven(test *testing.T) {
	root, searchPath := lookupFixture(test)
	test.Chdir(root)
	test.Setenv("PATH", searchPath)
	want, wantError := exec.LookPath("middle")
	if got, gotError := InEnvironment(nil, "middle"); got != want || (gotError == nil) != (wantError == nil) {
		test.Errorf("a nil environment answered %q, %v, and exec.LookPath %q, %v", got, gotError, want, wantError)
	}

	standIn := filepath.Join(root, "second", "middle")
	if got, gotError := InEnvironment(
		[]string{"HOME=/", "PATH=" + filepath.Join(root, "second")},
		"middle",
	); gotError != nil || got != standIn {
		test.Errorf("an environment naming a PATH answered %q, %v, want %s", got, gotError, standIn)
	}
	// The process's `PATH` holds the tool, so finding none here shows the slice's was read.
	if got, gotError := InEnvironment(
		[]string{"PATH=" + filepath.Join(root, "third")},
		"middle",
	); !errors.Is(gotError, exec.ErrNotFound) {
		test.Errorf("an environment whose PATH lacks the tool answered %q, %v", got, gotError)
	}
	lastWins := []string{"PATH=" + filepath.Join(root, "first"), "PATH=" + filepath.Join(root, "second")}
	if got, gotError := InEnvironment(lastWins, "middle"); gotError != nil || got != standIn {
		test.Errorf("a PATH named twice answered %q, %v, want its last, %s", got, gotError, standIn)
	}
	// An entry exec.Cmd does not read as a variable, one with no `=` or one holding a NUL, never hides the `PATH`
	// before it.
	malformed := []string{
		"PATH=" + filepath.Join(root, "second"),
		"PATH",
		"PATH=" + filepath.Join(root, "third") + "\x00",
	}
	if got, gotError := InEnvironment(malformed, "middle"); gotError != nil || got != standIn {
		test.Errorf("an environment with malformed PATH entries answered %q, %v, want %s", got, gotError, standIn)
	}
	if got, gotError := InEnvironment([]string{}, "middle"); !errors.Is(gotError, exec.ErrNotFound) {
		test.Errorf("an empty environment answered %q, %v, want it to find nothing", got, gotError)
	}
}
