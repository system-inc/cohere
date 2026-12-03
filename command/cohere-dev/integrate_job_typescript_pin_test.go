//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// typeScriptPinMerge commits a TypeScript at a fresh pin in a repository of its own, records that pin as the merge's
// gitlink on main, and returns the pin and the repository that alone holds it. Nothing is laid in the job's own tree,
// as a Mac's runner lays no `.git` there, so the job's TypeScript.git borrows the history's store and the house's.
func typeScriptPinMerge(test *testing.T, fixture *integrateJobFixture) (string, string) {
	test.Helper()
	source := filepath.Join(test.TempDir(), "TypeScript")
	writeFixtureFile(test, filepath.Join(source, "README.md"), "the merge's TypeScript\n")
	fixture.git(filepath.Dir(source), "init", "-q", "-b", "main", source)
	fixture.git(source, "add", ".")
	fixture.git(source, "commit", "-q", "-m", "the merge's TypeScript")
	pin := fixture.git(source, "rev-parse", "HEAD")
	fixture.git(fixture.repository, "update-index", "--add", "--cacheinfo", "160000,"+pin+","+typescript_submodule.Path)
	fixture.git(fixture.repository, "commit", "-q", "-m", fixtureSubject("TypeScript at its pin"))
	fixture.git(fixture.worktree("a"), "rebase", "-q", "main")
	return pin, source
}

// A pin none of the job's TypeScript stores holds is refused before anything is laid, said as the road's gap
// (#qt2bbyx): the pin, and each store the job borrowed with whether it exists, never git's refusal of a reference
// midway through a lay.
func TestAnIntegrateJobSaysATypeScriptPinNoStoreHoldsAsTheRoadsGap(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	house := filepath.Join(fixture.house, "TypeScript.git")
	fixture.git(fixture.house, "init", "-q", "--bare", house)
	pin, _ := typeScriptPinMerge(test, fixture)
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit == 0 {
		test.Fatalf("the integrate job laid a TypeScript pin no store holds:\n%s", ran.errors)
	}
	for _, want := range []string{
		"the merge's TypeScript pin " + pin + " is in none of the object stores",
		filepath.Join(fixture.history, "TypeScript.git", "objects") + " (missing)",
		filepath.Join(house, "objects") + " (present)",
		"the road's to fix and never a red of this merge",
	} {
		if !strings.Contains(ran.errors, want) {
			test.Errorf("the refusal doesn't say %q:\n%s", want, ran.errors)
		}
	}
	tree := filepath.Join(fixture.home, integrateJobScratch, "tree")
	if _, statError := os.Stat(tree); statError == nil {
		test.Errorf("the integrate job laid a tree at %s before refusing its TypeScript pin", tree)
	}
}

// A pin the history's TypeScript.git holds only behind its own alternates, as Loom's runner lays a pin root fetched at
// the job's start (#qt2bbyx, road (ii)), is held: git follows the chain, so the check passes and the lay lays it.
func TestAnIntegrateJobLaysATypeScriptPinHeldBehindTheHistorysAlternates(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.git(fixture.house, "init", "-q", "--bare", filepath.Join(fixture.house, "TypeScript.git"))
	pin, source := typeScriptPinMerge(test, fixture)
	pins := filepath.Join(test.TempDir(), "pins.git")
	fixture.git(filepath.Dir(pins), "init", "-q", "--bare", pins)
	fixture.git(source, "push", "-q", pins, "HEAD:refs/loom-pins/"+pin)
	history := filepath.Join(fixture.history, "TypeScript.git")
	fixture.git(fixture.history, "init", "-q", "--bare", history)
	writeFixtureFile(test, filepath.Join(history, "objects", "info", "alternates"),
		filepath.Join(pins, "objects")+"\n")
	ran := fixture.integrateJob(fixture.merged())
	if strings.Contains(ran.errors, "is in none of the object stores") {
		test.Fatalf("the integrate job said a pin held behind the history's alternates as a gap:\n%s", ran.errors)
	}
	if !strings.Contains(ran.errors, "integrate-job step lay ") ||
		strings.Contains(ran.errors, "integrate-job step lay refused") {
		test.Fatalf("the integrate job didn't lay the merge:\n%s", ran.errors)
	}
	laid := filepath.Join(fixture.home, integrateJobScratch, "tree", filepath.FromSlash(typescript_submodule.Path))
	if at := fixture.git(laid, "rev-parse", "HEAD"); at != pin {
		test.Errorf("the merge's TypeScript is at %s, want the pin %s", at, pin)
	}
}
