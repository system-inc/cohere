//go:build unix

package main

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/documentation_data/capture"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// The documentation check replays in the next integrate job when nothing it reads changed (#0g9pbgt): a change to a
// test outside the packages it builds and tests replays the first job's pass, while a change to the change log it
// renders runs it again. Both ride Shackler's road, the runner's shared Go cache folder with no steward folder of its
// own, where the replay store is kept.
func TestTheDocumentationCheckReplaysWhenNothingItReadsChanged(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name     string
		path     string
		contents string
		replayed bool
	}{
		{"a test outside what it builds and tests", filepath.Join("alpha", "alpha_test.go"),
			"package alpha\n\nimport \"testing\"\n\nfunc TestAlphaChanged(test *testing.T) {}\n", true},
		{"the change log it renders", "CHANGELOG.md", "# Changes\n\n- one more\n", false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			shared := test.TempDir()
			kept := append(own_go_cache.Environment(nil, shared), runnerSharedCacheVariable+"="+shared)
			worktree := fixture.worktree("a")
			writeFixtureFile(test, filepath.Join(worktree, "internal", "documentation_data", "tools", "generate",
				"main.go"), "package main\n\nfunc main() {}\n")
			writeFixtureFile(test, filepath.Join(worktree, "CHANGELOG.md"), "# Changes\n")
			writeFixtureFile(test, filepath.Join(worktree, filepath.FromSlash(capture.Root), "rule", "rule_test.go"),
				"package rule\n\nimport \"testing\"\n\nfunc TestRule(test *testing.T) {}\n")
			fixture.git(worktree, "add", ".")
			fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("the documentation's generator and change log"))
			if first := fixture.integrateJob(fixture.merged(), kept...); first.exit != 0 {
				test.Fatalf("the first integrate job exited %d:\n%s", first.exit, first.errors)
			}
			fixture.landedMain()
			writeFixtureFile(test, filepath.Join(worktree, row.path), row.contents)
			fixture.git(worktree, "add", ".")
			fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("a change to "+row.name))
			second := fixture.integrateJob(fixture.merged(), kept...)
			if second.exit != 0 {
				test.Fatalf("the second integrate job exited %d:\n%s", second.exit, second.errors)
			}
			runs := strings.Count(string(readMaybeMissing(test, fixture.goCalls)),
				"run "+documentationGenerator+" -check")
			if want := map[bool]int{true: 1, false: 2}[row.replayed]; runs != want {
				test.Errorf("the documentation check ran %d times over the two jobs, want %d:\n%s", runs, want,
					second.errors)
			}
			if said := strings.Contains(second.errors, "skipped documentation: replayed"); said != row.replayed {
				test.Errorf("the second job's account says the documentation replayed %t, want %t:\n%s", said,
					row.replayed, second.errors)
			}
			// A replay ran nothing here, so the report's verify leaves the documentation out, never says it as 0.
			report, _ := readReportLine(test, second.errors)
			documentationSaid := report.Verify != nil && report.Verify.Documentation != nil
			if documentationSaid == row.replayed {
				test.Errorf("the second job's verify says the documentation %t, want %t: %+v", documentationSaid,
					!row.replayed, report.Verify)
			}
		})
	}
}

// The documentation check's key moves with the Swift verdicts it renders into rules.json, a file it reads by path from
// outside swift_language (#554g9kj), and holds for a file in a folder it reads nothing of. The key function is
// asked itself, since the jobs above run a steward built apart from this test.
func TestTheDocumentationKeyMovesWithTheSwiftVerdicts(test *testing.T) {
	test.Parallel()
	const verdicts = "internal/documentation_data/SwiftPortVerdicts.json"
	tree := map[string]string{
		"go.mod":                            "module example.com/fixture\n\ngo 1.27\n",
		capture.Root + "/rule/rule_test.go": "package rule\n",
		verdicts:                            "[]\n",
		"internal/alpha/Alpha.md":           "Alpha.\n",
		// There, since a path the tree lacks is keyed by the directory above it, internal for this one.
		"internal/rule_names/Names.txt": "alpha\n",
	}
	keyOf := func(changed string) string {
		test.Helper()
		edited := maps.Clone(tree)
		if changed != "" {
			edited[changed] += "changed\n"
		}
		root, _ := committedTree(test, edited)
		key, _, keyError := documentationKey(root)
		if keyError != nil || key == "" {
			test.Fatalf("no key: %q, %v", key, keyError)
		}
		return key
	}
	base := keyOf("")
	if keyOf(verdicts) == base {
		test.Errorf("a change to %s left the documentation check's key where it was", verdicts)
	}
	if keyOf("internal/alpha/Alpha.md") != base {
		test.Error("a file the documentation check reads nothing of moved its key")
	}
}

// A tree that holds no Go package under the root the documentation recaptures from gets no key, so the check runs:
// its examples come from those tests, and a key that tested nothing replayed a pass over every change to them once the
// tree moved (the Go Square's must on #0g9pbgt). The same tree with a package there is keyed.
func TestTheDocumentationKeyRefusesATreeWithNothingToRecapture(test *testing.T) {
	test.Parallel()
	tree := test.TempDir()
	environment := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com")
	commit := func(message string) {
		test.Helper()
		for _, arguments := range [][]string{{"add", "."}, {"commit", "-q", "-m", message}} {
			git := exec.Command("git", arguments...)
			git.Dir, git.Env = tree, environment
			if output, gitError := git.CombinedOutput(); gitError != nil {
				test.Fatalf("git %v: %v\n%s", arguments, gitError, output)
			}
		}
	}
	initialize := exec.Command("git", "init", "-q", "-b", "main", tree)
	initialize.Env = environment
	if output, initializeError := initialize.CombinedOutput(); initializeError != nil {
		test.Fatalf("git init: %v\n%s", initializeError, output)
	}
	writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/fixture\n\ngo 1.27\n")
	writeFixtureFile(test, filepath.Join(tree, "moved", "rule", "rule_test.go"), "package rule\n")
	commit("the rules' tests somewhere else")
	if key, _, keyError := documentationKey(tree); keyError == nil ||
		!strings.Contains(keyError.Error(), capture.Root) {
		test.Errorf("a tree with nothing under %s keyed %q (%v), want a refusal naming it", capture.Root, key, keyError)
	}
	writeFixtureFile(test, filepath.Join(tree, filepath.FromSlash(capture.Root), "rule", "rule_test.go"),
		"package rule\n")
	commit("the rules' tests where the documentation recaptures them")
	if key, _, keyError := documentationKey(tree); keyError != nil || key == "" {
		test.Errorf("a tree with a package under %s keyed %q (%v), want a key", capture.Root, key, keyError)
	}
}
