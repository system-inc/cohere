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
// in the checkout of main's git directory, when there is none. One is linked only when its head is the pin and git sees
// nothing changed or added in it (sharedStale): a file changed by hand under the right head would otherwise be built
// against by every worktree. One that fails that, or whose head can't be read, is made again beside it and swapped in,
// so the hands reading through it lose it for the length of two renames, never of a whole checkout's making, and the
// old one is retired. A new one is made under a making name and renamed into place by the kernel, which refuses a
// folder already there, so two hands making the same pin at once leave one whole checkout; the second retires its
// own. Every time it is linked its folder's time is set to now (keepShared), so a pin ages by when it was last linked.
func sharedSubmoduleAt(repository string, link project.Gitlink) (string, error) {
	folder, folderError := sharedSubmoduleFolder(link)
	if folderError != nil {
		return "", folderError
	}
	shared := filepath.Join(folder, link.Pin)
	stale, staleError := sharedStale(shared, link.Pin)
	switch {
	case errors.Is(staleError, fs.ErrNotExist):
	case staleError != nil:
		return "", staleError
	case stale == "":
		return shared, keepShared(shared)
	default:
		fmt.Fprintf(streams.Errors, "steward: the shared %s %s, so it is made again beside it and swapped in\n",
			shared, stale)
	}
	making, makingError := makeSharedBeside(repository, folder, link)
	if makingError != nil {
		return "", makingError
	}
	if stale != "" {
		return shared, swapShared(repository, folder, making, shared, link.Pin)
	}
	// Renamed by the kernel, which refuses a folder already there that holds anything, as another hand's whole checkout
	// does; git's own worktree move would move this one into it instead. Then git is told where its worktree is now.
	if renameError := os.Rename(making, shared); renameError != nil {
		// Another hand renamed its own into place first: this one is retired, and theirs is read as any other is.
		if retireError := retireSharedSubmodule(repository, making); retireError != nil {
			return "", retireError
		}
		if theirs, theirsError := sharedStale(shared, link.Pin); theirsError != nil || theirs != "" {
			return "", fmt.Errorf("renaming the shared checkout into %s: %w", shared, renameError)
		}
		return shared, keepShared(shared)
	}
	if repairError := repairShared(repository, shared); repairError != nil {
		return "", repairError
	}
	fmt.Fprintf(streams.Errors, "steward: made the shared checkout of %s at its pin %s, read-only, at %s\n", link.Path,
		shortCommit(link.Pin), shared)
	return shared, keepShared(shared)
}

// makeSharedBeside makes a checkout of link's pin from repository under a making name in folder, beside where the
// shared one is kept, and returns its path.
func makeSharedBeside(repository string, folder string, link project.Gitlink) (string, error) {
	if holdError := submoduleHoldsPin(repository, link); holdError != nil {
		return "", holdError
	}
	if makeFolderError := os.MkdirAll(folder, 0o755); makeFolderError != nil {
		return "", fmt.Errorf("making %s: %w", folder, makeFolderError)
	}
	making := filepath.Join(folder, sharedMakingPrefix+strconv.Itoa(os.Getpid())+"-"+
		strconv.FormatInt(time.Now().UnixNano(), 10))
	if output, gitCombinedError := addRegisteredWorktree(repository, "", []string{"--git-dir=" + repository}, making,
		link.Pin, false); gitCombinedError != nil {
		return "", fmt.Errorf("making the shared checkout of %s at %s from %s: %w\n%s", link.Path,
			shortCommit(link.Pin), repository, gitCombinedError, output)
	}
	return making, nil
}

// swapShared puts making, a whole checkout of pin, in the place of shared, one that can't be linked: shared is
// renamed aside first, then making into its place, each a rename, and git is told where both are now. The one aside
// is retired; one git can't retire, as a checkout whose git directory a crash broke, is left aside, said, for its
// owner. Another hand that swapped its own in first is left in place, and this one retired.
func swapShared(repository string, folder string, making string, shared string, pin string) error {
	if theirs, theirsError := sharedStale(shared, pin); theirsError == nil && theirs == "" {
		if retireError := retireSharedSubmodule(repository, making); retireError != nil {
			return retireError
		}
		return keepShared(shared)
	}
	aside := filepath.Join(folder, sharedMakingPrefix+"retired-"+strconv.Itoa(os.Getpid())+"-"+
		strconv.FormatInt(time.Now().UnixNano(), 10))
	if renameError := os.Rename(shared, aside); renameError != nil && !errors.Is(renameError, fs.ErrNotExist) {
		return fmt.Errorf("moving the shared %s aside to make it again: %w", shared, renameError)
	}
	if renameError := os.Rename(making, shared); renameError != nil {
		return fmt.Errorf("renaming the shared checkout made again into %s: %w", shared, renameError)
	}
	if repairError := repairShared(repository, shared); repairError != nil {
		return repairError
	}
	if _, statError := os.Lstat(aside); statError == nil {
		// Ignored: an aside git can't repair is retired below or left, said either way.
		_ = repairShared(repository, aside)
		if retireError := retireSharedSubmodule(repository, aside); retireError != nil {
			fmt.Fprintf(streams.Errors, "steward: left %s aside, which couldn't be retired: %v\n", aside, retireError)
		}
	}
	fmt.Fprintf(streams.Errors, "steward: made the shared %s again at its pin %s\n", shared, shortCommit(pin))
	return keepShared(shared)
}

// repairShared tells repository, the submodule's repository, that its worktree is now at shared, after a rename. The
// checkout's .git file names its registration in repository, worktrees/<id>, unchanged by the rename, and that
// registration's gitdir file names where the checkout's .git file is (gitrepository-layout), so that one file is
// rewritten, and nothing else repository registers is read. `git worktree repair` would read and rewrite every worktree
// repository registers before the one it names, and stops at one it can't write, as another hand's checkout is while
// that hand retires it.
func repairShared(repository string, shared string) error {
	named, gitDirectoryError := worktreeGitDirectory(shared)
	if gitDirectoryError != nil {
		return gitDirectoryError
	}
	registration, registrationError := filepath.EvalSymlinks(named)
	if registrationError != nil {
		return fmt.Errorf("finding %s, the registration %s's .git names: %w", named, shared, registrationError)
	}
	registrations, registrationsError := filepath.EvalSymlinks(filepath.Join(repository, "worktrees"))
	if registrationsError != nil {
		return fmt.Errorf("finding %s's registrations: %w", repository, registrationsError)
	}
	if filepath.Dir(registration) != registrations {
		return fmt.Errorf("%s's .git names %s, which is no registration of %s", shared, registration, repository)
	}
	place, placeError := filepath.EvalSymlinks(shared)
	if placeError != nil {
		return fmt.Errorf("finding where %s is: %w", shared, placeError)
	}
	// Written beside and renamed over it, so a git reading the registration at that moment reads one whole path.
	written, createError := os.CreateTemp(registration, "gitdir-")
	if createError != nil {
		return fmt.Errorf("telling %s its shared checkout is at %s: %w", repository, shared, createError)
	}
	_, writeError := written.WriteString(filepath.Join(place, ".git") + "\n")
	closeError := written.Close()
	if writeError == nil {
		writeError = closeError
	}
	if writeError == nil {
		writeError = os.Rename(written.Name(), filepath.Join(registration, "gitdir"))
	}
	if writeError != nil {
		// Ignored: the write's own failure is the one said; a file left beside is no registration git reads.
		_ = os.Remove(written.Name())
		return fmt.Errorf("telling %s its shared checkout is at %s: %w", repository, shared, writeError)
	}
	return nil
}

// sharedStale says why the shared checkout at shared can't be linked at pin, empty when it can: its head isn't pin,
// its head can't be read, or git sees a file changed, added or left untracked in it. It returns fs.ErrNotExist when
// there is no checkout there.
func sharedStale(shared string, pin string) (string, error) {
	if _, statError := os.Lstat(shared); statError != nil {
		return "", statError
	}
	held, gitOutputError := gitOutput(shared, "rev-parse", "HEAD")
	if gitOutputError != nil {
		return fmt.Sprintf("has a head that can't be read (%v)", gitOutputError), nil
	}
	if held != pin {
		return fmt.Sprintf("is at %s, not its pin %s", shortCommit(held), shortCommit(pin)), nil
	}
	changes, statusError := gitOutput(shared, "status", "--porcelain", "--untracked-files=all")
	if statusError != nil {
		return fmt.Sprintf("has a status that can't be read (%v)", statusError), nil
	}
	if changes != "" {
		return "holds files git sees changed or added: " + strings.ReplaceAll(changes, "\n", ", "), nil
	}
	return "", nil
}

// keepShared makes the checkout at shared read-only (makeReadOnly) and sets its folder's time to now, which is when a
// worktree last linked it, so a pin linked a minute ago is never retired as old (retireUnlinkedSharedSubmodules).
func keepShared(shared string) error {
	if readOnlyError := makeReadOnly(shared); readOnlyError != nil {
		return readOnlyError
	}
	now := time.Now()
	if changeTimesError := os.Chtimes(shared, now, now); changeTimesError != nil {
		return fmt.Errorf("marking when the shared %s was last linked: %w", shared, changeTimesError)
	}
	return nil
}

// makeReadOnly takes the write permission off every folder and file of the checkout at shared that has it, so a
// build, a fix or a formatter run through any worktree's link can't change what every worktree reads. Every file is
// read each time, so one made writable inside a read-only folder is found.
func makeReadOnly(shared string) error {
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

// withoutWrite takes the write permission off path for everyone, when it has any.
func withoutWrite(path string) error {
	information, statError := os.Lstat(path)
	if statError != nil {
		return statError
	}
	if information.Mode().Perm()&0o222 == 0 {
		return nil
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
	if output, gitCombinedError := registeredGitCombined(repository, "", "--git-dir="+repository, "worktree", "remove",
		"--force", shared); gitCombinedError != nil {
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
	common, commonError := commonGitDirectory(mainCheckout)
	if commonError != nil {
		return
	}
	listing, gitOutputError := registeredGitOutput(common, mainCheckout, "worktree", "list", "--porcelain")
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

// markLinkedSubmodule marks link's gitlink in the worktree's index skip-worktree when the worktree reads the submodule
// through a link, and clears the mark when it holds a checkout of its own. git reads a link at a submodule's path as
// the submodule replaced by a link: `git status` exits 128 ("expected submodule path not to be a symbolic link"), and
// `git commit -a` would record the gitlink as a link, the breakage ee1660af was. Marked, git leaves the path alone,
// and the gitlink stays what the commit holds.
func markLinkedSubmodule(worktree string, link project.Gitlink) error {
	information, statError := os.Lstat(filepath.Join(worktree, filepath.FromSlash(link.Path)))
	if errors.Is(statError, fs.ErrNotExist) {
		return nil
	}
	if statError != nil {
		return statError
	}
	mark := "--no-skip-worktree"
	if information.Mode()&fs.ModeSymlink != 0 {
		mark = "--skip-worktree"
	}
	if output, gitCombinedError := gitCombined(
		worktree,
		"update-index",
		mark,
		"--",
		link.Path,
	); gitCombinedError != nil {
		return fmt.Errorf("marking %s's submodule %s %s: %w\n%s", worktree, link.Path, mark, gitCombinedError, output)
	}
	return nil
}
