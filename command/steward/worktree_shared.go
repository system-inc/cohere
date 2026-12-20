package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/go_language/project"
)

// A worktree's submodules are shared, one read-only checkout for each pin, unless its hand asks for copies of its own
// (#51bjpvt). Each worktree that copied the TypeScript fork held its 70,000 files, and 407 worktrees on Kirk's Mac ran
// the disk at 10,000 operations a second. Go can't build cohere without the fork, since go.work names it and no module
// cache holds it, so every worktree needs it; almost none change it. So each worktree's submodule is a link to
// sharedSubmodules/<the submodule's base name>/<pin>, a worktree of the submodule's repository in the checkout of
// main's git directory, made once for each pin and read-only, so a build or a fix in one worktree can't write into what
// every other reads. Its pin is read from the worktree's own gitlink, and the shared checkout's head is held to it on
// every make and move: a link to a checkout at another commit is the failure #18dtbfz ended, when worktrees linked the
// checkout of main's submodule and built against a compiler main no longer pinned. A hand that changes the fork asks
// for a copy of its own, writable, with --with-typescript. A shared checkout no worktree links any more is retired.

// sharedSubmodulesVariable names the folder the shared checkouts are kept in. Unset, it is cohere's folder in the
// user cache, ~/Library/Caches/cohere on macOS; steward's tests set one of their own.
const sharedSubmodulesVariable = "COHERE_DEV_SHARED_SUBMODULES"

// withTypeScriptFlag asks steward worktree for submodule checkouts of the worktree's own, writable, in place of links
// to the shared ones: the TypeScript fork is cohere's one submodule.
const withTypeScriptFlag = "--with-typescript"

// sharedMakingPrefix begins the name of a shared checkout being made, in the folder it is renamed into once whole, so
// a reader never meets a checkout half written.
const sharedMakingPrefix = ".making-"

// sharedRetireAfter is how long a shared checkout no worktree links is kept before it is retired, and a making folder
// left by a make that stopped: a hand that has just made one links it within seconds, so an hour never retires one
// about to be linked.
const sharedRetireAfter = time.Hour

// sharedPinName is a shared checkout's folder name: its pin, a commit's full hex.
var sharedPinName = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// sharedSubmodulesFolder is the folder the shared checkouts are kept in: sharedSubmodulesVariable's, or cohere's in the
// user cache.
func sharedSubmodulesFolder() (string, error) {
	if folder := os.Getenv(sharedSubmodulesVariable); folder != "" {
		return folder, nil
	}
	cache, cacheError := os.UserCacheDir()
	if cacheError != nil {
		return "", fmt.Errorf("finding the user cache to keep the shared submodule checkouts in: %w", cacheError)
	}
	return filepath.Join(cache, "cohere"), nil
}

// sharedSubmoduleFolder is the folder link's submodule's shared checkouts are kept in, one for each pin, named by the
// base name of the submodule's path: the TypeScript fork's is typescript_go.
func sharedSubmoduleFolder(link project.Gitlink) (string, error) {
	folder, folderError := sharedSubmodulesFolder()
	if folderError != nil {
		return "", folderError
	}
	return filepath.Join(folder, filepath.Base(filepath.FromSlash(link.Path))), nil
}

// linkSharedSubmodule makes directory, where the worktree reads link's submodule and where nothing is now, a link to
// the shared checkout at link's pin, made first when there is none (sharedSubmoduleAt).
func linkSharedSubmodule(repository string, directory string, link project.Gitlink) error {
	shared, sharedError := sharedSubmoduleAt(repository, link)
	if sharedError != nil {
		return sharedError
	}
	if linkError := os.Symlink(shared, directory); linkError != nil {
		return fmt.Errorf("linking %s to the shared %s: %w", directory, shared, linkError)
	}
	fmt.Fprintf(streams.Errors, "steward: linked %s to the shared checkout at its pin %s, %s\n", directory,
		shortCommit(link.Pin), shared)
	return nil
}

// linksSharedAt reports whether directory, a link, points at the shared checkout of link's pin, as linkSharedSubmodule
// makes it, and that checkout is whole at the pin (sharedSubmoduleAt), so a link to a checkout at another commit is
// never kept.
func linksSharedAt(repository string, directory string, link project.Gitlink) (bool, error) {
	target, readLinkError := os.Readlink(directory)
	if readLinkError != nil {
		return false, fmt.Errorf("reading the link %s: %w", directory, readLinkError)
	}
	folder, folderError := sharedSubmoduleFolder(link)
	if folderError != nil {
		return false, folderError
	}
	if target != filepath.Join(folder, link.Pin) {
		return false, nil
	}
	if _, sharedError := sharedSubmoduleAt(repository, link); sharedError != nil {
		return false, sharedError
	}
	return true, nil
}

// sharedSubmoduleAt is the shared checkout of link's pin, read-only, made from repository, the submodule's repository
// in the checkout of main's git directory, when there is none. One whose head isn't the pin is retired and made again,
// never used. It is made under a making name beside it and renamed into place, so two hands making the same pin at
// once leave one whole checkout: the second's rename fails, and it retires its own.
func sharedSubmoduleAt(repository string, link project.Gitlink) (string, error) {
	folder, folderError := sharedSubmoduleFolder(link)
	if folderError != nil {
		return "", folderError
	}
	shared := filepath.Join(folder, link.Pin)
	held, heldError := sharedHeldPin(shared)
	switch {
	case heldError == nil && held == link.Pin:
		return shared, makeReadOnly(shared)
	case heldError == nil:
		fmt.Fprintf(
			streams.Errors,
			"steward: the shared %s is at %s, not its pin %s, so it is retired and made again\n",
			shared,
			shortCommit(held),
			shortCommit(link.Pin),
		)
		if retireError := retireSharedSubmodule(repository, shared); retireError != nil {
			return "", retireError
		}
	case !errors.Is(heldError, fs.ErrNotExist):
		return "", heldError
	}
	if holdError := submoduleHoldsPin(repository, link); holdError != nil {
		return "", holdError
	}
	if makeFolderError := os.MkdirAll(folder, 0o755); makeFolderError != nil {
		return "", fmt.Errorf("making %s: %w", folder, makeFolderError)
	}
	making := filepath.Join(folder, sharedMakingPrefix+strconv.Itoa(os.Getpid())+"-"+
		strconv.FormatInt(time.Now().UnixNano(), 10))
	if output, gitCombinedError := gitCombined("", "--git-dir="+repository, "worktree", "add", "--quiet", "--detach",
		making, link.Pin); gitCombinedError != nil {
		return "", fmt.Errorf("making the shared checkout of %s at %s from %s: %w\n%s", link.Path,
			shortCommit(link.Pin), repository, gitCombinedError, output)
	}
	// Renamed by the kernel, which refuses a folder already there that holds anything, as another hand's whole checkout
	// does; git's own worktree move would move this one into it instead. Then git is told where its worktree is now.
	if renameError := os.Rename(making, shared); renameError != nil {
		// Another hand renamed its own into place first: this one is retired, and theirs is read as any other is.
		if retireError := retireSharedSubmodule(repository, making); retireError != nil {
			return "", retireError
		}
		if held, heldError := sharedHeldPin(shared); heldError != nil || held != link.Pin {
			return "", fmt.Errorf("renaming the shared checkout into %s: %w", shared, renameError)
		}
		return shared, makeReadOnly(shared)
	}
	if output, gitCombinedError := gitCombined("", "--git-dir="+repository, "worktree", "repair",
		shared); gitCombinedError != nil {
		return "", fmt.Errorf("telling %s its shared checkout is at %s: %w\n%s", repository, shared, gitCombinedError,
			output)
	}
	fmt.Fprintf(streams.Errors, "steward: made the shared checkout of %s at its pin %s, read-only, at %s\n", link.Path,
		shortCommit(link.Pin), shared)
	return shared, makeReadOnly(shared)
}

// sharedHeldPin is the commit the shared checkout at shared has checked out, or fs.ErrNotExist when there is none.
func sharedHeldPin(shared string) (string, error) {
	if _, statError := os.Lstat(shared); statError != nil {
		return "", statError
	}
	held, gitOutputError := gitOutput(shared, "rev-parse", "HEAD")
	if gitOutputError != nil {
		return "", fmt.Errorf("reading the shared %s's head: %w", shared, gitOutputError)
	}
	return held, nil
}

// makeReadOnly takes the write permission off every folder and file of the checkout at shared, so a build, a fix or a
// formatter run through any worktree's link can't change what every worktree reads. A checkout whose own folder is
// read-only already was made so whole, and is left as it is.
func makeReadOnly(shared string) error {
	information, statError := os.Stat(shared)
	if statError != nil {
		return statError
	}
	if information.Mode().Perm()&0o222 == 0 {
		return nil
	}
	// Its folders are changed after what they hold, so the walk can still read each.
	folders := []string{}
	walkError := filepath.WalkDir(shared, func(path string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if entry.IsDir() {
			folders = append(folders, path)
			return nil
		}
		return withoutWrite(path)
	})
	if walkError != nil {
		return fmt.Errorf("making the shared %s read-only: %w", shared, walkError)
	}
	slices.Reverse(folders)
	for _, folder := range folders {
		if writeError := withoutWrite(folder); writeError != nil {
			return fmt.Errorf("making the shared %s read-only: %w", shared, writeError)
		}
	}
	return nil
}

// withoutWrite takes the write permission off path for everyone.
func withoutWrite(path string) error {
	information, statError := os.Lstat(path)
	if statError != nil {
		return statError
	}
	return os.Chmod(path, information.Mode().Perm()&^0o222)
}

// retireSharedSubmodule gives the checkout at shared its owner's write permission back, folders first, so git can
// remove what they hold, then removes it as a worktree of repository. It is read-only and nobody's work, so git is
// told to remove it whatever its status reads.
func retireSharedSubmodule(repository string, shared string) error {
	walkError := filepath.WalkDir(shared, func(path string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		information, informationError := entry.Info()
		if informationError != nil {
			return informationError
		}
		return os.Chmod(path, information.Mode().Perm()|0o200)
	})
	if walkError != nil {
		return fmt.Errorf("giving the shared %s its write permission back to retire it: %w", shared, walkError)
	}
	if output, gitCombinedError := gitCombined("", "--git-dir="+repository, "worktree", "remove", "--force",
		shared); gitCombinedError != nil {
		return fmt.Errorf("retiring the shared %s from %s: %w\n%s", shared, repository, gitCombinedError, output)
	}
	return nil
}

// retireUnlinkedSharedSubmodules retires each shared checkout of the submodules worktree's .gitmodules names that no
// worktree of the checkout of main's repository links, and each making folder a make left, once it is
// sharedRetireAfter old. It reads worktree's .gitmodules, never the checkout of main's, which may be at an older main
// that holds the submodule at another path, and says, never fails, what it couldn't retire: an old checkout costs
// disk, never a worktree its submodule.
func retireUnlinkedSharedSubmodules(mainCheckout string, worktree string) {
	repositories, repositoriesError := submoduleRepositories(mainCheckout, worktree)
	if repositoriesError != nil {
		return
	}
	listing, gitOutputError := gitOutput(mainCheckout, "worktree", "list", "--porcelain")
	if gitOutputError != nil {
		return
	}
	worktrees := listedWorktrees(listing)
	for path, repository := range repositories {
		folder, folderError := sharedSubmoduleFolder(project.Gitlink{Path: path})
		if folderError != nil {
			continue
		}
		entries, readDirectoryError := os.ReadDir(folder)
		if readDirectoryError != nil {
			continue
		}
		linked := map[string]bool{}
		for _, listed := range worktrees {
			if target, readLinkError := os.Readlink(filepath.Join(listed, filepath.FromSlash(path))); readLinkError ==
				nil {
				linked[target] = true
			}
		}
		for _, entry := range entries {
			shared := filepath.Join(folder, entry.Name())
			if !entry.IsDir() || linked[shared] || (!sharedPinName.MatchString(entry.Name()) &&
				!strings.HasPrefix(entry.Name(), sharedMakingPrefix)) {
				continue
			}
			information, informationError := entry.Info()
			if informationError != nil || time.Since(information.ModTime()) < sharedRetireAfter {
				continue
			}
			if retireError := retireSharedSubmodule(repository, shared); retireError != nil {
				fmt.Fprintf(streams.Errors, "steward: %v\n", retireError)
				continue
			}
			fmt.Fprintf(streams.Errors, "steward: retired the shared %s, which no worktree links\n", shared)
		}
	}
}
