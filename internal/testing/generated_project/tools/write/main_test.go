package main

import (
	"bytes"
	"cmp"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The command writes the project, each edit's files alone, and a line for each edit that names files it wrote.
func TestTheProjectAndItsEditsAreWritten(test *testing.T) {
	test.Parallel()
	folder := filepath.Join(test.TempDir(), "written")
	var errorOutput bytes.Buffer
	if code := run([]string{"--folder", folder, "--size", "60", "--seed", "3"}, io.Discard, &errorOutput); code != 0 {
		test.Fatalf("exit %d: %s", code, errorOutput.String())
	}
	if _, statError := os.Stat(filepath.Join(folder, "project", "tsconfig.json")); statError != nil {
		test.Error(statError)
	}
	listed, readError := os.ReadFile(filepath.Join(folder, "edits.txt"))
	if readError != nil {
		test.Fatal(readError)
	}
	lines := strings.Split(strings.TrimSpace(string(listed)), "\n")
	if len(lines) != 7 {
		test.Errorf("edits.txt lists %d edits, want 7:\n%s", len(lines), listed)
	}
	// The project stands with one finding, which one edit adds to and one takes away.
	findings := map[string]string{"hub-type": "2", "tide-narrowed": "0"}
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			test.Errorf("%q names no file", line)
			continue
		}
		if fields[1] != cmp.Or(findings[fields[0]], "1") {
			test.Errorf("%s leaves %s findings, want %s", fields[0], fields[1], cmp.Or(findings[fields[0]], "1"))
		}
		for _, path := range fields[2:] {
			edited := filepath.Join(folder, "edits", fields[0], filepath.FromSlash(path))
			if _, statError := os.Stat(edited); statError != nil {
				test.Error(statError)
			}
		}
	}
}

// With --commits the folder is a repository of the project's commit and as many after it.
func TestASeriesIsWrittenAsARepository(test *testing.T) {
	test.Parallel()
	folder := filepath.Join(test.TempDir(), "written")
	var errorOutput bytes.Buffer
	arguments := []string{"--folder", folder, "--size", "60", "--commits", "3"}
	if code := run(arguments, io.Discard, &errorOutput); code != 0 {
		test.Fatalf("exit %d: %s", code, errorOutput.String())
	}
	counted := exec.Command("git", "-C", folder, "rev-list", "--count", "HEAD")
	output, countError := counted.CombinedOutput()
	if countError != nil || strings.TrimSpace(string(output)) != "4" {
		test.Errorf("the repository holds %q commits (%v), want 4", output, countError)
	}
}

// A series takes no extras, so asking for one with it is refused before anything is written.
func TestASeriesRefusesAnExtra(test *testing.T) {
	test.Parallel()
	folder := filepath.Join(test.TempDir(), "written")
	if code := run([]string{"--folder", folder, "--commits", "2", "--walked"}, io.Discard, io.Discard); code != 1 {
		test.Errorf("write exited %d, want 1", code)
	}
	if _, statError := os.Stat(folder); !os.IsNotExist(statError) {
		test.Errorf("a series was written: %v", statError)
	}
}

// A folder that already holds something is refused, and so is a command with none, and neither writes a project.
func TestAFolderInUseIsRefused(test *testing.T) {
	test.Parallel()
	folder := test.TempDir()
	if writeError := os.WriteFile(filepath.Join(folder, "kept.txt"), []byte("kept"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	for _, arguments := range [][]string{{"--folder", folder}, {"--folder", folder, "--commits", "2"}, {}} {
		if code := run(arguments, io.Discard, io.Discard); code != 1 {
			test.Errorf("write %v exited %d, want 1", arguments, code)
		}
	}
	if _, statError := os.Stat(filepath.Join(folder, "project")); !os.IsNotExist(statError) {
		test.Errorf("a project was written beside kept.txt: %v", statError)
	}
}
