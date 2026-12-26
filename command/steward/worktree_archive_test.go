//go:build darwin || linux

package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// needsArchiving skips the test where the kernel won't tell every process's working folder, since steward archives
// nothing there, so there is nothing to test: on Linux a login session's helper is such a process. macOS tells them
// all.
func needsArchiving(test *testing.T) {
	test.Helper()
	if _, readError := workingFolders(); readError != nil && runtime.GOOS != "darwin" {
		test.Skipf("steward archives no worktree here, since it can't ask which are in use: %v", readError)
	}
}

// newArchiveFixture is a repository fixture with an origin, for tests that archive a worktree (needsArchiving). Its
// main holds what the worktrees of a test change: a binary file, a script, a file to delete, and an ignore file.
func newArchiveFixture(test *testing.T) *repositoryFixture {
	test.Helper()
	needsArchiving(test)
	fixture := newRepositoryFixture(test)
	fixture.commitOn(fixture.repository, map[string]string{
		"binary.bin": "\x00\x01first\xff",
		"script.sh":  "#!/bin/sh\n",
		"gone.txt":   "to be deleted\n",
		".gitignore": "*.log\n.cache/\n",
	}, "base: what worktrees change")
	fixture.withOrigin()
	return fixture
}

// makeDraft makes the named worktree and leaves a draft in it that main never saw: a commit, a file changed and one
// git doesn't track. It returns the worktree's path.
func (fixture *repositoryFixture) makeDraft(name string) string {
	fixture.test.Helper()
	fixture.makeNamedWorktrees(name)
	path := fixture.namedWorktreePath(name)
	fixture.commit(path, name+".txt")
	writeFixtureFile(fixture.test, filepath.Join(path, "base.txt"), "changed in "+name+"\n")
	writeFixtureFile(fixture.test, filepath.Join(path, "notes", "draft.txt"), "work in progress in "+name+"\n")
	return path
}

// ageWhole sets back by ago the time of every file, link and folder in the worktree at path and in its git directory,
// and in its own copies of a library and theirs, as if nobody had touched it since.
func (fixture *repositoryFixture) ageWhole(path string, ago time.Duration) {
	fixture.test.Helper()
	roots := []string{path, fixture.git(path, "rev-parse", "--absolute-git-dir")}
	for _, library := range []string{"library", filepath.Join("other", "library")} {
		copied := filepath.Join(path, library)
		if exists(filepath.Join(copied, ".git")) && !isLink(copied) {
			roots = append(roots, fixture.git(copied, "rev-parse", "--absolute-git-dir"))
		}
	}
	then := unix.NsecToTimespec(time.Now().Add(-ago).UnixNano())
	for _, root := range roots {
		walkError := filepath.WalkDir(root, func(walked string, _ fs.DirEntry, walkError error) error {
			if walkError != nil {
				return walkError
			}
			return unix.UtimesNanoAt(unix.AT_FDCWD, walked, []unix.Timespec{then, then}, unix.AT_SYMLINK_NOFOLLOW)
		})
		if walkError != nil {
			fixture.test.Fatal(walkError)
		}
	}
}

// markerOf is where a marker of steward's sits for the named worktree, in its own git directory.
func (fixture *repositoryFixture) markerOf(name string, marker string) string {
	fixture.test.Helper()
	return filepath.Join(fixture.git(fixture.namedWorktreePath(name), "rev-parse", "--absolute-git-dir"), marker)
}

// exists reports whether anything is at path.
func exists(path string) bool {
	_, statError := os.Lstat(path)
	return statError == nil
}

// isLink reports whether path is a link.
func isLink(path string) bool {
	information, statError := os.Lstat(path)
	return statError == nil && information.Mode()&fs.ModeSymlink != 0
}

// makes makes the named worktree, or brings it back, and returns what steward said, failing the test unless it exits 0.
func (fixture *repositoryFixture) makes(name string, arguments ...string) string {
	fixture.test.Helper()
	_, standardError, code := fixture.namedWorktree(fixture.repository, append([]string{name}, arguments...)...)
	if code != 0 {
		fixture.test.Fatalf("steward worktree %s %v exited %d:\n%s", name, arguments, code, standardError)
	}
	return standardError
}

// asksToArchive runs steward worktree archive for the named worktree, failing the test unless it exits as code says and
// leaves the worktree standing for any code but 0, and returns what it said.
func (fixture *repositoryFixture) asksToArchive(name string, want int) string {
	fixture.test.Helper()
	// A sweep's git stands in the worktree it judges, which would be refused for that.
	fixture.swept()
	_, standardError, code := fixture.namedWorktree(fixture.repository, "archive", name)
	if code != want {
		fixture.test.Fatalf("steward worktree archive %s exited %d, want %d:\n%s", name, code, want, standardError)
	}
	fixture.standsAfter(name, want != 0, standardError)
	return standardError
}

// archive ages the named worktree eight days and archives it, and returns what steward said.
func (fixture *repositoryFixture) archive(name string) string {
	fixture.test.Helper()
	fixture.ageWhole(fixture.namedWorktreePath(name), 8*24*time.Hour)
	return fixture.asksToArchive(name, 0)
}

// archivedTimes is how many archives the fixture holds of the named worktree, whole ones and making folders apart.
func (fixture *repositoryFixture) archivedTimes(name string) (int, int) {
	fixture.test.Helper()
	entries, readError := os.ReadDir(filepath.Join(fixture.archives, name))
	if readError != nil && !errors.Is(readError, fs.ErrNotExist) {
		fixture.test.Fatal(readError)
	}
	whole, making := 0, 0
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), sharedMakingPrefix) {
			making++
		} else {
			whole++
		}
	}
	return whole, making
}

// leftWhole fails the test unless the worktree at path still reads as before did, saying what steward said.
func (fixture *repositoryFixture) leftWhole(path string, before checkoutReading, said string) {
	fixture.test.Helper()
	now, readError := readCheckout(path)
	if readError != nil {
		fixture.test.Fatalf("reading %s: %v\n%s", path, readError, said)
	}
	if differError := readingsDiffer(before, now); differError != nil {
		fixture.test.Errorf("%s isn't as it was: %v\n%s", path, differError, said)
	}
	if string(before.patch) != string(now.patch) {
		fixture.test.Errorf("%s's changes are %q, want %q\n%s", path, now.patch, before.patch, said)
	}
}

// readBefore reads the worktree at path as it stands.
func (fixture *repositoryFixture) readBefore(path string) checkoutReading {
	fixture.test.Helper()
	reading, readError := readCheckout(path)
	if readError != nil {
		fixture.test.Fatal(readError)
	}
	return reading
}

// A worktree nobody touched for a week, holding work main never saw, is archived by its name and taken out, and
// one line brings it back as it was (#51bjpvt): two commits, a file changed, one deleted, one staged as new, a binary
// file's bytes, a script made executable, and untracked files, one binary, one executable, one a link and one whose
// name begins with a space. Its submodule comes back a link, as a new worktree's is, and the archive is kept.
func TestAWorktreeUntouchedForAWeekIsArchivedAndComesBackAsItWas(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	fixture.pinLibrary()
	fixture.land()
	fixture.makeNamedWorktrees("draft")
	path := fixture.namedWorktreePath("draft")
	fixture.git(path, "switch", "-q", "-c", "a-branch")
	fixture.commit(path, "one.txt")
	fixture.commit(path, "two.txt")
	head := fixture.git(path, "rev-parse", "HEAD")
	writeFiles(test, path, map[string]string{
		"base.txt":         "changed\n",
		"binary.bin":       "\x00\x02second\xfe\x00",
		"staged.txt":       "new and staged\n",
		"notes/draft.txt":  "untracked\n",
		" leading.txt":     "a name with a space first\n",
		"notes/image.bin":  "\x00\xff\x00untracked",
		"notes/run.sh":     "#!/bin/sh\necho ran\n",
		".cache/kept.json": "a cache goes with its worktree\n",
	})
	fixture.git(path, "add", "staged.txt")
	for _, act := range []error{
		os.Remove(filepath.Join(path, "gone.txt")),
		os.Chmod(filepath.Join(path, "script.sh"), 0o755),
		os.Chmod(filepath.Join(path, "notes", "run.sh"), 0o700),
		os.Symlink("../base.txt", filepath.Join(path, "notes", "link")),
	} {
		if act != nil {
			test.Fatal(act)
		}
	}
	before := fixture.readBefore(path)
	if len(before.untracked) != 5 {
		test.Fatalf("the draft has %d untracked files, want 5, so this shows less than it says: %q",
			len(before.untracked), before.untracked)
	}

	said := fixture.archive("draft")
	if whole, making := fixture.archivedTimes("draft"); whole != 1 || making != 0 {
		test.Fatalf("the archives hold %d of draft and %d half made, want 1 and none:\n%s", whole, making, said)
	}
	if !strings.Contains(said, "steward worktree draft brings it back") {
		test.Errorf("it doesn't say how the worktree comes back:\n%s", said)
	}
	if registered := fixture.git(fixture.repository, "worktree", "list"); strings.Contains(registered, "draft") {
		test.Errorf("git still lists the archived worktree:\n%s", registered)
	}

	// Its branch is gone too and git has let go of what nothing holds, so the commits come from the archive alone.
	fixture.git(fixture.repository, "branch", "-D", "a-branch")
	fixture.git(fixture.repository, "reflog", "expire", "--expire=now", "--expire-unreachable=now", "--all")
	fixture.git(fixture.repository, "gc", "--quiet", "--prune=now")
	held := exec.Command("git", "cat-file", "-e", head)
	held.Dir, held.Env = fixture.repository, fixture.environment
	if held.Run() == nil {
		test.Fatal("the repository still holds the archived commits, so this wouldn't show the archive brings them")
	}
	said = fixture.makes("draft")
	if !strings.Contains(said, "draft was archived "+time.Now().Format("2006-")) ||
		!strings.Contains(said, "on no branch where it was on a-branch") {
		test.Errorf("bringing it back doesn't say when it was archived and what branch it was on:\n%s", said)
	}
	fixture.leftWhole(path, before, said)
	if status := fixture.git(path, "log", "-2", "--format=%s"); !strings.Contains(status, "add two.txt") ||
		!strings.Contains(status, "add one.txt") {
		test.Errorf("the commits that came back are %q", status)
	}
	// Read apart from the reader the archive itself compares with.
	if contents, readError := os.ReadFile(filepath.Join(path, "binary.bin")); readError != nil ||
		string(contents) != "\x00\x02second\xfe\x00" {
		test.Errorf("the binary file came back as %q (%v)", contents, readError)
	}
	if target, readError := os.Readlink(filepath.Join(path, "notes", "link")); readError != nil ||
		target != "../base.txt" {
		test.Errorf("the link came back to %q (%v)", target, readError)
	}
	for file, mode := range map[string]fs.FileMode{"script.sh": 0o755, "notes/run.sh": 0o700} {
		if information, statError := os.Stat(filepath.Join(path, file)); statError != nil ||
			information.Mode().Perm() != mode {
			test.Errorf("%s came back with a mode other than %v: %v (%v)", file, mode, information, statError)
		}
	}
	if _, statError := os.Lstat(filepath.Join(path, "gone.txt")); !errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("the deleted file came back (%v)", statError)
	}
	fixture.sharedAt(path, fixture.git(path, "rev-parse", "HEAD:library"))
	if whole, _ := fixture.archivedTimes("draft"); whole != 1 {
		test.Errorf("bringing the worktree back left %d archives of it, want its one kept", whole)
	}
}

// A branch main was brought into stands on two commits of main, where it left and where main was brought in, and its
// archive restores from both. The merge is made with git's plumbing, as the worktree tests before this make one.
func TestAWorktreeThatBroughtMainInIsArchived(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	path := fixture.makeDraft("draft")
	fixture.commit(fixture.repository, "later.txt")
	fixture.land()
	fixture.git(path, "add", "-A")
	writeFixtureFile(test, filepath.Join(path, "later.txt"), "later.txt\n")
	fixture.git(path, "add", "later.txt")
	merge := fixture.git(path, "commit-tree", fixture.git(path, "write-tree"), "-p", "HEAD", "-p",
		fixture.git(fixture.repository, "rev-parse", "HEAD"), "-m", fixtureSubject("main brought in"))
	fixture.git(path, "update-ref", "--no-deref", "HEAD", merge)
	fixture.commit(path, "after.txt")
	before := fixture.readBefore(path)
	fixture.archive("draft")
	fixture.leftWhole(path, before, fixture.makes("draft"))
}

// Idle means nobody touched anything for a week (#51bjpvt), so each of these worktrees, a week old but for one touch
// that git's own times don't show, stands: a file written, a file taken out, which only its folder's time tells, a
// file in its git folder, a steward command run in it, and a file written in its own copy of a submodule.
func TestAWorktreeWithOneThingTouchedIsntArchived(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	fixture.pinLibrary()
	fixture.land()
	touches := map[string]func(path string) error{
		"written": func(path string) error {
			now := time.Now()
			return os.Chtimes(filepath.Join(path, "script.sh"), now, now)
		},
		"deleted": func(path string) error { return os.Remove(filepath.Join(path, "notes", "draft.txt")) },
		"gitted": func(path string) error {
			return os.WriteFile(filepath.Join(fixture.git(path, "rev-parse", "--absolute-git-dir"), "FETCH_HEAD"), nil,
				0o644)
		},
		"copied": func(path string) error {
			now := time.Now()
			return os.Chtimes(filepath.Join(path, "library", "first.txt"), now, now)
		},
		"stewarded": func(path string) error { return markWorktree(path, stewardActiveMarker) },
	}
	for name, touch := range touches {
		if name == "copied" {
			fixture.makes(name, withTypeScriptFlag)
			fixture.commit(fixture.namedWorktreePath(name), "copied.txt")
		} else {
			fixture.makeDraft(name)
		}
		path := fixture.namedWorktreePath(name)
		fixture.ageWhole(path, 8*24*time.Hour)
		if touchError := touch(path); touchError != nil {
			test.Fatal(touchError)
		}
	}
	for name := range touches {
		if said := fixture.asksToArchive(name, 2); !strings.Contains(said, " was touched within a week") {
			test.Errorf("%s is refused for another reason than its touch:\n%s", name, said)
		}
	}
}

// A worktree a process works in is in use however old its files are: here this test's own child stands in a folder of
// it. Once the child is gone the worktree is archived, which shows the child is what kept it.
func TestAWorktreeAProcessWorksInIsntArchived(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	path := fixture.makeDraft("draft")
	fixture.ageWhole(path, 8*24*time.Hour)
	child := processTreeHelper(append(os.Environ(), processTreeBlockedVariable+"=1"))
	child.Dir = filepath.Join(path, "notes")
	input, pipeError := child.StdinPipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	if startError := child.Start(); startError != nil {
		test.Fatal(startError)
	}
	if said := fixture.asksToArchive("draft", 2); !strings.Contains(said,
		"process "+strconv.Itoa(child.Process.Pid)+" ") {
		test.Errorf("the refusal doesn't name the process that works in the worktree:\n%s", said)
	}
	// The child reads until its input closes, then ends.
	if endError := errors.Join(input.Close(), child.Wait()); endError != nil {
		test.Fatal(endError)
	}
	fixture.asksToArchive("draft", 0)
}

// Where the kernel can't be asked who works where, nobody is taken to be elsewhere: the read's failure is an answer of
// its own, never an empty one.
func TestAnUnreadProcessIsNeverReadAsNobodyThere(test *testing.T) {
	test.Parallel()
	folder := test.TempDir()
	unasked := errors.New("the kernel doesn't tell")
	if _, workError := worksIn(folder, func() ([]workingFolder, error) {
		return nil, unasked
	}); !errors.Is(workError, unasked) {
		test.Errorf("a read that failed was answered with %v, want its failure", workError)
	}
	beside := workingFolder{pid: 1, name: "beside", folder: folder + "-beside"}
	if working, workError := worksIn(folder, func() ([]workingFolder, error) {
		return []workingFolder{beside}, nil
	}); working != "" || workError != nil {
		test.Errorf("a process in a folder beside it was read as in it: %q (%v)", working, workError)
	}
}

// steward's own look at a worktree leaves every file of its git folder as it was, so no make keeps one from ever
// reading as idle (#51bjpvt). Each file here has a new time and its old content, which has `git status` and `git diff`
// write the index again, in a worktree holding a draft, a clean one, and one that is clean but for its own copy of a
// submodule.
func TestAMakesLookNeverTouchesAWorktree(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	fixture.pinLibrary()
	fixture.land()
	fixture.makeDraft("draft")
	fixture.makeNamedWorktrees("clean")
	fixture.makes("copied", withTypeScriptFlag)
	writeFixtureFile(test, filepath.Join(fixture.namedWorktreePath("copied"), "library", "first.txt"), "changed\n")
	indexes := map[string]time.Time{}
	for _, name := range []string{"draft", "clean", "copied"} {
		path := fixture.namedWorktreePath(name)
		checkouts := []string{path}
		if name == "copied" {
			checkouts = append(checkouts, filepath.Join(path, "library"))
		}
		fixture.ageWhole(path, 3*time.Hour)
		for _, checkout := range checkouts {
			now := time.Now()
			for _, file := range []string{"script.sh", "second.txt"} {
				if changeError := os.Chtimes(filepath.Join(checkout, file), now, now); changeError != nil &&
					!errors.Is(changeError, fs.ErrNotExist) {
					test.Fatal(changeError)
				}
			}
			index := filepath.Join(fixture.git(checkout, "rev-parse", "--absolute-git-dir"), "index")
			information, statError := os.Stat(index)
			if statError != nil {
				test.Fatal(statError)
			}
			indexes[index] = information.ModTime()
		}
	}
	// clean is kept, so that the retirement's look at it is all that happens to it.
	if _, said, code := fixture.namedWorktree(fixture.repository, "keep", "clean", "to be looked at"); code != 0 {
		test.Fatalf("keeping a worktree exited %d:\n%s", code, said)
	}
	leftUnlanded(fixture.namedWorktreePath("clean"), fixture.git(fixture.repository, "rev-parse", "HEAD"))
	said := fixture.makes("new") + fixture.swept()
	for _, arguments := range [][]string{{"list"}, {"list", "draft"}, {"list", "clean"}, {"list", "copied"}} {
		if _, listError, code := fixture.namedWorktree(fixture.repository, arguments...); code != 0 {
			test.Fatalf("steward worktree %v exited %d:\n%s", arguments, code, listError)
		}
	}
	for index, before := range indexes {
		information, statError := os.Stat(index)
		if statError != nil {
			test.Fatalf("reading %s: %v\n%s", index, statError, said)
		}
		if !information.ModTime().Equal(before) {
			test.Errorf("steward's look wrote %s", index)
		}
	}
}

// A worktree is taken out only once its archive restored it (#51bjpvt). Each archive here is broken a different way,
// by a git standing in for the machine's at one command: a bundle that leaves out a commit, which the repository it
// came from would hide by holding the commit itself; a patch that doesn't apply; and a restored file that differs.
// Each worktree stands as it was, with no archive left, and steward says why.
func TestAWorktreeWhoseArchiveDoesntRestoreItStands(test *testing.T) {
	test.Parallel()
	for name, broken := range map[string]struct {
		script string
		said   string
	}{
		"a bundle without its first commit": {
			script: "\"bundle create \"*) exec \"$real\" bundle create --quiet \"$4\" HEAD '^HEAD~1' ;;",
			said:   "the bundle leaves out ",
		},
		"a patch that doesn't apply": {
			script: "\"diff-index -p \"*) \"$real\" \"$@\" | sed 's/^-base.txt/-never there/'; exit 0 ;;",
			said:   "applying ",
		},
		"a file that comes back different": {
			script: "\"apply \"*) \"$real\" \"$@\" && echo more >> script.sh; exit $? ;;",
			said:   "1 files differ, first script.sh",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture := newArchiveFixture(test)
			path := fixture.makeDraft("draft")
			fixture.commit(path, "another.txt")
			before := fixture.readBefore(path)
			fixture.ageWhole(path, 8*24*time.Hour)
			fixture.standInGit(broken.script)
			said := fixture.asksToArchive("draft", 1)
			fixture.leftWhole(path, before, said)
			if whole, making := fixture.archivedTimes("draft"); whole != 0 || making != 0 {
				test.Errorf("a broken archive was left, %d whole and %d half made:\n%s", whole, making, said)
			}
			if !strings.Contains(said, "its archive doesn't restore it: ") || !strings.Contains(said, broken.said) {
				test.Errorf("it doesn't say why the worktree stands, want %q:\n%s", broken.said, said)
			}
		})
	}
}

// A file changed while the archive was being proven keeps its worktree (#51bjpvt): a git standing in for the machine's
// writes an untracked file as the proof applies the patch, and sets its time back, so only its bytes tell.
func TestAFileChangedWhileItsArchiveIsProvenKeepsItsWorktree(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	path := fixture.makeDraft("draft")
	fixture.ageWhole(path, 8*24*time.Hour)
	draft := filepath.Join(path, "notes", "draft.txt")
	fixture.standInGit("\"apply \"*) echo later > '" + draft + "'; touch -t 202001010000 '" + draft + "' ;;")
	said := fixture.asksToArchive("draft", 1)
	if contents, readError := os.ReadFile(draft); readError != nil || string(contents) != "later\n" {
		test.Errorf("the file changed meanwhile holds %q (%v)", contents, readError)
	}
	if whole, making := fixture.archivedTimes("draft"); whole != 0 || making != 0 {
		test.Errorf("an archive of what the worktree no longer holds was left, %d whole and %d half made", whole,
			making)
	}
	if !strings.Contains(said, "it changed while its archive was being proven: 1 files differ, first notes/draft.txt") {
		test.Errorf("it doesn't say what changed:\n%s", said)
	}
}

// A tracked file changed at the last moment, after steward deleted the untracked files the archive holds and before git
// is forced, stops the removal (#51bjpvt): the third time steward reads the worktree's patch, a git standing in for the
// machine's writes the file first. The change stays, the untracked file is back, the library is a link again, and the
// archive is kept.
func TestAFileChangedAtTheLastMomentKeepsItsWorktreeWhole(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	fixture.pinLibrary()
	fixture.land()
	path := fixture.makeDraft("draft")
	before := fixture.readBefore(path)
	fixture.ageWhole(path, 8*24*time.Hour)
	reads := filepath.Join(test.TempDir(), "reads")
	fixture.standInGit("\"diff-index -p \"*) if [ \"$(basename \"$PWD\")\" = " + worktreePrefix + "draft ]; then " +
		"echo read >> '" + reads + "'; [ \"$(grep -c read '" + reads + "')\" = 3 ] && echo late > base.txt; fi ;;")
	said := fixture.asksToArchive("draft", 1)
	if contents, readError := os.ReadFile(filepath.Join(path, "base.txt")); readError != nil ||
		string(contents) != "late\n" {
		test.Fatalf("the late change reads %q (%v), so the removal wasn't stopped by it:\n%s", contents, readError,
			said)
	}
	now := fixture.readBefore(path)
	if now.files["notes/draft.txt"] == "" || now.files["notes/draft.txt"] != before.files["notes/draft.txt"] {
		test.Errorf("the untracked file wasn't put back:\n%s", said)
	}
	fixture.sharedAt(path, fixture.git(path, "rev-parse", "HEAD:library"))
	if whole, _ := fixture.archivedTimes("draft"); whole != 1 {
		test.Errorf("%d archives are kept, want the one proven:\n%s", whole, said)
	}
	if marker := fixture.markerOf("draft", stewardPartialMarker); exists(marker) {
		test.Errorf("%s says a worktree that was put back whole holds only part of its draft", marker)
	}
	if !strings.Contains(said, "changed as it was being taken out") {
		test.Errorf("it doesn't say why it stopped:\n%s", said)
	}
}

// An edit made and hidden from git at the last moment, after steward's last reading of the worktree, stops the removal
// too, though the patch reads as archived (#51bjpvt): the third time steward reads the patch, a git standing in for
// the machine's edits a file and tells git to pass it by first.
func TestAnEditHiddenAtTheLastMomentKeepsItsWorktree(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	path := fixture.makeDraft("draft")
	fixture.ageWhole(path, 8*24*time.Hour)
	reads := filepath.Join(test.TempDir(), "reads")
	fixture.standInGit("\"diff-index -p \"*) if [ \"$(basename \"$PWD\")\" = " + worktreePrefix + "draft ]; then " +
		"echo read >> '" + reads + "'; if [ \"$(grep -c read '" + reads + "')\" = 3 ]; then echo hidden > script.sh; " +
		"\"$real\" update-index --assume-unchanged script.sh; fi; fi ;;")
	said := fixture.asksToArchive("draft", 1)
	for file, want := range map[string]string{"script.sh": "hidden\n",
		"notes/draft.txt": "work in progress in draft\n"} {
		if contents, readError := os.ReadFile(filepath.Join(path, file)); readError != nil ||
			string(contents) != want {
			test.Errorf("%s holds %q (%v), want %q:\n%s", file, contents, readError, want, said)
		}
	}
	if !strings.Contains(said, "git was told to pass by changes to script.sh (assume-unchanged)") {
		test.Errorf("it doesn't say why it stopped:\n%s", said)
	}
}

// A worktree's own copy of a submodule that holds work is archived with it, commit, change and untracked file, and
// comes back a copy of its own at the commit it had. A copy that holds none is taken out, and comes back a link.
func TestASubmodulesOwnCopyIsArchivedWhenItHoldsWork(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	library := fixture.pinLibrary()
	fixture.land()
	for _, name := range []string{"forked", "plain"} {
		fixture.makes(name, withTypeScriptFlag)
		fixture.commit(fixture.namedWorktreePath(name), name+".txt")
	}
	forked := fixture.namedWorktreePath("forked")
	fork := filepath.Join(forked, "library")
	fixture.commit(fork, "fork.txt")
	writeFixtureFile(test, filepath.Join(fork, "first.txt"), "changed in the fork\n")
	writeFixtureFile(test, filepath.Join(fork, "scratch.txt"), "untracked in the fork\n")
	head := fixture.git(fork, "rev-parse", "HEAD")
	before, beforeFork := fixture.readBefore(forked), fixture.readBefore(fork)
	fixture.archive("forked")
	if registered := fixture.git(library, "worktree", "list"); strings.Contains(registered, "forked") {
		test.Errorf("the library still lists the archived copy:\n%s", registered)
	}
	said := fixture.makes("forked")
	fixture.copiedAt(forked, library, head)
	fixture.leftWhole(forked, before, said)
	fixture.leftWhole(fork, beforeFork, said)

	// Marked as steward marks a link, the copy is no link, and is refused until the mark is cleared.
	plain := fixture.namedWorktreePath("plain")
	fixture.git(plain, "update-index", "--skip-worktree", "library")
	fixture.ageWhole(plain, 8*24*time.Hour)
	if refused := fixture.asksToArchive("plain", 2); !strings.Contains(refused, "changes to library (skip-worktree)") {
		test.Errorf("a marked copy is refused for another reason:\n%s", refused)
	}
	fixture.git(plain, "update-index", "--no-skip-worktree", "library")
	fixture.archive("plain")
	fixture.makes("plain")
	fixture.sharedAt(fixture.namedWorktreePath("plain"), fixture.git(fixture.namedWorktreePath("plain"), "rev-parse",
		"HEAD:library"))
}

// A submodule's own copy at another commit than its pin, with nothing else of its own, is archived for that commit,
// which nothing else records, and comes back a copy at it, not a link at the pin.
func TestACopyOffItsPinComesBackAtItsCommit(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	library := fixture.pinLibrary()
	fixture.land()
	fixture.makes("draft", withTypeScriptFlag)
	path := fixture.namedWorktreePath("draft")
	copied := filepath.Join(path, "library")
	fixture.git(copied, "checkout", "-q", "--detach", "HEAD~1")
	held := fixture.git(copied, "rev-parse", "HEAD")
	fixture.archive("draft")
	fixture.makes("draft")
	fixture.copiedAt(path, library, held)
}

// A worktree holding what no archive of it would hold is left standing, and says why (#51bjpvt): a repository in its
// git folder, a file git ignores that is no cache, a repository of its own inside it, with a commit, without one, and
// in a cache's folder that git doesn't ignore, content staged that its file no longer holds, a merge under way, and
// one git locked. The list says why each was left. A repository in a cache git does ignore, as SwiftPM's packages are,
// keeps none.
func TestAWorktreeHoldingWhatNoArchiveWouldStandsAndSaysWhy(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	gitDirectory := func(name string) string {
		return fixture.git(fixture.namedWorktreePath(name), "rev-parse", "--absolute-git-dir")
	}
	holding := map[string]struct {
		hold func(path string)
		said string
	}{
		"modules": {func(string) {
			writeFixtureFile(test, filepath.Join(gitDirectory("modules"), "modules", "library", "HEAD"), "ref\n")
		}, "its git folder holds a repository under modules, library"},
		"ignored": {func(path string) {
			writeFixtureFile(test, filepath.Join(path, "logs", "run.log"), "kept for a reason\n")
		}, "it holds logs/run.log, which git ignores"},
		"nested": {func(path string) {
			fixture.git(path, "init", "-q", "inner")
			fixture.commit(filepath.Join(path, "inner"), "inner.txt")
		}, "it holds a repository of its own at inner, which no archive of it would hold"},
		"unborn": {func(path string) {
			fixture.git(path, "init", "-q", filepath.Join("notes", "unborn"))
		}, "it holds a repository of its own at notes/unborn, which no archive of it would hold"},
		"build": {func(path string) {
			fixture.git(path, "init", "-q", filepath.Join(".build", "package"))
		}, "it holds a repository of its own at .build/package, which no archive of it would hold"},
		"staged": {func(path string) {
			writeFixtureFile(test, filepath.Join(path, "script.sh"), "staged\n")
			fixture.git(path, "add", "script.sh")
			writeFixtureFile(test, filepath.Join(path, "script.sh"), "and changed again\n")
		}, "script.sh is staged with content its file doesn't hold"},
		"merging": {func(path string) {
			writeFixtureFile(test, filepath.Join(gitDirectory("merging"), "MERGE_HEAD"),
				fixture.git(path, "rev-parse", "HEAD")+"\n")
		}, "it is in the middle of a merge"},
		"locked": {func(path string) { fixture.git(fixture.repository, "worktree", "lock", path) },
			"its git worktree is locked"},
	}
	before := map[string]checkoutReading{}
	for name, one := range holding {
		path := fixture.makeDraft(name)
		one.hold(path)
		// One holding a repository of its own can't be read as a checkout, which is what refuses it.
		if reading, readError := readCheckout(path); readError == nil {
			before[name] = reading
		}
	}
	for name, one := range holding {
		fixture.ageWhole(fixture.namedWorktreePath(name), 8*24*time.Hour)
		said := fixture.asksToArchive(name, 2)
		if reading, was := before[name]; was {
			fixture.leftWhole(fixture.namedWorktreePath(name), reading, said)
		}
		if line := worktreePrefix + name + " standing, not archived: " + one.said; !strings.Contains(said, line) {
			test.Errorf("it doesn't say %q:\n%s", line, said)
		}
		if whole, making := fixture.archivedTimes(name); whole != 0 || making != 0 {
			test.Errorf("%s was archived %d times and half archived %d", name, whole, making)
		}
	}
	listed, _, _ := fixture.namedWorktree(fixture.repository, "list")
	for name, one := range holding {
		if !strings.Contains(listed, "  "+name+"  ") || !strings.Contains(listed, ": "+one.said) {
			test.Errorf("the list doesn't say why %s was left, %q:\n%s", name, one.said, listed)
		}
	}
	cached := fixture.makeDraft("cached")
	fixture.git(cached, "init", "-q", filepath.Join("notes", ".cache", "package"))
	fixture.archive("cached")
}

// A file changed after steward's last reading of its worktree, and before the worktree is out of its place, is never
// deleted (#51bjpvt): here a git standing in for the machine's writes an untracked file as soon as the proven archive
// is in its place. The last look finds it, and the worktree goes back with the change and every other file.
func TestAFileChangedRightBeforeItsDeletionStays(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	path := fixture.makeDraft("draft")
	writeFixtureFile(test, filepath.Join(path, "a-first.txt"), "deleted before the changed one is met\n")
	fixture.ageWhole(path, 8*24*time.Hour)
	draft := filepath.Join(path, "notes", "draft.txt")
	fixture.standInGit("*) for place in '" + filepath.Join(fixture.archives, "draft") + "'/2*; do [ -d \"$place\" ] " +
		"&& [ -f '" + draft + "' ] && echo later > '" + draft + "'; done ;;")
	said := fixture.asksToArchive("draft", 1)
	for file, want := range map[string]string{"notes/draft.txt": "later\n",
		"a-first.txt": "deleted before the changed one is met\n"} {
		if contents, readError := os.ReadFile(filepath.Join(path, file)); readError != nil ||
			string(contents) != want {
			test.Errorf("%s holds %q (%v), want %q:\n%s", file, contents, readError, want, said)
		}
	}
	if !strings.Contains(said, "notes/draft.txt changed as its worktree was being taken out") {
		test.Errorf("it doesn't say which file changed:\n%s", said)
	}
	if exists(fixture.markerOf("draft", stewardPartialMarker)) {
		test.Errorf("a worktree put back whole is marked as holding only part of its draft:\n%s", said)
	}
}

// Two submodules whose folders share their last name would have their files in an archive share their names, the second
// written over the first after the first was proven, so a worktree whose copies of both hold work is refused, naming
// both. With work in one alone it is archived.
func TestTwoSubmodulesThatWouldShareAnArchivesNamesAreRefused(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	_, origin := fixture.pinLibraryFrom()
	fixture.git(fixture.repository, "-c", "protocol.file.allow=always", "submodule", "add", "-q", origin,
		"other/library")
	fixture.git(fixture.repository, "commit", "-q", "-m", "pin another library")
	fixture.land()
	fixture.makes("draft", withTypeScriptFlag)
	path := fixture.namedWorktreePath("draft")
	for _, library := range []string{"library", "other/library"} {
		writeFixtureFile(test, filepath.Join(path, library, "scratch.txt"), "work in "+library+"\n")
	}
	fixture.ageWhole(path, 8*24*time.Hour)
	said := fixture.asksToArchive("draft", 2)
	if !strings.Contains(said, "its submodules library and other/library both hold work") {
		test.Errorf("it doesn't name the two submodules:\n%s", said)
	}
	if removeError := os.Remove(filepath.Join(path, "other", "library", "scratch.txt")); removeError != nil {
		test.Fatal(removeError)
	}
	fixture.archive("draft")
	fixture.makes("draft")
	if contents, readError := os.ReadFile(filepath.Join(path, "library", "scratch.txt")); readError != nil ||
		string(contents) != "work in library\n" {
		test.Errorf("the first submodule's work came back as %q (%v)", contents, readError)
	}
}
