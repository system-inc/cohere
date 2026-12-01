package front_door

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// Ownership is how a repository with many TypeScript programs gets one report with each file in it once
// (#wvgxtey). Discovery finds every tsconfig.json; this reads each one and decides three things.
//
//   - A solution root, a tsconfig that includes no file and references others (`files: []` plus
//     references, as `tsc --init` monorepos and Vite's template write it), is not a project: there is
//     nothing in it to check. The tsconfigs it references are, whatever they are named, so they join the
//     projects found, which is how Vite's tsconfig.app.json and tsconfig.node.json are checked.
//   - Each file belongs to the nearest tsconfig that includes it: of the projects whose tsconfig includes
//     it, the deepest whose directory holds the file; if none holds it, the one whose directory shares the
//     longest path with it; ties in discovery order. That is the editor's rule, since TypeScript's
//     language server opens a file under the nearest tsconfig.json up its directory chain that includes
//     it, so cohere and the editor judge a file by the same options. The other projects that include it
//     yield it: it stays in their programs, where their type questions still need it, and they neither
//     lint it nor report its diagnostics. A project left with no file of its own is not run.
//   - Formatting goes by directory: a project's format walk leaves out the directories of the projects
//     below it, whose own runs format them, so two runs never write one file.
//   - A tsconfig that cannot be read still claims the files under its directory, by that rule, though what
//     it includes is unknown. An enclosing tsconfig would otherwise judge them in its own program, where
//     their imports and options are not theirs, and every type-aware rule floods: 85,000 findings in each of
//     two copies of a project whose base was missing, at ahra's root (#0xg4y8w). Its own run fails naming
//     the load error, which is the verdict those files get.
//
// One TypeScript project reads nothing: there is nothing to share, and the run keeps the cost it had.

// projectYieldVariable names the file that tells a project's run what it yields. See projectYield.
const projectYieldVariable = "COHERE_PROJECT_YIELD"

// ownership is what reading the TypeScript projects decided, for the report and for each child.
type ownership struct {
	// Solutions are the solution roots, by label: found, and not run.
	Solutions []string

	// Yielding are projects left with no file of their own, by label: found, and not run.
	Yielding []string

	// Yields are what each project's run leaves to others, by label. A project with nothing to leave has
	// no entry.
	Yields map[string]projectYield

	// Unloaded are projects whose tsconfig could not be read, by label, each with how many files other
	// tsconfigs include that it claimed by directory: no run judges them, and its own fails naming why.
	Unloaded map[string]int

	// SharedDirectory are projects whose directory an earlier project's run already keeps its cache in, by
	// label. They run with the cache off: one cache table per directory, and two programs over one table
	// would replay each other's records.
	SharedDirectory map[string]bool

	// Reads are the running TypeScript projects' tsconfigs as this read them, by label, kept for a run that names
	// paths to give each one to its owner by the rule above (named_owners.go) without reading them again. Nil when
	// nothing was read: no TypeScript project, or one with no references.
	Reads map[string]projectConfigRead
}

// resolveOwnership reads every TypeScript project's tsconfig, follows references, drops solution roots and
// projects left with nothing, and decides what each remaining project yields. found.Projects is rewritten
// to the projects that run.
//
// Mutates: found the caller runs the projects found holds, so its list becomes the ones that run here
func resolveOwnership(found *discovery) (ownership, error) {
	decided := ownership{
		Yields:          map[string]projectYield{},
		Unloaded:        map[string]int{},
		SharedDirectory: map[string]bool{},
	}
	typeScript := 0
	for _, project := range found.Projects {
		if project.Kind == projectKindTypeScriptProgram {
			typeScript++
		}
	}
	if typeScript == 0 {
		return decided, nil
	}
	if typeScript == 1 {
		// One program shares nothing, so only a reference can change what runs: a solution root, or a
		// tsconfig that points at one discovery's walk did not find. Reading a tsconfig is milliseconds, and
		// a byte search keeps ahra's run from paying even that.
		for _, project := range found.Projects {
			if project.Kind == projectKindTypeScriptProgram && !mentionsReferences(found.configurationPath(project)) {
				return decided, nil
			}
		}
	}

	reads := readProjectConfigs(*found, found.Projects)
	known := map[string]bool{}
	for _, project := range found.Projects {
		if project.Kind == projectKindTypeScriptProgram {
			known[found.configurationPath(project)] = true
		}
	}
	// The references, followed to the end: each one discovery did not find is a project of its own, in the
	// repository and outside what discovery never enters.
	for queue := found.Projects; len(queue) > 0; {
		var added []discoveredProject
		for _, project := range queue {
			read, isRead := reads[found.configurationPath(project)]
			if project.Kind != projectKindTypeScriptProgram || !isRead || read.readError != nil {
				continue
			}
			for _, reference := range read.configuration.References {
				if known[reference] {
					continue
				}
				known[reference] = true
				referenced, inside := found.projectAt(reference)
				if !inside {
					continue
				}
				added = append(added, referenced)
			}
		}
		for configurationFile, read := range readProjectConfigs(*found, added) {
			reads[configurationFile] = read
		}
		found.Projects = append(found.Projects, added...)
		queue = added
	}
	found.sortProjects()

	// Solution roots: nothing to check, and their references are projects now.
	running := found.Projects[:0:0]
	for _, project := range found.Projects {
		if read, isRead := reads[found.configurationPath(
			project,
		)]; project.Kind == projectKindTypeScriptProgram && isRead && read.readError == nil &&
			len(read.configuration.FileNames) == 0 && len(read.configuration.References) > 0 {
			decided.Solutions = append(decided.Solutions, projectLabel(project))
			continue
		}
		running = append(running, project)
	}
	found.Projects = running

	// Each file to the nearest tsconfig that includes it.
	includers := map[string][]int{}
	for index, project := range found.Projects {
		read, isRead := reads[found.configurationPath(project)]
		if project.Kind != projectKindTypeScriptProgram || !isRead || read.readError != nil {
			continue
		}
		for _, fileName := range read.configuration.FileNames {
			includers[fileName] = append(includers[fileName], index)
		}
	}
	// A tsconfig that cannot be read includes, as far as anyone can tell, every file under its directory.
	// See Ownership.
	var unloaded []int
	for index, project := range found.Projects {
		if read, isRead := reads[found.configurationPath(
			project,
		)]; project.Kind == projectKindTypeScriptProgram && isRead && read.readError != nil {
			unloaded = append(unloaded, index)
		}
	}
	for fileName, indexes := range includers {
		directory := slashDirectoryOf(*found, fileName)
		for _, index := range unloaded {
			if holdsDirectory(found.Projects[index].Directory, directory) {
				indexes = append(indexes, index)
			}
		}
		includers[fileName] = indexes
	}
	yielded := make([][]string, len(found.Projects))
	for fileName, indexes := range includers {
		if len(indexes) < 2 {
			continue
		}
		owner := nearestIncluder(*found, fileName, indexes)
		if slices.Contains(unloaded, owner) {
			decided.Unloaded[projectLabel(found.Projects[owner])]++
		}
		for _, index := range indexes {
			if index != owner {
				yielded[index] = append(yielded[index], fileName)
			}
		}
	}

	running = found.Projects[:0:0]
	var runningYields [][]string
	for index, project := range found.Projects {
		read, isRead := reads[found.configurationPath(project)]
		if isRead &&
			read.readError == nil &&
			len(read.configuration.FileNames) > 0 &&
			len(yielded[index]) == len(read.configuration.FileNames) {
			decided.Yielding = append(decided.Yielding, projectLabel(project))
			continue
		}
		running = append(running, project)
		runningYields = append(runningYields, yielded[index])
	}
	found.Projects = running

	// What each running project yields, files and format directories, and which share a directory.
	cacheDirectories := map[string]bool{}
	for index, project := range found.Projects {
		if project.Kind != projectKindTypeScriptProgram {
			continue
		}
		yield := projectYield{Files: runningYields[index]}
		directory := filepath.Join(found.Root, filepath.FromSlash(project.Directory))
		if cacheDirectories[directory] {
			decided.SharedDirectory[projectLabel(project)] = true
			yield.Directories = []string{directory}
		} else {
			cacheDirectories[directory] = true
			for _, other := range found.Projects {
				if other.Kind == projectKindTypeScriptProgram && isBelow(other.Directory, project.Directory) {
					yield.Directories = append(
						yield.Directories,
						filepath.Join(found.Root, filepath.FromSlash(other.Directory)),
					)
				}
			}
		}
		if len(yield.Files) > 0 || len(yield.Directories) > 0 {
			sort.Strings(yield.Files)
			sort.Strings(yield.Directories)
			decided.Yields[projectLabel(project)] = yield
		}
	}
	decided.Reads = map[string]projectConfigRead{}
	for _, project := range found.Projects {
		if read, isRead := reads[found.configurationPath(
			project,
		)]; isRead && project.Kind == projectKindTypeScriptProgram {
			decided.Reads[projectLabel(project)] = read
		}
	}
	return decided, nil
}

// projectConfigRead is one tsconfig read, or why it could not be: a project whose tsconfig cannot be read
// still runs, and its own run reports what is wrong with it.
type projectConfigRead struct {
	configuration program.ProjectConfiguration
	readError     error
}

// readProjectConfigs reads the TypeScript projects' tsconfigs, several at once, by absolute path.
func readProjectConfigs(found discovery, projects []discoveredProject) map[string]projectConfigRead {
	reads := map[string]projectConfigRead{}
	var lock sync.Mutex
	var group sync.WaitGroup
	reading := make(chan struct{}, discoveryParallelism)
	for _, project := range projects {
		if project.Kind != projectKindTypeScriptProgram {
			continue
		}
		configurationFile := found.configurationPath(project)
		group.Add(1)
		go func() {
			defer group.Done()
			reading <- struct{}{}
			configuration, readProjectConfigurationError := program.ReadProjectConfiguration(configurationFile)
			<-reading
			lock.Lock()
			reads[configurationFile] = projectConfigRead{
				configuration: configuration,
				readError:     readProjectConfigurationError,
			}
			lock.Unlock()
		}()
	}
	group.Wait()
	return reads
}

// nearestIncluder is which of the projects that include a file owns it. See Ownership.
func nearestIncluder(found discovery, fileName string, indexes []int) int {
	relative, relativePathError := filepath.Rel(found.Root, fileName)
	if relativePathError != nil {
		return indexes[0]
	}
	fileDirectory := path.Dir(filepath.ToSlash(relative))
	owner, ownerHolds, ownerShared := indexes[0], false, -1
	for _, index := range indexes {
		directory := found.Projects[index].Directory
		holds := holdsDirectory(directory, fileDirectory)
		shared := sharedSegments(fileDirectory, directory)
		switch {
		case holds && !ownerHolds, holds == ownerHolds && shared > ownerShared:
			owner, ownerHolds, ownerShared = index, holds, shared
		}
	}
	return owner
}

// slashDirectoryOf is a file's directory, slash-separated and relative to the root, or "" when the file
// lies outside it.
func slashDirectoryOf(found discovery, fileName string) string {
	relative, relativePathError := filepath.Rel(found.Root, fileName)
	if relativePathError != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return ""
	}
	return path.Dir(filepath.ToSlash(relative))
}

// holdsDirectory reports whether a project's slash directory is another slash directory or lies above it,
// the root holding every directory in the repository and "", one outside it, held by none.
func holdsDirectory(project string, directory string) bool {
	if directory == "" {
		return false
	}
	return project == "." || directory == project || isBelow(directory, project)
}

// isBelow reports whether one slash directory, relative to the root, is strictly inside another.
func isBelow(directory string, ancestor string) bool {
	if directory == ancestor || directory == "." {
		return false
	}
	return ancestor == "." || strings.HasPrefix(directory, ancestor+"/")
}

// sharedSegments counts the leading path segments two slash directories share, the root counting as none.
func sharedSegments(left string, right string) int {
	if left == "." || right == "." {
		return 0
	}
	leftSegments, rightSegments := strings.Split(left, "/"), strings.Split(right, "/")
	shared := 0
	for shared < len(leftSegments) && shared < len(rightSegments) && leftSegments[shared] == rightSegments[shared] {
		shared++
	}
	return shared
}

// mentionsReferences reports whether a tsconfig's text could hold project references: a byte search, so a
// false positive costs one read and a false negative is impossible.
func mentionsReferences(configurationFile string) bool {
	contents, readError := os.ReadFile(configurationFile)
	return readError != nil || bytes.Contains(contents, []byte(`"references"`))
}

// writeProjectYield writes what one project yields to a file of its own for its run to read, and returns
// the path, or "" when it yields nothing.
func writeProjectYield(yield projectYield, directory string) (string, error) {
	if len(yield.Files) == 0 && len(yield.Directories) == 0 && len(yield.LeftOutExtensions) == 0 {
		return "", nil
	}
	encoded, encodeError := json.Marshal(yield)
	if encodeError != nil {
		return "", encodeError
	}
	file, temporaryFileError := os.CreateTemp(directory, "yield-*.json")
	if temporaryFileError != nil {
		return "", temporaryFileError
	}
	if _, writeError := file.Write(encoded); writeError != nil {
		_ = file.Close() // Ignored: the write's error is the one returned.
		return "", writeError
	}
	// The close is the write's last chance to fail, and a yield file that did not land would leave the project's
	// run reading less than it yields.
	if closeError := file.Close(); closeError != nil {
		return "", closeError
	}
	return file.Name(), nil
}

// readProjectYield is what the run yields, read from the file its parent named in the run's environment, and empty
// for any run that is not one project of several. The run reads it once, through invocation.yield.
func readProjectYield(invocation *cohereInvocation) (projectYield, error) {
	yieldFile := invocation.environmentValue(projectYieldVariable)
	if yieldFile == "" {
		return projectYield{}, nil
	}
	contents, readError := os.ReadFile(yieldFile)
	if readError != nil {
		return projectYield{}, fmt.Errorf("reading what this project yields to the others: %w", readError)
	}
	var yield projectYield
	if decodeError := json.Unmarshal(contents, &yield); decodeError != nil {
		return projectYield{}, fmt.Errorf(
			"reading what this project yields to the others, %s: %w",
			yieldFile,
			decodeError,
		)
	}
	return yield, nil
}

// nestedProjectsLayer is the format walk's count of files it left to the projects below it.
const nestedProjectsLayer = "nearer projects"

// leftOutLanguagesLayer is the format walk's count of files in languages the two flags did not name (#s7gt4bj).
const leftOutLanguagesLayer = "kinds --languages and --formats left out"

// withoutYieldedDirectories is a format walk less the files under the directories this run yields, each the
// run of the project there formats, and less the files in languages the two flags did not name, each counted under
// the layer that says why. A walk the run leaves nothing out of is returned as it is.
func withoutYieldedDirectories(
	invocation *cohereInvocation,
	enumeration format_files.Enumeration,
) format_files.Enumeration {
	yield, yieldError := invocation.yield()
	if yieldError != nil {
		return enumeration
	}
	leftOut := yield.LeftOutExtensions
	if len(leftOut) == 0 {
		leftOut = invocation.namedRunLeftOutExtensions
	}
	if len(yield.Directories) == 0 && len(leftOut) == 0 {
		return enumeration
	}
	if enumeration.IgnoredByLayer == nil {
		enumeration.IgnoredByLayer = map[string]int{}
	}
	keep := func(fileNames []string) []string {
		kept := fileNames[:0:0]
		for _, fileName := range fileNames {
			switch {
			case yieldsFile(yield.Directories, fileName):
				enumeration.IgnoredByLayer[nestedProjectsLayer]++
			case leavesOutFile(leftOut, fileName):
				enumeration.IgnoredByLayer[leftOutLanguagesLayer]++
			default:
				kept = append(kept, fileName)
			}
		}
		return kept
	}
	enumeration.Files = keep(enumeration.Files)
	enumeration.Adamic = keep(enumeration.Adamic)
	return enumeration
}

// yieldsFile reports whether a file lies in one of the yielded directories, or is one of them.
func yieldsFile(directories []string, fileName string) bool {
	cleanFileName := filepath.Clean(fileName)
	for _, directory := range directories {
		if strings.HasPrefix(cleanFileName, directory+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// projectYieldFingerprint names what this run yields, for the run cache's key: empty when it yields
// nothing, so a run that is not one of several keeps the key it had.
func projectYieldFingerprint(invocation *cohereInvocation) string {
	yield, yieldError := invocation.yield()
	if yieldError != nil ||
		(len(yield.Files) == 0 && len(yield.Directories) == 0 && len(yield.LeftOutExtensions) == 0) {
		return ""
	}
	// Ignored: a projectYield is three lists of strings, which always encode.
	encoded, _ := json.Marshal(yield)
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:])
}
