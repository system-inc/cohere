//go:build unix

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// standInGit puts a git first on the path of every steward the fixture runs from now on: script, a case of a shell's
// on the arguments joined by spaces, "$real" the machine's git. One no case takes runs as it is. The fixture's own git
// commands never meet it.
func (fixture *repositoryFixture) standInGit(script string) {
	fixture.test.Helper()
	found, lookPathError := exec.LookPath("git")
	if lookPathError != nil {
		fixture.test.Fatal(lookPathError)
	}
	bin := fixture.test.TempDir()
	contents := "#!/bin/sh\nreal='" + found + "'\ncase \"$*\" in\n" + script + "\nesac\nexec \"$real\" \"$@\"\n"
	if writeError := executable_testing.WriteFile(filepath.Join(bin, "git"), []byte(contents),
		0o755); writeError != nil {
		fixture.test.Fatal(writeError)
	}
	path := os.Getenv("PATH")
	for _, variable := range fixture.environment {
		if value, isPath := strings.CutPrefix(variable, "PATH="); isPath {
			path = value
		}
	}
	fixture.environment = append(fixture.environment, "PATH="+bin+string(os.PathListSeparator)+path)
}

// hideEdit edits file in the checkout at directory and tells git by flag to pass it by, and fails the test if git still
// shows it, which would show nothing.
func (fixture *repositoryFixture) hideEdit(directory string, flag string, file string) {
	fixture.test.Helper()
	fixture.git(directory, "update-index", "--"+flag, file)
	writeFixtureFile(fixture.test, filepath.Join(directory, file), "a hidden edit\n")
	if status := fixture.git(directory, "status", "--porcelain"); status != "" {
		fixture.test.Fatalf("git shows the edit in %s: %s", directory, status)
	}
}

// No road that ends in git removing or moving a worktree takes an edit git was told to pass by, which no status shows
// and git's own removal takes without a word: a make's retirement of a landed, idle worktree, remove, and a move, each
// with the edit in the worktree and in its own copy of a submodule, and with either flag. The move is one that takes
// the copy back to the shared checkout, to a main that changed the edited file. Each says which file, which flag, and
// the command that clears it, a retirement in the log alone.
func TestNoRoadTakesAnEditGitWasToldToPassBy(test *testing.T) {
	test.Parallel()
	for _, flag := range []string{"skip-worktree", "assume-unchanged"} {
		for _, place := range []string{"worktree", "copy"} {
			for _, road := range []string{"retirement", "remove", "move"} {
				test.Run(road+" "+place+" "+flag, func(test *testing.T) {
					test.Parallel()
					fixture := newRepositoryFixture(test)
					fixture.pinLibrary()
					fixture.withOrigin()
					if _, said, code := fixture.namedWorktree(fixture.repository, "edited",
						withTypeScriptFlag); code != 0 {
						test.Fatalf("making the worktree exited %d:\n%s", code, said)
					}
					directory, file := fixture.namedWorktreePath("edited"), "base.txt"
					if place == "copy" {
						directory, file = filepath.Join(directory, "library"), "first.txt"
					}
					fixture.hideEdit(directory, flag, file)
					fixture.commitOn(fixture.repository, map[string]string{"base.txt": "main's own change\n"},
						"base: main moves on")
					fixture.land()
					fixture.ageWorktree(fixture.namedWorktreePath("edited"), 3*time.Hour)

					arguments := map[string][]string{"retirement": {"new"}, "remove": {"remove", "edited"},
						"move": {"edited"}}[road]
					_, said, code := fixture.namedWorktree(fixture.repository, arguments...)
					if road == "retirement" {
						if strings.Contains(said, "removing") || strings.Contains(said, file) {
							test.Errorf("the make speaks of a worktree nobody asked it about:\n%s", said)
						}
						said = fixture.swept()
					}
					fixture.standsAfter("edited", true, said)
					contents, readError := os.ReadFile(filepath.Join(directory, file))
					if readError != nil || string(contents) != "a hidden edit\n" {
						test.Errorf("the edit reads %q (%v):\n%s", contents, readError, said)
					}
					if want := map[string]int{"retirement": 0, "remove": 2, "move": 2}[road]; code != want {
						test.Errorf("it exited %d, want %d:\n%s", code, want, said)
					}
					for _, part := range []string{fmt.Sprintf("git was told to pass by changes to %s (%s)", file, flag),
						fmt.Sprintf(" update-index --no-%s '%s' has git see it again", flag, file)} {
						if !strings.Contains(said, part) {
							test.Errorf("it doesn't say %q:\n%s", part, said)
						}
					}
				})
			}
		}
	}
}

// A sparse checkout flags every file it leaves out, and is refused whole though nothing in it is edited, in one line
// that counts them, names the first, and gives the one command that ends it. Once that has run, it is removed.
func TestASparseCheckoutIsRefusedInOneLine(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	files := map[string]string{}
	for index := range 40 {
		files[fmt.Sprintf("left_out/%02d.txt", index)] = "left out\n"
	}
	fixture.commitOn(fixture.repository, files, "base: many files")
	fixture.withOrigin()
	fixture.makeNamedWorktrees("sparse")
	path := fixture.namedWorktreePath("sparse")
	fixture.git(path, "sparse-checkout", "set", "--no-cone", "/base.txt")
	_, said, code := fixture.namedWorktree(fixture.repository, "remove", "sparse")
	fixture.standsAfter("sparse", true, said)
	refusal := ""
	for line := range strings.SplitSeq(said, "\n") {
		if strings.Contains(line, "left_out/") {
			refusal += line + "\n"
		}
	}
	if code != 2 || strings.Count(refusal, "\n") != 1 || strings.Count(refusal, "left_out/") != 1 ||
		!strings.Contains(refusal, "40 files, first left_out/00.txt (skip-worktree)") ||
		!strings.Contains(refusal, "sparse-checkout disable has git see them all again") {
		test.Errorf("removing a sparse checkout exited %d, want 2 and one line for its 40 files:\n%s", code, said)
	}
	fixture.git(path, "sparse-checkout", "disable")
	_, said, code = fixture.namedWorktree(fixture.repository, "remove", "sparse")
	if code != 0 {
		test.Errorf("removing it once it is whole exited %d:\n%s", code, said)
	}
	fixture.standsAfter("sparse", false, said)
}

// The mark steward puts on a submodule's place while it is a link keeps no worktree: one that is landed and idle, its
// library a link to the shared checkout and marked, is retired by a make, and another is moved, then removed.
func TestTheMarkOnALinkedSubmoduleKeepsNoWorktree(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.pinLibrary()
	fixture.withOrigin()
	fixture.makeNamedWorktrees("idle", "used")
	for _, name := range []string{"idle", "used"} {
		if marked := fixture.git(fixture.namedWorktreePath(name), "ls-files", "-v", "library"); marked != "S library" {
			test.Fatalf("the linked library of %s reads %q, not marked, so this shows nothing", name, marked)
		}
	}
	fixture.ageWorktree(fixture.namedWorktreePath("idle"), 3*time.Hour)
	for _, arguments := range [][]string{{"new"}, {"used"}, {"remove", "used"}} {
		if _, said, code := fixture.namedWorktree(fixture.repository, arguments...); code != 0 {
			test.Errorf("steward worktree %v exited %d:\n%s", arguments, code, said)
		}
	}
	fixture.standsAfter("idle", false, fixture.swept())
	fixture.standsAfter("used", false, "")
}

// keepsOnEveryRoad fails the test unless the named worktree stands after a make whose sweep finds it idle, a removal,
// and a move with a copy of its own of the submodule and without, the last three refused with each of parts. The log
// says that the sweep left it.
func (fixture *repositoryFixture) keepsOnEveryRoad(name string, parts ...string) {
	fixture.test.Helper()
	fixture.ageWorktree(fixture.namedWorktreePath(name), 3*time.Hour)
	_, said, code := fixture.namedWorktree(fixture.repository, "beside_"+name)
	if code != 0 {
		fixture.test.Errorf("making a worktree beside it exited %d:\n%s", code, said)
	}
	log := fixture.swept()
	fixture.standsAfter(name, true, log)
	if !strings.Contains(log, worktreePrefix+name) {
		fixture.test.Errorf("the log doesn't say the sweep left %s, so it may never have been judged:\n%s", name, log)
	}
	for _, arguments := range [][]string{{"remove", name}, {name}, {name, withTypeScriptFlag}} {
		_, said, code := fixture.namedWorktree(fixture.repository, arguments...)
		fixture.standsAfter(name, true, said)
		for _, part := range parts {
			if code != 2 || !strings.Contains(said, part) {
				fixture.test.Errorf("steward worktree %v exited %d, want 2 saying %q:\n%s", arguments, code, part, said)
			}
		}
	}
}

// The same mark on a submodule that is a copy of its own is no mark of steward's, and is refused as any other flagged
// file is, on every road. With it cleared as the refusal says, the worktree is removed.
func TestTheMarkOnASubmodulesOwnCopyIsRefused(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.pinLibrary()
	fixture.withOrigin()
	if _, said, code := fixture.namedWorktree(fixture.repository, "copied", withTypeScriptFlag); code != 0 {
		test.Fatalf("making the worktree exited %d:\n%s", code, said)
	}
	path := fixture.namedWorktreePath("copied")
	fixture.git(path, "update-index", "--skip-worktree", "library")
	fixture.keepsOnEveryRoad("copied", "git was told to pass by changes to library (skip-worktree)",
		" update-index --no-skip-worktree 'library' has git see it again")
	fixture.git(path, "update-index", "--no-skip-worktree", "library")
	_, said, code := fixture.namedWorktree(fixture.repository, "remove", "copied")
	if code != 0 {
		test.Errorf("removing it with the mark cleared exited %d:\n%s", code, said)
	}
	fixture.standsAfter("copied", false, said)
}

// A submodule's own copy at another commit than its pin is a change to the pin nobody committed. The worktree's status
// leaves submodules out, and one marked hides it from any status, so it is refused by both commits, marked or not, on
// every road, and removed once the copy is back at its pin.
func TestACopyAtAnotherCommitThanItsPinIsRefused(test *testing.T) {
	test.Parallel()
	for name, marked := range map[string]bool{"marked": true, "unmarked": false} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture := newRepositoryFixture(test)
			fixture.pinLibrary()
			fixture.withOrigin()
			if _, said, code := fixture.namedWorktree(fixture.repository, "moved", withTypeScriptFlag); code != 0 {
				test.Fatalf("making the worktree exited %d:\n%s", code, said)
			}
			path := fixture.namedWorktreePath("moved")
			copied := filepath.Join(path, "library")
			pin := fixture.git(copied, "rev-parse", "HEAD")
			fixture.git(copied, "checkout", "-q", "--detach", "HEAD~1")
			held := fixture.git(copied, "rev-parse", "HEAD")
			if marked {
				fixture.git(path, "update-index", "--skip-worktree", "library")
				if status := fixture.git(path, "status", "--porcelain", "--ignore-submodules=none"); status != "" {
					test.Fatalf("git shows the copy's commit under the mark, so this shows nothing: %s", status)
				}
			}
			fixture.keepsOnEveryRoad("moved", "library is at "+shortCommit(held)+", not its pin "+shortCommit(pin))
			if now := fixture.git(copied, "rev-parse", "HEAD"); now != held {
				test.Errorf("the copy was moved to %s from %s", now, held)
			}
			fixture.git(copied, "checkout", "-q", "--detach", pin)
			fixture.git(path, "update-index", "--no-skip-worktree", "library")
			_, said, code := fixture.namedWorktree(fixture.repository, "remove", "moved")
			if code != 0 {
				test.Errorf("removing it with the copy back at its pin exited %d:\n%s", code, said)
			}
			fixture.standsAfter("moved", false, said)
		})
	}
}

// Where git can't list which files it passes by, nobody can say what a clean status hides, so every road leaves the
// worktree standing: here a git standing in for the machine's fails that one listing.
func TestFlagsThatCantBeReadKeepTheWorktree(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	fixture.makeNamedWorktrees("clean")
	fixture.ageWorktree(fixture.namedWorktreePath("clean"), 3*time.Hour)
	whole := fixture.environment
	fixture.standInGit("\"ls-files -v\"*) echo 'the index is locked away' >&2; exit 1 ;;")
	for _, road := range []struct {
		arguments []string
		code      int
	}{{[]string{"new"}, 0}, {[]string{"remove", "clean"}, 2}, {[]string{"clean"}, 2}} {
		_, said, code := fixture.namedWorktree(fixture.repository, road.arguments...)
		said += fixture.swept()
		fixture.standsAfter("clean", true, said)
		if code != road.code {
			test.Errorf("steward worktree %v exited %d, want %d:\n%s", road.arguments, code, road.code, said)
		}
		if !strings.Contains(said, "which files git was told to pass by can't be read") {
			test.Errorf("steward worktree %v doesn't say what can't be read:\n%s", road.arguments, said)
		}
	}
	fixture.environment = whole
	_, said, code := fixture.namedWorktree(fixture.repository, "remove", "clean")
	if code != 0 {
		test.Errorf("removing it once the flags are read exited %d:\n%s", code, said)
	}
	fixture.standsAfter("clean", false, said)
}

// The step that moves a worktree's own copy of a submodule, or finds it clean to be taken back to the shared checkout,
// looks for itself, right before git does either, whatever was found before it.
//
// Not parallel: moveCopiedSubmodule writes the package-wide streams when it moves one.
func TestACopyIsLookedAtAgainRightBeforeItMoves(test *testing.T) {
	fixture := newRepositoryFixture(test)
	fixture.pinLibrary()
	fixture.withOrigin()
	if _, said, code := fixture.namedWorktree(fixture.repository, "edited", withTypeScriptFlag); code != 0 {
		test.Fatalf("making the worktree exited %d:\n%s", code, said)
	}
	directory := filepath.Join(fixture.namedWorktreePath("edited"), "library")
	fixture.hideEdit(directory, "skip-worktree", "first.txt")
	link := project.Gitlink{Path: "library", Pin: fixture.git(directory, "rev-parse", "HEAD")}
	movedError := moveCopiedSubmodule(filepath.Join(fixture.repository, ".git", "modules", "library"), directory, link)
	if movedError == nil || !strings.Contains(movedError.Error(), "changes to first.txt (skip-worktree)") {
		test.Errorf("a copy holding a hidden edit is let go with %v, want it refused by its file and flag", movedError)
	}
}
