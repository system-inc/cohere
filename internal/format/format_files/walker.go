package format_files

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/system-inc/cohere/internal/disk_reads"
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// walker is the per-entry rules of the format walk: which directories it enters, which entries an ignore layer
// removes, and which files it offers. The main walk and the join of program files under testdata (JoinFixtures) both
// walk with it, so there is one copy of the rules.
type walker struct {
	root string

	// scopes is the matcher of each directory entered, by its path relative to root, slash separated.
	scopes map[string]*gitignore.Matcher

	layers []ignoreLayer

	// inRepository places a path relative to root in the repository, as the matchers key it.
	inRepository func(relative string) string

	// ignoreReads is what the matchers ask the disk through, which says how each ignore file was found.
	ignoreReads *disk_reads.Reads

	listing     gitignore.Listing
	enumeration *Enumeration
	handles     func(fileName string) bool

	// program, when not nil, makes this a join walk: a testdata directory is entered when it holds a program file,
	// and a file is offered only when the program holds it. start is the skipped testdata directory the walk began
	// in, which is entered as a nested one is.
	program map[string]struct{}
	start   string

	// programDirectories is every directory that holds a program file at any depth (directoriesHolding).
	programDirectories map[string]struct{}

	// handledFirst passes over a file handles declines before any ignore is asked of it, for a walk that wants the
	// files it offers and none of its counts (SettingsFilesGovernedBy).
	handledFirst bool
}

// walk visits every entry under directory, in the order the listing or the disk gives them.
func (walking *walker) walk(directory string) error {
	if walking.listing != nil {
		return walkListed(directory, walking.listing, walking.visit)
	}
	return filepath.Walk(directory, walking.visit)
}

// visit decides one entry: a directory is entered or pruned, a file is counted, removed or offered.
func (walking *walker) visit(path string, fileInformation os.FileInfo, pathError error) error {
	if pathError != nil {
		return nil
	}
	relative, relativeError := filepath.Rel(walking.root, path)
	if relativeError != nil {
		return nil
	}
	// Every ignore pattern is written with `/`, and the matchers read `/` as the separator. On
	// Windows Rel answers with `\`, which no nested pattern would match: `dist`, `.next/` and
	// `modules/*/data/` covered only the top level, and the walk formatted what they name.
	relative = filepath.ToSlash(relative)
	scope := walking.scopes[parentOf(relative)]
	enumeration := walking.enumeration
	if fileInformation.IsDir() {
		// .git is never formatted and walking it is pure cost on a large repo.
		if fileInformation.Name() == ".git" {
			return filepath.SkipDir
		}
		// A directory with its own .git is somebody else's tree, and the ignore layers do not
		// exclude it: a submodule is tracked by the parent as a gitlink rather than as ignored
		// paths, so nothing in .gitignore or the ignore lists mentions it. Tonight a whole-tree
		// run wrote a line into libraries/structure, and the change was correct and still
		// unrequested. A formatter should not edit a repository nobody asked it to touch.
		if relative != "." && hasOwnRepositoryListed(path, walking.listing) {
			enumeration.NestedRepositories = append(enumeration.NestedRepositories, relative)
			return filepath.SkipDir
		}

		// Go's testdata holds fixtures, whose bytes are what a test reads: a fixture formatted is a fixture
		// changed, and the tests around cohere's printers keep upstream's unformatted inputs there on purpose.
		// Never entered, as discovery never enters it, and counted, so the skip shows (#4wjhppw). The walk names
		// each one it skips, for JoinFixtures to enter the ones a program claims files in. A join walk enters a
		// testdata directory that holds a program file, and prunes one that holds none.
		entersFixtures := false
		if fileInformation.Name() == FixturesLayer {
			switch {
			case walking.program == nil:
				enumeration.IgnoredByLayer[FixturesLayer]++
				enumeration.SkippedFixtures = append(enumeration.SkippedFixtures, path)
				return filepath.SkipDir
			case path != walking.start && !walking.holdsProgramFile(path):
				return filepath.SkipDir
			}
			entersFixtures = true
		}

		// Prune an ignored directory rather than descending and filtering its contents. This is
		// the difference between walking the tree and walking node_modules: measured on the real
		// repository, filtering after the fact walked 317,258 files in 8.7s, of which .gitignore
		// removed 148,279 that had already been stat'd. Pruning never enters them.
		if relative == "." {
			enumeration.Directories = append(enumeration.Directories, path)
			return nil
		}
		if ignored, _ := scope.Ignored(walking.inRepository(relative), true); ignored {
			enumeration.IgnoredByLayer[GitignoreLayer]++
			return filepath.SkipDir
		}
		for _, layer := range walking.layers {
			if layer.covers(walking.root, relative, true) {
				enumeration.IgnoredByLayer[layer.name]++
				return filepath.SkipDir
			}
		}
		// What no ignore layer named and cohere never enters, as cohere's own `.cache` in a repository whose
		// .gitignore leaves it out (#fe4vr5s).
		if NeverEntered[fileInformation.Name()] && !entersFixtures {
			enumeration.IgnoredByLayer[fileInformation.Name()]++
			return filepath.SkipDir
		}
		// A directory named Vendor at any depth holds someone else's code, as cohere-swift reads it
		// (swift_language/Sources/CohereSwift/Project/FileSet.swift, "vendored under Vendor/"), so the Format
		// project at the same root never judges what the Swift run there calls not ours (#fe4vr5s).
		if fileInformation.Name() == VendoredLayer {
			enumeration.IgnoredByLayer[VendoredLayer]++
			return filepath.SkipDir
		}
		// A vendor directory beside a go.mod or go.work is what `go mod vendor` or `go work vendor` copied in
		// byte for byte, third-party code cohere-go never checks, so the walk never formats it either: Loom's
		// run read vendor/golang.org/x/sys/unix/README.md as a file --fix would rewrite (#366nf1f). A vendor
		// directory with no Go module beside it is entered, since a JavaScript project may keep its own code
		// in one.
		if fileInformation.Name() == GoVendoredLayer && holdsGoModuleListed(filepath.Dir(path), walking.listing) {
			enumeration.IgnoredByLayer[GoVendoredLayer]++
			return filepath.SkipDir
		}
		entered, enterError := scope.Enter(walking.inRepository(relative))
		if enterError != nil {
			return enterError
		}
		walking.scopes[relative] = entered
		enumeration.Directories = append(enumeration.Directories, path)
		enumeration.IgnoreFiles = gitignore.AppendLookedFor(enumeration.IgnoreFiles, walking.ignoreReads,
			filepath.Join(path, gitignore.IgnoreFileName))
		return nil
	}

	if walking.handledFirst && !walking.handles(path) {
		return nil
	}
	// A symbolic link is never a directory to filepath.Walk, which does not follow it, so a link to a
	// directory arrives here as a file. Whatever it points at, it is skipped, after the ignore layers
	// have had their say about its name.
	enumeration.Walked++

	if ignored, _ := scope.Ignored(walking.inRepository(relative), false); ignored {
		enumeration.IgnoredByLayer[GitignoreLayer]++
		return nil
	}
	for _, layer := range walking.layers {
		if layer.covers(walking.root, relative, false) {
			enumeration.IgnoredByLayer[layer.name]++
			return nil
		}
	}

	if fileInformation.Mode()&os.ModeSymlink != 0 {
		enumeration.SymbolicLinks++
		return nil
	}

	// A join walk offers only what the program claims.
	if walking.program != nil {
		if _, claimed := walking.program[path]; !claimed {
			return nil
		}
	}

	if source_name.IsAdamic(path) {
		enumeration.Adamic = append(enumeration.Adamic, path)
		return nil
	}

	if !walking.handles(path) {
		enumeration.Unhandled++
		extension := strings.ToLower(filepath.Ext(path))
		if extension == "" {
			extension = "(none)"
		}
		enumeration.DeclinedExtensions[extension]++
		return nil
	}

	enumeration.Files = append(enumeration.Files, path)
	return nil
}

// newWalker reads what a walk of root is decided by, its ignore layers and the matcher of root's repository entered
// into root, and notes the ignore files it read in the walker's enumeration: the walker's rules for root, ready to
// walk it. The walker is returned with its enumeration even when reading fails, which then holds what was read.
func newWalker(root string, handles func(fileName string) bool, listing gitignore.Listing) (*walker, error) {
	return newWalkerGovernedBy(root, root, handles, listing)
}

// newWalkerGovernedBy is newWalker with its ignore layers, the format ignore list and ignorePatterns, read from the
// settings governing governing, a directory at or above root, rather than root's own: git's rules are still root's
// repository's.
func newWalkerGovernedBy(
	root string,
	governing string,
	handles func(fileName string) bool,
	listing gitignore.Listing,
) (*walker, error) {
	enumeration := &Enumeration{
		Root:               root,
		IgnoredByLayer:     map[string]int{},
		DeclinedExtensions: map[string]int{},
	}
	failed := &walker{enumeration: enumeration}
	resolution, resolveError := format_options.Resolve(governing)
	if resolveError != nil {
		return failed, resolveError
	}
	leftover := filepath.Join(root, ".prettierignore")
	if _, statError := os.Lstat(leftover); statError == nil {
		return failed, fmt.Errorf(
			"%s: %w; delete it, since the format block's \"ignore\" in the Nexus tier (%s) and the ignorePatterns of the settings file say what the walk skips",
			leftover,
			format_options.ErrorPrettierConfigRemains,
			settings_file.NexusFileName,
		)
	}

	// The matcher is the repository's, entered into root, as discovery's is (#14skmqy): at a project below its
	// repository's root, the `.gitignore` files between the two and the repository's index decide too, as they do
	// for git check-ignore run there. A root in no repository is its own.
	repository := gitignore.RepositoryOf(root)
	if repository == "" {
		repository = root
	}
	prefix, prefixError := filepath.Rel(repository, root)
	if prefixError != nil {
		return failed, fmt.Errorf("placing %s in its repository at %s: %w", root, repository, prefixError)
	}
	prefix = filepath.ToSlash(prefix)
	if prefix == "." {
		prefix = ""
	}
	// inRepository is a path relative to root, slash separated, as the matcher keys it, relative to the repository.
	inRepository := func(relative string) string {
		if relative == "." || relative == "" {
			return prefix
		}
		if prefix == "" {
			return relative
		}
		return prefix + "/" + relative
	}
	reads := disk_reads.New()
	repositoryMatcher, newGitignoreError := gitignore.NewThrough(reads, repository)
	if newGitignoreError != nil {
		return failed, newGitignoreError
	}
	if listing != nil {
		repositoryMatcher = repositoryMatcher.WithListing(listing)
	}
	matcher, enterError := repositoryMatcher.Enter(prefix)
	if enterError != nil {
		return failed, enterError
	}
	// Every `.gitignore` from the repository's root down to the walk's: the matcher read each one on its way in.
	for directory := filepath.Clean(root); ; directory = filepath.Dir(directory) {
		enumeration.IgnoreFiles = gitignore.AppendLookedFor(enumeration.IgnoreFiles, reads,
			filepath.Join(directory, gitignore.IgnoreFileName))
		if directory == filepath.Clean(repository) || filepath.Dir(directory) == directory {
			break
		}
	}
	marker := filepath.Join(repository, ".git")
	if information, statError := os.Stat(marker); statError == nil {
		if excludePath, _ := gitignore.ExcludeFileOf(marker, information.IsDir()); excludePath != "" {
			enumeration.IgnoreFiles = gitignore.AppendLookedFor(enumeration.IgnoreFiles, reads, excludePath)
		}
	}
	if repositoryMatcher.IndexFile() != "" {
		enumeration.IgnoreFiles = gitignore.AppendLookedFor(enumeration.IgnoreFiles, reads,
			repositoryMatcher.IndexFile())
		if fallback := repositoryMatcher.IndexFallback(); fallback != nil {
			enumeration.IndexFallback = fallback.Error()
		} else {
			enumeration.Index, enumeration.IndexRoot = repositoryMatcher.IndexFile(), repositoryMatcher.Root()
			enumeration.IndexScope = prefix
		}
	}
	enumeration.IgnoredByLayer[GitignoreLayer] = 0
	var layers []ignoreLayer
	if resolution.FormatIgnoreDeclared {
		formatIgnore, compilePatternsError := gitignore.CompilePatterns(resolution.FormatIgnore, FormatIgnoreLayer)
		if compilePatternsError != nil {
			return failed, compilePatternsError
		}
		layers = append(layers, ignoreLayer{name: FormatIgnoreLayer, lines: formatIgnore})
	}
	// The settings governing a directory are never above its repository's root (format_options' resolver stops there),
	// so their ignorePatterns always describe this tree.
	if resolution.Source != "" {
		layers = append(layers, ignorePatternsLayer(resolution))
	}
	// A repository of its own walked for governing's run leaves out what its own Cohere.ts ignores too, beside what
	// governing's leaves out, and what the Cohere.ts of every repository between the two leaves out, as its files'
	// lint does (#r1wsj43): each file is judged by its own repository's settings, and a parent's ignore of a path still
	// wins at every level.
	if filepath.Clean(root) != filepath.Clean(governing) {
		between, betweenError := enclosingIgnorePatternsLayers(root, governing, resolution.Source)
		if betweenError != nil {
			return failed, betweenError
		}
		layers = append(layers, between...)
		own, ownError := format_options.Resolve(root)
		if ownError != nil {
			return failed, ownError
		}
		if own.Source != "" && own.Source != resolution.Source {
			layers = append(layers, ignorePatternsLayer(own))
		}
	}
	for _, layer := range layers {
		enumeration.IgnoredByLayer[layer.name] = 0
	}

	// The matcher for each directory entered, by its path relative to root: an entry is asked about
	// through its directory's matcher, which holds every ignore file from the root down to it.
	return &walker{
		root:         root,
		scopes:       map[string]*gitignore.Matcher{"": matcher},
		layers:       layers,
		inRepository: inRepository,
		ignoreReads:  reads,
		listing:      listing,
		enumeration:  enumeration,
		handles:      handles,
	}, nil
}

// enclosingIgnorePatternsLayers is the ignorePatterns layer of each repository strictly between governing and root,
// outermost first: the settings at each one's root, its own Cohere.ts, one it keeps none of adding nothing.
// governingSource is governing's own settings file, already a layer of the walk. A run cache needs no input for them
// from this walk: the nested pass reaches a repository only through the `.gitmodules` of each one enclosing it, so
// each of those is walked too, and its own walk declares its settings file.
func enclosingIgnorePatternsLayers(root string, governing string, governingSource string) ([]ignoreLayer, error) {
	cleanGoverning := filepath.Clean(governing)
	var layers []ignoreLayer
	for directory := filepath.Dir(filepath.Clean(root)); directory != cleanGoverning; directory =
		filepath.Dir(directory) {
		if parent := filepath.Dir(directory); parent == directory {
			// governing is above root, so the walk up meets it; a root outside it reads no repository between.
			return nil, nil
		}
		if !HasOwnRepository(directory) {
			continue
		}
		resolution, resolveError := format_options.Resolve(directory)
		if resolveError != nil {
			return nil, resolveError
		}
		if resolution.Source != "" && resolution.Source != governingSource {
			layers = append([]ignoreLayer{ignorePatternsLayer(resolution)}, layers...)
		}
	}
	return layers, nil
}

// ignorePatternsLayer is the ignore layer of resolution's ignorePatterns, each read from its settings file's directory.
func ignorePatternsLayer(resolution format_options.Resolution) ignoreLayer {
	entries := make([]settings_file.IgnoreEntry, 0, len(resolution.IgnorePatterns))
	for _, pattern := range resolution.IgnorePatterns {
		entries = append(entries, settings_file.IgnoreEntry{Pattern: pattern})
	}
	return ignoreLayer{
		name: IgnorePatternsLayer,
		scope: settings_file.IgnoreScope{
			File:    resolution.Source,
			From:    filepath.Dir(resolution.Source),
			Entries: entries,
		},
	}
}

// enterParentsOf holds the matcher of each directory between root and directory's parent, as the walk held them on
// its way down, so directory is asked about through the same ignore files. A directory already entered is kept.
func (walking *walker) enterParentsOf(directory string) error {
	relative, relativeError := filepath.Rel(walking.root, directory)
	if relativeError != nil {
		return fmt.Errorf("placing %s under %s: %w", directory, walking.root, relativeError)
	}
	parent := parentOf(filepath.ToSlash(relative))
	if parent == "" {
		return nil
	}
	current := ""
	for _, name := range strings.Split(parent, "/") {
		entered := name
		if current != "" {
			entered = current + "/" + name
		}
		if _, held := walking.scopes[entered]; !held {
			scope, enterError := walking.scopes[current].Enter(walking.inRepository(entered))
			if enterError != nil {
				return enterError
			}
			walking.scopes[entered] = scope
		}
		current = entered
	}
	return nil
}

// holdsProgramFile reports whether the program holds a file at or below directory.
func (walking *walker) holdsProgramFile(directory string) bool {
	_, holds := walking.programDirectories[filepath.Clean(directory)]
	return holds
}
