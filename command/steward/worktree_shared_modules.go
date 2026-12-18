package main

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// A worktree this verb makes copies each submodule as a linked worktree of the checkout of main's submodule repository
// (copySubmodules), and a linked worktree's configuration is the repository's own unless the repository keeps
// configuration per worktree. So a `git submodule update` run inside such a worktree writes core.worktree, which names
// where the checkout of main's submodule keeps its files, into the configuration the checkout of main reads, as the
// worktree's own path (#xbby493). On Dec 15 that left Kirk's checkout's libraries/typescript_go pointing into a
// lint_rules worktree, and every adamic ask Loom pushed was refused for an hour, since no checkout on the Mac held the
// compiler's pin.
//
// With extensions.worktreeConfig set and core.worktree in the repository's config.worktree, which only the checkout of
// main reads, the same command writes nowhere the checkout of main reads. The verb never writes that itself: the
// repository is Kirk's, so it says the commands that move it, and goes on (system_cohere's ruling on #xbby493). What
// it refuses is a checkout of main whose core.worktree already names somewhere else, since every worktree it would
// make or move copies its submodules from a repository whose own checkout no longer reads.

// checkSharedSubmodules checks each submodule repository in the checkout of main's git directory that its own
// .gitmodules names and that exists: it refuses, exit 2, one whose core.worktree names anything but the checkout of
// main's own submodule path, saying the command that sets it back, and warns, going on, of one that keeps core.worktree
// where its linked worktrees share it, saying the commands that move it. A nonzero code is the exit code of a refusal
// or a failure it has said.
func checkSharedSubmodules(mainCheckout string) int {
	repositories, repositoriesError := submoduleRepositories(mainCheckout, mainCheckout)
	if repositoriesError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", repositoriesError)
		return 1
	}
	for _, path := range slices.Sorted(maps.Keys(repositories)) {
		repository := repositories[path]
		if _, statError := os.Stat(repository); errors.Is(statError, fs.ErrNotExist) {
			// The checkout of main never checked the submodule out, so it has no repository a worktree could rewrite.
			continue
		} else if statError != nil {
			fmt.Fprintf(streams.Errors, "steward: reading %s: %v\n", repository, statError)
			return 1
		}
		if code := checkSharedSubmodule(mainCheckout, path, repository); code != 0 {
			return code
		}
	}
	return 0
}

// checkSharedSubmodule is checkSharedSubmodules for the submodule at path in the checkout of main, whose repository
// is repository.
func checkSharedSubmodule(mainCheckout string, path string, repository string) int {
	perWorktree, readError := configurationBoolean(filepath.Join(repository, "config"), "extensions.worktreeConfig")
	if readError != nil {
		fmt.Fprintf(streams.Errors, "steward: reading %s's configuration: %v\n", repository, readError)
		return 1
	}
	shared, readError := configurationValue(filepath.Join(repository, "config"), "core.worktree")
	if readError != nil {
		fmt.Fprintf(streams.Errors, "steward: reading %s's configuration: %v\n", repository, readError)
		return 1
	}
	// The value the checkout of main reads: its config.worktree's when the repository keeps configuration per
	// worktree, else the shared one.
	effective := shared
	if perWorktree {
		own, ownError := configurationValue(filepath.Join(repository, "config.worktree"), "core.worktree")
		if ownError != nil {
			fmt.Fprintf(streams.Errors, "steward: reading %s's configuration: %v\n", repository, ownError)
			return 1
		}
		if own != "" {
			effective = own
		}
	}
	expected := filepath.Join(mainCheckout, filepath.FromSlash(path))
	if !namesDirectory(repository, effective, expected) {
		relative, relativeError := filepath.Rel(repository, expected)
		if relativeError != nil {
			relative = expected
		}
		// Set in the file the checkout of main reads it from, by --file, since a git run on the repository itself
		// refuses while its core.worktree names a directory that is gone.
		setIn := filepath.Join(repository, "config")
		if perWorktree {
			setIn = filepath.Join(repository, "config.worktree")
		}
		fmt.Fprintf(
			streams.Errors,
			"steward: the checkout of main's submodule %s reads its files from %q, its core.worktree in %s, "+
				"not from %s, so a git submodule command run in another worktree rewrote it (#xbby493), and every "+
				"worktree copied from it would copy from a repository whose own checkout no longer reads; set it "+
				"back, then run this again:\n  git config --file %s core.worktree %s\n",
			path,
			effective,
			repository,
			expected,
			shellQuoted(setIn),
			shellQuoted(relative),
		)
		return 2
	}
	if perWorktree && shared == "" {
		return 0
	}
	commands := []string{}
	if !perWorktree {
		commands = append(commands, fmt.Sprintf("git config --file %s extensions.worktreeConfig true",
			shellQuoted(filepath.Join(repository, "config"))))
	}
	commands = append(commands,
		fmt.Sprintf("git config --file %s core.worktree %s", shellQuoted(filepath.Join(repository,
			"config.worktree")), shellQuoted(effective)),
		fmt.Sprintf("git config --file %s --unset core.worktree", shellQuoted(filepath.Join(repository, "config"))))
	fmt.Fprintf(
		streams.Errors,
		"steward: warning: the checkout of main's submodule repository %s keeps core.worktree in the configuration "+
			"its linked worktrees share, so a git submodule update run in a worktree this verb makes rewrites it to "+
			"that worktree's path (#xbby493); these commands move it where only the checkout of main reads it:\n  "+
			"%s\n",
		repository,
		strings.Join(commands, "\n  "),
	)
	return 0
}

// namesDirectory reports whether value, a core.worktree read from repository, relative to it unless it is whole,
// names the directory expected, symlinks resolved on both sides. An empty value names nothing.
func namesDirectory(repository string, value string, expected string) bool {
	if value == "" {
		return false
	}
	named := value
	if !filepath.IsAbs(named) {
		named = filepath.Join(repository, named)
	}
	resolvedExpected, expectedError := filepath.EvalSymlinks(expected)
	return expectedError == nil && sameResolvedPath(named, resolvedExpected)
}

// configurationValue is key's value in the configuration file, or empty when the file or the key isn't there. The file
// is read by git from the file system's root, outside any repository, since a git run on a repository whose
// core.worktree names a directory that is gone refuses before it reads anything, which is the case refused here.
func configurationValue(file string, key string) (string, error) {
	if _, statError := os.Stat(file); errors.Is(statError, fs.ErrNotExist) {
		return "", nil
	}
	value, gitOutputError := gitOutput(string(filepath.Separator), "config", "--file", file, "--get", key)
	var exited *exec.ExitError
	// git config exits 1 when the key isn't set.
	if errors.As(gitOutputError, &exited) && exited.ExitCode() == 1 {
		return "", nil
	}
	return value, gitOutputError
}

// configurationBoolean is key read as a boolean from the configuration file, false when it isn't set, read as
// configurationValue reads one.
func configurationBoolean(file string, key string) (bool, error) {
	value, gitOutputError := gitOutput(string(filepath.Separator), "config", "--file", file, "--bool", "--get", key)
	var exited *exec.ExitError
	if errors.As(gitOutputError, &exited) && exited.ExitCode() == 1 {
		return false, nil
	}
	if gitOutputError != nil {
		return false, gitOutputError
	}
	return value == "true", nil
}
