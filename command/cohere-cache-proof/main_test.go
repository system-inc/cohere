//go:build unix

package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/tools/txtar"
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
		{standInNoting, []string{"clean", "broken"}, 1,
			[]string{"stderr cached only: note: something was not checked here", "0 explained"}},
		{standInForgetting, []string{"clean", "broken"}, 1,
			[]string{"stderr cold only: note: something was not checked here", "0 explained"}},
		{standInOrderedSecond, []string{"clean", "broken"}, 1,
			[]string{"on the second cached run, cached only: ", "1 cached runs differ", "0 explained"}},
		{standInOrderedReplay, []string{"clean", "broken", "broken"}, 0, []string{"2 steps", "2 explained"}},
		{standInCounting, []string{"clean", "broken"}, 1, []string{`summary "" gaps: cached 1, cold 0`, "0 explained"}},
		{standInFailing, []string{"clean", "clean", "broken"}, 2, []string{"no summary line"}},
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

// TestTheRunThatDiffersIsTheOneKept: where the first cached run is explained and the second isn't, the second's answer
// is what is kept, since it is the one to look into.
func TestTheRunThatDiffersIsTheOneKept(test *testing.T) {
	test.Parallel()
	_, said, work := proved(test, standInOrderedSecond, repositoryOf(test, "clean", "broken"))
	kept, globError := filepath.Glob(filepath.Join(work, "differences", "*", "cached.jsonl"))
	if globError != nil || len(kept) != 1 {
		test.Fatalf("one step differs, and %v is kept (%v):\n%s", kept, globError, said)
	}
	contents, readError := os.ReadFile(kept[0])
	if readError != nil || !strings.Contains(string(contents), "as the run cache made it") {
		test.Errorf("what is kept isn't the second run's (%v):\n%s", readError, contents)
	}
}

// TestADifferenceIsSaidWhateverWasReplayed: a cached run that differs is a finding even where no summary owned up to
// replaying anything, and never a walk that proved nothing.
func TestADifferenceIsSaidWhateverWasReplayed(test *testing.T) {
	test.Parallel()
	var said bytes.Buffer
	if exitCode := (walkEnd{steps: []step{{Outcome: outcomeDiffers}}}).conclude(&said); exitCode != 1 {
		test.Errorf("exit code %d, want 1:\n%s", exitCode, said.String())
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
	if exitCode != 0 || !strings.Contains(said, ", bare: ") || !strings.Contains(said, "6 steps") {
		test.Errorf("an honest bare run: exit code %d, want 0 over 6 steps:\n%s", exitCode, said)
	}
	exitCode, said, _ = proved(test, standInMiswriting, repositoryOf(test, "clean", "clean"), "--bare")
	if exitCode != 1 || strings.Count(said, "now holding sha256") != 4 ||
		!strings.Contains(said, "2 cached runs differ") {
		test.Errorf("a cached bare run that writes other bytes: exit code %d, want 1 on the two roads that write:\n%s",
			exitCode, said)
	}
}

// TestAWrongFixKeptInTheCacheIsWrittenAndSeen: only a run that checks keeps a file's fixes, so one road that writes has
// one before each cached run, or a wrong fix in the cache would never be written and never be seen. The bare road has
// none, since a check overwrites what a bare run kept.
func TestAWrongFixKeptInTheCacheIsWrittenAndSeen(test *testing.T) {
	test.Parallel()
	exitCode, said, _ := proved(test, standInKeptFix, repositoryOf(test, "clean", "clean", "broken"), "--bare")
	if exitCode != 1 || !strings.Contains(said, "2 cached runs differ") {
		test.Errorf("exit code %d, want 1 with both steps differing on one road, the first among them:\n%s", exitCode,
			said)
	}
	for line := range strings.Lines(said) {
		if strings.HasPrefix(line, "Differs") && !strings.Contains(line, ", "+roadCheckThenFix+": ") {
			test.Errorf("a road with no check before its fix wrote the kept one: %s", line)
		}
	}
}

// TestTheSourceRepositoryIsLeftAsItWas: a walk checks out and caches in its own copy, under git's own variables too,
// which a hook's process holds and which name the repository the hook is for.
//
// Not parallel: it sets variables of the process.
func TestTheSourceRepositoryIsLeftAsItWas(test *testing.T) {
	repository := repositoryOf(test, "clean", "broken", "clean")
	test.Setenv("GIT_DIR", filepath.Join(repository, ".git"))
	test.Setenv("GIT_WORK_TREE", repository)
	for _, variable := range runEnvironment(repository) {
		if strings.HasPrefix(variable, "GIT_") {
			test.Errorf("cohere is started under %s", variable)
		}
	}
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

// TestABroughtPathIsLaidWhereItIsNamed: an ignored path is copied to its own place, or to the one named after it.
func TestABroughtPathIsLaidWhereItIsNamed(test *testing.T) {
	test.Parallel()
	repository := repositoryOf(test, "clean", "broken")
	if writeError := os.WriteFile(filepath.Join(repository, "made.txt"), []byte("made"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	exitCode, said, work := proved(test, standInHonest, repository, "--bring", "made.txt", "--bring",
		"made.txt=elsewhere/named.txt")
	if exitCode != 0 {
		test.Fatalf("exit code %d, want 0:\n%s", exitCode, said)
	}
	for _, name := range []string{"made.txt", "elsewhere/named.txt"} {
		contents, readError := os.ReadFile(filepath.Join(work, "tree", name))
		if readError != nil || string(contents) != "made" {
			test.Errorf("%s holds %q (%v), want what was brought", name, contents, readError)
		}
	}
}

// TestNothingIsBroughtThroughALink: a path brought to a place a link leads to is refused before anything is written, as
// is a link itself, since what it leads to is the source's own.
func TestNothingIsBroughtThroughALink(test *testing.T) {
	test.Parallel()
	repository := repositoryOf(test, "clean", "broken")
	held := filepath.Join(repository, "held")
	if makeError := os.MkdirAll(filepath.Join(held, "deep"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(filepath.Join(repository, "made.txt"), []byte("made"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	for name, target := range map[string]string{"linked": held, "folder/linked": held} {
		place := filepath.Join(repository, name)
		makeError := os.MkdirAll(filepath.Dir(place), 0o755)
		if linkError := errors.Join(makeError, os.Symlink(target, place)); linkError != nil {
			test.Fatal(linkError)
		}
	}
	for _, row := range []struct {
		brought []string
		says    string
	}{
		{[]string{"--bring", "linked"}, "is a symbolic link"},
		{[]string{"--bring", "folder", "--bring", "made.txt=folder/linked/made.txt"}, "is a symbolic link"},
		{[]string{"--bring", "folder", "--bring", "made.txt=folder/linked/deep/made.txt"}, "is a symbolic link"},
		{[]string{"--bring", "folder", "--bring", "made.txt=folder"}, "is there already"},
	} {
		exitCode, said, _ := proved(test, standInHonest, repository, row.brought...)
		if exitCode != 2 || !strings.Contains(said, row.says) {
			test.Errorf("%v: exit code %d, want 2 saying %q:\n%s", row.brought, exitCode, row.says, said)
		}
	}
	for _, name := range []string{"made.txt", "deep/made.txt"} {
		if _, statError := os.Lstat(filepath.Join(held, name)); !errors.Is(statError, fs.ErrNotExist) {
			test.Errorf("%s was written into the source (%v)", name, statError)
		}
	}
}

// TestTheLastLineSaysWhatDidNotAgree: a walk with an explained step or an open hole never says that every cached run
// agrees, and one that passed commits over, or moved no cold answer, says so beside its verdict.
func TestTheLastLineSaysWhatDidNotAgree(test *testing.T) {
	test.Parallel()
	proves := account{FilesReplayed: 3, LintReached: true}
	const everyRun = "every cached run agrees"
	for _, row := range []struct {
		name          string
		ended         walkEnd
		says, saysNot string
	}{
		{"an explained step", walkEnd{steps: []step{{Outcome: outcomeExplained, Account: proves, ColdMoved: true}}},
			"0 agree, 1 differ as another cold run does", everyRun},
		{"an open hole", walkEnd{steps: []step{{Outcome: outcomeOpen, Account: proves, ColdMoved: true}},
			planted: true}, "1 by a hole known and open", everyRun},
		{"runs replayed whole", walkEnd{steps: []step{{Outcome: outcomeAgrees, Account: proves, AgainWhole: true},
			{Outcome: outcomeAgrees, Account: account{FilesReplayed: 3, LintReached: true, ReplayedWhole: true},
				AgainWhole: true}}}, "1 replayed whole over a new tree and 2 over the same one again", "differ as"},
		{"files fixed", walkEnd{steps: []step{{Outcome: outcomeAgrees, ColdMoved: true,
			Account: account{FilesReplayed: 3, LintReached: true, FilesFixed: 5}},
			{Outcome: outcomeAgrees, Account: account{FilesReplayed: 3, LintReached: true, FilesFixed: 1}}}},
			"6 files fixed, ", "differ as"},
		{"rules that read other files", walkEnd{steps: []step{{Outcome: outcomeAgrees, ColdMoved: true,
			Account: account{FilesReplayed: 3, LintReached: true, RulesReplayed: 4}},
			{Outcome: outcomeAgrees, Account: account{FilesReplayed: 3, LintReached: true, RulesReplayed: 4,
				RulesRanAgain: 1}}}}, "1 with every rule that reads other files replayed", "differ as"},
		{"commits passed over", walkEnd{steps: []step{{Outcome: outcomeAgrees, Account: proves, ColdMoved: true}},
			notLaid: 3}, "3 commits not laid", "no edit moved"},
		{"no cold answer moved", walkEnd{steps: []step{{Outcome: outcomeAgrees, Account: proves}}},
			"no edit moved a cold answer", "differ as"},
		{"no planted edit moved one", walkEnd{steps: []step{{Outcome: outcomeAgrees, Account: proves}}, planted: true},
			"no edit moved a cold answer", "differ as"},
		{"a case that says why it tests nothing", walkEnd{steps: []step{
			{Outcome: outcomeAgrees, Account: proves, ColdMoved: true}, {Outcome: outcomeSpared}}, planted: true},
			"1 agree, 0 differ as another cold run does too, 0 by a hole known and open, and 1 say why", everyRun},
	} {
		var said bytes.Buffer
		if exitCode := row.ended.conclude(&said); exitCode != 0 || !strings.Contains(said.String(), row.says) ||
			strings.Contains(said.String(), row.saysNot) {
			test.Errorf("%s: exit code %d, want 0 saying %q and not %q:\n%s", row.name, exitCode, row.says, row.saysNot,
				said.String())
		}
	}
}

// TestEachCommitIsPreparedOnce: the command given runs at every commit laid, what it makes stays, what it writes over a
// file of the commit is put back, and a commit it fails at is passed over by name.
func TestEachCommitIsPreparedOnce(test *testing.T) {
	test.Parallel()
	repository := repositoryOf(test, "clean", "broken", "clean", "broken")
	exitCode, said, work := proved(test, standInHonest, repository, "--prepare",
		`cat number.json >> made.txt; echo wrong > answer.ts; test "$(cat number.json)" != 2 || { echo no; exit 1; }`)
	if exitCode != 0 || !strings.Contains(said, "2 steps") || strings.Count(said, "Not laid") != 1 ||
		!strings.Contains(said, "1 commits not laid") ||
		!strings.Contains(said, ": no\n") {
		test.Errorf("exit code %d, want 0 over two steps and the third commit passed over:\n%s", exitCode, said)
	}
	for name, want := range map[string]string{"made.txt": "0123", "answer.ts": "broken"} {
		contents, readError := os.ReadFile(filepath.Join(work, "tree", name))
		if readError != nil || string(contents) != want {
			test.Errorf("%s holds %q (%v), want %q", name, contents, readError, want)
		}
	}
}

// TestAStaleWholeReplayIsSeenBesideWhatWrites: a run cache that forgot a file it read replays whole at the commit that
// edits it alone, and the walk says so, whether or not a bare run writes beside it or a command makes files again at
// every commit. Either would move a file's time in a tree they shared, and the replay would never happen.
func TestAStaleWholeReplayIsSeenBesideWhatWrites(test *testing.T) {
	test.Parallel()
	repository := repositoryOf(test, "clean")
	for _, theme := range []string{"clean", "broken"} {
		if writeError := writePlanted(repository, "theme.txt", []byte(theme)); writeError != nil {
			test.Fatal(writeError)
		}
		for _, arguments := range [][]string{{"add", "theme.txt"}, {"-c", "user.name=test", "-c",
			"user.email=test@test.invalid", "commit", "--quiet", "--message", theme}} {
			if _, gitError := gitOutput(repository, arguments...); gitError != nil {
				test.Fatal(gitError)
			}
		}
	}
	for name, more := range map[string][]string{
		"alone":             {},
		"beside a bare run": {"--bare"},
		"beside a command":  {"--prepare", "echo made > made.txt"},
	} {
		exitCode, said, _ := proved(test, standInThemed, repository, append(more, "--commits", "1")...)
		if exitCode != 1 || !strings.Contains(said, "Differs") || !strings.Contains(said, ", installed: ") ||
			!strings.Contains(said, "1 replayed whole over a new tree and 1 over the same one again") {
			test.Errorf("%s: exit code %d, want 1 for a stale whole replay:\n%s", name, exitCode, said)
		}
	}
}

// TestAWholeReplayIsCountedByTheTreeItIsOver: a run cache that answers only for a tree it has seen replays none whole
// at a new commit, and one when that commit is run again.
func TestAWholeReplayIsCountedByTheTreeItIsOver(test *testing.T) {
	test.Parallel()
	_, said, _ := proved(test, standInOrderedReplay, repositoryOf(test, "clean", "broken"))
	if !strings.Contains(said, "0 replayed whole over a new tree and 1 over the same one again") {
		test.Errorf("the last line miscounts the whole replays:\n%s", said)
	}
}

// TestWhatACommandNoLongerMakesIsTakenOut: a file the command made at one commit and not at the next is gone from the
// tree the runs read, and one it makes the same again keeps its time.
func TestWhatACommandNoLongerMakesIsTakenOut(test *testing.T) {
	test.Parallel()
	made, tree := laidTree{root: test.TempDir()}, laidTree{root: test.TempDir()}
	for name, text := range map[string]string{"same.txt": "same", "moved.txt": "after", "link -> same.txt": "",
		"led/inside.txt": "inside"} {
		if writeError := writePlanted(made.root, name, []byte(text)); writeError != nil {
			test.Fatal(writeError)
		}
	}
	long := time.Unix(1_000_000_000, 0)
	for name, text := range map[string]string{"same.txt": "same", "moved.txt": "before", "gone.txt": "gone"} {
		if writeError := errors.Join(writePlanted(tree.root, name, []byte(text)),
			os.Chtimes(filepath.Join(tree.root, name), long, long)); writeError != nil {
			test.Fatal(writeError)
		}
	}
	if takeError := tree.take(made, []string{"link", "moved.txt", "same.txt"}, []string{"gone.txt"}); takeError != nil {
		test.Fatal(takeError)
	}
	for name, want := range map[string]string{"same.txt": "same", "moved.txt": "after", "link": "same",
		"gone.txt": ""} {
		if held, readError := os.ReadFile(filepath.Join(tree.root, name)); string(held) != want ||
			(readError != nil) != (want == "") {
			test.Errorf("%s holds %q (%v), want %q", name, held, readError, want)
		}
	}
	information, statError := os.Stat(filepath.Join(tree.root, "same.txt"))
	if statError != nil || !information.ModTime().Equal(long) {
		test.Errorf("a file made the same again was written: %v (%v)", information, statError)
	}
	if target, linkError := os.Readlink(filepath.Join(tree.root, "link")); linkError != nil || target != "same.txt" {
		test.Errorf("a made link leads to %q (%v), want it to stay a link to same.txt", target, linkError)
	}
	outside := test.TempDir()
	if linkError := os.Symlink(outside, filepath.Join(tree.root, "led")); linkError != nil {
		test.Fatal(linkError)
	}
	takeError := tree.take(made, []string{"led/inside.txt"}, nil)
	if _, statError := os.Lstat(filepath.Join(outside, "inside.txt")); takeError == nil ||
		!errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("a made file was laid through a link: %v (%v)", takeError, statError)
	}
}

// TestWhatACommandMakesIsWhatEveryRunReads: a made file a bare run writes over is put back, and one the command stops
// making partway through a walk is gone from both trees.
func TestWhatACommandMakesIsWhatEveryRunReads(test *testing.T) {
	test.Parallel()
	exitCode, said, work := proved(test, standInHonest, repositoryOf(test, "clean", "broken"), "--bare", "--prepare",
		`echo made > written.txt; if [ "$(cat number.json)" = 0 ]; then echo once > once.txt; else rm once.txt; fi`)
	if exitCode != 0 {
		test.Fatalf("exit code %d, want 0:\n%s", exitCode, said)
	}
	for _, folder := range []string{"tree", "writing-tree"} {
		held, readError := os.ReadFile(filepath.Join(work, folder, "written.txt"))
		if readError != nil || string(held) != "made\n" {
			test.Errorf("%s holds %q for a made file (%v), want it as it was made", folder, held, readError)
		}
		if _, statError := os.Lstat(filepath.Join(work, folder, "once.txt")); !errors.Is(statError, fs.ErrNotExist) {
			test.Errorf("%s still holds a file no longer made (%v)", folder, statError)
		}
	}
}

// TestEveryCommitIsWalked: a commit takes a step whatever it changes, since cohere reads files of nearly any kind, and
// --list prints the same ones.
func TestEveryCommitIsWalked(test *testing.T) {
	test.Parallel()
	project := repositoryOf(test, "clean")
	base, baseError := gitOutput(project, "rev-parse", "HEAD")
	if baseError != nil {
		test.Fatal(baseError)
	}
	names := []string{"picture.png", "wrangler.toml", "nested/go.work", "vendor/modules.txt", "helper.c", "Embedded"}
	for _, name := range names {
		if writeError := writePlanted(project, name, []byte("a")); writeError != nil {
			test.Fatal(writeError)
		}
		for _, arguments := range [][]string{{"add", name}, {"-c", "user.name=test", "-c",
			"user.email=test@test.invalid", "commit", "--quiet", "--message", name}} {
			if _, gitError := gitOutput(project, arguments...); gitError != nil {
				test.Fatal(gitError)
			}
		}
	}
	exitCode, said, _ := proved(test, standInHonest, project, "--after", base)
	if exitCode != 0 || !strings.Contains(said, "Walking 6 commits") || !strings.Contains(said, "6 steps") {
		test.Errorf("exit code %d, want 0 over six commits:\n%s", exitCode, said)
	}
	var listed bytes.Buffer
	exitCode = run([]string{"--list", "--repository", project, "--after", base}, &listed, &listed)
	if exitCode != 0 || strings.Count(listed.String(), "\n") != len(names) {
		test.Errorf("--list: exit code %d, want 0 and %d lines:\n%s", exitCode, len(names), listed.String())
	}
}

// TestAWalkThatNeverReachesLintProvesNothing: agreement counts for a road only where a cached run reached lint with
// something replayed. One road's proof is never another's, and a planted case answers for itself.
func TestAWalkThatNeverReachesLintProvesNothing(test *testing.T) {
	test.Parallel()
	proves := account{FilesReplayed: 3, LintReached: true}
	stopped := account{FilesReplayed: 3}
	for _, row := range []struct {
		name    string
		steps   []step
		planted bool
		want    int
	}{
		{"each road reached it", []step{{Road: roadInstalled, Account: proves}, {Road: roadBare, Account: proves}},
			false, 0},
		{"no step was taken", nil, false, 2},
		{"no road reached it", []step{{Road: roadInstalled, Account: stopped}}, false, 2},
		{"it ran and replayed nothing", []step{{Road: roadInstalled, Account: proves},
			{Road: roadBare, Account: account{LintReached: true}}}, false, 2},
		{"a planted case stopped at a type error", []step{{Road: roadInstalled, Account: stopped}}, true, 0},
		{"planted cases that replayed nothing", []step{{Road: roadInstalled}}, true, 2},
		{"planted cases of which one road replayed nothing", []step{{Road: roadInstalled, Account: stopped},
			{Road: roadBare}}, true, 2},
		{"a planted case that tested no cache beside one that did", []step{{Road: roadInstalled, Account: proves},
			{Road: roadInstalled, Account: proves, Outcome: outcomeEmpty}}, true, 3},
		{"a planted case that isn't what it says beside one that is", []step{{Road: roadInstalled, Account: proves},
			{Road: roadInstalled, Account: proves, Outcome: outcomeMisstated}}, true, 3},
		{"a planted case at fault beside a stale answer", []step{
			{Road: roadInstalled, Account: proves, Outcome: outcomeEmpty},
			{Road: roadInstalled, Account: proves, Outcome: outcomeMisstated},
			{Road: roadInstalled, Account: proves, Outcome: outcomeDiffers}}, true, 1},
		{"planted cases that are all empty, since nothing was replayed", []step{
			{Road: roadInstalled, Outcome: outcomeEmpty}}, true, 2},
		{"planted cases empty on a road that replayed nothing", []step{{Road: roadInstalled, Account: proves},
			{Road: roadBare, Outcome: outcomeEmpty}}, true, 2},
		{"a planted case spared beside one that tested a cache", []step{{Road: roadInstalled, Account: proves},
			{Road: roadInstalled, Outcome: outcomeSpared}}, true, 0},
		{"the road on one checker, which keeps types alone", []step{{Road: roadInstalled, Account: proves},
			{Road: roadOneChecker, Account: account{TypesReplayed: 3, LintReached: true}}}, false, 0},
		{"the road on one checker, which replayed nothing", []step{{Road: roadInstalled, Account: proves},
			{Road: roadOneChecker, Account: account{LintReached: true}}}, false, 2},
	} {
		var said bytes.Buffer
		if exitCode := (walkEnd{steps: row.steps, planted: row.planted}).conclude(&said); exitCode != row.want {
			test.Errorf("%s: exit code %d, want %d:\n%s", row.name, exitCode, row.want, said.String())
		}
	}
}

// TestEachRoadOfAPlantedCaseIsJudgedByItsOwnCache: a case is laid, its caches filled and its edit made, and a road
// whose cache held nothing before the edit is empty beside one whose cache held it all. What each held is written down.
func TestEachRoadOfAPlantedCaseIsJudgedByItsOwnCache(test *testing.T) {
	test.Parallel()
	planted := plantedCase{name: "case", files: []txtar.File{{Name: "before/answer.ts", Data: []byte("clean")},
		{Name: "after/answer.ts", Data: []byte("broken")}}}
	given := options{cohere: standInCohere(test, standInHonest), binary: standInCohere(test, standInUncached), jobs: 1,
		work: test.TempDir()}
	var record bytes.Buffer
	var shown bytes.Buffer
	steps, walkError := walkPlanted(given, []plantedCase{planted}, &record, &shown)
	if walkError != nil || len(steps) != 2 {
		test.Fatalf("%d steps, want one for each road (%v):\n%s", len(steps), walkError, shown.String())
	}
	for index, want := range []outcome{outcomeAgrees, outcomeEmpty} {
		if made := steps[index]; made.Outcome != want || made.Before == nil {
			test.Errorf("the road %s is %s, holding %v before the edit, want %s:\n%s", made.Road, made.Outcome,
				made.Before, want, shown.String())
		}
	}
	if !strings.Contains(record.String(), `"before":{"filesInScope":10,"filesReplayed":9,"typesReplayed":9`) {
		test.Errorf("no step's record says what its cache held:\n%s", record.String())
	}
	var said bytes.Buffer
	if exitCode := (walkEnd{steps: steps, planted: true}).conclude(&said); exitCode != 2 ||
		!strings.Contains(said.String(), "nothing was proved of the road "+roadDispatched) {
		test.Errorf("exit code %d, want 2 for the road that tested nothing:\n%s", exitCode, said.String())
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
		{[]string{"--cohere", "c", "--work", "w", "--repository", "r", "--planted"},
			"one of --repository and --planted"},
		{[]string{"--cohere", "c", "--work", "w", "--repository", "r", "--commits", "0"}, "at least 1"},
		{[]string{"--cohere", "c", "--work", "w", "--repository", "r", "--dispatcher", "d"}, "--dispatcher needs"},
		{[]string{"--cohere", "c", "--work", full, "--repository", repository}, "holds mine.txt already"},
		{[]string{"--cohere", "c", "--work", filepath.Join(full, "new"), "--repository", repository, "--bring", "../x"},
			"a path inside the repository"},
		{[]string{"--cohere", "c", "--work", filepath.Join(full, "newer"), "--repository", repository, "--bring",
			"answer.ts=../x"}, "a path inside the repository"},
	} {
		var said bytes.Buffer
		if exitCode := run(row.arguments, &said, &said); exitCode != 2 || !strings.Contains(said.String(), row.says) {
			test.Errorf("%v: exit code %d, want 2 and %q:\n%s", row.arguments, exitCode, row.says, said.String())
		}
	}
}
