// Package listed_directories reads, in this process, what a go list run in another process read, so a test that loads
// packages through go list has its result keyed on it (#cmpsz8p).
//
// Go's test cache keys a test's result on the linked test binary and on what the test's own process reads: a file it
// opens by its size and modification time, a directory it opens by every entry's name, size and modification time, and
// a path it stats by its own size and modification time. Both loaders, the language's load and the tests' go_types,
// list packages with go list in a subprocess, so nothing of a listing was keyed. A test whose fixtures go list found
// replayed its pass when a fixture file was added: a rule's fixtures read 70 diagnostics against 70 where the truth was
// 75 against 75, and a planted file no want expected read `ok (cached)`.
//
// Open stats each listed package's directory in the workspace or a main module, opens each main module's go.mod and
// each file a caller names in Files or IgnoredFiles, and, for a pattern ending in `/...`, stats every directory go's
// walk of it looks in and opens each file there whose contents go/build reads. What lies in the module cache or the
// toolchain is versioned by go.sum and the toolchain, which the test binary already carries. The reads cost a few
// system calls beside a go list subprocess.
//
// A stat and not an open, for a directory, because an open keys every entry's size and time too: a test that
// type-checks command/cohere reran on an edit to a test file there it never reads (#pp8rm6e), and the Windows check of
// `./...` reran on an edit to any Markdown file in the module (#grd6pka). What a caller judges of a package moves with
// its files' contents, which the caller reads itself or names in Files, and with which files there are, which moves
// the directory's own stat: a directory's modification time moves when an entry is added, removed or renamed, and a
// tree an integration lays gives each directory a time drawn from the names in it, so it moves there at the same
// changes (#166). A caller that judges what go list read in a file it never opens, as the notices judge the modules
// our packages import, names the file in Files. A file the build constraints leave out is opened too, as
// IgnoredFiles: an edit in place that flips its constraint changes which files the package is, and moves no
// directory's stat.
//
// A wildcard's walk judges which packages exist below it, so in each directory it looks in it also opens every file
// go/build reads a header of (readsHeader), a package's or not: a .go file whose constraint flips in place makes a
// package where there was none, a .s file's changes what go list says of its package, and neither moves a stat. Open
// carries that key itself and never leans on what its caller opens. A test file is left to OpenWalkedTests, which a
// caller that reads the packages' tests calls too, so a caller that judges none reruns on no edit to one. The walk
// reads each directory's entries through a descriptor the test log never sees (unloggedEntries), since a directory
// os.Open reads is keyed as an open. Where it cannot, as on Windows, the walk opens each directory as os does, which
// keys more than it judges and never less.
package listed_directories

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Package is what Open needs of one listed package.
type Package struct {
	ImportPath string
	Directory  string
	// Root is whether a pattern matched the package, rather than its being listed as a dependency.
	Root bool
	// MainModule is whether the package is in a main module, and MainGoMod that module's go.mod.
	MainModule bool
	MainGoMod  string
	// Files are the names, in Directory, of the files go list read whose contents the caller judges and never reads
	// itself, so Open opens each.
	Files []string
	// IgnoredFiles are the names, in Directory, of the files go list left out by their build constraints, its
	// IgnoredGoFiles and, for a caller that judges them, IgnoredOtherFiles. Open opens each, since an edit in place
	// that flips one in moves which files the package is, and neither the directory's stat nor the caller's own reads
	// of the files it kept would move (#pp8rm6e).
	IgnoredFiles []string
}

// WithoutTestFiles is names less each test file, the ignored files a caller passes when it judges a package and not
// its tests: a test file the constraints leave out changes nothing of the package, and keyed it would rerun the
// caller's test on an edit there it never judges.
func WithoutTestFiles(names []string) []string {
	var kept []string
	for _, name := range names {
		if !strings.HasSuffix(name, "_test.go") {
			kept = append(kept, name)
		}
	}
	return kept
}

// TestFiles is the test files among names, the ignored files a caller passes when it reads a package's tests beside a
// listing that passed WithoutTestFiles.
func TestFiles(names []string) []string {
	var kept []string
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			kept = append(kept, name)
		}
	}
	return kept
}

// Open reads, in this process, what a go list of patterns from workspace read in its own (see the package). Below
// a wildcard it opens no test file, which decides nothing of a package; a caller that reads the packages' tests
// calls OpenWalkedTests too.
func Open(workspace string, patterns []string, packages []Package) {
	reads := loggedReads{read: map[string]bool{}}
	// The walks first, so a listed package's stat after them finds a directory a wildcard looked in already read,
	// opened where the walk could not read it unlogged.
	reads.walk(workspace, patterns, packages, WithoutTestFiles)
	for _, listed := range packages {
		if listed.Directory == "" || (!listed.MainModule && !InDirectory(listed.Directory, workspace)) {
			continue
		}
		reads.stat(listed.Directory)
		for _, name := range listed.Files {
			reads.open(filepath.Join(listed.Directory, name))
		}
		for _, name := range listed.IgnoredFiles {
			reads.open(filepath.Join(listed.Directory, name))
		}
		if listed.MainModule {
			reads.open(listed.MainGoMod)
		}
	}
}

// OpenWalkedTests reads, in this process, what a go list of patterns from workspace read of the packages' tests,
// for a caller that reads them: it states each directory a wildcard among patterns walks, as Open does, and opens
// every test file there, a root's or one in a directory that holds no package, since a test file whose constraint
// flips in place changes the tests the caller reads, or makes a package of tests where there was none, and moves no
// directory's stat (#grd6pka). It is apart from Open because a caller that judges no test reads none: keyed on
// every test file below a wildcard, it would rerun on an edit to one it never judges (#pp8rm6e). Where the walk
// cannot read a directory unlogged, it opens the directory, as Open does.
func OpenWalkedTests(workspace string, patterns []string, packages []Package) {
	reads := loggedReads{read: map[string]bool{}}
	reads.walk(workspace, patterns, packages, TestFiles)
}

// wildcardBases is the directory a `prefix/...` pattern walks: prefix itself for a directory pattern, and otherwise
// the directory of the package named prefix, read off each root that matched, since in module and in `GOPATH` mode
// alike a root's directory ends in its import path below prefix.
func wildcardBases(workspace string, prefix string, packages []Package) []string {
	if filepath.IsAbs(prefix) {
		return []string{prefix}
	}
	if prefix == "." || strings.HasPrefix(prefix, "./") || strings.HasPrefix(prefix, "../") {
		return []string{filepath.Join(workspace, prefix)}
	}
	seen := map[string]bool{}
	var bases []string
	for _, listed := range packages {
		if !listed.Root || listed.Directory == "" {
			continue
		}
		below, matched := strings.CutPrefix(listed.ImportPath, prefix)
		if !matched || (below != "" && !strings.HasPrefix(below, "/")) {
			continue
		}
		base, isBelow := strings.CutSuffix(filepath.ToSlash(listed.Directory), below)
		if !isBelow || seen[base] {
			continue
		}
		seen[base] = true
		bases = append(bases, filepath.FromSlash(base))
	}
	return bases
}

// PackageDirectories is every directory below root, root among them, that go's walk of a pattern looks in, in its
// order: it leaves out a directory whose name starts with a dot or an underscore, testdata, one that holds a module
// of its own, and one wanted declines, and never follows a symbolic link. A directory named vendor is looked in, as a
// wildcard matches one, but nothing below it is, as no wildcard matches a vendored package (cmd/go's pkgpattern). It
// returns the walk's failure as a sentence, empty when it read every directory.
func PackageDirectories(root string, wanted func(string) bool) ([]string, string) {
	var directories []string
	walkError := filepath.WalkDir(root, func(directory string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if !entry.IsDir() {
			return nil
		}
		if directory != root {
			if walkLeavesOut(directory, entry.Name(), wanted) {
				return filepath.SkipDir
			}
			if entry.Name() == "vendor" {
				directories = append(directories, directory)
				return filepath.SkipDir
			}
		}
		directories = append(directories, directory)
		return nil
	})
	if walkError != nil {
		return nil, "walking " + root + ": " + walkError.Error()
	}
	return directories, ""
}

// walkLeavesOut reports whether go's walk of a pattern leaves out directory, named name, below its root: one whose
// name starts with a dot or an underscore, testdata, one wanted declines, and one that holds a module of its own,
// checked in that order, so a go.mod is stated only where the walk would have looked.
func walkLeavesOut(directory string, name string, wanted func(string) bool) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata" || !wanted(directory) ||
		GoModAt(directory)
}

// walkedDirectory is one directory a wildcard's walk looks in, and the names in it whose contents go/build reads.
type walkedDirectory struct {
	path       string
	headerRead []string
}

// unloggedWalk is the directories PackageDirectories(root) would return, each with the names in it go/build reads a
// header of, read with no directory opened as the test log sees an open (unloggedEntries), or false where any of them
// could not be read so, and the caller walks as os does instead. A go.mod's stat, which says where a module of its own
// starts, is logged as it is in PackageDirectories.
func unloggedWalk(root string) ([]walkedDirectory, bool) {
	var walked []walkedDirectory
	var walk func(directory string, descends bool) bool
	walk = func(directory string, descends bool) bool {
		entries, read := unloggedEntries(directory)
		if !read {
			return false
		}
		each := walkedDirectory{path: directory}
		var below []string
		for _, entry := range entries {
			if entry.IsDir() {
				below = append(below, entry.Name())
			} else if readsHeader(entry.Name()) {
				each.headerRead = append(each.headerRead, entry.Name())
			}
		}
		walked = append(walked, each)
		if !descends {
			return true
		}
		for _, name := range below {
			child := filepath.Join(directory, name)
			if walkLeavesOut(child, name, func(string) bool { return true }) {
				continue
			}
			// A directory named vendor is looked in, and nothing below it is, as in PackageDirectories.
			if !walk(child, name != "vendor") {
				return false
			}
		}
		return true
	}
	if !walk(root, true) {
		return nil, false
	}
	return walked, true
}

// headerReadExtensions are the extensions of the files besides .go ones that go/build matches to a package, the cases
// of fileListForExt in go/build's build.go (Go 1.27.4). Its matchFile reads the build constraints in each one's header,
// all but a .syso's, which it takes whole; a .syso is opened here too, so the list stays go/build's own.
var headerReadExtensions = map[string]bool{
	".c": true, ".cc": true, ".cpp": true, ".cxx": true, ".m": true, ".h": true, ".hh": true, ".hpp": true,
	".hxx": true, ".f": true, ".F": true, ".for": true, ".f90": true, ".s": true, ".S": true, ".sx": true,
	".swig": true, ".swigcxx": true, ".syso": true,
}

// readsHeader reports whether go/build reads the file named name to decide which package's files it is: a .go file,
// or one of headerReadExtensions, whose name starts with neither a dot nor an underscore, the names its matchFile
// passes over unread.
func readsHeader(name string) bool {
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
		return false
	}
	extension := ""
	if index := strings.LastIndex(name, "."); index >= 0 {
		extension = name[index:]
	}
	return extension == ".go" || headerReadExtensions[extension]
}

// GoModAt reports whether directory holds a go.mod, which makes it a module of its own that go's walk stops at.
func GoModAt(directory string) bool {
	info, statError := os.Stat(filepath.Join(directory, "go.mod"))
	return statError == nil && !info.IsDir()
}

// InDirectory reports whether path is directory or below it.
func InDirectory(path string, directory string) bool {
	relative, relativeError := filepath.Rel(directory, path)
	return relativeError == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
