//go:build unix

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	release "github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// steward submit (submit.go, #xg8w9hk): every quick check on the author's worktree's head, each said, and only when
// all pass the push and the pull request, so a red the checks could have said never costs a queue cycle.

// submitFixture is an integrate job's fixture as an author submits from it: worktree a is the author's, origin a bare
// repository of the test's own holding main, gh a stand-in on the path that keeps its arguments and prints
// submitAddress, and the tests check a stand-in (submitTestsVariable) that keeps where it ran.
type submitFixture struct {
	*integrateJobFixture
	origin string
	// ghArguments is what gh was handed, each argument ended by a zero byte, missing when gh never ran; testsRuns each
	// directory the tests check ran in, one a line, missing when it never ran.
	ghArguments string
	testsRuns   string
	tests       string
	path        string
}

// submitAddress is the pull request's address the stand-in gh prints.
const submitAddress = "https://github.com/system-inc/cohere/pull/7"

// submitFixtureTitle is the title each submit is handed, and submitFixtureBranch the branch submitBranch makes of it.
const (
	submitFixtureTitle  = "a module measured and gated"
	submitFixtureBranch = "integrate/" + fixtureTask + "-a-module-measured-and"
)

// newSubmitFixture is a submitFixture with origin holding main as it is now.
func newSubmitFixture(test *testing.T) *submitFixture {
	test.Helper()
	fixture := &submitFixture{integrateJobFixture: newIntegrateJobFixture(test),
		origin: filepath.Join(test.TempDir(), "origin.git")}
	stand := test.TempDir()
	fixture.ghArguments = filepath.Join(stand, "gh-arguments")
	fixture.testsRuns = filepath.Join(stand, "tests-runs")
	ghDirectory := filepath.Join(stand, "bin")
	if makeError := os.MkdirAll(ghDirectory, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := executable_testing.WriteFile(filepath.Join(ghDirectory, "gh"), []byte("#!/bin/sh\n"+
		"printf '%s\\0' \"$@\" > "+shellQuoted(fixture.ghArguments)+"\necho "+submitAddress+"\n"),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	fixture.tests = filepath.Join(stand, "tests")
	if writeError := executable_testing.WriteFile(fixture.tests, []byte("#!/bin/sh\npwd -P >> "+
		shellQuoted(fixture.testsRuns)+"\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	// The fixture's own path, its stand-in go first, the last of the name being the one a child reads.
	path := ""
	for _, variable := range fixture.environment {
		if value, found := strings.CutPrefix(variable, "PATH="); found {
			path = value
		}
	}
	fixture.path = ghDirectory + string(os.PathListSeparator) + path
	fixture.git(fixture.repository, "init", "-q", "--bare", fixture.origin)
	fixture.git(fixture.repository, "remote", "add", "origin", fixture.origin)
	fixture.git(fixture.repository, "push", "-q", "origin", "main")
	return fixture
}

// submit runs steward submit with arguments in worktree a, as its author runs it, environment added to the
// fixture's: the documentation's replay store under the fixture's home, the door's text scan passing every text, the
// tests check and gh the fixture's stand-ins, and no proof reader.
func (fixture *submitFixture) submit(environment []string, arguments ...string) preflightOnlyRan {
	fixture.test.Helper()
	return fixture.submitFrom(fixture.worktree("a"), environment, arguments...)
}

// submitFrom runs steward submit as submit does, from worktree.
func (fixture *submitFixture) submitFrom(worktree string, environment []string, arguments ...string) preflightOnlyRan {
	fixture.test.Helper()
	run := exec.Command(fixture.wrapper, append([]string{"submit"}, arguments...)...)
	// The proof's reader the test itself runs under is never the fixture's, so no test reads a live proof: each that
	// reads one names its own stand-in.
	run.Dir, run.Env = worktree, append(append(release.WithoutVariable(fixture.environment, submitProofReaderVariable),
		"XDG_CACHE_HOME="+filepath.Join(fixture.home, ".cache"),
		preflightOnlyDoorScanVariable+"="+writeDoorStandIn(fixture.test, preflightOnlyDoorPasses),
		submitTestsVariable+"="+fixture.tests, "PATH="+fixture.path), environment...)
	var output bytes.Buffer
	var errorOutput bytes.Buffer
	run.Stdout, run.Stderr = &output, &errorOutput
	ran := preflightOnlyRan{}
	if runError := run.Run(); runError != nil {
		var exited *exec.ExitError
		if !errors.As(runError, &exited) {
			fixture.test.Fatal(runError)
		}
		ran.exit = exited.ExitCode()
	}
	ran.output, ran.errors = output.String(), errorOutput.String()
	return ran
}

// originBranches are origin's branches, `<ref> <commit>` a line.
func (fixture *submitFixture) originBranches() string {
	fixture.test.Helper()
	return fixture.git(fixture.origin, "for-each-ref", "--format=%(refname) %(objectname)", "refs/heads/")
}

// ghCalled is what gh was handed, nil when it never ran.
func (fixture *submitFixture) ghCalled() []string {
	fixture.test.Helper()
	called := string(readMaybeMissing(fixture.test, fixture.ghArguments))
	if called == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(called, "\x00"), "\x00")
}

// testsRan is each directory the tests check ran in.
func (fixture *submitFixture) testsRan() []string {
	fixture.test.Helper()
	return strings.Fields(string(readMaybeMissing(fixture.test, fixture.testsRuns)))
}

// A worktree with a change, staged or not, or a file the head doesn't track and git doesn't ignore, is refused naming
// its path, before anything is fetched, checked or pushed: a pull request carries commits, while cohere's check and
// the tests read the working tree, so a file left out of the commit would pass here and fail the job.
func TestSubmitRefusesADirtyWorktree(test *testing.T) {
	test.Parallel()
	for _, dirtied := range []struct {
		name      string
		staged    bool
		untracked bool
	}{
		{"changed", false, false},
		{"staged", true, false},
		{"untracked", false, true},
	} {
		test.Run(dirtied.name, func(test *testing.T) {
			test.Parallel()
			fixture := newSubmitFixture(test)
			worktree := fixture.worktree("a")
			name := "a.txt"
			if dirtied.untracked {
				name = "new.txt"
			}
			writeFixtureFile(test, filepath.Join(worktree, name), "a changed\n")
			if dirtied.staged {
				fixture.git(worktree, "add", "a.txt")
			}
			before := fixture.originBranches()
			ran := fixture.submit(nil, "--task", fixtureTask, "--title", submitFixtureTitle)
			if ran.exit != 1 || ran.output != "" || !strings.Contains(ran.errors,
				"submit refuses a worktree whose files aren't its head's") || !strings.Contains(ran.errors, name) {
				test.Fatalf("submit exited %d and said %q, want 1 refusing the worktree naming %s:\n%s", ran.exit,
					ran.output, name, ran.errors)
			}
			if after := fixture.originBranches(); after != before {
				test.Errorf("a refused submit pushed:\n%s\nfrom\n%s", after, before)
			}
			if called, tiers := fixture.ghCalled(), fixture.testsRan(); called != nil || len(tiers) != 0 {
				test.Errorf("a refused submit ran gh %q and the tests in %q", called, tiers)
			}
		})
	}
}

// The checks run cheapest first and stop at the first that fails, so a refusal a check says in seconds never waits on
// the ones after it (#3ckdkby): the preflight refusing the merge's stale documentation, which main holds and the head
// never saw, runs neither cohere nor the tests; cohere refusing its finding on a file the change touches runs no tests.
// Each says its words and its verdict line, the checks not run say so, and the run's seconds come last. It exits 1,
// nothing pushed and no pull request opened.
func TestSubmitStopsAtTheFirstFailure(test *testing.T) {
	test.Parallel()
	for _, failing := range []struct {
		name     string
		said     string
		words    string
		verdicts []string
	}{
		{"the preflight", submitPreflightSaid,
			"steward: the integrate job would refuse the merge at its documentation check, which exited 1 ",
			[]string{submitPreflightSaid + ": failed (exit 1) in ", submitCohereSaid + ": not run",
				submitTestsSaid + ": not run"}},
		{"cohere", submitCohereSaid, "alpha/alpha.go:3:1 planted-rule a planted finding",
			[]string{submitPreflightSaid + ": passed in ", submitCohereSaid + ": failed (exit 1) in ",
				submitTestsSaid + ": not run"}},
	} {
		test.Run(failing.name, func(test *testing.T) {
			test.Parallel()
			fixture := newSubmitFixture(test)
			worktree := fixture.worktree("a")
			if failing.said == submitPreflightSaid {
				fixture.documented()
				fixture.commitOn(fixture.repository, map[string]string{
					"documentation/stale": "main's documentation moved\n"}, "base: main's documentation moves on")
				fixture.git(fixture.repository, "push", "-q", "origin", "main")
			} else {
				fixture.commitOn(worktree, map[string]string{"alpha/third.go": "package alpha\n"},
					fixtureSubject("a third file"))
			}
			before := fixture.originBranches()
			cohere := filepath.Join(test.TempDir(), "cohere")
			if writeError := executable_testing.WriteFile(cohere, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > "+
				shellQuoted(fixture.cohereArguments)+"\n"+
				"echo '{\"kind\":\"finding\",\"path\":\"alpha/alpha.go\",\"line\":3,\"column\":1,"+
				"\"rule\":\"planted-rule\",\"message\":\"a planted finding\"}'\n"+
				"echo '{\"kind\":\"summary\",\"schemaVersion\":1,\"label\":\".\",\"verdict\":\"fail\","+
				"\"findings\":1,\"typeErrors\":0,\"gaps\":{}}'\nexit 1\n"), 0o755); writeError != nil {
				test.Fatal(writeError)
			}
			ran := fixture.submit([]string{gateCohereVariable + "=" + cohere}, "--task", fixtureTask, "--title",
				submitFixtureTitle)
			if ran.exit != 1 {
				test.Fatalf("submit exited %d, want 1:\n%s\n%s", ran.exit, ran.output, ran.errors)
			}
			for _, want := range []string{failing.words, "steward: " + failing.said + " failed, in its words " +
				"above, and no check after it ran, so nothing was pushed and no pull request opened"} {
				if !strings.Contains(ran.errors, want) {
					test.Errorf("submit doesn't say %q:\n%s", want, ran.errors)
				}
			}
			verdicts := submitVerdicts(ran.output)
			if len(verdicts) != len(failing.verdicts)+1 ||
				!strings.HasPrefix(verdicts[len(verdicts)-1], "the checks took ") {
				test.Fatalf("submit's verdicts read %q, want %d and the checks' time last", verdicts,
					len(failing.verdicts))
			}
			for index, want := range failing.verdicts {
				if !strings.HasPrefix(verdicts[index], want) {
					test.Errorf("verdict %d reads %q, want it to begin %q", index, verdicts[index], want)
				}
			}
			if ranCohere := readMaybeMissing(test, fixture.cohereArguments) != nil; ranCohere !=
				(failing.said == submitCohereSaid) {
				test.Errorf("cohere ran is %v with %s failing", ranCohere, failing.name)
			}
			if tests := fixture.testsRan(); len(tests) != 0 {
				test.Errorf("the tests ran in %q after %s failed", tests, failing.name)
			}
			if after := fixture.originBranches(); after != before {
				test.Errorf("a failed submit pushed:\n%s\nfrom\n%s", after, before)
			}
			if called := fixture.ghCalled(); called != nil {
				test.Errorf("a failed submit ran gh %q", called)
			}
		})
	}
}

// submitVerdicts are submit's `submit: ` lines in output, each without it.
func submitVerdicts(output string) []string {
	verdicts := []string{}
	for _, line := range strings.Split(output, "\n") {
		if verdict, found := strings.CutPrefix(line, "submit: "); found {
			verdicts = append(verdicts, verdict)
		}
	}
	return verdicts
}

// Every check passing, the head is pushed to the branch made of the title on origin and the pull request opened onto
// main with gh, titled with its task, a title that lacks one having ` (#<task>)` added and one that has it kept as it
// is, its body each check's verdict; cohere ran on the packages the change touches and the tests check in the worktree,
// and the pull request's
// address is the last line.
func TestSubmitPushesAndOpensWhenEveryCheckPasses(test *testing.T) {
	test.Parallel()
	for _, titled := range []struct{ name, title string }{
		{"a title without its task", submitFixtureTitle},
		{"a title with its task", submitFixtureTitle + " (#" + fixtureTask + ")"},
	} {
		test.Run(titled.name, func(test *testing.T) {
			test.Parallel()
			fixture := newSubmitFixture(test)
			worktree := fixture.worktree("a")
			fixture.commitOn(worktree, map[string]string{"alpha/third.go": "package alpha\n",
				"alpha/testdata/fixture.go": "package fixture\n", "notes.txt": "a note\n"},
				fixtureSubject("a third file"))
			head := fixture.git(worktree, "rev-parse", "HEAD")
			ran := fixture.submit(nil, "--task", fixtureTask, "--title", titled.title)
			lines := strings.Split(strings.TrimSuffix(ran.output, "\n"), "\n")
			if ran.exit != 0 || lines[len(lines)-1] != submitAddress {
				test.Fatalf("submit exited %d and said %q, want 0 and %s last:\n%s", ran.exit, ran.output,
					submitAddress, ran.errors)
			}
			main := fixture.git(fixture.repository, "rev-parse", "main")
			if branches, want := fixture.originBranches(), "refs/heads/"+submitFixtureBranch+" "+head+
				"\nrefs/heads/main "+main; branches != want {
				test.Errorf("origin holds\n%s\nwant\n%s", branches, want)
			}
			called := fixture.ghCalled()
			want := []string{"pr", "create", "--repo", submitRepository, "--base", "main", "--head",
				submitFixtureBranch, "--title", submitFixtureTitle + " (#" + fixtureTask + ")", "--body"}
			if len(called) != len(want)+1 || !slices.Equal(called[:len(want)], want) {
				test.Fatalf("gh was handed %q, want %q and a body", called, want)
			}
			for _, said := range []string{shortCommit(head), "- " + submitPreflightSaid + ": passed in ",
				"- " + submitCohereSaid + ": passed in ", "- " + submitTestsSaid + ": passed in "} {
				if !strings.Contains(called[len(want)], said) {
					test.Errorf("the pull request's body doesn't say %q:\n%s", said, called[len(want)])
				}
			}
			// The packages of the Go files the change touches, never a testdata folder nor a file cohere has no
			// language for.
			if arguments, want := string(readMaybeMissing(test, fixture.cohereArguments)),
				"--no-fix\n--json\nalpha\ncommand/cohere\ninternal/driver\n"; arguments != want {
				test.Errorf("cohere on the head was handed %q, want %q", arguments, want)
			}
			if tiers, tree := fixture.testsRan(), fixture.resolvedSubmitTree(); !slices.Equal(tiers,
				[]string{tree}) {
				test.Errorf("the tests check ran in %q, want once in submit's tree %s", tiers, tree)
			}
		})
	}
}

// A change to README.md alone has cohere run on README.md, on the head, since cohere formats Markdown and the job's
// cohere would refuse it misformatted: pull request #715 changed only README.md, submit said nothing of it was
// cohere's to check, and the integration refused it a queue cycle later on `README.md:1:1 fix --fix would rewrite
// this file: format`. Origin's main is moved to worktree a's module first, so the change is the README alone.
func TestSubmitRunsCohereOnAMarkdownOnlyChange(test *testing.T) {
	test.Parallel()
	fixture := newSubmitFixture(test)
	worktree := fixture.worktree("a")
	fixture.git(worktree, "push", "-q", "origin", "HEAD:main")
	fixture.commitOn(worktree, map[string]string{"README.md": "# The fixture\n"}, fixtureSubject("a readme"))
	ran := fixture.submit(nil, "--task", fixtureTask, "--title", submitFixtureTitle, "--dry-run")
	if ran.exit != 0 {
		test.Fatalf("submit exited %d, want 0:\n%s\n%s", ran.exit, ran.output, ran.errors)
	}
	if arguments, want := string(readMaybeMissing(test, fixture.cohereArguments)),
		"--no-fix\n--json\nREADME.md\n"; arguments != want {
		test.Errorf("cohere on the head was handed %q, want %q:\n%s", arguments, want, ran.errors)
	}
}

// --dry-run runs every check and says what it would push and open, and pushes nothing and runs no gh.
func TestSubmitsDryRunPushesAndOpensNothing(test *testing.T) {
	test.Parallel()
	fixture := newSubmitFixture(test)
	before := fixture.originBranches()
	ran := fixture.submit(nil, "--task", fixtureTask, "--title", submitFixtureTitle, "--dry-run")
	want := "submit: a dry run, so nothing pushed: it would push " + shortCommit(fixture.git(fixture.worktree("a"),
		"rev-parse", "HEAD")) + " to origin's " + submitFixtureBranch + " and open a pull request onto main titled \"" +
		submitFixtureTitle + " (#" + fixtureTask + ")\"\n"
	if ran.exit != 0 || !strings.HasSuffix(ran.output, want) {
		test.Fatalf("submit exited %d and said %q, want 0 ending %q:\n%s", ran.exit, ran.output, want, ran.errors)
	}
	if after := fixture.originBranches(); after != before {
		test.Errorf("a dry run pushed:\n%s\nfrom\n%s", after, before)
	}
	if called := fixture.ghCalled(); called != nil {
		test.Errorf("a dry run ran gh %q", called)
	}
	if tiers := fixture.testsRan(); len(tiers) != 1 {
		test.Errorf("a dry run ran the tests check in %q, want once", tiers)
	}
}

// A branch origin already has is refused naming it, before any check runs, and never overwritten: here main's tip,
// which the head descends from, so a push would have moved it on.
func TestSubmitRefusesABranchOriginHas(test *testing.T) {
	test.Parallel()
	fixture := newSubmitFixture(test)
	fixture.git(fixture.repository, "push", "-q", "origin", "main:refs/heads/"+submitFixtureBranch)
	before := fixture.originBranches()
	ran := fixture.submit(nil, "--task", fixtureTask, "--title", submitFixtureTitle)
	want := "steward: origin already has the branch " + submitFixtureBranch + ", at "
	if ran.exit != 1 || ran.output != "" || !strings.Contains(ran.errors, want) {
		test.Fatalf("submit exited %d and said %q, want 1 saying %q:\n%s", ran.exit, ran.output, want, ran.errors)
	}
	if after := fixture.originBranches(); after != before {
		test.Errorf("submit moved origin's branches:\n%s\nfrom\n%s", after, before)
	}
	if called, tiers := fixture.ghCalled(), fixture.testsRan(); called != nil || len(tiers) != 0 {
		test.Errorf("a refused submit ran gh %q and the tests in %q", called, tiers)
	}
}

// A branch is made of the title's words, lowered, hyphens between them, its task's `(#<id>)` left out, and cut at a
// whole word to the most it takes; and a title gets its task added once.
func TestSubmitNamesTheBranchAndTitle(test *testing.T) {
	test.Parallel()
	for _, named := range []struct{ title, branch, titled string }{
		{"Cohere-go: a verb (#" + fixtureTask + ")", "integrate/" + fixtureTask + "-cohere-go-a-verb",
			"Cohere-go: a verb (#" + fixtureTask + ")"},
		// integrate/tskfix1-one is 21 characters, so a word of 18 after it fits the 40 and one of 19 doesn't.
		{"one " + strings.Repeat("w", 18), "integrate/" + fixtureTask + "-one-" + strings.Repeat("w", 18),
			"one " + strings.Repeat("w", 18) + " (#" + fixtureTask + ")"},
		{"one " + strings.Repeat("w", 19), "integrate/" + fixtureTask + "-one",
			"one " + strings.Repeat("w", 19) + " (#" + fixtureTask + ")"},
	} {
		if branch := submitBranch(named.title, fixtureTask); branch != named.branch || len(branch) > submitBranchMost {
			test.Errorf("the branch of %q is %q, want %q", named.title, branch, named.branch)
		}
		if titled := submitTitle(named.title, fixtureTask); titled != named.titled {
			test.Errorf("the title %q is %q, want %q", named.title, titled, named.titled)
		}
	}
}
