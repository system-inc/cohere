package main

import (
	"bytes"
	"cmp"
	"io"
	"os"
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

// A folder that already holds something is refused, and so is a command with none, and neither writes a project.
func TestAFolderInUseIsRefused(test *testing.T) {
	test.Parallel()
	folder := test.TempDir()
	if writeError := os.WriteFile(filepath.Join(folder, "kept.txt"), []byte("kept"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	for _, arguments := range [][]string{{"--folder", folder}, {}} {
		if code := run(arguments, io.Discard, io.Discard); code != 1 {
			test.Errorf("write %v exited %d, want 1", arguments, code)
		}
	}
	if _, statError := os.Stat(filepath.Join(folder, "project")); !os.IsNotExist(statError) {
		test.Errorf("a project was written beside kept.txt: %v", statError)
	}
}
