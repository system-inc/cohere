package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// A tree laid fresh in each integrate job reads to Go's test cache as all new (#e94a6r4, J-wk7r0nz): a test's result
// replays only when every file it opened or statted inside the module has the size, mode and modification time it had
// when the result was saved (cmd/go's computeTestInputsID), and a checkout stamps every file with the moment it was
// written. So the first warm run compiled from the cache and replayed 70 of 438 packages' tests.
//
// stampTreeTimes gives each tracked file of a laid tree a modification time drawn from its git blob's id (objectTime),
// so the same content laid again, in any job, reads the same, and changed content reads changed: its blob id is new, so
// is its time, and its tests run. Go never reads a file's bytes for this key, so the time is what stands in for them,
// and it now follows them. A file the tree doesn't track, a build's output or a test's scratch, keeps the time it was
// written, and reads as new, which it is.
//
// Every directory, the root among them, is given a time drawn from the names git tracks directly in it and the kind of
// each, a file, a symbolic link, a directory or a submodule (directoryTimes), so it moves when an entry is added,
// removed, renamed or laid as another kind there, and at no other change. The kind is in it because Go rechecks only
// the paths the last run logged: a file swapped for a directory of its name holding Go files keeps the parent's names
// and count, and a test that stats the parent and never read the file replayed (the Go Square's review of #242). Go
// keys a test that opens a directory on its stat and on the name and stat of every entry in it (cmd/go's hashOpen), and
// one that only stats it on its own size, mode and time (hashStat), which is how a test keys on what a directory holds
// without keying on every file in it (#pp8rm6e). A directory stamped by its tree's id moved whenever anything beneath
// it changed, and so did the listing of every directory above it: one line changed in
// documentation/contract/Contract.md reran 30 of 427 packages on the Mac with tree-id times, and 14 with one time for
// every directory (#ntrewm3). An edit beneath a directory changes none of the names above it, so a time from names
// reads like the one time there, while a stat of a directory a file was added to reads changed on any file system; with
// one time it read the same, and on APFS only its size, which follows the count of entries, could tell.

// objectTimeEpoch is where objectTime's range starts, and objectTimeSpan its width in seconds: 1980 to 1997, so a
// stamped time is always years in the past and never meets Go's rule that a file younger than two seconds can't be
// cached (cmd/go's modTimeCutoff).
var (
	objectTimeEpoch = time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC)
	objectTimeSpan  = uint64(17 * 365 * 24 * 60 * 60)
)

// treeStampScheme names how stampTreeTimes times a laid tree, kept in each job's rerun record, so a job after a change
// of scheme names that as why its tests reread every path (#jcvkzkf): J-3ftea7k, the first job to stamp directories by
// their names (#166), reran 297 packages that no path's object explained. Change it with the scheme.
const treeStampScheme = "files by their blobs, directories by the names and kinds in them"

// gitEntryTime is the modification time stampTreeTimes gives a laid tree's .git, which git doesn't track, the start
// of objectTime's range, so it is as old as any stamped file and as safe from Go's two-second rule.
var gitEntryTime = objectTimeEpoch

// directoryTimes is the time stampTreeTimes gives each directory of a tree, the root as ".", from listing, the tree's
// `git ls-tree -r -t -z --full-tree` output: objectTime of the sha256 of its directoryStampInput. Every kind of entry
// is one, a file, a directory, a symbolic link and a submodule's gitlink alike, since each is an entry a listing of it
// holds.
func directoryTimes(listing string) (map[string]time.Time, error) {
	entries := map[string][]directoryEntry{".": {}}
	for _, line := range strings.Split(listing, "\x00") {
		if line == "" {
			continue
		}
		header, entryPath, found := strings.Cut(line, "\t")
		fields := strings.Fields(header)
		if !found || len(fields) != 3 {
			return nil, fmt.Errorf("git ls-tree said %q, not a mode, a type, an id and a path", line)
		}
		if fields[1] == "tree" {
			if _, seen := entries[entryPath]; !seen {
				entries[entryPath] = []directoryEntry{}
			}
		}
		parent := path.Dir(entryPath)
		entries[parent] = append(
			entries[parent],
			directoryEntry{name: path.Base(entryPath), kind: entryKind(fields[0])},
		)
	}
	times := map[string]time.Time{}
	for directory, held := range entries {
		digest := sha256.Sum256([]byte(directoryStampInput(held)))
		stamp, timeError := objectTime(hex.EncodeToString(digest[:]))
		if timeError != nil {
			return nil, fmt.Errorf("stamping %s: %w", directory, timeError)
		}
		times[directory] = stamp
	}
	return times, nil
}

// directoryEntry is one entry directly in a directory, by its name and its kind (entryKind).
type directoryEntry struct {
	name string
	kind string
}

// directoryStampInput is what a directory's stamped time is drawn from: each entry directly in it, in name order, as
// its name, a NUL, its kind and a NUL. A name holds no NUL and a kind is one of entryKind's words, so two different
// listings never read the same.
func directoryStampInput(entries []directoryEntry) string {
	sorted := slices.Clone(entries)
	slices.SortFunc(sorted, func(first directoryEntry, second directoryEntry) int {
		return strings.Compare(first.name, second.name)
	})
	var input strings.Builder
	for _, entry := range sorted {
		input.WriteString(entry.name + "\x00" + entry.kind + "\x00")
	}
	return input.String()
}

// entryKind is the kind of entry a `git ls-tree` mode lays on disk: "directory" for a tree (040000), "link" for a
// symbolic link (120000), "submodule" for a gitlink (160000), a directory on disk but a tree of its own, and "file"
// for a blob, executable or not. An executable bit is no kind: it moves the file's own mode, which Go keys wherever it
// reads the file, and nothing a listing of its directory holds.
func entryKind(mode string) string {
	switch mode {
	case "040000":
		return "directory"
	case "120000":
		return "link"
	case "160000":
		return "submodule"
	}
	return "file"
}

// objectTime is the modification time stampTreeTimes gives a git object, from its id: seconds past objectTimeEpoch from
// the id's first eight bytes, within objectTimeSpan, and nanoseconds from its next eight, so two different objects of
// one size share a time with odds of about one in 2^59.
func objectTime(id string) (time.Time, error) {
	raw, decodeError := hex.DecodeString(id)
	if decodeError != nil || len(raw) < 16 {
		return time.Time{}, fmt.Errorf("%q is no git object id", id)
	}
	var seconds uint64
	var nanoseconds uint64
	for _, value := range raw[:8] {
		seconds = seconds<<8 | uint64(value)
	}
	for _, value := range raw[8:16] {
		nanoseconds = nanoseconds<<8 | uint64(value)
	}
	return objectTimeEpoch.Add(time.Duration(seconds%objectTimeSpan)*time.Second +
		time.Duration(nanoseconds%uint64(time.Second))), nil
}

// treeEntry is one line of `git ls-tree`: its type, blob or tree, its object id, and its path from the tree's root.
type treeEntry struct {
	kind string
	id   string
	path string
}

// stampTreeTimes stamps tree, a checked-out worktree, by its `HEAD`: every tracked file by its blob's id, and every
// directory and the root by the names and kinds in it (directoryTimes), the directories last and deepest first, since
// stamping a file leaves its directory's time alone but nothing else must touch a directory once it is stamped. A
// symbolic link and a submodule's gitlink are left as they are: the link's own time is the link's, and a submodule is a
// tree of its own, stamped by its own call.
//
// A blob's time is a claim that the bytes on disk are that blob, so a tracked file that differs from `HEAD` when the
// stamp runs, written by the lay, by go or by a filter, is left the time it was written and returned, never stamped:
// stamped, a file of the same size would read to Go as unchanged, and a test could replay a result saved over other
// bytes (system_cohere's review). The index is refreshed first, so a file that matches `HEAD` but was only touched
// reads as clean.
func stampTreeTimes(tree string) ([]string, error) {
	// Ignored: --refresh exits 1 when an entry needs updating, which the diff below reads in its own words.
	_, _ = gitCombined(tree, "update-index", "-q", "--refresh")
	differing, diffError := gitOutput(tree, "diff-index", "--name-only", "-z", "--no-renames", "HEAD", "--")
	if diffError != nil {
		return nil, fmt.Errorf("reading which tracked files differ from the tree's HEAD: %w", diffError)
	}
	unstamped := []string{}
	for _, path := range strings.Split(differing, "\x00") {
		if path != "" {
			unstamped = append(unstamped, path)
		}
	}
	listing, listError := gitOutput(tree, "ls-tree", "-r", "-t", "-z", "--full-tree", "HEAD")
	if listError != nil {
		return nil, fmt.Errorf("listing the tree to stamp: %w", listError)
	}
	directoryStamps, directoriesError := directoryTimes(listing)
	if directoriesError != nil {
		return nil, directoriesError
	}
	files := []treeEntry{}
	for _, line := range strings.Split(listing, "\x00") {
		if line == "" {
			continue
		}
		header, path, found := strings.Cut(line, "\t")
		fields := strings.Fields(header)
		if !found || len(fields) != 3 {
			return nil, fmt.Errorf("git ls-tree said %q, not a mode, a type, an id and a path", line)
		}
		mode, kind, id := fields[0], fields[1], fields[2]
		if kind == "blob" && mode != "120000" && !slices.Contains(unstamped, path) {
			files = append(files, treeEntry{kind: kind, id: id, path: path})
		}
	}
	for _, entry := range files {
		stamp, timeError := objectTime(entry.id)
		if timeError != nil {
			return nil, fmt.Errorf("stamping %s: %w", entry.path, timeError)
		}
		if stampError := stampTreePath(tree, entry, stamp); stampError != nil {
			return nil, stampError
		}
	}
	if stampError := stampDirectoryTimes(tree, directoryStamps); stampError != nil {
		return nil, stampError
	}
	return unstamped, nil
}

// stampDirectoryTimes stamps tree's directories at stamps, directoryTimes of its listing, the directories last and
// deepest first, then its own .git, then its root, as stampTreeTimes stamps them once its files are stamped, and as a
// kept tree's stamp does once it has stamped what its checkout wrote (stampMovedTrees).
func stampDirectoryTimes(tree string, stamps map[string]time.Time) error {
	directories := []treeEntry{}
	for path := range stamps {
		if path != "." {
			directories = append(directories, treeEntry{kind: "tree", path: path})
		}
	}
	// Deepest first, so a directory is stamped after every directory inside it, and by path beside, so two runs over
	// one tree stamp in one order.
	slices.SortFunc(directories, func(first treeEntry, second treeEntry) int {
		if depth := strings.Count(second.path, "/") - strings.Count(first.path, "/"); depth != 0 {
			return depth
		}
		return strings.Compare(first.path, second.path)
	})
	// The tree's own .git, a worktree's file naming its git directory, is written whenever the tree is laid, and git
	// never tracks it, so it is stamped at gitEntryTime, before the root: a test that lists the root reads its
	// stat, and one that finds the repository opens it (#ntrewm3). Shackler lays each job's tree afresh, and a .git
	// written anew each job reran every package whose tests read the root, 48 of 441 on an identical tree (J-pn426fv).
	gitEntry := treeEntry{kind: "git", path: ".git"}
	for _, entry := range slices.Concat(directories, []treeEntry{gitEntry, {kind: "tree", path: "."}}) {
		when := gitEntryTime
		if entry.kind == "tree" {
			when = stamps[entry.path]
		}
		if stampError := stampTreePath(tree, entry, when); stampError != nil {
			return stampError
		}
	}
	return nil
}

// stampTreePath gives entry, a path of tree, the time when, unless it holds it already. A directory or .git that isn't
// on disk is passed over: a directory git tracks only through files that aren't checked out has nothing on disk to
// stamp, and a tree laid without a .git of its own has none.
func stampTreePath(tree string, entry treeEntry, when time.Time) error {
	place := filepath.Join(tree, filepath.FromSlash(entry.path))
	// A path already at its stamp is left as it is, so a kept tree moved to the next merge restamps only what the
	// move changed: stamped again, a file keeps its time but its change time moves, and git's index then reads it as
	// a file to hash again, and its checkout as one to write again (moveKeptTree).
	if information, statError := os.Lstat(place); statError == nil && information.ModTime().Equal(when) {
		return nil
	}
	if changeError := os.Chtimes(place, when, when); changeError != nil {
		if entry.kind != "blob" && errors.Is(changeError, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("stamping %s: %w", entry.path, changeError)
	}
	return nil
}

// stampTreeRoot gives tree's root, a laid tree stampTreeTimes stamped, its stamp again, the time drawn from the names
// and kinds `HEAD` tracks directly in it (directoryTimes), once a step has removed an entry it made there: the removal
// leaves the root's names as the stamp drew them, and its time the removal's. A root already at its stamp is left as
// it is, as stampTreeTimes leaves one.
func stampTreeRoot(tree string) error {
	listing, listError := gitOutput(tree, "ls-tree", "-z", "--full-tree", "HEAD")
	if listError != nil {
		return fmt.Errorf("listing the tree's root: %w", listError)
	}
	stamps, directoriesError := directoryTimes(listing)
	if directoriesError != nil {
		return directoriesError
	}
	when := stamps["."]
	if information, statError := os.Lstat(tree); statError == nil && information.ModTime().Equal(when) {
		return nil
	}
	return os.Chtimes(tree, when, when)
}
