package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/steward-go/source/gotest"
)

// rootReadCure is what the refusal of an unlisted package that reads the repository's root says to do about it.
const rootReadCure = "a test reads the repository root by accident, so any new top-level file reruns it: find the " +
	"call that made this line (an EvalSymlinks or Abs walk, exec with Dir at the root, a loader or importer working " +
	"from an in-repository folder) and read from a copy or by name, or, if it reads the whole tree on purpose, name " +
	"it in whole_tree_readers.Readers with why"

// wholeTreeWalkersUnlisted is every package whose test log says it reads the whole tree without the list saying so, or
// says the list is stale, each said as a reason, empty when the logs and the list agree. A package reads the whole
// tree when its test reads root, the repository's root, a stat of it or an open (rootReads): go's test cache then keys
// it on the root's entries, and an edit to a document at the root reruns it, which is what whole_tree_readers.Readers
// exists to name. Nearly every such read is an accident, a walk that resolves its way up to the root or a child started
// there (#z15hs2d). So a package not on the list whose log reads root is refused, named with each read and the cure
// (rootReadCure), and so is a listed reader whose log no longer does. A package that left no log, its test replayed
// from go's cache, says nothing either way.
//
// The -race parts' logs are held as the plain ones are, a package's reads of the root in either counting, but a -race
// log alone never says a listed reader stopped walking: a reader's -race run may read none of the tree (RaceTree), and
// may run in a job whose plain run replayed.
//
// A gated reader (whole_tree_readers.Reader.Gate) is held the other way round: its log here is its Tests run's, and its
// -race run's, each with its gate unset, which must read no root, since its package stays in Tests under go's own key,
// which would then key it on the root's entries again. Its keyed run's log is held to read the root where it is proven
// (proveWholeTree).
//
// reads and raceReads are the plain and -race parts' logs by import path (plainLogs, raceLogs), readers the list, and
// directoryOf the directory of an import path of our own modules, slash separated from root, which a log's relative
// paths are read from.
func wholeTreeWalkersUnlisted(
	root string,
	reads map[string][]string,
	raceReads map[string][]string,
	readers []whole_tree_readers.Reader,
	directoryOf func(importPath string) (string, bool),
) []string {
	targets := rootTargets(root)
	logged := map[string]bool{}
	for importPath := range reads {
		logged[importPath] = true
	}
	for importPath := range raceReads {
		logged[importPath] = true
	}
	var said []string
	for _, importPath := range slices.Sorted(maps.Keys(logged)) {
		directory, ours := directoryOf(importPath)
		if !ours {
			continue
		}
		index := slices.IndexFunc(
			readers,
			func(reader whole_tree_readers.Reader) bool { return reader.Directory == directory },
		)
		// Read apart, since each log starts from the package's directory, and one read in both said once.
		read := rootReads(root, directory, reads[importPath], targets)
		for _, raceRead := range rootReads(root, directory, raceReads[importPath], targets) {
			if !slices.Contains(read, raceRead) {
				read = append(read, raceRead)
			}
		}
		_, ranPlain := reads[importPath]
		switch {
		case index >= 0 && readers[index].Gate != "":
			if len(read) > 0 {
				said = append(said, directory+" is a gated whole tree reader whose test reads the repository's root "+
					"with its gate "+readers[index].Gate+" unset, so its gate leaks: its package stays in Tests, "+
					"whose key would hold every file at the root again")
			}
		case len(read) > 0 && index < 0:
			said = append(said, fmt.Sprintf("%s reads `%s`: %s", importPath, strings.Join(read, "`, `"),
				rootReadCure))
		case len(read) == 0 && index >= 0 && ranPlain:
			said = append(said, noLongerWalks(directory))
		}
	}
	return said
}

// noLongerWalks is the refusal of a listed reader at directory whose test no longer reads the repository's root.
func noLongerWalks(directory string) string {
	return directory + " is a whole tree reader whose test no longer reads the repository's root: take it off " +
		"whole_tree_readers.Readers, since a keyed one's key would vouch for reads it no longer makes and a list " +
		"that names what isn't so is no list"
}

// rootTargets is root, clean, and its real path when that is another: what a read of the repository's root names.
func rootTargets(root string) []string {
	targets := []string{filepath.Clean(root)}
	// A root that doesn't resolve has only its own spelling, which the job's reads of it would already have failed on.
	if real, realError := filepath.EvalSymlinks(root); realError == nil && real != targets[0] {
		targets = append(targets, real)
	}
	return targets
}

// rootReads is each read of root, the repository's root, in log, a test's lines read from directory, slash separated
// from root, and from each chdir after it: each `stat` and `open` of any of targets, root's own spelling and its real
// path (rootTargets), each once, in order, as `<kind> <path>`, the path absolute, and the log's own line after it when
// that names the root otherwise, `stat .` after a chdir to it or `open ../..`. It is the one reading of a root read the
// list (wholeTreeWalkersUnlisted) and a gated reader's keyed run (proveWholeTree) hold a log to.
//
// Go's test cache keys a stat of a directory on its size and modification time, and an open of one on its entries
// (cmd/go's computeTestInputsID), so either reruns the test whenever an entry at the root is added or removed: on #816
// one README in a new folder reran 52 test packages for 11m52s. A chdir only moves where the paths after it are read
// from, and go's key reads nothing of it. A test that resolves its root, as the census does (#hd5bsqh), reads it by its
// real path, and a tree copied under macOS's /var or /tmp is reached through a link to /private (J-t7es39m), so a read
// of root's real path is a read of root.
func rootReads(root string, directory string, log []string, targets []string) []string {
	start := filepath.Join(root, filepath.FromSlash(directory))
	working := start
	said := []string{}
	for _, line := range log {
		// Each log of a package gotest.TestReads joins starts at its directory again, a log a process.
		if line == gotest.LogHeaderLine {
			working = start
			continue
		}
		kind, value, _ := strings.Cut(line, " ")
		switch kind {
		case "chdir":
			working = absoluteFrom(working, value)
		case "open", "stat":
			path := absoluteFrom(working, value)
			if !slices.Contains(targets, path) {
				continue
			}
			read := kind + " " + path
			if line != read {
				read += ", the log's " + line
			}
			if !slices.Contains(said, read) {
				said = append(said, read)
			}
		}
	}
	return said
}
