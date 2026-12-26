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
// left it when the unit landed, so 407 stood on one Mac at once, each a whole tree of files the disk and its file
// watchers pay for. So before a new worktree is made, steward retires up to worktreeRetiredAtMost of the named
// worktrees whose work has landed and that have stood idle for worktreeIdleAfter, the oldest first: clean, holding no
// commit origin/main doesn't, under the refusals a removal always makes (retireWorktree). One retired is out of its
// place and forgotten by git at once, so it is no longer counted, and its files are deleted in the background
// (worktree_deletion.go). Then, when the worktrees steward made (stewardMadeMarker) already stand at worktreeCeiling on
// the machine, it refuses to make another, naming the oldest idle ones to remove. A move of a worktree that exists is
// never refused: it adds none.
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

// worktreeRetiredAtMost is how many named worktrees one make retires before it goes on. Each is read whole by git where
// it stands and again out of its place, while the hand waits, and its files take about five minutes to delete on a Mac,
// in the background: retiring every idle one of hundreds would hold the hand long and the disk for hours.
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

// retireLandedWorktrees retires up to worktreeRetiredAtMost of the named worktrees but except, the oldest idle first,
// each idle for worktreeIdleAfter, clean and holding no commit base, origin/main's commit, doesn't hold. Each is read
// quietly first, so a worktree in use is passed by without a word, and retired through retireWorktree, which checks
// again and says what it does. Whether one is idle is asked again as its turn comes, since judging those before it
// takes minutes. One kept (keptReason) is passed by. It returns the named worktrees left, oldest first.
func retireLandedWorktrees(mainCheckout string, base string, except string) ([]standingWorktree, error) {
	named, namedError := namedWorktreesOf(mainCheckout)
	if namedError != nil {
		return nil, namedError
	}
	standing := []standingWorktree{}
	for _, path := range named {
		if sameResolvedPath(path, except) {
			continue
		}
		standing = append(standing, standingAt(path))
	}
	slices.SortFunc(standing, func(first standingWorktree, second standingWorktree) int {
		return first.lastActive.Compare(second.lastActive)
	})
	// Said once before the first, when any has stood idle: git reads each one's every file before it goes, and a hand
	// waiting on a make that says nothing would read that as a hang.
	if slices.ContainsFunc(standing, func(worktree standingWorktree) bool { return worktree.idle }) {
		fmt.Fprintf(streams.Errors, "steward: retiring up to %d landed idle worktrees first\n", worktreeRetiredAtMost)
	}
	left := []standingWorktree{}
	retired := 0
	for _, worktree := range standing {
		if worktree.idle {
			worktree = standingAt(worktree.path)
		}
		if retired < worktreeRetiredAtMost && worktree.idle && keptReason(worktree.path) == "" &&
			!knownUnlanded(worktree.path) && quietlyLanded(worktree.path, base) && !programIn(worktree.path) &&
			!leftForIgnored(mainCheckout, worktree.path) && retireWorktree(mainCheckout, worktree.path, base,
			deletionOfAMake(), stillIdle) == 0 {
			fmt.Fprintf(streams.Errors, "steward: retired %s, landed and untouched since %s\n", worktree.path,
				worktree.lastActive.Format(time.DateTime))
			retired++
			continue
		}
		left = append(left, worktree)
	}
	return left, nil
}

// leftForIgnored reports whether the landed worktree at path stands for a file git ignores that isn't a cache. Nobody
// works in it, so it would stand unexplained, and every make meets it: the first says why, and the next say nothing
// until the reason is another. The list says it each time, and so does remove.
func leftForIgnored(mainCheckout string, path string) bool {
	checkouts, ignoredError := checkoutsIn(mainCheckout, path)
	if ignoredError == nil {
		ignoredError = checkIgnoredIn(path, checkouts)
	}
	if ignoredError == nil {
		return false
	}
	if !leftFor(path, ignoredError) {
		fmt.Fprintf(streams.Errors, "steward: left %s standing, though its work landed: %v\n", path, ignoredError)
		keepLeftReason(path, ignoredError)
	}
	return true
}

// programIn reports whether a program is known to stand in the worktree at path, saying nothing, so one in use is
// passed by as any in use is. One that can't be asked is left to the removal, which says what it does about it
// (nobodyIn).
func programIn(path string) bool {
	working, workingError := worksIn(path, workingFolders)
	return workingError == nil && working != ""
}

// quietlyLanded reports whether the worktree at path is clean and holds no commit base doesn't (unlandedCommits),
// saying nothing, so a worktree that holds work is passed by before retireWorktree would refuse it aloud. One that
// holds commits is kept as unlanded, so the makes after this one pass it by without reading it (knownUnlanded). One
// that holds only part of an archive, or whose marker of that can't be read (partialArchive), is clean of files it
// should hold, so it is never landed. Nor is one with a file git was told to pass changes by in, whose clean status
// may hide an edit (checkNothingPassedBy).
func quietlyLanded(path string, base string) bool {
	if folder, partialError := partialArchive(path); partialError != nil || folder != "" {
		return false
	}
	// Without optional locks git leaves the index as it is, so a look here is never read as a touch (touchedSince).
	changes, statusError := gitOutput(path, "--no-optional-locks", "status", "--porcelain", "--ignore-submodules=all")
	if statusError != nil || changes != "" {
		return false
	}
	unlanded, unlandedError := unlandedCommits(path, base)
	if unlandedError == nil && unlanded != "" {
		markUnlanded(path)
	}
	// Last, since only a worktree that is clean and landed is about to go.
	return unlandedError == nil && unlanded == "" && checkNothingPassedBy(path) == nil
}

// checkWorktreeCeiling retires the landed, idle named worktrees (retireLandedWorktrees), then refuses, saying how many
// steward made stand and naming the oldest idle ones with the command that removes each, when the machine already
// holds its ceiling of them, so a new one at path would pass it. A nonzero code is the exit code of a refusal or a
// failure it has said.
func checkWorktreeCeiling(mainCheckout string, base string, path string) int {
	ceiling, ceilingError := worktreeCeiling()
	if ceilingError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", ceilingError)
		return 2
	}
	left, retireError := retireLandedWorktrees(mainCheckout, base, path)
	if retireError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", retireError)
		return 1
	}
	made, idle := 0, []standingWorktree{}
	for _, worktree := range left {
		if !worktree.made {
			continue
		}
		made++
		if worktree.idle {
			idle = append(idle, worktree)
		}
	}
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
