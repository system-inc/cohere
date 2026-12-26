//go:build darwin || linux

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Only the verb that names a worktree archives it (#51bjpvt): a make, a move, a removal and a list leave a draft
// untouched for weeks where it is. A landed worktree isn't archived either: it is refused, saying what retires it.
func TestOnlyTheArchiveVerbArchives(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	fixture.makeNamedWorktrees("moving", "removed", "landed")
	fixture.makeDraft("draft")
	fixture.ageWhole(fixture.namedWorktreePath("draft"), 30*24*time.Hour)
	said := fixture.makes("new") + fixture.makes("moving")
	for _, arguments := range [][]string{{"remove", "removed"}, {"list"}, {"list", "draft"}} {
		_, standardError, code := fixture.namedWorktree(fixture.repository, arguments...)
		if code != 0 {
			test.Fatalf("steward worktree %v exited %d:\n%s", arguments, code, standardError)
		}
		said += standardError
	}
	fixture.standsAfter("draft", true, said)
	fixture.ageWhole(fixture.namedWorktreePath("landed"), 30*24*time.Hour)
	if refused := fixture.asksToArchive("landed", 2); !strings.Contains(refused,
		"steward worktree remove landed retires it") {
		test.Errorf("a landed worktree is refused without what retires it:\n%s", refused)
	}
	if _, refused, code := fixture.namedWorktree(fixture.repository, "archive", "nobody"); code != 2 ||
		!strings.Contains(refused, "there is no worktree named nobody") {
		test.Errorf("archiving a name nobody has exited %d, want 2 saying so:\n%s", code, refused)
	}
	fixture.asksToArchive("draft", 0)
}

// Keeping a worktree is one line with a reason (#51bjpvt): a kept one is neither archived nor retired, landed or not,
// nor removed by its name, the list shows the reason, and --end lets it go. No reason is refused, as is a flag in its
// place. A marker that can't be read keeps its worktree too, and is named.
func TestAKeptWorktreeStandsUntilItsKeepEnds(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	fixture.makeNamedWorktrees("landed")
	fixture.makeDraft("draft")
	names := []string{"draft", "landed"}
	for _, name := range names {
		fixture.ageWhole(fixture.namedWorktreePath(name), 8*24*time.Hour)
	}
	for _, arguments := range [][]string{{"draft"}, {"draft", ""}, {"draft", "  "}, {"draft", "--ends"},
		{"nobody", "a reason"}} {
		if _, said, code := fixture.namedWorktree(fixture.repository, append([]string{"keep"},
			arguments...)...); code != 2 {
			test.Errorf("steward worktree keep %q exited %d, want 2:\n%s", arguments, code, said)
		}
	}
	for _, name := range names {
		if _, said, code := fixture.namedWorktree(fixture.repository, "keep", name, "waiting", "on", "a",
			"ruling"); code != 0 {
			test.Fatalf("keeping %s exited %d:\n%s", name, code, said)
		}
	}
	fixture.standsAfter("landed", true, fixture.makes("one")+fixture.swept())
	fixture.asksToArchive("draft", 2)
	listed, _, _ := fixture.namedWorktree(fixture.repository, "list")
	if strings.Count(listed, "; kept: waiting on a ruling") != 2 {
		test.Errorf("the list doesn't show why each worktree is kept:\n%s", listed)
	}
	marker := fixture.markerOf("landed", stewardKeepMarker)
	writeFixtureFile(test, marker, "")
	for _, arguments := range [][]string{{"remove", "landed"}, {"archive", "landed"}} {
		if _, refused, code := fixture.namedWorktree(fixture.repository, arguments...); code != 2 ||
			!strings.Contains(refused, stewardKeepMarker+" gives no reason") {
			test.Errorf("steward worktree %v of a kept worktree exited %d, want 2 naming its empty marker:\n%s",
				arguments, code, refused)
		}
	}
	fixture.standsAfter("landed", true, "")
	for _, name := range names {
		if _, ended, code := fixture.namedWorktree(fixture.repository, "keep", name, keepEndFlag); code != 0 {
			test.Fatalf("ending the keep of %s exited %d:\n%s", name, code, ended)
		}
	}
	fixture.asksToArchive("draft", 0)
	fixture.standsAfter("landed", false, fixture.makes("two")+fixture.swept())
}

// A worktree somebody keeps while its archive is being proven stands: here a git standing in for the machine's writes
// the keep as the proof applies the patch.
func TestAKeepSaidWhileTheArchiveIsProvenHolds(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	path := fixture.makeDraft("draft")
	fixture.ageWhole(path, 8*24*time.Hour)
	marker := filepath.Join(fixture.git(path, "rev-parse", "--absolute-git-dir"), stewardKeepMarker)
	fixture.standInGit("\"apply \"*) printf mine > '" + marker + "' ;;")
	said := fixture.asksToArchive("draft", 1)
	if !strings.Contains(said, "it is kept: mine") {
		test.Errorf("it doesn't say the worktree is kept:\n%s", said)
	}
}

// An archived worktree comes back as it was, so a branch asked for with its name is refused in a sentence that says
// what to do, and nothing is made. The list shows it with its date and size, and ends on what the archives weigh.
func TestAnArchivedNameTakesNoBranchAndIsListed(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	fixture.makeNamedWorktrees("new")
	fixture.makeDraft("draft")
	fixture.archive("draft")
	_, said, code := fixture.namedWorktree(fixture.repository, "draft", "--branch", "a-branch")
	if code != 2 || !strings.Contains(said, "draft is archived, and coming back it holds the commits it had, so it "+
		"takes no --branch") {
		test.Errorf("a branch for an archived worktree exited %d, want 2 refusing it:\n%s", code, said)
	}
	fixture.standsAfter("draft", false, said)
	listed, listError, code := fixture.namedWorktree(fixture.repository, "list")
	if code != 0 {
		test.Fatalf("listing exited %d:\n%s", code, listError)
	}
	lines := strings.Split(strings.TrimSpace(listed), "\n")
	if len(lines) != 6 || !strings.HasPrefix(lines[0], "1 worktree stands; ") ||
		!strings.HasPrefix(lines[1], "  new  git last touched it 2") || !strings.HasPrefix(lines[2], "1 archive, ") ||
		!strings.HasPrefix(lines[3], "  draft  archived 2") || !strings.HasSuffix(lines[3], " MB") ||
		!strings.HasPrefix(lines[4], "the archives weigh ") || !strings.HasSuffix(lines[5], "; due now: 0") {
		test.Errorf("the list reads:\n%s", listed)
	}
}

// The list reads no worktree's files, so it stays quick over a hundred of them: here a git standing in for the
// machine's notes every status and every listing of files steward asks for, and the list asks for none. With a name it
// reads that worktree whole, says what it holds, and whether it could be archived now.
func TestTheListReadsAWorktreeWholeOnlyByItsName(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	path := fixture.makeDraft("draft")
	fixture.ageWhole(path, 8*24*time.Hour)
	reads := filepath.Join(test.TempDir(), "reads")
	fixture.standInGit("*status*|*ls-files*|*diff*|*rev-list*|*log*) echo \"$*\" >> '" + reads + "' ;;")
	if _, said, code := fixture.namedWorktree(fixture.repository, "list"); code != 0 {
		test.Fatalf("listing exited %d:\n%s", code, said)
	}
	if contents, readError := os.ReadFile(reads); readError == nil {
		test.Errorf("the list read worktrees' files:\n%s", contents)
	}
	listed, said, code := fixture.namedWorktree(fixture.repository, "list", "draft")
	if code != 0 || !exists(reads) || !strings.Contains(listed, "  1 past origin/main\n") ||
		!strings.Contains(listed, "  2 files changed or untracked\n") ||
		!strings.Contains(listed, "it can be archived: steward worktree archive draft") {
		test.Errorf("listing one worktree exited %d and reads:\n%s%s", code, listed, said)
	}
	writeFixtureFile(test, filepath.Join(path, "base.txt"), "changed again\n")
	if listed, _, _ := fixture.namedWorktree(fixture.repository, "list", "draft"); !strings.Contains(listed,
		"it can't be archived now: "+path) && !strings.Contains(listed, "base.txt was touched within a week") {
		test.Errorf("listing a touched worktree doesn't say what keeps it:\n%s", listed)
	}
}

// A draft that came back, landed and was retired is never handed out again: the next hand to ask for the name gets a
// new worktree at origin/main, on a branch when it asks for one (#51bjpvt).
func TestANameThatCameBackOnceMakesANewWorktreeNext(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	path := fixture.makeDraft("draft")
	fixture.archive("draft")
	fixture.makes("draft")
	fixture.git(path, "add", "-A")
	fixture.git(path, "commit", "-q", "-m", fixtureSubject("the draft, finished"))
	fixture.git(path, "push", "-q", "origin", "HEAD:main")
	fixture.commit(fixture.repository, "after.txt")
	fixture.git(fixture.repository, "pull", "-q", "--rebase", "origin", "main")
	fixture.land()
	fixture.ageWhole(path, 3*time.Hour)
	fixture.standsAfter("draft", false, fixture.makes("beside")+fixture.swept())
	said := fixture.makes("draft", "--branch", "next-unit")
	if strings.Contains(said, "was archived") || !strings.Contains(said, "created ") {
		test.Errorf("the name that came back once handed its old draft out again:\n%s", said)
	}
	if head, main := fixture.git(path, "rev-parse", "HEAD"), fixture.git(fixture.repository, "rev-parse",
		originMain); head != main {
		test.Errorf("the next worktree of the name is at %s, want origin/main, %s", head, main)
	}
}

// A worktree that stands on after it was archived, as one does whose removal stopped, takes its draft with it when it
// lands and is retired or moved, so its archive isn't handed out after it either. The list says so.
func TestAWorktreeThatStoodOnSettlesItsArchive(test *testing.T) {
	test.Parallel()
	for name, end := range map[string]func(fixture *repositoryFixture){
		"retired": func(fixture *repositoryFixture) {
			fixture.ageWhole(fixture.namedWorktreePath("draft"), 3*time.Hour)
			fixture.standsAfter("draft", false, fixture.makes("beside")+fixture.swept())
		},
		"moved": func(fixture *repositoryFixture) {
			fixture.makes("draft")
			// By the move, before the removal below settles whatever it finds.
			if _, owed, readError := archivesOwed(fixture.archives, "draft"); readError != nil || owed != 0 {
				fixture.test.Errorf("the move left %d archives owed to the name (%v), want none", owed, readError)
			}
			if _, said, code := fixture.namedWorktree(fixture.repository, "remove", "draft"); code != 0 {
				fixture.test.Fatalf("removing the moved worktree exited %d:\n%s", code, said)
			}
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture := newArchiveFixture(test)
			path := fixture.makeDraft("draft")
			fixture.ageWhole(path, 8*24*time.Hour)
			whole := fixture.environment
			fixture.standInGit("*) for place in '" + filepath.Join(fixture.archives, "draft") + "'/2*; do " +
				"[ -d \"$place\" ] && [ -f '" + path + "/base.txt' ] && echo later > '" + path + "/base.txt'; done ;;")
			fixture.asksToArchive("draft", 1)
			fixture.environment = whole
			fixture.git(path, "add", "-A")
			fixture.git(path, "commit", "-q", "-m", fixtureSubject("the draft, finished"))
			fixture.git(path, "push", "-q", "origin", "HEAD:main")
			end(fixture)
			said := fixture.makes("draft")
			if strings.Contains(said, "was archived") || !strings.Contains(said, "created ") {
				test.Errorf("the landed worktree's old draft was handed out again:\n%s", said)
			}
			listed, _, _ := fixture.namedWorktree(fixture.repository, "list")
			if !strings.Contains(listed, ", its worktree having stood on") {
				test.Errorf("the list doesn't say what became of the archive:\n%s", listed)
			}
		})
	}
}

// A restore that stops partway is never read as the draft (#51bjpvt). This draft has no commit of its own, so its
// worktree is clean and at main when the patch fails to apply, and the same line asked again would move it to
// origin/main and exit 0.
func TestARestoreThatStoppedIsNeverHandedOutAsTheDraft(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	fixture.makeNamedWorktrees("draft")
	path := fixture.namedWorktreePath("draft")
	writeFixtureFile(test, filepath.Join(path, "base.txt"), "changed\n")
	writeFixtureFile(test, filepath.Join(path, "notes", "draft.txt"), "work in progress\n")
	fixture.archive("draft")
	whole := fixture.environment
	fixture.standInGit("\"apply \"*) echo 'no space left on device' >&2; exit 1 ;;")
	if _, said, code := fixture.namedWorktree(fixture.repository, "draft"); code != 1 {
		test.Fatalf("a restore whose patch fails exited %d, want 1:\n%s", code, said)
	}
	fixture.environment = whole
	_, said, code := fixture.namedWorktree(fixture.repository, "draft")
	if code != 2 || !strings.Contains(said, filepath.Join(fixture.archives, "draft")) {
		test.Errorf("asked again after a restore that stopped it exited %d, want 2 naming the archive:\n%s", code,
			said)
	}
	// Nothing else takes it either: not a removal, not the archiving, not the retirement of a clean and landed one.
	fixture.ageWhole(path, 8*24*time.Hour)
	if _, refused, code := fixture.namedWorktree(fixture.repository, "remove", "draft"); code != 2 ||
		!strings.Contains(refused, "holds only part of the archive") {
		test.Errorf("removing a half-restored worktree exited %d, want 2:\n%s", code, refused)
	}
	fixture.asksToArchive("draft", 2)
	made := fixture.makes("beside")
	log := fixture.swept()
	fixture.standsAfter("draft", true, log)
	if strings.Contains(made, "holds only part of the archive") {
		test.Errorf("a make speaks of a half-restored worktree nobody asked it about:\n%s", made)
	}
	if !strings.Contains(log, worktreePrefix+"draft standing: it holds only part of the archive ") {
		test.Errorf("the log doesn't say why the half-restored worktree was left:\n%s", log)
	}

	// The commands it prints bring the draft back whole, and leave the half-restored one aside for its owner.
	aside := path + "-partial1"
	commands := printedCommands(said)
	if len(commands) != 3 {
		test.Fatalf("it prints %d commands beside steward's own, want 3:\n%s", len(commands), said)
	}
	fixture.runs(commands[0])
	fixture.runs(commands[1])
	back := fixture.makes("draft")
	for file, want := range map[string]string{"base.txt": "changed\n", "notes/draft.txt": "work in progress\n"} {
		if contents, readError := os.ReadFile(filepath.Join(path, file)); readError != nil ||
			string(contents) != want {
			test.Errorf("%s came back as %q (%v), want %q:\n%s", file, contents, readError, want, back)
		}
	}
	// Moved aside, it is clean, at main and idle, and its archive came back since. It still stands until its owner
	// removes it.
	fixture.ageWhole(aside, 8*24*time.Hour)
	said = fixture.makes("beside_again") + fixture.swept()
	if !exists(aside) {
		test.Fatalf("the half-restored worktree moved aside was taken:\n%s", said)
	}
	fixture.runs(commands[2])
	if exists(aside) {
		test.Errorf("the command it prints for the owner left %s standing", aside)
	}
}

// printedCommands is each command steward said to run to get a draft, but steward's own.
func printedCommands(said string) []string {
	commands := []string{}
	_, advice, _ := strings.Cut(said, " To get it, ")
	for line := range strings.SplitSeq(advice, "\n") {
		if command, isCommand := strings.CutPrefix(line, "  "); isCommand && !strings.Contains(command, "go run ") {
			commands = append(commands, command)
		}
	}
	return commands
}

// runs runs a command steward printed in a shell, as a person would paste it.
func (fixture *repositoryFixture) runs(command string) {
	fixture.test.Helper()
	shell := exec.Command("/bin/sh", "-c", command)
	shell.Dir, shell.Env = fixture.repository, fixture.environment
	if output, runError := shell.CombinedOutput(); runError != nil {
		fixture.test.Fatalf("%s: %v\n%s", command, runError, output)
	}
}

// A half-restored worktree's own copy of a submodule moves aside with it: following the commands steward prints, the
// copy aside and the one restored in its place each have a git directory of their own, so work in one never writes the
// other's, and removing the worktree aside leaves the restored copy whole.
func TestAHalfRestoredCopyOfASubmoduleMovesAsideWhole(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	library := fixture.pinLibrary()
	fixture.land()
	fixture.makes("draft", withTypeScriptFlag)
	path := fixture.namedWorktreePath("draft")
	fork := filepath.Join(path, "library")
	fixture.commit(fork, "fork.txt")
	writeFixtureFile(test, filepath.Join(fork, "scratch.txt"), "untracked in the fork\n")
	writeFixtureFile(test, filepath.Join(path, "base.txt"), "changed\n")
	before, beforeFork := fixture.readBefore(path), fixture.readBefore(fork)
	fixture.archive("draft")
	whole := fixture.environment
	fixture.standInGit("\"apply \"*) echo 'no space left on device' >&2; exit 1 ;;")
	_, said, code := fixture.namedWorktree(fixture.repository, "draft")
	fixture.environment = whole
	commands := printedCommands(said)
	if code != 1 || len(commands) != 4 {
		test.Fatalf("a restore that fails after its submodule exited %d and prints %d commands, want 1 and 4:\n%s",
			code, len(commands), said)
	}
	for _, command := range commands[:3] {
		fixture.runs(command)
	}
	said = fixture.makes("draft")
	aside := filepath.Join(path+"-partial1", "library")
	gitDirectory := func(checkout string) string { return fixture.git(checkout, "rev-parse", "--absolute-git-dir") }
	if one, other := gitDirectory(aside), gitDirectory(fork); one == other {
		test.Errorf("the copy aside and the restored one share the git directory %s:\n%s", one, said)
	}
	fixture.commit(aside, "aside.txt")
	fixture.runs(commands[3])
	fixture.copiedAt(path, library, beforeFork.head)
	fixture.leftWhole(path, before, said)
	fixture.leftWhole(fork, beforeFork, said)
}

// A restore stopped once git registered its worktree and before the marker was written leaves a worktree with no file
// and no index. Nothing takes it: archived, its missing files would be a newer draft than the real one, whose archive
// stays the one its name is owed.
func TestAWorktreeRegisteredAndNeverCheckedOutIsRefused(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	path := fixture.makeDraft("draft")
	head := fixture.git(path, "rev-parse", "HEAD")
	fixture.archive("draft")
	fixture.git(fixture.repository, "worktree", "add", "-q", "--no-checkout", "--detach", path, head)
	fixture.ageWhole(path, 8*24*time.Hour)
	for _, arguments := range [][]string{{"draft"}, {"remove", "draft"}, {"archive", "draft"}} {
		_, said, code := fixture.namedWorktree(fixture.repository, arguments...)
		if code != 2 || !strings.Contains(said, "it was registered and never checked out") {
			test.Errorf("steward worktree %v of a worktree never checked out exited %d, want 2 saying so:\n%s",
				arguments, code, said)
		}
	}
	fixture.standsAfter("draft", true, "")
	// It may need any archive, so none ends while it stands, and the list says which worktree that is.
	listed, _, code := fixture.namedWorktree(fixture.repository, "list")
	if place := worktreePrefix + "draft: it was registered and never checked out"; code != 1 ||
		!strings.Contains(listed, "no archive ends, whatever they weigh, until this is put right: ") ||
		!strings.Contains(listed, place) {
		test.Errorf("the list exited %d and doesn't name the worktree that keeps archives from ending:\n%s", code,
			listed)
	}
	stored, owed, readError := archivesOwed(fixture.archives, "draft")
	if readError != nil || stored != 1 || owed != 1 {
		test.Errorf("draft has %d archives and %d are owed to it (%v), want the one", stored, owed, readError)
	}
}

// archivesOwed is how many archives archives holds of name, and how many of them aren't settled.
func archivesOwed(archives string, name string) (int, int, error) {
	stored, readError := archivesOf(archives, name)
	owed := 0
	for _, one := range stored {
		if one.settled.Settled.IsZero() {
			owed++
		}
	}
	return len(stored), owed, readError
}

// A steward killed as it takes an archived worktree out leaves the draft whole: here a git standing in for the
// machine's holds it at the first git after the worktree is out of its place, and the test kills it there. The next
// steward puts the worktree back with everything in it, and it is a draft like any other, never moved to main as if it
// were clean.
func TestAStewardKilledAsItTakesADraftOutLeavesItWhole(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	path := fixture.makeDraft("draft")
	before := fixture.readBefore(path)
	fixture.ageWhole(path, 8*24*time.Hour)
	whole := fixture.environment
	held := filepath.Join(test.TempDir(), "held")
	fixture.standInGit("*) if [ ! -e '" + path + "' ]; then : > '" + held + "'; while [ -f '" + held +
		"' ]; do sleep 0.05; done; exit 1; fi ;;")
	archiving := exec.Command(fixture.wrapper, "worktree", "archive", "draft")
	archiving.Dir, archiving.Env = fixture.repository, fixture.environment
	if startError := archiving.Start(); startError != nil {
		test.Fatal(startError)
	}
	// A readiness wait: the bound is only for a steward that never gets there.
	for deadline := time.Now().Add(5 * time.Minute); !exists(held); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			test.Error("waited 5 minutes for steward to ask git anything with the draft out of its place, and it " +
				"never did")
			break
		}
	}
	killError := archiving.Process.Kill()
	// Ignored: a killed process waits as an error.
	_ = archiving.Wait()
	// The stand-in still held ends once its file is gone.
	if stopError := errors.Join(killError, os.Remove(held)); stopError != nil || exists(path) {
		test.Fatalf("steward wasn't killed with the draft out of its place (%v)", stopError)
	}
	fixture.environment = whole
	_, said, code := fixture.namedWorktree(fixture.repository, "draft")
	if code != 2 || !strings.Contains(said, worktreePrefix+"draft back, whole") ||
		!strings.Contains(said, "has changes or untracked files") {
		test.Errorf("asking for the draft exited %d, want 2, put back and then refused for its changes:\n%s", code,
			said)
	}
	fixture.leftWhole(path, before, said)
}

// A restore stopped after its last file was in place and its archive settled, and before its marker was cleared, left a
// whole worktree: the marker names the attempt the archive was settled by, so it goes, and the worktree is a draft like
// any other. A marker of another attempt stays.
func TestARestoresMarkerLeftAfterItFinishedGoes(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	path := fixture.makeDraft("draft")
	fixture.archive("draft")
	fixture.makes("draft")
	stored, readError := archivesOf(fixture.archives, "draft")
	if readError != nil || len(stored) != 1 || stored[0].settled.Attempt == "" {
		test.Fatalf("the archive reads %+v (%v), want one settled by an attempt", stored, readError)
	}
	marker := fixture.markerOf("draft", stewardPartialMarker)
	for attempt, want := range map[string]string{stored[0].settled.Attempt: "", "another": stored[0].folder} {
		if writeError := writeWhole(marker, partialWorktree{Archive: stored[0].folder,
			Attempt: attempt}); writeError != nil {
			test.Fatal(writeError)
		}
		folder, partialError := partialArchive(path)
		if folder != want || partialError != nil || exists(marker) != (want != "") {
			test.Errorf("a marker of attempt %q reads as part of %q (%v), and stays: %v, want %q", attempt, folder,
				partialError, exists(marker), want)
		}
	}
}

// A marker half written or empty is never read as none (#51bjpvt): each reader refuses and names the file. Here the
// marker that a worktree holds only part of its draft, for a move, a removal, an archiving and a retirement, and the
// marker that an archive was settled, for the make that would bring it back.
func TestAMarkerThatCantBeReadIsRefusedByName(test *testing.T) {
	test.Parallel()
	for name, contents := range map[string]string{"empty": "", "half": "{\n\t\"archive\": \"/som", "blank": "{}\n"} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture := newArchiveFixture(test)
			fixture.makeNamedWorktrees("clean")
			fixture.ageWhole(fixture.namedWorktreePath("clean"), 8*24*time.Hour)
			partial := fixture.markerOf("clean", stewardPartialMarker)
			writeFixtureFile(test, partial, contents)
			for _, arguments := range [][]string{{"clean"}, {"remove", "clean"}, {"archive", "clean"}} {
				_, said, code := fixture.namedWorktree(fixture.repository, arguments...)
				if code != 2 || !strings.Contains(said, stewardPartialMarker+" can't be read whole") {
					test.Errorf("steward worktree %v with an unread marker exited %d, want 2 naming it:\n%s", arguments,
						code, said)
				}
			}
			// Asking for it by its name marked it active.
			fixture.ageWorktree(fixture.namedWorktreePath("clean"), 3*time.Hour)
			made := fixture.makes("beside") + fixture.swept()
			fixture.standsAfter("clean", true, made)
			if !strings.Contains(made, "clean standing: ") || !strings.Contains(made, stewardPartialMarker+
				" can't be read whole") {
				test.Errorf("the log doesn't name the marker that kept it:\n%s", made)
			}

			fixture.makeDraft("draft")
			fixture.archive("draft")
			settled := filepath.Join(fixture.redated("draft", time.Hour), settledMarker)
			writeFixtureFile(test, settled, contents)
			_, said, code := fixture.namedWorktree(fixture.repository, "draft")
			if code != 1 || !strings.Contains(said, settledMarker+" can't be read whole") {
				test.Errorf("a name whose archive has an unread marker exited %d, want 1 naming it:\n%s", code, said)
			}
			fixture.standsAfter("draft", false, said)
		})
	}
}

// redated says the archive of the named worktree was made ago, in its manifest, and returns its folder.
func (fixture *repositoryFixture) redated(name string, ago time.Duration) string {
	fixture.test.Helper()
	return fixture.rewritten(name, ago, 0)
}

// rewritten is redated, saying too that the archive's first file weighs weight more bytes than it does, so a test has
// heavy archives without writing them.
func (fixture *repositoryFixture) rewritten(name string, ago time.Duration, weight int64) string {
	fixture.test.Helper()
	stored, readError := archivesOf(fixture.archives, name)
	if readError != nil || len(stored) != 1 {
		fixture.test.Fatalf("%s has %d archives, want 1 (%v)", name, len(stored), readError)
	}
	stored[0].archive.Archived = time.Now().Add(-ago)
	stored[0].archive.Files[0].Bytes += weight
	if writeError := writeManifest(stored[0].folder, stored[0].archive); writeError != nil {
		fixture.test.Fatal(writeError)
	}
	return stored[0].folder
}

// An archive ends only when it is past 90 days and all of them together weigh over 5 GB, the oldest first, and only
// until they weigh less (#51bjpvt). Under 5 GB none ends however old. Over it, one that holds somebody's file beside
// its own is left whole, and one a standing worktree holds only part of is left, though both are the oldest.
func TestAnArchiveEndsOnlyPastItsDaysAndTheWeightOfAll(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	names := []string{"noted", "needed", "older", "old", "young"}
	for _, name := range names {
		fixture.makeDraft(name)
		fixture.archive(name)
	}
	past := func(days int) time.Duration { return worktreeArchiveKept + time.Duration(days)*24*time.Hour }
	needed := fixture.redated("needed", past(40))
	note := filepath.Join(fixture.redated("noted", past(50)), "note.txt")
	writeFixtureFile(test, note, "somebody's\n")
	fixture.redated("older", past(30))
	fixture.redated("old", past(20))
	fixture.redated("young", past(-1))
	fixture.makeNamedWorktrees("half", "any")
	if _, markError := markPartial(fixture.namedWorktreePath("half"), needed); markError != nil {
		test.Fatal(markError)
	}
	// Any asking for an archive ends those due first, one that is refused too.
	left := func(want ...string) string {
		test.Helper()
		said := fixture.asksToArchive("any", 2)
		for _, name := range names {
			whole, _ := fixture.archivedTimes(name)
			if stands := whole == 1; stands != slices.Contains(want, name) {
				test.Errorf("the archive of %s is left: %v, want %q left:\n%s", name, stands, want, said)
			}
		}
		return said
	}
	left(names...)
	half := int64(5) << 29
	fixture.rewritten("noted", past(50), half)
	fixture.rewritten("older", past(30), half)
	fixture.rewritten("old", past(20), half)
	fixture.rewritten("young", past(-1), half)
	// The list says of each what keeps it from ending, and that two are due, and ends none itself.
	listed, _, _ := fixture.namedWorktree(fixture.repository, "list")
	for name, why := range map[string]string{"needed": worktreePrefix + "half stands holding only part of it",
		"noted": "its folder holds note.txt, which isn't the archive's", "older": "", "young": ""} {
		if held := archiveLine(listed, name); strings.Contains(held, "can't end: ") != (why != "") ||
			!strings.Contains(held, why) {
			test.Errorf("the list says of the archive of %s %q, want %q", name, held, why)
		}
	}
	if !strings.Contains(listed, "; due now: 2\n") {
		test.Errorf("the list doesn't say two archives are due:\n%s", listed)
	}
	// 10 GB: older and old go and leave a little over 5, and nothing else is past its days and free to go.
	said := left("noted", "needed", "young")
	for _, folder := range []string{needed, filepath.Dir(note)} {
		if !strings.Contains(said, "the archive "+folder+" is past its days and can't end: ") {
			test.Errorf("it doesn't say why %s can't end:\n%s", folder, said)
		}
	}
	if !exists(note) {
		test.Error("a file that isn't the archive's went")
	}
}

// archiveLine is the line listed has of the archive of name, empty when it has none.
func archiveLine(listed string, name string) string {
	for line := range strings.SplitSeq(listed, "\n") {
		if strings.HasPrefix(line, "  "+name+"  archived ") {
			return line
		}
	}
	return ""
}

// Ending archives stops once they weigh less than 5 GB: of two past their days, only the older goes. While one can't be
// read nobody can say what they weigh, so none goes.
func TestEndingArchivesStopsOnceTheyWeighLess(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	for _, name := range []string{"older", "old"} {
		fixture.makeDraft(name)
		fixture.archive(name)
	}
	fixture.makeNamedWorktrees("any")
	fixture.rewritten("older", worktreeArchiveKept+48*time.Hour, 6<<30)
	// The older alone weighs enough to end, so only the unread one beside it keeps it.
	unread := filepath.Join(fixture.rewritten("old", worktreeArchiveKept+24*time.Hour, 3<<30), settledMarker)
	writeFixtureFile(test, unread, "")
	said := fixture.asksToArchive("any", 2)
	if whole, _ := fixture.archivedTimes("older"); whole != 1 || !strings.Contains(said, "no archive ends") ||
		!strings.Contains(said, settledMarker) {
		test.Errorf("an archive ended, or the unread one isn't named, while the weight of all can't be told:\n%s", said)
	}
	// The list says so too, and that it isn't the whole answer by its exit code.
	listed, _, code := fixture.namedWorktree(fixture.repository, "list")
	if code != 1 || !strings.Contains(listed, "no archive ends, whatever they weigh, until this is put right: "+
		unread) {
		test.Errorf("the list exited %d beside an archive that can't be read, want 1 naming it:\n%s", code, listed)
	}
	if removeError := os.Remove(unread); removeError != nil {
		test.Fatal(removeError)
	}
	said = fixture.asksToArchive("any", 2)
	for name, want := range map[string]int{"older": 0, "old": 1} {
		if whole, making := fixture.archivedTimes(name); whole != want || making != 0 {
			test.Errorf("%d archives of %s are left and %d half gone, want %d:\n%s", whole, name, making, want, said)
		}
	}
	if !strings.Contains(said, "removed the archive of older from ") {
		test.Errorf("it doesn't say it removed the archive:\n%s", said)
	}
}

// A run stopped before its archive was proven leaves a making folder, which nothing takes for an archive however whole
// it looks (#51bjpvt): its name makes a new worktree, and the next archiving clears the folder.
func TestAStoppedRunsFolderIsNeverAnArchive(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	fixture.makeDraft("draft")
	fixture.archive("draft")
	folder := fixture.redated("draft", time.Hour)
	leftover := filepath.Join(filepath.Dir(folder), sharedMakingPrefix+filepath.Base(folder))
	if renameError := os.Rename(folder, leftover); renameError != nil {
		test.Fatal(renameError)
	}
	listed, _, _ := fixture.namedWorktree(fixture.repository, "list")
	if !strings.Contains(listed, "0 archives, ") {
		test.Errorf("the list takes a stopped run's folder for an archive:\n%s", listed)
	}
	said := fixture.makes("draft")
	if strings.Contains(said, "was archived") || !strings.Contains(said, "created ") {
		test.Errorf("a stopped run's folder was brought back:\n%s", said)
	}
	said = fixture.asksToArchive("draft", 2)
	if _, making := fixture.archivedTimes("draft"); making != 0 {
		test.Errorf("the archiving left the stopped run's folder:\n%s", said)
	}
}

// An archive whose bytes changed since it was proven isn't restored from: its name is refused, saying which file, and
// nothing is made in its place.
func TestADamagedArchiveIsntBroughtBack(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	fixture.makeDraft("draft")
	fixture.archive("draft")
	patch := filepath.Join(fixture.redated("draft", time.Hour), archivedChanges)
	writeFixtureFile(test, patch, "not the patch\n")
	_, said, code := fixture.namedWorktree(fixture.repository, "draft")
	if code != 1 || !strings.Contains(said, archivedChanges+" isn't what was archived") {
		test.Errorf("bringing back a damaged archive exited %d, want 1 naming the file:\n%s", code, said)
	}
	fixture.standsAfter("draft", false, said)
}

// While another steward holds the archives nothing is archived, so two never archive one worktree at once.
func TestNothingIsArchivedBesideAnotherStewardsArchiving(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	fixture.ageWhole(fixture.makeDraft("draft"), 8*24*time.Hour)
	release, holdError := holdArchives(fixture.archives)
	if holdError != nil || release == nil {
		test.Fatalf("holding the archives: %v", holdError)
	}
	if said := fixture.asksToArchive("draft", 2); !strings.Contains(said, "another steward is archiving") {
		test.Errorf("it doesn't say who holds the archives:\n%s", said)
	}
	release()
	fixture.asksToArchive("draft", 0)
}

// The archives hang from the home the pool does, never from `HOME`, when no variable names another folder.
//
// Not parallel: it sets variables of the process every other test reads.
func TestTheArchivesHangFromTheAccountsHome(test *testing.T) {
	test.Setenv("HOME", test.TempDir())
	test.Setenv(worktreeArchivesVariable, "")
	home, homeError := poolHome()
	if homeError != nil {
		test.Fatal(homeError)
	}
	archives, archivesError := worktreeArchives()
	if want := filepath.Join(home, ".ahraos", "branch-archives", "cohere-worktrees"); archivesError != nil ||
		archives != want {
		test.Errorf("the archives are in %s (%v), want %s", archives, archivesError, want)
	}
}
