package dispatch

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// cohere-swift's source worktree, `.cache/cohere/swift-source`, is a cache entry, and one whose link to this repository
// broke is made again rather than refused (#n0t211t). On 2026-11-25 a cleanup pruned `.git/worktrees/swift-source1`
// while the worktree's `.git` file still named it, and every bare cohere run in cohere exited 1 telling a person to
// remove a directory, which no agent can.
//
// Git's answers here were recorded on 2026-11-25 with git 2.54.0 (Apple Git-157) on this Mac, isolated from any
// configuration (`GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CONFIG_NOSYSTEM=1`), over a scratch repository with `/.cache/`
// ignored, one commit, and `git worktree add --detach <repository>/.cache/cohere/swift-source HEAD` run after a first
// worktree had taken the name swift-source, so this one's entry was swift-source1, as cohere's was. Today's shape was
// made by moving the worktree's directory aside, running `git worktree prune` (which printed "Removing
// worktrees/swift-source1: gitdir file points to non-existent location"), and moving it back. Each answer names the
// scratch repository's paths, which stand here as the test's own, resolved, as git printed them.

// recoveryCommit is the commit the scratch repository's one commit got, which `worktree add` was asked to check out.
const recoveryCommit = "65cd9be404ace9ccc300e029e79445447a096d71"

// recoveryFixture is a repository whose cache holds something at swift-source, with git's answers replayed.
type recoveryFixture struct {
	root       string
	repository string
	paths      Paths
	replay     *gitReplay
	// outside is a directory beside the repository holding a file, which nothing here may remove.
	outside string

	lock sync.Mutex
	// asked is every question git was asked, as the replay keys it, in order.
	asked []string
}

// newRecoveryFixture lays out a repository and its cache, plants at swift-source what plant writes, and replays git's
// answers about this repository, which every shape asks the same.
func newRecoveryFixture(test *testing.T, plant func(repository string, worktree string)) *recoveryFixture {
	test.Helper()
	root := test.TempDir()
	repository := filepath.Join(root, "cohere")
	outside := filepath.Join(root, "outside")
	writeFile(test, filepath.Join(outside, "keep"), "not the cache's\n")
	writeFile(test, filepath.Join(repository, ".gitignore"), "/.cache/\n")
	fixture := &recoveryFixture{
		root:       root,
		repository: repository,
		paths:      Paths{ModuleDirectory: repository, CacheDirectory: filepath.Join(repository, ".cache", "cohere")},
		outside:    outside,
	}
	worktree := fixture.paths.SwiftSourceWorktree()
	plant(repository, worktree)

	fixture.replay = newGitReplay(test, map[string]string{repository: "{repository}", worktree: "{worktree}"})
	added := "{repository} worktree add --detach " + worktree + " " + recoveryCommit
	fixture.paths.git = func(directory string, standardOutput io.Writer, arguments ...string) error {
		key := strings.Join(append([]string{fixture.replay.Directories[directory]}, arguments...), " ")
		fixture.lock.Lock()
		fixture.asked = append(fixture.asked, key)
		fixture.lock.Unlock()
		runError := fixture.replay.run(directory, standardOutput, arguments...)
		if key == added && runError == nil {
			// What the worktree git made answers once it stands, in place of what stood there before.
			fixture.replay.answer("{worktree}", []byte(recoveryCommit+"\n"), "rev-parse", "HEAD")
			fixture.replay.answer("{worktree}", nil, "status", "--porcelain")
		}
		return runError
	}

	fixture.replay.answer("{repository}", []byte(fixture.resolved(test, repository)+"/.git\n"),
		"rev-parse", "--path-format=absolute", "--git-common-dir")
	fixture.replay.answer("{repository}", nil, "worktree", "prune")
	// Its standard output; "Preparing worktree (detached HEAD 65cd9be)" went to standard error.
	fixture.replay.answer("{repository}", []byte("HEAD is now at 65cd9be first\n"),
		"worktree", "add", "--detach", worktree, recoveryCommit)
	return fixture
}

// resolved is path with its links resolved, the way git names it.
func (fixture *recoveryFixture) resolved(test *testing.T, path string) string {
	test.Helper()
	resolved, resolveError := filepath.EvalSymlinks(path)
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	return resolved
}

// requireOutsideKept fails the test when the file beside the repository is gone.
func (fixture *recoveryFixture) requireOutsideKept(test *testing.T) {
	test.Helper()
	if contents := readFile(test, filepath.Join(fixture.outside, "keep")); contents != "not the cache's\n" {
		test.Fatalf("the file outside the cache now holds %q", contents)
	}
}

// whatGitAnswersInAPrunedWorktree is what git printed, asked anything in a worktree whose entry was pruned.
const whatGitAnswersInAPrunedWorktree = "fatal: not a git repository: (null)"

// Not parallel: it reads the recovery's line from Report, the package's one progress, which it stands in for.
func TestASwiftWorktreeThatIsNotThisRepositorysIsRemovedAndMadeAgain(test *testing.T) {
	shapes := map[string]struct {
		// plant writes the shape at the worktree's path.
		plant func(test *testing.T, repository string, worktree string)
		// answer records what git said, asked in the worktree what it is.
		answer func(test *testing.T, fixture *recoveryFixture, worktree string)
		// problem is what the line says of it.
		problem string
	}{
		"a .git file naming a pruned worktree, today's shape": {
			plant: func(test *testing.T, repository string, worktree string) {
				writeFile(test, filepath.Join(worktree, ".git"),
					"gitdir: "+filepath.Join(repository, ".git", "worktrees", "swift-source1")+"\n")
				writeFile(test, filepath.Join(worktree, "swift_language", "Sources", "Rule.swift"), "one\n")
			},
			answer: func(test *testing.T, fixture *recoveryFixture, worktree string) {
				fixture.replay.fail("{worktree}", whatGitAnswersInAPrunedWorktree,
					"rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir")
				// The clean check's answer before the worktree is made again, which a worktree that is not ours never
				// reaches: held so a run that skipped the recovery fails as cohere did on 2026-11-25.
				fixture.replay.fail("{worktree}", whatGitAnswersInAPrunedWorktree, "status", "--porcelain")
			},
			problem: "exit status 128: " + whatGitAnswersInAPrunedWorktree,
		},
		"a directory with no .git, which git reads as the enclosing checkout": {
			plant: func(test *testing.T, repository string, worktree string) {
				writeFile(test, filepath.Join(worktree, "swift_language", "Sources", "Rule.swift"), "one\n")
			},
			answer: func(test *testing.T, fixture *recoveryFixture, worktree string) {
				repository := fixture.resolved(test, fixture.repository)
				fixture.replay.answer("{worktree}", []byte(repository+"\n"+repository+"/.git\n"),
					"rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir")
			},
			problem: "git finds the checkout at ",
		},
		"another repository's worktree": {
			plant: func(test *testing.T, repository string, worktree string) {
				other := filepath.Join(filepath.Dir(repository), "other")
				writeFile(test, filepath.Join(worktree, ".git"),
					"gitdir: "+filepath.Join(other, ".git", "worktrees", "swift-source")+"\n")
			},
			answer: func(test *testing.T, fixture *recoveryFixture, worktree string) {
				fixture.replay.answer("{worktree}",
					[]byte(fixture.resolved(test, worktree)+"\n"+fixture.resolved(test, fixture.root)+"/other/.git\n"),
					"rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir")
			},
			problem: "/other/.git, not this repository's ",
		},
	}

	original := Report
	test.Cleanup(func() { Report = original })
	for name, shape := range shapes {
		// Not parallel: each shape stands its own progress in for Report, which its siblings would write to.
		test.Run(name, func(test *testing.T) {
			var said bytes.Buffer
			Report = NewProgress(&said, false, false)
			fixture := newRecoveryFixture(test, func(repository string, worktree string) {
				shape.plant(test, repository, worktree)
			})
			worktree := fixture.paths.SwiftSourceWorktree()
			shape.answer(test, fixture, worktree)

			checkOutWorktreeError := checkOutWorktree(Report, fixture.paths, worktree, recoveryCommit)
			fixture.requireOutsideKept(test)
			if checkOutWorktreeError != nil {
				test.Fatalf("the run did not recover: %v", checkOutWorktreeError)
			}
			if _, statError := os.Lstat(worktree); !os.IsNotExist(statError) {
				test.Fatalf("what stood at %s was not removed: %v", worktree, statError)
			}
			expected := []string{
				"{repository} rev-parse --path-format=absolute --git-common-dir",
				"{worktree} rev-parse --path-format=absolute --show-toplevel --git-common-dir",
				"{repository} worktree prune",
				"{repository} worktree add --detach " + worktree + " " + recoveryCommit,
				"{worktree} rev-parse HEAD",
				"{worktree} status --porcelain",
			}
			if !slices.Equal(fixture.asked, expected) {
				test.Fatalf("git was asked\n  %s\nand the recovery asks\n  %s",
					strings.Join(fixture.asked, "\n  "), strings.Join(expected, "\n  "))
			}
			line := said.String()
			if strings.Count(line, "\n") != 1 || !strings.HasPrefix(line, "cohere: removed "+worktree+", ") ||
				!strings.Contains(line, shape.problem) || !strings.HasSuffix(line, "; making it again\n") {
				test.Fatalf("the recovery said %q, not one line naming the path and %q", line, shape.problem)
			}
		})
	}
}

func TestAWorkingSwiftWorktreeOfThisRepositoryIsKept(test *testing.T) {
	test.Parallel()

	fixture := newRecoveryFixture(test, func(repository string, worktree string) {
		writeFile(test, filepath.Join(worktree, ".git"),
			"gitdir: "+filepath.Join(repository, ".git", "worktrees", "swift-source1")+"\n")
		writeFile(test, filepath.Join(worktree, "swift_language", "Sources", "Rule.swift"), "one\n")
	})
	worktree := fixture.paths.SwiftSourceWorktree()
	fixture.replay.answer("{worktree}",
		[]byte(fixture.resolved(test, worktree)+"\n"+fixture.resolved(test, fixture.repository)+"/.git\n"),
		"rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir")
	fixture.replay.answer("{worktree}", nil, "status", "--porcelain")
	fixture.replay.answer("{worktree}", nil, "checkout", "--quiet", "--detach", recoveryCommit)
	fixture.replay.answer("{worktree}", []byte(recoveryCommit+"\n"), "rev-parse", "HEAD")

	if checkOutWorktreeError := checkOutWorktree(
		Report,
		fixture.paths,
		worktree,
		recoveryCommit,
	); checkOutWorktreeError != nil {
		test.Fatalf("moving a working worktree: %v", checkOutWorktreeError)
	}
	rule := filepath.Join(worktree, "swift_language", "Sources", "Rule.swift")
	if contents := readFile(test, rule); contents != "one\n" {
		test.Fatalf("the worktree's file now holds %q", contents)
	}
	expected := []string{
		"{repository} rev-parse --path-format=absolute --git-common-dir",
		"{worktree} rev-parse --path-format=absolute --show-toplevel --git-common-dir",
		"{worktree} status --porcelain",
		"{worktree} checkout --quiet --detach " + recoveryCommit,
		"{worktree} rev-parse HEAD",
		"{worktree} status --porcelain",
	}
	if !slices.Equal(fixture.asked, expected) {
		test.Fatalf("git was asked\n  %s\nand moving a working worktree asks\n  %s",
			strings.Join(fixture.asked, "\n  "), strings.Join(expected, "\n  "))
	}
}

func TestTheRemovalRefusesEveryPathButThisRepositorysSwiftSource(test *testing.T) {
	test.Parallel()

	fixture := newRecoveryFixture(test, func(repository string, worktree string) {
		// Nothing stands at swift-source until each case below plants its own.
	})
	worktree := fixture.paths.SwiftSourceWorktree()

	// A path outside the cache, named directly.
	removeError := removeSwiftSourceWorktree(fixture.paths, fixture.outside)
	if removeError == nil || !strings.Contains(removeError.Error(), "refusing to remove "+fixture.outside+": ") {
		test.Errorf("a path outside the cache was not refused by name: %v", removeError)
	}
	fixture.requireOutsideKept(test)

	// swift-source as a link out of the cache.
	if createDirectoryError := os.MkdirAll(fixture.paths.CacheDirectory, 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	if symlinkError := os.Symlink(fixture.outside, worktree); symlinkError != nil {
		test.Fatal(symlinkError)
	}
	removeError = removeSwiftSourceWorktree(fixture.paths, worktree)
	if removeError == nil || !strings.Contains(removeError.Error(), "refusing to remove "+worktree+": it resolves to "+
		fixture.resolved(test, fixture.outside)) {
		test.Errorf("a link out of the cache was not refused by name: %v", removeError)
	}
	fixture.requireOutsideKept(test)
	if _, statError := os.Lstat(worktree); statError != nil {
		test.Errorf("the refused link was removed: %v", statError)
	}

	// The cache itself a link out of the repository, so swift-source under it is somewhere else.
	elsewhere := filepath.Join(fixture.root, "elsewhere")
	writeFile(test, filepath.Join(elsewhere, "cohere", "swift-source", "keep"), "not the cache's\n")
	linked := filepath.Join(fixture.root, "linked")
	writeFile(test, filepath.Join(linked, "go.mod"), "module github.com/system-inc/cohere\n")
	if symlinkError := os.Symlink(elsewhere, filepath.Join(linked, ".cache")); symlinkError != nil {
		test.Fatal(symlinkError)
	}
	linkedPaths := Paths{ModuleDirectory: linked, CacheDirectory: filepath.Join(linked, ".cache", "cohere")}
	removeError = removeSwiftSourceWorktree(linkedPaths, linkedPaths.SwiftSourceWorktree())
	if removeError == nil || !strings.Contains(removeError.Error(), "refusing to remove "+
		linkedPaths.SwiftSourceWorktree()+": ") {
		test.Errorf("a cache linked out of the repository was not refused by name: %v", removeError)
	}
	if contents := readFile(test, filepath.Join(elsewhere, "cohere", "swift-source", "keep")); contents !=
		"not the cache's\n" {
		test.Errorf("the directory the linked cache leads to now holds %q", contents)
	}

	// The one path it removes, holding a link out of the cache, which goes and leaves what it led to.
	if removeLinkError := os.Remove(worktree); removeLinkError != nil {
		test.Fatal(removeLinkError)
	}
	writeFile(test, filepath.Join(worktree, "swift_language", "Sources", "Rule.swift"), "one\n")
	if symlinkError := os.Symlink(fixture.outside, filepath.Join(worktree, "outside")); symlinkError != nil {
		test.Fatal(symlinkError)
	}
	if removeError := removeSwiftSourceWorktree(fixture.paths, worktree); removeError != nil {
		test.Fatalf("this repository's own swift-source was refused: %v", removeError)
	}
	if _, statError := os.Lstat(worktree); !os.IsNotExist(statError) {
		test.Fatalf("this repository's own swift-source was not removed: %v", statError)
	}
	fixture.requireOutsideKept(test)
}
