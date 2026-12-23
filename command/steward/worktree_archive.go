package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/go_language/project"
)

// A worktree nobody has touched for a week can be archived, and only once the archive is proven to restore it is it
// taken out (#51bjpvt). The retirement of landed worktrees (retireLandedWorktrees) leaves every worktree holding a
// draft that never reached main, so those stood forever. An archive proven to restore isn't a deletion, so steward may
// do this to any member's worktree. The files here are other people's, so every step below that finds something it
// doesn't expect, or can't read something, leaves the worktree standing and says why.
//
// steward worktree archive <name> takes one worktree a hand names through these steps. No make, move, removal or list
// archives anything.
//
//  1. Hold the lock over the archives. Refuses when another steward holds it or files can't be locked here. What a
//     stopped run left half written goes, and archives end when they are due (expireArchives), which nothing else does.
//  2. Look at it, and refuse one that any of these gates keeps (checkArchiveGates):
//     - it holds only part of an earlier archive (checkWhole), or is kept (keptReason);
//     - a process works in it, or the kernel can't be asked of every process (worksIn);
//     - a file or folder in it or its git folder was touched within worktreeArchivedAfter, or can't be read, or a
//     repository of its own stands inside it (touchedSince);
//     - it holds something an archive can't (checkArchivable, submoduleCheckouts): a git folder that is locked, in the
//     middle of a merge or a rebase, or holding refs or a repository of its own; staged content its files don't have;
//     a submodule pinned at a commit no remote branch holds, or checked out by another road than ours, or two whose
//     files in an archive would share their names; a file git ignores that isn't a cache; a file git was told to
//     pass changes to by; anything neither file nor link;
//     - its work has landed, which steward worktree remove takes.
//  3. Read it whole: its head, the mode and bytes of every tracked and untracked file, and the patch of its changes
//     (readCheckout).
//  4. Look whether the disk has room for the archive and a restored copy of the worktree over the pool's floor of free
//     space (archiveRoom.beforeWriting). Refuses, with the numbers, when it hasn't, or when a size can't be read.
//  5. Write the archive into a making folder beside its place, on the disk before going on (writeCheckout).
//  6. Look again whether the disk has room for the restored copy (archiveRoom.beforeCopies), and prove the archive:
//     restore it in a scratch repository from the archive's files alone, and compare every file with what step 3 read
//     (proveCheckout). Refuses on any difference.
//  7. Look at it and read it again, steps 2 and 3, and compare (checkUnchanged). Refuses when anything changed, or
//     somebody kept it, while the archive was being proven. Then the making folder is renamed into its place.
//  8. Mark the worktree as holding only part of its archive (markPartial), so one a stopped run leaves with its files
//     half deleted is never read as clean.
//  9. Take it out, its own copy of a submodule before the worktree itself (clearArchived, takeOutWorktree). In each,
//     delete by name the untracked files the archive holds, each only while its mode and bytes still match, then
//     check that none is left and that the patch is still the archived one. Only then does git remove it, with
//     `--force` only when there is a patch. A mismatch puts back what was deleted, and the archive stays too.
//
// An archive leaves out what git ignores in the caches (unarchivedCaches), and two things more. A commit that only a
// reflog names, one amended or reset away, isn't in it, and is lost once git lets go of it. And anything written in
// the worktree between the last check of step 9 and git's removal right after it is lost: no lock keeps a program out
// of a folder, so that gap can be made short and not closed.

// worktreeArchivedAfter is how long a worktree stands with nobody in it and nothing in it touched before it is
// archived.
const worktreeArchivedAfter = 7 * 24 * time.Hour

// archiveManifest is the file that says what an archive is, a worktreeArchive in JSON, written after its others.
const archiveManifest = "archive.json"

// archiveStamp is how an archive's folder is named, by when it was made in UTC.
const archiveStamp = "20060102-150405"

// worktreeArchive is what an archive says of itself: the worktree's name, when it was archived, the branch it was on,
// empty when on none, what it holds of the worktree, and of each submodule the worktree had a copy of its own of that
// held work.
type worktreeArchive struct {
	Name     string    `json:"name"`
	Archived time.Time `json:"archived"`
	Branch   string    `json:"branch,omitempty"`
	archivedCheckout
	Submodules []archivedCheckout `json:"submodules,omitempty"`
}

// checkouts is everything the archive holds: the worktree itself, then its submodules' own copies.
func (archive worktreeArchive) checkouts() []archivedCheckout {
	return append([]archivedCheckout{archive.archivedCheckout}, archive.Submodules...)
}

// standingCheckout is a checkout about to be archived and taken out: where it is, its path in the worktree, empty for
// the worktree itself, the repository it is a worktree of, the commit it left main at, what it held when it was read,
// and whether it holds work of its own, as a clean copy of a submodule doesn't.
type standingCheckout struct {
	directory  string
	path       string
	repository string
	left       string
	reading    checkoutReading
	holdsWork  bool
}

// archiveNamedWorktree archives the worktree a hand names and takes it out, or says why it was left standing. Its exit
// code is 2 for a refusal and 1 for a failure once the archive was being made.
func archiveNamedWorktree(arguments []string) int {
	if len(arguments) != 1 {
		fmt.Fprintf(streams.Errors, "steward: worktree archive takes one name\n%s\n", worktreeUsage)
		return 2
	}
	name := arguments[0]
	if nameError := checkWorktreeName(name); nameError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n%s\n", nameError, worktreeUsage)
		return 2
	}
	mainCheckout, path, code := namedWorktreePath(name)
	if code != 0 {
		return code
	}
	if code := checkSharedSubmodules(mainCheckout); code != 0 {
		return code
	}
	if registered, registeredError := isWorktreeOf(mainCheckout, path); registeredError != nil || !registered {
		fmt.Fprintf(streams.Errors, "steward: there is no worktree named %s, at %s, to archive%s\n", name, path,
			unlessNil(registeredError))
		return 2
	}
	base, code := fetchOriginMain(mainCheckout)
	if code != 0 {
		return code
	}
	archives, archivesError := worktreeArchives()
	if archivesError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", archivesError)
		return 1
	}
	release, holdError := holdArchives(archives)
	if holdError != nil {
		fmt.Fprintf(streams.Errors, "steward: %s isn't archived: %v\n", name, holdError)
		return 1
	}
	if release == nil {
		fmt.Fprintf(streams.Errors, "steward: %s isn't archived: another steward is archiving or bringing one back; "+
			"ask again once it is done\n", name)
		return 2
	}
	defer release()
	expireArchives(mainCheckout, archives, time.Now())
	checkouts, branch, gateError := checkArchiveGates(mainCheckout, path, base)
	if gateError != nil {
		leaveStanding(path, gateError)
		return 2
	}
	room, roomError := newArchiveRoom(archives, checkouts)
	if roomError == nil {
		roomError = room.beforeWriting()
	}
	if roomError != nil {
		leaveStanding(path, roomError)
		return 2
	}
	fmt.Fprintf(streams.Errors, "steward: archiving %s, and proving the archive restores it\n", path)
	streams.Show(streams.Errors)
	place, archiveError := archiveWorktree(mainCheckout, base, path, room, checkouts, branch)
	if archiveError != nil {
		leaveStanding(path, archiveError)
		return 1
	}
	fmt.Fprintf(streams.Errors, "steward: archived %s to %s; steward worktree %s brings it back\n", name, place, name)
	return 0
}

// unlessNil is ": " and what failed, or nothing.
func unlessNil(failure error) string {
	if failure == nil {
		return ""
	}
	return ": " + failure.Error()
}

// leaveStanding says why the worktree at path wasn't archived, and keeps it for the list.
func leaveStanding(path string, reason error) {
	fmt.Fprintf(streams.Errors, "steward: left %s standing, not archived: %v\n", path, reason)
	keepLeftReason(path, reason)
}

// worktreeName is the name of the named worktree at path.
func worktreeName(path string) string {
	return strings.TrimPrefix(filepath.Base(path), worktreePrefix)
}

// holdArchives makes the folder archives and takes the lock over it, and returns what lets it go: nil when another
// steward holds it, whose own archiving is enough for now.
func holdArchives(archives string) (func(), error) {
	if !filesLock {
		return nil, errors.New("files can't be locked here, so two stewards could archive one worktree at once")
	}
	if makeError := os.MkdirAll(archives, 0o700); makeError != nil {
		return nil, makeError
	}
	lock, openError := os.OpenFile(filepath.Join(archives, registrationsLockName), os.O_CREATE|os.O_RDWR, 0o600)
	if openError != nil {
		return nil, openError
	}
	taken, lockError := tryLockFile(lock)
	if lockError != nil || !taken {
		return nil, errors.Join(lockError, lock.Close())
	}
	return func() {
		unlockFile(lock)
		// Ignored: the lock file is never written, and its lock is let go above.
		_ = lock.Close()
	}, nil
}

// readWorktree reads the worktree at path and each copy of a submodule in it as it stands, the worktree first, and the
// branch it is on, empty for none, refusing one that holds anything an archive can't.
func readWorktree(mainCheckout string, path string, base string) ([]standingCheckout, string, error) {
	common, commonError := commonGitDirectory(path)
	if commonError != nil {
		return nil, "", commonError
	}
	if archivableError := checkArchivable(path); archivableError != nil {
		return nil, "", archivableError
	}
	left, leftError := gitOutput(path, "merge-base", base, "HEAD")
	if leftError != nil {
		return nil, "", fmt.Errorf("it shares no commit with origin/main for an archive to stand on: %w", leftError)
	}
	reading, readError := readCheckout(path)
	if readError != nil {
		return nil, "", readError
	}
	copies, copiesError := submoduleCheckouts(mainCheckout, path, base)
	if copiesError != nil {
		return nil, "", copiesError
	}
	// Ignored: git answers an error for a head on no branch, which leaves the branch empty.
	branch, _ := gitOutput(path, "symbolic-ref", "--quiet", "--short", "HEAD")
	return append([]standingCheckout{{directory: path, repository: common, left: left, reading: reading,
		holdsWork: true}}, copies...), branch, nil
}

// archiveWorktree writes an archive of the worktree at path, read as checkouts on branch, into room's archives,
// proves it, reads the worktree again, and takes it out. It returns the archive's folder, or why the worktree was left
// standing.
func archiveWorktree(mainCheckout string, base string, path string, room archiveRoom, checkouts []standingCheckout,
	branch string) (string, error) {
	name := worktreeName(path)
	now := time.Now().UTC()
	place := filepath.Join(room.archives, name, now.Format(archiveStamp))
	making := filepath.Join(room.archives, name, sharedMakingPrefix+now.Format(archiveStamp))
	if makeError := os.MkdirAll(making, 0o700); makeError != nil {
		return "", makeError
	}
	archive, writeError := writeArchive(making, worktreeArchive{Name: name, Archived: now, Branch: branch},
		checkouts, room)
	if writeError != nil {
		return "", errors.Join(writeError, removeMakingFolder(making))
	}
	if changedError := checkUnchanged(mainCheckout, path, base, checkouts); changedError != nil {
		return "", errors.Join(fmt.Errorf("it changed while its archive was being proven: %w", changedError),
			removeMakingFolder(making))
	}
	if renameError := os.Rename(making, place); renameError != nil {
		return "", errors.Join(renameError, removeMakingFolder(making))
	}
	if flushError := flushToDisk(filepath.Dir(place)); flushError != nil {
		return "", flushError
	}
	if takeOutError := takeOutArchived(mainCheckout, path, place, archive, checkouts); takeOutError != nil {
		return "", fmt.Errorf("its archive is kept, at %s: %w", place, takeOutError)
	}
	return place, nil
}

// writeArchive writes checkouts into making, then proves every one of them restores once room has space for the copies,
// and writes the manifest last. It returns what the archive says of itself: named, and what it holds of each checkout.
func writeArchive(making string, named worktreeArchive, checkouts []standingCheckout,
	room archiveRoom) (worktreeArchive, error) {
	written := map[string]archivedCheckout{}
	for _, checkout := range checkouts {
		if !checkout.holdsWork {
			continue
		}
		archived, writeError := writeCheckout(making, checkout)
		if writeError != nil {
			return named, fmt.Errorf("writing its archive: %w", writeError)
		}
		written[checkout.path] = archived
	}
	if roomError := room.beforeCopies(); roomError != nil {
		return named, roomError
	}
	scratch, scratchError := os.MkdirTemp(room.scratch, "steward-archive-proof-")
	if scratchError != nil {
		return named, scratchError
	}
	// Ignored: a scratch folder of this proof's own, which costs only its space if it stays.
	defer func() { _ = os.RemoveAll(scratch) }()
	archive := named
	for _, checkout := range checkouts {
		archived, holdsWork := written[checkout.path]
		if !holdsWork {
			continue
		}
		if proofError := proveCheckout(making, archived, checkout, scratch); proofError != nil {
			return named, fmt.Errorf("its archive doesn't restore it: %w", proofError)
		}
		if checkout.path == "" {
			archive.archivedCheckout = archived
		} else {
			archive.Submodules = append(archive.Submodules, archived)
		}
	}
	return archive, errors.Join(writeManifest(making, archive), flushToDisk(making))
}

// checkUnchanged looks at the worktree at path and reads it once more, right before it is taken out, and is why it
// isn't as checkouts read it, or a gate keeps it now, or nil when it is as it was and nobody is there.
func checkUnchanged(mainCheckout string, path string, base string, checkouts []standingCheckout) error {
	now, _, gateError := checkArchiveGates(mainCheckout, path, base)
	if gateError != nil {
		return gateError
	}
	return checkoutsDiffer(checkouts, now)
}

// checkoutsDiffer is why now isn't the checkouts read before, or nil when they are the same.
func checkoutsDiffer(before []standingCheckout, now []standingCheckout) error {
	if len(before) != len(now) {
		return fmt.Errorf("it holds %d checkouts, not %d", len(now), len(before))
	}
	for index, checkout := range before {
		if differError := readingsDiffer(checkout.reading, now[index].reading); differError != nil {
			return differError
		}
		if checkout.path != now[index].path || checkout.holdsWork != now[index].holdsWork ||
			checkout.left != now[index].left || !bytes.Equal(checkout.reading.patch, now[index].reading.patch) ||
			!slices.Equal(checkout.reading.untracked, now[index].reading.untracked) {
			return fmt.Errorf("%s doesn't hold the changes it held", now[index].directory)
		}
	}
	return nil
}

// takeOutArchived takes out the worktree at path, whose archive at place is proven, each checkout cleared of what the
// archive holds first (clearArchived). From before the first deletion it is marked as holding only part of the archive,
// a marker that goes with it. When it can't be taken out, what it had deleted is put back from the archive, and the
// marker cleared once it holds everything again.
func takeOutArchived(mainCheckout string, path string, place string, archive worktreeArchive,
	checkouts []standingCheckout) error {
	if _, markError := markPartial(path, place); markError != nil {
		return markError
	}
	var clearError error
	code := takeOutWorktree(mainCheckout, path, func(directory string) (bool, error) {
		index := slices.IndexFunc(checkouts, func(checkout standingCheckout) bool {
			return checkout.directory == directory
		})
		if index < 0 {
			clearError = fmt.Errorf("%s was never read", directory)
			return false, clearError
		}
		changed := false
		changed, clearError = clearArchived(checkouts[index])
		return changed, clearError
	})
	if _, statError := os.Lstat(path); errors.Is(statError, fs.ErrNotExist) {
		return nil
	}
	stopped := clearError
	if stopped == nil {
		stopped = fmt.Errorf("git left %s standing, exit %d, as said above", path, code)
	}
	putBackError := putBackArchived(mainCheckout, path, place, archive)
	if putBackError == nil && clearError == nil {
		// git was let at its files and stopped, so what it had removed by then is told only by reading them all.
		putBackError = checkoutsStand(checkouts)
	}
	if putBackError == nil {
		putBackError = clearPartial(path)
	}
	if putBackError != nil {
		return fmt.Errorf("%w; putting back what was taken out of it failed: %w; %s", stopped, putBackError,
			partialSaid(mainCheckout, path, place))
	}
	return stopped
}

// checkoutsStand is why a checkout that holds work doesn't stand as it was read, or nil when each does.
func checkoutsStand(checkouts []standingCheckout) error {
	for _, checkout := range checkouts {
		if !checkout.holdsWork {
			continue
		}
		now, readError := readCheckout(checkout.directory)
		if readError != nil {
			return readError
		}
		if differError := readingsDiffer(checkout.reading, now); differError != nil {
			return differError
		}
	}
	return nil
}

// clearArchived deletes, by name, each untracked file of checkout the archive holds, and reports whether git needs
// `--force` to remove what is left, which it does when tracked files hold changes.
//
// Forcing is safe here and nowhere else: git's own refusal is there to keep changes nobody has saved, and every change
// left at that moment is in an archive proven to restore it. The head is the archived one, no untracked file is left,
// and the patch of the tracked files, read again after the last deletion, equals the archived patch byte for byte, with
// no file in it git was told to pass by.
// Where there is no patch git is not forced, and looks once more itself.
func clearArchived(checkout standingCheckout) (bool, error) {
	head, headError := gitOutput(checkout.directory, "rev-parse", "HEAD")
	if headError != nil {
		return false, headError
	}
	if head != checkout.reading.head {
		return false, fmt.Errorf("%s moved to %s as it was being taken out", checkout.directory, shortCommit(head))
	}
	root, rootError := os.OpenRoot(checkout.directory)
	if rootError != nil {
		return false, rootError
	}
	// Ignored: closing the folder loses nothing.
	defer root.Close()
	for _, name := range checkout.reading.untracked {
		standing, readError := fileReading(filepath.Join(checkout.directory, filepath.FromSlash(name)))
		if readError != nil {
			return false, readError
		}
		if standing != checkout.reading.files[name] {
			return false, fmt.Errorf("%s changed as its worktree was being taken out", name)
		}
		if removeError := root.Remove(filepath.FromSlash(name)); removeError != nil {
			return false, removeError
		}
	}
	appeared, untrackedError := untrackedFiles(checkout.directory)
	if untrackedError != nil {
		return false, untrackedError
	}
	if len(appeared) > 0 {
		return false, fmt.Errorf("%s appeared as its worktree was being taken out", appeared[0])
	}
	links, linksError := project.GitlinksOf(checkout.directory)
	if linksError != nil {
		return false, linksError
	}
	patch, patchError := checkoutPatch(checkout.directory, links)
	if patchError != nil {
		return false, patchError
	}
	if !bytes.Equal(patch, checkout.reading.patch) {
		return false, fmt.Errorf("a tracked file of %s changed as it was being taken out", checkout.directory)
	}
	// The patch leaves out an edit git was told to pass by since the last look.
	if passedByError := checkNothingPassedBy(checkout.directory); passedByError != nil {
		return false, passedByError
	}
	return len(patch) > 0, nil
}
