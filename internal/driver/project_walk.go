package driver

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// projectWalk is one walk of the tree below root, looking for the projects it holds (walkProjects). Its directories are
// read in parallel, and lock guards what they find: every field from found down.
type projectWalk struct {
	root           string
	ignorePatterns []string
	// keptForTypes is whether the type check still reads a file ignorePatterns match, by its path relative to root, and
	// nil keeps none.
	keptForTypes func(string) bool
	// repository is the root's own, a submodule's when the root is inside one.
	repository string

	group sync.WaitGroup
	// reading holds a place for each directory being read.
	reading chan struct{}

	lock        sync.Mutex
	found       discovery
	ignoreTally *settings_file.IgnoreTally
	firstError  error
	workspaces  []string
	// swiftFiles counts the .swift files in each directory that holds any, by directory relative to root, and
	// typeScriptFiles the TypeScript ones.
	swiftFiles       map[string]int
	typeScriptFiles  map[string]int
	adamicCandidates map[string][]string
	// xcodeCandidates are the directories that could be an Xcode project's root, relative to root. The claim after the
	// walk decides which are projects.
	xcodeCandidates map[string]bool
	// folders are every entered directory whose name the folder check reports, outermost or not, and covered the
	// directories holding a file the run covers, tracked or untracked and not ignored, which decide which of them are
	// part of the project (keptFolders).
	folders []folderFinding
	covered map[string]bool
	// testsFolders are the files each folder named `tests` holds directly, by the folder relative to root, judged once
	// the walk ends (testsFileFindingsOf).
	testsFolders map[string][]string
	// plainFolderSettings are the settings files the walk found below the root, absolute: each is refused.
	plainFolderSettings []string
}

// fromRepository is a path relative to root as the repository's ignore files name it.
func (walk *projectWalk) fromRepository(relative string) string {
	// Ignored: repository is root or a directory above it, both absolute, and Rel fails only between paths
	// with no relative way from one to the other.
	inRepository, _ := filepath.Rel(walk.repository, filepath.Join(walk.root, relative))
	inRepository = filepath.ToSlash(inRepository)
	if inRepository == "." {
		return ""
	}
	return inRepository
}

// fail keeps the first error met, which is the walk's.
func (walk *projectWalk) fail(sourceError error) {
	walk.lock.Lock()
	defer walk.lock.Unlock()
	if walk.firstError == nil {
		walk.firstError = sourceError
	}
}

// visit reads one directory. Below the root, a directory holding a .git is a repository of its own and
// is counted, not entered; its listing says so, which spares a stat per directory. Anything else is
// entered, scope taking that directory's .gitignore, and searched.
func (walk *projectWalk) visit(relative string, scope ignoreScope) {
	defer walk.group.Done()
	walk.reading <- struct{}{}
	entries, readDirectoryError := os.ReadDir(filepath.Join(walk.root, relative))
	<-walk.reading
	if readDirectoryError != nil {
		walk.fail(fmt.Errorf("reading %s: %w", filepath.Join(walk.root, relative), readDirectoryError))
		return
	}
	walk.found.Listings.Add(filepath.Join(walk.root, relative), entries)

	names := map[string]bool{}
	for _, entry := range entries {
		if entry.Name() == ".git" && relative != "." {
			// Counted though not searched for projects: see countIgnoredBelow.
			nestedTally := walk.ignoreTally.Fresh()
			if len(walk.ignorePatterns) > 0 && !walk.ignoreTally.TakesWhole(relative) {
				if countError := countIgnoredBelow(
					walk.root,
					relative,
					entries,
					nestedTally,
					walk.found.Listings,
				); countError != nil {
					walk.fail(countError)
					return
				}
			}
			walk.lock.Lock()
			walk.ignoreTally.Add(nestedTally)
			if entry.IsDir() {
				walk.found.NestedRepositories = append(walk.found.NestedRepositories, relative)
			} else {
				// A submodule is part of the program above it and is checked there, its drift
				// reported read-only, as it always was; it is not a project of its own to find.
				walk.found.Submodules++
			}
			walk.lock.Unlock()
			return
		}
		if !entry.IsDir() {
			names[entry.Name()] = true
		}
	}
	// After the check above, since a repository of its own is counted where its parent lists it and its
	// entries are never this walk's to consider, its name among them.
	folder, offending := judgeFolder(relative, walk.ignoreTally.TakesWhole)
	directoryTally := walk.ignoreTally.Fresh()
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
		if directoryScope, enterError = scope.Enter(walk.fromRepository(relative)); enterError != nil {
			walk.fail(enterError)
			return
		}
	}
	// The folder check's second judgment, every file directly in a `tests` folder named in PascalCase
	// (judgeTestsFile), read from this listing once the walk knows which `tests` folders Next serves as routes
	// (discoveryTestsRoutes): a file .gitignore or the root's ignorePatterns leave out is no more judged than one
	// in an ignored folder is. A `tests` folder Go's build reads as a package is Go's to name, whole
	// (isGoPackageFolder).
	var testsFolderNames []string
	if path.Base(relative) == source_name.TestsFolder && !isGoPackageFolder(filepath.Join(walk.root, relative)) {
		for _, entry := range entries {
			filePath := path.Join(relative, entry.Name())
			if entry.IsDir() || directoryScope.Ignored(walk.fromRepository(filePath), false) ||
				settings_file.MatchAny(walk.ignorePatterns, filePath) {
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
			if names[name] && !directoryScope.Ignored(walk.fromRepository(settingsPath), false) &&
				!settings_file.MatchAny(walk.ignorePatterns, settingsPath) {
				walk.lock.Lock()
				walk.plainFolderSettings = append(walk.plainFolderSettings,
					filepath.Join(walk.root, filepath.FromSlash(settingsPath)))
				walk.lock.Unlock()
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
			!directoryScope.Ignored(walk.fromRepository(path.Join(relative, entry.Name())), false) {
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
		if directoryScope.Ignored(walk.fromRepository(filePath), false) {
			continue
		}
		ignoredByPatterns := settings_file.MatchAny(walk.ignorePatterns, filePath)
		if ignoredByPatterns {
			if isSwift {
				ignoredSwift = append(ignoredSwift, filePath)
			}
			if walk.keptForTypes == nil || !walk.keptForTypes(filePath) {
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
	walk.lock.Lock()
	walk.ignoreTally.Add(directoryTally)
	for name, count := range directoryDefaults {
		walk.found.DefaultMatched[name] += count
	}
	walk.found.Walked = append(walk.found.Walked, filepath.Join(walk.root, relative))
	if swiftFileCount > 0 {
		walk.swiftFiles[relative] = swiftFileCount
	}
	if typeScriptFileCount > 0 {
		walk.typeScriptFiles[relative] = typeScriptFileCount
	}
	if len(adamicFiles) > 0 {
		walk.adamicCandidates[relative] = adamicFiles
	}
	walk.found.IgnoredSwift = append(walk.found.IgnoredSwift, ignoredSwift...)
	if formattableCount > 0 {
		walk.found.Formattable[relative] = formattableCount
	}
	if len(formattableKinds) > 0 {
		walk.found.FormattableKinds[relative] = formattableKinds
	}
	if offending {
		walk.folders = append(walk.folders, folder)
	}
	if len(testsFolderNames) > 0 {
		walk.testsFolders[relative] = testsFolderNames
	}
	if holdsCoveredFile {
		walk.covered[relative] = true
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
		if settings_file.MatchAny(walk.ignorePatterns, markerPath) {
			walk.found.Refused = append(walk.found.Refused, markerPath)
			continue
		}
		walk.found.Projects = append(walk.found.Projects, discoveredProject{Directory: relative, Kind: marker.kind})
		if marker.name == goWorkspaceMarker {
			workspaceHere = true
			walk.workspaces = append(walk.workspaces, relative)
		}
	}
	if marker := xcodeMarker(entries, names); marker != "" {
		markerPath := path.Join(relative, marker)
		if settings_file.MatchAny(walk.ignorePatterns, markerPath) {
			walk.found.Refused = append(walk.found.Refused, markerPath)
		} else {
			walk.xcodeCandidates[relative] = true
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
				walk.found.NeverDescended++
			}
			continue
		}
		if directoryScope.Ignored(walk.fromRepository(child), true) {
			walk.found.Ignored++
			continue
		}
		candidates = append(candidates, child)
	}
	walk.lock.Unlock()

	for _, child := range candidates {
		walk.group.Add(1)
		go walk.visit(child, directoryScope)
	}
}
