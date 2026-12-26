package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/go_language/project"
)

// What keeps a worktree from being archived (worktree_archive.go): somebody in it, something in it touched within a
// week, and anything it holds that an archive of its commits, changes and untracked files wouldn't.

// unarchivedCaches is the names of files and folders git ignores that go with their worktree unarchived: cohere's and
// SwiftPM's caches, which the next run makes again, and Finder's notes on a folder's window.
var unarchivedCaches = []string{".cache", ".build", ".DS_Store"}

// checkArchiveGates looks at the worktree at path and reads it whole, each copy of a submodule it has too, the worktree
// first, with the branch it is on, or is why it isn't to be archived. The gates that read little come first.
func checkArchiveGates(mainCheckout string, path string, base string) ([]standingCheckout, string, error) {
	if wholeError := checkWhole(mainCheckout, path); wholeError != nil {
		return nil, "", wholeError
	}
	if reason := keptReason(path); reason != "" {
		return nil, "", fmt.Errorf("it is kept: %s", reason)
	}
	inUse, useError := worktreeInUse(path)
	if useError != nil {
		return nil, "", useError
	}
	if inUse != "" {
		return nil, "", errors.New(inUse)
	}
	checkouts, branch, readError := readWorktree(mainCheckout, path, base)
	if readError != nil {
		return nil, "", readError
	}
	// A clean worktree whose own copy of a submodule holds work is no landed one: a removal refuses it.
	copyHoldsWork := slices.ContainsFunc(checkouts[1:], func(checkout standingCheckout) bool {
		return checkout.holdsWork
	})
	if !copyHoldsWork && leftUnlanded(path, base) == "" {
		return nil, "", fmt.Errorf("its work has landed, so there is nothing to archive; steward worktree remove %s "+
			"retires it", worktreeName(path))
	}
	return checkouts, branch, nil
}

// worktreeInUse says how the worktree at path is in use, empty when nobody works in it and nothing in it was touched
// for worktreeArchivedAfter, or why that can't be told.
func worktreeInUse(path string) (string, error) {
	working, workingError := worksIn(path, workingFolders)
	if workingError != nil || working != "" {
		return working, workingError
	}
	touched, touchedError := touchedSince(path, time.Now().Add(-worktreeArchivedAfter))
	if touchedError != nil || touched == "" {
		return "", touchedError
	}
	return fmt.Sprintf("%s was touched within a week", touched), nil
}

// touchedSince is the first file or folder found in the worktree at path, or in its git directory, written since the
// time given, empty when none was, and an error when one can't be read. Folders count, since a file moved in keeps its
// old time and one taken out leaves none, and both write the folder. A copy of a submodule and its git directory are
// read too. Left out are a submodule that is a link, whose files are every worktree's, the cache at the top of each
// checkout, which any run of cohere writes, what Finder writes as someone looks at a folder (firstTouched), and in a
// git directory its own folder's time and every marker of steward's but stewardActiveMarker, since steward writes those
// while it only looks.
//
// It refuses a repository standing inside the worktree, any `.git` it meets that isn't the worktree's or a submodule's
// (strayRepository): git may list such a folder as files of the worktree's own, and never lists what makes it a
// repository.
func touchedSince(path string, since time.Time) (string, error) {
	links, linksError := project.GitlinksOf(path)
	if linksError != nil {
		return "", linksError
	}
	linked, checkouts := map[string]bool{}, []string{path}
	for _, link := range links {
		directory := filepath.Join(path, filepath.FromSlash(link.Path))
		information, statError := os.Lstat(directory)
		if statError == nil && information.Mode()&fs.ModeSymlink != 0 {
			linked[directory] = true
		} else if _, statError := os.Lstat(filepath.Join(directory, ".git")); statError == nil {
			checkouts = append(checkouts, directory)
		}
	}
	for _, checkout := range checkouts {
		gitDirectory, gitDirectoryError := worktreeGitDirectory(checkout)
		if gitDirectoryError != nil {
			return "", gitDirectoryError
		}
		passed := map[string]bool{gitDirectory: true}
		for _, marker := range []string{stewardMadeMarker, stewardUnlandedMarker, stewardLeftMarker,
			stewardKeepMarker, stewardPartialMarker} {
			passed[filepath.Join(gitDirectory, marker)] = true
		}
		if touched, walkError := firstTouched(gitDirectory, since, passed, nil); touched != "" || walkError != nil {
			return touched, walkError
		}
	}
	own := map[string]bool{}
	for _, checkout := range checkouts {
		linked[filepath.Join(checkout, ".cache")] = true
		own[filepath.Join(checkout, ".git")] = true
	}
	return firstTouched(path, since, linked, func(met string) error {
		if filepath.Base(met) != ".git" || own[met] {
			return nil
		}
		return strayRepository(path, filepath.Dir(met))
	})
}

// strayRepository refuses the repository at directory, inside the worktree at path, unless it is in one of
// unarchivedCaches that git ignores, as the packages SwiftPM checks out in its .build are.
func strayRepository(path string, directory string) error {
	relative, relativeError := filepath.Rel(path, directory)
	if relativeError != nil {
		return relativeError
	}
	inside := filepath.ToSlash(relative)
	if inUnarchivedCache(inside) {
		if _, ignoredError := quietGit(path, "check-ignore", "--quiet", "--", inside); ignoredError == nil {
			return nil
		}
	}
	return fmt.Errorf("it holds a repository of its own at %s, which no archive of it would hold", inside)
}

// inUnarchivedCache reports whether file, a slash path, is one of unarchivedCaches or beneath one.
func inUnarchivedCache(file string) bool {
	return slices.ContainsFunc(strings.Split(file, "/"), func(part string) bool {
		return slices.Contains(unarchivedCaches, part)
	})
}

// firstTouched is the first file or folder beneath root, root itself among them, written since the time given, passing
// by those in passed and, for a folder of them other than root, everything in it, and by what Finder wrote: its
// folderNotes, and a folder last written by their birth (finderLastWrote). A file taken out before Finder looked leaves
// no other trace, and isn't seen. met, when it isn't nil, is handed each before its time is read, and stops the walk
// with an error.
func firstTouched(root string, since time.Time, passed map[string]bool, met func(path string) error) (string, error) {
	touched := ""
	walkError := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		if passed[path] {
			if entry.IsDir() && path != root {
				return fs.SkipDir
			}
			return nil
		}
		if met != nil {
			if metError := met(path); metError != nil {
				return metError
			}
		}
		information, informationError := entry.Info()
		if informationError != nil {
			return informationError
		}
		if information.ModTime().Before(since) || information.Mode().IsRegular() && entry.Name() == folderNotes ||
			entry.IsDir() && finderLastWrote(path, information.ModTime()) {
			return nil
		}
		touched = path
		return fs.SkipAll
	})
	return touched, walkError
}

// checkArchivable is why the checkout at directory, a worktree or its own copy of a submodule, holds something an
// archive of its commits, changes and untracked files wouldn't, or nil when it holds nothing else.
func checkArchivable(directory string) error {
	gitDirectory, gitDirectoryError := worktreeGitDirectory(directory)
	if gitDirectoryError != nil {
		return gitDirectoryError
	}
	for name, said := range map[string]string{
		"locked":           "its git worktree is locked",
		"MERGE_HEAD":       "it is in the middle of a merge",
		"CHERRY_PICK_HEAD": "it is in the middle of a cherry-pick",
		"REVERT_HEAD":      "it is in the middle of a revert",
		"BISECT_LOG":       "it is in the middle of a bisect",
		"rebase-merge":     "it is in the middle of a rebase",
		"rebase-apply":     "it is in the middle of a rebase",
		"sequencer":        "it is in the middle of a cherry-pick or a revert",
	} {
		if _, statError := os.Lstat(filepath.Join(gitDirectory, name)); !errors.Is(statError, fs.ErrNotExist) {
			return errors.Join(errors.New(said), statError)
		}
	}
	modules, readError := os.ReadDir(filepath.Join(gitDirectory, "modules"))
	if readError != nil && !errors.Is(readError, fs.ErrNotExist) {
		return readError
	}
	if len(modules) > 0 {
		return fmt.Errorf("its git folder holds a repository under modules, %s", modules[0].Name())
	}
	reference, walkError := firstFile(filepath.Join(gitDirectory, "refs"))
	if walkError != nil {
		return walkError
	}
	if reference != "" {
		return fmt.Errorf("its git folder holds a ref of its own, %s", reference)
	}
	if stagedError := checkNothingStagedAlone(directory); stagedError != nil {
		return stagedError
	}
	if passedByError := checkNothingPassedBy(directory); passedByError != nil {
		return passedByError
	}
	return checkIgnoredAreCaches(directory)
}

// firstFile is the first file found beneath folder, empty when there is none or no folder.
func firstFile(folder string) (string, error) {
	found := ""
	walkError := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, walkError error) error {
		if walkError != nil || entry.IsDir() {
			return walkError
		}
		found = path
		return fs.SkipAll
	})
	if errors.Is(walkError, fs.ErrNotExist) {
		return "", nil
	}
	return found, walkError
}

// checkNothingStagedAlone refuses a checkout whose index holds what neither its head nor its files do: a file staged
// and then changed again or deleted, a path a merge left in conflict, or a submodule's new pin. An archive holds the
// files, and that content would be lost.
func checkNothingStagedAlone(directory string) error {
	entries, statusError := quietPaths(directory, "status", "--porcelain", "-z", "--no-renames",
		"--untracked-files=no", "--ignore-submodules=all")
	if statusError != nil {
		return statusError
	}
	for _, entry := range entries {
		if len(entry) > 3 && entry[0] != ' ' && entry[1] != ' ' {
			return fmt.Errorf("%s is staged with content its file doesn't hold", entry[3:])
		}
	}
	staged, stagedError := gitOutput(directory, "diff-index", "--cached", "--raw", "--no-renames",
		"--ignore-submodules=none", "HEAD")
	if stagedError != nil {
		return stagedError
	}
	for line := range strings.SplitSeq(staged, "\n") {
		if change, file, isChange := strings.Cut(line, "\t"); isChange && strings.Contains(change, "160000") {
			return fmt.Errorf("the submodule %s is staged at another commit than its head pins", file)
		}
	}
	return nil
}

// checkIgnoredAreCaches refuses a checkout holding a file git ignores that isn't one of unarchivedCaches: it shows in
// no status, no archive holds it, and the removal would take it. Every way out asks it, where the checkout stands and
// in the last look, and says the first such file, how many there are, and what deletes it.
//
// git lists an ignored folder by its name without going into it, so what it costs is reading the tree and not what a
// cache holds: up to seconds on a tree nothing has read yet, and 0.1 to 0.9 s once a status has. So it is asked last,
// of a checkout the status and every other check has let go.
func checkIgnoredAreCaches(directory string) error {
	list := []string{"ls-files", "--others", "--ignored", "--exclude-standard", "-z"}
	// Folders first, whole, so a cache's hundred thousand files aren't listed.
	ignored, ignoredError := quietPaths(directory, append(slices.Clone(list), "--directory")...)
	if ignoredError != nil {
		return ignoredError
	}
	held := []string{}
	for _, listed := range ignored {
		if inUnarchivedCache(listed) {
			continue
		}
		files := []string{listed}
		if strings.HasSuffix(listed, "/") {
			within, withinError := quietPaths(directory, append(slices.Clone(list), "--", ":(top,literal)"+listed)...)
			if withinError != nil {
				return withinError
			}
			files = within
		}
		for _, file := range files {
			if !inUnarchivedCache(file) {
				held = append(held, file)
			}
		}
	}
	if len(held) == 0 {
		return nil
	}
	// git lists a folder holding nothing but ignored files, and each file in it as well.
	slices.Sort(held)
	held = slices.Compact(held)
	what := held[0] + ", which git ignores, so it shows in no status and in no archive"
	if len(held) > 1 {
		what = fmt.Sprintf("%d files git ignores, first %s, which show in no status and in no archive", len(held),
			held[0])
	}
	return fmt.Errorf("it holds %s; move it out, or delete it with rm %s", what,
		shellQuoted(filepath.Join(directory, filepath.FromSlash(held[0]))))
}

// checkIgnoredIn is checkIgnoredAreCaches for each of checkouts, by its place beneath path: a worktree and its own
// copies of submodules, or those copies alone.
func checkIgnoredIn(path string, checkouts []registeredCheckout) error {
	for _, checkout := range checkouts {
		if ignoredError := checkIgnoredAreCaches(filepath.Join(path, checkout.place)); ignoredError != nil {
			return ignoredError
		}
	}
	return nil
}

// submoduleCheckouts is each copy of its own the worktree at path has of a submodule, a worktree of the submodule's
// repository in the checkout of main's git directory, read whole when it holds work and by its head alone when it
// doesn't. A submodule that is a link or an empty folder holds nothing. It refuses any other checkout, and a pin the
// submodule's repository could lose, since no archive would bring that submodule back.
func submoduleCheckouts(mainCheckout string, worktree string, base string) ([]standingCheckout, error) {
	links, linksError := project.GitlinksOf(worktree)
	if linksError != nil {
		return nil, linksError
	}
	repositories, repositoriesError := submoduleRepositories(mainCheckout, worktree)
	if repositoriesError != nil {
		return nil, repositoriesError
	}
	copies := []standingCheckout{}
	// prefixed is each copy that holds work by the prefix its files have in an archive (archivedPrefix), its letters'
	// case passed over, since macOS's file system does.
	prefixed := map[string]string{}
	for _, link := range links {
		// Ignored: main may hold no submodule there, and then vouches for no pin.
		mainPin, _ := gitOutput(mainCheckout, "rev-parse", "--quiet", "--verify", base+":"+link.Path)
		repository := repositories[link.Path]
		heads := []string{}
		if directory := filepath.Join(worktree, filepath.FromSlash(link.Path)); holdsFiles(directory) {
			// Ignored: a listing that can't be read leaves it false, which is refused.
			if copied, _ := isCopiedFrom(repository, directory); repository == "" || !copied {
				return nil, fmt.Errorf("its submodule %s is checked out in it by another road than steward's",
					link.Path)
			}
			checkout, checkoutError := readSubmodule(repository, directory, link, mainPin)
			if checkoutError != nil {
				return nil, fmt.Errorf("its submodule %s: %w", link.Path, checkoutError)
			}
			if checkout.holdsWork {
				prefix := strings.ToLower(archivedPrefix(link.Path))
				if other, taken := prefixed[prefix]; taken {
					return nil, fmt.Errorf("its submodules %s and %s both hold work, and their files in an archive "+
						"would share their names", other, link.Path)
				}
				prefixed[prefix] = link.Path
				heads = append(heads, checkout.reading.head)
			}
			copies = append(copies, checkout)
		}
		if link.Pin == mainPin {
			continue
		}
		if repository == "" {
			return nil, fmt.Errorf("its submodule %s has no repository to bring it back from", link.Path)
		}
		unheld, unheldError := submoduleCommitsUnheld(repository, link.Pin, mainPin, heads...)
		if unheldError != nil || unheld {
			return nil, errors.Join(fmt.Errorf("its submodule %s is pinned at %s, which no remote branch holds",
				link.Path, shortCommit(link.Pin)), unheldError)
		}
	}
	return copies, nil
}

// submoduleCommitsUnheld reports whether commit, in a submodule's repository, reaches a commit that no remote branch,
// main's own pin or any of heads does, so one that only this worktree keeps.
func submoduleCommitsUnheld(repository string, commit string, mainPin string, heads ...string) (bool, error) {
	arguments := append([]string{"--git-dir=" + repository, "rev-list", "--max-count=1", commit, "--not", "--remotes"},
		heads...)
	if _, missingError := gitOutput("", "--git-dir="+repository, "cat-file", "-e",
		mainPin+"^{commit}"); missingError == nil {
		arguments = append(arguments, mainPin)
	}
	unheld, listError := gitOutput("", arguments...)
	return unheld != "", listError
}

// readSubmodule reads the worktree's own copy of link's submodule at directory. It holds work when it has changes,
// untracked files, a commit only it keeps, or a head that isn't its pin, which nothing else records. A file git was
// told to pass by was refused before (checkNothingPassedBy).
func readSubmodule(repository string, directory string, link project.Gitlink, mainPin string) (standingCheckout,
	error) {
	checkout := standingCheckout{directory: directory, path: link.Path, repository: repository}
	if archivableError := checkArchivable(directory); archivableError != nil {
		return checkout, archivableError
	}
	head, headError := gitOutput(directory, "rev-parse", "HEAD")
	if headError != nil {
		return checkout, headError
	}
	unheld, unheldError := submoduleCommitsUnheld(repository, head, mainPin)
	if unheldError != nil {
		return checkout, unheldError
	}
	changes, statusError := quietGit(directory, "status", "--porcelain")
	if statusError != nil {
		return checkout, statusError
	}
	checkout.reading.head = head
	checkout.holdsWork = unheld || len(changes) > 0 || head != link.Pin
	if !checkout.holdsWork {
		return checkout, nil
	}
	// Its archive stands on what main pins, which cohere needs for good, never on a hand's branch, which may go.
	if mainPin == "" {
		return checkout, errors.New("it holds work, and main pins no such submodule for an archive to stand on")
	}
	if holdError := submoduleHoldsPin(repository, project.Gitlink{Path: link.Path, Pin: mainPin}); holdError != nil {
		return checkout, holdError
	}
	left, leftError := gitOutput(directory, "merge-base", mainPin, "HEAD")
	if leftError != nil {
		return checkout, fmt.Errorf("it shares no commit with main's pin for an archive to stand on: %w", leftError)
	}
	checkout.left = left
	reading, readError := readCheckout(directory)
	checkout.reading = reading
	return checkout, readError
}
