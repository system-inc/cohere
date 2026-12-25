package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// The planted cases pass on the proof's own exit and count together. A step that differs or tests nothing is said by
// its case's name with the proof's words on it, and a step that agrees is not.
func TestABoxesPlantedCasesPassOnTheProofsOwnCount(test *testing.T) {
	test.Parallel()
	const agrees = "Agrees    quiet-case, installed: 9 of 10 files replayed\n"
	const spared = "Spared    spared-case, bare: 0 of 10 files replayed\n    a run here keeps nothing\n"
	for name, row := range map[string]struct {
		said string
		exit string
		code int
		note string
		want string
	}{
		"every step agrees": {agrees + spared + "2 steps: every cached run agrees\n", "0", 0,
			"2 steps: every cached run agrees", ""},
		"a case that tests no cache": {agrees + "Empty     empty-case, bare: 9 of 10 files replayed\n" +
			"    only 9 of 10 files' types were kept\n" + spared + "3 steps: 1 planted steps tested no cache\n", "2",
			1, "",
			"Empty     empty-case, bare: 9 of 10 files replayed\n    only 9 of 10 files' types were kept\n" +
				"3 steps: 1 planted steps tested no cache\nFAIL the planted cache cases: exit status 2\n"},
		"a cached run that differs": {"Differs   stale-case, installed\n    Far.ts TS2322\n" + agrees +
			"2 steps: 1 cached runs differ\n", "1", 1, "", "Differs   stale-case, installed\n    Far.ts TS2322\n" +
			"2 steps: 1 cached runs differ\nFAIL the planted cache cases: exit status 1\n"},
		"a proof that says nothing": {"", "0", 1, "",
			"FAIL the planted cache cases: it exited 0 and counted no step\n"},
		"a proof of no step": {"0 steps: every cached run agrees\n", "0", 1, "",
			"0 steps: every cached run agrees\nFAIL the planted cache cases: it exited 0 and counted no step\n"},
	} {
		directory := test.TempDir()
		built := submitBoxBinaries{directory: directory, cohere: filepath.Join(directory, "cohere"),
			proof: filepath.Join(directory, "proof")}
		script := "#!/bin/sh\ncat <<'SAID'\n" + row.said + "SAID\necho \"$@\" > arguments\nexit " + row.exit + "\n"
		if writeError := executable_testing.WriteFile(built.proof, []byte(script), 0o755); writeError != nil {
			test.Fatal(writeError)
		}
		var said strings.Builder
		code, note := startSubmitBoxPlanted(directory, built, os.Environ()).end(&said)
		if code != row.code || note != row.note || said.String() != row.want {
			test.Errorf("%s: exit %d noting %q and saying %q, want %d noting %q and saying %q", name, code, note,
				said.String(), row.code, row.note, row.want)
		}
		asked, readError := os.ReadFile(filepath.Join(directory, "arguments"))
		if readError != nil || !strings.HasPrefix(string(asked), "--planted --one-checker --bare --jobs ") ||
			!strings.Contains(string(asked), "--cohere "+built.cohere+" --binary "+built.cohere+" ") {
			test.Errorf("%s: the proof was asked %q (%v), want every case on every road", name, asked, readError)
		}
	}
}

// A cohere that didn't build is a red of the planted cases too, never a run passed over.
func TestABoxesPlantedCasesFailWithNoCohere(test *testing.T) {
	test.Parallel()
	built := submitBoxBinaries{buildError: errors.New("it did not build")}
	var said strings.Builder
	code, _ := startSubmitBoxPlanted(test.TempDir(), built, os.Environ()).end(&said)
	if code != 1 || said.String() != "FAIL the planted cache cases: it did not build\n" {
		test.Errorf("exit %d saying %q", code, said.String())
	}
}
