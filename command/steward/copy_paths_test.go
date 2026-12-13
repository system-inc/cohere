package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyRefusesAsReadOutsideCopyWhenTheCopyLeftOutWhatItReads(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	record := func(contents string) string {
		file, createError := os.CreateTemp(directory, "copy-record-*.json")
		if createError != nil {
			test.Fatal(createError)
		}
		if _, writeError := file.WriteString(contents); writeError != nil {
			test.Fatal(writeError)
		}
		if closeError := file.Close(); closeError != nil {
			test.Fatal(closeError)
		}
		return file.Name()
	}
	if refusal := readOutsideCopyRefusal(""); refusal != nil {
		test.Fatalf("a job copied whole is refused: %v", refusal)
	}
	if refusal := readOutsideCopyRefusal(record(`{"copyPaths":[".gitmodules","go.mod"],"absent":[]}`)); refusal != nil {
		test.Fatalf("a copy naming .gitmodules is refused: %v", refusal)
	}
	refusal := readOutsideCopyRefusal(record(`{"copyPaths":["go.mod","command/steward"],"absent":[]}`))
	if refusal == nil || !strings.HasPrefix(refusal.Error(), "ReadOutsideCopy .gitmodules:") ||
		!strings.Contains(refusal.Error(), "go.mod, command/steward") {
		test.Fatalf("a copy leaving out .gitmodules is refused with %v, want ReadOutsideCopy naming it and the list",
			refusal)
	}
	if refusal := readOutsideCopyRefusal(filepath.Join(directory, "missing.json")); refusal == nil {
		test.Fatal("a record that can't be read passes")
	}
	if refusal := readOutsideCopyRefusal(record(`{"absent":[]}`)); refusal == nil {
		test.Fatal("a record naming no list passes")
	}
}
