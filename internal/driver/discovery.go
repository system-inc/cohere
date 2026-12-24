package driver

import (
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/format/native"
	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// Discovery is how one cohere checks a repository that holds more than one project: TypeScript programs,
// Swift packages and Go workspaces and modules side by side, or nested below one another (#f9nftxz). From
// the root it walks every directory the repository keeps, and each tsconfig.json, Package.swift, go.work or
// go.mod it meets is a project, run by its own child. A directory holding a go.work and a go.mod is one Go
// project, the workspace, and a go.mod whose directory a workspace's go.work uses is not a project of its
// own: the workspace's run builds it, as go does.
//
// What the walk never enters is the whole of its correctness, since the markers are everywhere a
// repository keeps other people's code:
//
//   - Whatever .gitignore ignores where cohere runs (Kirk, 2026-10-04: "if its gitignored where you run
//     cohere we skip it"). Ignored means not this repository's: ahra ignores every clone under
//     projects/, and each of those has its own gate.
//   - node_modules, .build, .cache, .git and Go's testdata, ignored or not. node_modules holds packages'
//     tsconfig.json files, cohere's own swift_language/.build/checkouts holds dozens of SwiftPM checkouts with a
//     Package.swift each, and testdata holds fixtures, tsconfigs among them.
//   - A directory with a repository of its own, a clone or a submodule. Its projects are its own to
//     discover, and one inside a program, such as Structure or Base, is checked as part of that program,
//     its drift reported read-only, as it always was.
//
// A marker the root's ignorePatterns match is refused rather than run, and named.
//
// The walk also notes every .swift file it passes, and each directory that could be an Xcode project's root:
// one holding a project.yml, an xcodegen spec, or exactly one .xcodeproj, and no Package.swift (#ybspptb).
// After the walk each directory of Swift files goes to the nearest Swift marker at or above it, a package's
// directory or such a candidate. A candidate that claims any file is a Swift project, which the child checks
// as an Xcode root. One that claims none is not, since project.yml is a weak signal: other tools use the name.
// So ahraos-presence's CapturePhone, inside the root package's directory, is a project of its own, because its
// project.yml is nearer to its sources than the root's Package.swift is.
//
// Swift with no marker above it was once checked by nothing, and beside a TypeScript program a green run read
// clean over code nobody looked at. Such files get a Swift project of their own at the root, a scripts-only root
// with no Package.swift (#wpd36zj): the child checks each standalone script among them alone, as `swift <file>`
// runs it, and names every other file as not checked, by the same nearest-marker rule this walk claims by, so
// ahra's four scripts under modules/ are checked rather than named. Inside a repository or not: outside one the
// child walks by the tree's own ignore files, as this walk does (#13nbb1s). Files the walk never enters, or that
// .gitignore or the root's ignorePatterns match, give no root, since nobody expects those checked. The child's walk
// reads only the tree's ignore files, so the root's run is handed the Swift the patterns match, to leave out too
// (#75p367n).
//
// A file inside a package's directory that none of its targets compiles is not this walk's to judge: the
// directory claims it, and the child knows which files it checks. A standalone script there, one `swift <file>`
// runs, its run checks alone (#13nbb1s). Any other such file its run lists as not checked, and that list, less
// what the runs of the Swift projects below it account for, is the run's own gap (see contractRun.writeExcluded).

// neverDescended are the directory names discovery never enters, whatever any ignore file says: the format walk's
// set, so the Format project never judges what discovery never reads (#fe4vr5s).
var neverDescended = format_files.NeverEntered

// formattableExtensions are the file types cohere's formatter handles, the native printers', as discovery's
// count of them reads them.
var formattableExtensions = func() map[string]bool {
	extensions := map[string]bool{}
	for _, extension := range native.Extensions() {
		extensions[strings.ToLower(extension)] = true
	}
	return extensions
}()

// staticArchiveMagic opens every static library, the `.a` files that are no Adamic source.
const staticArchiveMagic = "!<arch>\n"

// isStaticArchive is whether the file opens with the archive magic. A file that cannot be read is no archive, so it
// counts as source: a count is never lowered by a guess.
func isStaticArchive(fileName string) bool {
	file, openError := os.Open(fileName)
	if openError != nil {
		return false
	}
	// Ignored: the file was opened only to read its first bytes, so closing it loses nothing.
	defer file.Close()
	opening := make([]byte, len(staticArchiveMagic))
	if _, readError := io.ReadFull(file, opening); readError != nil {
		return false
	}
	return string(opening) == staticArchiveMagic
}

// typeScriptExtensions are the extensions of the files cohere counts as TypeScript or JavaScript, whatever a
// tsconfig's allowJs or sourceExtensions say: cohere's formatter's set, and Adamic's `.a`, which is TypeScript to
// cohere. The walk holds a `.a` apart as a candidate rather than counting it, since a static library shares its
// extension and only its first bytes tell them apart (isStaticArchive).
var typeScriptExtensions = map[string]bool{
	".ts": true, ".tsx": true, ".mts": true, ".cts": true, ".js": true, ".jsx": true, ".mjs": true, ".cjs": true,
	source_name.AdamicExtension: true,
}

// discoveryParallelism is how many directories discovery reads at once.
const discoveryParallelism = 16

// discoveredProject is one project discovery found.
type discoveredProject struct {
	// Directory is the project's root, relative to the discovery root and slash-separated: "." for the
	// root itself.
	Directory string
	Kind      projectKind

	// ConfigurationFile is a TypeScript project's tsconfig when it is not the tsconfig.json in Directory: one a
	// solution root references by another name, such as Vite's tsconfig.app.json. Empty for the rest.
	ConfigurationFile string
}

// discovery is everything one walk found, including what it passed over and why.
type discovery struct {
	// Root is the absolute directory the walk started from.
	Root string

	// Projects are in walk order, the root's first, and a directory holding more than one language's marker is
	// a project for each, TypeScript's first, then Swift's, then Go's.
	Projects []discoveredProject

	// Choice is the languages the two flags named, nil for every one (#s7gt4bj). LeftOut are the projects found that
	// do not run as themselves under it, in Projects' order, kept so what a run leaves to others still names them
	// (everyProject): a TypeScript program whose language was not named, which runs as a format project of its
	// directory when a language it formats was, is here too. LeftOutLanguages are the languages here that were not
	// named, and NotFound those named that nothing here is in, each by the name its flag takes (chooseLanguages).
	Choice           languageChoice
	LeftOut          []discoveredProject
	LeftOutLanguages []string
	NotFound         []string

	// Refused are markers the root's ignorePatterns match, relative to Root.
	Refused []string

	// IgnoredSwift are the .swift files the root's ignorePatterns match among those .gitignore keeps, relative to
	// Root and sorted. Nobody expects them checked, so a scripts-only root's run is handed them to leave out (see
	// swiftYield). ScriptsOnlyRoot says the Swift project at Root is that root, holding the Swift no project claims
	// (see the header).
	IgnoredSwift    []string
	ScriptsOnlyRoot bool

	// SwiftFiles counts the .swift files each directory holds that nothing ignores, by directory relative to Root,
	// the census the Swift projects are claimed from.
	SwiftFiles map[string]int

	// TypeScriptFiles counts the files a TypeScript program would take, by extension (typeScriptExtensions), that
	// nothing ignores in each directory that holds any, by directory relative to Root. The root's settings file is not
	// one.
	TypeScriptFiles map[string]int
	// Walked is every directory the walk read, absolute, in the order the reads finished.
	Walked []string
	// AdamicCandidates are the `.a` files nothing ignores in each directory that holds any, by directory relative to
	// Root, each relative to Root. Discovery opens none: a `.a` is Adamic source or a static library, and only its
	// first bytes say which (see checkEmptyProject).
	AdamicCandidates map[string][]string

	// IgnoreMatched is how many paths each of the root's ignorePatterns matched, by the pattern's index: every
	// entry of every directory the walk read, asked before .gitignore or any other ignore applies, a directory
	// counted only by a pattern that takes it whole (#cxeq6jw). Inside a repository of its own too (see
	// countIgnoredBelow), and, for a pattern still at zero, at and below the path it names (see countNamedPaths).
	// So a pattern whose paths exist counts, and one at zero matched nothing the run could have checked.
	IgnoreMatched []int

	// DefaultMatched is how many directories each of cohere's default ignores matched, by directory name: every
	// testdata and Vendor directory among the entries the walk read, the same entries IgnoreMatched counts in
	// (see defaultIgnores).
	DefaultMatched map[string]int

	// UnusedModules are Go modules below a discovered workspace whose go.work does not use them, each run as
	// a module of its own, for the notes to say why.
	UnusedModules []unusedModule

	// IgnoredGoModules are Go modules discovery found and does not run, since the ignorePatterns governing each leave
	// out its every Go file (project.WhollyIgnored): the project declared that code not its own, so there is no Go
	// project there to check, and the notes and `--json` name each (#en9z6vh). A module whose files are all ignored
	// by git is not one, and its run still fails for checking nothing.
	IgnoredGoModules []ignoredGoModule

	// BrokenWorkspaces are Go workspaces whose go.work does not parse. Each still runs, and fails on it, while
	// the modules below it run on their own, so one bad file fails its own project and nothing else.
	BrokenWorkspaces []brokenWorkspace

	// NestedRepositories are directories holding an independent repository of their own, relative to Root,
	// not entered, and Submodules counts the submodules, part of the program above them, not entered either.
	NestedRepositories []string
	Submodules         int

	// Ignored counts the directories .gitignore ignores, and NeverDescended the dependency, build, cache
	// and fixture directories, none of them entered.
	Ignored        int
	NeverDescended int

	// Ownership is what reading the TypeScript projects decided. See ownership.go.
	Ownership ownership

	// SwiftCoverage is what asking the Swift projects which packages their runs cover decided. See
	// swift_coverage.go.
	SwiftCoverage swiftCoverage

	// Formattable counts the files cohere's formatter handles in each directory that holds any, by directory
	// relative to Root, for addRootFormatProject to know whether a root no TypeScript project holds has
	// anything to format. Counted from the listings the walk already read, as the Swift files are.
	Formattable map[string]int

	// FormattableKinds counts the same files by directory and then extension, lowercase, for `--languages` and
	// `--formats` to know which kinds of file are here and where a format project would find any (chooseLanguages).
	FormattableKinds map[string]map[string]int

	// Listings are every directory listing the walk read, for the build to serve its tsconfig's include
	// enumeration from rather than listing the same directories again (#bjv0tg4).
	Listings *program.DirectoryListings

	// Folders are the folder check's findings, sorted by path (see folder_names.go): the outermost folders the walk
	// entered whose names abbreviate a word we spell out, and the files directly in a `tests` folder whose
	// names are not PascalCase. Judged on every walk, and kept only where the root's settings turn each judgment on,
	// each finding then carrying its severity (withSeverities).
	Folders []folderFinding

	// NamedPaths are the paths a run that named them hands each project's run, absolute, by the label that run goes
	// by (runLabels): the ones that project owns (named_owners.go). Nil for a run that discovers, whose projects' runs
	// name none.
	NamedPaths map[string][]string
	// UncheckedNamedPaths is how many of those paths are in no program here, so no type check or lint reads them, and
	// NoNamedPathChecked is whether that is every one, the run's only project being the root's format project. The
	// verdict line names the first as a gap and fails on the second, so a run that checked only their format never
	// reads green (named_owners.go).
	UncheckedNamedPaths int
	NoNamedPathChecked  bool
}

// unusedModule is a Go module that runs on its own though a workspace sits above it, which a reader who
// expected the workspace to build it would want named.
type unusedModule struct {
	// Directory is the module's, and Workspace the nearest discovered workspace's above it, both relative to
	// the discovery root and slash-separated.
	Directory string
	Workspace string
}

// brokenWorkspace is a Go workspace whose go.work discovery could not read, and why.
type brokenWorkspace struct {
	// Directory is the workspace's, relative to the discovery root and slash-separated.
	Directory string
	Reason    string
}

// ignoreScope is what discovery asks of the gitignore matcher for one directory: internal/gitignore's
// Matcher (#ndtgy1w), whose paths are relative to the repository's root. Enter returns the scope of a
// directory below, having read every .gitignore between, and fails on a file it cannot read faithfully
// rather than skipping it. Ignored answers for an entry of the scope's own directory.
type ignoreScope interface {
	Enter(relativeDirectory string) (ignoreScope, error)
	Ignored(relativePath string, isDirectory bool) bool
}

// newIgnoreScope builds the scope of a repository's root. A variable so a test can lift every ignore.
var newIgnoreScope = newGitignoreScope

// discoveryRoot is where discovery starts: the root the single-project walk up chose, unless the caller is
// standing in a repository that holds no marker at its own level or above inside it. Then it is that
// repository's root, which is how cohere's own repository, with Swift in swift_language/ and nothing at its root,
// finds its package. Outside any repository and any project it is the working directory.
func discoveryRoot(location projectLocation, locateError error, workingDirectory string) string {
	repository := enclosingRepository(workingDirectory)
	if locateError == nil {
		// A marker above the repository the caller is in belongs to some other project. The repository is named
		// as the caller stands in it, so it is placed under the real root a linked one was resolved to.
		if repository = location.placedUnderRoot(repository); repository != "" &&
			strings.HasPrefix(repository, location.Root+string(filepath.Separator)) {
			return repository
		}
		return location.Root
	}
	if repository != "" {
		return repository
	}
	return workingDirectory
}

// enclosingRepository is the nearest directory at or above start holding a .git directory, an independent
// repository's root, or "" when there is none. A submodule's .git is a file, so a walk up from inside one
// passes it, the way locateProject does.
func enclosingRepository(start string) string {
	directory := filepath.Clean(start)
	for {
		if information, statError := os.Stat(
			filepath.Join(directory, ".git"),
		); statError == nil && information.IsDir() {
			return directory
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return ""
		}
		directory = parent
	}
}

// discoverProjects walks root and returns every project it finds. ignorePatterns are the root's, as lint
// globs relative to root.
func discoverProjects(root string, ignorePatterns []string) (discovery, error) {
	return walkProjects(root, ignorePatterns, nil)
}

// walkProjects is discoverProjects, told which ignored files the type check still reads: keptForTypes answers, for a
// path relative to root that ignorePatterns match, whether no entry leaves it wholly unchecked. Such a TypeScript or
// Adamic file is counted in the census as any other, since it is type-checked by design. Nil keeps none.
func walkProjects(root string, ignorePatterns []string, keptForTypes func(string) bool) (discovery, error) {
	found := discovery{
		Root:             root,
		Listings:         program.NewDirectoryListings(),
		Formattable:      map[string]int{},
		FormattableKinds: map[string]map[string]int{},
		DefaultMatched:   map[string]int{},
	}
	ignoreTally := settings_file.NewIgnoreTally(ignorePatterns)

	// The matcher is the repository's, a submodule's own when the root is inside one, so the .gitignore
	// files between its root and this one apply too.
	repository := gitignore.RepositoryOf(root)
	if repository == "" {
		repository = root
	}
	rootScope, newIgnoreScopeError := newIgnoreScope(repository)
	if newIgnoreScopeError != nil {
		return discovery{}, newIgnoreScopeError
	}
	fromRepository := func(relative string) string {
		// Ignored: repository is root or a directory above it, both absolute, and Rel fails only between paths
		// with no relative way from one to the other.
		inRepository, _ := filepath.Rel(repository, filepath.Join(root, relative))
		inRepository = filepath.ToSlash(inRepository)
		if inRepository == "." {
			return ""
		}
		return inRepository
	}
	if prefix := fromRepository("."); prefix != "" {
		var enterError error
		if rootScope, enterError = rootScope.Enter(prefix); enterError != nil {
			return discovery{}, enterError
		}
	}

	// Directories are read in parallel, since the walk is reading directories and little else: on ahra,
	// 3,138 of them cost 42ms one at a time. Each carries its own ignore scope, which is immutable, and the
	// lock guards found.
	var lock sync.Mutex
	var group sync.WaitGroup
	reading := make(chan struct{}, discoveryParallelism)
	var firstError error
	var workspaces []string
	// swiftFiles counts the .swift files in each directory that holds any, by directory relative to root.
	swiftFiles := map[string]int{}
	typeScriptFiles := map[string]int{}
	adamicCandidates := map[string][]string{}
	// xcodeCandidates are the directories that could be an Xcode project's root, relative to root. The claim
	// after the walk decides which are projects.
	xcodeCandidates := map[string]bool{}
	// folders are every entered directory whose name the folder check reports, outermost or not, and covered the
	// directories holding a file the run covers, tracked or untracked and not ignored, which decide which of them
	// are part of the project (keptFolders).
	var folders []folderFinding
	covered := map[string]bool{}
	// testsFolders are the files each folder named `tests` holds directly, by the folder relative to root, judged once
	// the walk ends (testsFileFindingsOf).
	testsFolders := map[string][]string{}
	// plainFolderSettings are the settings files the walk found below the root, absolute: each is refused.
	var plainFolderSettings []string
	fail := func(sourceError error) {
		lock.Lock()
		defer lock.Unlock()
		if firstError == nil {
			firstError = sourceError
		}
	}
	// visit reads one directory. Below the root, a directory holding a .git is a repository of its own and
	// is counted, not entered; its listing says so, which spares a stat per directory. Anything else is
	// entered, scope taking that directory's .gitignore, and searched.
	var visit func(relative string, scope ignoreScope)
	visit = func(relative string, scope ignoreScope) {
		defer group.Done()
		reading <- struct{}{}
		entries, readDirectoryError := os.ReadDir(filepath.Join(root, relative))
		<-reading
		if readDirectoryError != nil {
			fail(fmt.Errorf("reading %s: %w", filepath.Join(root, relative), readDirectoryError))
			return
		}
		found.Listings.Add(filepath.Join(root, relative), entries)

		names := map[string]bool{}
		for _, entry := range entries {
			if entry.Name() == ".git" && relative != "." {
				// Counted though not searched for projects: see countIgnoredBelow.
				nestedTally := ignoreTally.Fresh()
				if len(ignorePatterns) > 0 && !ignoreTally.TakesWhole(relative) {
					if countError := countIgnoredBelow(
						root,
						relative,
						entries,
						nestedTally,
						found.Listings,
					); countError != nil {
						fail(countError)
						return
					}
				}
				lock.Lock()
				ignoreTally.Add(nestedTally)
				if entry.IsDir() {
					found.NestedRepositories = append(found.NestedRepositories, relative)
				} else {
					// A submodule is part of the program above it and is checked there, its drift
					// reported read-only, as it always was; it is not a project of its own to find.
					found.Submodules++
				}
				lock.Unlock()
				return
			}
			if !entry.IsDir() {
				names[entry.Name()] = true
			}
		}
		// After the check above, since a repository of its own is counted where its parent lists it and its
		// entries are never this walk's to consider, its name among them.
		folder, offending := judgeFolder(relative, ignoreTally.TakesWhole)
		directoryTally := ignoreTally.Fresh()
		directoryDefaults := map[string]int{}
		for _, entry := range entries {
			directoryTally.Count(path.Join(relative, entry.Name()), entry.IsDir())
			if entry.IsDir() && isDefaultIgnore(entry.Name()) {
				directoryDefaults[entry.Name()]++
			}
		}
		directoryScope := scope
		if relative != "." {
			var enterError error
			if directoryScope, enterError = scope.Enter(fromRepository(relative)); enterError != nil {
				fail(enterError)
				return
			}
		}
		// The folder check's second judgment, every file directly in a `tests` folder named in PascalCase
		// (judgeTestsFile), read from this listing once the walk knows which `tests` folders Next serves as routes
		// (discoveryTestsRoutes): a file .gitignore or the root's ignorePatterns leave out is no more judged than one
		// in an ignored folder is. A `tests` folder Go's build reads as a package is Go's to name, whole
		// (isGoPackageFolder).
		var testsFolderNames []string
		if path.Base(relative) == source_name.TestsFolder && !isGoPackageFolder(filepath.Join(root, relative)) {
			for _, entry := range entries {
				filePath := path.Join(relative, entry.Name())
				if entry.IsDir() || directoryScope.Ignored(fromRepository(filePath), false) ||
					settings_file.MatchAny(ignorePatterns, filePath) {
					continue
				}
				testsFolderNames = append(testsFolderNames, entry.Name())
			}
		}
		// A settings file below the root is in a plain folder, since a directory holding a `.git` returned above, and
		// is refused once the walk ends (#r1wsj43). Not one .gitignore or the root's ignorePatterns match: nothing
		// reads a file the run leaves out, so it hides no debt.
		if relative != "." {
			for _, name := range settings_file.FileNames {
				settingsPath := path.Join(relative, name)
				if names[name] && !directoryScope.Ignored(fromRepository(settingsPath), false) &&
					!settings_file.MatchAny(ignorePatterns, settingsPath) {
					lock.Lock()
					plainFolderSettings = append(plainFolderSettings,
						filepath.Join(root, filepath.FromSlash(settingsPath)))
					lock.Unlock()
				}
			}
		}
		// Counted from the listing already read, so noting Swift no package holds costs no pass of its own. A
		// file .gitignore or the root's ignorePatterns match is no more expected checked than an ignored
		// directory is.
		swiftFileCount := 0
		typeScriptFileCount := 0
		var adamicFiles []string
		var ignoredSwift []string
		formattableCount := 0
		formattableKinds := map[string]int{}
		holdsCoveredFile := false
		for _, entry := range entries {
			// The matcher answers a tracked file as never ignored, so this is tracked, or untracked and not
			// ignored, asked of each file until one answers (#13fpvdf).
			if !holdsCoveredFile && !entry.IsDir() &&
				!directoryScope.Ignored(fromRepository(path.Join(relative, entry.Name())), false) {
				holdsCoveredFile = true
			}
			isSwift := strings.HasSuffix(entry.Name(), ".swift")
			isFormattable := formattableExtensions[strings.ToLower(path.Ext(entry.Name()))]
			extension := strings.ToLower(path.Ext(entry.Name()))
			// The root's settings file is cohere's, read as data, never a source a program is missing, so the Cohere.ts
			// an empty project's config leaves out is not counted against it. Only the root's: a Cohere.ts anywhere
			// below is a source file like any other.
			rootSettings := relative == "." && settings_file.IsFileName(entry.Name())
			isTypeScript := typeScriptExtensions[extension] && !rootSettings
			if entry.IsDir() || (!isSwift && !isFormattable && !isTypeScript) {
				continue
			}
			filePath := path.Join(relative, entry.Name())
			if directoryScope.Ignored(fromRepository(filePath), false) {
				continue
			}
			ignoredByPatterns := settings_file.MatchAny(ignorePatterns, filePath)
			if ignoredByPatterns {
				if isSwift {
					ignoredSwift = append(ignoredSwift, filePath)
				}
				if keptForTypes == nil || !keptForTypes(filePath) {
					continue
				}
			}
			if extension == source_name.AdamicExtension {
				adamicFiles = append(adamicFiles, filePath)
			} else if isTypeScript {
				typeScriptFileCount++
			}
			if ignoredByPatterns {
				// Counted for the census alone: the type check reads it, and nothing else here does.
				continue
			}
			if isSwift {
				swiftFileCount++
			} else if isFormattable {
				formattableCount++
				formattableKinds[strings.ToLower(path.Ext(entry.Name()))]++
			}
		}
		lock.Lock()
		ignoreTally.Add(directoryTally)
		for name, count := range directoryDefaults {
			found.DefaultMatched[name] += count
		}
		found.Walked = append(found.Walked, filepath.Join(root, relative))
		if swiftFileCount > 0 {
			swiftFiles[relative] = swiftFileCount
		}
		if typeScriptFileCount > 0 {
			typeScriptFiles[relative] = typeScriptFileCount
		}
		if len(adamicFiles) > 0 {
			adamicCandidates[relative] = adamicFiles
		}
		found.IgnoredSwift = append(found.IgnoredSwift, ignoredSwift...)
		if formattableCount > 0 {
			found.Formattable[relative] = formattableCount
		}
		if len(formattableKinds) > 0 {
			found.FormattableKinds[relative] = formattableKinds
		}
		if offending {
			folders = append(folders, folder)
		}
		if len(testsFolderNames) > 0 {
			testsFolders[relative] = testsFolderNames
		}
		if holdsCoveredFile {
			covered[relative] = true
		}
		// A go.work found here makes the directory's go.mod part of its project rather than one of its own.
		workspaceHere := false
		for _, marker := range []struct {
			name string
			kind projectKind
		}{
			{projectMarker, projectKindTypeScriptProgram},
			{swiftProjectMarker, projectKindSwiftPackage},
			{goWorkspaceMarker, projectKindGoModule},
			{goModuleMarker, projectKindGoModule},
		} {
			if !names[marker.name] || (marker.name == goModuleMarker && workspaceHere) {
				continue
			}
			markerPath := path.Join(relative, marker.name)
			if settings_file.MatchAny(ignorePatterns, markerPath) {
				found.Refused = append(found.Refused, markerPath)
				continue
			}
			found.Projects = append(found.Projects, discoveredProject{Directory: relative, Kind: marker.kind})
			if marker.name == goWorkspaceMarker {
				workspaceHere = true
				workspaces = append(workspaces, relative)
			}
		}
		if marker := xcodeMarker(entries, names); marker != "" {
			markerPath := path.Join(relative, marker)
			if settings_file.MatchAny(ignorePatterns, markerPath) {
				found.Refused = append(found.Refused, markerPath)
			} else {
				xcodeCandidates[relative] = true
			}
		}
		candidates := []string{}
		for _, entry := range entries {
			// A symbolic link is not followed: it is a way out of the repository, or a loop.
			if !entry.IsDir() {
				continue
			}
			child := path.Join(relative, entry.Name())
			if neverDescended[entry.Name()] {
				// A repository's own .git is not something a reader would count as passed over.
				if entry.Name() != ".git" {
					found.NeverDescended++
				}
				continue
			}
			if directoryScope.Ignored(fromRepository(child), true) {
				found.Ignored++
				continue
			}
			candidates = append(candidates, child)
		}
		lock.Unlock()

		for _, child := range candidates {
			group.Add(1)
			go visit(child, directoryScope)
		}
	}
	group.Add(1)
	visit(".", rootScope)
	group.Wait()
	if firstError != nil {
		return discovery{}, firstError
	}
	if refusal := refusePlainFolderSettings(root, plainFolderSettings); refusal != nil {
		return discovery{}, refusal
	}

	if countNamedPathsError := countNamedPaths(root, ignoreTally); countNamedPathsError != nil {
		return discovery{}, countNamedPathsError
	}
	found.IgnoreMatched = ignoreTally.Matched
	found.Folders = append(
		outermostFolders(keptFolders(folders, covered)),
		testsFileFindingsOf(testsFolders, discoveryTestsRoutes(root, found.Projects, typeScriptFiles, testsFolders),
			ignoreTally.TakesWhole)...,
	)
	slices.SortFunc(found.Folders, func(left folderFinding, right folderFinding) int {
		return strings.Compare(left.Directory, right.Directory)
	})
	found.SwiftFiles = swiftFiles
	found.TypeScriptFiles = typeScriptFiles
	found.AdamicCandidates = adamicCandidates
	xcodeProjects, anyUnclaimed := claimSwiftFiles(swiftFiles, found.Projects, xcodeCandidates)
	found.Projects = append(found.Projects, xcodeProjects...)
	// No Swift project is at the root, or it would have claimed every file, so the scripts-only root is the only
	// Swift project there (see the header).
	if anyUnclaimed {
		found.Projects = append(found.Projects, discoveredProject{Directory: ".", Kind: projectKindSwiftPackage})
		found.ScriptsOnlyRoot = true
	}
	found.sortProjects()
	sort.Strings(found.Refused)
	sort.Strings(found.IgnoredSwift)
	sort.Strings(found.NestedRepositories)
	found.claimWorkspaceModules(workspaces)
	if skipError := found.skipWhollyIgnoredGoModules(); skipError != nil {
		return discovery{}, skipError
	}
	return found, nil
}

// refusePlainFolderSettings refuses the settings files the walk found below root, each in a plain folder, naming the
// file that governs in their place, the one at the root of the repository root is in (settings_file.GoverningResolver).
// Nil when it found none.
//
// Outside every repository nothing is refused here: there a folder holding a settings file is a boundary of its own
// (settings_file.GoverningResolver), as the format resolver reads it, so in a folder of several projects, each beside
// its own tsconfig and Cohere.ts, the file beside each tsconfig governs that project, never a plain folder's.
func refusePlainFolderSettings(root string, found []string) error {
	if len(found) == 0 || gitignore.RepositoryOf(root) == "" {
		return nil
	}
	governing, governingError := settings_file.NewGoverningResolver(root).For(root)
	if governingError != nil {
		return governingError
	}
	sort.Strings(found)
	governing.Between = append(found, governing.Between...)
	return settings_file.RefusePlainFolders(governing, root)
}

// governsSwiftProject reports whether discovery found a Swift project, under root, that the settings file at
// settingsPath governs. The root that holds Swift scripts and no package is no project cohere-swift reads a block for.
func (found discovery) governsSwiftProject(root string, settingsPath string) (bool, error) {
	for _, project := range found.Projects {
		if project.Kind != projectKindSwiftPackage || (project.Directory == "." && found.ScriptsOnlyRoot) {
			continue
		}
		governing, governingSettingsFileError := governingSettingsFile(
			filepath.Join(root, filepath.FromSlash(project.Directory)),
		)
		if governingSettingsFileError != nil {
			return false, governingSettingsFileError
		}
		if governing == settingsPath {
			return true, nil
		}
	}
	return false, nil
}

// swiftFileTotal is how many .swift files the walk counted under Root, each directory's count once.
func (found discovery) swiftFileTotal() int {
	total := 0
	for _, count := range found.SwiftFiles {
		total += count
	}
	return total
}

// ownedByRoot is whether a directory belongs to the project at Root: no other TypeScript program's tsconfig sits at
// or above it, since a nested program checks its own.
func (found discovery) ownedByRoot(directory string) bool {
	for _, project := range found.Projects {
		if project.Kind != projectKindTypeScriptProgram || project.Directory == "." {
			continue
		}
		if directory == project.Directory || isBelow(directory, project.Directory) {
			return false
		}
	}
	return true
}

// typeScriptFilesOwnedByRoot is how many TypeScript or JavaScript files the walk counted that belong to the project
// at Root (see ownedByRoot).
func (found discovery) typeScriptFilesOwnedByRoot() int {
	total := 0
	for directory, count := range found.TypeScriptFiles {
		if found.ownedByRoot(directory) {
			total += count
		}
	}
	return total
}

// adamicCandidatesOwnedByRoot is the `.a` files the walk found that belong to the project at Root, absolute.
func (found discovery) adamicCandidatesOwnedByRoot() []string {
	var owned []string
	for directory, files := range found.AdamicCandidates {
		if !found.ownedByRoot(directory) {
			continue
		}
		for _, file := range files {
			owned = append(owned, filepath.Join(found.Root, filepath.FromSlash(file)))
		}
	}
	return owned
}

// skipWhollyIgnoredGoModules takes out of Projects each Go module whose ignorePatterns leave out every Go file it
// holds, asked as cohere-go asks it (project.WhollyIgnored), and names each in IgnoredGoModules.
func (found *discovery) skipWhollyIgnoredGoModules() error {
	kept := found.Projects[:0]
	for _, discovered := range found.Projects {
		if discovered.Kind != projectKindGoModule {
			kept = append(kept, discovered)
			continue
		}
		ignored, files, ignoredError := project.WhollyIgnored(filepath.Join(found.Root,
			filepath.FromSlash(discovered.Directory)))
		if ignoredError != nil {
			return ignoredError
		}
		if !ignored {
			kept = append(kept, discovered)
			continue
		}
		found.IgnoredGoModules = append(found.IgnoredGoModules,
			ignoredGoModule{Directory: discovered.Directory, Files: files})
	}
	found.Projects = kept
	return nil
}

// countIgnoredBelow counts, against the root's ignorePatterns, every entry of a directory inside a repository
// of its own, which discovery does not search for projects, and of each directory below it the walk would
// enter (#cxeq6jw). A submodule or a clone inside a program is checked as part of that program, as Structure is
// in ahra, so an ignore that keeps its files out of the run is live: api-phi-health's `**/graphql/schemas/**`
// matches only inside its libraries/nexus-project.
//
// It descends as discovery does, under each repository's own ignore files and never into a dependency, build,
// cache or fixture directory, and it does not enter a directory a pattern takes whole, which it counts once:
// cohere's compiler, typescript-go pinned whole under `libraries/typescript_go/**`, would otherwise be walked on every
// run.
// directory is relative to root and the root of a repository of its own, and entries its listing. Each folder below it
// is kept in listings, since the submodule scan and the build read the same ones after discovery.
//
// Mutates: tally counts what the ignorePatterns match, and listings holds each folder read
func countIgnoredBelow(
	root string,
	directory string,
	entries []os.DirEntry,
	tally *settings_file.IgnoreTally,
	listings *program.DirectoryListings,
) error {
	scope, newIgnoreScopeError := newIgnoreScope(filepath.Join(root, directory))
	if newIgnoreScopeError != nil {
		return newIgnoreScopeError
	}
	return countIgnoredIn(root, directory, directory, entries, scope, tally, listings)
}

// countIgnoredIn is countIgnoredBelow within one repository, whose directory relative to root is repository:
// directory's entries, and below them, scope being the ignore scope that has entered directory.
//
// Mutates: tally and listings as countIgnoredBelow does
func countIgnoredIn(
	root string,
	repository string,
	directory string,
	entries []os.DirEntry,
	scope ignoreScope,
	tally *settings_file.IgnoreTally,
	listings *program.DirectoryListings,
) error {
	for _, entry := range entries {
		tally.Count(path.Join(directory, entry.Name()), entry.IsDir())
	}
	for _, entry := range entries {
		child := path.Join(directory, entry.Name())
		if !entry.IsDir() || neverDescended[entry.Name()] || tally.TakesWhole(child) {
			continue
		}
		inRepository := strings.TrimPrefix(child, repository+"/")
		if scope.Ignored(inRepository, true) {
			continue
		}
		childEntries, readDirectoryError := os.ReadDir(filepath.Join(root, child))
		if readDirectoryError != nil {
			return fmt.Errorf("reading %s: %w", filepath.Join(root, child), readDirectoryError)
		}
		listings.Add(filepath.Join(root, child), childEntries)
		if slices.ContainsFunc(childEntries, func(childEntry os.DirEntry) bool { return childEntry.Name() == ".git" }) {
			if countError := countIgnoredBelow(root, child, childEntries, tally, listings); countError != nil {
				return countError
			}
			continue
		}
		entered, enterError := scope.Enter(inRepository)
		if enterError != nil {
			return enterError
		}
		if countError := countIgnoredIn(
			root,
			repository,
			child,
			childEntries,
			entered,
			tally,
			listings,
		); countError != nil {
			return countError
		}
	}
	return nil
}

// countNamedPaths counts, for each pattern the walk found nothing for, the paths at and below the path its literal
// leading segments name, whether or not the walk went there (#cxeq6jw). The walk never enters testdata or
// node_modules, nor what .gitignore ignores, and a program's include reaches files there all the same: adamic's
// `internal/load/testdata/0.1/refuse/**` keeps fixtures out of a TypeScript program that includes them, and
// would read as dead. A pattern that begins with a wildcard names no path and stays as the walk left it, so this
// never walks a tree the pattern does not name, and a directory the pattern takes whole is counted once.
func countNamedPaths(root string, tally *settings_file.IgnoreTally) error {
	for _, index := range tally.Unmatched() {
		prefix := tally.LiteralPrefix(index)
		if prefix == "" {
			continue
		}
		named := filepath.Join(root, filepath.FromSlash(prefix))
		walkError := filepath.WalkDir(
			named,
			func(walked string, entry fs.DirEntry, pathError error) error {
				// A path the pattern names that is not there, or cannot be read, is what leaves it at zero.
				if pathError != nil || entry == nil {
					return nil
				}
				// Below the named path, never into a dependency, build, cache or fixture directory, as the walk keeps
				// out of them: the one the pattern names is where the walk starts, so it is still read.
				if entry.IsDir() && neverDescended[entry.Name()] && walked != named {
					return fs.SkipDir
				}
				relative, relativePathError := filepath.Rel(root, walked)
				if relativePathError != nil {
					return relativePathError
				}
				if tally.CountOne(index, filepath.ToSlash(relative), entry.IsDir()) {
					return fs.SkipDir
				}
				return nil
			},
		)
		if walkError != nil {
			return walkError
		}
	}
	return nil
}

// claimWorkspaceModules removes from Projects each Go module a discovered workspace's go.work uses, since the
// workspace's run builds it, and keeps, for the notes, each module left below a workspace that does not use
// it. workspaces are the Go workspace projects' directories, relative to Root.
//
// Each use resolves against its workspace's directory. One outside the root names nothing discovery found,
// and so does one inside a submodule or a nested repository, since the walk never enters them, so neither
// claims anything. A use naming another workspace claims nothing either: go builds that one by its own go.work.
// A go.work that does not parse claims nothing and is kept in BrokenWorkspaces, so it fails its own project's
// run rather than the discovery every other project depends on.
func (found *discovery) claimWorkspaceModules(workspaces []string) {
	if len(workspaces) == 0 {
		return
	}
	isWorkspace := map[string]bool{}
	claimed := map[string]bool{}
	broken := map[string]bool{}
	for _, workspace := range workspaces {
		isWorkspace[workspace] = true
		uses, readError := workspaceUses(filepath.Join(found.Root, filepath.FromSlash(workspace)))
		if readError != nil {
			// Not a failure of discovery: a TypeScript or Swift project beside it has nothing to do with it. The
			// workspace's own run fails on the file, and it claims nothing, so its modules are still checked.
			found.BrokenWorkspaces = append(found.BrokenWorkspaces,
				brokenWorkspace{Directory: workspace, Reason: readError.Error()})
			broken[workspace] = true
			continue
		}
		for _, use := range uses {
			module := path.Join(workspace, use)
			if module == ".." || strings.HasPrefix(module, "../") {
				continue
			}
			claimed[module] = true
		}
	}
	running := found.Projects[:0:0]
	for _, project := range found.Projects {
		if project.Kind == projectKindGoModule && !isWorkspace[project.Directory] {
			// Any workspace that uses a module claims it, the nearest or not: that workspace's run builds the
			// module through the use, so running the module alone as well would check its files twice. The walk
			// up from inside such a module can still stop at the module (goModuleRoot), because go standing
			// there reads the nearer go.work, which does not use it; both builds are ones go itself would run.
			if claimed[project.Directory] {
				continue
			}
			// A module below a workspace that could not be read is named by that workspace's note instead.
			if workspace, below := nearestWorkspace(project.Directory, workspaces); below && !broken[workspace] {
				found.UnusedModules = append(found.UnusedModules,
					unusedModule{Directory: project.Directory, Workspace: workspace})
			}
		}
		running = append(running, project)
	}
	found.Projects = running
}

// nearestWorkspace is the deepest of the workspaces' directories that holds a directory, and whether there is
// one: the go.work go would read there.
func nearestWorkspace(directory string, workspaces []string) (string, bool) {
	nearest, below := "", false
	for _, workspace := range workspaces {
		if isBelow(directory, workspace) && (!below || isBelow(workspace, nearest)) {
			nearest, below = workspace, true
		}
	}
	return nearest, below
}

// xcodeProjectSpecification is the xcodegen spec whose directory may be an Xcode project's root.
const xcodeProjectSpecification = "project.yml"

// xcodeMarker is the entry that makes a directory a candidate Xcode root, by the child's own rule
// (documentation/contract/Contract.md): its project.yml, or else its one .xcodeproj, or "" when it is no candidate. A
// Package.swift wins beside either, and two .xcodeproj, or a workspace and no project, the child refuses, so
// none of those is a candidate. names are the listing's entries that are not directories, as the walk keeps
// them for its other markers; a .xcodeproj is a bundle, a directory, and is counted whatever its type, as the
// child counts it.
func xcodeMarker(entries []os.DirEntry, names map[string]bool) string {
	if names[swiftProjectMarker] {
		return ""
	}
	if names[xcodeProjectSpecification] {
		return xcodeProjectSpecification
	}
	bundle := ""
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".xcodeproj") {
			continue
		}
		if bundle != "" {
			return ""
		}
		bundle = entry.Name()
	}
	return bundle
}

// claimSwiftFiles gives each directory of .swift files to the nearest Swift marker at or above it: a Swift
// package among projects, or one of the Xcode candidates. It returns the candidates that claimed any file, as
// projects, and whether any file was claimed by nothing, which the scripts-only root takes.
//
// A package claims by its directory, whether it runs or another package's run covers it, since then the
// covering run checks its files. Every Swift package discovery found is one or the other, so the claim is
// decided here, before coverage is asked. Nearest, so a candidate inside a package's directory claims the
// files below it, which no target of that package compiles, and a package inside a candidate's directory
// claims its own.
func claimSwiftFiles(
	swiftFiles map[string]int,
	projects []discoveredProject,
	xcodeCandidates map[string]bool,
) ([]discoveredProject, bool) {
	packages := map[string]bool{}
	for _, project := range projects {
		if project.Kind == projectKindSwiftPackage {
			packages[project.Directory] = true
		}
	}
	claiming := map[string]bool{}
	anyUnclaimed := false
	for directory := range swiftFiles {
		if marker, isCandidate, claimed := nearestSwiftMarker(directory, packages, xcodeCandidates); claimed {
			if isCandidate {
				claiming[marker] = true
			}
			continue
		}
		anyUnclaimed = true
	}
	xcodeProjects := make([]discoveredProject, 0, len(claiming))
	for directory := range claiming {
		xcodeProjects = append(xcodeProjects, discoveredProject{Directory: directory, Kind: projectKindSwiftPackage})
	}
	return xcodeProjects, anyUnclaimed
}

// nearestSwiftMarker is the nearest directory at or above a slash directory holding a Swift marker, whether it
// is an Xcode candidate rather than a package, and whether there is one at all. No directory holds both, since
// a Package.swift makes its directory no candidate.
func nearestSwiftMarker(
	directory string,
	packages map[string]bool,
	xcodeCandidates map[string]bool,
) (string, bool, bool) {
	current := directory
	for {
		if packages[current] {
			return current, false, true
		}
		if xcodeCandidates[current] {
			return current, true, true
		}
		if current == "." {
			return "", false, false
		}
		current = path.Dir(current)
	}
}

// sortProjects puts parents before children, TypeScript, then Swift, then Go, then Format in one directory, and a
// directory's tsconfig.json before its other tsconfigs, whatever order the reads finished in, so the report
// reads the same on every run.
func (found *discovery) sortProjects() {
	sort.SliceStable(found.Projects, func(left, right int) bool {
		leftProject, rightProject := found.Projects[left], found.Projects[right]
		if leftProject.Directory != rightProject.Directory {
			return pathBefore(leftProject.Directory, rightProject.Directory)
		}
		if leftProject.Kind != rightProject.Kind {
			return kindRank(leftProject.Kind) < kindRank(rightProject.Kind)
		}
		return leftProject.ConfigurationFile < rightProject.ConfigurationFile
	})
}

// kindRank is where a child's project comes among the projects of one directory, the order kindAt
// reads the markers in, so the report lists them the way a single run would choose between them.
func kindRank(kind projectKind) int {
	switch kind {
	case projectKindTypeScriptProgram:
		return 0
	case projectKindSwiftPackage:
		return 1
	case projectKindGoModule:
		return 2
	case projectKindFolder:
		return 3
	default:
		return 4
	}
}

// pathBefore orders slash paths segment by segment, so "." comes first and a directory comes before
// everything inside it.
func pathBefore(left string, right string) bool {
	if left == "." || right == "." {
		return left == "." && right != "."
	}
	leftSegments, rightSegments := strings.Split(left, "/"), strings.Split(right, "/")
	for index := 0; index < len(leftSegments) && index < len(rightSegments); index++ {
		if leftSegments[index] != rightSegments[index] {
			return leftSegments[index] < rightSegments[index]
		}
	}
	return len(leftSegments) < len(rightSegments)
}

// rootIgnorePatterns reads the ignorePatterns of the settings file that governs the root, as globs relative to the
// root (rootIgnoreEntries). A root governed by no settings file has none.
func rootIgnorePatterns(root string) ([]string, error) {
	entries, rootIgnoreEntriesError := rootIgnoreEntries(root)
	if rootIgnoreEntriesError != nil {
		return nil, rootIgnoreEntriesError
	}
	return settings_file.IgnorePatternsFrom(entries), nil
}

// rootIgnoreEntries is rootIgnorePatterns with each entry whole, its reason and the file that wrote it, read from the
// settings file that governs root (governingSettingsFile, #r1wsj43), each pattern read from root (entriesBelow), as
// every caller matches it, whether the file is at root or at the root of the repository above it. A boundary holding
// a retired settings file and not its replacement is refused by name here, where discovery first looks for settings:
// a root that is no project's own is never located, so nothing else would refuse it (#jxjbf8z).
func rootIgnoreEntries(root string) ([]settings_file.IgnoreEntry, error) {
	settingsPath, governingSettingsFileError := governingSettingsFile(root)
	if governingSettingsFileError != nil {
		return nil, governingSettingsFileError
	}
	if !isRegularFile(settingsPath) {
		// A root with no settings file whose tsconfig reaches a library of ours reads as a file that names the
		// library's sets, so the sets' ignores apply here as they do to its lint.
		detection, detectionForError := settings_file.DetectionFor(settingsPath, root, "")
		if detectionForError != nil {
			return nil, detectionForError
		}
		if detection.Found == nil {
			return nil, nil
		}
	}
	entries, ignoreEntriesOfError := settings_chain.IgnoreEntriesOf(settingsPath, root)
	if ignoreEntriesOfError != nil {
		return nil, ignoreEntriesOfError
	}
	return entriesBelow(entries, filepath.Dir(settingsPath), root), nil
}

// entriesBelow is entries, written relative to from, read from root, a directory at or below from, as every reader
// of rootIgnoreEntries matches paths relative to root: `web/generated/**` read from web is `generated/**`, and an
// entry that reaches nothing below root, as `src/**` reaches nothing below web, is left out, since nothing root's
// walk meets can match it (#r1wsj43).
func entriesBelow(entries []settings_file.IgnoreEntry, from string, root string) []settings_file.IgnoreEntry {
	prefix, relativeError := filepath.Rel(from, root)
	if relativeError != nil || prefix == "." {
		return entries
	}
	below := make([]settings_file.IgnoreEntry, 0, len(entries))
	for _, entry := range entries {
		pattern, reaches := settings_file.GlobBelow(entry.Pattern, filepath.ToSlash(prefix))
		if !reaches {
			continue
		}
		entry.Pattern = pattern
		below = append(below, entry)
	}
	return below
}

// isTheLocatedProject reports whether discovery found exactly the one project the walk up located, which
// a run then checks in this process, the way it always did.
func (found discovery) isTheLocatedProject(location projectLocation, locateError error) bool {
	return locateError == nil && len(found.Projects) == 1 && found.locatedIndex(location) == 0
}

// locatedIndex is the index among the projects found of the one the walk up located, or -1 when it is not among them.
func (found discovery) locatedIndex(location projectLocation) int {
	return slices.IndexFunc(found.Projects, func(project discoveredProject) bool {
		return project.Kind == location.Kind && project.ConfigurationFile == "" &&
			filepath.Clean(filepath.Join(found.Root, project.Directory)) == filepath.Clean(location.Root)
	})
}

// notes are the lines a run carries about markers discovery found and did not run, which a reader could have
// expected checked: those the root's ignorePatterns refuse, solution roots, projects left with no file of
// their own, and Swift packages another package's run covers. So is a Go module that runs on its own below a
// workspace, which a reader could have expected the workspace to build. Ignored and dependency directories are
// not named, since skipping them is what everyone expects, and neither is a nested repository: one inside a
// program, such as Structure or Base, is checked as part of it, its drift reported read-only, as it always was.
// They are counted on the summary line. A Swift coverage query that failed is named too, since its packages may
// then be checked twice, and so is each directory of Swift files no package holds, since nothing checks them.
func (found discovery) notes() []string {
	var lines []string
	for _, marker := range found.Refused {
		lines = append(lines, fmt.Sprintf("%s not checked: the root's ignorePatterns match it", marker))
	}
	for _, label := range found.Ownership.Solutions {
		lines = append(lines, fmt.Sprintf(
			"%s not run: a solution tsconfig, which includes no file and references the projects checked instead",
			label,
		))
	}
	for _, label := range found.Ownership.Yielding {
		lines = append(lines, fmt.Sprintf("%s not run: every file it includes belongs to a nearer tsconfig", label))
	}
	for _, label := range slices.Sorted(maps.Keys(found.Ownership.Unloaded)) {
		lines = append(lines, fmt.Sprintf(
			"%s: its tsconfig did not load, so the %s under it that another tsconfig includes are judged by no "+
				"run, and its own run fails naming why",
			label,
			counted(found.Ownership.Unloaded[label], "file", "files"),
		))
	}
	for _, workspace := range found.BrokenWorkspaces {
		lines = append(lines, fmt.Sprintf("%s claims no module, so each module below it runs on its own: %s",
			path.Join(workspace.Directory, goWorkspaceMarker), workspace.Reason))
	}
	for _, module := range found.UnusedModules {
		lines = append(lines, fmt.Sprintf("%s runs as its own module: %s does not use it",
			path.Join(module.Directory, goModuleMarker), path.Join(module.Workspace, goWorkspaceMarker)))
	}
	for _, covered := range found.SwiftCoverage.Covered {
		if covered.Vendored {
			lines = append(lines, fmt.Sprintf(
				"%s not run: vendored in %s, whose run lists it as not checked",
				covered.Label,
				covered.CoveredBy,
			))
			continue
		}
		lines = append(lines, fmt.Sprintf("%s not run: checked as part of %s", covered.Label, covered.CoveredBy))
	}
	for _, failed := range found.SwiftCoverage.FailedQueries {
		lines = append(lines, fmt.Sprintf(
			"%s: the Swift coverage query failed, so every package it might check runs as its own project too: %s",
			failed.Label,
			failed.Reason,
		))
	}
	// Last, since only these are sorted: a map has no order of its own.
	for label := range found.Ownership.SharedDirectory {
		lines = append(lines, fmt.Sprintf(
			"%s ran with the cache off: another tsconfig's run keeps its cache in the same directory",
			label,
		))
	}
	sort.Strings(lines[len(lines)-len(found.Ownership.SharedDirectory):])
	return lines
}

// addRootFormatProject adds the format project at the root when no TypeScript project runs there and the
// root holds files cohere's formatter handles outside every TypeScript project's directory (#4wjhppw).
//
// A TypeScript project at the root formats every such file in the repository, its JSON and Markdown among
// them, from its own walk of the disk. A repository whose root is a Go workspace or a Swift package had
// nothing that did: gofmt and cohere-swift format their own languages, and cohere's own policy/ JSON,
// read by every language, landed misformatted and green. So the root gets a project of its own, the format
// phase alone over the same walk, leaving each TypeScript project's directory below it to that project's run.
// The format project joins the projects found holds, which the caller runs.
//
// Not a marker, such as a Cohere.ts without a tsconfig: a project nobody declares needs no file
// every repository would then have to carry, and covers a repository that never added one.
func (found *discovery) addRootFormatProject() {
	typeScriptDirectories := []string{}
	for _, project := range found.Projects {
		if project.Kind != projectKindTypeScriptProgram {
			continue
		}
		if project.Directory == "." {
			return
		}
		typeScriptDirectories = append(typeScriptDirectories, project.Directory)
	}
	for directory := range found.Formattable {
		formattedElsewhere := false
		for _, typeScriptDirectory := range typeScriptDirectories {
			if directory == typeScriptDirectory || isBelow(directory, typeScriptDirectory) {
				formattedElsewhere = true
				break
			}
		}
		if !formattedElsewhere {
			found.Projects = append(found.Projects, discoveredProject{Directory: ".", Kind: projectKindFolder})
			found.sortProjects()
			return
		}
	}
}

// chooseLanguages runs, of what discovery found, the languages choice names, wherever their files live, and notes
// the rest (#s7gt4bj). A Go or Swift project runs when its language is named. A TypeScript program runs whole when
// `typescript` is named, and otherwise, when a language it formats is (`json` in a program's root), as a format
// project of its directory, its walk keeping the named languages' files alone (runProjects hands it the rest to leave
// out). The format project of a root no program holds runs when any language it formats is named. What runs as
// something else, or not at all, goes to LeftOut; each language here and not named to LeftOutLanguages; each named
// and not here to NotFound. A run that named no languages changes nothing.
//
// formats is whether the run formats: a run that only type-checks or lints, or leaves formatting out, has no format
// project, so no program becomes one, and a language only a format walk would check is not checked by it.
func (found *discovery) chooseLanguages(choice languageChoice, formats bool) {
	if choice == nil {
		return
	}
	found.Choice = choice
	present := func(known language) bool {
		if known.kind != "" && slices.ContainsFunc(found.Projects, func(project discoveredProject) bool {
			return project.Kind == known.kind
		}) {
			return true
		}
		for _, kinds := range found.FormattableKinds {
			if slices.ContainsFunc(known.extensions, func(extension string) bool { return kinds[extension] > 0 }) {
				return true
			}
		}
		return false
	}
	found.LeftOutLanguages = languageNames(func(known language) bool {
		return !choice.names(known.name) && present(known)
	})
	found.NotFound = languageNames(func(known language) bool { return choice.names(known.name) && !present(known) })

	var running []discoveredProject
	formatsAt := map[string]bool{}
	for _, project := range found.Projects {
		if project.Kind == projectKindFolder {
			formatsAt[project.Directory] = true
		}
	}
	leftOutExtensions := choice.leftOutExtensions()
	for _, project := range found.Projects {
		switch {
		case project.Kind == projectKindFolder && !found.formatsAnythingAt(project, leftOutExtensions):
			found.LeftOut = append(found.LeftOut, project)
		case project.Kind == projectKindFolder || choice.namesKind(project.Kind):
			running = append(running, project)
		case project.Kind == projectKindTypeScriptProgram &&
			formats &&
			found.formatsAnythingAt(project, leftOutExtensions):
			found.LeftOut = append(found.LeftOut, project)
			// One format project a directory: two programs in one directory share its walk.
			if !formatsAt[project.Directory] {
				formatsAt[project.Directory] = true
				running = append(running, discoveredProject{Directory: project.Directory, Kind: projectKindFolder})
			}
		default:
			found.LeftOut = append(found.LeftOut, project)
		}
	}
	found.Projects = running
	found.sortProjects()
}

// formatsAnythingAt reports whether a format project of project's directory would keep any file, those of the
// extensions in leftOutExtensions left out: a file of another kind in its directory or below, outside every other
// TypeScript program's directory, which that program's run formats (formatYield). Asked before Projects is chosen
// from, so every program is still there. A format project with nothing to keep would check nothing, and a run that
// checks nothing fails.
func (found discovery) formatsAnythingAt(project discoveredProject, leftOutExtensions []string) bool {
	yielded := found.formatYield(discoveredProject{Directory: project.Directory, Kind: projectKindFolder})
	for directory, kinds := range found.FormattableKinds {
		if project.Directory != "." && directory != project.Directory && !isBelow(directory, project.Directory) {
			continue
		}
		absolute := filepath.Join(found.Root, filepath.FromSlash(directory))
		if slices.Contains(yielded.Directories, absolute) ||
			yieldsFile(yielded.Directories, filepath.Join(absolute, "file")) {
			continue
		}
		for extension, count := range kinds {
			if count > 0 && !slices.Contains(leftOutExtensions, extension) {
				return true
			}
		}
	}
	return false
}

// everyProject is every project discovery found, those the two flags left out included, for what a run leaves to
// others: a program left out is still where its directory's files belong, so no run above takes them as its own.
func (found discovery) everyProject() []discoveredProject {
	return append(slices.Clone(found.Projects), found.LeftOut...)
}

// formatYield is what a format project's run leaves to others: the directory of every TypeScript program strictly
// below its own, absolute, whose own run formats it, so two runs never write one file. A program the choice left
// out is there too, since a format project of its directory formats what was named of it, if anything was. The
// format project of a root no program holds is below none, so it leaves out every program's directory.
func (found discovery) formatYield(project discoveredProject) projectYield {
	yield := projectYield{}
	for _, other := range found.everyProject() {
		if other.Kind == projectKindTypeScriptProgram && other.Directory != project.Directory &&
			(project.Directory == "." || isBelow(other.Directory, project.Directory)) {
			yield.Directories = append(
				yield.Directories,
				filepath.Join(found.Root, filepath.FromSlash(other.Directory)),
			)
		}
	}
	slices.Sort(yield.Directories)
	// Under a choice alone, where a left-out program's directory can appear beside the program's own: a plain
	// run lists one directory twice when two programs share it, as it always did, so its yield, and its key, are the
	// ones it had (#s7gt4bj).
	if found.Choice != nil {
		yield.Directories = slices.Compact(yield.Directories)
	}
	return yield
}

// swiftYield is what a Swift project's run leaves to others: the directories of the other running Swift
// projects strictly below it, absolute, each checked by its own run. A nested package that runs on its own and
// an Xcode project inside a package's directory are both there, and the run's not-checked notes leave their
// files out, since those runs account for them. A package another run covers is not, since the covering run
// checks its files itself, and found.Projects holds only the projects that run.
//
// A scripts-only root's run also leaves out the Swift files the root's ignorePatterns match, absolute, which its
// walk would otherwise find and check, or name, as discovery never counts them (#75p367n). They are decided here,
// by the matcher discovery counts with, and the child drops each before it reads any. A package's run checks what
// its targets compile whatever the patterns say, as it always has.
func (found discovery) swiftYield(project discoveredProject) projectYield {
	yield := projectYield{}
	for _, other := range found.everyProject() {
		if other.Kind == projectKindSwiftPackage && isBelow(other.Directory, project.Directory) {
			yield.Directories = append(
				yield.Directories,
				filepath.Join(found.Root, filepath.FromSlash(other.Directory)),
			)
		}
	}
	sort.Strings(yield.Directories)
	if project.Directory == "." && found.ScriptsOnlyRoot {
		for _, file := range found.IgnoredSwift {
			yield.Ignored = append(yield.Ignored, filepath.Join(found.Root, filepath.FromSlash(file)))
		}
	}
	return yield
}

// otherTypeScriptProjects is the tsconfig of every TypeScript project that runs but the one at index.
func (found discovery) otherTypeScriptProjects(index int) []string {
	var others []string
	for position, project := range found.Projects {
		if position != index && project.Kind == projectKindTypeScriptProgram {
			others = append(others, found.configurationPath(project))
		}
	}
	return others
}

// configurationPath is the absolute path of a TypeScript project's tsconfig.
func (found discovery) configurationPath(project discoveredProject) string {
	name := project.ConfigurationFile
	if name == "" {
		name = projectMarker
	}
	return filepath.Join(found.Root, filepath.FromSlash(project.Directory), name)
}

// projectAt is the project a referenced tsconfig defines, and whether it lies in the repository discovery
// walked and outside what it never enters: a dependency, build or cache directory, a repository of its
// own, or a marker the root's ignorePatterns refused.
func (found discovery) projectAt(configurationFile string) (discoveredProject, bool) {
	relative, relativePathError := filepath.Rel(found.Root, configurationFile)
	if relativePathError != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return discoveredProject{}, false
	}
	relative = filepath.ToSlash(relative)
	for _, segment := range strings.Split(path.Dir(relative), "/") {
		if neverDescended[segment] {
			return discoveredProject{}, false
		}
	}
	for _, repository := range found.NestedRepositories {
		if isBelow(path.Dir(relative), repository) || path.Dir(relative) == repository {
			return discoveredProject{}, false
		}
	}
	if slices.Contains(found.Refused, relative) {
		return discoveredProject{}, false
	}
	if !isRegularFile(configurationFile) {
		return discoveredProject{}, false
	}
	project := discoveredProject{Directory: path.Dir(relative), Kind: projectKindTypeScriptProgram}
	if name := path.Base(relative); name != projectMarker {
		project.ConfigurationFile = name
	}
	return project, true
}
