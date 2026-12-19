package go_directories

import (
	"path"
	"slices"
	"strings"
)

// Tree is what IsPackageFolder reads of a tree, each path absolute and slash-separated: the names of the files a
// directory holds, whether a path names an entry, and the `ignore` directives of the go.mod at a module's root. A
// TypeScript rule answers from its program's file system and the driver's discovery from the operating system, so the
// two read one decision.
type Tree interface {
	// Files are the names of the files directly in directory.
	Files(directory string) []string
	// Holds reports whether a file or a directory sits at path.
	Holds(path string) bool
	// IgnoreDirectives are the paths the go.mod at moduleRoot names in `ignore` directives.
	IgnoreDirectives(moduleRoot string) []string
}

// IsPackageFolder reports whether directory, absolute and slash-separated, is a Go package's folder, as the Go side's
// census finds one: it holds a file go reads as source (ReadsSource), and it is in the module of the nearest go.mod at
// or above it, through no directory that module's walk leaves out (RoleOf). The nearest go.mod is the module's, as go
// decides which module a directory is in, so a module nested inside another owns its own folders. A folder whose Go
// files sit in no module is no package of any.
//
// A package's folder is Go's build's to name, and its files Go's idiom's: the TypeScript folder rules and the driver's
// folder check leave it to cohere's Go side, which judges Go's names.
func IsPackageFolder(tree Tree, directory string) bool {
	if !slices.ContainsFunc(tree.Files(directory), ReadsSource) {
		return false
	}
	moduleRoot, inModule := nearestModuleRoot(tree, directory)
	if !inModule {
		return false
	}
	if moduleRoot == directory {
		return true
	}
	directives := tree.IgnoreDirectives(moduleRoot)
	moduleRelative := strings.TrimPrefix(directory, strings.TrimSuffix(moduleRoot, "/")+"/")
	// Each directory from the module's root down to this one, as the census's walk enters them: one the walk never
	// enters holds no package of the module, nor does anything below it.
	for end := 0; end >= 0; {
		next := strings.IndexByte(moduleRelative[end:], '/')
		entered := moduleRelative
		if next >= 0 {
			entered = moduleRelative[:end+next]
			end += next + 1
		} else {
			end = -1
		}
		role := RoleOf(entered, directives, func(name string) bool {
			return tree.Holds(path.Join(moduleRoot, entered, name))
		})
		if role == NotPartOfModule {
			return false
		}
	}
	return true
}

// nearestModuleRoot is the nearest directory at or above directory that holds a go.mod, and false when none does.
func nearestModuleRoot(tree Tree, directory string) (string, bool) {
	for current := directory; ; {
		if tree.Holds(path.Join(current, moduleFile)) {
			return current, true
		}
		// The file system's root is its own parent, and a drive's letter alone has a parent of ".".
		parent := path.Dir(current)
		if parent == current || parent == "." {
			return "", false
		}
		current = parent
	}
}
