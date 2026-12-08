//go:build unix

package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// copiedCohereCache is the cohere cache of the tree the fixture's integrate job copies, `<tree>/.cache/cohere`.
func (fixture *integrateJobFixture) copiedCohereCache() string {
	return filepath.Join(fixture.home, integrateJobScratch, "tree", ".cache", "cohere")
}

// withdrawnSaid is what the integrate job's account says once the self-check's cache folder at the root of the tree the
// fixture copies is withdrawn before the tests (withdrawCohereCaches).
func (fixture *integrateJobFixture) withdrawnSaid() string {
	return integrateJobAccount +
		"cohere cache withdrawn before the tests: " +
		filepath.Dir(fixture.copiedCohereCache()) +
		", each tree's root given its stamp back ("
}

// With runnerCohereCacheVariable naming a folder not yet made (#0g9pbgt), the self-check's `<tree>/.cache/cohere` is a
// link to it, made with it, and the account says so. What cohere wrote there is kept between integrations: a second
// job over the same fixture writes through its own link into the same folder, which holds both jobs' lines. The
// self-check runs before the tests, so each job withdraws the link, and the folder it was made in, before them
// (#1j7qd09): the tree the tests run on is the one the copy stamped, its root's time given back, or the walk before the
// tests would refuse the job.
func TestTheSelfCheckRunsOnTheRunnersKeptCohereCache(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	merge := fixture.merged()
	kept := filepath.Join(test.TempDir(), "cohere cache")
	declared := runnerCohereCacheVariable + "=" + kept
	place := fixture.copiedCohereCache()
	want := integrateJobAccount + "cohere cache the runner's kept cohere cache, " + kept + ", linked at " + place +
		" and kept between integrations\n"
	for _, run := range []struct {
		name        string
		environment []string
	}{
		{"the first", []string{declared, "INTEGRATE_JOB_COHERE_KEEPS=written by the first"}},
		{"the second", []string{declared, "INTEGRATE_JOB_COHERE_KEEPS=written by the second"}},
	} {
		ran := fixture.integrateJob(merge, run.environment...)
		if ran.exit != 0 {
			test.Fatalf("%s integrate job exited %d:\n%s", run.name, ran.exit, ran.errors)
		}
		if _, statError := os.Lstat(filepath.Dir(place)); !errors.Is(statError, fs.ErrNotExist) {
			test.Errorf("after %s job %s is still in the copied tree: %v", run.name, filepath.Dir(place), statError)
		}
		for _, said := range []string{want, fixture.withdrawnSaid()} {
			if !strings.Contains(ran.errors, said) {
				test.Errorf("%s job's account doesn't say %q:\n%s", run.name, said, ran.errors)
			}
		}
	}
	if said := string(readMaybeMissing(test, filepath.Join(kept, "kept"))); said !=
		"written by the first\nwritten by the second\n" {
		test.Errorf("after the second job the runner's folder holds %q, want both jobs' lines", said)
	}
}

// With no runnerCohereCacheVariable the self-check runs on the tree's own cohere cache as it always has: nothing is
// linked, what cohere writes lands in a directory of the tree's own, and the account says the tree's own. The folder
// is withdrawn before the tests, as the runner's link is, which the account says.
func TestTheSelfCheckWithNoKeptCohereCacheRunsOnTheTreesOwn(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	ran := fixture.integrateJob(fixture.merged(), runnerCohereCacheVariable+"=", "INTEGRATE_JOB_COHERE_KEEPS=its own")
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	place := fixture.copiedCohereCache()
	want := integrateJobAccount + "cohere cache the tree's own, " + place + ", emptied by the copy, so the " +
		"self-check runs cold\n"
	if !strings.Contains(ran.errors, want) || strings.Contains(ran.errors, "the runner's kept cohere cache") {
		test.Errorf("the account doesn't say %q alone:\n%s", want, ran.errors)
	}
	if !strings.Contains(ran.errors, fixture.withdrawnSaid()) {
		test.Errorf("the account doesn't say %q:\n%s", fixture.withdrawnSaid(), ran.errors)
	}
	if _, statError := os.Lstat(filepath.Dir(place)); !errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("after the job %s is still in the copied tree: %v", filepath.Dir(place), statError)
	}
}

// A merge whose tree holds a directory of its own at `.cache/cohere` is refused at the self-check when the runner
// declares a kept cohere cache, naming it: the tree's own is never replaced, and cohere never runs.
func TestTheSelfCheckRefusesATreesOwnCohereCacheDirectory(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	worktree := fixture.worktree("a")
	writeFixtureFile(test, filepath.Join(worktree, ".cache", "cohere", "committed"), "the tree's own\n")
	fixture.git(worktree, "add", "-f", ".cache/cohere/committed")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("a cohere cache of its own"))
	kept := filepath.Join(test.TempDir(), "cohere cache")
	ran := fixture.integrateJob(fixture.merged(), runnerCohereCacheVariable+"="+kept)
	place := fixture.copiedCohereCache()
	want := "steward: " + place + " is the tree's own, not a link, so the self-check won't replace it with the " +
		"runner's cohere cache " + kept + " (" + runnerCohereCacheVariable + ")\n"
	if ran.exit != 1 || !strings.Contains(ran.errors, want) {
		test.Fatalf("the integrate job exited %d, want 1 saying %q:\n%s", ran.exit, want, ran.errors)
	}
	if information, statError := os.Lstat(place); statError != nil || !information.IsDir() {
		test.Errorf("the tree's own %s didn't stay a directory: %v", place, statError)
	}
	if arguments := readMaybeMissing(test, fixture.cohereArguments); len(arguments) > 0 {
		test.Errorf("cohere ran on the tree after the refusal, handed %q", arguments)
	}
}
