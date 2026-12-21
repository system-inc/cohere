package nexus

import (
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/system-inc/cohere/internal/settings/workerd"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/module_roots"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// environmentEnteredFirstEntry is how one judged entry enters: its message, the module the fix writes, and every
// module its first import may name.
type environmentEnteredFirstEntry struct {
	messageId string
	module    string
	accepted  []string
}

// environmentEnteredFirstProgram is what the rule reads of one program beyond a file: whether its Nexus has each
// Enter module, and which of its folders under an app directory hold a layout.
type environmentEnteredFirstProgram struct {
	projectRoot   string
	caseSensitive bool
	// nextEnters and workerEnters are whether the program's `paths` map EnterBuildEnvironment, and
	// EnterCloudflareWorkerEnvironment, to a file in the program.
	nextEnters   bool
	workerEnters bool
	// layoutFolders are the folders, each read from the project root, that hold a layout under an app directory.
	layoutFolders map[string]bool
	// layouts are those layouts' file names, sorted, for the fingerprint.
	layouts []string
}

// environmentEnteredFirstCache holds the run's program as the rule reads it, built the first time a file or the
// fingerprint asks, for the reason noLoadTimeWorkEntriesCache gives.
var environmentEnteredFirstCache struct {
	sync.Mutex
	program rule.ProgramIdentity
	read    *environmentEnteredFirstProgram
}

// environmentEnteredFirstProgramFor is program as the rule reads it, read once a run.
func environmentEnteredFirstProgramFor(program rule.Program) *environmentEnteredFirstProgram {
	environmentEnteredFirstCache.Lock()
	defer environmentEnteredFirstCache.Unlock()
	if environmentEnteredFirstCache.read != nil && environmentEnteredFirstCache.program == program.Identity() {
		return environmentEnteredFirstCache.read
	}
	read := &environmentEnteredFirstProgram{
		projectRoot:   rule.ProjectRoot(program),
		caseSensitive: program.UseCaseSensitiveFileNames(),
		nextEnters:    mapped_module.ProgramHas(program, enterBuildEnvironmentModule),
		workerEnters:  mapped_module.ProgramHas(program, enterCloudflareWorkerEnvironmentModule),
		layoutFolders: map[string]bool{},
	}
	for _, file := range program.SourceFiles() {
		if file == nil || file.IsDeclarationFile {
			continue
		}
		fileName := file.FileName().AsString()
		fromRoot := rule.PathFromRoot(read.projectRoot, fileName)
		if environmentEnteredFirstStem(fromRoot) == next_js.LayoutBaseName &&
			module_roots.WithinRouteDirectory(fromRoot) {
			read.layoutFolders[path.Dir(fromRoot)] = true
			read.layouts = append(read.layouts, fileName)
		}
	}
	slices.Sort(read.layouts)
	environmentEnteredFirstCache.program = program.Identity()
	environmentEnteredFirstCache.read = read
	return read
}

// entryOf is how the file enters when the rule judges it, and false for a file that is no entry it judges, or one
// whose program's Nexus lacks the Enter module the entry would import.
func (program *environmentEnteredFirstProgram) entryOf(
	fileName string,
	options rule.Given[WorkersOptions],
) (environmentEnteredFirstEntry, bool) {
	if program.workerEnters && program.isWorkerMain(fileName, options) {
		return environmentEnteredFirstEntry{
			messageId: environmentEnteredFirstWorkerMain,
			module:    enterCloudflareWorkerEnvironmentModule,
			accepted:  []string{enterCloudflareWorkerEnvironmentModule},
		}, true
	}
	if !program.nextEnters {
		return environmentEnteredFirstEntry{}, false
	}
	nextEntry := environmentEnteredFirstEntry{
		messageId: environmentEnteredFirstNextEntry,
		module:    enterBuildEnvironmentModule,
		accepted:  []string{enterBuildEnvironmentModule},
	}
	fromRoot := rule.PathFromRoot(program.projectRoot, fileName)
	if fromRoot == "" {
		return environmentEnteredFirstEntry{}, false
	}
	stem := environmentEnteredFirstStem(fromRoot)
	folders := strings.Split(strings.Trim(path.Dir(fromRoot), "/"), "/")
	if folders[0] == "" {
		folders = nil
	}
	switch next_js.ProjectEntryAt(stem, folders) {
	case next_js.BrowserEntry:
		nextEntry.accepted = append(nextEntry.accepted, enterWebBrowserEnvironmentModule)
		return nextEntry, true
	case next_js.ServerEntry:
		return nextEntry, next_js.IsRequestEntryName(stem)
	}
	if !module_roots.WithinRouteDirectory(fromRoot) {
		return environmentEnteredFirstEntry{}, false
	}
	if next_js.IsOwnRouteModule(stem) || (stem == next_js.LayoutBaseName && program.isRootLayout(fromRoot)) {
		return nextEntry, true
	}
	return environmentEnteredFirstEntry{}, false
}

// isWorkerMain says whether the file is a `main` one of the run's wrangler configs names.
func (program *environmentEnteredFirstProgram) isWorkerMain(fileName string, options rule.Given[WorkersOptions]) bool {
	settings, configured := options.Read()
	if !configured {
		return false
	}
	return slices.ContainsFunc(settings.Workers, func(worker workerd.Worker) bool {
		return worker.Entry == fileName || (!program.caseSensitive && strings.EqualFold(worker.Entry, fileName))
	})
}

// isRootLayout says whether the layout at fromRoot, read from the project root, has no layout in a folder between it
// and its app directory: each folder above its own that module_roots.WithinRouteDirectory reads as within the app
// directory, the app directory itself the last of them.
func (program *environmentEnteredFirstProgram) isRootLayout(fromRoot string) bool {
	folder := path.Dir(fromRoot)
	for {
		parent := path.Dir(folder)
		if parent == folder || !module_roots.WithinRouteDirectory(parent) {
			return true
		}
		if program.layoutFolders[parent] {
			return false
		}
		folder = parent
	}
}

// environmentEnteredFirstStem is a path's base name without its extension.
func environmentEnteredFirstStem(fromRoot string) string {
	base := path.Base(fromRoot)
	if index := strings.LastIndex(base, "."); index > 0 {
		return base[:index]
	}
	return base
}
