//go:build unix

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// proved runs the command over repository with the stand-in behaving as named, and returns its exit code, what it
// printed on both streams and its work folder.
func proved(test *testing.T, behavior string, repository string, more ...string) (int, string, string) {
	test.Helper()
	work := filepath.Join(test.TempDir(), "work")
	var output bytes.Buffer
	exitCode := run(append([]string{"--cohere", standInCohere(test, behavior), "--repository", repository, "--work",
		work}, more...), &output, &output)
	return exitCode, output.String(), work
}

// TestAWalkEndsAsItsCachedRunsDo: each way a cached run can stand to a cold one, by the exit code and the words that
// say it. The stale one is the hole the command exists to find: its first commit's clean answer is replayed at the
// second, which a cold run finds broken.
func TestAWalkEndsAsItsCachedRunsDo(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		behavior string
		answers  []string
		exitCode int
		says     []string
	}{
		{standInHonest, []string{"clean", "broken", "clean"}, 0,
			[]string{"2 steps: every cached run agrees", "2 replayed something", "2 moved the cold answer"}},
		{standInStale, []string{"clean", "broken"}, 1,
			[]string{"exit code: cached 0, cold 1", `cold only: {"kind":"finding"`,
				`verdict: cached "pass", cold "fail"`, "1 cached runs differ"}},
		{standInStale, []string{"broken", "clean"}, 1, []string{"exit code: cached 1, cold 0", "cached only: "}},
		{standInUncached, []string{"clean", "broken"}, 2, []string{"nothing was proved"}},
		{standInOrdered, []string{"clean", "broken"}, 0,
			[]string{"Explained", "a cold run on 2 checkers gives the cached answer too", "1 explained"}},
		{standInUnsettled, []string{"clean", "broken"}, 1, []string{"1 cached runs differ", "0 explained"}},
		{standInOrderedVerdict, []string{"clean", "broken"}, 1,
			[]string{"Differs", "a cold run on 2 checkers gives the cached answer too", "0 explained"}},
		{standInSecond, []string{"clean", "broken"}, 1,
			[]string{"on the second cached run, cached only: ", "1 cached runs differ", "0 explained"}},
		{standInSilent, []string{"clean", "broken"}, 2, []string{"no summary line", "the stand-in answers nothing"}},
		{standInHonest, []string{"clean"}, 2, []string{"a walk needs two"}},
	} {
		test.Run(row.behavior+" "+strings.Join(row.answers, " then "), func(test *testing.T) {
			test.Parallel()
			exitCode, said, _ := proved(test, row.behavior, repositoryOf(test, row.answers...))
			if exitCode != row.exitCode {
				test.Errorf("exit code %d, want %d:\n%s", exitCode, row.exitCode, said)
			}
			for _, want := range row.says {
				if !strings.Contains(said, want) {
					test.Errorf("nothing says %q:\n%s", want, said)
				}
			}
		})
	}
}

// TestADifferenceKeepsWhatRunsItAgain: a difference leaves both answers, the cache as it stood before the cached run
// and what to do with them, and an agreement leaves none.
func TestADifferenceKeepsWhatRunsItAgain(test *testing.T) {
	test.Parallel()
	_, said, work := proved(test, standInStale, repositoryOf(test, "clean", "clean", "broken"))
	kept, globError := filepath.Glob(filepath.Join(work, "differences", "*"))
	if globError != nil || len(kept) != 1 {
		test.Fatalf("one step of two differs, and %v is kept (%v):\n%s", kept, globError, said)
	}
	for name, want := range map[string]string{
		"cold.jsonl":       "broken",
		"cached.jsonl":     "",
		"again.txt":        "--no-cache",
		"cache-0/kept.txt": "clean",
	} {
		contents, readError := os.ReadFile(filepath.Join(kept[0], name))
		if readError != nil || !strings.Contains(string(contents), want) {
			test.Errorf("%s holds %q (%v), want %q in it", name, contents, readError, want)
		}
	}
}

// TestAWalkStartsFromAWritingRunAndPutsTheTreeBack: the caches are filled by a bare run first, which writes in the
// tree, and the commit's own files are back before anything is compared. Two clean commits move no cold answer, and
// would if the first were left as the bare run wrote it.
func TestAWalkStartsFromAWritingRunAndPutsTheTreeBack(test *testing.T) {
	test.Parallel()
	exitCode, said, work := proved(test, standInHonest, repositoryOf(test, "clean", "clean"))
	if exitCode != 0 || !strings.Contains(said, "0 moved the cold answer") {
		test.Errorf("exit code %d, want 0 with no cold answer moved:\n%s", exitCode, said)
	}
	if _, statError := os.Stat(filepath.Join(work, "tree", "written.txt")); statError != nil {
		test.Errorf("no bare run wrote in the tree: %v", statError)
	}
}

// TestABareRunIsHeldToTheBytesItWrites: with --bare a cached run that fixes and formats is held to a cold one, by what
// each file it rewrote holds and not by its name alone.
func TestABareRunIsHeldToTheBytesItWrites(test *testing.T) {
	test.Parallel()
	exitCode, said, _ := proved(test, standInHonest, repositoryOf(test, "clean", "broken", "clean"), "--bare")
	if exitCode != 0 || !strings.Contains(said, ", bare: ") || !strings.Contains(said, "4 steps") {
		test.Errorf("an honest bare run: exit code %d, want 0 over 4 steps:\n%s", exitCode, said)
	}
	exitCode, said, _ = proved(test, standInMiswriting, repositoryOf(test, "clean", "clean"), "--bare")
	if exitCode != 1 || strings.Count(said, "now holding sha256") != 2 || !strings.Contains(said, "1 cached runs differ") {
		test.Errorf("a cached bare run that writes other bytes: exit code %d, want 1 on the bare road alone:\n%s",
			exitCode, said)
	}
}

// TestTheSourceRepositoryIsLeftAsItWas: a walk checks out and caches in its own copy.
func TestTheSourceRepositoryIsLeftAsItWas(test *testing.T) {
	test.Parallel()
	repository := repositoryOf(test, "clean", "broken", "clean")
	before, beforeError := gitOutput(repository, "log", "-g", "--format=%H %gs")
	if beforeError != nil {
		test.Fatal(beforeError)
	}
	exitCode, said, _ := proved(test, standInHonest, repository)
	if exitCode != 0 {
		test.Fatalf("exit code %d:\n%s", exitCode, said)
	}
	after, afterError := gitOutput(repository, "log", "-g", "--format=%H %gs")
	status, statusError := gitOutput(repository, "status", "--porcelain", "--ignored")
	if afterError != nil || statusError != nil || after != before || status != "" {
		test.Errorf("the source moved: status %q (%v), its log before:\n%s\nand after (%v):\n%s", status, statusError,
			before, afterError, after)
	}
}

// TestAWalkGoesOnFromWhereTheLastEnded: with --after the oldest commits after it are walked, and the rest are said.
func TestAWalkGoesOnFromWhereTheLastEnded(test *testing.T) {
	test.Parallel()
	repository := repositoryOf(test, "clean", "broken", "clean", "broken", "clean")
	listed, listError := gitOutput(repository, "rev-list", "--reverse", "HEAD")
	if listError != nil {
		test.Fatal(listError)
	}
	commits := strings.Fields(listed)
	exitCode, said, _ := proved(test, standInHonest, repository, "--after", commits[1], "--commits", "2")
	for _, want := range []string{"Walking 2 commits, to " + commits[3] + ", with 1 left", shortCommit(commits[2]) +
		", installed", shortCommit(commits[3]) + ", installed", "2 steps"} {
		if !strings.Contains(said, want) {
			test.Errorf("nothing says %q:\n%s", want, said)
		}
	}
	if exitCode != 0 {
		test.Errorf("exit code %d, want 0:\n%s", exitCode, said)
	}
	exitCode, said, _ = proved(test, standInHonest, repository, "--after", commits[4])
	if exitCode != 2 || !strings.Contains(said, "no commit of") {
		test.Errorf("a walk with nothing left: exit code %d, want 2:\n%s", exitCode, said)
	}
}

// TestASubmodulesCommitsAreWalkedInPlace: with --inside the project stays where it is and its submodule moves.
func TestASubmodulesCommitsAreWalkedInPlace(test *testing.T) {
	test.Parallel()
	vendored := repositoryOf(test, "one", "two", "three")
	project := repositoryOf(test, "clean")
	for _, arguments := range [][]string{
		{"-c", "protocol.file.allow=always", "submodule", "--quiet", "add", vendored, "library"},
		{"-c", "user.name=test", "-c", "user.email=test@test.invalid", "commit", "--quiet", "--message", "library"},
	} {
		if _, gitError := gitOutput(project, arguments...); gitError != nil {
			test.Fatal(gitError)
		}
	}
	exitCode, said, work := proved(test, standInHonest, project, "--inside", "library")
	if exitCode != 0 || !strings.Contains(said, "2 steps") {
		test.Errorf("exit code %d, want 0 over 2 steps:\n%s", exitCode, said)
	}
	for name, want := range map[string]string{"answer.txt": "clean", "library/answer.txt": "three"} {
		contents, readError := os.ReadFile(filepath.Join(work, "tree", name))
		if readError != nil || string(contents) != want {
			test.Errorf("%s holds %q (%v), want %q", name, contents, readError, want)
		}
	}
}

// TestTheCommandLineIsRefusedWhereItAsksNothing: a command line that would prove nothing, or write over something.
func TestTheCommandLineIsRefusedWhereItAsksNothing(test *testing.T) {
	test.Parallel()
	full := test.TempDir()
	if writeError := os.WriteFile(filepath.Join(full, "mine.txt"), nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	repository := repositoryOf(test, "clean", "broken")
	for _, row := range []struct {
		arguments []string
		says      string
	}{
		{nil, "are needed"},
		{[]string{"--cohere", "c", "--work", "w"}, "one of --repository and --planted"},
		{[]string{"--cohere", "c", "--work", "w", "--repository", "r", "--planted"}, "one of --repository and --planted"},
		{[]string{"--cohere", "c", "--work", "w", "--repository", "r", "--commits", "0"}, "at least 1"},
		{[]string{"--cohere", "c", "--work", "w", "--repository", "r", "--dispatcher", "d"}, "--dispatcher needs"},
		{[]string{"--cohere", "c", "--work", full, "--repository", repository}, "holds mine.txt already"},
		{[]string{"--cohere", "c", "--work", filepath.Join(full, "new"), "--repository", repository, "--bring", "../x"},
			"a path inside the repository"},
	} {
		var said bytes.Buffer
		if exitCode := run(row.arguments, &said, &said); exitCode != 2 || !strings.Contains(said.String(), row.says) {
			test.Errorf("%v: exit code %d, want 2 and %q:\n%s", row.arguments, exitCode, row.says, said.String())
		}
	}
}
