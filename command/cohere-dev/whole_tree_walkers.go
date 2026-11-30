package main

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// wholeTreeWalkersUnlisted is every package whose test log says it reads the whole tree without the list saying so, or
// says the list is stale, each said as a reason, empty when the logs and the list agree. A package reads the whole
// tree when its test opens root, the repository's root, as a directory: go's test cache then keys it on every
// root-level file's size and time, and an edit to a document at the root reruns it, which is what wholeTreeReaders
// exists to name. So a package not on the list whose log opens root is refused, and so is a listed reader whose log
// no longer does. A package that left no log, its test
// replayed from go's cache, says nothing either way.
//
// reads is testReads' logs by import path, readers the list, and directoryOf the directory of an import path of our
// own modules, slash separated from root, which a log's relative paths are read from.
func wholeTreeWalkersUnlisted(
	root string,
	reads map[string][]string,
	readers []wholeTreeReader,
	directoryOf func(importPath string) (string, bool),
) []string {
	var said []string
	for _, importPath := range slices.Sorted(maps.Keys(reads)) {
		directory, ours := directoryOf(importPath)
		if !ours {
			continue
		}
		index := slices.IndexFunc(readers, func(reader wholeTreeReader) bool { return reader.directory == directory })
		walks := opensDirectory(root, directory, reads[importPath], root)
		switch {
		case walks && index < 0:
			said = append(said, directory+" opens the repository's root, so an edit to any file there reruns it: "+
				"name it in wholeTreeReaders with why it reads the whole tree")
		case !walks && index >= 0:
			said = append(said, directory+" is a whole tree reader whose test no longer opens the repository's "+
				"root: take it off wholeTreeReaders, since a keyed one's key would vouch for reads it no longer makes "+
				"and a list that names what isn't so is no list")
		}
	}
	return said
}

// opensDirectory reports whether log, a test's lines read from directory, slash separated from root, opens target.
func opensDirectory(root string, directory string, log []string, target string) bool {
	start := filepath.Join(root, filepath.FromSlash(directory))
	working := start
	for _, line := range log {
		// Each log of a package testReads joins starts at its directory again, a log a process.
		if line == testLogHeader {
			working = start
			continue
		}
		kind, value, _ := strings.Cut(line, " ")
		switch kind {
		case "chdir":
			working = absoluteFrom(working, value)
		case "open":
			if absoluteFrom(working, value) == filepath.Clean(target) {
				return true
			}
		}
	}
	return false
}
