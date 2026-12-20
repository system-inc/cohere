//go:build unix

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/system-inc/cohere/internal/typescript_submodule"
	"github.com/system-inc/steward-go/source/report"
	treestamp "github.com/system-inc/steward-go/source/tree"
)

// keptTreeFixture is an integrate job fixture whose jobs keep their tree between jobs in a kept directory of their
// own, kept, named to them in keptSettings, and whose candidate brings a .gitignore and four files the next merge
// leaves (unchanged.txt), changes (changed.txt), removes (removed.txt) and leaves for a test to rewrite in place
// (rewritten.txt), so a test can move the kept tree from one merge to the next.
type keptTreeFixture struct {
	*integrateJobFixture
	kept         string
	keptSettings []string
}

func newKeptTreeFixture(test *testing.T) *keptTreeFixture {
	test.Helper()
	fixture := &keptTreeFixture{integrateJobFixture: newIntegrateJobFixture(test), kept: test.TempDir()}
	fixture.keptSettings = keptSettings(fixture.kept)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	worktree := fixture.worktree("a")
	for path, contents := range map[string]string{
		".gitignore":          "*.log\n.cache/\n*.local.json\n",
		"alpha/unchanged.txt": "unchanged\n",
		"alpha/changed.txt":   "one\n",
		"alpha/removed.txt":   "removed\n",
		"alpha/rewritten.txt": "written by git\n",
	} {
		writeFixtureFile(test, filepath.Join(worktree, path), contents)
	}
	fixture.git(worktree, "add", ".")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("files the next merge moves"))
	return fixture
}

// keptTree is the working files the last job kept, as they stand between jobs.
func (fixture *keptTreeFixture) keptTree() string {
	return filepath.Join(fixture.kept, keptTreeName)
}

// keptJob runs an integrate job on merge keeping its tree, as keptJobEnded does, failing the test unless the job
// integrates.
func (fixture *keptTreeFixture) keptJob(merge string, during func(tree string)) integrateJobRan {
	fixture.test.Helper()
	ran := fixture.keptJobEnded(merge, during)
	if ran.exit != 0 {
		fixture.test.Fatalf("the integrate job of %s exited %d:\n%s", shortCommit(merge), ran.exit, ran.errors)
	}
	return ran
}

// keptJobEnded runs an integrate job on merge keeping its tree, however it ends, with during, when it isn't nil, run
// while the job's tests run, handed the tree they test; and then wipes the job's scratch as Shackler's runner wipes
// every name of the job's home but its caches at each job's end (#w3hhsw3), so only the tree the job kept outlives it.
// It returns once every file the job kept is keptRecentChange old (keptTreeSettled), so the next job's copy can prove
// what this one stamped, as a real job's can, the jobs minutes apart.
func (fixture *keptTreeFixture) keptJobEnded(merge string, during func(tree string)) integrateJobRan {
	fixture.test.Helper()
	ran := integrateJobRan{}
	if during == nil {
		ran = fixture.integrateJob(merge, fixture.keptSettings...)
	} else {
		ran = fixture.integrateJobDuringTests(merge, during)
	}
	if removeError := os.RemoveAll(filepath.Join(fixture.home, "scratch")); removeError != nil {
		fixture.test.Fatal(removeError)
	}
	time.Sleep(time.Until(keptTreeSettled(fixture.test, fixture.keptTree())))
	return ran
}

// keptTreeSettled is when every file and link of the kept tree at tree, outside any `.git`, has a change time at least
// keptRecentChange old, and a tick of a coarse clock beside, so the next job's copy can prove each one the last job
// left (verifyKeptFile): the newest change time there, keptRecentChange and 100 ms on. A job writes and stamps its tree
// as it copies it and runs seconds after, so that time has mostly passed by the time it ends, where a fixed wait of the
// whole bound held one of the package's few parallel slots asleep after every kept job.
func keptTreeSettled(test *testing.T, tree string) time.Time {
	test.Helper()
	newest := time.Time{}
	walkError := filepath.WalkDir(tree, func(path string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		var status unix.Stat_t
		if statError := unix.Lstat(path, &status); statError != nil {
			return statError
		}
		kept := keptStatOf(&status)
		if changed := time.Unix(kept.changedSeconds, kept.changedNanoseconds); changed.After(newest) {
			newest = changed
		}
		return nil
	})
	if walkError != nil {
		test.Fatalf("reading the kept tree's change times: %v", walkError)
	}
	return newest.Add(keptRecentChange + 100*time.Millisecond)
}

// integrateJobDuringTests runs an integrate job on merge keeping its tree, as runJob runs one, and runs during while
// its tests wait (`tests.wait`), handed the tree they test.
func (fixture *keptTreeFixture) integrateJobDuringTests(merge string, during func(tree string)) integrateJobRan {
	fixture.test.Helper()
	fixture.reply("tests.wait", "")
	job := exec.Command(fixture.wrapper, "verify", "--task", fixtureTask, "--message", "a module measured and gated")
	job.Dir = fixture.job
	// Every variable the fixture hands is kept for the tests, as runJob keeps them (withTestsKept).
	job.Env = withTestsKept(slices.Concat(fixture.environment, []string{integrateJobCommitVariable + "=" +
		fixture.git(fixture.repository, "rev-parse", "main")}, fixture.keptSettings,
		fixture.judging(report.RunReasonIntegrate, merge)))
	var output bytes.Buffer
	var errorOutput bytes.Buffer
	job.Stdout, job.Stderr = &output, &errorOutput
	if startError := job.Start(); startError != nil {
		fixture.test.Fatal(startError)
	}
	// The stand-in's tests wait for tests.go once they've started, so they end whatever happens to the test.
	release := func() {
		if writeError := os.WriteFile(filepath.Join(fixture.replies, "tests.go"), nil, 0o644); writeError != nil {
			fixture.test.Error(writeError)
		}
	}
	for deadline := time.Now().Add(2 * time.Minute); ; time.Sleep(20 * time.Millisecond) {
		if _, statError := os.Stat(filepath.Join(fixture.replies, "tests.started")); statError == nil {
			break
		}
		if time.Now().After(deadline) {
			release()
			// Ignored: the job is stopped because the test is ending, and how it ended says nothing more.
			_ = job.Process.Kill()
			// Ignored: as above, it's the job this test killed.
			_ = job.Wait()
			fixture.test.Fatalf("the job's tests never started:\n%s", errorOutput.String())
		}
	}
	during(filepath.Join(fixture.home, integrateJobScratch, "tree"))
	release()
	ran := integrateJobRan{}
	if waitError := job.Wait(); waitError != nil {
		var exited *exec.ExitError
		if !errors.As(waitError, &exited) {
			fixture.test.Fatal(waitError)
		}
		ran.exit = exited.ExitCode()
	}
	for _, reply := range []string{"tests.wait", "tests.started", "tests.go"} {
		if removeError := os.Remove(filepath.Join(fixture.replies, reply)); removeError != nil {
			fixture.test.Fatal(removeError)
		}
	}
	ran.output, ran.errors = output.String(), errorOutput.String()
	return ran
}

// nextMerge commits the candidate's next change, changed.txt changed, removed.txt removed and added.txt added, makes
// its merge onto main, puts it in the history, and returns it.
func (fixture *keptTreeFixture) nextMerge() string {
	fixture.test.Helper()
	worktree := fixture.worktree("a")
	writeFixtureFile(fixture.test, filepath.Join(worktree, "alpha", "changed.txt"), "two\n")
	writeFixtureFile(fixture.test, filepath.Join(worktree, "alpha", "added.txt"), "added\n")
	fixture.git(worktree, "rm", "-q", filepath.Join("alpha", "removed.txt"))
	fixture.git(worktree, "add", ".")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("the next merge's change"))
	merge := fixture.mergedOntoMain()
	fixture.historyHolds(merge)
	return merge
}

// laterMerge commits the candidate's change after nextMerge's, later.txt added, makes its merge onto main, puts it in
// the history, and returns it.
func (fixture *keptTreeFixture) laterMerge() string {
	fixture.test.Helper()
	worktree := fixture.worktree("a")
	writeFixtureFile(fixture.test, filepath.Join(worktree, "alpha", "later.txt"), "later\n")
	fixture.git(worktree, "add", ".")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("the change after the next merge's"))
	merge := fixture.mergedOntoMain()
	fixture.historyHolds(merge)
	return merge
}

// checkTreeIsCommit checks that tree holds exactly commit's tree in repository, byte for byte: every file with its
// bytes and its executable bit, every link with its target and every directory, and nothing else, its own .git aside
// and a gitlink's checkout left to its own check.
func checkTreeIsCommit(test *testing.T, environment []string, tree string, repository string, commit string) {
	test.Helper()
	git := func(arguments ...string) []byte {
		test.Helper()
		command := exec.Command("git", arguments...)
		command.Dir, command.Env = repository, environment
		output, gitError := command.Output()
		if gitError != nil {
			test.Fatalf("git %v in %s: %v", arguments, repository, gitError)
		}
		return output
	}
	type entry struct{ mode, kind, id string }
	want := map[string]entry{}
	for _, line := range strings.Split(string(git("ls-tree", "-r", "-t", "-z", "--full-tree", commit)), "\x00") {
		header, path, found := strings.Cut(line, "\t")
		if fields := strings.Fields(header); found && len(fields) == 3 {
			want[path] = entry{mode: fields[0], kind: fields[1], id: fields[2]}
		}
	}
	seen := map[string]bool{}
	walkError := filepath.WalkDir(tree, func(place string, found fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		relative, relativeError := filepath.Rel(tree, place)
		if relativeError != nil || relative == "." {
			return relativeError
		}
		path := filepath.ToSlash(relative)
		if path == ".git" {
			return skipped(found)
		}
		wanted, tracked := want[path]
		seen[path] = true
		information, informationError := found.Info()
		switch {
		case informationError != nil:
			return informationError
		case !tracked:
			test.Errorf("%s holds %s, which %s doesn't", tree, path, shortCommit(commit))
			return skipped(found)
		case wanted.mode == "160000":
			return skipped(found)
		case wanted.kind == "tree":
			if !found.IsDir() {
				test.Errorf("%s's %s is no directory, as %s's is", tree, path, shortCommit(commit))
			}
		case wanted.mode == "120000":
			target, linkError := os.Readlink(place)
			if linkError != nil || target != string(git("cat-file", "blob", wanted.id)) {
				test.Errorf("%s's link %s names %q (%v), not %s's", tree, path, target, linkError, shortCommit(commit))
			}
		default:
			contents, readError := os.ReadFile(place)
			if readError != nil || !bytes.Equal(contents, git("cat-file", "blob", wanted.id)) {
				test.Errorf("%s's %s holds %q (%v), not %s's bytes", tree, path, contents, readError,
					shortCommit(commit))
			}
			if executable := information.Mode().Perm()&0o111 != 0; executable != (wanted.mode == "100755") {
				test.Errorf("%s's %s has mode %v, and %s's is %s", tree, path, information.Mode(),
					shortCommit(commit), wanted.mode)
			}
		}
		return nil
	})
	if walkError != nil {
		test.Fatalf("walking %s: %v", tree, walkError)
	}
	for path := range want {
		if !seen[path] {
			test.Errorf("%s lacks %s, which %s holds", tree, path, shortCommit(commit))
		}
	}
}

// skipped is what a walk returns to pass over entry: its whole tree when it is a directory, else nothing more.
func skipped(entry fs.DirEntry) error {
	if entry.IsDir() {
		return fs.SkipDir
	}
	return nil
}

// fileStatus is what a stat of a file says of whether anything wrote or stamped it since: its inode, which a checkout
// writing it anew changes, its modification time, and its change time, which every write and every stamp moves and
// no process sets.
type fileStatus struct {
	inode    uint64
	modified unix.Timespec
	changed  unix.Timespec
}

func statusOf(test *testing.T, path string) fileStatus {
	test.Helper()
	var status unix.Stat_t
	if statError := unix.Stat(path, &status); statError != nil {
		test.Fatalf("stat %s: %v", path, statError)
	}
	return fileStatus{inode: uint64(status.Ino), modified: status.Mtim, changed: status.Ctim}
}

// The integrate job keeps the working files it copied between jobs, and no .git (#qwm3wc2), and the next job moves them
// onto its own merge: the tree it judges is the merge's byte for byte, a tracked file a test rewrote in place, its
// time put back, written again from its blob, and every untracked leftover gone, an ignored one, a directory, a
// repository a test made and a TypeScript the merge pins none of among them; a file the merge changed carries its new
// blob's stamp; and a file it didn't change is never written or stamped again, its inode, its time and its change time
// all the first job's, which is what spares a warm copy its checkout and its stamp.
func TestAKeptTreeMovesOntoTheNextMerge(test *testing.T) {
	test.Parallel()
	fixture := newKeptTreeFixture(test)
	first := fixture.merged()
	// Rewritten in place while the tests run, bytes of the same size, its time put back, so only its change time says
	// it moved, which the job's own walk after its tests can't see. And all in one second: its time set to the one it
	// has, then a test's git refreshing the index, as a git status does, then the rewrite, so the stat the index holds,
	// in whole seconds, is the rewritten file's too, and only a hash tells them apart.
	ran := fixture.keptJob(first, func(copied string) {
		rewritten := filepath.Join(copied, "alpha", "rewritten.txt")
		stamped := statusOf(test, rewritten)
		time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second + 50*time.Millisecond)))
		if changeError := unix.UtimesNano(rewritten, []unix.Timespec{stamped.modified,
			stamped.modified}); changeError != nil {
			test.Fatal(changeError)
		}
		fixture.git(copied, "update-index", "-q", "--refresh")
		writeFixtureFile(test, rewritten, "written by tst\n")
		if changeError := unix.UtimesNano(rewritten, []unix.Timespec{stamped.modified,
			stamped.modified}); changeError != nil {
			test.Fatal(changeError)
		}
	})
	if !strings.Contains(ran.errors, integrateJobAccount+"copy afresh: no tree was kept at ") ||
		!strings.Contains(ran.errors, integrateJobAccount+"kept copy "+shortCommit(first)+"'s files at ") {
		test.Fatalf("the first job didn't copy its tree afresh and keep it:\n%s", ran.errors)
	}
	tree := fixture.keptTree()
	if _, statError := os.Lstat(filepath.Join(fixture.home, integrateJobScratch, "tree")); !errors.Is(statError,
		fs.ErrNotExist) {
		test.Fatalf("the first job's tree is still in its scratch after the wipe: %v", statError)
	}
	if _, statError := os.Lstat(filepath.Join(tree, ".git")); !errors.Is(statError, fs.ErrNotExist) {
		test.Fatalf("the first job kept its tree's .git: %v", statError)
	}
	// Ignored ones among them, as the tree's .gitignore reads: a script in .cache and a config beside the tracked
	// files, which a clean without -x would leave (Loom's condition 3 on #qwm3wc2).
	leftovers := []string{"leftover.txt", "alpha/scratch.log", "alpha/made/deep.txt", "TypeScript/leftover.txt",
		".cache/run.sh", "alpha/settings.local.json"}
	for _, path := range leftovers {
		writeFixtureFile(test, filepath.Join(tree, path), "left by the last job\n")
	}
	fixture.git(tree, "init", "-q", filepath.Join(tree, "alpha", "made"))
	leftovers = append(leftovers, "alpha/made/.git")
	unchanged := statusOf(test, filepath.Join(tree, "alpha", "unchanged.txt"))
	next := fixture.nextMerge()
	ran = fixture.keptJob(next, nil)
	if want := "updated from the last job's copy"; !strings.Contains(ran.errors, want) {
		test.Fatalf("the second job didn't move the kept files, %q unsaid:\n%s", want, ran.errors)
	}
	if want := integrateJobAccount + "copy unchanged before the tests"; !strings.Contains(ran.errors, want) {
		test.Errorf("the second job's tests didn't find the moved tree on its stamp, %q unsaid:\n%s", want,
			ran.errors)
	}
	checkTreeIsCommit(test, fixture.environment, tree, fixture.repository, next)
	for _, path := range leftovers {
		if _, statError := os.Lstat(filepath.Join(tree, path)); !errors.Is(statError, fs.ErrNotExist) {
			test.Errorf("the last job's %s is still in the moved tree: %v", path, statError)
		}
	}
	if after := statusOf(test, filepath.Join(tree, "alpha", "unchanged.txt")); after != unchanged {
		test.Errorf("unchanged.txt, which the merge didn't change, was written or stamped again: %+v, then %+v",
			unchanged, after)
	}
	blob := fixture.git(fixture.repository, "rev-parse", next+":alpha/changed.txt")
	want, timeError := treestamp.ObjectTime(blob)
	if timeError != nil {
		test.Fatal(timeError)
	}
	if information, statError := os.Stat(filepath.Join(tree, "alpha", "changed.txt")); statError != nil ||
		!information.ModTime().Equal(want) {
		test.Errorf("changed.txt doesn't carry its new blob's stamp %v: %v", want, statError)
	}
}

// A kept tree the last job dirtied, each way here at a file the next merge leaves as it was, so only the copy's proof
// of its bytes decides whether it is written: the files still move, and the tree the job judges is the merge's. A byte
// changed with its stat put back (TestAKeptTreeMovesOntoTheNextMerge's rewritten.txt), untracked and ignored files
// (its leftovers), a planted .git and hooks (TestAKeptTreesPlantedGitIsNeverRead), and a stray file in TypeScript and
// TypeScript off its pin (TestAKeptTreesTypeScriptMovesOnlyWithItsPin) are proven beside it.
func TestADirtiedKeptTreeMovesOntoTheNextMerge(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name  string
		dirty func(test *testing.T, path string)
	}{
		{"its executable bit flipped", func(test *testing.T, path string) {
			if changeError := os.Chmod(path, 0o755); changeError != nil {
				test.Fatal(changeError)
			}
		}},
		{"swapped for a directory", func(test *testing.T, path string) {
			if removeError := os.Remove(path); removeError != nil {
				test.Fatal(removeError)
			}
			writeFixtureFile(test, filepath.Join(path, "inside.txt"), "unchanged\n")
		}},
		{"swapped for a fifo", func(test *testing.T, path string) {
			if swapError := errors.Join(os.Remove(path), unix.Mkfifo(path, 0o644)); swapError != nil {
				test.Fatal(swapError)
			}
		}},
		{"made unreadable", func(test *testing.T, path string) {
			if os.Geteuid() == 0 {
				test.Skip("root reads a file whatever its mode, so none can be made unreadable")
			}
			if changeError := os.Chmod(path, 0o000); changeError != nil {
				test.Fatal(changeError)
			}
		}},
		{"removed", func(test *testing.T, path string) {
			if removeError := os.Remove(path); removeError != nil {
				test.Fatal(removeError)
			}
		}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newKeptTreeFixture(test)
			fixture.keptJob(fixture.merged(), nil)
			row.dirty(test, filepath.Join(fixture.keptTree(), "alpha", "unchanged.txt"))
			next := fixture.nextMerge()
			ran := fixture.keptJob(next, nil)
			if want := "updated from the last job's copy"; !strings.Contains(ran.errors, want) {
				test.Errorf("the job didn't move the kept files, %q unsaid:\n%s", want, ran.errors)
			}
			checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, next)
		})
	}
}

// A symbolic link standing in the kept files where the merge has a file or a directory, which only something the last
// job ran could have put there, has the copy doubt the kept files and copy the tree afresh, saying so (Loom's condition
// 4 on #qwm3wc2), never following the link: what it points to outside the tree is left as it was, and the tree the
// job judges is the merge's.
func TestAKeptTreesLinkWhereAFileStoodIsCopiedAfresh(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name string
		path string
	}{
		{"a file", "alpha/unchanged.txt"},
		{"a directory", "alpha"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newKeptTreeFixture(test)
			fixture.keptJob(fixture.merged(), nil)
			outside := filepath.Join(test.TempDir(), "outside")
			kept := filepath.Join(fixture.keptTree(), filepath.FromSlash(row.path))
			if renameError := os.Rename(kept, outside); renameError != nil {
				test.Fatal(renameError)
			}
			if linkError := os.Symlink(outside, kept); linkError != nil {
				test.Fatal(linkError)
			}
			before := listingOf(test, outside)
			next := fixture.nextMerge()
			ran := fixture.keptJob(next, nil)
			want := integrateJobAccount + "copy afresh: 1 symbolic link(s) stand where the merge tracks no link: " +
				row.path + " where the merge has a "
			if !strings.Contains(ran.errors, want) {
				test.Errorf("the job didn't copy its tree afresh saying %q:\n%s", want, ran.errors)
			}
			if after := listingOf(test, outside); after != before {
				test.Errorf("what the link pointed to outside the tree changed:\n%s\nthen\n%s", before, after)
			}
			checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, next)
		})
	}
}

// Kept files a directory of which its owner can't write still move onto the next merge, the tree the job judges the
// merge's, and every directory of it its owner's to write again after, as a fresh copy's are: with no walk of its own,
// the move gives each directory its rename writes in its write back (moveEntries), the proof each tracked directory it
// reads (openKeptDirectory), and the checkout and the clean the whole tree when either fails (settleWorkingFiles).
// Held whole, as a job killed while its tests held its tree leaves it where it was copied (holdTreeStill), the renames
// write in held directories, the checkout in held alpha and the clean in a held ignored one; one tracked directory
// held alone, which nothing writes in, is given back only by the proof.
func TestAKeptTreeWithReadOnlyDirectoriesMovesOntoTheNextMerge(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name string
		hold func(fixture *keptTreeFixture)
	}{
		{"held whole where it was copied", func(fixture *keptTreeFixture) {
			tree := filepath.Join(fixture.home, integrateJobScratch, "tree")
			if moveError := errors.Join(os.MkdirAll(filepath.Dir(tree), 0o755), os.Rename(fixture.keptTree(),
				tree)); moveError != nil {
				test.Fatal(moveError)
			}
			writeFixtureFile(test, filepath.Join(tree, ".cache", "module", "go.mod"), "module left\n")
			// Never released, as the killed job never released it.
			if _, holdError := holdTreeStill(tree); holdError != nil {
				test.Fatal(holdError)
			}
		}},
		{"one tracked directory held", func(fixture *keptTreeFixture) {
			if changeError := os.Chmod(filepath.Join(fixture.keptTree(), "beta", "deep"), 0o555); changeError != nil {
				test.Fatal(changeError)
			}
		}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newKeptTreeFixture(test)
			worktree := fixture.worktree("a")
			writeFixtureFile(test, filepath.Join(worktree, "beta", "deep", "kept.txt"), "kept\n")
			fixture.git(worktree, "add", ".")
			fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("a directory no merge after writes in"))
			fixture.keptJob(fixture.merged(), nil)
			// So whatever the job left read-only never leaves the test's own directories unremovable.
			test.Cleanup(func() {
				for _, root := range []string{fixture.home, fixture.kept} {
					if giveBackError := giveTreeBack(root); giveBackError != nil {
						test.Error(giveBackError)
					}
				}
			})
			row.hold(fixture)
			next := fixture.nextMerge()
			ran := fixture.keptJob(next, nil)
			if want := "updated from the last job's copy"; !strings.Contains(ran.errors, want) {
				test.Errorf("the job didn't move the kept files, %q unsaid:\n%s", want, ran.errors)
			}
			checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, next)
			walkError := filepath.WalkDir(fixture.keptTree(), func(place string, entry fs.DirEntry,
				pathError error) error {
				if pathError != nil || !entry.IsDir() {
					return pathError
				}
				information, informationError := entry.Info()
				if informationError == nil && information.Mode().Perm()&0o200 == 0 {
					test.Errorf("%s is still read-only after the move, %v", place, information.Mode())
				}
				return informationError
			})
			if walkError != nil {
				test.Fatal(walkError)
			}
		})
	}
}

// A merge that renames a file by case alone, alpha/list.ts to alpha/List.ts as #865 renamed 35 (J-msrp4e9, #22amc0v):
// on a disk that folds case the kept list.ts stands at List.ts, so the checkout writes nothing and the name stays
// list.ts, and the copy doubts the kept files and copies the tree afresh, naming the tracked path; on a disk that tells
// case apart the kept list.ts is untracked, the clean removes it and the checkout writes List.ts, so the kept files
// move. Either way the tree the job judges is the merge's, every name as the merge spells it.
func TestAKeptTreeMovesOntoAMergeThatRenamesByCaseAlone(test *testing.T) {
	test.Parallel()
	fixture := newKeptTreeFixture(test)
	worktree := fixture.worktree("a")
	writeFixtureFile(test, filepath.Join(worktree, "alpha", "list.ts"), "export const list = []\n")
	fixture.git(worktree, "add", ".")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("a file the next merge renames by case"))
	fixture.keptJob(fixture.merged(), nil)
	fixture.git(worktree, "mv", filepath.Join("alpha", "list.ts"), filepath.Join("alpha", "List.ts"))
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("the rename by case alone"))
	next := fixture.mergedOntoMain()
	fixture.historyHolds(next)
	ran := fixture.keptJob(next, nil)
	probe := filepath.Join(test.TempDir(), "folded")
	writeFixtureFile(test, probe, "")
	_, foldedError := os.Lstat(filepath.Join(filepath.Dir(probe), "FOLDED"))
	want := "updated from the last job's copy"
	if foldedError == nil {
		want = integrateJobAccount + "copy afresh: 1 path(s) of it are untracked or unchecked after its move: " +
			"untracked alpha/list.ts, the merge's alpha/List.ts by case alone"
	}
	if !strings.Contains(ran.errors, want) {
		test.Errorf("the job didn't say %q:\n%s", want, ran.errors)
	}
	checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, next)
}

// listingOf is every path under root with its bytes, one a line, so two readings compare whole.
func listingOf(test *testing.T, root string) string {
	test.Helper()
	var listing strings.Builder
	walkError := filepath.WalkDir(root, func(place string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || entry.IsDir() {
			return pathError
		}
		contents, readError := os.ReadFile(place)
		listing.WriteString(place + " " + string(contents) + "\n")
		return readError
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return listing.String()
}

// keptGitPlanted makes the kept working files a repository's checkout with a .git of their own, as a test of the last
// job could have, borrowing the fixture's objects so that a git run in it reads every object the merge has, and
// returns its .git.
func (fixture *keptTreeFixture) keptGitPlanted() string {
	fixture.test.Helper()
	fixture.git(fixture.keptTree(), "init", "-q", fixture.keptTree())
	dotGit := filepath.Join(fixture.keptTree(), ".git")
	writeFixtureFile(fixture.test, filepath.Join(dotGit, "objects", "info", "alternates"),
		filepath.Join(fixture.repository, ".git", "objects")+"\n")
	return dotGit
}

// keptGitPlant is one thing the last job's tests could plant in the kept files' .git, dotGit: a marker its run would
// write, and the merges the job before judged and the next one judges.
type keptGitPlant func(fixture *keptTreeFixture, dotGit string, marker string, first string, next string)

// What the last job could plant in the kept files' git is never read, since nothing of git's is kept and the kept
// files get a fresh .git from the job's own mirrors (the Go Square's must on #qwm3wc2): a core.fsmonitor and a hook
// that would each write a marker never run, and a refs/replace entry pointing the merge elsewhere is gone, the tree
// the tests judge the merge's and no replace ref in their git. The files still move, and the tree is the merge's.
func TestAKeptTreesPlantedGitIsNeverRead(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name  string
		plant keptGitPlant
	}{
		{"a core.fsmonitor", func(fixture *keptTreeFixture, _ string, marker string, _ string, _ string) {
			monitor := filepath.Join(fixture.test.TempDir(), "monitor")
			writeFixtureFile(fixture.test, monitor, "#!/bin/sh\n: > "+shellQuoted(marker)+"\n")
			if changeError := os.Chmod(monitor, 0o755); changeError != nil {
				fixture.test.Fatal(changeError)
			}
			fixture.git(fixture.keptTree(), "config", "core.fsmonitor", monitor)
		}},
		{"a hook", func(fixture *keptTreeFixture, dotGit string, marker string, _ string, _ string) {
			for _, hook := range []string{"post-checkout", "post-index-change", "reference-transaction"} {
				path := filepath.Join(dotGit, "hooks", hook)
				writeFixtureFile(fixture.test, path, "#!/bin/sh\n: > "+shellQuoted(marker)+"\n")
				if changeError := os.Chmod(path, 0o755); changeError != nil {
					fixture.test.Fatal(changeError)
				}
			}
		}},
		{"a refs/replace entry", func(fixture *keptTreeFixture, dotGit string, _ string, first string, next string) {
			writeFixtureFile(fixture.test, filepath.Join(dotGit, "refs", "replace", next), first+"\n")
		}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newKeptTreeFixture(test)
			first := fixture.merged()
			fixture.keptJob(first, nil)
			next := fixture.nextMerge()
			marker := filepath.Join(test.TempDir(), "ran")
			row.plant(fixture, fixture.keptGitPlanted(), marker, first, next)
			replaced, judged := "", ""
			ran := fixture.keptJob(next, func(copied string) {
				replaced = fixture.git(copied, "for-each-ref", "refs/replace")
				judged = fixture.git(copied, "rev-parse", "HEAD^{tree}")
			})
			if want := "updated from the last job's copy"; !strings.Contains(ran.errors, want) {
				test.Errorf("the second job didn't move the kept files, %q unsaid:\n%s", want, ran.errors)
			}
			if _, statError := os.Lstat(marker); !errors.Is(statError, fs.ErrNotExist) {
				test.Errorf("what the last job planted in the kept .git ran: %v", statError)
			}
			if tree := fixture.git(fixture.repository, "rev-parse", next+"^{tree}"); replaced != "" ||
				judged != tree {
				test.Errorf("the tests' git holds replace refs %q and judges the tree %s, not the merge's %s",
					replaced, judged, tree)
			}
			checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, next)
		})
	}
}

// A `.git` the last job planted inside a tracked directory, alpha/.git, never reaches the next job (#4ve2x0b): git's
// own walk passes over every entry named `.git` at any depth, so neither the clean nor the listing after it would see
// it, and any git a test started under alpha would read it as its repository. Planted as a file naming a repository
// outside, and as a repository whose core.fsmonitor writes a marker and one of whose directories its owner can't
// write, it is removed before the checkout, and the account names it: a git the tests start in alpha finds the merge's
// tree as its top and runs nothing planted, the files still move, and the tree the job judges is the merge's.
func TestAKeptTreesNestedGitIsRemoved(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name  string
		plant func(fixture *keptTreeFixture, alpha string, marker string)
	}{
		{"a file", func(fixture *keptTreeFixture, alpha string, _ string) {
			outside := filepath.Join(fixture.test.TempDir(), "outside.git")
			fixture.git(filepath.Dir(outside), "init", "-q", "--bare", outside)
			writeFixtureFile(fixture.test, filepath.Join(alpha, ".git"), "gitdir: "+outside+"\n")
		}},
		{"a directory", func(fixture *keptTreeFixture, alpha string, marker string) {
			monitor := filepath.Join(fixture.test.TempDir(), "monitor")
			writeFixtureFile(fixture.test, monitor, "#!/bin/sh\n: > "+shellQuoted(marker)+"\n")
			if changeError := os.Chmod(monitor, 0o755); changeError != nil {
				fixture.test.Fatal(changeError)
			}
			fixture.git(alpha, "init", "-q", alpha)
			fixture.git(alpha, "config", "core.fsmonitor", monitor)
			if changeError := os.Chmod(filepath.Join(alpha, ".git", "objects"), 0o555); changeError != nil {
				fixture.test.Fatal(changeError)
			}
		}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newKeptTreeFixture(test)
			fixture.keptJob(fixture.merged(), nil)
			// So a planted .git the job left read-only never leaves the test's own directories unremovable.
			test.Cleanup(func() { giveEveryDirectoryBack(test, fixture.home, fixture.kept) })
			marker := filepath.Join(test.TempDir(), "ran")
			row.plant(fixture, filepath.Join(fixture.keptTree(), "alpha"), marker)
			next := fixture.nextMerge()
			top, topError := "", error(nil)
			ran := fixture.keptJob(next, func(copied string) {
				// Run by hand, not through fixture.git, whose failure would end the test while the job waits.
				for _, arguments := range [][]string{{"status", "--porcelain"}, {"rev-parse", "--show-toplevel"}} {
					command := exec.Command("git", arguments...)
					command.Dir, command.Env = filepath.Join(copied, "alpha"), fixture.environment
					output, gitError := command.Output()
					top, topError = strings.TrimSpace(string(output)), errors.Join(topError, gitError)
				}
				if resolved, resolveError := filepath.EvalSymlinks(copied); resolveError == nil && top != resolved {
					topError = errors.Join(topError, fmt.Errorf("its top is %q, not the tree's %s", top, resolved))
				}
			})
			if topError != nil {
				test.Errorf("a git started in the moved tree's alpha doesn't read the merge's tree: %v", topError)
			}
			if _, statError := os.Lstat(marker); !errors.Is(statError, fs.ErrNotExist) {
				test.Errorf("the planted core.fsmonitor ran: %v", statError)
			}
			if want := "updated from the last job's copy, 1 planted .git removed: alpha/.git"; !strings.Contains(
				ran.errors, want) {
				test.Errorf("the job didn't move the kept files saying %q:\n%s", want, ran.errors)
			}
			if _, statError := os.Lstat(filepath.Join(fixture.keptTree(), "alpha", ".git")); !errors.Is(statError,
				fs.ErrNotExist) {
				test.Errorf("the planted alpha/.git is still in the tree: %v", statError)
			}
			checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, next)
		})
	}
}

// giveEveryDirectoryBack gives every directory beneath each of roots its owner's read, write and search, a `.git`'s
// among them, which giveTreeBack passes over, so a test's own directories stay removable whatever it left read-only.
// A root that's gone has nothing to give back.
func giveEveryDirectoryBack(test *testing.T, roots ...string) {
	test.Helper()
	for _, root := range roots {
		walkError := filepath.WalkDir(root, func(place string, entry fs.DirEntry, pathError error) error {
			if pathError != nil || !entry.IsDir() {
				return pathError
			}
			return os.Chmod(place, 0o755)
		})
		if walkError != nil && !errors.Is(walkError, fs.ErrNotExist) {
			test.Error(walkError)
		}
	}
}

// A shape the last job's tests left in the tree they tested, which neither git's checkout nor its clean takes away and
// the walk before the tests would refuse, is gone two jobs on (#1jdfv90): the job that found it is refused and keeps
// its tree all the same, the next job's move removes the shape or doubts the kept files and copies the tree afresh, so
// that job integrates, and the job after it moves what that one kept with nothing to remove or doubt. Planted as a test
// could, giving alpha its owner's write back under the hold (holdTreeStill): a `.git` in a tracked directory, which
// git's own walk passes over, and a tracked file renamed by case alone, which a disk that folds case finds at the
// merge's name, so the checkout writes nothing and the name on disk stays the test's.
func TestAKeptTreesRefusedShapeIsGoneTwoJobsOn(test *testing.T) {
	test.Parallel()
	probe := filepath.Join(test.TempDir(), "folded")
	writeFixtureFile(test, probe, "")
	_, foldedError := os.Lstat(filepath.Join(filepath.Dir(probe), "FOLDED"))
	renamedSaid := "updated from the last job's copy"
	if foldedError == nil {
		renamedSaid = integrateJobAccount + "copy afresh: 1 path(s) of it are untracked or unchecked after its " +
			"move: untracked alpha/Unchanged.txt, the merge's alpha/unchanged.txt by case alone"
	}
	for _, row := range []struct {
		name  string
		plant func(alpha string) error
		off   string
		moved string
	}{
		{"a .git in a tracked directory", func(alpha string) error {
			dotGit := filepath.Join(alpha, ".git")
			return errors.Join(os.MkdirAll(filepath.Join(dotGit, "hooks"), 0o755),
				os.WriteFile(filepath.Join(dotGit, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644),
				os.WriteFile(filepath.Join(dotGit, "config"), []byte("[core]\n\trepositoryformatversion = 0\n"),
					0o644))
		}, "untracked alpha/.git/", "updated from the last job's copy, 1 planted .git removed: alpha/.git"},
		{"a tracked file renamed by case alone", func(alpha string) error {
			return os.Rename(filepath.Join(alpha, "unchanged.txt"), filepath.Join(alpha, "Unchanged.txt"))
		}, "untracked alpha/Unchanged.txt", renamedSaid},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newKeptTreeFixture(test)
			// So whatever the job left read-only never leaves the test's own directories unremovable.
			test.Cleanup(func() { giveEveryDirectoryBack(test, fixture.home, fixture.kept) })
			first := fixture.merged()
			// Errors, not fatal, since a test ended here would leave the job waiting on its tests.
			ran := fixture.keptJobEnded(first, func(copied string) {
				alpha := filepath.Join(copied, "alpha")
				information, statError := os.Lstat(alpha)
				if statError != nil {
					test.Error(statError)
					return
				}
				if plantError := errors.Join(os.Chmod(alpha, 0o755), row.plant(alpha), os.Chmod(alpha,
					information.Mode().Perm())); plantError != nil {
					test.Errorf("planting %s under the hold: %v", row.name, plantError)
				}
			})
			if want := integrateJobAccount + "copy after the tests " + row.off; ran.exit == 0 ||
				!strings.Contains(ran.errors, want) {
				test.Fatalf("the first job exited %d, not refused saying %q:\n%s", ran.exit, want, ran.errors)
			}
			next := fixture.nextMerge()
			ran = fixture.keptJobEnded(next, nil)
			if ran.exit != 0 || !strings.Contains(ran.errors, row.moved) {
				test.Errorf("the second job exited %d, not integrating with %q said:\n%s", ran.exit, row.moved,
					ran.errors)
			}
			checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, next)
			later := fixture.laterMerge()
			ran = fixture.keptJobEnded(later, nil)
			if want := "updated from the last job's copy"; ran.exit != 0 || !strings.Contains(ran.errors, want) ||
				strings.Contains(ran.errors, "planted .git removed") || strings.Contains(ran.errors, "copy afresh") {
				test.Errorf("the third job exited %d, not moving the kept files with %q said and nothing removed "+
					"or doubted:\n%s", ran.exit, want, ran.errors)
			}
			checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, later)
		})
	}
}

// Kept files the next copy can't move are copied afresh, the account saying why, and the tree the job judges is the
// merge's all the same: here what is kept is a file, not a directory of them.
func TestACorruptKeptTreeIsCopiedAfresh(test *testing.T) {
	test.Parallel()
	fixture := newKeptTreeFixture(test)
	fixture.keptJob(fixture.merged(), nil)
	if removeError := os.RemoveAll(fixture.keptTree()); removeError != nil {
		test.Fatal(removeError)
	}
	writeFixtureFile(test, fixture.keptTree(), "no tree\n")
	next := fixture.nextMerge()
	ran := fixture.keptJob(next, nil)
	if want := "couldn't be moved into their fresh checkout"; !strings.Contains(ran.errors,
		integrateJobAccount+"copy afresh: ") || !strings.Contains(ran.errors, want) {
		test.Errorf("the job didn't copy its tree afresh saying %q:\n%s", want, ran.errors)
	}
	checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, next)
}

// A kept index whose objects aren't named by sha1, or whose lock is already taken, can't be written: the settle stops
// at the part that failed, its listing or its index, before its checkout and its clean, the doubt saying why, and
// leaves another git's lock where it stood. The git is recorded, so the test starts none, and it refuses the checkout
// and the clean a settle that carried on would ask for.
func TestAKeptTreeWhoseIndexCantBeWrittenIsCopiedAfresh(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name   string
		format string
		doubt  string
		parts  []string
	}{
		{"its objects named by sha256", "sha256", `its index failed: its objects are named by "sha256", and the copy ` +
			"writes an index only for sha1", []string{"listing"}},
		{"its lock taken", "sha1", "its index failed: open %s.lock: file exists", []string{"listing", "hash", "index"}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			place := test.TempDir()
			index := filepath.Join(place, "index")
			writeFixtureFile(test, index+".lock", "another git's lock\n")
			writeFixtureFile(test, filepath.Join(place, "a.txt"), "a\n")
			checkout := keptCheckout{label: "", repository: "/job/cohere.git", aside: "/job/scratch/kept-copy",
				place: place, commit: "0123456789abcdef", passed: []string{"TypeScript"}}
			id := gitBlobHash([]byte("a\n"))
			answers := map[string]gitAnswer{
				gitCallKey(place, "rev-parse", "--show-object-format"): {output: row.format},
			}
			if row.format == "sha1" {
				answers[gitCallKey(place, "ls-tree", "-r", "-t", "-z", "--full-tree", checkout.commit)] = gitAnswer{
					output: fmt.Sprintf("100644 blob %x\ta.txt\x00", id)}
				answers[gitCallKey(place, "rev-parse", "--git-path", "index")] = gitAnswer{output: index}
			}
			times := copyTimes{}
			_, doubt := settleWorkingFiles(recordedGit(test, answers), &times, checkout, time.Now, giveTreeBack)
			if want := strings.ReplaceAll(row.doubt, "%s", index); doubt != want {
				test.Errorf("the settle doubted %q, not %q", doubt, want)
			}
			parts := []string{}
			for _, part := range times.parts {
				name, _, _ := strings.Cut(part, " ")
				parts = append(parts, name)
			}
			if !slices.Equal(parts, row.parts) {
				test.Errorf("the settle ran %q, not %q", parts, row.parts)
			}
			if contents, readError := os.ReadFile(index + ".lock"); readError != nil ||
				string(contents) != "another git's lock\n" {
				test.Errorf("the lock another git took holds %q (%v)", contents, readError)
			}
			if _, statError := os.Lstat(index); statError == nil {
				test.Error("an index was written past another git's lock")
			}
		})
	}
}

// A checkout that fails and whose place can't then be given back is a doubt naming both, and is never run a second
// time, nor is the clean after it: the retry runs only once the give-back has run whole. The git is recorded, so the
// test starts none, and the give-back is the test's, failing as a walk that can't read a directory would.
func TestAKeptSettleWhoseGiveBackFailsIsCopiedAfresh(test *testing.T) {
	test.Parallel()
	place := test.TempDir()
	writeFixtureFile(test, filepath.Join(place, "a.txt"), "a\n")
	checkout := keptCheckout{label: "", repository: "/job/cohere.git", aside: "/job/scratch/kept-copy", place: place,
		commit: "0123456789abcdef", passed: []string{"TypeScript"}}
	checkoutArguments := []string{"checkout", "--quiet", "--detach", "--force", checkout.commit}
	reader := recordedGit(test, map[string]gitAnswer{
		gitCallKey(place, "rev-parse", "--show-object-format"): {output: "sha1"},
		gitCallKey(place, "ls-tree", "-r", "-t", "-z", "--full-tree", checkout.commit): {
			output: fmt.Sprintf("100644 blob %x\ta.txt\x00", gitBlobHash([]byte("a\n")))},
		gitCallKey(place, "rev-parse", "--git-path", "index"): {output: filepath.Join(place, "index")},
		gitCallKey(place, checkoutArguments...):               {output: "error: unable to unlink old 'a.txt'", exit: 1},
	})
	checkouts := 0
	counted := func(directory string, arguments ...string) (string, error) {
		if slices.Equal(arguments, checkoutArguments) {
			checkouts++
		}
		return reader(directory, arguments...)
	}
	given := []string{}
	_, doubt := settleWorkingFiles(counted, &copyTimes{}, checkout, keptIndexLater, func(tree string) error {
		given = append(given, tree)
		return errors.New("a directory beneath it can't be read")
	})
	if want := "its checkout failed: git " + strings.Join(checkoutArguments, " ") + ": exit status 1: error: unable " +
		"to unlink old 'a.txt', and giving it back: a directory beneath it can't be read"; doubt != want {
		test.Errorf("the settle doubted %q, not %q", doubt, want)
	}
	if checkouts != 1 || !slices.Equal(given, []string{place}) {
		test.Errorf("the settle ran the checkout %d time(s) and gave back %q, not once and %s", checkouts, given, place)
	}
}

// A path in the kept files the clean can't remove even once the whole place is given back has the clean fail twice,
// so the copy doubts the kept files and copies the tree afresh, saying why (Loom's condition 4 on #qwm3wc2): what it
// can't remove it moves out of the copy's way whole, for the runner's wipe, said in words, and the tree the job judges
// is the merge's, the path nowhere in it. The path is an ignored directory its owner may read and write but not
// search, so no file in it can be read or removed, and giveTreeBack, which gives back only write, leaves it so: a mode
// any owner may set, so the test runs on Linux as on the Mac, where a Mac's own immutable flag would not.
func TestAKeptTreesUnremovablePathIsCopiedAfresh(test *testing.T) {
	test.Parallel()
	if os.Geteuid() == 0 {
		test.Skip("root searches a directory whatever its mode, so none can be made unremovable")
	}
	fixture := newKeptTreeFixture(test)
	fixture.keptJob(fixture.merged(), nil)
	held := filepath.Join(fixture.keptTree(), ".cache", "held")
	writeFixtureFile(test, filepath.Join(held, "stuck"), "left by the last job, where no one may search\n")
	if changeError := os.Chmod(held, 0o600); changeError != nil {
		test.Fatal(changeError)
	}
	// Wherever the copy moved it, the directory is searchable again before the test's directories are removed.
	test.Cleanup(func() { giveEveryDirectoryBack(test, fixture.home, fixture.kept) })
	next := fixture.nextMerge()
	ran := fixture.integrateJob(next, fixture.keptSettings...)
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	for _, want := range []string{integrateJobAccount + "copy afresh: its clean failed",
		"couldn't be removed", "so it is moved whole to " + filepath.Join(fixture.home, integrateJobScratch,
			keptTreeDiscarded)} {
		if !strings.Contains(ran.errors, want) {
			test.Errorf("the job didn't say %q as it copied its tree afresh:\n%s", want, ran.errors)
		}
	}
	// The doubt is the second clean's, not a give-back's that failed before it.
	if strings.Contains(ran.errors, "and giving it back") {
		test.Errorf("the place couldn't be given back, so the clean never ran twice:\n%s", ran.errors)
	}
	checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, next)
	if _, statError := os.Lstat(filepath.Join(fixture.keptTree(), ".cache")); statError == nil {
		test.Error("the held directory is in the tree the job kept")
	}
}

// A kept tree's TypeScript files move with it onto the merge's pin: at the pin they were kept at they are left as they
// were, never written again, and an untracked leftover is cleaned away; at a moved pin the files that changed are
// written, and the tree is the moved pin's. A pin the merge doesn't move comes from the TypeScript the runner copied
// into the job's own tree, here a worktree of its own, and a moved one from the history's TypeScript.git. A merge that
// moves TypeScript's place, its .gitmodules naming TypeScript, where commits before the compiler's move held it, moves
// none of the files kept at the old place and proves none: the clean takes them, as cohere's untracked files, and
// TypeScript is copied afresh where the merge holds it.
func TestAKeptTreesTypeScriptMovesOnlyWithItsPin(test *testing.T) {
	test.Parallel()
	fixture := newKeptTreeFixture(test)
	if makeError := os.MkdirAll(
		filepath.Join(fixture.macMirrors, "TypeScript.git", "objects"),
		0o755,
	); makeError != nil {
		test.Fatal(makeError)
	}
	source := filepath.Join(test.TempDir(), "TypeScript")
	writeFixtureFile(test, filepath.Join(source, "README.md"), "main's TypeScript\n")
	// Beneath a directory, so moving the kept files into their fresh checkout, which renames only what is directly in
	// it, leaves even its change time alone.
	writeFixtureFile(test, filepath.Join(source, "library", "index.ts"), "export {}\n")
	fixture.git(filepath.Dir(source), "init", "-q", "-b", "main", source)
	fixture.git(source, "add", ".")
	fixture.git(source, "commit", "-q", "-m", "main's TypeScript")
	mainPin := fixture.git(source, "rev-parse", "HEAD")
	fixture.git(source, "worktree", "add", "-q", "--detach", filepath.Join(fixture.job,
		filepath.FromSlash(typescript_submodule.Path)), mainPin)
	fixture.git(fixture.repository, "update-index", "--add", "--cacheinfo", "160000,"+mainPin+","+
		typescript_submodule.Path)
	fixture.git(fixture.repository, "commit", "-q", "-m", fixtureSubject("TypeScript at main's pin"))
	worktree := fixture.worktree("a")
	fixture.git(worktree, "rebase", "-q", "main")
	first := fixture.merged()
	fixture.keptJob(first, nil)
	typeScript := filepath.Join(fixture.keptTree(), filepath.FromSlash(typescript_submodule.Path))
	writeFixtureFile(test, filepath.Join(typeScript, "leftover.txt"), "left by the last job\n")
	index := statusOf(test, filepath.Join(typeScript, "library", "index.ts"))
	next := fixture.nextMerge()
	ran := fixture.keptJob(next, nil)
	if want := "updated from the last job's copy, its TypeScript's files moved onto its pin " +
		shortCommit(mainPin); !strings.Contains(ran.errors, want) {
		test.Fatalf("the second job didn't move the tree with its TypeScript at its pin, %q unsaid:\n%s", want,
			ran.errors)
	}
	checkTreeIsCommit(test, fixture.environment, typeScript, source, mainPin)
	if after := statusOf(test, filepath.Join(typeScript, "library", "index.ts")); after != index {
		test.Errorf("TypeScript's library/index.ts was written or stamped again at the pin it was kept at: %+v, then "+
			"%+v", index, after)
	}
	moved := filepath.Join(test.TempDir(), "moved")
	writeFixtureFile(test, filepath.Join(moved, "README.md"), "the merge's TypeScript\n")
	writeFixtureFile(test, filepath.Join(moved, "library", "index.ts"), "export {}\n")
	fixture.git(filepath.Dir(moved), "init", "-q", "-b", "main", moved)
	fixture.git(moved, "add", ".")
	fixture.git(moved, "commit", "-q", "-m", "the merge's TypeScript")
	movedPin := fixture.git(moved, "rev-parse", "HEAD")
	history := filepath.Join(fixture.history, "TypeScript.git")
	fixture.git(fixture.history, "init", "-q", "--bare", history)
	fixture.git(moved, "push", "-q", history, "HEAD:refs/heads/main")
	fixture.git(worktree, "update-index", "--cacheinfo", "160000,"+movedPin+","+typescript_submodule.Path)
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("TypeScript moved"))
	third := fixture.mergedOntoMain()
	fixture.historyHolds(third)
	ran = fixture.keptJob(third, nil)
	if want := "updated from the last job's copy, its TypeScript's files moved onto its pin " +
		shortCommit(movedPin); !strings.Contains(ran.errors, want) {
		test.Fatalf("the third job didn't move TypeScript's files onto its moved pin, %q unsaid:\n%s", want,
			ran.errors)
	}
	checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, third)
	checkTreeIsCommit(test, fixture.environment, typeScript, moved, movedPin)
	movedPlace := "TypeScript"
	writeFixtureFile(test, filepath.Join(worktree, ".gitmodules"), typeScriptGitmodules(movedPlace))
	fixture.git(worktree, "rm", "-q", "--cached", typescript_submodule.Path)
	fixture.git(worktree, "update-index", "--add", "--cacheinfo", "160000,"+movedPin+","+movedPlace)
	fixture.git(worktree, "add", ".gitmodules")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("TypeScript moved to "+movedPlace))
	fourth := fixture.mergedOntoMain()
	fixture.historyHolds(fourth)
	ran = fixture.keptJob(fourth, nil)
	if want := "updated from the last job's copy, its TypeScript copied afresh at " + shortCommit(movedPin) +
		", none kept"; !strings.Contains(ran.errors, want) {
		test.Fatalf("the fourth job didn't copy TypeScript afresh at its moved place, %q unsaid:\n%s", want, ran.errors)
	}
	checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, fourth)
	checkTreeIsCommit(test, fixture.environment, filepath.Join(fixture.keptTree(), movedPlace), moved, movedPin)
}
