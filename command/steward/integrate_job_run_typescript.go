package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// Where a merge holds its compiler is the merge's to say, a pull request's among them, and its tree can commit links
// as well as the gitlink: on a case-insensitive volume a link `evil` stands where a gitlink at `EVIL/X` would, so a
// path that is plain as text resolves outside the tree on disk. So the path is held to the merge's tree before
// anything is copied (compilerPin), and to the disk right before each act at the compiler's place
// (typescript_submodule.CheckPlace), and every remove at that place goes through an os.Root of the tree, which
// refuses a path that resolves outside it.

// compilerPin is the commit's pin of its compiler at path, read from its tree (typescript_submodule.Gitlink), or empty
// when it holds none, which only a commit with no `.gitmodules` may: one whose `.gitmodules` names the compiler at a
// path it holds no gitlink at is refused, since nothing would be copied there and the job's end would still act there.
// It refuses an entry at path that is no gitlink, an ancestor that is no directory, and a name beside the path's
// that collides with it in case.
func compilerPin(repository string, commit string, path string) (string, error) {
	pin, gitlinkError := typescript_submodule.Gitlink(repository, commit, path)
	if gitlinkError != nil {
		return "", gitlinkError
	}
	if pin != "" {
		return pin, nil
	}
	held, heldError := typescript_submodule.HoldsGitmodules(repository, commit)
	if heldError != nil {
		return "", heldError
	}
	if held {
		return "", fmt.Errorf("its .gitmodules names the compiler at %s, where its tree holds no gitlink", path)
	}
	return "", nil
}

// typeScriptPlace is where the copied tree holds the merge's TypeScript, at the path the merge's `.gitmodules` names.
func (job *integrateJobRun) typeScriptPlace() string {
	return filepath.Join(job.tree, filepath.FromSlash(job.typeScript))
}

// withinTree runs work with an os.Root of tree, closed after, so what work removes, makes or renames is refused when
// its path resolves outside tree.
func withinTree(tree string, work func(root *os.Root) error) error {
	root, openError := os.OpenRoot(tree)
	if openError != nil {
		return openError
	}
	workError := work(root)
	return errors.Join(workError, root.Close())
}

// copyTypeScript checks TypeScript out at path beneath tree, at pin, a worktree of the integrate job's TypeScript
// mirror kept across jobs, once the place is proven reached through real directories alone.
func copyTypeScript(mirror string, tree string, path string, pin string) error {
	if checkError := typescript_submodule.CheckPlace(tree, path); checkError != nil {
		return checkError
	}
	place := filepath.Join(tree, filepath.FromSlash(path))
	if _, statError := os.Lstat(filepath.Join(place, ".git")); statError != nil {
		if removeError := withinTree(tree, func(root *os.Root) error {
			// Ignored: the gitlink's empty directory goes so the worktree can take its place, and one that isn't
			// empty makes the add below fail in git's words.
			_ = root.Remove(filepath.FromSlash(path))
			return nil
		}); removeError != nil {
			return removeError
		}
		if output, addError := gitCombined(mirror, "worktree", "add", "--quiet", "--force", "--detach", place,
			pin); addError != nil {
			return fmt.Errorf("%w: %s", addError, output)
		}
	}
	// Again right before git acts in it, since the add above put a checkout where there was none.
	if checkError := typescript_submodule.CheckPlace(tree, path); checkError != nil {
		return checkError
	}
	if output, checkoutError := gitCombined(place, "checkout", "--quiet", "--detach", "--force",
		pin); checkoutError != nil {
		return fmt.Errorf("%w: %s", checkoutError, output)
	}
	return nil
}
