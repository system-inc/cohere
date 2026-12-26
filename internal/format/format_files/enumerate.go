// Package format_files decides which files a tree offers the formatter: the walk, its ignore layers
// (git's ignore files, the format ignore list, the project's ignorePatterns), and an account of every file it did
// not offer.
package format_files

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// Enumeration is what a walk found, and why each file did not survive it.
//
// The counts exist because the failure this type is built to prevent is a file being silently
// absent rather than visibly declined. A formatter that never saw a .json in a TypeScript project
// and a formatter that examined it and found it correct produce identical output otherwise, and the
// coverage line cannot tell them apart unless the enumeration says so.
//
// So every number here is a subtraction someone can check: Walked minus the ignore counts minus
// Unhandled minus SymbolicLinks should equal len(Files) plus len(Adamic), and DeclinedExtensions names
// what the formatter refused rather than leaving it to be inferred from a smaller total.
type Enumeration struct {
	// Root is the directory that was walked. A count means nothing without the root it was taken
	// against, which is how a corpus silently measures half a tree.
	Root string

	// Walked is every file seen before any filter.
	Walked int

	// IgnoredByLayer is how many files each ignore layer removed, in the order they were applied.
	IgnoredByLayer map[string]int

	// Unhandled is how many surviving files the formatter does not format.
	Unhandled int

	// SymbolicLinks is how many surviving entries were symbolic links, which the walk never follows or
	// reads, as Prettier 3 skips them when it expands a directory and as git stores a link rather than
	// its target. A link to a directory looked like a file named for it: pnpm's node_modules/zone.js was
	// offered to the formatter as a .js file and the run failed reading a directory.
	SymbolicLinks int

	// NestedRepositories are directories the walk refused to descend into because they are their
	// own git repository. Named rather than counted, because "we skipped a repo" is a fact someone
	// may want to argue with and a number is not.
	NestedRepositories []string

	// DeclinedExtensions is the distinct extensions the formatter refused, with counts. Named rather
	// than summed, because "we skipped 57 files" is not actionable and ".json 57" is.
	DeclinedExtensions map[string]int

	// Directories is every directory the walk entered, the root included, absolute paths: each was
	// read rather than pruned or skipped as a nested repository. A file added, removed or renamed in
	// one, or a `.git` or a config file appearing there, changes that directory's modification time,
	// which is how a cache replaying the walk knows the tree it walked is no longer the tree on disk.
	Directories []string

	// IgnoreFiles is every git ignore file the walk read or looked for, each as the walk found it:
	// the `.gitignore` of the root and of each directory it entered, and when the root holds a `.git`, the
	// repository's info/exclude (a worktree's is the one its common directory shares, gitignore.ExcludeFileOf)
	// and its index, since a path the index tracks is never ignored. An edit to one changes what the walk
	// skips without moving any directory's modification time, so a cache replaying the walk reads them too. A
	// pruned directory's file is not read, and not listed.
	IgnoreFiles []gitignore.LookedFor

	// Index is the repository's index among IgnoreFiles, when the walk read it whole, IndexRoot the repository's
	// root, absolute, and IndexScope the walk's root relative to it, slash separated, "" when the two are one: a run
	// cache keys the index on gitignore.TrackedIgnoredDigest over that scope rather than on its bytes, which git
	// rewrites on a `git status` (#m1daxxk). All are "" when the walk read no index whole, and the index is then keyed
	// on its bytes.
	Index      string
	IndexRoot  string
	IndexScope string

	// IndexFallback is why the walk read no tracked path from its repository's index, empty when it read them or
	// the root is in no repository (gitignore.Matcher.IndexFallback). A walk that fell back decides by the ignore
	// files alone, so a file git tracks under a pattern that matches it is counted ignored, and a run says so rather
	// than leave that silent (#14skmqy).
	IndexFallback string

	// Files is what survived, absolute paths.
	Files []string

	// Adamic is the Adamic `.a` files that survived the ignore layers, absolute paths, held back from
	// Files (#6mhafvb). `.a` is also the static library's extension, so the walk cannot tell Adamic
	// source from a libfoo.a: only a program whose tsconfig lists ".a" in its sourceExtensions can. A run
	// offers one to the formatter once the program holds it, and never before the graph is built.
	Adamic []string

	// SkippedFixtures is every testdata directory the walk did not enter, absolute paths: the same directories
	// IgnoredByLayer[FixturesLayer] counts. A program can claim files in one, which JoinFixtures admits.
	SkippedFixtures []string
}

// The names the walk's layers are counted under. GitignoreLayer counts every git ignore source together:
// the `.gitignore` files from the root down and info/exclude.
const (
	GitignoreLayer      = ".gitignore"
	FormatIgnoreLayer   = "format.ignore"
	IgnorePatternsLayer = "ignorePatterns"
	FixturesLayer       = "testdata"
	VendoredLayer       = "Vendor"
	GoVendoredLayer     = "vendor"
)

// NeverEntered are the directory names no walk of cohere's enters, whatever any ignore file says: discovery's and the
// format walk's alike. A repository that doesn't gitignore `.cache` still never has cohere's own scratch judged, which
// a Swift run writes there, so a gate can read 0 after one (#fe4vr5s). A walk that enters one counts it under its name.
var NeverEntered = map[string]bool{
	"node_modules": true,
	".build":       true,
	".cache":       true,
	".git":         true,
	FixturesLayer:  true,
}

// Enumerate walks a project root and returns the files handles accepts.
//
// The walk is a function of the ignore layers and a file-type predicate, not of any formatter, so a
// formatter enumerates without building anything it would never run.
//
// The layers, in order: git's ignore rules, read as git reads them (every `.gitignore` from the root down,
// each scoped to its directory, and info/exclude; see internal/gitignore); the format ignore list, the `ignore`
// key of the format block in the Nexus tier, read with the same syntax; and the `ignorePatterns` of the
// Cohere.ts governing root, the one list lint and the format walk share, read as lint reads it. Each is
// counted separately so a misconfigured layer shows as a suspicious zero rather than as a slightly smaller total. That
// is the difference between a corpus that measures the tree and one that measures a smaller subject while
// looking complete.
//
// Every resolution carries a format ignore list: our tiers' from the Nexus tier, an outsider's from its own
// block or else the standard one, and zero config's from cohere:typescript (#bfxz13m). A `.prettierignore` in
// root is refused, since cohere no longer reads it and the walk would skip less than the project believes.
func Enumerate(root string, handles func(fileName string) bool) (Enumeration, error) {
	return EnumerateListed(root, handles, nil)
}

// EnumerateListed is Enumerate reading directories from listing, listings already read, where it holds them,
// rather than from the disk: each listed directory's entries, their types, and whether it holds a `.git` or a
// `.gitignore`. A directory it does not hold is read from the disk, and a nil listing reads everything there,
// so the Enumeration is the one Enumerate makes from the same tree.
//
// A bare run's format walk ahead passes discovery's listings (#g3046x5). Walking the disk, it lstat'd every
// entry and twice more per directory, and each of those syscalls handed it back to a run queue full of the
// program's loaders, so it finished about 370ms into a cold run of a large project and the early format pass began
// there. Read from the listings it finishes in tens of milliseconds.
func EnumerateListed(root string, handles func(fileName string) bool, listing gitignore.Listing) (Enumeration, error) {
	treeWalker, newWalkerError := newWalker(root, handles, listing)
	if newWalkerError != nil {
		return *treeWalker.enumeration, newWalkerError
	}
	if walkError := treeWalker.walk(root); walkError != nil {
		return *treeWalker.enumeration, fmt.Errorf("walking %s: %w", root, walkError)
	}
	return *treeWalker.enumeration, nil
}

// EnumerateGovernedBy walks root, a repository of its own below governing, for governing's run: by git's rules for
// root's repository, as git reads them inside it, by the ignore layers of the settings governing governing, the format
// ignore list and its ignorePatterns, judged at each file's own path, by the ignorePatterns of every repository between
// the two, and by those of root's own Cohere.ts. A run at a project's root formats its submodules this way (#s1jv8bs):
// the root's ignorePatterns, and those of every repository enclosing a submodule, reach inside it, since a parent's
// ignore wins, and the submodule's own Cohere.ts, which governs its files, sets their format options and leaves out
// what it names (#r1wsj43).
func EnumerateGovernedBy(root string, governing string, handles func(fileName string) bool) (Enumeration, error) {
	treeWalker, newWalkerError := newWalkerGovernedBy(root, governing, handles, nil)
	if newWalkerError != nil {
		return *treeWalker.enumeration, newWalkerError
	}
	if walkError := treeWalker.walk(root); walkError != nil {
		return *treeWalker.enumeration, fmt.Errorf("walking %s: %w", root, walkError)
	}
	return *treeWalker.enumeration, nil
}

// SettingsFilesGovernedBy is the walk EnumerateGovernedBy makes of root for governing's run, offering only settings
// files, under either of settings_file.FileNames: the same directories entered and pruned, and the same ignores asked
// of each file, reading each directory from listing where it holds one. A file of any other name is passed over before
// any ignore is asked of it, so the walk costs what its directories cost (#r1wsj43). Its Files, Directories,
// IgnoreFiles and index are what EnumerateGovernedBy's would be, for a run cache to declare; its counts say nothing
// of the files passed over.
func SettingsFilesGovernedBy(root string, governing string, listing gitignore.Listing) (Enumeration, error) {
	treeWalker, newWalkerError := newWalkerGovernedBy(root, governing, isSettingsFile, listing)
	if newWalkerError != nil {
		return *treeWalker.enumeration, newWalkerError
	}
	treeWalker.handledFirst = true
	if walkError := treeWalker.walk(root); walkError != nil {
		return *treeWalker.enumeration, fmt.Errorf("walking %s: %w", root, walkError)
	}
	return *treeWalker.enumeration, nil
}

// isSettingsFile reports whether fileName is named as a settings file is.
func isSettingsFile(fileName string) bool {
	return settings_file.IsFileName(filepath.Base(fileName))
}

// JoinFixtures admits the files of the program that sit under a testdata directory the walk skipped, and returns
// them (Adamic `.a` files among them, which join enumeration.Adamic).
//
// The walk never enters testdata, since a Go fixture's bytes are what a test reads. A TypeScript program can claim
// files there as source, and those are type-checked and linted, so they are formatted too: a file a project's
// program compiles is in format scope wherever it sits. Each skipped directory that holds a program file is walked
// with the main walk's own rules (walker.visit): git's ignore rules, the format ignore list, ignorePatterns, the
// directories cohere never enters, vendored code, nested repositories and symbolic links all apply, and a testdata
// directory inside is entered the same way, when it holds a program file. Of what survives, only the program's files
// that handles accepts are admitted, so a fixture the program does not claim is never judged.
//
// The entered directories and their ignore files join enumeration's, for a run cache to declare, and the admitted
// files join its Files or its Adamic. The counts (Walked, the ignore layers, Unhandled) are the main walk's alone:
// the join walk counts into a scratch enumeration, so the arithmetic Enumeration promises still holds. listing is
// read as the main walk's is.
//
// Mutates: enumeration the directories, ignore files and files the join admits are added to it
//
// The join builds its own walker for the root, as the walk did, and enters each skipped directory's parents from the
// root down, rather than resuming the walk's: an Enumeration that held the walker and its matchers would no longer
// be plain data, which callers copy and compare. The cost is reading the ignore files once more, paid only by a run
// whose program claims a file under testdata.
func JoinFixtures(
	enumeration *Enumeration,
	program map[string]struct{},
	handles func(fileName string) bool,
	listing gitignore.Listing,
) ([]string, error) {
	var admitted []string
	var joining *walker
	programDirectories := directoriesHolding(program)
	for _, fixtures := range enumeration.SkippedFixtures {
		if _, holdsProgramFile := programDirectories[filepath.Clean(fixtures)]; !holdsProgramFile {
			continue
		}
		if joining == nil {
			var newWalkerError error
			joining, newWalkerError = newWalker(enumeration.Root, handles, listing)
			if newWalkerError != nil {
				return admitted, newWalkerError
			}
			joining.program, joining.programDirectories = program, programDirectories
		}
		scratch := &Enumeration{
			Root:               enumeration.Root,
			IgnoredByLayer:     map[string]int{},
			DeclinedExtensions: map[string]int{},
		}
		joining.enumeration, joining.start = scratch, fixtures
		if enterError := joining.enterParentsOf(fixtures); enterError != nil {
			return admitted, enterError
		}
		if walkError := joining.walk(fixtures); walkError != nil {
			return admitted, fmt.Errorf("walking %s for the program's files: %w", fixtures, walkError)
		}
		enumeration.Directories = append(enumeration.Directories, scratch.Directories...)
		enumeration.IgnoreFiles = append(enumeration.IgnoreFiles, scratch.IgnoreFiles...)
		enumeration.Files = append(enumeration.Files, scratch.Files...)
		enumeration.Adamic = append(enumeration.Adamic, scratch.Adamic...)
		admitted = append(admitted, scratch.Files...)
		admitted = append(admitted, scratch.Adamic...)
	}
	return admitted, nil
}

// directoriesHolding is every directory that holds a program file at any depth, cleaned: the ancestors of each file.
// Asked once per join, so a directory's answer is a lookup rather than a scan of the program.
func directoriesHolding(program map[string]struct{}) map[string]struct{} {
	directories := map[string]struct{}{}
	for fileName := range program {
		for directory := filepath.Dir(fileName); ; directory = filepath.Dir(directory) {
			if _, seen := directories[directory]; seen {
				break
			}
			directories[directory] = struct{}{}
			if filepath.Dir(directory) == directory {
				break
			}
		}
	}
	return directories
}

// walkListed is filepath.Walk reading each directory from listing where it holds one, and from the disk
// otherwise. It is Walk's own order of calls: a directory is read
// before walkFn is told of it, with the read's error, and its entries go by name, as os.ReadDir sorts a
// listing. A listed entry's FileInfo is its listing's, the type an lstat gives (so a symbolic link is never a
// directory) and nothing else, where Walk lstats each entry; the walk's callback reads only the name and type.
func walkListed(root string, listing gitignore.Listing, walkVisit filepath.WalkFunc) error {
	information, walkError := os.Lstat(root)
	if walkError != nil {
		walkError = walkVisit(root, nil, walkError)
	} else {
		walkError = walkListedFrom(root, information, listing, walkVisit)
	}
	if walkError == filepath.SkipDir || walkError == filepath.SkipAll {
		return nil
	}
	return walkError
}

func walkListedFrom(
	path string,
	information os.FileInfo,
	listing gitignore.Listing,
	walkVisit filepath.WalkFunc,
) error {
	if !information.IsDir() {
		return walkVisit(path, information, nil)
	}
	var entries []os.FileInfo
	var readError error
	if listed, ok := listedEntries(path, listing); ok {
		entries = listed
	} else {
		entries, readError = lstatEntries(path)
	}
	if walkError := walkVisit(path, information, readError); readError != nil || walkError != nil {
		return walkError
	}
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		if walkListedFromError := walkListedFrom(
			filepath.Join(path, entry.Name()),
			entry,
			listing,
			walkVisit,
		); walkListedFromError != nil {
			if !entry.IsDir() || walkListedFromError != filepath.SkipDir {
				return walkListedFromError
			}
		}
	}
	return nil
}

// listedEntries is a listed directory's entries as FileInfo, by name, and whether listing holds it. A listing
// from os.ReadDir, discovery's, is already sorted, which is checked rather than assumed: Walk's order is part of
// the Enumeration (Files, Directories and IgnoreFiles keep it), so one that is not sorted is sorted here.
func listedEntries(directory string, listing gitignore.Listing) ([]os.FileInfo, bool) {
	if listing == nil {
		return nil, false
	}
	entries, listed := listing(directory)
	if !listed {
		return nil, false
	}
	information := make([]os.FileInfo, len(entries))
	for index, entry := range entries {
		information[index] = listedInformation{entry}
	}
	byName := func(left, right int) bool { return information[left].Name() < information[right].Name() }
	if !sort.SliceIsSorted(information, byName) {
		sort.Slice(information, byName)
	}
	return information, true
}

// lstatEntries is what filepath.Walk reads of a directory it holds no listing for: the names, sorted, each
// lstat'd. An entry gone between the two is nil, and skipped, where Walk tells its callback of the error, which
// this walk's callback ignores.
func lstatEntries(directory string) ([]os.FileInfo, error) {
	opened, openError := os.Open(directory)
	if openError != nil {
		return nil, openError
	}
	names, readdirnamesError := opened.Readdirnames(-1)
	// Ignored: the directory was opened only to read its names, and a failed close loses nothing already read.
	opened.Close()
	if readdirnamesError != nil {
		return nil, readdirnamesError
	}
	sort.Strings(names)
	information := make([]os.FileInfo, len(names))
	for index, name := range names {
		// Ignored: an entry gone since the listing is left nil, and skipped, as the doc comment above says.
		information[index], _ = os.Lstat(filepath.Join(directory, name))
	}
	return information, nil
}

// hasOwnRepositoryListed is HasOwnRepository, answered false from a listing of directory that shows no `.git`,
// as the stat would then fail. A `.git` the listing names, or a directory it does not hold, is asked of the disk.
func hasOwnRepositoryListed(directory string, listing gitignore.Listing) bool {
	if listing != nil {
		if entries, listed := listing(directory); listed {
			present := false
			for _, entry := range entries {
				if entry.Name() == ".git" {
					present = true
					break
				}
			}
			if !present {
				return false
			}
		}
	}
	return HasOwnRepository(directory)
}

// holdsGoModuleListed reports whether directory holds a go.mod or a go.work, which makes a vendor directory beside
// them the Go tool's copy of its dependencies. A listing of directory that names neither answers false, as the stat
// would then fail; one that names either, or a directory the listing does not hold, is asked of the disk.
func holdsGoModuleListed(directory string, listing gitignore.Listing) bool {
	if listing != nil {
		if entries, listed := listing(directory); listed {
			present := false
			for _, entry := range entries {
				if entry.Name() == "go.mod" || entry.Name() == "go.work" {
					present = true
					break
				}
			}
			if !present {
				return false
			}
		}
	}
	for _, name := range []string{"go.mod", "go.work"} {
		if information, statError := os.Stat(filepath.Join(directory, name)); statError == nil && !information.IsDir() {
			return true
		}
	}
	return false
}

// NestedRepositoriesBelow finds every repository of its own below root, the outermost of each, relative
// to root: what a corpus harness measures beside root, each as its own corpus.
//
// It checks a directory for a repository before pruning it, as Enumerate does, and prunes only by git's
// ignore rules, read as Enumerate reads them. The project's own lists (the format ignore list, ignorePatterns) are not
// read: they say what root formats, and a repository under a path root never formats is still a body of code a printer
// can be measured on. Reading them would let a `projects/**` hide whole repositories from the differential
// (#k6vebep).
func NestedRepositoriesBelow(root string) ([]string, error) {
	matcher, newGitignoreError := gitignore.New(root)
	if newGitignoreError != nil {
		return nil, newGitignoreError
	}
	scopes := map[string]*gitignore.Matcher{"": matcher}
	var nested []string
	walkError := filepath.WalkDir(root, func(path string, entry os.DirEntry, pathError error) error {
		if pathError != nil || !entry.IsDir() {
			return nil
		}
		relative, relativeError := filepath.Rel(root, path)
		if relativeError != nil || relative == "." {
			return nil
		}
		if entry.Name() == ".git" {
			return filepath.SkipDir
		}
		if HasOwnRepository(path) {
			nested = append(nested, relative)
			return filepath.SkipDir
		}
		relative = filepath.ToSlash(relative)
		scope := scopes[parentOf(relative)]
		if ignored, _ := scope.Ignored(relative, true); ignored {
			return filepath.SkipDir
		}
		entered, enterError := scope.Enter(relative)
		if enterError != nil {
			return enterError
		}
		scopes[relative] = entered
		return nil
	})
	if walkError != nil {
		return nil, fmt.Errorf("walking %s for nested repositories: %w", root, walkError)
	}
	return nested, nil
}

// HasOwnRepository reports whether a directory is the root of a git repository of its own: it holds a
// `.git`, a directory for a clone or a file for a submodule's gitlink.
//
// This is the boundary both writing phases share. The format walk refuses to descend past it, and the
// fix phase refuses to write past it on a whole-tree run, so neither edits a repository nobody asked
// it to touch.
func HasOwnRepository(directory string) bool {
	_, statError := os.Stat(filepath.Join(directory, ".git"))
	return statError == nil
}

// NestedRepositoryContaining returns the outermost repository of its own that holds fileName below
// root, relative to root, or "" when the file belongs to root's repository or lies outside root.
//
// The outermost rather than the nearest, because that is the directory the format walk skips: a file
// in libraries/structure/libraries/nexus is reported under libraries/structure, the repository a run
// in the parent would have had to name.
func NestedRepositoryContaining(root string, fileName string) string {
	cleanRoot := filepath.Clean(root)
	nested := ""
	for directory := filepath.Dir(filepath.Clean(fileName)); ; directory = filepath.Dir(directory) {
		relative, relativePathError := filepath.Rel(cleanRoot, directory)
		if relativePathError != nil ||
			relative == "." ||
			relative == ".." ||
			strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return nested
		}
		if HasOwnRepository(directory) {
			nested = relative
		}
		if parent := filepath.Dir(directory); parent == directory {
			return nested
		}
	}
}

// parentOf is a slash path's directory, "" for an entry of the root, as the matchers key directories.
func parentOf(relative string) string {
	parent := path.Dir(relative)
	if parent == "." {
		return ""
	}
	return parent
}
