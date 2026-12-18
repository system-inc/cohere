//go:build unix

package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/documentation_data/capture"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// verify --preflight-only (integrate_job_preflight_only.go, #tr0fb8a): the integrate job's preflight run where a
// pull request is queued from, on the merge GitHub's queue would make, so each refusal that cost a queue cycle is said
// in seconds.

// preflightOnlyRan is what a preflight-only run did: its exit and what it printed to its output and its errors.
type preflightOnlyRan struct {
	exit   int
	output string
	errors string
}

// preflightOnly runs verify --preflight-only with arguments in the fixture's repository, where main is checked
// out, as whoever queues a pull request runs it, environment added to the fixture's. Its user cache, where the
// documentation check keeps its passes, is under the fixture's home (preflightOnlyReplay), never the
// account's: `HOME` names it on macOS and `XDG_CACHE_HOME`, which a Linux runner may set, elsewhere. Its land scan is
// a stand-in passing every text (preflightOnlyLandScanPasses), never the house's a machine that has one names,
// unless environment names another or none, the last of a name being the one a child reads.
func (fixture *integrateJobFixture) preflightOnly(environment []string, arguments ...string) preflightOnlyRan {
	fixture.test.Helper()
	run := exec.Command(fixture.wrapper, append([]string{"verify", "--preflight-only"}, arguments...)...)
	run.Dir, run.Env = fixture.repository, append(append(slices.Clip(fixture.environment),
		"XDG_CACHE_HOME="+filepath.Join(fixture.home, ".cache"),
		preflightOnlyLandScanVariable+"="+writeLandScanStandIn(fixture.test, preflightOnlyLandScanPasses)),
		environment...)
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

// preflightOnlyTitle is the title each fixture's pull request carries, and preflightOnlyNumber its number.
const (
	preflightOnlyTitle  = "a module measured and gated"
	preflightOnlyNumber = "7"
)

// preflightOnlyArguments are a preflight-only run's arguments for head onto main, title its title.
func (fixture *integrateJobFixture) preflightOnlyArguments(head string, title string) []string {
	fixture.test.Helper()
	return []string{"--pull-request-head", head, "--task", fixtureTask, "--title", title, "--pull-request",
		preflightOnlyNumber, "--onto", fixture.git(fixture.repository, "rev-parse", "main")}
}

// candidateFromMain makes worktree name a branch from main as it is now, and returns it.
func (fixture *integrateJobFixture) candidateFromMain(name string) string {
	fixture.test.Helper()
	fixture.git(fixture.repository, "worktree", "add", "-q", "-b", name, fixture.worktree(name), "main")
	return fixture.worktree(name)
}

// preflightOnlyJudge is a judge in main's tree as the integrate job is one in cohere's: command/steward setting, for
// what it starts, the variable a constant of another package of the module names, as needs.SwiftUnlaidVariable was
// named when J-4ph6afk renamed it, and the package reading it.
var preflightOnlyJudge = map[string]string{
	"command/steward/judge.go": "package main\n\nimport (\n\t\"os\"\n\n\t\"example.com/fixture/needs\"\n)\n\n" +
		"func main() { _ = os.Setenv(needs.SwiftVariable, \"uninstalled\") }\n",
	"needs/needs.go": "package needs\n\nconst SwiftVariable = \"COHERE_FIXTURE_SWIFT\"\n",
}

// Each refusal that cost a queue cycle is said by the preflight alone, in the integrate job's own words, from the
// pull request's head, exiting 1 (#tr0fb8a): a subject over 72 (J-tsygh28); a second line with no blank one before
// it, which git reads into the subject; an area that names no folder (#13); a title holding `=` (J-crpmm9v); a head
// main already holds; a variable the judge sets renamed (J-4ph6afk); and a head that conflicts with main, which
// GitHub's queue makes no merge of. No ref of the repository moves.
func TestThePreflightAloneRefusesWhatCostAQueueCycle(test *testing.T) {
	test.Parallel()
	for _, refused := range []struct {
		name string
		// make readies the fixture and returns the head and the title its pull request carries.
		make func(fixture *integrateJobFixture) (string, string)
		want []string
	}{
		{"a subject over 72", func(fixture *integrateJobFixture) (string, string) {
			fixture.git(fixture.worktree("a"), "commit", "-q", "--allow-empty", "-m",
				"base: "+strings.Repeat("a subject that says too much ", 3)+"(#"+fixtureTask+")")
			return "a", preflightOnlyTitle
		}, []string{"103 characters, over 72", "a landing's commits read `area: what changed (#task)`"}},
		{"a second line with no blank before it", func(fixture *integrateJobFixture) (string, string) {
			fixture.git(fixture.worktree("a"), "commit", "-q", "--allow-empty", "-m", "base: a subject (#"+
				fixtureTask+")\nand a second line with no blank one before it, which git reads into the subject")
			return "a", preflightOnlyTitle
		}, []string{"base: a subject (#" + fixtureTask + ") and a second line with no blank one before it",
			"over 72"}},
		{"an area that names no folder", func(fixture *integrateJobFixture) (string, string) {
			fixture.git(fixture.worktree("a"), "commit", "-q", "--allow-empty", "-m",
				"swift: a folder the tree lacks (#"+fixtureTask+")")
			return "a", preflightOnlyTitle
		}, []string{`"swift" names no folder or top-level file in the tree`}},
		{"a title holding =", func(fixture *integrateJobFixture) (string, string) {
			return "a", "builds with -mod=mod"
		}, []string{"pull request #" + preflightOnlyNumber + "'s title holds a character outside letters, digits, " +
			"spaces and " + pullRequestTitleAllowed + " at byte 16"}},
		{"a head main already holds", func(fixture *integrateJobFixture) (string, string) {
			fixture.landedMain()
			return "a", preflightOnlyTitle
		}, []string{"nothing to integrate, and no gate runs: main already holds "}},
		{"a variable the judge sets renamed", func(fixture *integrateJobFixture) (string, string) {
			fixture.commitOn(fixture.worktree("a"), preflightOnlyJudge, "base: a judge")
			fixture.landedMain()
			fixture.commitOn(fixture.candidateFromMain("c"), map[string]string{"needs/needs.go": "package needs\n\n" +
				"const SwiftVariable = \"COHERE_FIXTURE_RENAMED\"\n"}, "needs: the Swift skip reads its new name")
			return "c", preflightOnlyTitle
		}, []string{"main's integrate job hands the candidate's tests COHERE_FIXTURE_SWIFT, which main's tree reads " +
			"and the merge's no longer does, and the merge reads COHERE_FIXTURE_RENAMED, which that judge doesn't " +
			"set"}},
		{"a head that conflicts with main", func(fixture *integrateJobFixture) (string, string) {
			fixture.commitOn(fixture.worktree("a"), map[string]string{"base.txt": "a's own\n"}, "base: a's base")
			fixture.commitOn(fixture.repository, map[string]string{"base.txt": "main's own\n"}, "base: main's base")
			return "a", preflightOnlyTitle
		}, []string{"doesn't merge onto main at ",
			"so GitHub's queue makes no merge to judge: it conflicts in base.txt"}},
	} {
		test.Run(refused.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			branch, title := refused.make(fixture)
			head := fixture.git(fixture.repository, "rev-parse", branch)
			refs := fixture.git(fixture.repository, "for-each-ref")
			started := time.Now()
			ran := fixture.preflightOnly(nil, fixture.preflightOnlyArguments(head, title)...)
			// Said, never held to a bound: a loaded machine's seconds aren't the preflight's.
			test.Logf("the preflight refused in %s", time.Since(started).Round(time.Millisecond))
			if ran.exit != 1 || ran.output != "" {
				test.Fatalf("the preflight exited %d and said %q, want 1 and nothing:\n%s", ran.exit, ran.output,
					ran.errors)
			}
			for _, want := range refused.want {
				if !strings.Contains(ran.errors, "steward: ") || !strings.Contains(ran.errors, want) {
					test.Errorf("the preflight doesn't say %q:\n%s", want, ran.errors)
				}
			}
			if after := fixture.git(fixture.repository, "for-each-ref"); after != refs {
				test.Errorf("the preflight moved the repository's refs:\n%s\nfrom\n%s", after, refs)
			}
			if calls := string(readMaybeMissing(test, fixture.goCalls)); strings.Contains(calls, "vet") {
				test.Errorf("a refused preflight type-checked anyway: %s", calls)
			}
		})
	}
}

// A clean head passes: merged onto origin/main's tip when no --onto names another and no merge group of the queue is
// fetched, the judge's variables said, its tree vetted through a pool token with the proxy and the checksum database
// off, here the whole module since the head brings go.mod, and its last line `preflight clean onto <commit>
// (origin/main, fetched <age> ago), <the landing's subject>, <seconds>`, exiting 0, no ref of the repository moved. A
// head that adds a variable of its own beside a judge's, renaming none, passes the same way.
func TestThePreflightAlonePassesACleanHead(test *testing.T) {
	test.Parallel()
	for _, clean := range []struct {
		name string
		make func(fixture *integrateJobFixture) string
		said string
	}{
		{"a module", func(fixture *integrateJobFixture) string { return "a" }, "nothing"},
		{"a variable of its own beside the judge's", func(fixture *integrateJobFixture) string {
			fixture.commitOn(fixture.worktree("a"), preflightOnlyJudge, "base: a judge")
			fixture.landedMain()
			fixture.commitOn(fixture.candidateFromMain("c"), map[string]string{"needs/own.go": "package needs\n\n" +
				"const OwnVariable = \"COHERE_FIXTURE_OWN\"\n"}, "needs: a variable of its own")
			return "c"
		}, "COHERE_FIXTURE_SWIFT"},
	} {
		test.Run(clean.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			head := fixture.git(fixture.repository, "rev-parse", clean.make(fixture))
			fixture.git(fixture.repository, "update-ref", "refs/remotes/origin/main", "main")
			refs := fixture.git(fixture.repository, "for-each-ref")
			ran := fixture.preflightOnly(nil, "--pull-request-head", head, "--task", fixtureTask, "--title",
				preflightOnlyTitle+" (#"+fixtureTask+")")
			want := "preflight clean onto " + shortCommit(fixture.git(fixture.repository, "rev-parse", "main")) +
				" (origin/main, fetched "
			subject := " ago), Land #" + fixtureTask + ": " + preflightOnlyTitle + ", "
			if ran.exit != 0 || !strings.HasPrefix(ran.output, want) || !strings.Contains(ran.output, subject) ||
				strings.Contains(ran.output, "unchecked") || strings.Count(ran.output, "\n") != 1 {
				test.Fatalf("the preflight exited %d and said %q, want 0 and %q then %q:\n%s", ran.exit, ran.output,
					want, subject, ran.errors)
			}
			for _, said := range []string{"steward: preflight-only merged " + shortCommit(head) + " onto main at ",
				" hands the candidate's tests " + clean.said + "\n",
				"steward: preflight-only type-check: go vet passed"} {
				if !strings.Contains(ran.errors, said) {
					test.Errorf("the preflight doesn't say %q:\n%s", said, ran.errors)
				}
			}
			if calls := string(readMaybeMissing(test, fixture.goCalls)); !strings.Contains(calls, "vet ") ||
				!strings.Contains(calls, " | proxy off | sum database off") {
				test.Errorf("the preflight never vetted the merge's tree offline: %q", calls)
			}
			if after := fixture.git(fixture.repository, "for-each-ref"); after != refs {
				test.Errorf("the preflight moved the repository's refs:\n%s\nfrom\n%s", after, refs)
			}
		})
	}
}

// A head that calls a function main has since renamed merges clean as text and doesn't build, as #150 and #151 did
// (#tr0fb8a): the preflight vets the merge's tree with the test's own go, the package the head changes and none
// other, and refuses in go's words, naming the file and line, exiting 1.
func TestThePreflightAloneRefusesAMergeThatDoesntTypeCheck(test *testing.T) {
	test.Parallel()
	goPath := needs.Tool(test, "go", "the type-check runs go vet itself")
	fixture := newIntegrateJobFixture(test)
	writeFixtureFile(test, filepath.Join(fixture.worktree("a"), "alpha", "alpha.go"),
		"package alpha\n\n// Upper is text as it was.\nfunc Upper(text string) string { return text }\n")
	fixture.git(fixture.worktree("a"), "add", ".")
	fixture.git(fixture.worktree("a"), "commit", "-q", "-m", fixtureSubject("alpha's function"))
	fixture.git(fixture.repository, "merge", "-q", "--no-ff", "-m", "Merge a", "a")
	candidate := fixture.candidateFromMain("c")
	fixture.commitOn(fixture.repository, map[string]string{"alpha/alpha.go": "package alpha\n\n" +
		"// Shout is text as it was.\nfunc Shout(text string) string { return text }\n"}, "alpha: Upper is Shout")
	fixture.commitOn(candidate, map[string]string{"beta/beta.go": "package beta\n\n" +
		"import \"example.com/fixture/alpha\"\n\n// Said is word as alpha says it.\n" +
		"func Said(word string) string {\n\treturn alpha.Upper(word)\n}\n"}, "beta: says words through alpha")
	head := fixture.git(candidate, "rev-parse", "HEAD")
	ran := fixture.preflightOnly(own_go_cache.Environment([]string{"PATH=" + filepath.Dir(goPath) +
		string(os.PathListSeparator) + os.Getenv("PATH"), "GOENV=off", "GOTOOLCHAIN=local", "GOPROXY=off",
		"GOSUMDB=off"}, test.TempDir()), fixture.preflightOnlyArguments(head, preflightOnlyTitle)...)
	if ran.exit != 1 || ran.output != "" {
		test.Fatalf("the preflight exited %d and said %q, want 1 and nothing:\n%s", ran.exit, ran.output, ran.errors)
	}
	for _, want := range []string{"beta/beta.go:7:15: undefined: alpha.Upper",
		"steward: the merge's tree doesn't type-check: go vet exited 1 after ",
		" on 1 package, the ones the merge changes and their importers, in go's words before this"} {
		if !strings.Contains(ran.errors, want) {
			test.Errorf("the preflight doesn't say %q:\n%s", want, ran.errors)
		}
	}
}

// A head that deletes a package main's unchanged code still imports merges clean as text and doesn't build: the
// preflight vets the importer, which the head never touched, as one importing a package the merge took away
// (importGraph.reruns), and refuses in go's words naming its file, exiting 1.
func TestThePreflightAloneRefusesAMergeThatDeletesAnImportedPackage(test *testing.T) {
	test.Parallel()
	goPath := needs.Tool(test, "go", "the type-check runs go vet itself")
	fixture := newIntegrateJobFixture(test)
	fixture.commitOn(fixture.worktree("a"), map[string]string{
		"alpha/alpha.go": "package alpha\n\n// Upper is text as it was.\nfunc Upper(text string) string { return text }\n",
		"beta/beta.go": "package beta\n\nimport \"example.com/fixture/alpha\"\n\n// Said is word as alpha says it.\n" +
			"func Said(word string) string {\n\treturn alpha.Upper(word)\n}\n",
	}, "beta: says words through alpha")
	fixture.git(fixture.repository, "merge", "-q", "--no-ff", "-m", "Merge a", "a")
	candidate := fixture.candidateFromMain("c")
	fixture.git(candidate, "rm", "-q", "alpha/alpha.go", "alpha/alpha_test.go")
	fixture.git(candidate, "commit", "-q", "-m", "base: alpha is gone (#"+fixtureTask+")")
	head := fixture.git(candidate, "rev-parse", "HEAD")
	ran := fixture.preflightOnly(own_go_cache.Environment([]string{"PATH=" + filepath.Dir(goPath) +
		string(os.PathListSeparator) + os.Getenv("PATH"), "GOENV=off", "GOTOOLCHAIN=local"}, test.TempDir()),
		fixture.preflightOnlyArguments(head, preflightOnlyTitle)...)
	if ran.exit != 1 || ran.output != "" {
		test.Fatalf("the preflight exited %d and said %q, want 1 and nothing:\n%s", ran.exit, ran.output, ran.errors)
	}
	for _, want := range []string{
		"beta/beta.go:3:8: ",
		"steward: the merge's tree doesn't type-check: go vet exited 1 ",
		" on 1 package, the ones the merge changes and their importers, in go's words before this",
	} {
		if !strings.Contains(ran.errors, want) {
			test.Errorf("the preflight doesn't say %q:\n%s", want, ran.errors)
		}
	}
	// The real go vet ran on the fixture's home with its telemetry off, so it opened no counters and started no child
	// that outlives it, writing into the home while the test's cleanup removes it (#dg50n61).
	for _, configuration := range []string{"Library/Application Support", ".config"} {
		local := filepath.Join(fixture.home, filepath.FromSlash(configuration), "go", "telemetry", "local")
		if _, statError := os.Stat(local); !errors.Is(statError, fs.ErrNotExist) {
			test.Errorf("go's telemetry wrote %s on the fixture's home (%v), so its child may outlive the test", local,
				statError)
		}
	}
}

// committedAt makes a commit of main's tree on main as a merge group of the queue, committed at when, and returns it.
func (fixture *integrateJobFixture) committedAt(when time.Time) string {
	fixture.test.Helper()
	committing := exec.Command("git", "commit-tree", "-p", "main", "-m", "Merge pull request #6 from queued",
		"main^{tree}")
	committing.Dir = fixture.repository
	committing.Env = append(slices.Clip(fixture.environment), "GIT_COMMITTER_DATE="+strconv.FormatInt(when.Unix(), 10)+
		" +0000")
	output, commitError := committing.CombinedOutput()
	if commitError != nil {
		fixture.test.Fatalf("git commit-tree at %s: %v\n%s", when, commitError, output)
	}
	return strings.TrimSpace(string(output))
}

// With no --onto, the merge goes onto the newest by committer date of origin/main and the queue's merge groups as the
// repository last fetched them (preflightOnlyOntoRefs), and the clean line says which and how long ago it was
// fetched: a group queued ahead of main is the base, as GitHub's queue builds on it; a group that landed, main's tip
// itself, or one older than main, is not; and with neither fetched the preflight refuses, naming the fetch.
func TestThePreflightAloneMergesOntoTheNewestFetchedQueueEntry(test *testing.T) {
	test.Parallel()
	queue := "refs/remotes/origin/gh-readonly-queue/main/"
	for _, based := range []struct {
		name string
		// make writes the fixture's remote refs and returns the commit the merge should go onto and its ref's short
		// name, both empty when the preflight should refuse.
		make func(fixture *integrateJobFixture) (string, string)
	}{
		{"a group queued ahead of main", func(fixture *integrateJobFixture) (string, string) {
			fixture.git(fixture.repository, "update-ref", "refs/remotes/origin/main", "main")
			ahead := fixture.committedAt(time.Now().Add(time.Hour))
			fixture.git(fixture.repository, "update-ref", queue+"pr-6-ahead", ahead)
			return ahead, "origin/gh-readonly-queue/main/pr-6-ahead"
		}},
		{"a group that landed and one older than main", func(fixture *integrateJobFixture) (string, string) {
			fixture.git(fixture.repository, "update-ref", "refs/remotes/origin/main", "main")
			fixture.git(fixture.repository, "update-ref", queue+"pr-5-landed", "main")
			fixture.git(fixture.repository, "update-ref", queue+"pr-4-older",
				fixture.committedAt(time.Now().Add(-time.Hour)))
			return fixture.git(fixture.repository, "rev-parse", "main"), "origin/main"
		}},
		{"neither fetched", func(fixture *integrateJobFixture) (string, string) { return "", "" }},
	} {
		test.Run(based.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			onto, reference := based.make(fixture)
			head := fixture.git(fixture.repository, "rev-parse", "a")
			ran := fixture.preflightOnly(nil, "--pull-request-head", head, "--task", fixtureTask, "--title",
				preflightOnlyTitle)
			if onto == "" {
				want := "neither origin/main nor a merge group of GitHub's queue is fetched into this repository"
				if ran.exit != 1 || ran.output != "" || !strings.Contains(ran.errors, want) {
					test.Fatalf("the preflight exited %d and said %q, want 1 saying %q:\n%s", ran.exit, ran.output,
						want, ran.errors)
				}
				return
			}
			want := "preflight clean onto " + shortCommit(onto) + " (" + reference + ", fetched "
			if ran.exit != 0 || !strings.HasPrefix(ran.output, want) || !strings.Contains(ran.output, " ago), ") {
				test.Fatalf("the preflight exited %d and said %q, want 0 and %q:\n%s", ran.exit, ran.output, want,
					ran.errors)
			}
			if said := "onto main at " +
				shortCommit(onto) +
				" (" +
				reference +
				", fetched "; !strings.Contains(ran.errors,
				said) {
				test.Errorf("the preflight doesn't say %q:\n%s", said, ran.errors)
			}
		})
	}
}

// The Swift guard runs as far as the machine can see it (preflightOnlySwift): where the root of installed sets is here,
// the job's own check runs on it, passing a set installed and refusing in the job's words one that isn't; where it
// isn't, it never refuses: a Package.resolved that is main's passes saying nothing, since main's own jobs build from
// its set, and one that isn't main's passes saying in one line that it changed and the job's own guard decides, which
// the clean line carries too, so a caller reading only it reads that this machine didn't check it.
func TestThePreflightAloneRunsTheSwiftGuardAsFarAsItSees(test *testing.T) {
	test.Parallel()
	unseenLine := "steward: preflight can't see Shackler's installed Swift sets: Package.resolved changed (none to " +
		swiftResolvedFixtureSha + "), so the job's own guard decides\n"
	for _, guarded := range []struct {
		name string
		// installed writes the set for the fixture's file, unseen points the guard at a root that isn't here, and mains
		// lands the file on main before the candidate.
		installed, unseen, mains bool
		// refused is what a refusal says, empty for a run that passes, and said the line a passing run says, empty
		// for one that says nothing of Swift.
		refused, said string
	}{
		{"installed here", true, false, false, "", ""},
		{"not installed here", false, false, false, "no resolved set of cohere-swift's packages is installed at ", ""},
		{"unseen and main's own", false, true, true, "", ""},
		{"unseen and not main's", false, true, false, "", unseenLine},
	} {
		test.Run(guarded.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.withSwiftPackage(guarded.installed)
			branch := "a"
			if guarded.mains {
				fixture.landedMain()
				fixture.commitOn(fixture.candidateFromMain("c"), map[string]string{"alpha/beta.txt": "beta\n"},
					"alpha: a file beside the Swift package")
				branch = "c"
			}
			environment := []string{}
			if guarded.unseen {
				environment = append(environment, integrateJobSwiftResolvedVariable+"="+filepath.Join(test.TempDir(),
					"not here"))
			}
			ran := fixture.preflightOnly(environment, fixture.preflightOnlyArguments(fixture.git(fixture.repository,
				"rev-parse", branch), preflightOnlyTitle)...)
			if guarded.refused != "" {
				if ran.exit != 1 || !strings.Contains(ran.errors, guarded.refused) {
					test.Fatalf("the preflight exited %d, want 1 saying %q:\n%s", ran.exit, guarded.refused, ran.errors)
				}
				return
			}
			if ran.exit != 0 || !strings.HasPrefix(ran.output, "preflight clean onto ") ||
				!strings.Contains(ran.output, " (named by --onto), ") {
				test.Fatalf("the preflight exited %d and said %q, want 0 and clean:\n%s", ran.exit, ran.output,
					ran.errors)
			}
			if saidSwift := strings.Contains(
				ran.errors,
				"can't see Shackler's installed Swift sets",
			); (guarded.said == "" &&
				saidSwift) || (guarded.said != "" && strings.Count(ran.errors, guarded.said) != 1) {
				test.Errorf("the preflight's Swift line, want %q once or none:\n%s", guarded.said, ran.errors)
			}
			unchecked := "; unchecked here: " + strings.TrimPrefix(guarded.said, "steward: ")
			if (guarded.said == "" && strings.Contains(ran.output, "unchecked")) ||
				(guarded.said != "" && !strings.HasSuffix(ran.output, unchecked)) {
				test.Errorf("the clean line %q, want it to end %q when the guard couldn't check here, and to say "+
					"nothing unchecked when it could", ran.output, unchecked)
			}
		})
	}
}

// --preflight-only takes the pull request's head, its task and its title, and --onto and --pull-request beside them,
// and refuses what belongs to another run: --merge and --message, which the merge it makes and the title stand for,
// and --fill; and no other run takes its options.
func TestThePreflightAlonesOptionsAreItsOwn(test *testing.T) {
	test.Parallel()
	parsed, parseError := parseIntegrateJobOptions([]string{"--preflight-only", "--pull-request-head", "abc",
		"--task=#" + fixtureTask, "--title", " a title ", "--onto", "main", "--pull-request", "#35"}, stewardInputs{})
	if parseError != nil || parsed != (integrateJobOptions{PreflightOnly: true, PullRequestHead: "abc",
		Task: fixtureTask, Title: "a title", Onto: "main", PullRequest: "35"}) {
		test.Errorf("the options read %+v, %v", parsed, parseError)
	}
	whole := "--preflight-only --pull-request-head abc --task t --title x"
	for _, refused := range []struct{ arguments, want string }{
		{whole + " --merge " + strings.Repeat("a", 40), `"--merge" is none of them: what it judges`},
		{whole + " --message m", "takes no --message"},
		{whole + " --fill", `"--fill" is none of them: what it judges`},
		{"--preflight-only --pull-request-head abc --task t", "needs --pull-request-head"},
		{whole + " --pull-request seven", "is none"},
		{"--task t --title x", "--title only with --preflight-only"},
		{"--task t --onto main", "--onto only with --preflight-only"},
	} {
		if _, parseError := parseIntegrateJobOptions(strings.Fields(refused.arguments),
			stewardInputs{}); parseError == nil ||
			!strings.Contains(parseError.Error(), refused.want) {
			test.Errorf("%s read with %v, want an error saying %q", refused.arguments, parseError, refused.want)
		}
	}
}

// preflightOnlyReplay is the preflight's documentation replay store under the fixture's user cache
// (preflightOnlyReplayDirectory).
func (fixture *integrateJobFixture) preflightOnlyReplay() string {
	return filepath.Join(userCacheDirectoryIn(fixture.home), "cohere", "preflight-only", "replay")
}

// documented commits to worktree a the documentation's generator, the change log it renders and a package under the
// root it recaptures from, so the merge's tree has documentation to check and inputs to key (documentationKeyAt). go
// stands in for the generator's -check, failing it when INTEGRATE_JOB_DOCUMENTATION_FAILS is set or the tree holds
// documentation/stale.
func (fixture *integrateJobFixture) documented() {
	fixture.test.Helper()
	fixture.commitOn(fixture.worktree("a"), map[string]string{
		"internal/documentation_data/tools/generate/main.go": "package main\n\nfunc main() {}\n",
		"CHANGELOG.md": "# Changes\n",
		capture.Root + "/rule/rule_test.go": "package rule\n\nimport \"testing\"\n\n" +
			"func TestRule(test *testing.T) {}\n",
	}, "base: the documentation's generator and change log")
}

// documentationChecks counts the documentation check's runs over the fixture's preflights, as go records them.
func (fixture *integrateJobFixture) documentationChecks() int {
	fixture.test.Helper()
	calls := string(readMaybeMissing(fixture.test, fixture.goCalls))
	return strings.Count(calls, "run "+documentationGenerator+" -check")
}

// preflightOnlyScratch is a temporary directory of the test's own for a preflight's `TMPDIR`, resolved, and the
// variable that names it, so a test can read what the preflight left there.
func preflightOnlyScratch(test *testing.T) (string, string) {
	test.Helper()
	directory, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	return directory, "TMPDIR=" + directory
}

// The preflight runs the integrate job's documentation check on the merge's tree (#04f7kga), as reorg C's merge
// learned only after 40 minutes on Shackler that its rules.json was stale: a merge whose documentation is stale is
// refused in the job's words, naming the recapture, exiting 1 and recording no pass; one whose documentation is current
// passes, its pass recorded and the clean line saying it was checked. Either way the check ran offline in the
// type-check's own export, under the preflight's temporary directory, and the export is gone after.
func TestThePreflightAloneRunsTheDocumentationCheck(test *testing.T) {
	test.Parallel()
	for _, checked := range []struct {
		name  string
		stale bool
	}{
		{"stale", true},
		{"current", false},
	} {
		test.Run(checked.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.documented()
			scratch, scratchVariable := preflightOnlyScratch(test)
			environment := []string{scratchVariable}
			if checked.stale {
				environment = append(environment, "INTEGRATE_JOB_DOCUMENTATION_FAILS=1")
			}
			ran := fixture.preflightOnly(environment, fixture.preflightOnlyArguments(fixture.git(fixture.repository,
				"rev-parse", "a"), preflightOnlyTitle)...)
			if calls := string(readMaybeMissing(test, fixture.goCalls)); !strings.Contains(calls,
				"run "+documentationGenerator+" -check | proxy off | sum database off") {
				test.Errorf("the preflight never ran the documentation check offline: %q", calls)
			}
			runs := strings.Fields(string(readMaybeMissing(test, fixture.goRuns)))
			if len(runs) != 1 || !strings.HasPrefix(runs[0], filepath.Join(scratch, "cohere-preflight-only-")) ||
				filepath.Base(runs[0]) != "tree" {
				test.Errorf("the documentation check ran in %q, want once in the export under %s", runs, scratch)
			}
			if left, readError := os.ReadDir(scratch); readError != nil || len(left) != 0 {
				test.Errorf("the preflight left %v in its temporary directory (%v), want its export removed", left,
					readError)
			}
			// A store that never recorded a pass has no directory for the step.
			records, recordsError := os.ReadDir(filepath.Join(fixture.preflightOnlyReplay(), "steps",
				"documentation"))
			if recordsError != nil && !errors.Is(recordsError, os.ErrNotExist) {
				test.Fatal(recordsError)
			}
			if checked.stale {
				if ran.exit != 1 || ran.output != "" {
					test.Fatalf("the preflight exited %d and said %q, want 1 and nothing:\n%s", ran.exit, ran.output,
						ran.errors)
				}
				for _, want := range []string{
					"steward: the documentation is stale, so nothing landed: recapture it with `" +
						documentationRecapture + "`",
					"steward: the integrate job would refuse the merge at its documentation check, which exited 1 ",
				} {
					if !strings.Contains(ran.errors, want) {
						test.Errorf("the preflight doesn't say %q:\n%s", want, ran.errors)
					}
				}
				if len(records) != 0 {
					test.Errorf("a stale check recorded a pass: %v", records)
				}
				return
			}
			if ran.exit != 0 || !strings.Contains(ran.output, ", documentation checked in ") {
				test.Fatalf("the preflight exited %d and said %q, want 0 and the documentation checked:\n%s", ran.exit,
					ran.output, ran.errors)
			}
			for _, want := range []string{"steward: the documentation is current",
				"steward: preflight-only documentation: checked in "} {
				if !strings.Contains(ran.errors, want) {
					test.Errorf("the preflight doesn't say %q:\n%s", want, ran.errors)
				}
			}
			if len(records) != 1 {
				test.Errorf("the check's pass was recorded %d times, want once", len(records))
			}
		})
	}
}

// The preflight checks the merge's documentation, never the head's (#04f7kga): main holds documentation/stale, which
// the head never saw, so the head's tree alone passes the check and the merge's, as the queue makes it, fails it.
func TestThePreflightAloneChecksTheMergesDocumentationNotTheHeads(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.documented()
	head := fixture.git(fixture.repository, "rev-parse", "a")
	fixture.commitOn(fixture.repository, map[string]string{"documentation/stale": "main's documentation moved\n"},
		"base: main's documentation moves on")
	_, scratchVariable := preflightOnlyScratch(test)
	ran := fixture.preflightOnly([]string{scratchVariable}, fixture.preflightOnlyArguments(head,
		preflightOnlyTitle)...)
	if ran.exit != 1 || !strings.Contains(ran.errors,
		"steward: the integrate job would refuse the merge at its documentation check, which exited 1 ") {
		test.Fatalf(
			"the preflight exited %d, want 1 and the merge's documentation refused, as main's stale file makes "+
				"it:\n%s",
			ran.exit,
			ran.errors,
		)
	}
}

// A preflight of a merge whose documentation's inputs are a recorded pass's replays it (#04f7kga), the generator's
// -check not run again and the clean line saying it replayed: the same merge made again. One whose change reaches what
// the key reads, the change log the documentation renders, runs it again.
func TestThePreflightAloneReplaysTheDocumentationWhenNothingItReadsChanged(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name string
		// change readies the second preflight's head and returns its branch.
		change   func(fixture *integrateJobFixture) string
		replayed bool
	}{
		{"the same merge again", func(fixture *integrateJobFixture) string { return "a" }, true},
		{"the change log it renders", func(fixture *integrateJobFixture) string {
			fixture.commitOn(fixture.worktree("a"), map[string]string{"CHANGELOG.md": "# Changes\n\n- one more\n"},
				"base: one more change")
			return "a"
		}, false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.documented()
			first := fixture.preflightOnly(nil, fixture.preflightOnlyArguments(fixture.git(fixture.repository,
				"rev-parse", "a"), preflightOnlyTitle)...)
			if first.exit != 0 || !strings.Contains(first.output, ", documentation checked in ") {
				test.Fatalf("the first preflight exited %d and said %q, want 0 and checked:\n%s", first.exit,
					first.output, first.errors)
			}
			second := fixture.preflightOnly(nil, fixture.preflightOnlyArguments(fixture.git(fixture.repository,
				"rev-parse", row.change(fixture)), preflightOnlyTitle)...)
			if second.exit != 0 {
				test.Fatalf("the second preflight exited %d:\n%s", second.exit, second.errors)
			}
			want := map[bool]int{true: 1, false: 2}[row.replayed]
			if runs := fixture.documentationChecks(); runs != want {
				test.Errorf("the documentation check ran %d times over the two preflights, want %d:\n%s", runs, want,
					second.errors)
			}
			said := map[bool]string{true: ", documentation replayed in ", false: ", documentation checked in "}
			if !strings.Contains(second.output, said[row.replayed]) {
				test.Errorf("the second preflight's clean line %q, want it to say %q", second.output,
					said[row.replayed])
			}
			replayed := strings.Contains(second.errors, "steward: skipped documentation: replayed, key ")
			if replayed != row.replayed {
				test.Errorf("the second preflight says the documentation replayed %t, want %t:\n%s", replayed,
					row.replayed, second.errors)
			}
		})
	}
}
