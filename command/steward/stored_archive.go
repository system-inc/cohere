package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// Where the archives of worktrees (worktree_archive.go) are kept, how one is read, and when one ends.
//
// Archives fill a disk without a word when they stop ending, and four things stop them. Each is said by steward
// worktree list and by every steward worktree archive, from the same reading (endingHolds, dueArchives):
//
//   - Nobody asks. Only steward worktree archive ends any (expireArchives): no make, move, removal or list does, so on
//     a machine where nobody archives, none ends. The list says how many are due and what would end them.
//   - One archive can't be read whole. Then nobody can say what they all weigh, and none ends until it is put right.
//   - A standing worktree can't say whether it holds only part of an archive: its marker can't be read, or it was
//     never checked out. The archive it may need could be any, so none ends until that worktree is put right.
//   - One archive is held by itself: a standing worktree holds only part of it, or its folder has a file in it that
//     isn't the archive's. It never ends while that lasts, and still counts toward what they all weigh, so younger
//     ones past their days end in its place.

// worktreeArchivesVariable names the folder the archives are kept in, for a test. Unset, it is
// .ahraos/branch-archives/cohere-worktrees in the account's home, not in the user cache, which cleaners empty.
const worktreeArchivesVariable = "COHERE_DEV_WORKTREE_ARCHIVES"

// worktreeArchiveKept and worktreeArchivesWeigh say when an archive ends: once it is older than the first and all of
// them together weigh more than the second, in bytes, the oldest first and only until they weigh less, as system_cohere
// ruled. Ending one is the step here that really deletes somebody's work, so age alone never does.
const worktreeArchiveKept = 90 * 24 * time.Hour
const worktreeArchivesWeigh = int64(5) << 30

// archiveStampPattern is an archive's folder name (archiveStamp).
var archiveStampPattern = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}$`)

// storedArchive is an archive, the folder it is in, and when it was settled, its time zero while it is still owed to
// its name (settledMarker).
type storedArchive struct {
	folder  string
	archive worktreeArchive
	settled settledArchive
}

// weight is how many bytes stored's files hold, as its manifest says them.
func (stored storedArchive) weight() int64 {
	weight := int64(0)
	for _, checkout := range stored.archive.checkouts() {
		for _, file := range checkout.Files {
			weight += file.Bytes
		}
	}
	return weight
}

// pastDays reports whether stored is older than worktreeArchiveKept at now.
func (stored storedArchive) pastDays(now time.Time) bool {
	return now.Sub(stored.archive.Archived) >= worktreeArchiveKept
}

// settledSaid is when stored came back, or was passed by for a worktree of its name that stood on, led by two spaces,
// and nothing while it is still owed to its name.
func (stored storedArchive) settledSaid() string {
	switch {
	case stored.settled.Settled.IsZero():
		return ""
	case stored.settled.Attempt == "":
		return "  settled " + stored.settled.Settled.Local().Format(time.DateTime) + ", its worktree having stood on"
	}
	return "  brought back " + stored.settled.Settled.Local().Format(time.DateTime)
}

// worktreeArchives is the folder the archives are kept in, a folder for each name and in it one for each time it was
// archived. It hangs from the account's home as poolHome finds it, never from `HOME`.
func worktreeArchives() (string, error) {
	if folder := os.Getenv(worktreeArchivesVariable); folder != "" {
		return folder, nil
	}
	home, homeError := poolHome()
	if homeError != nil {
		return "", homeError
	}
	return filepath.Join(home, ".ahraos", "branch-archives", "cohere-worktrees"), nil
}

// writeManifest writes what archive says of itself into folder, on the disk before it returns.
func writeManifest(folder string, archive worktreeArchive) error {
	return writeWhole(filepath.Join(folder, archiveManifest), archive)
}

// readArchive is what the archive in folder says of itself, and whether it was settled.
func readArchive(folder string) (storedArchive, error) {
	stored := storedArchive{folder: folder}
	place := filepath.Join(folder, archiveManifest)
	manifested, readError := readWhole(place, &stored.archive)
	if readError != nil {
		return stored, readError
	}
	if !manifested || stored.archive.Name == "" || stored.archive.Head == "" || stored.archive.Archived.IsZero() {
		return stored, fmt.Errorf("%s can't be read whole: it isn't there, or names no worktree, head or time", place)
	}
	for _, checkout := range stored.archive.checkouts() {
		for _, file := range checkout.Files {
			// Each is joined to the folder and read, or removed when the archive ends, so it names a file in it alone.
			if file.Name != filepath.Base(file.Name) || !filepath.IsLocal(file.Name) {
				return stored, fmt.Errorf("%s names a file outside its folder, %q", place, file.Name)
			}
		}
	}
	settled, settledError := readSettled(folder)
	stored.settled = settled
	return stored, settledError
}

// archivesOf is every archive of name in archives, settled or not, the oldest first, or why one can't be read whole. A
// making folder isn't one.
func archivesOf(archives string, name string) ([]storedArchive, error) {
	entries, readError := os.ReadDir(filepath.Join(archives, name))
	if errors.Is(readError, fs.ErrNotExist) {
		return nil, nil
	}
	if readError != nil {
		return nil, readError
	}
	// ReadDir sorts by name, and the stamps sort as their times do.
	stored := []storedArchive{}
	for _, entry := range entries {
		if !entry.IsDir() || !archiveStampPattern.MatchString(entry.Name()) {
			continue
		}
		archive, archiveError := readArchive(filepath.Join(archives, name, entry.Name()))
		if archiveError != nil {
			return nil, archiveError
		}
		stored = append(stored, archive)
	}
	return stored, nil
}

// archivedNames is the name of every worktree archives holds a folder for.
func archivedNames(archives string) ([]string, error) {
	entries, readError := os.ReadDir(archives)
	if errors.Is(readError, fs.ErrNotExist) {
		return nil, nil
	}
	names := []string{}
	for _, entry := range entries {
		if entry.IsDir() && worktreeNamePattern.MatchString(entry.Name()) {
			names = append(names, entry.Name())
		}
	}
	return names, readError
}

// expireArchives removes each making folder, which only a run that was stopped leaves, since the caller holds the lock
// over archives. Then it ends the archives that are due (dueArchives), unless something keeps any from ending
// (endingHolds). It says what it removed, what it couldn't, and which archive past its days is held and why.
func expireArchives(mainCheckout string, archives string, now time.Time) {
	names, namesError := archivedNames(archives)
	if namesError != nil {
		fmt.Fprintf(streams.Errors, "steward: reading the archived worktrees: %v\n", namesError)
		return
	}
	for _, name := range names {
		if clearError := clearMakingFolders(filepath.Join(archives, name)); clearError != nil {
			fmt.Fprintf(streams.Errors, "steward: clearing an archive a stopped run left: %v\n", clearError)
		}
	}
	stored, unreadError := storedArchives(archives)
	holds, holdsError := endingHolds(mainCheckout, stored)
	if stopError := errors.Join(unreadError, holdsError); stopError != nil {
		fmt.Fprintf(streams.Errors, "steward: %s\n", noneEndsSaid(stopError))
		return
	}
	if archivesWeight(stored) > worktreeArchivesWeigh {
		for _, one := range stored {
			if hold := holds[one.folder]; hold != "" && one.pastDays(now) {
				fmt.Fprintf(streams.Errors, "steward: the archive %s is past its days and can't end: %s\n", one.folder,
					hold)
			}
		}
	}
	for _, one := range dueArchives(stored, holds, now) {
		if removeError := removeStoredArchive(one); removeError != nil {
			fmt.Fprintf(streams.Errors, "steward: ending the archive of %s: %v\n", one.archive.Name, removeError)
			continue
		}
		fmt.Fprintf(streams.Errors, "steward: removed the archive of %s from %s: it was past %d days, and the "+
			"archives weighed over %s\n", one.archive.Name, one.archive.Archived.Format(time.DateOnly),
			int(worktreeArchiveKept.Hours()/24), megabytes(worktreeArchivesWeigh))
	}
}

// storedArchives is every archive in archives that can be read, and why any can't, each named.
func storedArchives(archives string) ([]storedArchive, error) {
	names, readError := archivedNames(archives)
	stored := []storedArchive{}
	for _, name := range names {
		archived, archivedError := archivesOf(archives, name)
		stored = append(stored, archived...)
		readError = errors.Join(readError, archivedError)
	}
	return stored, readError
}

// archivesWeight is what the archives of stored weigh together, in bytes.
func archivesWeight(stored []storedArchive) int64 {
	weight := int64(0)
	for _, one := range stored {
		weight += one.weight()
	}
	return weight
}

// dueArchives is the archives of stored that are to end at now: while they all together weigh more than
// worktreeArchivesWeigh, those older than worktreeArchiveKept, the oldest first, and only until the rest weigh less.
// One in holds never is, and still counts toward the weight.
func dueArchives(stored []storedArchive, holds map[string]string, now time.Time) []storedArchive {
	ordered := slices.Clone(stored)
	slices.SortStableFunc(ordered, func(first storedArchive, second storedArchive) int {
		return first.archive.Archived.Compare(second.archive.Archived)
	})
	weight := archivesWeight(ordered)
	due := []storedArchive{}
	for _, one := range ordered {
		if weight <= worktreeArchivesWeigh || !one.pastDays(now) {
			break
		}
		if holds[one.folder] != "" {
			continue
		}
		due = append(due, one)
		weight -= one.weight()
	}
	return due
}

// endingHolds is why each archive of stored that can't end doesn't, by its folder, or, as an error, why none may end
// though each can be read: a standing worktree that can't say which archive it holds only part of.
func endingHolds(mainCheckout string, stored []storedArchive) (map[string]string, error) {
	partial, partialError := partialArchives(mainCheckout)
	if partialError != nil {
		return nil, partialError
	}
	holds := map[string]string{}
	for _, one := range stored {
		stranger, strangerError := one.stranger()
		path, needed := partial[one.folder]
		switch {
		case needed:
			holds[one.folder] = fmt.Sprintf("%s stands holding only part of it, so it is all there is of that draft",
				path)
		case strangerError != nil:
			holds[one.folder] = strangerError.Error()
		case stranger != "":
			holds[one.folder] = fmt.Sprintf("its folder holds %s, which isn't the archive's; move that out", stranger)
		}
	}
	return holds, nil
}

// noneEndsSaid says that no archive ends, and what to put right.
func noneEndsSaid(stopError error) string {
	return "no archive ends, whatever they weigh, until this is put right: " + stopError.Error()
}

// partialArchives is the path of the standing named worktree that holds only part of an archive, by that archive's
// folder, or each worktree that can't say.
func partialArchives(mainCheckout string) (map[string]string, error) {
	named, namedError := namedWorktreesOf(mainCheckout)
	if namedError != nil {
		return nil, namedError
	}
	partial := map[string]string{}
	var unreadError error
	for _, path := range named {
		folder, partialError := partialArchive(path)
		if partialError != nil {
			unreadError = errors.Join(unreadError, fmt.Errorf("%s: %w", path, partialError))
		} else if folder != "" {
			partial[folder] = path
		}
	}
	return partial, unreadError
}

// clearMakingFolders removes each making folder in folder, a name's archives.
func clearMakingFolders(folder string) error {
	entries, readError := os.ReadDir(folder)
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), sharedMakingPrefix) {
			readError = errors.Join(readError, removeMakingFolder(filepath.Join(folder, entry.Name())))
		}
	}
	return readError
}

// stranger is the name of a file in stored's folder that isn't the archive's, empty when there is none: neither one its
// manifest names, nor the manifest, nor the marker that it was settled.
func (stored storedArchive) stranger() (string, error) {
	own := map[string]bool{archiveManifest: true, settledMarker: true, archiveManifest + writingSuffix: true,
		settledMarker + writingSuffix: true}
	for _, checkout := range stored.archive.checkouts() {
		for _, file := range checkout.Files {
			own[file.Name] = true
		}
	}
	entries, readError := os.ReadDir(stored.folder)
	if readError != nil {
		return "", readError
	}
	for _, entry := range entries {
		if !own[entry.Name()] {
			return entry.Name(), nil
		}
	}
	return "", nil
}

// removeStoredArchive removes stored by name: the files its manifest names, the manifest and the marker that it was
// settled. A folder holding anything else is left whole, since that is somebody's. It is renamed to a making folder
// first, so a removal stopped midway leaves nothing that reads as an archive, and the next clears it.
func removeStoredArchive(stored storedArchive) error {
	stranger, readError := stored.stranger()
	if readError != nil {
		return readError
	}
	if stranger != "" {
		return fmt.Errorf("%s is no file of the archive's, so the folder is left as it is",
			filepath.Join(stored.folder, stranger))
	}
	removing := filepath.Join(filepath.Dir(stored.folder), sharedMakingPrefix+"removing-"+filepath.Base(stored.folder))
	if renameError := os.Rename(stored.folder, removing); renameError != nil {
		return renameError
	}
	return removeMakingFolder(removing)
}

// removeMakingFolder removes a making folder and the files in it, each by its name. No draft is in one alone: its
// worktree still stands, since one is taken out only once its archive is renamed out of the making folder, or its
// archive ended.
func removeMakingFolder(making string) error {
	entries, readError := os.ReadDir(making)
	if readError != nil {
		return readError
	}
	for _, entry := range entries {
		if removeError := os.Remove(filepath.Join(making, entry.Name())); removeError != nil {
			return removeError
		}
	}
	return os.Remove(making)
}

// latestArchive is the newest archive still owed to name, one not settled, and whether there is one.
func latestArchive(name string) (storedArchive, bool, error) {
	archives, archivesError := worktreeArchives()
	if archivesError != nil {
		return storedArchive{}, false, archivesError
	}
	stored, readError := archivesOf(archives, name)
	if readError != nil {
		return storedArchive{}, false, readError
	}
	for _, one := range slices.Backward(stored) {
		if one.settled.Settled.IsZero() {
			return one, true, nil
		}
	}
	return storedArchive{}, false, nil
}
