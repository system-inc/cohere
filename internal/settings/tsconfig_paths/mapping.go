// Package tsconfig_paths reads a tsconfig's `paths` the way the program's own tsc reads them, without building the
// program or listing a single source file, and resolves a specifier through them as module resolution would. The
// settings reader asks it which library a project stands on (settings_file.Detection), before any program exists.
//
// A package of its own, beside the settings reader rather than in the program, since the program imports the settings
// and the settings can't import the program back.
package tsconfig_paths

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/tsoptions"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs"
)

// Mapping is one tsconfig's `paths`, merged over everything it extends as tsc merges them.
type Mapping struct {
	// Files are the tsconfig, every file its `extends` chain read, and then what the parse read to find those, the
	// `package.json` of a package one is extended from, whose own words say which of its files that is. They are
	// absolute, the tsconfig first. Anything keyed on what the mapping says keys on these, since an edit to any of them
	// can move a pattern.
	Files []string

	// Digests is of the text the parse read of each of Files, by path, for a cache's key: read again later, a file
	// somebody saved meanwhile would be another mapping's. A file the parse read twice with another text each time has
	// none.
	Digests map[string][sha256.Size]byte

	// Absent are those of Files the parse found nothing at, such as a tsconfig a framework has yet to write. The
	// mapping is what it is because they weren't there, so a cache's key says that of them.
	Absent map[string]bool

	// Missing are the paths the parse looked for and found nothing at, sorted: `./generated/tsconfig` and the same with
	// `.json` for an `extends` neither is there for, which names none of Files, and each folder a package was looked
	// for in. A file written at one of them may change the mapping, and nothing else read here would say so.
	Missing []string

	// entries are the `paths` patterns in the order the declaring file wrote them, each with its targets as written.
	entries []entry

	// base is the directory the targets resolve against: the directory of the file that declared `paths`, which tsc
	// carries as PathsBasePath, since `paths` may come from a file it extends in another directory.
	base string
}

// entry is one `paths` pattern and its targets, as written.
type entry struct {
	pattern string
	targets []string
}

// Resolution is where a specifier led: the pattern that matched it, the target taken, as written, and the absolute
// path the target names, which may or may not hold a file.
type Resolution struct {
	Pattern string
	Target  string
	Path    string
}

// Resolve answers specifier as module resolution's path mapping does (the resolver's tryLoadModuleUsingPaths): a
// pattern with no star that equals the specifier wins, and otherwise the matching pattern with the longest prefix
// before its star, the first written among equals. The first target of that pattern is taken, its star replaced by
// what the specifier's star matched, relative to the base. False when no pattern matches, or the one that does names
// no target.
//
// Only the first target, where the resolver would go on to the next when one holds no module: a library of ours is
// found where its own alias first points, or not at all, so a fallback target can't make a stranger one of ours.
func (mapping *Mapping) Resolve(specifier string) (Resolution, bool) {
	if mapping == nil {
		return Resolution{}, false
	}
	var matched *entry
	matchedText := ""
	longestPrefix := -1
	for index := range mapping.entries {
		pattern := core.TryParsePattern(mapping.entries[index].pattern)
		if !pattern.IsValid() || !pattern.Matches(specifier) {
			continue
		}
		if pattern.StarIndex == -1 {
			matched, matchedText = &mapping.entries[index], ""
			break
		}
		if pattern.StarIndex > longestPrefix {
			matched, longestPrefix = &mapping.entries[index], pattern.StarIndex
			matchedText = pattern.MatchedText(specifier)
		}
	}
	if matched == nil || len(matched.targets) == 0 {
		return Resolution{}, false
	}
	target := matched.targets[0]
	path := filepath.FromSlash(strings.Replace(target, "*", matchedText, 1))
	if !filepath.IsAbs(path) {
		path = filepath.Join(mapping.base, path)
	}
	return Resolution{Pattern: matched.pattern, Target: target, Path: filepath.Clean(path)}, true
}

// stillReads reports whether every file the mapping was read from still holds the text the parse read, through the
// parse's own reader, which takes a byte order mark off, and nothing is at a path where the parse found nothing.
func (mapping *Mapping) stillReads() bool {
	for _, path := range mapping.Missing {
		if osvfs.FS().Stat(tspath.RootedPath(tspath.NormalizePath(path))) != nil {
			return false
		}
	}
	for path, digest := range mapping.Digests {
		text, isRead := osvfs.FS().ReadFile(tspath.RootedFilePath(tspath.NormalizePath(path)))
		if !isRead || sha256.Sum256([]byte(text)) != digest {
			return false
		}
	}
	return true
}

// Read is the mapping of the tsconfig at path, an absolute path, or nil when there is no file there. A relative path is
// refused rather than read against the process's directory, which every run in the process shares.
//
// The tsconfig is parsed by tsc's own reader (tsoptions), so `extends` follows tsc's rules: a relative path or a
// package name, each extended file's options under the extending file's, and `paths` resolving against the file that
// declared them. The parse is handed a file system that lists no directory, so the reader never enumerates the
// program's files, which is the one costly part of reading a tsconfig and none of the mapping. Diagnostics are not
// this reader's to report: what tsc could read is what the program's build reads, and the build names the errors.
func Read(path string) (*Mapping, error) {
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("reading the tsconfig %s: the path is not absolute", path)
	}
	absolute := filepath.Clean(path)
	memo.mutex.Lock()
	remembered, present := memo.byPath[absolute]
	memo.mutex.Unlock()
	if present && remembered.stillReads() {
		return remembered, nil
	}

	information, statError := os.Stat(absolute)
	if errors.Is(statError, fs.ErrNotExist) || (statError == nil && information.IsDir()) {
		return nil, nil
	}
	if statError != nil {
		return nil, statError
	}

	fileName := tspath.RootedFilePath(tspath.NormalizePath(absolute))
	// Ignored: the diagnostics, for the reason given above. A tsconfig that can't be read at all parses to nil and
	// reads as one with no `paths`.
	read := newUnlistedFileSystem(osvfs.FS())
	parsed, _ := tsoptions.GetParsedCommandLineOfConfigFile(
		fileName,
		&core.CompilerOptions{},
		nil,
		tsoptions.NewDefaultParseConfigHost(read),
		nil,
	)
	mapping := &Mapping{Files: []string{absolute}}
	if parsed != nil {
		for _, extended := range parsed.ExtendedSourceFiles() {
			mapping.Files = append(mapping.Files, filepath.Clean(filepath.FromSlash(string(extended))))
		}
		options := parsed.CompilerOptions()
		if options != nil && options.Paths != nil {
			for pattern, targets := range options.Paths.Entries() {
				mapping.entries = append(mapping.entries, entry{pattern: pattern, targets: targets})
			}
			mapping.base = filepath.Clean(filepath.FromSlash(string(options.GetPathsBasePath(fileName.Directory()))))
		}
	}
	for _, path := range slices.Sorted(maps.Keys(read.texts)) {
		if !slices.Contains(mapping.Files, path) {
			mapping.Files = append(mapping.Files, path)
		}
	}

	mapping.Digests, mapping.Absent = read.answersFor(mapping.Files)
	mapping.Missing = slices.Sorted(maps.Keys(read.missing))
	// A file with no digest changed under the parse or wasn't there: the next ask parses again rather than trusting
	// this.
	if len(mapping.Digests) == len(mapping.Files) {
		memo.mutex.Lock()
		memo.byPath[absolute] = mapping
		memo.mutex.Unlock()
	}
	return mapping, nil
}
