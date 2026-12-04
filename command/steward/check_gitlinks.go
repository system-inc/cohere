package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/system-inc/cohere/internal/go_language/project"
)

// checkSubmodules requires every submodule of the worktree to be checked out at the commit its tree
// records, so the gate builds against what lands. The checkout may be the submodule itself, a linked
// worktree of it, or a symlink to another checkout's, as most of the house's worktrees are made: whichever,
// its head must be the pin.
func checkSubmodules(worktree string) error {
	links, gitlinksOfError := project.GitlinksOf(worktree)
	if gitlinksOfError != nil {
		return gitlinksOfError
	}
	for _, link := range links {
		pin, path := link.Pin, link.Path
		directory := filepath.Join(worktree, path)
		notCheckedOut := fmt.Errorf(
			"%s's submodule %s is not checked out, so the gate could not build against its pin %s",
			worktree,
			path,
			shortCommit(pin),
		)
		// An empty directory is a submodule never checked out, and git run in it answers for the repository
		// around it, so its top level has to be the submodule's own path, symlinks resolved.
		top, gitOutputError := gitOutput(directory, "rev-parse", "--show-toplevel")
		if gitOutputError != nil {
			return notCheckedOut
		}
		resolvedTop, topError := filepath.EvalSymlinks(top)
		resolvedDirectory, directoryError := filepath.EvalSymlinks(directory)
		if topError != nil || directoryError != nil || resolvedTop != resolvedDirectory {
			return notCheckedOut
		}
		head, gitOutputError := gitOutput(directory, "rev-parse", "HEAD")
		if gitOutputError != nil {
			return fmt.Errorf("reading %s's head: %w", directory, gitOutputError)
		}
		if head != pin {
			return fmt.Errorf("%s's %s is at %s, and the tree being landed pins %s, so the gate would build against "+
				"the wrong one: move it (git -C %s checkout --detach %s), or point it at a checkout that is, and land again",
				worktree, path, shortCommit(head), shortCommit(pin), filepath.Join(worktree, path), pin)
		}
	}
	return nil
}

// gitlinkMode is the mode git records a submodule's pin under.
const gitlinkMode = "160000"

// checkGitlinks refuses a commit that records a submodule its `.gitmodules` names as anything but a gitlink.
// Most of the house's worktrees have TypeScript a symlink on disk, so a `git add` of it there stages the
// symlink, mode 120000, in the submodule's place, and a merge committed one on 2026-11-05 (ee1660af). With no
// gitlink nothing marked the fork as a submodule: a bare cohere at the root walked into it, and a whole-module
// test run took in its packages, which panic under -trimpath. No gate failed, since each tests a disk where the
// symlink resolves, so this reads the commit, never the disk, and runs before the tests, in seconds.
func checkGitlinks(repository string, commit string) error {
	resolved, gitOutputError := gitOutput(repository, "rev-parse", "--verify", commit+"^{commit}")
	if gitOutputError != nil {
		return fmt.Errorf("reading the commit %s to check its submodules: %w", commit, gitOutputError)
	}
	declared, gitOutputError := gitOutput(repository, "ls-tree", resolved, "--", ".gitmodules")
	if gitOutputError != nil {
		return fmt.Errorf("reading %s's .gitmodules: %w", shortCommit(resolved), gitOutputError)
	}
	if declared == "" {
		return nil
	}
	// -z, so a path is read whole: each setting is its key, a newline, and its value.
	settings, gitOutputError := gitOutput(repository, "config", "--blob", resolved+":.gitmodules", "--list", "-z")
	if gitOutputError != nil {
		return fmt.Errorf("reading %s's .gitmodules: %w", shortCommit(resolved), gitOutputError)
	}
	for _, setting := range strings.Split(settings, "\x00") {
		key, path, found := strings.Cut(setting, "\n")
		if !found || !strings.HasPrefix(key, "submodule.") || !strings.HasSuffix(key, ".path") {
			continue
		}
		mode, treeModeError := treeMode(gitOutput, repository, resolved, path)
		if treeModeError != nil {
			return treeModeError
		}
		if mode == gitlinkMode {
			continue
		}
		recorded := "nothing"
		if mode != "" {
			recorded = "mode " + mode
		}
		return fmt.Errorf("%s records %s, which .gitmodules names a submodule, as %s, not a gitlink (mode %s): "+
			"restore the gitlink in the index with `git update-index --cacheinfo %s,%s,%s` and commit, "+
			"never `git add` the symlink", shortCommit(resolved), path, recorded, gitlinkMode, gitlinkMode,
			parentPin(repository, resolved, path), path)
	}
	return nil
}

// treeMode is the mode a commit records a path under, or empty when it records nothing there.
func treeMode(git gitReader, repository string, commit string, path string) (string, error) {
	entry, gitOutputError := git(repository, "ls-tree", commit, "--", path)
	if gitOutputError != nil {
		return "", fmt.Errorf("reading %s at %s: %w", path, shortCommit(commit), gitOutputError)
	}
	if fields := strings.Fields(entry); len(fields) > 0 {
		return fields[0], nil
	}
	return "", nil
}

// parentPin is the commit a submodule is pinned at in the first of a commit's parents to record it as a gitlink,
// what a refusal tells its reader to restore, or a placeholder naming what goes there when none does.
func parentPin(repository string, commit string, path string) string {
	// Ignored: a parent that can't be read leaves the placeholder, and the refusal itself is already certain.
	parents, _ := gitOutput(repository, "rev-parse", commit+"^@")
	for _, parent := range strings.Fields(parents) {
		// Ignored: as above.
		entry, _ := gitOutput(repository, "ls-tree", parent, "--", path)
		if fields := strings.Fields(entry); len(fields) >= 3 && fields[0] == gitlinkMode {
			return fields[2]
		}
	}
	return "<the commit it pins>"
}
