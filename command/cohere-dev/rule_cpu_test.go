//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// The rule CPU budget check runs uncached, bounded and by name, so a later run measures again rather than replay the
// previous result: the stand-in changes its verdict between two runs of the same tree, and the second run reads it.
// A tree without the check passes, having checked nothing.
// Not parallel: the check writes the package-wide streams.
func TestTheRuleCpuBudgetIsCheckedAnewEachRun(test *testing.T) {
	fixture := newRepositoryFixture(test)
	worktreeA := fixture.worktree("a")
	bin := test.TempDir()
	marker := filepath.Join(bin, "under-budget")
	log := filepath.Join(bin, "commands")
	stand := `#!/bin/sh
printf '%s\n' "$*" >> '` + log + `'
case "$*" in
 *` + ruleCpuTest + `*)
  echo "rule CPU coverage: rules run=1 registered=1 corpus nodes=1 files=1 wall=1ms"
  if [ ! -f '` + marker + `' ]; then
   echo "rule CPU budget exceeded: planted-rule 501ms > 500ms"
   exit 1
  fi
  exit 0
  ;;
esac
exit 0
`
	if writeError := executable_testing.WriteFile(filepath.Join(bin, "go"), []byte(stand), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	// The check finds go on this process's own path, as exec.Command does, so the stand-in goes first on it.
	test.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	environment := func() []string { return append(fixture.environment, "PATH="+os.Getenv("PATH")) }
	if code, checked := checkRuleCpu(worktreeA, environment, nil); code != 0 || checked {
		test.Fatalf("a tree with no rule CPU check checked one, exit %d, checked %t", code, checked)
	}
	path := filepath.Join(worktreeA, ruleCpuCheck)
	if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	if writeError := os.WriteFile(path, []byte("stand-in budget check\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if code, checked := checkRuleCpu(worktreeA, environment, nil); code == 0 || !checked {
		test.Fatalf("an over-budget rule was not refused, exit %d, checked %t", code, checked)
	}
	commands, readError := os.ReadFile(log)
	if readError != nil {
		test.Fatal(readError)
	}
	lines := strings.Split(strings.TrimSpace(string(commands)), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "-count=1 -timeout=30s -run=^"+ruleCpuTest+"$ -v "+
		"./internal/typescript_language/registry") {
		test.Fatalf("the check ran %q, want the uncached, bounded CPU check alone", lines)
	}
	if writeError := os.WriteFile(marker, nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if code, checked := checkRuleCpu(worktreeA, environment, nil); code != 0 || !checked {
		test.Fatalf("an under-budget rule was refused, exit %d, checked %t", code, checked)
	}
}

func TestCohereHasTheRuleCpuCheckTheGateRuns(test *testing.T) {
	test.Parallel()
	source, readError := os.ReadFile(filepath.Join("..", "..", ruleCpuCheck))
	if readError != nil {
		test.Fatal(readError)
	}
	if !strings.Contains(string(source), "func "+ruleCpuTest+"(test *testing.T)") {
		test.Fatal("the gate's named test is missing")
	}
}
