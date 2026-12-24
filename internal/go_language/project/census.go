package project

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"

	"github.com/system-inc/cohere/internal/disk_reads"
	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/go_language/go_directories"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// IgnoredByGit is the reason a file git ignores is not ours.
const IgnoredByGit = "ignored by git"

// ExcludedByIgnorePatterns is the reason a file the governing settings file's `ignorePatterns` match is not ours, as
// the TypeScript run counts the files it leaves out, "excluded by ignorePatterns"; IgnoredReason puts the entry's kind
// after it. A fix, a format and a finding all start from what is ours, so a file the project declares not its own is
// written by none of them (#en9z6vh).
const ExcludedByIgnorePatterns = "excluded by ignorePatterns"

// IgnoredReason is the reason a file entry leaves out is not ours: ExcludedByIgnorePatterns with the entry's kind after
// it, `excluded by ignorePatterns, ThirdParty`, so the account counts the files by kind, or alone for an entry that
// names none.
func IgnoredReason(kind settings_file.IgnoreKind) string {
	if kind == "" {
		return ExcludedByIgnorePatterns
	}
	return ExcludedByIgnorePatterns + ", " + string(kind)
}

// IgnoredKindOf is the kind a reason IgnoredReason wrote names, "" for an entry that named none, and whether reason is
// one IgnoredReason wrote.
func IgnoredKindOf(reason string) (string, bool) {
	if reason == ExcludedByIgnorePatterns {
		return "", true
	}
	kind, found := strings.CutPrefix(reason, ExcludedByIgnorePatterns+", ")
	return kind, found
}

// IgnoredReasons are every reason IgnoredReason writes, one for each kind an entry may name and one for an entry
// that names none, so a reader of the project record can expect each by name.
func IgnoredReasons() []string {
	reasons := []string{IgnoredReason("")}
	for _, kind := range settings_file.IgnoreKinds {
		reasons = append(reasons, IgnoredReason(kind))
	}
	return reasons
}

// InRepositoryOfItsOwn is the reason a file below a directory that is a repository of its own, a submodule's
// checkout or a vendored clone with no go.mod, is not ours: go reads it, and no ignore file of ours governs it.
const InRepositoryOfItsOwn = "in a repository of its own"

// Census is every `.go` file a workspace's modules hold, as absolute paths in order, and which are ours.
type Census struct {
	// Root is the workspace's root, which every file is under.
	Root string

	// Modules are the workspace's modules, each with its path, read from its go.mod where the workspace left it
	// unnamed, so a file's import path can be told from its directory.
	Modules []Module

	// Files are every file go would see in an owned module's packages.
	Files []string

	// Ours are the Files nothing excludes.
	Ours []string

	// Excluded are the Files that are not ours, each with its reason.
	Excluded []Exclusion

	// Assembly are the `.s` files beside them, judged by the same ignore rules and kept apart, since gofmt, the parser
	// and the type checker read a Go file and never one of these.
	Assembly BesideCensus

	// Foreign are the C files, headers and other languages' sources beside them (go_directories.ReadsForeign), judged
	// by the same ignore rules. Go reads their build lines alone, so they are no part of what is checked.
	Foreign BesideCensus
}

// OursWithAssembly are the Go files and the assembly that are ours, in order.
func (census Census) OursWithAssembly() []string {
	if len(census.Assembly.Ours) == 0 {
		return census.Ours
	}
	return slices.Sorted(slices.Values(slices.Concat(census.Ours, census.Assembly.Ours)))
}

// GoFilesBeside is, by directory, the Go files beside each assembly file that is ours, in order.
func (census Census) GoFilesBeside() map[string][]string {
	beside := map[string][]string{}
	for _, file := range census.OursWithAssembly() {
		if isAssembly(file) {
			beside[filepath.Dir(file)] = nil
		}
	}
	if len(beside) == 0 {
		return nil
	}
	for _, file := range census.Files {
		directory := filepath.Dir(file)
		if _, holdsAssembly := beside[directory]; holdsAssembly && !isAssembly(file) {
			beside[directory] = append(beside[directory], file)
		}
	}
	return beside
}

// Exclusion is a file left out of what is ours, and why.
type Exclusion struct {
	File   string
	Reason string

	// Source is the rule that decided, so a reader can find what left the file out: for git, `path:line` with the
	// path relative to the workspace's root, such as `.gitignore:1`; for ignorePatterns, the settings file that wrote
	// the entry, a base it extends included, then the pattern quoted, such as `Cohere.ts "vendored/**"`.
	Source string
}

// TakeCensus lists every `.go` file the workspace's modules hold, the way ./... sees packages: under each
// owned module's directory, never entering testdata, a directory whose name starts with `.` or `_`, one
// below a `vendor` directory, one the module's go.mod names in an `ignore` directive, or a directory with a
// go.mod of its own (an owned one is walked as itself, and an unowned one is another project), and never
// counting a file whose name starts with `.` or `_`, which go does not read either. A file below a directory
// that is a repository of its own with no go.mod, a submodule's checkout or a vendored clone, is one go reads,
// so it is counted and excluded as in a repository of its own (#hd5bsqh). A file git ignores is excluded, by
// the ignore files of the repository holding its real path, as git judges it, never through a link, and a file
// that repository's index tracks never is, as git never ignores a tracked file; a file in no repository is
// ignored by nothing. A file ignores' entries match, the governing settings file's `ignorePatterns`, is excluded
// as the TypeScript run excludes it, by settings_file.IgnoreScope, the question the format walk asks too
// (#en9z6vh).
// Generated files are counted as ours here: the format and lint phases decide about those. Each `.s` file beside them
// is judged alike, into Assembly, and each file of another language, into Foreign.
//
// It asks the disk through what the workspace was read through (ReadWorkspaceThrough), so a run that may be replayed
// names each directory the walk listed, at its real path, and each ignore file, exclude file, index and `.git` of every
// repository a module lies in.
func TakeCensus(workspace Workspace, ignores settings_file.IgnoreScope) (Census, error) {
	reads := workspace.reads
	census := Census{Root: workspace.Root}
	for _, module := range workspace.Modules {
		if module.Path == "" {
			goModPath := filepath.Join(workspace.Root, filepath.FromSlash(module.Directory), "go.mod")
			goMod, goModError := reads.ReadFile(goModPath)
			if goModError != nil {
				return Census{}, fmt.Errorf("reading the module at %s: %w", module.Directory, goModError)
			}
			module.Path = modfile.ModulePath(goMod)
		}
		census.Modules = append(census.Modules, module)
	}
	// An exclusion's source is named from the root's real path, as every ignore file is found at its own.
	resolvedRoot, rootError := reads.EvalSymlinks(workspace.Root)
	if rootError != nil {
		return Census{}, fmt.Errorf("resolving the root %s: %w", workspace.Root, rootError)
	}
	// The matchers of each repository a module's real directory lies in, by that repository's root.
	repositories := map[string]*repositoryScopes{}

	for _, module := range workspace.Modules {
		moduleDirectory := filepath.Join(workspace.Root, filepath.FromSlash(module.Directory))
		directives, directivesError := readIgnoreDirectives(reads, moduleDirectory)
		if directivesError != nil {
			return Census{}, directivesError
		}
		// A walk never follows a symbolic link, its starting path included, so a module a go.work uses through one is
		// walked at its real directory, and each file named through the link, as go names it (#hd5bsqh). Go follows a
		// link at a use and nowhere below it, so neither does the walk.
		walked, resolveError := reads.EvalSymlinks(moduleDirectory)
		if resolveError != nil {
			return Census{}, fmt.Errorf("resolving the module at %s: %w", module.Directory, resolveError)
		}
		repositoryRoot := gitignore.RepositoryThrough(reads, walked)
		if repositoryRoot != "" {
			nameIndex(reads, repositoryRoot, walked)
		}
		scopes := repositories[repositoryRoot]
		if repositoryRoot != "" && scopes == nil {
			rootMatcher, matcherError := gitignore.NewThrough(reads, repositoryRoot)
			if matcherError != nil {
				return Census{}, fmt.Errorf("reading %s's ignore files: %w", repositoryRoot, matcherError)
			}
			scopes = &repositoryScopes{root: rootMatcher, entered: map[string]*gitignore.Matcher{}}
			repositories[repositoryRoot] = scopes
		}
		// The directories below the module that are repositories of their own, whose files are excluded unjudged:
		// the ignore files of ours never govern them.
		var ownRepositories []string
		inOwnRepository := func(walkedPath string) bool {
			return slices.ContainsFunc(ownRepositories, func(repository string) bool {
				return strings.HasPrefix(walkedPath, repository+string(filepath.Separator))
			})
		}
		walkError := reads.WalkDirectory(walked, func(walkedPath string, entry fs.DirEntry, pathError error) error {
			if pathError != nil {
				return pathError
			}
			visited := moduleDirectory + strings.TrimPrefix(walkedPath, walked)
			if entry.IsDir() {
				if walkedPath != walked {
					moduleRelative, relativeError := filepath.Rel(walked, walkedPath)
					if relativeError != nil {
						return relativeError
					}
					switch go_directories.RoleOf(filepath.ToSlash(moduleRelative), directives, func(name string) bool {
						_, statError := reads.Lstat(filepath.Join(walkedPath, name))
						return statError == nil
					}) {
					case go_directories.NotPartOfModule:
						return filepath.SkipDir
					case go_directories.RepositoryOfItsOwn:
						ownRepositories = append(ownRepositories, walkedPath)
						return nil
					}
				}
				if scopes == nil || inOwnRepository(walkedPath) {
					return nil
				}
				return enterScope(scopes.root, scopes.entered, repositoryRoot, walkedPath)
			}
			files, ours, excluded := &census.Files, &census.Ours, &census.Excluded
			switch {
			case go_directories.ReadsAssembly(entry.Name()):
				files, ours, excluded = &census.Assembly.Files, &census.Assembly.Ours, &census.Assembly.Excluded
			case go_directories.ReadsForeign(entry.Name()):
				files, ours, excluded = &census.Foreign.Files, &census.Foreign.Ours, &census.Foreign.Excluded
			case !go_directories.ReadsSource(entry.Name()):
				return nil
			}
			*files = append(*files, visited)
			if inOwnRepository(walkedPath) {
				*excluded = append(*excluded, Exclusion{File: visited, Reason: InRepositoryOfItsOwn})
				return nil
			}
			if scopes != nil {
				relative, relativeError := repositoryRelative(repositoryRoot, walkedPath)
				if relativeError != nil {
					return relativeError
				}
				scope, entered := scopes.entered[parentOf(relative)]
				if !entered {
					// Invariant: WalkDir visits a directory before its files, and every visit enters it.
					panic(fmt.Sprintf("project: %s was reached before its directory was entered", visited))
				}
				if ignored, source := scope.Ignored(relative, false); ignored {
					decided, sourceError := sourceFromRoot(resolvedRoot, repositoryRoot, source)
					if sourceError != nil {
						return sourceError
					}
					*excluded = append(*excluded, Exclusion{File: visited, Reason: IgnoredByGit, Source: decided})
					return nil
				}
			}
			if entry, ignored := ignores.Matching(visited, false); ignored {
				*excluded = append(*excluded, Exclusion{File: visited, Reason: IgnoredReason(entry.Kind),
					Source: ignoreSource(workspace.Root, cmp.Or(entry.File, ignores.File), entry.Pattern)})
				return nil
			}
			*ours = append(*ours, visited)
			return nil
		})
		if walkError != nil {
			return Census{}, fmt.Errorf("walking the module at %s: %w", moduleDirectory, walkError)
		}
	}
	slices.Sort(census.Files)
	slices.Sort(census.Ours)
	byFile := func(left Exclusion, right Exclusion) int { return cmp.Compare(left.File, right.File) }
	slices.SortFunc(census.Excluded, byFile)
	for _, beside := range []*BesideCensus{&census.Assembly, &census.Foreign} {
		*beside = beside.inPackagesOf(census.Files)
		slices.Sort(beside.Files)
		slices.Sort(beside.Ours)
		slices.SortFunc(beside.Excluded, byFile)
	}
	return census, nil
}

// ignoreSource is the entry that left a file out, as an Exclusion's Source names it: the settings file that wrote it,
// relative to root where it lies below root, absolute where it lies above, the governing file of a module nested in a
// larger project or a base it extends, and by its name where it is a set cohere carries, then the pattern quoted, as
// `Cohere.ts "vendored/**"`.
func ignoreSource(root string, settingsFile string, pattern string) string {
	shown := settingsFile
	if relative, relativeError := filepath.Rel(root, settingsFile); !settings_file.IsSet(settingsFile) &&
		relativeError == nil && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		shown = filepath.ToSlash(relative)
	}
	return fmt.Sprintf("%s %q", shown, pattern)
}

// repositoryScopes are one repository's matchers: its root's own, and for each directory the walk entered, by its
// path relative to the root, the one holding every ignore file from the root down to it, so a file is asked about
// through its directory's.
type repositoryScopes struct {
	root    *gitignore.Matcher
	entered map[string]*gitignore.Matcher
}

// ReadIgnoreDirectives is the paths a module's go.mod names in `ignore` directives, read leniently as go
// reads a go.mod's other directives for the module's path. A module directory with no go.mod ignores
// nothing.
func ReadIgnoreDirectives(moduleDirectory string) ([]string, error) {
	return readIgnoreDirectives(nil, moduleDirectory)
}

// readIgnoreDirectives is ReadIgnoreDirectives, asking the disk through reads.
func readIgnoreDirectives(reads *disk_reads.Reads, moduleDirectory string) ([]string, error) {
	lines, linesError := readIgnoreLines(reads, moduleDirectory)
	if lines == nil || linesError != nil {
		return nil, linesError
	}
	directives := make([]string, 0, len(lines))
	for _, line := range lines {
		directives = append(directives, line.Path)
	}
	return directives, nil
}

// IgnoreLine is one path a go.mod's `ignore` directive names, and the line it's written on, counted from 1.
type IgnoreLine struct {
	Path string
	Line int
}

// ReadIgnoreLines is ReadIgnoreDirectives with the line each path is written on.
func ReadIgnoreLines(moduleDirectory string) ([]IgnoreLine, error) {
	return readIgnoreLines(nil, moduleDirectory)
}

// readIgnoreLines is ReadIgnoreLines, asking the disk through reads.
func readIgnoreLines(reads *disk_reads.Reads, moduleDirectory string) ([]IgnoreLine, error) {
	goModPath := filepath.Join(moduleDirectory, "go.mod")
	contents, readError := reads.ReadFile(goModPath)
	if errors.Is(readError, fs.ErrNotExist) {
		return nil, nil
	}
	if readError != nil {
		return nil, fmt.Errorf("reading %s: %w", goModPath, readError)
	}
	goMod, parseError := modfile.ParseLax(goModPath, contents, nil)
	if parseError != nil {
		return nil, fmt.Errorf("parsing %s: %w", goModPath, parseError)
	}
	lines := make([]IgnoreLine, 0, len(goMod.Ignore))
	for _, ignore := range goMod.Ignore {
		lines = append(lines, IgnoreLine{Path: ignore.Path, Line: ignore.Syntax.Start.Line})
	}
	return lines, nil
}

// nameIndex names the index of the repository at repositoryRoot as read for a walk of directory, which is all a census
// and a workspace's gitlinks ask of it, so a replay is held to what the index decides there rather than to its bytes,
// which git rewrites on every `git status` (gitignore.TrackedIgnoredDigest, #m1daxxk).
func nameIndex(reads *disk_reads.Reads, repositoryRoot string, directory string) {
	if reads == nil {
		return
	}
	marker := filepath.Join(repositoryRoot, ".git")
	// Named already, by the look that found the repository: this asks only whether it is a pointer's file.
	information, statError := reads.Stat(marker)
	if statError != nil {
		return
	}
	reads.NameIndex(gitignore.IndexFile(marker, information.IsDir()), repositoryRoot, directory)
}

// enterScope records the matcher for a directory the walk enters, from its parent's when the walk came
// through it, and from the repository root's for a module's own directory.
//
// Mutates: scopes gains the matcher for directory, by its repository-relative path, for the directories below it
func enterScope(
	rootMatcher *gitignore.Matcher, scopes map[string]*gitignore.Matcher, repositoryRoot string, directory string,
) error {
	relative, relativeError := repositoryRelative(repositoryRoot, directory)
	if relativeError != nil {
		return relativeError
	}
	from, parentEntered := scopes[parentOf(relative)]
	if !parentEntered || relative == "" {
		from = rootMatcher
	}
	entered, enterError := from.Enter(relative)
	if enterError != nil {
		return fmt.Errorf("reading the ignore files above %s: %w", directory, enterError)
	}
	scopes[relative] = entered
	return nil
}

// repositoryRelative is a path relative to the repository root, slash separated, "" for the root itself, as
// the matcher keys on.
func repositoryRelative(repositoryRoot string, entryPath string) (string, error) {
	relative, relativeError := filepath.Rel(repositoryRoot, entryPath)
	if relativeError != nil {
		return "", fmt.Errorf("placing %s in the repository at %s: %w", entryPath, repositoryRoot, relativeError)
	}
	if relative == "." {
		return "", nil
	}
	return filepath.ToSlash(relative), nil
}

// sourceFromRoot is the ignore rule that decided, as `path:line` with its file relative to the workspace's root
// rather than the repository's, which a root below the repository's makes `../.gitignore:1`.
func sourceFromRoot(workspaceRoot string, repositoryRoot string, source gitignore.Source) (string, error) {
	ignoreFile := filepath.FromSlash(source.File)
	// A worktree's shared info/exclude is named by its absolute path, as git names it (gitignore.ExcludeFileOf).
	if !filepath.IsAbs(ignoreFile) {
		ignoreFile = filepath.Join(repositoryRoot, ignoreFile)
	}
	relative, relativeError := filepath.Rel(workspaceRoot, ignoreFile)
	if relativeError != nil {
		return "", fmt.Errorf("placing %s from the root at %s: %w", ignoreFile, workspaceRoot, relativeError)
	}
	return fmt.Sprintf("%s:%d", filepath.ToSlash(relative), source.Line), nil
}

// parentOf is the directory holding a repository-relative path, "" at the root.
func parentOf(relative string) string {
	index := strings.LastIndexByte(relative, '/')
	if index < 0 {
		return ""
	}
	return relative[:index]
}
