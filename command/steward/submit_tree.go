package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/go_language/project"
	treestamp "github.com/system-inc/steward-go/source/tree"
)

// submit's tests run in one kept tree, the same path for every member's submit, never in the author's own worktree
// (#3ckdkby). Go keeps one input log per test, by the test's id, and under -trimpath that id is the same from every
// worktree, while the log names the absolute paths the test read. Each member works in a worktree of their own over the
// one shared Go cache, so a run of a package in any other tree wrote its log over this tree's, and the next run here
// hashed the other tree's paths, missed, and ran again: two submits of one head, back to back but with other trees
// tested between them, reran 235 to 339 of 456 packages, and two with nothing between them replayed every one. In one
// tree at one path, moved to each head and stamped (treestamp.Stamp) so the same content reads the same whoever wrote
// it, a submit replays what any member's submit already ran.
//
// The tree is a detached worktree of the repository beside the checkout of main (submitTreePlaces), held by one submit
// at a time through a line of one slot, so a second waits and is told who holds it. It is reused only when it is
// exactly a worktree git lists for this repository, no symbolic link, and holds nothing but its head: tests write
// nothing into the tree they test, so a file one left, or a change, is refused naming its paths, and the tree is never
// cleaned or reset, since what a test wrote there is the finding.

// submitTreeName is the kept tree's directory beside the checkout of main, and submitTreeLineName the directory of the
// line that holds it, under the user cache's cohere folder.
const (
	submitTreeName     = "cohere-submit-tree"
	submitTreeLineName = "submit-tree-line"
)

// submitTreePlaces are the kept tree's path, beside the checkout of main of worktree's repository, and its line's
// directory, made, under the pool's home (poolHome). The tree is never under the user cache directory, as the line is:
// staticcheck reads no configuration file there (honnef.co/go/tools' config.Dir skips every path under
// os.UserCacheDir, taking it for Go's build cache), so its rules' parity tests, which read one, failed in a tree there
// and pass in any worktree (#sc5qmy7 met the same skip under a keeper's `TMPDIR`).
func submitTreePlaces(worktree string) (string, string, error) {
	mainCheckout, checkoutOfMainError := checkoutOfMain(worktree)
	if checkoutOfMainError != nil {
		return "", "", checkoutOfMainError
	}
	home, poolHomeError := poolHome()
	if poolHomeError != nil {
		return "", "", poolHomeError
	}
	line := filepath.Join(userCacheDirectoryIn(home), "cohere", submitTreeLineName)
	if makeError := os.MkdirAll(line, 0o755); makeError != nil {
		return "", "", fmt.Errorf("making the line for submit's tree: %w", makeError)
	}
	return filepath.Join(filepath.Dir(mainCheckout), submitTreeName), line, nil
}

// holdSubmitTree takes submit's kept tree, waiting its turn behind another submit, checks it out at head from
// worktree's repository (placeSubmitTree), and returns it with the hold its caller releases once the tests are done.
func holdSubmitTree(worktree string, head string) (string, *heldSlot, error) {
	tree, line, placesError := submitTreePlaces(worktree)
	if placesError != nil {
		return "", nil, placesError
	}
	held, waitError := waitInLine(line, 1, "submit's tests at "+shortCommit(head), "submit tree", false, func() {
		fmt.Fprintf(streams.Errors, "steward: waiting for submit's tree, which one submit holds at a time so "+
			"every member's tests read one path, and this holds it:\n")
	})
	if waitError != nil {
		return "", nil, waitError
	}
	if placeError := placeSubmitTree(worktree, tree, head); placeError != nil {
		held.release()
		return "", nil, placeError
	}
	return tree, held, nil
}

// placeSubmitTree checks tree out at head: added as a detached worktree of worktree's repository when nothing is there,
// and moved with git switch when it is one already, which rewrites only the files that differ. Then each submodule is
// copied at the pin head names (copySubmodules), and the tree and each copied submodule are stamped (treestamp.Stamp).
// A tree it can't take as its own, or one holding anything but its head, is refused naming why, and nothing is removed.
func placeSubmitTree(worktree string, tree string, head string) error {
	information, statError := os.Lstat(tree)
	switch {
	case errors.Is(statError, fs.ErrNotExist):
		if output, addError := gitCombined(worktree, "worktree", "add", "--quiet", "--detach", tree,
			head); addError != nil {
			return fmt.Errorf("adding submit's tree at %s: %w\n%s", tree, addError, output)
		}
		fmt.Fprintf(streams.Errors, "steward: copied submit's tree at %s, at %s\n", tree, shortCommit(head))
	case statError != nil:
		return fmt.Errorf("reading submit's tree at %s: %w", tree, statError)
	case information.Mode()&fs.ModeSymlink != 0 || !information.IsDir():
		return fmt.Errorf("submit's tree at %s is not a directory of its own, so submit is not testing in it; move it "+
			"aside", tree)
	default:
		if moveError := moveSubmitTree(worktree, tree, head); moveError != nil {
			return moveError
		}
	}
	if copyError := copySubmodules(worktree, tree); copyError != nil {
		return copyError
	}
	stamped := []string{tree}
	links, gitlinksError := project.GitlinksOf(tree)
	if gitlinksError != nil {
		return gitlinksError
	}
	for _, link := range links {
		directory := filepath.Join(tree, link.Path)
		if information, statError := os.Lstat(directory); statError == nil && information.IsDir() {
			stamped = append(stamped, directory)
		}
	}
	for _, directory := range stamped {
		unstamped, stampError := treestamp.Stamp(directory, gitOutput)
		if stampError != nil {
			return fmt.Errorf("stamping %s: %w", directory, stampError)
		}
		// A freshly checked out or cleanly moved tree matches its head, so a file that doesn't was written by something
		// else while it was checked out, and its tests would read bytes no commit holds.
		if len(unstamped) > 0 {
			return fmt.Errorf("%s differs from its head in %s after it was copied, so submit is not testing in it",
				directory, strings.Join(unstamped, ", "))
		}
	}
	return nil
}

// moveSubmitTree moves tree, submit's kept tree already there, to head, refusing one that isn't a worktree of
// worktree's repository or that holds a change or a file git doesn't ignore, in itself or a copied submodule, before
// anything moves.
func moveSubmitTree(worktree string, tree string, head string) error {
	registered, isWorktreeOfError := isWorktreeOf(worktree, tree)
	if isWorktreeOfError != nil {
		return isWorktreeOfError
	}
	if !registered {
		return fmt.Errorf("submit's tree at %s is not a worktree of %s's repository, so submit is not testing in it; "+
			"move it aside", tree, worktree)
	}
	dirty, dirtyError := submitDirtyPaths(tree)
	if dirtyError != nil {
		return dirtyError
	}
	ignored, ignoredError := submitTreeIgnoredPaths(tree)
	if ignoredError != nil {
		return ignoredError
	}
	dirty = append(dirty, ignored...)
	if len(dirty) > 0 {
		return fmt.Errorf("submit's tree at %s holds %s, which no commit put there: a test wrote into the tree it "+
			"tested, which a test must never do, so submit is not testing in it; remove them by name and find the "+
			"test that wrote them", tree, strings.Join(dirty, ", "))
	}
	if code := checkCopiedSubmodulesHoldNoWork(worktree, tree, "testing in"); code != 0 {
		return fmt.Errorf("submit's tree at %s has a submodule it can't move, in the words above", tree)
	}
	if output, switchError := gitCombined(tree, "switch", "--quiet", "--detach", head); switchError != nil {
		return fmt.Errorf("moving submit's tree at %s to %s: %w\n%s", tree, shortCommit(head), switchError, output)
	}
	fmt.Fprintf(streams.Errors, "steward: moved submit's tree at %s to %s\n", tree, shortCommit(head))
	return nil
}

// submitTreeIgnoredPaths are the paths of tree git ignores, a `.cache` or a build's product a test left, as `git
// status --ignored` names them. An author's worktree keeps what it ignores, but in the kept tree nothing does: a later
// submit's tests that read that directory would judge another run's leftovers, and Go keys those reads, so one could
// replay a pass, or pass, on a file no commit holds (the Go Square's review of #711). Submodules are left out, as the
// status submitDirtyPaths reads leaves them.
func submitTreeIgnoredPaths(tree string) ([]string, error) {
	listing, statusError := gitOutput(
		tree,
		"status",
		"--porcelain",
		"-z",
		"--ignored=matching",
		"--untracked-files=all",
		"--ignore-submodules=all",
	)
	if statusError != nil {
		return nil, fmt.Errorf("reading what submit's tree at %s ignores: %w", tree, statusError)
	}
	ignored := []string{}
	for _, entry := range strings.Split(listing, "\x00") {
		if path, isIgnored := strings.CutPrefix(entry, "!! "); isIgnored {
			ignored = append(ignored, path)
		}
	}
	return ignored, nil
}
