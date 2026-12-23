package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/go_language/project"
)

// steward worktree: one worktree per name at a path that stays, moved between units of work with git, so
// Go's test cache keeps its hits.
//
// Go's test cache keys every file a test opens on its path, size, mode and modification time, not its
// content (hashOpen in cmd/go's test.go). The team made a fresh worktree for each unit of work, so nearly
// every test result missed: a fresh worktree's first fast run took 65s and 293 CPU-s with 45 of 95 packages
// cached, and a reused one moved to the new commit with git took 28s and 132 CPU-s with 79 cached. git
// rewrites only the files that changed and leaves every other file's modification time alone. Recreating a
// worktree at the same path is no better than a fresh one, since every file it writes is new.
//
// So a name is a hand's, not a member's: a lead fanning out several hands at once gives each its own, such
// as system_cohere_tools_1, and each keeps its worktree from one unit of work to the next. Moving one never
// loses work: it refuses a tree with changes or with commits origin/main does not hold, and moves with git
// switch, never with a reset, a stash, a clean or a remove and re-add. remove retires one under the same
// refusals.
//
// Every worktree is checked out at origin/main, fetched first, not at the checkout of main's own branch main: main
// moves only through GitHub's merge queue, so nothing advances the local branch, and on Nov 30 two hands got
// worktrees 395 commits behind origin's, one of them missing the test it came to change.
//
// It runs only git, so it takes no pool token.

// worktreeNamePattern is what a worktree's name may be: it becomes part of a directory's name.
var worktreeNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// worktreePrefix begins the directory name of every named worktree, beside the checkout of main.
const worktreePrefix = "cohere-wt-"

// originMain is where the fetch before every act leaves origin's main, and so the base every worktree is checked
// out at and every check of landed work reads.
const originMain = "refs/remotes/origin/main"

// removeSubcommand retires a named worktree, so it is not a name one may have.
const removeSubcommand = "remove"

// worktreeUsage is said with every refusal of the verb's arguments.
const worktreeUsage = "usage: steward worktree <name> [--branch <branch>] [" + withTypeScriptFlag + "]\n" +
	"       steward worktree remove <name>\n" +
	"       steward worktree archive <name>\n" +
	"       steward worktree list [<name>]\n" +
	"       steward worktree keep <name> <reason> | keep <name> " + keepEndFlag + "\n" +
	"A name is per hand, not per member: a lead fanning out several hands at once gives each its own, " +
	"such as system_cohere_tools_1. Its submodules are links to one read-only checkout for each pin, shared by every " +
	"worktree; " + withTypeScriptFlag + " gives it copies of its own, writable, for a change to the TypeScript fork, " +
	"and a move without it takes a clean copy back to the shared checkout."

// namedWorktree makes the named worktree at origin/main, or moves it there, and prints its path as the only
// line on standard output, so a caller can cd to it. With --branch it then starts that branch in it.
func namedWorktree(arguments []string) int {
	if len(arguments) > 0 && arguments[0] == removeSubcommand {
		return removeNamedWorktree(arguments[1:])
	}
	if len(arguments) > 0 && arguments[0] == listSubcommand {
		return listNamedWorktrees(arguments[1:])
	}
	if len(arguments) > 0 && arguments[0] == archiveSubcommand {
		return archiveNamedWorktree(arguments[1:])
	}
	if len(arguments) > 0 && arguments[0] == keepSubcommand {
		return keepNamedWorktree(arguments[1:])
	}
	name, branch, branchGiven, own := "", "", false, false
	for index := 0; index < len(arguments); index++ {
		argument := arguments[index]
		switch {
		case argument == withTypeScriptFlag:
			own = true
		case argument == "--branch" && index+1 < len(arguments):
			index++
			branch, branchGiven = arguments[index], true
		case strings.HasPrefix(argument, "--branch="):
			branch, branchGiven = strings.TrimPrefix(argument, "--branch="), true
		case name == "" && !strings.HasPrefix(argument, "-"):
			name = argument
		default:
			fmt.Fprintf(streams.Errors, "steward: worktree does not take %q\n%s\n", argument, worktreeUsage)
			return 2
		}
	}
	if checkWorktreeNameError := checkWorktreeName(name); checkWorktreeNameError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n%s\n", checkWorktreeNameError, worktreeUsage)
		return 2
	}
	// A branch that began with a dash would reach git switch as a flag.
	if branchGiven && (branch == "" || strings.HasPrefix(branch, "-")) {
		fmt.Fprintf(
			streams.Errors,
			"steward: --branch takes a branch name, and %q is not one\n%s\n",
			branch,
			worktreeUsage,
		)
		return 2
	}
	mainCheckout, path, code := namedWorktreePath(name)
	if code != 0 {
		return code
	}
	if code := checkSharedSubmodules(mainCheckout); code != 0 {
		return code
	}
	base, code := fetchOriginMain(mainCheckout)
	if code != 0 {
		return code
	}

	if _, statError := os.Lstat(path); errors.Is(statError, fs.ErrNotExist) {
		// An archive that can't be read stops this: a new worktree in its place would hide it.
		stored, archived, archiveError := latestArchive(name)
		if archiveError != nil {
			fmt.Fprintf(streams.Errors, "steward: reading the archives of %s: %v\n", name, archiveError)
			return 1
		}
		if archived && branchGiven {
			fmt.Fprintf(streams.Errors, "steward: %s is archived, and coming back it holds the commits it had, so it "+
				"takes no --branch; bring it back with steward worktree %s, then start a branch in it\n", name, name)
			return 2
		}
		// A worktree made or brought back is one more on the machine, so the landed and idle are retired first, and the
		// ceiling holds (#51bjpvt). A move adds none.
		if code := checkWorktreeCeiling(mainCheckout, base, path); code != 0 {
			return code
		}
		if archived {
			if code := restoreNamedWorktree(mainCheckout, path, stored, own); code != 0 {
				return code
			}
		} else if code := createNamedWorktree(mainCheckout, path, base, own); code != 0 {
			return code
		}
	} else if statError != nil {
		fmt.Fprintf(streams.Errors, "steward: reading %s: %v\n", path, statError)
		return 1
	} else if code := moveNamedWorktree(mainCheckout, path, base, own); code != 0 {
		return code
	}
	retireUnlinkedSharedSubmodules(mainCheckout, path)

	if branch != "" {
		if output, gitCombinedError := gitCombined(path, "switch", "-c", branch); gitCombinedError != nil {
			fmt.Fprintf(
				streams.Errors,
				"steward: starting branch %s in %s: %v\n%s\n",
				branch,
				path,
				gitCombinedError,
				output,
			)
			return 1
		}
		fmt.Fprintf(streams.Errors, "steward: %s is on a new branch %s\n", path, branch)
	}
	// Its notes first, as they were when each print went out at once, then the path a caller reads.
	streams.Show(streams.Errors)
	fmt.Fprintln(streams.Output, path)
	return 0
}

// checkWorktreeName refuses a name that can't be a worktree's.
func checkWorktreeName(name string) error {
	if name == removeSubcommand || name == listSubcommand || name == keepSubcommand ||
		name == archiveSubcommand {
		return fmt.Errorf("%q can't be a worktree's name: it is a subcommand of steward worktree", name)
	}
	if !worktreeNamePattern.MatchString(name) {
		return fmt.Errorf("%q can't be a worktree's name: a name is lowercase letters, digits, _ and -, "+
			"beginning with a letter or a digit (%s)", name, worktreeNamePattern)
	}
	return nil
}

// namedWorktreePath finds the checkout of main of the repository holding the working directory, and the
// named worktree's path beside it. A nonzero code is the exit code of a failure it has said.
func namedWorktreePath(name string) (string, string, int) {
	top, gitOutputError := gitOutput("", "rev-parse", "--show-toplevel")
	if gitOutputError != nil {
		fmt.Fprintf(streams.Errors, "steward: worktree runs inside a checkout of cohere: %v\n", gitOutputError)
		return "", "", 2
	}
	mainCheckout, checkoutOfMainError := checkoutOfMain(top)
	if checkoutOfMainError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", checkoutOfMainError)
		return "", "", 1
	}
	return mainCheckout, filepath.Join(filepath.Dir(mainCheckout), worktreePrefix+name), 0
}

// checkoutOfMain is the worktree that has main checked out, beside which every named worktree is made and from whose
// submodule repositories each copies its own submodules (copySubmodules).
func checkoutOfMain(worktree string) (string, error) {
	common, commonError := commonGitDirectory(worktree)
	if commonError != nil {
		return "", commonError
	}
	listing, gitOutputError := registeredGitOutput(common, worktree, "worktree", "list", "--porcelain")
	if gitOutputError != nil {
		return "", fmt.Errorf("listing the repository's worktrees: %w", gitOutputError)
	}
	path := ""
	for _, line := range strings.Split(listing, "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			path = strings.TrimPrefix(line, "worktree ")
		case line == "branch refs/heads/main":
			return path, nil
		}
	}
	return "", errors.New("no worktree of this repository has main checked out, so there is no checkout of main to " +
		"make a worktree beside")
}

// fetchOriginMain fetches origin's main in the checkout of main and returns the commit it is at, the base the
// act checks a worktree out at and checks landed work against. Every step after names that commit, not the ref, so
// another hand's fetch moving origin/main midway can't split a check from the switch it cleared. A fetch that
// fails is refused in git's words: a worktree checked out at a base that may be stale is what this verb exists to stop.
// A nonzero code is the exit code of a failure it has said.
func fetchOriginMain(mainCheckout string) (string, int) {
	common, commonError := commonGitDirectory(mainCheckout)
	if commonError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", commonError)
		return "", 1
	}
	// Submodules are not fetched here: copySubmodules fetches a submodule's pin into its repository only when it
	// copies or moves that submodule and the repository lacks it. The refspec is spelled out so origin/main moves
	// even where the remote's configuration names none. A fetch reads every worktree the repository registers, so it
	// holds them.
	if output, gitCombinedError := registeredGitCombined(
		common,
		mainCheckout,
		"-c",
		"fetch.recurseSubmodules=false",
		"fetch",
		"origin",
		"+refs/heads/main:"+originMain,
	); gitCombinedError != nil {
		fmt.Fprintf(
			streams.Errors,
			"steward: fetching origin's main in %s: %v\n%s\norigin/main may be stale, so this goes no further\n",
			mainCheckout,
			gitCombinedError,
			output,
		)
		return "", 1
	}
	base, gitOutputError := gitOutput(mainCheckout, "rev-parse", "--verify", originMain+"^{commit}")
	if gitOutputError != nil {
		fmt.Fprintf(streams.Errors, "steward: reading origin/main after fetching it: %v\n", gitOutputError)
		return "", 1
	}
	return base, 0
}

// createNamedWorktree adds a worktree at base, origin/main's commit, each of its submodules at the pin it names, linked
// to the shared checkout or, when own, copied (copySubmodules).
func createNamedWorktree(mainCheckout string, path string, base string, own bool) int {
	common, commonError := commonGitDirectory(mainCheckout)
	if commonError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", commonError)
		return 1
	}
	if output, gitCombinedError := addRegisteredWorktree(common, mainCheckout, nil, path, base,
		false); gitCombinedError != nil {
		fmt.Fprintf(streams.Errors, "steward: adding a worktree at %s: %v\n%s\n", path, gitCombinedError, output)
		return 1
	}
	// Marked before anything else can fail, so every worktree steward made counts toward the machine's ceiling.
	if markError := markWorktree(path, stewardMadeMarker); markError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", markError)
		return 1
	}
	if copySubmodulesError := copySubmodules(mainCheckout, path, own); copySubmodulesError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", copySubmodulesError)
		return 1
	}
	// Ignored: head only names the commit in the line below; the worktree is made either way.
	head, _ := gitOutput(path, "rev-parse", "HEAD")
	fmt.Fprintf(streams.Errors, "steward: created %s at origin/main, %s\n", path, shortCommit(head))
	return 0
}

// moveNamedWorktree moves an existing worktree to base, origin/main's commit, with git switch, which rewrites
// only the files that differ, so every other file keeps the modification time Go's test cache keyed it on. It
// refuses, changing nothing, a tree a move would lose work from. Its submodules are linked to the shared checkouts or,
// when own, copied, whichever they were before (copySubmodules).
func moveNamedWorktree(mainCheckout string, path string, base string, own bool) int {
	if code := checkWorktreeHoldsNoWork(mainCheckout, path, base, "moving"); code != 0 {
		return code
	}
	if settleError := settleStanding(path); settleError != nil {
		fmt.Fprintf(streams.Errors, "steward: not moving %s: settling its archives: %v\n", path, settleError)
		return 2
	}
	before, gitOutputError := gitOutput(path, "rev-parse", "HEAD")
	if gitOutputError != nil {
		fmt.Fprintf(streams.Errors, "steward: reading %s's head: %v\n", path, gitOutputError)
		return 1
	}
	if output, gitCombinedError := gitCombined(path, "switch", "--detach", base); gitCombinedError != nil {
		fmt.Fprintf(streams.Errors, "steward: moving %s to origin/main: %v\n%s\n", path, gitCombinedError, output)
		return 1
	}
	// git leaves a submodule's checkout where it was when the move changes its pin, and adds an empty directory for
	// a submodule origin/main gained, so each is linked or copied at the pin the worktree now names.
	if copySubmodulesError := copySubmodules(mainCheckout, path, own); copySubmodulesError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", copySubmodulesError)
		return 1
	}
	after, gitOutputError := gitOutput(path, "rev-parse", "HEAD")
	if gitOutputError != nil {
		fmt.Fprintf(streams.Errors, "steward: reading %s's head: %v\n", path, gitOutputError)
		return 1
	}
	changed, gitOutputError := gitOutput(path, "diff", "--name-only", before, after)
	if gitOutputError != nil {
		fmt.Fprintf(streams.Errors, "steward: listing the files the move changed: %v\n", gitOutputError)
		return 1
	}
	count := 0
	if changed != "" {
		count = len(strings.Split(changed, "\n"))
	}
	files := "files"
	if count == 1 {
		files = "file"
	}
	fmt.Fprintf(
		streams.Errors,
		"steward: moved %s from %s to origin/main, %s, %d %s changed\n",
		path,
		shortCommit(before),
		shortCommit(after),
		count,
		files,
	)
	return 0
}

// checkWorktreeHoldsNoWork refuses, saying what it found, a path that is not a worktree of the repository
// besides the checkout of main, or one with changes or untracked files, or with commits base, origin/main's
// commit, does not hold: what a move or a removal would lose. doing names the act refused. A nonzero code is
// the exit code of a refusal or a failure it has said.
func checkWorktreeHoldsNoWork(mainCheckout string, path string, base string, doing string) int {
	registered, isWorktreeOfError := isWorktreeOf(mainCheckout, path)
	if isWorktreeOfError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", isWorktreeOfError)
		return 1
	}
	if !registered {
		fmt.Fprintf(streams.Errors, "steward: %s exists and is not a worktree of %s's repository, so it is not %s "+
			"it; move it aside or pick another name\n", path, mainCheckout, doing)
		return 2
	}
	// First, since a worktree that holds only part of its draft can read clean, and at main.
	if wholeError := checkWhole(mainCheckout, path); wholeError != nil {
		fmt.Fprintf(streams.Errors, "steward: not %s it: %v\n", doing, wholeError)
		return 2
	}
	// Submodules are left out, since git status refuses a worktree whose submodule is a symlink, as the team
	// makes them. Untracked files count: they are work, and a removal would take them.
	// Without optional locks git leaves the index as it is, so a look here is never read as a touch (touchedSince).
	changes, gitOutputError := gitOutput(path, "--no-optional-locks", "status", "--porcelain",
		"--ignore-submodules=all")
	if gitOutputError != nil {
		fmt.Fprintf(streams.Errors, "steward: reading %s's status: %v\n", path, gitOutputError)
		return 1
	}
	if changes != "" {
		fmt.Fprintf(streams.Errors, "steward: %s has changes or untracked files, so it is not %s it; commit them "+
			"or take them out:\n%s\n", path, doing, changes)
		return 2
	}
	if code := checkCopiedSubmodulesHoldNoWork(mainCheckout, path, doing); code != 0 {
		return code
	}
	unlanded, gitOutputError := unlandedCommits(path, base)
	if gitOutputError != nil {
		fmt.Fprintf(
			streams.Errors,
			"steward: reading %s's commits that origin/main does not hold: %v\n",
			path,
			gitOutputError,
		)
		return 1
	}
	if unlanded != "" {
		fmt.Fprintf(streams.Errors, "steward: %s holds commits that origin/main does not, so it is not %s it; "+
			"land them through a pull request in GitHub's merge queue, or keep them on a branch in another "+
			"worktree:\n%s\n", path, doing, unlanded)
		return 2
	}
	// Last, since only a worktree everything above let go is about to go: a status that reads clean leaves out an edit
	// git was told to pass by.
	if passedByError := checkNothingPassedBy(path); passedByError != nil {
		fmt.Fprintf(streams.Errors, "steward: not %s %s: %v\n", doing, path, passedByError)
		return 2
	}
	return 0
}

// checkCopiedSubmodulesHoldNoWork refuses, as checkWorktreeHoldsNoWork does for the worktree itself, a worktree whose
// copied submodule checkout (copySubmodules) holds changes or untracked files, or commits no ref holds, or is at
// another commit than its pin: the status above leaves submodules out, and a move would carry the submodule to a new
// pin under them, a removal would take them. Read before anything moves, so a refusal changes nothing. A nonzero code
// is the exit code of a refusal or a failure it has said.
func checkCopiedSubmodulesHoldNoWork(mainCheckout string, path string, doing string) int {
	links, gitlinksOfError := project.GitlinksOf(path)
	if gitlinksOfError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", gitlinksOfError)
		return 1
	}
	repositories, repositoriesError := submoduleRepositories(mainCheckout, path)
	if repositoriesError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", repositoriesError)
		return 1
	}
	for _, link := range links {
		directory := filepath.Join(path, link.Path)
		if fileInformation, statError := os.Lstat(directory); statError != nil || !fileInformation.IsDir() {
			continue
		}
		repository, named := repositories[link.Path]
		if !named {
			continue
		}
		if copied, isCopiedFromError := isCopiedFrom(repository, directory); isCopiedFromError != nil || !copied {
			continue
		}
		changes, gitOutputError := gitOutput(directory, "--no-optional-locks", "status", "--porcelain")
		if gitOutputError != nil {
			fmt.Fprintf(streams.Errors, "steward: reading %s's status: %v\n", directory, gitOutputError)
			return 1
		}
		if changes != "" {
			fmt.Fprintf(
				streams.Errors,
				"steward: %s's submodule %s has changes or untracked files, so it is not %s "+
					"it; commit them or take them out:\n%s\n",
				path,
				link.Path,
				doing,
				changes,
			)
			return 2
		}
		// A commit made in the copy, on its detached head and never pushed, reads clean to both status reads, and git's
		// own `worktree remove` passes it, so a removal would leave it reachable from nothing. The copy's repository is
		// the one in the checkout of main's git directory, so its branches, remote branches and tags are every place
		// such a commit could be kept. The pin is left out too: submoduleHoldsPin fetches a pin by its hash, under no
		// ref, and a copy at its pin holds nothing of its own.
		unpushed, gitOutputError := gitOutput(directory, "log", "--oneline", "HEAD", "--not", link.Pin, "--branches",
			"--remotes", "--tags")
		if gitOutputError != nil {
			fmt.Fprintf(streams.Errors, "steward: reading %s's commits no branch holds: %v\n", directory,
				gitOutputError)
			return 1
		}
		if unpushed != "" {
			fmt.Fprintf(streams.Errors, "steward: %s's submodule %s holds commits no branch, remote branch or tag "+
				"holds, so it is not %s it; push them to a branch of the submodule's origin, or keep them on a "+
				"branch:\n%s\n", path, link.Path, doing, unpushed)
			return 2
		}
		// A copy at another commit than the pin is a change to the pin nobody has committed. The commit is kept by some
		// ref, and which one it was is kept nowhere but here, where a removal and a move to the pin both take it.
		held, heldError := gitOutput(directory, "rev-parse", "HEAD")
		if heldError != nil {
			fmt.Fprintf(streams.Errors, "steward: reading %s's head: %v\n", directory, heldError)
			return 1
		}
		if held != link.Pin {
			fmt.Fprintf(streams.Errors, "steward: %s's submodule %s is at %s, not its pin %s, so it is not %s it; "+
				"commit the pin it is to have, or take it back with git -C %s checkout --detach %s\n", path, link.Path,
				shortCommit(held), shortCommit(link.Pin), doing, shellQuoted(directory), link.Pin)
			return 2
		}
		if passedByError := checkNothingPassedBy(directory); passedByError != nil {
			fmt.Fprintf(streams.Errors, "steward: not %s %s, for its submodule %s: %v\n", doing, path, link.Path,
				passedByError)
			return 2
		}
	}
	return 0
}

// isWorktreeOf reports whether path is one of the repository's worktrees other than the checkout of main.
// Both sides are compared with symlinks resolved, since git may record a path through /private where the
// caller's has /tmp.
func isWorktreeOf(mainCheckout string, path string) (bool, error) {
	common, commonError := commonGitDirectory(mainCheckout)
	if commonError != nil {
		return false, commonError
	}
	listing, gitOutputError := registeredGitOutput(common, mainCheckout, "worktree", "list", "--porcelain")
	if gitOutputError != nil {
		return false, fmt.Errorf("listing the repository's worktrees: %w", gitOutputError)
	}
	resolved, resolveSymlinksError := filepath.EvalSymlinks(path)
	if resolveSymlinksError != nil {
		return false, resolveSymlinksError
	}
	if resolvedMain, resolveSymlinksError := filepath.EvalSymlinks(
		mainCheckout,
	); resolveSymlinksError == nil && resolvedMain == resolved {
		return false, nil
	}
	return slices.ContainsFunc(listedWorktrees(listing), func(listed string) bool {
		return sameResolvedPath(listed, resolved)
	}), nil
}

// isCopiedFrom reports whether path is a linked worktree of repository, a submodule's repository in the checkout of
// main's git directory (submoduleRepositories): one it lists besides its own checkout, the first it lists. It is
// asked of the repository by its git directory, so it reads the same wherever the checkout of main holds the
// submodule. Both sides are compared with symlinks resolved, as isWorktreeOf compares them.
func isCopiedFrom(repository string, path string) (bool, error) {
	listing, gitOutputError := registeredGitOutput(repository, "", "--git-dir="+repository, "worktree", "list",
		"--porcelain")
	if gitOutputError != nil {
		return false, fmt.Errorf("listing the worktrees of %s: %w", repository, gitOutputError)
	}
	resolved, resolveSymlinksError := filepath.EvalSymlinks(path)
	if resolveSymlinksError != nil {
		return false, resolveSymlinksError
	}
	listed := listedWorktrees(listing)
	if len(listed) == 0 {
		return false, nil
	}
	return slices.ContainsFunc(listed[1:], func(linked string) bool {
		return sameResolvedPath(linked, resolved)
	}), nil
}

// listedWorktrees is each worktree's path in what `git worktree list --porcelain` printed, in its order, the
// repository's own checkout first.
func listedWorktrees(listing string) []string {
	paths := []string{}
	for _, line := range strings.Split(listing, "\n") {
		if listed, isWorktree := strings.CutPrefix(line, "worktree "); isWorktree {
			paths = append(paths, listed)
		}
	}
	return paths
}

// sameResolvedPath reports whether listed, with its symlinks resolved, is resolved, a path already resolved. A listed
// path that no longer resolves names nothing on disk, so it is no match.
func sameResolvedPath(listed string, resolved string) bool {
	resolvedListed, resolveSymlinksError := filepath.EvalSymlinks(listed)
	return resolveSymlinksError == nil && resolvedListed == resolved
}

// submoduleRepositories is the repository each of the worktree's submodules is copied from, by the path its gitlink
// sits at: the submodule's repository in the checkout of main's git directory, `<common directory>/modules/<name>`,
// the name read for that path from the worktree's own `.gitmodules`. The repository is found by the submodule's
// name and never by its path in the checkout of main, since the worktree's commit may hold a submodule at a path
// the checkout of main, at an older main, doesn't: the compiler at libraries/typescript_go where the checkout of main
// holds it at TypeScript. A worktree with no `.gitmodules` has none. A name git would refuse as a submodule's,
// one that could climb out of modules/, is refused, as is a path two sections name.
func submoduleRepositories(mainCheckout string, worktree string) (map[string]string, error) {
	repositories := map[string]string{}
	if _, statError := os.Lstat(filepath.Join(worktree, ".gitmodules")); errors.Is(statError, fs.ErrNotExist) {
		return repositories, nil
	} else if statError != nil {
		return nil, fmt.Errorf("reading %s's .gitmodules: %w", worktree, statError)
	}
	common, gitOutputError := gitOutput(mainCheckout, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if gitOutputError != nil {
		return nil, fmt.Errorf("reading the git directory of %s: %w", mainCheckout, gitOutputError)
	}
	listing, gitOutputError := gitOutput(worktree, "config", "--file", ".gitmodules", "-z", "--get-regexp",
		`^submodule\..*\.path$`)
	var exited *exec.ExitError
	// git config exits 1 when no key matches: a .gitmodules naming no submodule's path.
	if errors.As(gitOutputError, &exited) && exited.ExitCode() == 1 {
		return repositories, nil
	}
	if gitOutputError != nil {
		return nil, fmt.Errorf("reading the submodules %s's .gitmodules names: %w", worktree, gitOutputError)
	}
	names := map[string]string{}
	for entry := range strings.SplitSeq(listing, "\x00") {
		key, path, isEntry := strings.Cut(entry, "\n")
		if !isEntry {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(key, "submodule."), ".path")
		path = strings.TrimSuffix(path, "/")
		if !filepath.IsLocal(name) || slices.Contains(strings.Split(name, "/"), "..") {
			return nil, fmt.Errorf("%s's .gitmodules names a submodule %q, a name that could reach outside the "+
				"modules of %s", worktree, name, common)
		}
		if other, named := names[path]; named && other != name {
			return nil, fmt.Errorf("%s's .gitmodules names two submodules at %s, %q and %q", worktree, path, other,
				name)
		}
		names[path] = name
		repositories[path] = filepath.Join(common, "modules", filepath.FromSlash(name))
	}
	return repositories, nil
}

// copySubmodules gives each of the worktree's submodules the checkout at the commit the worktree's gitlink pins: a link
// to the shared, read-only checkout of that pin (linkSharedSubmodule, #51bjpvt), or, when own, a checkout of its own,
// a detached worktree of the submodule's repository in the checkout of main's git directory, found by the
// submodule's name (submoduleRepositories), which holds every object, so nothing is cloned again (#18dtbfz). What a
// worktree's submodule holds, and the path it sits at, never depend on what the checkout of main holds now: a
// worktree linked to the checkout of main's submodule built against a compiler its own commit didn't pin once main
// moved the pin, and one found by its path would find nothing once main moved the path.
//
// How each submodule is copied depends on what is at its path. An empty directory, which git leaves for a submodule it
// doesn't check out, is replaced by the link or the copied checkout. A link already to the shared checkout of the pin
// is kept, and any other link is replaced, going as a link, never what it points to. A checkout already copied is kept
// as the worktree's own and moved to the pin when the move changed it, git rewriting only the files that differ, and
// is refused, changing nothing, when it holds changes or files git doesn't track, since moving it would carry or bury
// them; asked for no copy, a clean copied checkout is retired and linked in its place. A pin the submodule
// repository doesn't hold yet is fetched into it from its own origin first. Anything else at the path is the
// worktree's own, and refused.
func copySubmodules(mainCheckout string, worktree string, own bool) error {
	links, gitlinksOfError := project.GitlinksOf(worktree)
	if gitlinksOfError != nil {
		return gitlinksOfError
	}
	repositories, repositoriesError := submoduleRepositories(mainCheckout, worktree)
	if repositoriesError != nil {
		return repositoriesError
	}
	for _, link := range links {
		repository, named := repositories[link.Path]
		if !named {
			return fmt.Errorf("%s's .gitmodules names no submodule at %s, so there is no repository to copy it from",
				worktree, link.Path)
		}
		if copyError := copyWorktreeSubmodule(repository, worktree, link, own); copyError != nil {
			return copyError
		}
		if markError := markLinkedSubmodule(worktree, link); markError != nil {
			return markError
		}
	}
	return nil
}

// copyWorktreeSubmodule links or, when own, copies one of the worktree's submodules at link's pin from repository, its
// repository in the checkout of main's git directory, as copySubmodules says.
func copyWorktreeSubmodule(repository string, worktree string, link project.Gitlink, own bool) error {
	directory := filepath.Join(worktree, link.Path)
	fileInformation, statError := os.Lstat(directory)
	switch {
	case errors.Is(statError, fs.ErrNotExist):
		// A gitlink git didn't make a directory for: there is no place the worktree reads it at.
		return nil
	case statError != nil:
		return fmt.Errorf("reading %s: %w", directory, statError)
	case fileInformation.Mode()&fs.ModeSymlink != 0:
		if !own {
			if linked, linkedError := linksSharedAt(repository, directory, link); linkedError != nil || linked {
				return linkedError
			}
		}
		// os.Remove of a symlink unlinks the link itself and never follows it.
		if removeError := os.Remove(directory); removeError != nil {
			return fmt.Errorf("taking out %s, a link to another checkout of the submodule: %w", directory,
				removeError)
		}
	case !fileInformation.IsDir():
		return fmt.Errorf("%s's submodule %s is a file, not a directory, so it is not copying it", worktree, link.Path)
	default:
		entries, readDirectoryError := os.ReadDir(directory)
		if readDirectoryError != nil {
			return fmt.Errorf("reading %s: %w", directory, readDirectoryError)
		}
		if len(entries) > 0 {
			if movedError := moveCopiedSubmodule(repository, directory, link); movedError != nil || own {
				return movedError
			}
			// A clean copied checkout the hand didn't ask for, moveCopiedSubmodule's checks passed: retired, and
			// linked in its place.
			if output, gitCombinedError := registeredGitCombined(repository, "", "--git-dir="+repository,
				"worktree", "remove", directory); gitCombinedError != nil {
				return fmt.Errorf("retiring %s's own copy %s for the shared checkout: %w\n%s", worktree, directory,
					gitCombinedError, output)
			}
			fmt.Fprintf(streams.Errors, "steward: retired %s, a copy of its own, for the shared checkout (%s keeps "+
				"one)\n", directory, withTypeScriptFlag)
			return linkSharedSubmodule(repository, directory, link)
		}
		// The directory is empty, so this removes nothing but it.
		if removeError := os.Remove(directory); removeError != nil {
			return fmt.Errorf("making way for %s's submodule %s: %w", worktree, link.Path, removeError)
		}
	}
	if !own {
		return linkSharedSubmodule(repository, directory, link)
	}
	if holdError := submoduleHoldsPin(repository, link); holdError != nil {
		return holdError
	}
	// --force takes the place of a registration the submodule's repository still holds for directory with nothing
	// there: a plain `git worktree remove --force` of a worktree before this one, under the same name, clears the
	// worktree's registration and leaves its copy's, and git then refuses the path as "missing but already
	// registered". directory is this worktree's own and was found empty or taken out above, so the registration is its
	// own too. A detached add names no branch, so --force overrides nothing else.
	if output, gitCombinedError := addRegisteredWorktree(repository, "", []string{"--git-dir=" + repository},
		directory, link.Pin, true); gitCombinedError != nil {
		return fmt.Errorf("copying %s at %s from %s: %w\n%s", directory, shortCommit(link.Pin), repository,
			gitCombinedError, output)
	}
	fmt.Fprintf(streams.Errors, "steward: copied %s at its pin %s, a worktree of %s\n", directory,
		shortCommit(link.Pin), repository)
	return nil
}

// moveCopiedSubmodule moves directory, a submodule checkout the worktree holds, to link's pin, refusing one that isn't
// a worktree of repository, the submodule's repository in the checkout of main's git directory, or that holds changes
// or untracked files.
func moveCopiedSubmodule(repository string, directory string, link project.Gitlink) error {
	copied, isCopiedFromError := isCopiedFrom(repository, directory)
	if isCopiedFromError != nil {
		return isCopiedFromError
	}
	if !copied {
		return fmt.Errorf("%s is checked out, and is not a worktree of %s, so it is not moving it to its pin %s; "+
			"move it aside", directory, repository, shortCommit(link.Pin))
	}
	changes, gitOutputError := gitOutput(directory, "status", "--porcelain")
	if gitOutputError != nil {
		return fmt.Errorf("reading %s's status: %w", directory, gitOutputError)
	}
	if changes != "" {
		return fmt.Errorf("%s has changes or untracked files, so it is not moving it to its pin %s; commit them or "+
			"take them out:\n%s", directory, shortCommit(link.Pin), changes)
	}
	if passedByError := checkNothingPassedBy(directory); passedByError != nil {
		return fmt.Errorf("not moving %s to its pin %s: %w", directory, shortCommit(link.Pin), passedByError)
	}
	held, gitOutputError := gitOutput(directory, "rev-parse", "HEAD")
	if gitOutputError != nil {
		return fmt.Errorf("reading %s's head: %w", directory, gitOutputError)
	}
	if held == link.Pin {
		return nil
	}
	if holdError := submoduleHoldsPin(repository, link); holdError != nil {
		return holdError
	}
	if output, gitCombinedError := gitCombined(directory, "checkout", "--quiet", "--detach",
		link.Pin); gitCombinedError != nil {
		return fmt.Errorf("moving %s to its pin %s: %w\n%s", directory, shortCommit(link.Pin), gitCombinedError,
			output)
	}
	fmt.Fprintf(streams.Errors, "steward: moved %s from %s to its pin %s\n", directory, shortCommit(held),
		shortCommit(link.Pin))
	return nil
}

// submoduleHoldsPin makes sure repository, the submodule's repository in the checkout of main's git directory, holds
// link's pin, fetching it from the submodule's own origin when it doesn't: a pin main moved to is one the checkout
// of main, at an older main, never fetched. A fetch adds objects and moves no checkout, so the checkout of main's
// submodule stays where it is.
func submoduleHoldsPin(repository string, link project.Gitlink) error {
	information, statError := os.Stat(repository)
	if statError != nil {
		return fmt.Errorf("the checkout of main's git directory holds no repository at %s to copy the submodule %s "+
			"from: %w", repository, link.Path, statError)
	}
	if !information.IsDir() {
		return fmt.Errorf("%s, where the checkout of main's git directory would hold the submodule %s's repository, "+
			"is no directory", repository, link.Path)
	}
	if _, gitOutputError := gitOutput("", "--git-dir="+repository, "cat-file", "-e",
		link.Pin+"^{commit}"); gitOutputError == nil {
		return nil
	}
	if output, gitCombinedError := registeredGitCombined(repository, "", "--git-dir="+repository, "fetch", "--quiet",
		"origin", link.Pin); gitCombinedError != nil {
		return fmt.Errorf("%s holds no %s, the pin, and fetching it from its origin failed: %w\n%s", repository,
			shortCommit(link.Pin), gitCombinedError, output)
	}
	fmt.Fprintf(streams.Errors, "steward: fetched %s's pin %s into %s\n", link.Path, shortCommit(link.Pin),
		repository)
	return nil
}

// removeNamedWorktree retires a named worktree, refusing as a move does, and changing nothing when it does.
func removeNamedWorktree(arguments []string) int {
	if len(arguments) != 1 {
		fmt.Fprintf(streams.Errors, "steward: worktree remove takes one name\n%s\n", worktreeUsage)
		return 2
	}
	name := arguments[0]
	if checkWorktreeNameError := checkWorktreeName(name); checkWorktreeNameError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n%s\n", checkWorktreeNameError, worktreeUsage)
		return 2
	}
	mainCheckout, path, code := namedWorktreePath(name)
	if code != 0 {
		return code
	}
	if code := checkSharedSubmodules(mainCheckout); code != 0 {
		return code
	}
	if _, statError := os.Lstat(path); errors.Is(statError, fs.ErrNotExist) {
		fmt.Fprintf(streams.Errors, "steward: there is no worktree named %s, at %s, to remove\n", name, path)
		return 2
	} else if statError != nil {
		fmt.Fprintf(streams.Errors, "steward: reading %s: %v\n", path, statError)
		return 1
	}
	if reason := keptReason(path); reason != "" {
		fmt.Fprintf(streams.Errors, "steward: %s is kept, so it is not removing it: %s\nsteward worktree keep %s %s "+
			"ends that\n", path, reason, name, keepEndFlag)
		return 2
	}
	// Fetched as a move fetches, so a worktree whose commits landed since the last fetch is not refused as
	// holding work.
	base, code := fetchOriginMain(mainCheckout)
	if code != 0 {
		return code
	}
	return retireWorktree(mainCheckout, path, base)
}

// retireWorktree removes the worktree at path, refusing, changing nothing, one a removal would lose work from
// (checkWorktreeHoldsNoWork against base, origin/main's commit). A nonzero code is the exit code of a refusal or a
// failure it has said.
func retireWorktree(mainCheckout string, path string, base string) int {
	if code := checkWorktreeHoldsNoWork(mainCheckout, path, base, "removing"); code != 0 {
		return code
	}
	if settleError := settleStanding(path); settleError != nil {
		fmt.Fprintf(streams.Errors, "steward: not removing %s: settling its archives: %v\n", path, settleError)
		return 2
	}
	return takeOutWorktree(mainCheckout, path, func(string) (bool, error) { return false, nil })
}

// takeOutWorktree removes the worktree at path, which holds no work or whose work is archived. Its submodules go
// first, as git wants: a link is unlinked and a copied checkout retired from the checkout of main's submodule
// repository. ready is asked of each checkout right before git removes it, a copied submodule's and the worktree's
// own: whether git is to be forced past the changes in it, or why it isn't to be removed. A nonzero code is the exit
// code of a refusal or a failure it has said.
func takeOutWorktree(mainCheckout string, path string, ready func(directory string) (bool, error)) int {
	// git refuses to remove a worktree holding a submodule, and a symlink to the checkout of main's reads as
	// one. Taken out, it reads as a deletion, and git wants --force, which would also drop git's own check
	// for changes. An empty directory is what git leaves for a submodule never checked out, and it removes
	// that plainly. So each submodule becomes one first: a symlink, the shared checkout's link or one the verb made
	// before #18dtbfz, is unlinked, and a checkout copySubmodules copied, which the checks above found clean, is
	// retired from the checkout of main's submodule repository. Any other checkout there is refused.
	links, gitlinksOfError := project.GitlinksOf(path)
	if gitlinksOfError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", gitlinksOfError)
		return 1
	}
	repositories, repositoriesError := submoduleRepositories(mainCheckout, path)
	if repositoriesError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", repositoriesError)
		return 1
	}
	// symlinks is each submodule that is a symlink: a link to the shared checkout of its pin (#51bjpvt), or a link to
	// the checkout of main's submodule, which the verb made before #18dtbfz.
	symlinks := []string{}
	// copied is each submodule checkout copySubmodules copied, by its directory, to the submodule's repository in the
	// checkout of main's git directory, which it is a worktree of.
	copied := map[string]string{}
	for _, link := range links {
		directory := filepath.Join(path, link.Path)
		fileInformation, statError := os.Lstat(directory)
		if errors.Is(statError, fs.ErrNotExist) {
			continue
		}
		if statError != nil {
			fmt.Fprintf(streams.Errors, "steward: reading %s: %v\n", directory, statError)
			return 1
		}
		if fileInformation.Mode()&fs.ModeSymlink != 0 {
			symlinks = append(symlinks, directory)
			continue
		}
		entries, readDirectoryError := os.ReadDir(directory)
		if readDirectoryError != nil {
			fmt.Fprintf(streams.Errors, "steward: reading %s: %v\n", directory, readDirectoryError)
			return 1
		}
		if len(entries) == 0 {
			continue
		}
		repository, named := repositories[link.Path]
		isCopied := false
		if named {
			// Ignored: a listing that can't be read leaves isCopied false, which refuses below as not copied.
			isCopied, _ = isCopiedFrom(repository, directory)
		}
		if !isCopied {
			fmt.Fprintf(
				streams.Errors,
				"steward: %s's submodule %s is checked out in it, not copied from the checkout of main's "+
					"repository for it, and may hold work of its own, so it is not removing it; remove that "+
					"worktree by hand\n",
				path,
				link.Path,
			)
			return 2
		}
		// Its changes were refused before (checkCopiedSubmodulesHoldNoWork), or are archived.
		copied[directory] = repository
	}
	for _, directory := range symlinks {
		// os.Remove of a symlink unlinks the link itself and never follows it, so the checkout of main's
		// submodule it points to is untouched.
		if removeError := os.Remove(directory); removeError != nil {
			fmt.Fprintf(streams.Errors, "steward: unlinking %s: %v\n", directory, removeError)
			return 1
		}
		if createDirectoryError := os.Mkdir(directory, 0o755); createDirectoryError != nil {
			fmt.Fprintf(
				streams.Errors,
				"steward: replacing %s with an empty directory: %v\n",
				directory,
				createDirectoryError,
			)
			putBackSubmodules(mainCheckout, path)
			return 1
		}
	}
	for directory, repository := range copied {
		removal, readyError := worktreeRemoval(directory, ready)
		if readyError != nil {
			fmt.Fprintf(streams.Errors, "steward: %v\n", readyError)
			putBackSubmodules(mainCheckout, path)
			return 1
		}
		if output, gitCombinedError := registeredGitCombined(repository, "", append([]string{"--git-dir=" + repository},
			removal...)...); gitCombinedError != nil {
			fmt.Fprintf(streams.Errors, "steward: retiring %s from %s: %v\n%s\n", directory, repository,
				gitCombinedError, output)
			putBackSubmodules(mainCheckout, path)
			return 1
		}
		if createDirectoryError := os.Mkdir(directory, 0o755); createDirectoryError != nil {
			fmt.Fprintf(streams.Errors, "steward: replacing %s with an empty directory: %v\n", directory,
				createDirectoryError)
			putBackSubmodules(mainCheckout, path)
			return 1
		}
	}
	if clearError := clearEmptyModules(path); clearError != nil {
		putBackSubmodules(mainCheckout, path)
		fmt.Fprintf(streams.Errors, "steward: clearing %s's empty folder of submodule repositories: %v\n", path,
			clearError)
		return 1
	}
	// Read while the worktree's .gitmodules is still there, and after its links went: a pin only this worktree linked
	// is retired once old enough.
	retireUnlinkedSharedSubmodules(mainCheckout, path)
	common, commonError := commonGitDirectory(mainCheckout)
	if commonError != nil {
		putBackSubmodules(mainCheckout, path)
		fmt.Fprintf(streams.Errors, "steward: %v\n", commonError)
		return 1
	}
	removal, readyError := worktreeRemoval(path, ready)
	if readyError != nil {
		putBackSubmodules(mainCheckout, path)
		fmt.Fprintf(streams.Errors, "steward: %v\n", readyError)
		return 1
	}
	if output, gitCombinedError := registeredGitCombined(common, mainCheckout, removal...); gitCombinedError != nil {
		putBackSubmodules(mainCheckout, path)
		fmt.Fprintf(streams.Errors, "steward: removing %s: %v\n%s\n", path, gitCombinedError, output)
		return 1
	}
	if output, gitCombinedError := registeredGitCombined(common, mainCheckout, "worktree",
		"prune"); gitCombinedError != nil {
		fmt.Fprintf(
			streams.Errors,
			"steward: removed %s, and pruning the repository's worktrees failed: %v\n%s\n",
			path,
			gitCombinedError,
			output,
		)
		return 1
	}
	pruneSubmoduleRepositories(repositories)
	fmt.Fprintf(streams.Errors, "steward: removed %s\n", path)
	return 0
}

// worktreeRemoval is the git command that removes the checkout at directory, forced only when ready says so, or why
// ready says it isn't to be removed (takeOutWorktree).
func worktreeRemoval(directory string, ready func(directory string) (bool, error)) ([]string, error) {
	forced, readyError := ready(directory)
	if readyError != nil {
		return nil, readyError
	}
	if forced {
		return []string{"worktree", "remove", "--force", directory}, nil
	}
	return []string{"worktree", "remove", directory}, nil
}

// pruneSubmoduleRepositories prunes the worktrees of each submodule repository in the checkout of main's git directory
// (submoduleRepositories) whose directory is gone. A copied checkout steward retires is removed from its repository
// above, but a worktree taken away by a plain `git worktree remove --force` leaves its copy's registration in the
// submodule's repository, `modules/<name>/worktrees/<id>`, which git keeps until a prune.
//
// Only a registration whose index is sharedRetireAfter old is pruned. A shared checkout is made under a making name and
// renamed into place before git is told where it is now (sharedSubmoduleAt), so for that moment its registration names
// a directory that is gone; its index was written by the checkout just made, so the expiry passes it by. It says, never
// fails, what it couldn't prune: the worktree is removed either way, and the next removal prunes again.
func pruneSubmoduleRepositories(repositories map[string]string) {
	pruned := map[string]bool{}
	expire := strconv.Itoa(int(sharedRetireAfter.Seconds())) + ".seconds.ago"
	for _, repository := range repositories {
		if pruned[repository] {
			continue
		}
		pruned[repository] = true
		if _, statError := os.Stat(repository); statError != nil {
			continue
		}
		if output, gitCombinedError := registeredGitCombined(repository, "", "--git-dir="+repository, "worktree",
			"prune", "--expire="+expire); gitCombinedError != nil {
			fmt.Fprintf(streams.Errors, "steward: pruning the worktrees of %s: %v\n%s\n", repository, gitCombinedError,
				output)
		}
	}
}

// putBackSubmodules copies each of worktree's submodules a removal took out again at its pin, after that removal
// failed, so the worktree reads as it did: the empty directory a symlink or a copied checkout became is copied again
// (copyWorktreeSubmodule), a symlink the verb made before coming back as a copied checkout, as a move would make it. A
// copied checkout still standing is left as it is: moving it to its pin and retiring it for a link, as a move does,
// would lose a commit made in it since it was read, which may be why the removal stopped.
func putBackSubmodules(mainCheckout string, worktree string) {
	links, putBackError := project.GitlinksOf(worktree)
	repositories, repositoriesError := submoduleRepositories(mainCheckout, worktree)
	putBackError = errors.Join(putBackError, repositoriesError)
	for _, link := range links {
		repository, named := repositories[link.Path]
		if !named || holdsFiles(filepath.Join(worktree, filepath.FromSlash(link.Path))) {
			continue
		}
		putBackError = errors.Join(putBackError, copyWorktreeSubmodule(repository, worktree, link, false),
			markLinkedSubmodule(worktree, link))
	}
	if putBackError != nil {
		fmt.Fprintf(streams.Errors, "steward: copying %s's submodules again: %v\n", worktree, putBackError)
	}
}
