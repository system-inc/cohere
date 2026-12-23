package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/go_language/project"
)

// The markers archiving leaves (worktree_archive.go), and what each reader does when one can't be read. A marker is a
// file, so it can be half written, or left behind by a run that was stopped. Each that decides something is written
// whole beside its place and renamed into it (writeWhole), and one that is there and can't be read whole is never
// taken for one that isn't: its reader refuses, and names the file.
//
//   - stewardPartialMarker, in a worktree's git directory: it holds only part of an archive. Unread, the worktree is
//     neither moved, removed, retired nor archived (partialArchive), and no archive ends (expireArchives).
//   - settledMarker, beside an archive's manifest: its draft isn't to be handed out again. Unread, the name is neither
//     made, brought back, moved nor retired (archivesOf), and no archive ends.
//   - stewardKeepMarker, in a worktree's git directory: it is kept. Unread, it is kept all the same (keptReason).
//   - stewardLeftMarker, in a worktree's git directory: why it was last left standing. It decides nothing and is read
//     by the list alone, which names the file it can't read (leftReason).
//
// Steward's other markers there, stewardMadeMarker, stewardActiveMarker and stewardUnlandedMarker, are read for their
// times or to spare a look, and one that can't be read has the worktree looked at, never taken.

// stewardPartialMarker is the file in a worktree's own git directory that says it holds only part of an archive:
// written before the first of the archive's files is put in it, and removed after the last.
const stewardPartialMarker = "steward-partial"

// settledMarker is the file beside an archive's manifest that says its draft isn't owed to its name any more.
const settledMarker = "settled.json"

// writingSuffix ends the name a marker is written under before it is renamed into place.
const writingSuffix = ".writing"

// stewardLeftMarker is the file steward writes in a worktree's own git directory when it didn't archive it, or didn't
// retire it for a file git ignores: why.
const stewardLeftMarker = "steward-left"

// stewardKeepMarker is the file in a worktree's own git directory that keeps it standing: why.
const stewardKeepMarker = "steward-keep"

// partialWorktree is what stewardPartialMarker holds: the archive's folder, and which attempt at bringing it back was
// under way.
type partialWorktree struct {
	Archive string `json:"archive"`
	Attempt string `json:"attempt"`
}

// settledArchive is what settledMarker holds: when the archive was settled, and the attempt that brought it back, empty
// when a worktree of its name stood on after it was made and was moved or retired as landed.
type settledArchive struct {
	Settled time.Time `json:"settled"`
	Attempt string    `json:"attempt,omitempty"`
}

// newAttempt names an attempt apart from every other on this machine.
func newAttempt() string {
	return strconv.Itoa(os.Getpid()) + "-" + strconv.FormatInt(time.Now().UnixNano(), 10)
}

// writtenWhole is what is written whole and read whole: the two markers that decide something, and an archive's
// manifest.
type writtenWhole interface {
	partialWorktree | settledArchive | worktreeArchive
}

// writeWhole writes contents as JSON to place, on the disk before it returns, under another name first, so place never
// holds half of it.
func writeWhole[Contents writtenWhole](place string, contents Contents) error {
	encoded, encodeError := json.MarshalIndent(contents, "", "\t")
	if encodeError != nil {
		return encodeError
	}
	writing := place + writingSuffix
	if writeError := os.WriteFile(writing, append(encoded, '\n'), 0o600); writeError != nil {
		return writeError
	}
	if flushError := flushToDisk(writing); flushError != nil {
		return flushError
	}
	if renameError := os.Rename(writing, place); renameError != nil {
		return renameError
	}
	return flushToDisk(filepath.Dir(place))
}

// readWhole reads the JSON at place into contents, and reports whether a file is there. One that is and can't be read
// whole is an error naming it.
func readWhole[Contents writtenWhole](place string, contents *Contents) (bool, error) {
	encoded, readError := os.ReadFile(place)
	if errors.Is(readError, fs.ErrNotExist) {
		return false, nil
	}
	if readError == nil {
		readError = json.Unmarshal(encoded, contents)
	}
	if readError != nil {
		return true, fmt.Errorf("%s can't be read whole: %w", place, readError)
	}
	return true, nil
}

// markPartial says the worktree at path holds only part of the archive in folder, until clearPartial, and returns the
// attempt's name.
func markPartial(path string, folder string) (string, error) {
	gitDirectory, gitDirectoryError := worktreeGitDirectory(path)
	if gitDirectoryError != nil {
		return "", gitDirectoryError
	}
	attempt := newAttempt()
	return attempt, writeWhole(filepath.Join(gitDirectory, stewardPartialMarker), partialWorktree{Archive: folder,
		Attempt: attempt})
}

// clearPartial says the worktree at path is whole again.
func clearPartial(path string) error {
	gitDirectory, gitDirectoryError := worktreeGitDirectory(path)
	if gitDirectoryError != nil {
		return gitDirectoryError
	}
	return os.Remove(filepath.Join(gitDirectory, stewardPartialMarker))
}

// partialArchive is the folder of the archive the worktree at path holds only part of, empty when it is whole, or why
// that can't be told.
//
// A restore settles its archive once every file is in place, and then clears its marker, so a marker left by one
// stopped between the two names an attempt the archive was settled by: that worktree is whole, and the marker goes. A
// marker of any other attempt stands, so a half-restored worktree moved aside stays one after its archive came back.
//
// git registers a worktree before there is a git directory to put a marker in, and a restore stopped right there, as by
// a full disk, leaves none. Such a worktree has no index, since nothing was checked out in it yet, and is refused for
// that: archived, its missing files would read as a newer draft than the one it was to hold.
func partialArchive(path string) (string, error) {
	gitDirectory, gitDirectoryError := worktreeGitDirectory(path)
	if gitDirectoryError != nil {
		return "", gitDirectoryError
	}
	partial := partialWorktree{}
	place := filepath.Join(gitDirectory, stewardPartialMarker)
	marked, readError := readWhole(place, &partial)
	if readError != nil {
		return "", readError
	}
	if !marked {
		if _, statError := os.Stat(filepath.Join(gitDirectory, "index")); statError != nil {
			return "", fmt.Errorf("it was registered and never checked out, as a restore stopped at its start leaves "+
				"one, and holds nothing; steward worktree list shows whether its name has an archive: %w", statError)
		}
		return "", nil
	}
	if !filepath.IsAbs(partial.Archive) || partial.Attempt == "" {
		return "", fmt.Errorf("%s can't be read whole: it names no archive or no attempt", place)
	}
	settled, settledError := readSettled(partial.Archive)
	if settledError != nil {
		return "", settledError
	}
	if settled.Attempt == partial.Attempt {
		// Ignored: a marker that stays reads the same the next time, while the archive does.
		_ = os.Remove(place)
		return "", nil
	}
	return partial.Archive, nil
}

// checkWhole is why the worktree at path isn't to be touched, with what to do about it, when it holds only part of an
// archive or that can't be told, and nil when it is whole.
func checkWhole(mainCheckout string, path string) error {
	folder, partialError := partialArchive(path)
	if partialError != nil {
		return fmt.Errorf("whether %s holds all of its draft can't be told: %w", path, partialError)
	}
	if folder == "" {
		return nil
	}
	return errors.New(partialSaid(mainCheckout, path, folder))
}

// partialSaid says that the worktree at path holds only part of the archive in folder, and the commands that move it
// aside and bring the whole draft back. git's own move refuses a worktree that holds a submodule, so it is moved and
// git told where it is, and where each copy of its own it has of a submodule is: one whose registration still named the
// old place would share its git directory with the copy restored there. steward removes neither.
func partialSaid(mainCheckout string, path string, folder string) string {
	name := filepath.Base(filepath.Dir(folder))
	said := fmt.Sprintf("%s holds only part of the archive %s: bringing it back stopped partway. "+
		"The archive holds all of the draft.", path, folder)
	aside := path
	if worktreeName(path) == name {
		for count := 1; ; count++ {
			aside = path + "-partial" + strconv.Itoa(count)
			if _, statError := os.Lstat(aside); errors.Is(statError, fs.ErrNotExist) {
				break
			}
		}
		said += fmt.Sprintf(" To get it, move this worktree aside and ask again:\n  mv %s %s\n  git -C %s worktree "+
			"repair %s%s\n  go run ./command/steward worktree %s", shellQuoted(path), shellQuoted(aside),
			shellQuoted(mainCheckout), shellQuoted(aside), copiesRepaired(mainCheckout, path, aside), name)
	} else {
		said += fmt.Sprintf(" To get it: go run ./command/steward worktree %s", name)
	}
	return said + fmt.Sprintf("\nsteward never removes the one moved aside. Once nothing in it is missed:\n  git -C "+
		"%s worktree remove --force %s", shellQuoted(mainCheckout), shellQuoted(aside))
}

// copiesRepaired is the command, each on a line of its own, that tells git where each copy of its own the worktree at
// path has of a submodule is once the worktree is moved to aside, or a line saying they can't be read.
func copiesRepaired(mainCheckout string, path string, aside string) string {
	links, linksError := project.GitlinksOf(path)
	repositories, repositoriesError := submoduleRepositories(mainCheckout, path)
	if copiesError := errors.Join(linksError, repositoriesError); copiesError != nil {
		return fmt.Sprintf("\n(its submodules can't be read, so repair each copy it has in its repository too: %v)",
			copiesError)
	}
	said := ""
	for _, link := range links {
		place := filepath.FromSlash(link.Path)
		repository, named := repositories[link.Path]
		if named && holdsFiles(filepath.Join(path, place)) {
			said += fmt.Sprintf("\n  git --git-dir=%s worktree repair %s", shellQuoted(repository),
				shellQuoted(filepath.Join(aside, place)))
		}
	}
	return said
}

// readSettled is when and how the archive in folder was settled, its time zero when it wasn't.
func readSettled(folder string) (settledArchive, error) {
	settled := settledArchive{}
	place := filepath.Join(folder, settledMarker)
	marked, readError := readWhole(place, &settled)
	if readError == nil && marked && settled.Settled.IsZero() {
		readError = fmt.Errorf("%s can't be read whole: it names no time", place)
	}
	return settled, readError
}

// settleArchives settles every archive of the name in archives that isn't yet, so none is handed out again: all of
// them, since an older one left unsettled would be the next worktree of the name. attempt is the restore's that brought
// one back, empty when a worktree of the name stood on.
func settleArchives(archives string, name string, attempt string) error {
	stored, readError := archivesOf(archives, name)
	if readError != nil {
		return readError
	}
	for _, one := range stored {
		if !one.settled.Settled.IsZero() {
			continue
		}
		if writeError := writeWhole(filepath.Join(one.folder, settledMarker), settledArchive{Settled: time.Now(),
			Attempt: attempt}); writeError != nil {
			return writeError
		}
	}
	return nil
}

// settleStanding settles the archives of the worktree at path, which stands whole and holds no work, before it is moved
// or removed: it stood on after they were made, so what they hold landed or came back with it, and the next worktree of
// its name is a new one.
func settleStanding(path string) error {
	archives, archivesError := worktreeArchives()
	if archivesError != nil {
		return archivesError
	}
	return settleArchives(archives, worktreeName(path), "")
}

// keptReason is why the worktree at path is kept, empty when it isn't. A marker that is there and can't be read, or
// holds nothing, keeps it too, and is named. A path with no git directory to hold one isn't kept: everything that asks
// goes on to read that directory, and refuses there.
func keptReason(path string) string {
	gitDirectory, gitDirectoryError := worktreeGitDirectory(path)
	if gitDirectoryError != nil {
		return ""
	}
	marker := filepath.Join(gitDirectory, stewardKeepMarker)
	reason, readError := os.ReadFile(marker)
	switch {
	case errors.Is(readError, fs.ErrNotExist):
		return ""
	case readError != nil:
		return fmt.Sprintf("its marker can't be read: %v", readError)
	case len(reason) == 0:
		return fmt.Sprintf("its marker %s gives no reason", marker)
	}
	return string(reason)
}

// keepLeftReason keeps why the worktree at path was left standing, for the list, with when.
func keepLeftReason(path string, reason error) {
	if gitDirectory, gitDirectoryError := worktreeGitDirectory(path); gitDirectoryError == nil {
		// Ignored: a marker that can't be written costs the list a line, never the worktree.
		_ = os.WriteFile(filepath.Join(gitDirectory, stewardLeftMarker), []byte(reason.Error()), 0o644)
	}
}

// leftFor reports whether the worktree at path was left standing for reason the last time too, so a make that meets it
// says so once. A marker that can't be read is no reason kept, and it is said again.
func leftFor(path string, reason error) bool {
	gitDirectory, gitDirectoryError := worktreeGitDirectory(path)
	if gitDirectoryError != nil {
		return false
	}
	kept, readError := os.ReadFile(filepath.Join(gitDirectory, stewardLeftMarker))
	return readError == nil && string(kept) == reason.Error()
}

// leftReason is when steward last left the worktree at path standing rather than archive it, and why, empty when it
// never did, or that the marker saying so can't be read.
func leftReason(path string) string {
	gitDirectory, gitDirectoryError := worktreeGitDirectory(path)
	if gitDirectoryError != nil {
		return ""
	}
	marker := filepath.Join(gitDirectory, stewardLeftMarker)
	information, statError := os.Stat(marker)
	if errors.Is(statError, fs.ErrNotExist) {
		return ""
	}
	reason, readError := os.ReadFile(marker)
	if statError != nil || readError != nil || len(reason) == 0 {
		return fmt.Sprintf("why it was left standing can't be read from %s", marker)
	}
	// Its first line: the reason's advice below it was said when it was given.
	first, _, _ := strings.Cut(string(reason), "\n")
	return fmt.Sprintf("left standing %s: %s", information.ModTime().Format(time.DateTime), first)
}
