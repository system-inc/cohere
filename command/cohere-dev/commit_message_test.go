//go:build unix

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// A landing whose commits break the house's subject is refused, naming each commit, its subject and why: over 72
// characters, no area, or an area that names no folder or top-level file in the tree, with the folder it likely meant.
// A merge needs no area but is held to the length. A branch that names no task, or two, is refused unless one is
// given, and several commits need a message. The integrate job's preflight reads them so (integrateJobPreflight).
func TestALandingRefusesSubjectsTheHouseDoesNotWrite(test *testing.T) {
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
		{name: "a second task", subject: "base: another thing (#tskfix2)", options: landingOptions{Message: "things"},
			want: []string{"name 2 tasks, #" + fixtureTask + ", #tskfix2", "--task"}},
		{name: "a second commit", subject: fixtureSubject("another thing"),
			want: []string{"the branch brings 2 commits", "--message"}},
	} {
		test.Run(refusal.name, func(test *testing.T) {
			test.Parallel()
			fixture := newRepositoryFixture(test)
			worktreeA := fixture.worktree("a")
			writeFiles(test, worktreeA, map[string]string{"go_language/x.txt": "x\n"})
			fixture.git(worktreeA, "add", "go_language")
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

	// The control: the same branch, its subject the house's and its task and message given, makes its subject.
	fixture := newRepositoryFixture(test)
	fixture.git(fixture.worktree("a"), "merge", "-q", "--no-edit", "-m", "Merge main", "main")
	subject, refused := subjectOf(fixture, landingOptions{Task: "other1", Message: "a.txt added"})
	if refused != "" || subject != "Land #other1: a.txt added" {
		test.Errorf("a landing in the house's shape made the subject %q, refused %q, want the task and message given",
			subject, refused)
	}
}

// A merge of main needs no area even at a shallow history's edge, as the job history Loom lays is shallow (#tbtmxpd):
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
