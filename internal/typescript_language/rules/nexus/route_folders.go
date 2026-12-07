package nexus

import (
	"path"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// routeHandlerFileNames are the files that make an App Router folder a route handler, whose folder's name is the URL
// segment the handler answers at.
var routeHandlerFileNames = []string{"route.ts", "route.tsx"}

// routeFolders is what one program's file system says of the directories
// nexus/consistency-require-kebab-case-folder-name asks about: whether each directly holds a route handler, decided
// once for the run however many files and workers ask.
type routeFolders struct {
	fileSystem vfs.FS

	mutex sync.Mutex
	holds map[string]bool
}

// routeFoldersByProgram holds the folders decided for one program, keyed on the program's identity, so the next run's
// program starts a fresh set rather than reading this one's, as goPackageFoldersByProgram does.
var routeFoldersByProgram struct {
	sync.Mutex
	program rule.ProgramIdentity
	folders *routeFolders
}

// routeFoldersOf is program's routeFolders, made on the first ask in this program.
func routeFoldersOf(program rule.Program) *routeFolders {
	routeFoldersByProgram.Lock()
	defer routeFoldersByProgram.Unlock()
	if routeFoldersByProgram.folders == nil || routeFoldersByProgram.program != program.Identity() {
		routeFoldersByProgram.program = program.Identity()
		routeFoldersByProgram.folders = &routeFolders{fileSystem: program.FileSystem(), holds: map[string]bool{}}
	}
	return routeFoldersByProgram.folders
}

// holdsRouteHandler reports whether directory, absolute and slash-separated, directly holds a route handler file
// (routeHandlerFileNames).
func (folders *routeFolders) holdsRouteHandler(directory string) bool {
	folders.mutex.Lock()
	decided, known := folders.holds[directory]
	folders.mutex.Unlock()
	if known {
		return decided
	}
	decided = false
	for _, fileName := range routeHandlerFileNames {
		if folders.fileSystem.FileExists(tspath.RootedFilePath(path.Join(directory, fileName))) {
			decided = true
			break
		}
	}
	folders.mutex.Lock()
	folders.holds[directory] = decided
	folders.mutex.Unlock()
	return decided
}

// routeHandlerReader is how the kebab-case folder rule asks whether a directory directly holds a route handler: through
// the program's file system, and never with no program, as a harness that parses a file alone hands none, so no folder
// holds one then.
func routeHandlerReader(program rule.Program) func(directory string) bool {
	if program == nil {
		return func(string) bool { return false }
	}
	return routeFoldersOf(program).holdsRouteHandler
}
