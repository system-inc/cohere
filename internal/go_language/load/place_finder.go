package load

import (
	"path/filepath"
	"strings"

	"github.com/system-inc/cohere/internal/go_language/package_walk"
)

// otherPlace is where a module go didn't find a package in would hold it, as far as the folders to it are there.
type otherPlace struct {
	// module is the module's directory.
	module string

	// folders are the ones there now on the way from the module's directory to the package's place. The last of them
	// is the place itself, the one whose go.mod ends the module, or the one the next is missing from, and the module's
	// directory is among them only where it's that last.
	folders []string

	// unseen is the missing folder where the entries of the last of folders wouldn't tell of its making, since go's
	// walk leaves out its name (package_walk.Skips), and empty otherwise.
	unseen string
}

// placeFinder finds where else in the build packages could come to be (otherPlaces), each folder asked of the disk
// once, since many packages lie on the way through the same few (#07sw42x). It holds what it was told, so one serves a
// single gathering of what a listing or a load read and is dropped with it: never kept for the next, nor for the check
// that a kept listing still stands, whose fingerprint reads the folders themselves.
type placeFinder struct {
	modules []folderModule

	// folders are the answers of isFolder, and ends whether a folder holds a go.mod, by path.
	folders map[string]bool
	ends    map[string]bool
}

// asked is answers' answer for path, asked of ask the first time.
//
// Mutates: answers gains path's
func asked(answers map[string]bool, path string, ask func(path string) bool) bool {
	answer, known := answers[path]
	if !known {
		answer = ask(path)
		answers[path] = answer
	}
	return answer
}

// otherPlaces are where else in the build importPath, found in the module owner, could come to be: in each other
// module read from a folder whose path begins it. go looks for a package in the modules whose path begins its import
// path, the main ones and those they require first, and refuses one two of them hold, `ambiguous import: found package
// ... in multiple modules`, or takes the only one it finds first, so a first Go file saved in one of these changes what
// an import of it means though no file or folder of a listed package moves (#xsfay35). It counts a folder below a
// module as the module's only where no go.mod is in it or between the two, so the way there ends at one (go1.27.4's
// cmd/go/internal/modload/import.go, importFromModules and dirInModule).
func (finder *placeFinder) otherPlaces(importPath string, owner string) []otherPlace {
	var places []otherPlace
	for _, module := range finder.modules {
		below, begins := strings.CutPrefix(importPath, module.path)
		if !begins || module.path == owner || below != "" && !strings.HasPrefix(below, "/") {
			continue
		}
		place := otherPlace{module: module.directory}
		reached := module.directory
		for element := range strings.SplitSeq(strings.TrimPrefix(below, "/"), "/") {
			next := filepath.Join(reached, element)
			if element == "" || !asked(finder.folders, next, isFolder) {
				if package_walk.Skips(element) {
					place.unseen = next
				}
				break
			}
			reached = next
			place.folders = append(place.folders, reached)
			if asked(finder.ends, reached, holdsGoMod) {
				break
			}
		}
		if reached == module.directory {
			place.folders = append(place.folders, reached)
		}
		places = append(places, place)
	}
	return places
}

// holdsGoMod reports whether directory holds a go.mod, which starts a module there.
func holdsGoMod(directory string) bool {
	return exists(filepath.Join(directory, "go.mod"))
}
