package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/go_language/project"
)

// What a hand does with archived worktrees (worktree_archive.go): bring one back by its name, list what stands and what
// is archived, and say a worktree is to be kept.
//
// An archive is handed out once. A restore that finishes settles it (settleArchives), and so does a worktree of its
// name that stood on after it was made, once that is moved or retired as landed: the next hand to ask for the name
// gets a new worktree at origin/main. A settled archive is still kept, and removing its settledMarker by hand has its
// name bring it back again.

// archiveSubcommand archives one worktree, so it is not a name one may have.
const archiveSubcommand = "archive"

// listSubcommand prints the worktrees that stand and the archived ones, so it is not a name one may have.
const listSubcommand = "list"

// keepSubcommand keeps a worktree from being archived, so it is not a name one may have.
const keepSubcommand = "keep"

// keepEndFlag ends a keep.
const keepEndFlag = "--end"

// restoreNamedWorktree brings stored back at path, where nothing stands: its commits, its changes and its untracked
// files, each submodule linked as a new worktree's is, or copied when own, but for one whose own copy held work, which
// comes back as it was. The archive is kept, settled. It holds the lock over the archives, so none is removed as it is
// read. A nonzero code is the exit code of a failure it has said, with where the draft is and how to get it.
func restoreNamedWorktree(mainCheckout string, path string, stored storedArchive, own bool) int {
	archive := stored.archive
	fmt.Fprintf(streams.Errors, "steward: %s was archived %s, so it is brought back from %s\n", archive.Name,
		archive.Archived.Local().Format(time.DateTime), stored.folder)
	streams.Show(streams.Errors)
	stood := false
	if restoreError := holdingRegistrations(filepath.Dir(filepath.Dir(stored.folder)), func() error {
		if _, statError := os.Lstat(path); !errors.Is(statError, fs.ErrNotExist) {
			stood = true
			return errors.Join(fmt.Errorf("%s stands now, made by another hand while this one waited", path), statError)
		}
		return restoreWorktree(mainCheckout, path, stored, own)
	}); restoreError != nil {
		fmt.Fprintf(streams.Errors, "steward: bringing %s back: %v\n", archive.Name, restoreError)
		if _, statError := os.Lstat(path); stood || errors.Is(statError, fs.ErrNotExist) {
			fmt.Fprintf(streams.Errors, "steward: its archive is kept, at %s\n", stored.folder)
			return 1
		}
		fmt.Fprintf(streams.Errors, "steward: %s\n", partialSaid(mainCheckout, path, stored.folder))
		return 1
	}
	branch := ""
	if archive.Branch != "" {
		branch = fmt.Sprintf(", on no branch where it was on %s", archive.Branch)
	}
	fmt.Fprintf(streams.Errors, "steward: %s is back at %s%s, and its archive is kept\n", path,
		shortCommit(archive.Head), branch)
	return 0
}

// restoreWorktree is restoreNamedWorktree's work, returning what failed. The worktree is marked as holding only part of
// the archive before git checks out its first file, and until its last is in place and the archive settled: a draft
// that has no commit of its own reads clean and at main in between, and would be moved to origin/main as if it were
// done.
func restoreWorktree(mainCheckout string, path string, stored storedArchive, own bool) error {
	for _, checkout := range stored.archive.checkouts() {
		if sumError := checkArchivedFiles(stored.folder, checkout); sumError != nil {
			return sumError
		}
	}
	common, commonError := commonGitDirectory(mainCheckout)
	if commonError != nil {
		return commonError
	}
	if fetchError := fetchArchivedCommits(common, stored.folder, stored.archive.archivedCheckout); fetchError != nil {
		return fetchError
	}
	if output, registerError := registerWorktree(common, mainCheckout, nil, path, stored.archive.Head,
		false); registerError != nil {
		return fmt.Errorf("adding a worktree at %s: %w\n%s", path, registerError, output)
	}
	attempt, partialError := markPartial(path, stored.folder)
	if partialError != nil {
		return partialError
	}
	if output, checkOutError := checkOutRegistered(path); checkOutError != nil {
		return fmt.Errorf("checking out %s: %w\n%s", path, checkOutError, output)
	}
	if markError := markWorktree(path, stewardMadeMarker); markError != nil {
		return markError
	}
	if submodulesError := restoreSubmodules(mainCheckout, path, stored, own); submodulesError != nil {
		return submodulesError
	}
	if filesError := restoreFiles(path, stored.folder, stored.archive.archivedCheckout); filesError != nil {
		return filesError
	}
	if settleError := settleArchives(filepath.Dir(filepath.Dir(stored.folder)), stored.archive.Name,
		attempt); settleError != nil {
		return settleError
	}
	return clearPartial(path)
}

// fetchArchivedCommits brings the commits folder's bundle of checkout holds into repository, a git directory, under no
// ref: the worktree added at its head right after is what keeps them.
func fetchArchivedCommits(repository string, folder string, checkout archivedCheckout) error {
	bundle, bundled := archivedPlace(folder, checkout, archivedCommits)
	if !bundled {
		return nil
	}
	if output, fetchError := registeredGitCombined(repository, "", "--git-dir="+repository, "-c",
		"fetch.recurseSubmodules=false", "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", bundle,
		"HEAD"); fetchError != nil {
		return fmt.Errorf("fetching the commits of %s: %w\n%s", bundle, fetchError, output)
	}
	return nil
}

// restoreSubmodules gives the restored worktree at path each of its submodules: the archived one where its own copy
// held work, else as copySubmodules gives a new worktree's.
func restoreSubmodules(mainCheckout string, path string, stored storedArchive, own bool) error {
	links, linksError := project.GitlinksOf(path)
	if linksError != nil {
		return linksError
	}
	repositories, repositoriesError := submoduleRepositories(mainCheckout, path)
	if repositoriesError != nil {
		return repositoriesError
	}
	for _, link := range links {
		repository, named := repositories[link.Path]
		if !named {
			return fmt.Errorf("%s's .gitmodules names no submodule at %s", path, link.Path)
		}
		index := slices.IndexFunc(stored.archive.Submodules, func(checkout archivedCheckout) bool {
			return checkout.Path == link.Path
		})
		var restoreError error
		if index >= 0 {
			restoreError = restoreSubmodule(repository, path, stored.folder, stored.archive.Submodules[index])
		} else {
			restoreError = copyWorktreeSubmodule(repository, path, link, own)
		}
		if restoreError == nil {
			restoreError = markLinkedSubmodule(path, link)
		}
		if restoreError != nil {
			return restoreError
		}
	}
	return nil
}

// restoreSubmodule makes checkout, a submodule's own copy that held work, again in the worktree at path, where a link
// or an empty folder stands, from folder's files: a worktree of repository at the head it had, with its changes and
// its untracked files.
func restoreSubmodule(repository string, path string, folder string, checkout archivedCheckout) error {
	directory := filepath.Join(path, filepath.FromSlash(checkout.Path))
	if fetchError := fetchArchivedCommits(repository, folder, checkout); fetchError != nil {
		return fetchError
	}
	// os.Remove takes a link itself or an empty folder, and refuses a folder that holds anything.
	if removeError := os.Remove(directory); removeError != nil && !errors.Is(removeError, fs.ErrNotExist) {
		return fmt.Errorf("making way for the submodule %s: %w", checkout.Path, removeError)
	}
	// --force takes the place of a registration left for this same folder, as copyWorktreeSubmodule says.
	if output, addError := addRegisteredWorktree(repository, "", []string{"--git-dir=" + repository}, directory,
		checkout.Head, true); addError != nil {
		return fmt.Errorf("adding the submodule's own copy at %s: %w\n%s", directory, addError, output)
	}
	return restoreFiles(directory, folder, checkout)
}

// keepNamedWorktree keeps a named worktree standing for a reason, or ends that.
func keepNamedWorktree(arguments []string) int {
	if len(arguments) < 2 {
		fmt.Fprintf(streams.Errors, "steward: worktree keep takes a name and a reason, or a name and %s\n%s\n",
			keepEndFlag, worktreeUsage)
		return 2
	}
	name, reason := arguments[0], strings.Join(strings.Fields(strings.Join(arguments[1:], " ")), " ")
	if nameError := checkWorktreeName(name); nameError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n%s\n", nameError, worktreeUsage)
		return 2
	}
	if reason == "" || (strings.HasPrefix(reason, "-") && reason != keepEndFlag) {
		fmt.Fprintf(streams.Errors, "steward: %q is no reason to keep %s; say in a few words what it is kept for\n",
			reason, name)
		return 2
	}
	_, path, code := namedWorktreePath(name)
	if code != 0 {
		return code
	}
	gitDirectory, gitDirectoryError := worktreeGitDirectory(path)
	if gitDirectoryError != nil {
		fmt.Fprintf(streams.Errors, "steward: there is no worktree named %s to keep: %v\n", name, gitDirectoryError)
		return 2
	}
	marker := filepath.Join(gitDirectory, stewardKeepMarker)
	if reason == keepEndFlag {
		removeError := os.Remove(marker)
		if errors.Is(removeError, fs.ErrNotExist) {
			fmt.Fprintf(streams.Errors, "steward: %s isn't kept, so there is nothing to end\n", name)
			return 2
		}
		if removeError != nil {
			fmt.Fprintf(streams.Errors, "steward: %v\n", removeError)
			return 1
		}
		fmt.Fprintf(streams.Errors, "steward: %s is no longer kept\n", name)
		return 0
	}
	if writeError := os.WriteFile(marker, []byte(reason), 0o644); writeError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", writeError)
		return 1
	}
	fmt.Fprintf(streams.Errors, "steward: %s is kept: %s\n", name, reason)
	return 0
}

// listNamedWorktrees prints the named worktrees that stand, each with when git last touched it and why it is kept or
// was left standing, then the archived ones with when each was archived and its size, and last what the archives weigh
// in all, and which can't end (listArchives). It reads only git's own files and steward's markers, so it doesn't say
// who works in a worktree, and says that. With a name it reads that worktree whole, and who works in it.
func listNamedWorktrees(arguments []string) int {
	if len(arguments) > 1 {
		fmt.Fprintf(streams.Errors, "steward: worktree list takes one name or none\n%s\n", worktreeUsage)
		return 2
	}
	if len(arguments) == 1 {
		return listNamedWorktree(arguments[0])
	}
	mainCheckout, _, code := namedWorktreePath(listSubcommand)
	if code != 0 {
		return code
	}
	named, namedError := namedWorktreesOf(mainCheckout)
	if namedError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", namedError)
		return 1
	}
	fmt.Fprintf(streams.Output, "%s; steward worktree list <name> says whether somebody works in one:\n",
		counted(len(named), "worktree stands", "worktrees stand"))
	for _, path := range named {
		fmt.Fprintf(streams.Output, "  %s  git last touched it %s%s\n", worktreeName(path), gitTouched(path),
			strings.Join(append([]string{""}, markedReasons(path)...), "; "))
	}
	listStoppedRemovals(mainCheckout)
	return listArchives(mainCheckout, "")
}

// listStoppedRemovals prints each worktree that is out of its place and not deleted yet, by whether a steward is at
// work on it now, it waits its turn with the deleter at work, or its removal was stopped.
func listStoppedRemovals(mainCheckout string) {
	leaving := filepath.Join(filepath.Dir(mainCheckout), leavingFolderName)
	entries, readError := os.ReadDir(leaving)
	if readError != nil {
		if !errors.Is(readError, fs.ErrNotExist) {
			fmt.Fprintf(streams.Output, "the removals that were stopped can't be read: %v\n", readError)
		}
		return
	}
	for _, entry := range entries {
		if entry.Name() == folderNotes {
			continue
		}
		attempt := filepath.Join(leaving, entry.Name())
		// Ignored: what can't be read is listed by its folder.
		names, _ := attemptNames(attempt)
		release, held, holdError := holdAttempt(attempt)
		switch {
		case holdError == nil && !held:
			fmt.Fprintf(streams.Output, "being removed now: %s, in %s\n", strings.Join(names, ", "), attempt)
			continue
		case holdError == nil:
			release()
		}
		if len(names) == 0 && holdError == nil {
			// Only its folder is left, which says nothing.
			continue
		}
		if holdError == nil && strings.HasSuffix(attempt, goingSuffix) && deleterAtWork() {
			fmt.Fprintf(streams.Output, "waiting to be deleted in the background: %s, in %s\n",
				strings.Join(names, ", "), attempt)
			continue
		}
		fmt.Fprintf(streams.Output, "a removal of %s was stopped, in %s; the next steward worktree finishes it\n",
			strings.Join(names, ", "), attempt)
	}
}

// gitTouched is when git last touched the worktree at path (worktreeLastActive), as a line says it.
func gitTouched(path string) string {
	last, lastError := worktreeLastActive(path)
	if lastError != nil {
		return "at a time that can't be read"
	}
	return last.Format(time.DateTime)
}

// markedReasons is what steward's markers say of the worktree at path: that it holds only part of an archive, why it is
// kept, and why it was last left standing.
func markedReasons(path string) []string {
	reasons := []string{}
	folder, partialError := partialArchive(path)
	if partialError != nil {
		reasons = append(reasons, partialError.Error())
	} else if folder != "" {
		reasons = append(reasons, "holds only part of the archive "+folder)
	}
	if reason := keptReason(path); reason != "" {
		reasons = append(reasons, "kept: "+reason)
	}
	if reason := leftReason(path); reason != "" {
		reasons = append(reasons, reason)
	}
	return reasons
}

// listNamedWorktree prints what the worktree of a name holds and whether it could be archived now, reading it whole as
// archiving does, then its archives. origin/main is read as it was last fetched.
func listNamedWorktree(name string) int {
	if nameError := checkWorktreeName(name); nameError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n%s\n", nameError, worktreeUsage)
		return 2
	}
	mainCheckout, path, code := namedWorktreePath(name)
	if code != 0 {
		return code
	}
	registered, registeredError := isWorktreeOf(mainCheckout, path)
	if registeredError != nil && !errors.Is(registeredError, fs.ErrNotExist) {
		fmt.Fprintf(streams.Errors, "steward: %v\n", registeredError)
		return 1
	}
	if !registered {
		fmt.Fprintf(streams.Output, "no worktree named %s stands\n", name)
		return listArchives(mainCheckout, name)
	}
	fmt.Fprintf(streams.Output, "%s  git last touched it %s\n", name, gitTouched(path))
	for _, held := range worktreeHolds(path) {
		fmt.Fprintf(streams.Output, "  %s\n", held)
	}
	base, baseError := gitOutput(mainCheckout, "rev-parse", "--verify", originMain+"^{commit}")
	if baseError != nil {
		fmt.Fprintf(streams.Errors, "steward: reading origin/main: %v\n", baseError)
		return 1
	}
	if _, _, gateError := checkArchiveGates(mainCheckout, path, base); gateError != nil {
		fmt.Fprintf(streams.Output, "  it can't be archived now: %v\n", gateError)
	} else {
		fmt.Fprintf(streams.Output, "  it can be archived: steward worktree archive %s\n", name)
	}
	return listArchives(mainCheckout, name)
}

// counted is count and the word for one or for many.
func counted(count int, one string, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return strconv.Itoa(count) + " " + many
}

// worktreeHolds is what the worktree at path holds that main doesn't, a line each: its commits, and its files changed
// or untracked.
func worktreeHolds(path string) []string {
	holds := []string{}
	commits, commitsError := gitOutput(path, "rev-list", "--count", originMain+"..HEAD")
	if commitsError != nil {
		holds = append(holds, "its commits can't be read")
	} else if commits != "0" {
		holds = append(holds, commits+" past origin/main")
	}
	changes, changesError := quietPaths(path, "status", "--porcelain", "-z", "--no-renames",
		"--untracked-files=all", "--ignore-submodules=all")
	if changesError != nil {
		holds = append(holds, "its changes can't be read")
	} else if len(changes) > 0 {
		holds = append(holds, counted(len(changes), "file", "files")+" changed or untracked")
	}
	return holds
}

// listArchives prints every archived worktree, or those of one name, each with when it was archived, its size, when it
// came back or was passed by, and why it can't end when it can't. Then what the archives weigh in all, and last when
// one ends and how many are due, or why none can end. It removes none.
func listArchives(mainCheckout string, only string) int {
	archives, archivesError := worktreeArchives()
	if archivesError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", archivesError)
		return 1
	}
	stored, unreadError := storedArchives(archives)
	holds, holdsError := endingHolds(mainCheckout, stored)
	lines := []string{}
	for _, one := range stored {
		if only != "" && one.archive.Name != only {
			continue
		}
		held := ""
		if hold := holds[one.folder]; hold != "" {
			held = "  can't end: " + hold
		}
		lines = append(lines, fmt.Sprintf("  %s  archived %s  %s%s%s\n", one.archive.Name,
			one.archive.Archived.Local().Format(time.DateTime), megabytes(one.weight()), one.settledSaid(), held))
	}
	fmt.Fprintf(streams.Output, "%s, brought back by steward worktree <name>:\n%s",
		counted(len(lines), "archive", "archives"), strings.Join(lines, ""))
	fmt.Fprintf(streams.Output, "the archives weigh %s in all, in %s\n", megabytes(archivesWeight(stored)), archives)
	if stopError := errors.Join(unreadError, holdsError); stopError != nil {
		fmt.Fprintln(streams.Output, noneEndsSaid(stopError))
		// The list is short of an archive or of what one waits for, so it isn't the whole answer.
		return 1
	}
	fmt.Fprintf(streams.Output, "one ends once it is past %d days and they all weigh over %s, and only when somebody "+
		"runs steward worktree archive <name>; due now: %d\n", int(worktreeArchiveKept.Hours()/24),
		megabytes(worktreeArchivesWeigh), len(dueArchives(stored, holds, time.Now())))
	return 0
}

// megabytes is a size as a person reads it, in megabytes to a hundredth.
func megabytes(bytes int64) string {
	return strconv.FormatFloat(float64(bytes)/(1<<20), 'f', 2, 64) + " MB"
}
