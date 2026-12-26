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

// A machine holds a bounded number of named worktrees (#51bjpvt). Hands made a worktree for each unit of work and left
// it when the unit landed, so 407 stood on one Mac at once, each a whole tree of files the disk and its file watchers
// pay for. So with each new worktree steward retires up to worktreeRetiredAtMost of the named worktrees whose work has
// landed and that have stood idle for worktreeIdleAfter, the oldest first: clean, holding no commit origin/main
// doesn't, under the refusals a removal always makes (retireWorktree). That reads each one whole, minutes on a busy
// disk, so a process in the background does it once the new one is made (worktree_sweep.go).
//
// A make waits for it only when the worktrees steward made (stewardMadeMarker) already stand at worktreeCeiling on the
// machine. Then it retires first, itself: one retired is out of its place and forgotten by git at once, so it is no
// longer counted, and its files are deleted in the background. When they stand at the ceiling still, it refuses to make
// another, naming the oldest idle ones to remove. A move of a worktree that exists is never refused: it adds none.
//
// Only a worktree steward marked as made counts toward the ceiling, and a worktree made before the mark existed never
// does, though it is retired like any other once idle. The other road, refusing only once the machine had come under
// the ceiling, would need a flag kept for the whole machine saying when it first came under, and until then would let
// worktrees be made without bound. A mark counts each new worktree from the first, while the hundreds made before
// retire a few at a time without any hand locked out waiting for them, and it goes with its worktree's git directory,
// leaving nothing to keep in step.

// worktreeCeilingVariable sets how many named worktrees of the repository a machine may hold before steward refuses to
// make another. Unset, it is worktreeCeilingDefault.
const worktreeCeilingVariable = "COHERE_DEV_WORKTREE_CEILING"

// worktreeCeilingDefault is the machine's ceiling: a few for each member working at once, as system_cohere ruled.
const worktreeCeilingDefault = 20

// worktreeIdleAfter is how long a landed worktree stands untouched by git before steward retires it: a hand moving
// between units of work touches it within minutes, and one gone two hours has finished. A retirement asks it where it
// judges the worktree, right before it takes it out of its place, and in the last look (stillIdle).
const worktreeIdleAfter = 2 * time.Hour

// worktreeOldestNamed is how many of the oldest idle worktrees a refusal at the ceiling names.
const worktreeOldestNamed = 5

// worktreeRetiredAtMost is how many named worktrees one sweep retires, and one make that stands at the ceiling before
// it goes on. Each is read whole by git where it stands and again out of its place, and its files take about five
// minutes to delete on a Mac: retiring every idle one of hundreds would hold the disk for hours, and the hand that
// waits at the ceiling long.
const worktreeRetiredAtMost = 3

// stewardMadeMarker is the file steward writes in a named worktree's own git directory when it makes the worktree,
// so the worktree counts toward the ceiling.
const stewardMadeMarker = "steward-made"

// stewardActiveMarker is the file whose time steward sets to now in a named worktree's own git directory at every
// steward command run inside the worktree (markStewardActive) and each time the worktree is asked for by its name
// (markAskedFor): a hand that only reads or tests in a clean worktree touches none of git's files, and the worktree
// would otherwise read as idle.
const stewardActiveMarker = "steward-active"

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
	common, commonError := commonGitDirectory(mainCheckout)
	if commonError != nil {
		return nil, commonError
	}
	listing, gitOutputError := registeredGitOutput(common, mainCheckout, "worktree", "list", "--porcelain")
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

// worktreeGitDirectory is the named worktree at path's own git directory, read from the `.git` file git writes at a
// linked worktree's top, `gitdir: <directory>`, a relative directory read from path. It runs no git, so a steward
// command can find it before it does anything else (markStewardActive).
func worktreeGitDirectory(path string) (string, error) {
	contents, readError := os.ReadFile(filepath.Join(path, ".git"))
	if readError != nil {
		return "", fmt.Errorf("reading %s's git directory: %w", path, readError)
	}
	directory, isGitFile := strings.CutPrefix(strings.TrimSpace(string(contents)), "gitdir: ")
	if !isGitFile {
		return "", fmt.Errorf("%s's .git names no git directory", path)
	}
	if !filepath.IsAbs(directory) {
		directory = filepath.Join(path, directory)
	}
	return directory, nil
}

// markWorktree writes the marker named in the named worktree at path's own git directory, or sets its time to now
// when it is there, so it goes with the worktree when git removes it.
func markWorktree(path string, marker string) error {
	gitDirectory, gitDirectoryError := worktreeGitDirectory(path)
	if gitDirectoryError != nil {
		return gitDirectoryError
	}
	markerPath := filepath.Join(gitDirectory, marker)
	now := time.Now()
	if changeTimesError := os.Chtimes(markerPath, now, now); changeTimesError == nil {
		return nil
	}
	if writeError := os.WriteFile(markerPath, nil, 0o644); writeError != nil {
		return fmt.Errorf("marking %s %s: %w", path, marker, writeError)
	}
	return nil
}

// markMade marks the worktree at path as one steward made, and as asked for now.
func markMade(path string) error {
	if madeError := markWorktree(path, stewardMadeMarker); madeError != nil {
		return madeError
	}
	return markWorktree(path, stewardActiveMarker)
}

// markAskedFor sets the time of stewardActiveMarker to now for the worktree whose place is path, which its owner asks
// for by name, where it stands or where it lies out of its place for its last look, so a retirement leaves it or puts
// it back. It says nothing and fails nothing: where none stands there is nothing to mark.
func markAskedFor(path string) {
	if markError := markWorktree(path, stewardActiveMarker); markError == nil {
		return
	}
	for _, attempt := range undecidedAttempts(path) {
		// Ignored: it was put back or decided on since, or its marker can't be written, which costs it its last
		// activity.
		_ = markWorktree(filepath.Join(attempt, filepath.Base(path)), stewardActiveMarker)
	}
}

// markStewardActive sets the time of stewardActiveMarker to now in the named worktree the working directory is in,
// found by the nearest folder above it whose name opens with worktreePrefix and that holds a `.git` file. The verbs a
// hand runs inside its worktree call it first, test, build, vet, exec, verify --fast and submit, so a tree a hand only
// reads or tests in keeps from reading as idle. main itself calls nothing before it chooses a verb, so a release
// starts with nothing run ahead of it (TestNothingRunsBeforeAReleaseThatChangesWhatItBuildsWith). It says nothing
// and fails nothing: a marker it can't write leaves the worktree to read as git last touched it.
func markStewardActive() {
	directory, workingDirectoryError := os.Getwd()
	if workingDirectoryError != nil {
		return
	}
	for {
		if strings.HasPrefix(filepath.Base(directory), worktreePrefix) {
			if information, statError := os.Lstat(filepath.Join(directory, ".git")); statError == nil &&
				information.Mode().IsRegular() {
				// Ignored: a marker that can't be written costs the worktree its last activity, never the command.
				_ = markWorktree(directory, stewardActiveMarker)
				return
			}
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return
		}
		directory = parent
	}
}

// worktreeLastActive is when the worktree at path was last touched: the newest of its head, its index and its head's
// log, in the worktree's own git directory, which every checkout, commit, switch and status that refreshes the index
// writes, and of stewardActiveMarker, which every steward command run in it sets, and every asking for it by name.
func worktreeLastActive(path string) (time.Time, error) {
	gitDirectory, gitDirectoryError := worktreeGitDirectory(path)
	if gitDirectoryError != nil {
		return time.Time{}, gitDirectoryError
	}
	newest := time.Time{}
	for _, name := range []string{"HEAD", "index", filepath.Join("logs", "HEAD"), stewardActiveMarker} {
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

// stillIdle is why the worktree at path doesn't stand idle, nil when nothing touched it for worktreeIdleAfter
// (worktreeLastActive). A retirement alone asks it.
func stillIdle(path string) error {
	lastActive, lastActiveError := worktreeLastActive(path)
	if lastActiveError != nil {
		return fmt.Errorf("when it was last touched can't be told: %w", lastActiveError)
	}
	if time.Since(lastActive) < worktreeIdleAfter {
		return fmt.Errorf("it was touched at %s, so somebody works in it again", lastActive.Format(time.DateTime))
	}
	return nil
}

// standingWorktree is a named worktree, when it was last touched (worktreeLastActive), whether it has stood idle for
// worktreeIdleAfter, and whether steward made it (stewardMadeMarker).
type standingWorktree struct {
	path       string
	lastActive time.Time
	idle       bool
	made       bool
}

// standingAt is the named worktree at path as it stands now.
func standingAt(path string) standingWorktree {
	// Ignored: one whose last activity can't be read isn't idle, which stillIdle says.
	lastActive, _ := worktreeLastActive(path)
	worktree := standingWorktree{path: path, lastActive: lastActive, idle: stillIdle(path) == nil}
	if gitDirectory, gitDirectoryError := worktreeGitDirectory(path); gitDirectoryError == nil {
		_, statError := os.Stat(filepath.Join(gitDirectory, stewardMadeMarker))
		worktree.made = statError == nil
	}
	return worktree
}

// couldBeJudged reports whether the worktree is one a retirement judges: idle, not kept (keptReason), and not found
// within a day to hold commits origin/main doesn't (knownUnlanded).
func couldBeJudged(worktree standingWorktree) bool {
	return worktree.idle && keptReason(worktree.path) == "" && !knownUnlanded(worktree.path)
}

// standingWorktrees is every named worktree of the checkout of main's repository as it stands now, the one touched
// longest ago first.
func standingWorktrees(mainCheckout string) ([]standingWorktree, error) {
	named, namedError := namedWorktreesOf(mainCheckout)
	if namedError != nil {
		return nil, namedError
	}
	standing := []standingWorktree{}
	for _, path := range named {
		standing = append(standing, standingAt(path))
	}
	slices.SortFunc(standing, func(first standingWorktree, second standingWorktree) int {
		return first.lastActive.Compare(second.lastActive)
	})
	return standing, nil
}

// retireLandedWorktrees retires up to worktreeRetiredAtMost of standing, in its order, each idle for worktreeIdleAfter,
// clean and holding no commit base, origin/main's commit, doesn't hold. Each is judged where it stands first
// (staysFor), then retired through retireWorktree, which checks again and says what it does. Whether one is idle is
// asked again as its turn comes, since judging those before it takes minutes. One that couldn't be judged is passed by.
//
// logged is whether what it says goes to the sweep's log: then each it judged and left is said with why, every time.
// Where a hand waits, one in use is left without a word, and one that a file git ignores keeps is said once
// (leftForIgnored). It returns the worktrees left, as they stand now, and how many of them it passed by.
func retireLandedWorktrees(mainCheckout string, base string, standing []standingWorktree,
	logged bool) ([]standingWorktree, int) {
	left := []standingWorktree{}
	retired, passedBy := 0, 0
	for _, worktree := range standing {
		if retired == worktreeRetiredAtMost || !couldBeJudged(worktree) {
			passedBy++
			left = append(left, worktree)
			continue
		}
		worktree = standingAt(worktree.path)
		reason := staysFor(worktree.path, base)
		if reason != "" && logged {
			fmt.Fprintf(streams.Errors, "steward: left %s standing: %s\n", worktree.path, reason)
		}
		if reason == "" && !leftForIgnored(mainCheckout, worktree.path, logged) && retireWorktree(mainCheckout,
			worktree.path, base, deletionOfAMake(), stillIdle) == 0 {
			fmt.Fprintf(streams.Errors, "steward: retired %s, landed and untouched since %s\n", worktree.path,
				worktree.lastActive.Format(time.DateTime))
			retired++
		} else {
			left = append(left, worktree)
		}
		// The next one may take minutes to judge.
		streams.Show(streams.Errors)
	}
	return left, passedBy
}

// staysFor is why the worktree at path isn't to be retired, read where it stands without a word: it isn't idle any
// more, it isn't clean and landed (leftUnlanded), or a program is known to stand in it. It is empty when none of them
// keeps it. A program that can't be asked after is left to the removal, which says what it does about it (nobodyIn).
func staysFor(path string, base string) string {
	if idleError := stillIdle(path); idleError != nil {
		return idleError.Error()
	}
	if reason := leftUnlanded(path, base); reason != "" {
		return reason
	}
	// Ignored: as above.
	working, _ := worksIn(path, workingFolders)
	return working
}

// leftForIgnored reports whether the landed worktree at path stands for a file git ignores that isn't a cache, and says
// so. Nobody works in it, so it would stand unexplained. The sweep's log, where logged, says it each time. Where a hand
// waits, every make at the ceiling meets it: the first says why, and the next say nothing until the reason is another.
// The list says it each time, and so does remove.
func leftForIgnored(mainCheckout string, path string, logged bool) bool {
	checkouts, ignoredError := checkoutsIn(mainCheckout, path)
	if ignoredError == nil {
		ignoredError = checkIgnoredIn(path, checkouts)
	}
	if ignoredError == nil {
		return false
	}
	known := leftFor(path, ignoredError)
	if !known {
		keepLeftReason(path, ignoredError)
	}
	if logged || !known {
		fmt.Fprintf(streams.Errors, "steward: left %s standing, though its work landed: %v\n", path, ignoredError)
	}
	return true
}

// leftUnlanded is why the worktree at path isn't clean, or holds a commit base doesn't (unlandedCommits), empty when it
// is clean and landed. One that holds commits is kept as unlanded, so the retirements after this one pass it by without
// reading it (knownUnlanded). One that holds only part of an archive, or whose marker of that can't be read
// (partialArchive), is clean of files it should hold, so it is never landed. Nor is one with a file git was told to
// pass changes by in, whose clean status may hide an edit (checkNothingPassedBy).
func leftUnlanded(path string, base string) string {
	folder, partialError := partialArchive(path)
	if partialError != nil {
		return partialError.Error()
	}
	if folder != "" {
		return "it holds only part of the archive " + folder
	}
	// Without optional locks git leaves the index as it is, so a look here is never read as a touch (touchedSince).
	changes, statusError := gitOutput(path, "--no-optional-locks", "status", "--porcelain", "--ignore-submodules=all")
	if statusError != nil {
		return statusError.Error()
	}
	if changes != "" {
		return "it holds changes or untracked files"
	}
	unlanded, unlandedError := unlandedCommits(path, base)
	if unlandedError != nil {
		return unlandedError.Error()
	}
	if unlanded != "" {
		markUnlanded(path)
		return "it holds commits origin/main doesn't"
	}
	// Last, since only a worktree that is clean and landed is about to go.
	if passedByError := checkNothingPassedBy(path); passedByError != nil {
		return passedByError.Error()
	}
	return ""
}

// checkWorktreeCeiling refuses a new worktree at path when the machine already holds its ceiling of those steward made,
// saying how many stand and naming the oldest idle ones with the command that removes each. Before it refuses it
// retires the landed idle ones itself (retireLandedWorktrees), saying that it waits for that and why. Under the ceiling
// it judges none, since the sweep retires them once the new one is made, but where files can't be locked, and no sweep
// runs, it retires them all the same. A nonzero code is the exit code of a refusal or a failure it has said.
func checkWorktreeCeiling(mainCheckout string, base string, path string) int {
	ceiling, ceilingError := worktreeCeiling()
	if ceilingError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", ceilingError)
		return 2
	}
	left, standingError := standingWorktrees(mainCheckout)
	if standingError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", standingError)
		return 1
	}
	stand, _ := stewardMade(left)
	if stand < ceiling && filesLock {
		return 0
	}
	if slices.ContainsFunc(left, couldBeJudged) {
		why := fmt.Sprintf("%d named worktrees steward made stand, and the machine holds %d at most (%s)", stand,
			ceiling, worktreeCeilingVariable)
		if stand < ceiling {
			why = "files can't be locked here, so nothing is retired in the background"
		}
		fmt.Fprintf(streams.Errors, "steward: this waits while up to %d landed idle worktrees are retired first: %s\n",
			worktreeRetiredAtMost, why)
		streams.Show(streams.Errors)
	}
	left, _ = retireLandedWorktrees(mainCheckout, base, left, false)
	made, idle := stewardMade(left)
	if made < ceiling {
		return 0
	}
	said := []string{fmt.Sprintf("steward: %d named worktrees steward made stand beside %s, and the machine holds "+
		"%d at most (%s), so %s is not made; reuse one of yours (steward worktree <name> moves it to origin/main), "+
		"or remove one whose work is done:", made, mainCheckout, ceiling, worktreeCeilingVariable, path)}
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

// stewardMade is how many of standing steward made, and those of them that stand idle.
func stewardMade(standing []standingWorktree) (int, []standingWorktree) {
	made, idle := 0, []standingWorktree{}
	for _, worktree := range standing {
		if !worktree.made {
			continue
		}
		made++
		if worktree.idle {
			idle = append(idle, worktree)
		}
	}
	return made, idle
}
