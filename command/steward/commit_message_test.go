//go:build unix

package main

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// A landing whose commits break our subject convention is refused, naming each commit, its subject and why: over 72
// characters, no area, or an area that names no folder or top-level file in the tree, with the one it likely meant.
// A merge needs no area but is held to the length. A branch that names no task, or two, is refused unless one is
// given, and several commits need a message. The integrate job's preflight reads them so (integrateJobPreflight).
func TestALandingRefusesSubjectsWeDoNotWrite(test *testing.T) {
	test.Parallel()
	// subjectOf is the landing's subject as the preflight makes it from what the worktree brings onto main, or the
	// first refusal.
	subjectOf := func(fixture *repositoryFixture, options landingOptions) (string, string) {
		test.Helper()
		head := fixture.git(fixture.worktree("a"), "rev-parse", "HEAD")
		mainCommit := fixture.git(fixture.repository, "rev-parse", "main")
		commits, commitsError := branchCommits(fixture.repository, mainCommit, head)
		if commitsError != nil {
			test.Fatal(commitsError)
		}
		vocabulary, vocabularyError := subjectVocabulary(fixture.repository, head)
		if vocabularyError != nil {
			test.Fatal(vocabularyError)
		}
		if subjectsError := checkSubjects(commits, vocabulary); subjectsError != nil {
			return "", subjectsError.Error()
		}
		task, taskError := landingTask(commits, options.Task)
		if taskError != nil {
			return "", taskError.Error()
		}
		subject, subjectError := landingSubject(commits, task, options.Message)
		if subjectError != nil {
			return "", subjectError.Error()
		}
		return subject, ""
	}
	for _, refusal := range []struct {
		name    string
		subject string
		options landingOptions
		want    []string
	}{
		{name: "over 72", subject: "base: " + strings.Repeat("word ", 14) + "(#" + fixtureTask + ")",
			want: []string{"86 characters, over 72"}},
		{name: "no area", subject: "add the thing (#" + fixtureTask + ")",
			want: []string{"no `area: ` before what changed"}},
		{name: "an unknown area", subject: "golanguage: a thing (#" + fixtureTask + ")",
			want: []string{`"golanguage" names no folder or top-level file in the tree`, `("go_language" is one)`}},
		{name: "a top-level file by its whole name", subject: "go.mod: a thing (#" + fixtureTask + ")",
			want: []string{`"go.mod" names no folder or top-level file in the tree`, `("go" is one)`}},
		{name: "a top-level file by its whole name of two extensions",
			subject: "go.work.sum: a thing (#" + fixtureTask + ")",
			want:    []string{`"go.work.sum" names no folder or top-level file in the tree`, `("go.work" is one)`}},
		{name: "a top-level file by its name in capitals", subject: "README.md: a thing (#" + fixtureTask + ")",
			want: []string{`"README.md" names no folder or top-level file in the tree`, `("readme" is one)`}},
		{name: "a second task", subject: "base: another thing (#tskfix2)", options: landingOptions{Message: "things"},
			want: []string{"name 2 tasks, #" + fixtureTask + ", #tskfix2", "--task"}},
		{name: "a second commit", subject: fixtureSubject("another thing"),
			want: []string{"the branch brings 2 commits", "--message"}},
	} {
		test.Run(refusal.name, func(test *testing.T) {
			test.Parallel()
			fixture := newRepositoryFixture(test)
			worktreeA := fixture.worktree("a")
			writeFiles(test, worktreeA, map[string]string{"go_language/x.txt": "x\n", "go.mod": "x\n",
				"go.work.sum": "x\n", "README.md": "x\n"})
			fixture.git(worktreeA, "add", "go_language", "go.mod", "go.work.sum", "README.md")
			fixture.git(worktreeA, "commit", "-q", "-m", refusal.subject)
			subject, refused := subjectOf(fixture, refusal.options)
			if refused == "" {
				test.Fatalf("the landing was not refused, its subject %q", subject)
			}
			for _, want := range refusal.want {
				if !strings.Contains(refused, want) {
					test.Errorf("the refusal lacks %q:\n%s", want, refused)
				}
			}
		})
	}

	// The control: the same branch, its subject in our shape and its task and message given, makes its subject.
	fixture := newRepositoryFixture(test)
	fixture.git(fixture.worktree("a"), "merge", "-q", "--no-edit", "-m", "Merge main", "main")
	subject, refused := subjectOf(fixture, landingOptions{Task: "other1", Message: "a.txt added"})
	if refused != "" || subject != "Land #other1: a.txt added" {
		test.Errorf("a landing in our shape made the subject %q, refused %q, want the task and message given",
			subject, refused)
	}
}

// A merge of main needs no area even at a shallow history's edge, as the job history Loom copies is shallow (#tbtmxpd):
// there git log prints the merge with fewer parents than it has, so read from the log it was an ordinary commit and its
// subject was refused (J-0q4dm0t, #e94a6r4). The merge's own object names both parents, and that is what decides it.
func TestAMergeOfMainAtAShallowEdgeNeedsNoArea(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	worktreeA := fixture.worktree("a")
	fixture.commit(fixture.repository, "moved.txt")
	fixture.git(worktreeA, "merge", "-q", "--no-edit", "-m", "Merge main into a", "main")
	merge := fixture.git(worktreeA, "rev-parse", "HEAD")
	gitDirectory := fixture.git(fixture.repository, "rev-parse", "--absolute-git-dir")
	writeFixtureFile(test, filepath.Join(gitDirectory, "shallow"), merge+"\n")
	if parents := fixture.git(fixture.repository, "log", "-1", "--format=%P", merge); parents != "" {
		test.Fatalf("git log prints the shallow merge's parents %q, so this history isn't shallow at it", parents)
	}
	mainCommit := fixture.git(fixture.repository, "rev-parse", "main")
	commits, commitsError := branchCommits(fixture.repository, mainCommit, merge)
	if commitsError != nil {
		test.Fatal(commitsError)
	}
	if len(commits) != 1 || commits[0].Commit != merge || !commits[0].Merge {
		test.Fatalf("the branch's commits read %+v, want the one merge %s, read as a merge", commits, merge)
	}
	vocabulary, vocabularyError := subjectVocabulary(fixture.repository, merge)
	if vocabularyError != nil {
		test.Fatal(vocabularyError)
	}
	if subjectsError := checkSubjects(commits, vocabulary); subjectsError != nil {
		test.Errorf("the merge of main was refused: %v", subjectsError)
	}
}

// A head cut from a merge main holds brings its own commits alone, though that merge jumped the queue and is dated
// after the ones above it on main (#cnwe6m2). A walk by date lists the merge and its branch too, once main also holds a
// merge whose branch left before it: that branch reaches the commit below first, so everything left looks like main's
// before the walk comes down to the merge. The history is held to showing that, with no commit graph, or this proves
// nothing.
func TestAHeadCutFromAMergeThatJumpedTheQueueBringsItsOwnCommitsAlone(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	repository := fixture.repository
	second := 1700000000
	dated := func(after int, arguments ...string) {
		test.Helper()
		when := strconv.Itoa(second+after) + " +0000"
		dating := *fixture
		dating.environment = append(slices.Clip(fixture.environment), "GIT_AUTHOR_DATE="+when,
			"GIT_COMMITTER_DATE="+when)
		dating.git(repository, arguments...)
	}
	commit := func(after int, subject string) {
		test.Helper()
		dated(after, "commit", "-q", "--allow-empty", "-m", subject)
	}
	fixture.git(repository, "switch", "-q", "--orphan", "trunk")
	commit(0, "base: before")
	fixture.git(repository, "switch", "-q", "-c", "jumping")
	commit(8950, "base: the jumped merge's own")
	fixture.git(repository, "switch", "-q", "-c", "other", "trunk")
	commit(8900, "base: another's own")
	fixture.git(repository, "switch", "-q", "trunk")
	dated(9000, "merge", "-q", "--no-ff", "-m", "base: jumped", "jumping")
	fixture.git(repository, "branch", "cut")
	for index := range 8 {
		commit(100+index, "base: main "+strconv.Itoa(index))
	}
	dated(9050, "merge", "-q", "--no-ff", "-m", "base: another lands", "other")
	fixture.git(repository, "switch", "-q", "cut")
	commit(9100, "base: first of its own")
	commit(9200, "base: second of its own")

	if walked := fixture.git(repository, "-c", "core.commitGraph=false", "log", "--topo-order", "--format=%s",
		"trunk..cut"); strings.Count(walked, "\n") != 3 {
		test.Fatalf("a walk by date lists\n%s\nand not the jumped merge and its branch too, so this proves nothing",
			walked)
	}
	want := []string{"base: first of its own", "base: second of its own"}
	commits, commitsError := branchCommits(repository, "trunk", "cut")
	if commitsError != nil {
		test.Fatal(commitsError)
	}
	subjects := []string{}
	for _, each := range commits {
		subjects = append(subjects, each.Subject)
	}
	if !slices.Equal(subjects, want) {
		test.Errorf("the head brings %q, want its own %q", subjects, want)
	}
	graphless := func(arguments ...string) (string, error) {
		return gitOutput(repository, append([]string{"-c", "core.commitGraph=false"}, arguments...)...)
	}
	count, countError := graphless(append([]string{"rev-list", "--count"},
		broughtRevisions(graphless, "trunk", "cut")...)...)
	if countError != nil || count != "2" {
		test.Errorf("git counts %q of the head's own commits with no commit graph (%v), want 2", count, countError)
	}
}

// A landing's message is its subject, then `<head>, onto main at <main>:` with the branch before the head when one is
// named, each commit the branch brings by its short hash and subject, its merges counted on one line rather than
// listed, the resolution when there is one, and the gate's account last, so a reader of main's line sees what each
// landing brought and onto which main. The integrate job writes it so (integrate_job_run.go), and Loom's finisher
// commits it.
func TestALandingsMessageNamesItsCommitsItsMergesAndTheMainItJoins(test *testing.T) {
	test.Parallel()
	head, mainCommit := strings.Repeat("a", 40), strings.Repeat("b", 40)
	first := branchCommit{Commit: strings.Repeat("1", 40), Subject: "base: one thing (#" + fixtureTask + ")"}
	second := branchCommit{Commit: strings.Repeat("3", 40), Subject: "base: another thing (#" + fixtureTask + ")"}
	merge := func(commit string) branchCommit {
		return branchCommit{Commit: strings.Repeat(commit, 40), Subject: "Merge main", Merge: true}
	}
	for _, landing := range []struct {
		name       string
		branch     string
		commits    []branchCommit
		resolution string
		want       string
	}{
		{
			name:    "a branch named, two commits and two merges",
			branch:  "work",
			commits: []branchCommit{first, merge("2"), second, merge("4")},
			want: "Land #" + fixtureTask + ": two things\n\n" +
				"work at aaaaaaaa, onto main at bbbbbbbb:\n\n" +
				"- 11111111 base: one thing (#" + fixtureTask + ")\n" +
				"- 33333333 base: another thing (#" + fixtureTask + ")\n" +
				"- and 2 merges of the branch's own\n" +
				"\ngo test of the module\n",
		},
		{
			name:       "no branch named, one merge and a resolution",
			commits:    []branchCommit{merge("2"), first},
			resolution: "The conflict in a.txt kept main's line.",
			want: "Land #" + fixtureTask + ": two things\n\n" +
				"aaaaaaaa, onto main at bbbbbbbb:\n\n" +
				"- 11111111 base: one thing (#" + fixtureTask + ")\n" +
				"- and 1 merge of the branch's own\n" +
				"\nThe conflict in a.txt kept main's line.\n" +
				"\ngo test of the module\n",
		},
		{
			name:    "no merges",
			commits: []branchCommit{first},
			want: "Land #" + fixtureTask + ": two things\n\n" +
				"aaaaaaaa, onto main at bbbbbbbb:\n\n" +
				"- 11111111 base: one thing (#" + fixtureTask + ")\n" +
				"\ngo test of the module\n",
		},
	} {
		test.Run(landing.name, func(test *testing.T) {
			test.Parallel()
			message := landingMessage("Land #"+fixtureTask+": two things", landing.branch, head, mainCommit,
				landing.commits, "go test of the module", landing.resolution)
			if message != landing.want {
				test.Errorf("the landing's message reads:\n%s\nwant:\n%s", message, landing.want)
			}
		})
	}
}
