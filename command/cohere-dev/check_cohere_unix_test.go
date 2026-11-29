//go:build unix

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// Unix alone: the stand-in cohere is a shell script, and capturedErrors is declared in a unix-only file.

// checkCohere refuses with exit 1 when the records of the cohere it runs hold a finding, saying the tree did not read 0
// and naming the finding, so the integrate job's last check fails the landing rather than reading the problems and
// passing. cohereProblems alone reads the records; this holds the check to what it does with them.
// Not parallel: it sets gateCohereVariable with test.Setenv, and the check writes the package-wide streams.
func TestCheckCohereRefusesARunWhoseRecordsHoldAFinding(test *testing.T) {
	cohere := filepath.Join(test.TempDir(), "cohere")
	if writeError := executable_testing.WriteFile(cohere, []byte("#!/bin/sh\n"+
		"printf '%s\\n' '{\"kind\":\"finding\",\"path\":\"/repo/a.go\",\"line\":3,\"column\":7,"+
		"\"rule\":\"cohere-go/consistency-no-long-line\",\"message\":\"This line is 121 columns\"}'\n"+
		"printf '%s\\n' '{\"kind\":\"summary\",\"label\":\".\",\"verdict\":\"fail\",\"findings\":1,"+
		"\"typeErrors\":0,\"gaps\":{}}'\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv(gateCohereVariable, cohere)
	environment := func() []string { return []string{} }
	code, checked := 0, false
	said := capturedErrors(func() {
		code, checked = checkCohere(test.TempDir(), gateCohereArguments, environment, environment)
	})
	if code != 1 || !checked {
		test.Errorf("a run with a finding ended exit %d, checked %t, want exit 1 and checked:\n%s", code, checked, said)
	}
	for _, want := range []string{"cohere on the tree being landed did not read 0, so nothing landed",
		"/repo/a.go:3:7 cohere-go/consistency-no-long-line This line is 121 columns"} {
		if !strings.Contains(said, want) {
			test.Errorf("the refusal lacks %q:\n%s", want, said)
		}
	}
}
