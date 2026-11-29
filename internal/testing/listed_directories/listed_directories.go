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
// each file a caller names in Files or IgnoredFiles, and opens, for a pattern ending in `/...`, every directory go's
// walk of it looks in. What lies in the module cache or the toolchain is versioned by go.sum and the toolchain, which
// the test binary already carries. The reads cost a few system calls beside a go list subprocess.
//
// A stat and not an open, for a listed directory, because what a caller judges of a package moves with its files'
// contents, which the caller reads itself or names in Files, and with which files there are, which moves the
// directory's own stat (#pp8rm6e). An open would key every file's size and time too, so a test that type-checks
// command/cohere reran on an edit to a test file there it never reads. A directory's modification time moves when an
// entry is added, removed or renamed. On a tree laid with every directory stamped one fixed time, as an integration
// lays its checkout, a directory's size on APFS still follows its entry count, so an added or removed file moves it; a
// file renamed in place keeps both, but the loader then reads it under its new name, a new path in what is keyed. A
// caller that judges what go list read in a file it never opens, as the notices judge the modules our packages import,
// names the file in Files. A file the build constraints leave out is opened too, as IgnoredFiles: an edit in place that
// flips its constraint changes which files the package is, and moves no directory's stat. A wildcard's walk still
// opens: it judges which packages exist below, and a file renamed to a .go name in a directory that held none makes a
// package where an unchanged stat would say nothing did.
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

// Open reads, in this process, what a go list of patterns from workspace read in its own (see the package).
func Open(workspace string, patterns []string, packages []Package) {
	read := map[string]bool{}
	open := func(path string) {
		if path == "" || read[path] {
			return
		}
		read[path] = true
		// Ignored: a path that cannot be opened, or closed, was read by go list or reported by it, and this read exists
		// only to be logged.
		if file, openError := os.Open(path); openError == nil {
			if closeError := file.Close(); closeError != nil {
				return
			}
		}
	}
	stat := func(path string) {
		if path == "" || read[path] {
			return
		}
		read[path] = true
		// Ignored: a path that cannot be stated was read by go list or reported by it, and this read exists only to be
		// logged.
		_, _ = os.Stat(path)
	}
	// The walks first, so a directory a wildcard looks in is opened, and a listed package's stat after it finds the
	// directory already read.
	for _, pattern := range patterns {
		prefix, wildcard := strings.CutSuffix(pattern, "/...")
		if !wildcard || strings.Contains(prefix, "...") {
			continue
		}
		for _, base := range wildcardBases(workspace, prefix, packages) {
			// Ignored: a walk that fails reads less, and go list already answered for the directories it read.
			directories, _ := PackageDirectories(base, func(string) bool { return true })
			for _, directory := range directories {
				// The walk opened each to read its entries already; this open keeps the read whatever the walk does.
				open(directory)
			}
		}
	}
	for _, listed := range packages {
		if listed.Directory == "" || (!listed.MainModule && !InDirectory(listed.Directory, workspace)) {
			continue
		}
		stat(listed.Directory)
		for _, name := range listed.Files {
			open(filepath.Join(listed.Directory, name))
		}
		for _, name := range listed.IgnoredFiles {
			open(filepath.Join(listed.Directory, name))
		}
		if listed.MainModule {
			open(listed.MainGoMod)
		}
	}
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
			name := entry.Name()
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata" ||
				!wanted(directory) {
				return filepath.SkipDir
			}
			if GoModAt(directory) {
				return filepath.SkipDir
			}
			if name == "vendor" {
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
