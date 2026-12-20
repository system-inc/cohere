package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// A machine holds a bounded number of named worktrees (#51bjpvt). Hands made a worktree for each unit of work and
// left it when the unit landed, so 407 stood on Kirk's Mac at once, each a whole tree of files the disk and its file
// watchers pay for. So before a new worktree is made, steward retires the named worktrees whose work has landed and
// that have stood idle for worktreeIdleAfter: clean, holding no commit origin/main doesn't, under the refusals a
// removal always makes (retireWorktree). Then, past worktreeCeiling on the machine, it refuses to make another,
// naming the oldest idle ones to remove. A move of a worktree that exists is never refused: it adds none.

// worktreeCeilingVariable sets how many named worktrees of the repository a machine may hold before steward refuses to
// make another. Unset, it is worktreeCeilingDefault.
const worktreeCeilingVariable = "COHERE_DEV_WORKTREE_CEILING"

// worktreeCeilingDefault is the machine's ceiling: a few for each member working at once, as system_cohere ruled.
const worktreeCeilingDefault = 20

// worktreeIdleAfter is how long a landed worktree stands untouched by git before steward retires it: a hand moving
// between units of work touches it within minutes, and one gone two hours has finished.
const worktreeIdleAfter = 2 * time.Hour

// worktreeOldestNamed is how many of the oldest idle worktrees a refusal at the ceiling names.
const worktreeOldestNamed = 5

// worktreeCeiling is how many named worktrees the machine may hold: worktreeCeilingVariable's, or
// worktreeCeilingDefault, or why the setting isn't a positive whole number.
func worktreeCeiling() (int, error) {
	value := os.Getenv(worktreeCeilingVariable)
	if value == "" {
		return worktreeCeilingDefault, nil
	}
	ceiling, parseError := strconv.Atoi(value)
	if parseError != nil || ceiling < 1 {
		return 0, fmt.Errorf("%s is %q, not a positive whole number of worktrees", worktreeCeilingVariable, value)
	}
	return ceiling, nil
}

// namedWorktreesOf is every named worktree of the checkout of main's repository, by path: each worktree git lists
// that sits beside the checkout of main with worktreePrefix opening its name.
func namedWorktreesOf(mainCheckout string) ([]string, error) {
	listing, gitOutputError := gitOutput(mainCheckout, "worktree", "list", "--porcelain")
	if gitOutputError != nil {
		return nil, fmt.Errorf("listing the repository's worktrees: %w", gitOutputError)
	}
	beside, resolveSymlinksError := filepath.EvalSymlinks(filepath.Dir(mainCheckout))
	if resolveSymlinksError != nil {
		return nil, resolveSymlinksError
	}
	named := []string{}
	for _, listed := range listedWorktrees(listing) {
		resolved, resolveError := filepath.EvalSymlinks(listed)
		if resolveError != nil {
			continue
		}
		if filepath.Dir(resolved) == beside && strings.HasPrefix(filepath.Base(resolved), worktreePrefix) {
			named = append(named, listed)
		}
	}
	return named, nil
}

// worktreeLastActive is when git last touched the worktree at path: the newest of its head, its index and its head's
// log, in the worktree's own git directory, which every checkout, commit, switch and status that refreshes the index
// writes.
func worktreeLastActive(path string) (time.Time, error) {
	gitDirectory, gitOutputError := gitOutput(path, "rev-parse", "--absolute-git-dir")
	if gitOutputError != nil {
		return time.Time{}, fmt.Errorf("reading %s's git directory: %w", path, gitOutputError)
	}
	newest := time.Time{}
	for _, name := range []string{"HEAD", "index", filepath.Join("logs", "HEAD")} {
		information, statError := os.Stat(filepath.Join(gitDirectory, name))
		if statError == nil && information.ModTime().After(newest) {
			newest = information.ModTime()
		}
	}
	if newest.IsZero() {
		return newest, fmt.Errorf("%s's git directory holds no head, index or log of its head", path)
	}
	return newest, nil
}

// idleWorktree is a named worktree and when git last touched it.
type idleWorktree struct {
	path       string
	lastActive time.Time
}

// retireLandedWorktrees retires each named worktree but except that git hasn't touched for worktreeIdleAfter, is
// clean and holds no commit base, origin/main's commit, doesn't hold, read quietly first, so a worktree in use is
// passed by without a word, and retired through retireWorktree, which checks again and says what it does. It returns
// the named worktrees left, the idle ones among them oldest first.
func retireLandedWorktrees(mainCheckout string, base string, except string) ([]string, []idleWorktree, error) {
	named, namedError := namedWorktreesOf(mainCheckout)
	if namedError != nil {
		return nil, nil, namedError
	}
	left, idle := []string{}, []idleWorktree{}
	for _, path := range named {
		if sameResolvedPath(path, except) {
			continue
		}
		lastActive, lastActiveError := worktreeLastActive(path)
		if lastActiveError != nil || time.Since(lastActive) < worktreeIdleAfter {
			left = append(left, path)
			continue
		}
		changes, statusError := gitOutput(path, "status", "--porcelain", "--ignore-submodules=all")
		unlanded, logError := gitOutput(path, "log", "--oneline", "--cherry-pick", "--right-only", base+"...HEAD")
		if statusError == nil && logError == nil && changes == "" && unlanded == "" &&
			retireWorktree(mainCheckout, path, base) == 0 {
			fmt.Fprintf(streams.Errors, "steward: retired %s, landed and untouched since %s\n", path,
				lastActive.Format(time.DateTime))
			continue
		}
		left = append(left, path)
		idle = append(idle, idleWorktree{path: path, lastActive: lastActive})
	}
	slices.SortFunc(idle, func(first idleWorktree, second idleWorktree) int {
		return first.lastActive.Compare(second.lastActive)
	})
	return left, idle, nil
}

// checkWorktreeCeiling retires the landed, idle named worktrees (retireLandedWorktrees), then refuses, saying how many
// stand and naming the oldest idle ones with the command that removes each, when the machine already holds its
// ceiling of them, so a new one at path would pass it. A nonzero code is the exit code of a refusal or a failure it
// has said.
func checkWorktreeCeiling(mainCheckout string, base string, path string) int {
	ceiling, ceilingError := worktreeCeiling()
	if ceilingError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", ceilingError)
		return 2
	}
	left, idle, retireError := retireLandedWorktrees(mainCheckout, base, path)
	if retireError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", retireError)
		return 1
	}
	if len(left) < ceiling {
		return 0
	}
	said := []string{fmt.Sprintf("steward: %d named worktrees stand beside %s, and the machine holds %d at most "+
		"(%s), so %s is not made; reuse one of yours (steward worktree <name> moves it to origin/main), or remove "+
		"one whose work is done:", len(left), mainCheckout, ceiling, worktreeCeilingVariable, path)}
	for _, worktree := range idle[:min(len(idle), worktreeOldestNamed)] {
		said = append(said, fmt.Sprintf("  untouched since %s: go run ./command/steward worktree remove %s",
			worktree.lastActive.Format(time.DateTime),
			strings.TrimPrefix(filepath.Base(worktree.path), worktreePrefix)))
	}
	if len(idle) == 0 {
		said = append(said, fmt.Sprintf("  none has stood untouched for %s, so each is in use", worktreeIdleAfter))
	}
	fmt.Fprintln(streams.Errors, strings.Join(said, "\n"))
	return 2
}
