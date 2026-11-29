//go:build unix

package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// keptTreeFixture is an integrate job fixture whose jobs keep their tree between jobs in a kept directory of their
// own, kept, named to them in keptSetting, and whose candidate brings a .gitignore and four files the next merge
// leaves (unchanged.txt), changes (changed.txt), removes (removed.txt) and leaves for a test to rewrite in place
// (rewritten.txt), so a test can move the kept tree from one merge to the next.
type keptTreeFixture struct {
	*integrateJobFixture
	kept        string
	keptSetting string
}

func newKeptTreeFixture(test *testing.T) *keptTreeFixture {
	test.Helper()
	fixture := &keptTreeFixture{integrateJobFixture: newIntegrateJobFixture(test), kept: test.TempDir()}
	fixture.keptSetting = integrateJobCacheVariable + "=" + fixture.kept
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	worktree := fixture.worktree("a")
	for path, contents := range map[string]string{
		".gitignore":          "*.log\n",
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

// keptTree is the tree the last job kept, as it stands between jobs.
func (fixture *keptTreeFixture) keptTree() string {
	return filepath.Join(fixture.kept, keptTreeName, "tree")
}

// keptJob runs an integrate job on merge keeping its tree, with during, when it isn't nil, run while the job's tests
// run, handed the tree they test, failing the test unless the job integrates; and then wipes the job's scratch as
// Shackler's runner wipes every name of the job's home but its caches at each job's end (#w3hhsw3), so only the tree
// the job kept outlives it.
func (fixture *keptTreeFixture) keptJob(merge string, during func(tree string)) integrateJobRan {
	fixture.test.Helper()
	ran := integrateJobRan{}
	if during == nil {
		ran = fixture.integrateJob(merge, fixture.keptSetting)
	} else {
		ran = fixture.integrateJobDuringTests(merge, during)
	}
	if ran.exit != 0 {
		fixture.test.Fatalf("the integrate job of %s exited %d:\n%s", shortCommit(merge), ran.exit, ran.errors)
	}
	if removeError := os.RemoveAll(filepath.Join(fixture.home, "scratch")); removeError != nil {
		fixture.test.Fatal(removeError)
	}
	return ran
}

// integrateJobDuringTests runs an integrate job on merge keeping its tree, as runJob runs one, and runs during while
// its tests wait (`tests.wait`), handed the tree they test.
func (fixture *keptTreeFixture) integrateJobDuringTests(merge string, during func(tree string)) integrateJobRan {
	fixture.test.Helper()
	fixture.reply("tests.wait", "")
	job := exec.Command(fixture.wrapper, "integrate-job", "--merge", merge, "--task", fixtureTask, "--message",
		"a module measured and gated")
	job.Dir = fixture.job
	job.Env = append(append(fixture.environment, integrateJobCommitVariable+"="+fixture.git(fixture.repository,
		"rev-parse", "main")), fixture.keptSetting)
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

// The integrate job keeps the tree it laid between jobs (#qwm3wc2), and the next job moves it onto its own merge: the
// tree it judges is the merge's byte for byte, a tracked file a test rewrote in place, its time put back, written
// again from its blob, and every untracked leftover gone, an ignored one and a directory among them; a file the merge
// changed carries its new blob's stamp; and a file it didn't change is never written or stamped again, its inode, its
// time and its change time all the first job's, which is what spares a warm lay its checkout and its stamp.
func TestAKeptTreeMovesOntoTheNextMerge(test *testing.T) {
	test.Parallel()
	fixture := newKeptTreeFixture(test)
	first := fixture.merged()
	// Rewritten in place while the tests run, bytes of the same size, its time put back, so only its change time says
	// it moved, which the job's own walk after its tests can't see. And all in one second: its time set to the one it
	// has, then a test's git refreshing the index, as a git status does, then the rewrite, so the stat the index holds,
	// in whole seconds, is the rewritten file's too, and only a hash tells them apart.
	ran := fixture.keptJob(first, func(laid string) {
		rewritten := filepath.Join(laid, "alpha", "rewritten.txt")
		stamped := statusOf(test, rewritten)
		time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second + 50*time.Millisecond)))
		if changeError := unix.UtimesNano(rewritten, []unix.Timespec{stamped.modified,
			stamped.modified}); changeError != nil {
			test.Fatal(changeError)
		}
		fixture.git(laid, "update-index", "-q", "--refresh")
		writeFixtureFile(test, rewritten, "written by tst\n")
		if changeError := unix.UtimesNano(rewritten, []unix.Timespec{stamped.modified,
			stamped.modified}); changeError != nil {
			test.Fatal(changeError)
		}
	})
	if !strings.Contains(ran.errors, integrateJobMarker+"lay afresh: no tree was kept at ") ||
		!strings.Contains(ran.errors, integrateJobMarker+"kept tree "+shortCommit(first)+" at ") {
		test.Fatalf("the first job didn't lay its tree afresh and keep it:\n%s", ran.errors)
	}
	tree := fixture.keptTree()
	if _, statError := os.Lstat(filepath.Join(fixture.home, integrateJobScratch, "tree")); !errors.Is(statError,
		fs.ErrNotExist) {
		test.Fatalf("the first job's tree is still in its scratch after the wipe: %v", statError)
	}
	leftovers := []string{"leftover.txt", "alpha/scratch.log", "alpha/made/deep.txt"}
	for _, path := range leftovers {
		writeFixtureFile(test, filepath.Join(tree, path), "left by the last job\n")
	}
	unchanged := statusOf(test, filepath.Join(tree, "alpha", "unchanged.txt"))
	next := fixture.nextMerge()
	ran = fixture.keptJob(next, nil)
	if want := "the last job's tree moved from " + shortCommit(first); !strings.Contains(ran.errors, want) {
		test.Fatalf("the second job didn't move the kept tree, %q unsaid:\n%s", want, ran.errors)
	}
	if want := integrateJobMarker + "laid tree before tests 0 off the stamp"; !strings.Contains(ran.errors, want) {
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
	want, timeError := objectTime(blob)
	if timeError != nil {
		test.Fatal(timeError)
	}
	if information, statError := os.Stat(filepath.Join(tree, "alpha", "changed.txt")); statError != nil ||
		!information.ModTime().Equal(want) {
		test.Errorf("changed.txt doesn't carry its new blob's stamp %v: %v", want, statError)
	}
}

// A kept tree the next lay can't prove the merge's is laid afresh, the account saying why, and the tree the job judges
// is the merge's all the same: one whose index git can't read, one whose worktree directory is gone, one whose .git
// names a repository other than the job's mirrors', one holding an untracked TypeScript the merge pins none of, which
// the clean spares, and one whose index tells git not to check a file a test rewrote, which the checkout, the refresh
// and the diff all pass over.
func TestACorruptKeptTreeIsLaidAfresh(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name    string
		corrupt func(fixture *keptTreeFixture)
		want    string
	}{
		{"its index unreadable", func(fixture *keptTreeFixture) {
			writeFixtureFile(fixture.test, filepath.Join(fixture.kept, keptTreeName, "cohere.git", "index"),
				"no index\n")
		}, "its checkout failed"},
		{"its worktree directory gone", func(fixture *keptTreeFixture) {
			worktree := filepath.Join(fixture.kept, keptTreeName, "cohere.git")
			if removeError := os.RemoveAll(worktree); removeError != nil {
				fixture.test.Fatal(removeError)
			}
		}, "its checkout failed"},
		{"its .git naming another repository", func(fixture *keptTreeFixture) {
			writeFixtureFile(fixture.test, filepath.Join(fixture.keptTree(), ".git"),
				"gitdir: "+filepath.Join(fixture.repository, ".git", "worktrees", "tree")+"\n")
		}, "couldn't be put back"},
		// The clean spares TypeScript always, a submodule's checkout when the merge pins one, so here it stays.
		{"an untracked TypeScript the clean spares", func(fixture *keptTreeFixture) {
			writeFixtureFile(fixture.test, filepath.Join(fixture.keptTree(), "TypeScript", "leftover.txt"),
				"left by the last job\n")
		}, "untracked TypeScript/"},
		{"a rewritten file its index won't check", func(fixture *keptTreeFixture) {
			// The kept index, read and written beside the fixture's own repository, which holds every object.
			mark := exec.Command("git", "update-index", "--skip-worktree", "alpha/rewritten.txt")
			mark.Dir = fixture.keptTree()
			mark.Env = append(fixture.environment, "GIT_DIR="+filepath.Join(fixture.repository, ".git"),
				"GIT_WORK_TREE="+fixture.keptTree(),
				"GIT_INDEX_FILE="+filepath.Join(fixture.kept, keptTreeName, "cohere.git", "index"))
			if output, markError := mark.CombinedOutput(); markError != nil {
				fixture.test.Fatalf("marking rewritten.txt skip-worktree: %v\n%s", markError, output)
			}
			writeFixtureFile(fixture.test, filepath.Join(fixture.keptTree(), "alpha", "rewritten.txt"),
				"written by tst\n")
		}, "unchecked"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newKeptTreeFixture(test)
			fixture.keptJob(fixture.merged(), nil)
			row.corrupt(fixture)
			next := fixture.nextMerge()
			ran := fixture.keptJob(next, nil)
			if !strings.Contains(ran.errors, integrateJobMarker+"lay afresh: ") ||
				!strings.Contains(ran.errors, row.want) {
				test.Errorf("the job didn't lay its tree afresh saying %q:\n%s", row.want, ran.errors)
			}
			checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, next)
		})
	}
}

// A kept tree's TypeScript is touched only when the merge moves its pin: at the pin it was kept at it is left as it
// was, its files never written again and an untracked leftover cleaned away; at a moved pin it is laid afresh there,
// and the tree around it still moves. A pin the merge doesn't move comes from the TypeScript the runner laid in the
// job's own tree, here a worktree of its own, and a moved one from the history's TypeScript.git.
func TestAKeptTreesTypeScriptMovesOnlyWithItsPin(test *testing.T) {
	test.Parallel()
	fixture := newKeptTreeFixture(test)
	if makeError := os.MkdirAll(filepath.Join(fixture.house, "TypeScript.git", "objects"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	source := filepath.Join(test.TempDir(), "TypeScript")
	writeFixtureFile(test, filepath.Join(source, "README.md"), "main's TypeScript\n")
	fixture.git(filepath.Dir(source), "init", "-q", "-b", "main", source)
	fixture.git(source, "add", ".")
	fixture.git(source, "commit", "-q", "-m", "main's TypeScript")
	mainPin := fixture.git(source, "rev-parse", "HEAD")
	fixture.git(source, "worktree", "add", "-q", "--detach", filepath.Join(fixture.job, "TypeScript"), mainPin)
	fixture.git(fixture.repository, "update-index", "--add", "--cacheinfo", "160000,"+mainPin+",TypeScript")
	fixture.git(fixture.repository, "commit", "-q", "-m", fixtureSubject("TypeScript at main's pin"))
	worktree := fixture.worktree("a")
	fixture.git(worktree, "rebase", "-q", "main")
	first := fixture.merged()
	fixture.keptJob(first, nil)
	typeScript := filepath.Join(fixture.keptTree(), "TypeScript")
	writeFixtureFile(test, filepath.Join(typeScript, "leftover.txt"), "left by the last job\n")
	readme := statusOf(test, filepath.Join(typeScript, "README.md"))
	next := fixture.nextMerge()
	ran := fixture.keptJob(next, nil)
	if want := "the last job's tree moved from " + shortCommit(first) + ", its TypeScript kept at its pin " +
		shortCommit(mainPin); !strings.Contains(ran.errors, want) {
		test.Fatalf("the second job didn't move the tree with its TypeScript left at its pin, %q unsaid:\n%s", want,
			ran.errors)
	}
	checkTreeIsCommit(test, fixture.environment, typeScript, source, mainPin)
	if after := statusOf(test, filepath.Join(typeScript, "README.md")); after != readme {
		test.Errorf("TypeScript's README.md was written or stamped again at the pin it was kept at: %+v, then %+v",
			readme, after)
	}
	moved := filepath.Join(test.TempDir(), "moved")
	writeFixtureFile(test, filepath.Join(moved, "README.md"), "the merge's TypeScript\n")
	fixture.git(filepath.Dir(moved), "init", "-q", "-b", "main", moved)
	fixture.git(moved, "add", ".")
	fixture.git(moved, "commit", "-q", "-m", "the merge's TypeScript")
	movedPin := fixture.git(moved, "rev-parse", "HEAD")
	history := filepath.Join(fixture.history, "TypeScript.git")
	fixture.git(fixture.history, "init", "-q", "--bare", history)
	fixture.git(moved, "push", "-q", history, "HEAD:refs/heads/main")
	fixture.git(worktree, "update-index", "--cacheinfo", "160000,"+movedPin+",TypeScript")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("TypeScript moved"))
	third := fixture.mergedOntoMain()
	fixture.historyHolds(third)
	ran = fixture.keptJob(third, nil)
	if want := "the last job's tree moved from " + shortCommit(next) + ", its TypeScript laid afresh at " +
		shortCommit(movedPin) + ", its pin moved from " + shortCommit(mainPin); !strings.Contains(ran.errors, want) {
		test.Fatalf("the third job didn't lay TypeScript afresh at its moved pin in the moved tree, %q unsaid:\n%s",
			want, ran.errors)
	}
	checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, third)
	checkTreeIsCommit(test, fixture.environment, typeScript, moved, movedPin)
}
