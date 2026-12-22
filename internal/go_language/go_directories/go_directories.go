// Package go_directories is what a directory below a Go module's own is to that module, and which of its files go
// reads as source, as go's walk of ./... decides them (#4ppk9h8). It imports only the standard library and reads no
// disk itself: a caller hands it the facts it needs from the tree, whether a directory holds an entry, and for
// IsPackageFolder a directory's files and a module's `ignore` directives, so the Go side's census and the driver ask
// the operating system and a TypeScript rule asks its program's file system, and they read one decision rather than
// copies of it.
package go_directories

import (
	"path"
	"strings"
)

// Role is what a directory below a module's own is to the module, as go sees it.
type Role string

const (
	// NotPartOfModule is a directory go's walk never enters, nor anything below it.
	NotPartOfModule Role = "NotPartOfModule"
	// RepositoryOfItsOwn is a directory with a `.git` of its own and no go.mod, a checked-out submodule or a clone:
	// go reads its packages as the module's.
	RepositoryOfItsOwn Role = "RepositoryOfItsOwn"
	// PartOfModule is any other directory: its packages are the module's.
	PartOfModule Role = "PartOfModule"
)

// moduleFile marks a module's root, and repositoryMarker a repository's.
const (
	moduleFile       = "go.mod"
	repositoryMarker = ".git"
)

// fixtureFolder is the directory name go's walk never enters, where every Go repository keeps its fixtures.
const fixtureFolder = "testdata"

// vendorFolder holds vendored packages, its own files a package ./... matches and nothing below it.
const vendorFolder = "vendor"

// RoleOf is what a directory below a module's own is to it, as go sees it, the directory named by its slash-separated
// path relative to the module. Testdata, a directory whose name starts with `.` or `_`, one below a `vendor`
// directory, one an `ignore` directive names, and one with a go.mod of its own are NotPartOfModule, and the walk never
// enters them. A directory with a `.git` of its own and no go.mod, a checked-out submodule or a clone, is
// RepositoryOfItsOwn: go reads its packages as the module's, so its files are counted, and no ignore file of the
// module's governs them. It is found by its `.git` rather than by the index's gitlinks, which only a go.work root
// reads. A submodule never checked out is an empty directory, with nothing to count. Any other directory is
// PartOfModule. holds reports whether the directory holds an entry of the name it is handed, and is asked only for
// go.mod and `.git`, in that order, and only once the names above have not decided.
//
// A `vendor` directory's own files are a package ./... matches, which go keeps for historical reasons, and nothing
// below it is, so the walk stops one level in (go 1.27, cmd/go/internal/modload/search.go).
func RoleOf(moduleRelative string, directives []string, holds func(name string) bool) Role {
	name := path.Base(moduleRelative)
	if name == fixtureFolder || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
		return NotPartOfModule
	}
	if path.Base(path.Dir(moduleRelative)) == vendorFolder || IgnoredByDirective(moduleRelative, directives) {
		return NotPartOfModule
	}
	if holds(moduleFile) {
		return NotPartOfModule
	}
	if holds(repositoryMarker) {
		return RepositoryOfItsOwn
	}
	return PartOfModule
}

// ReadsSource reports whether go reads a file of a package's directory as Go source: a `.go` file whose name does not
// start with `_` or `.`, which go/build's matchFile drops before it even lists one as ignored.
func ReadsSource(name string) bool {
	return strings.HasSuffix(name, ".go") && isRead(name)
}

// ReadsAssembly reports whether go reads a file of a package's directory as Go assembly: a `.s` file whose name does
// not start with `_` or `.`. A `.S` or `.sx` file is the C compiler's, never Go's assembler's.
func ReadsAssembly(name string) bool {
	return strings.HasSuffix(name, ".s") && isRead(name)
}

// foreignExtensions are the extensions of the files beside a package's Go that go hands to another compiler, as
// go/build's fileListForExt lists them: C, C++, Objective-C, their headers, Fortran, `SWIG`, and the assembly the C
// compiler preprocesses. A `.s` file is Go assembly (ReadsAssembly), and a `.syso` file is an object, with no lines.
var foreignExtensions = map[string]bool{
	".c": true, ".cc": true, ".cpp": true, ".cxx": true, ".m": true,
	".h": true, ".hh": true, ".hpp": true, ".hxx": true,
	".f": true, ".F": true, ".for": true, ".f90": true,
	".S": true, ".sx": true,
	".swig": true, ".swigcxx": true,
}

// ReadsForeign reports whether go lists a file of a package's directory for another language's compiler
// (foreignExtensions), reading of it only the comments that open it, for its build lines.
func ReadsForeign(name string) bool {
	return foreignExtensions[path.Ext(name)] && isRead(name)
}

// isRead is whether go reads a file of name at all, whatever it holds.
func isRead(name string) bool {
	return !strings.HasPrefix(name, "_") && !strings.HasPrefix(name, ".")
}

// IgnoredByDirective reports whether a directory, relative to its module, is one an `ignore` directive names or is
// inside one, as go matches them (cmd/go/internal/search, IgnorePatterns): a path starting `./` is anchored at the
// module's root, and any other names that path at any depth.
func IgnoredByDirective(moduleRelative string, directives []string) bool {
	directory := "/" + strings.Trim(moduleRelative, "/") + "/"
	for _, directive := range directives {
		directivePath, anchored := strings.CutPrefix(directive, "./")
		pattern := "/" + strings.Trim(directivePath, "/") + "/"
		if (anchored && strings.HasPrefix(directory, pattern)) || (!anchored && strings.Contains(directory, pattern)) {
			return true
		}
	}
	return false
}
