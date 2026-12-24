package program

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// OwnImports is how the types of a program's own files reach one another. A library's file and a bundled lib are left
// out on both sides, as is an import that resolves to nothing. It holds paths alone, so it outlives the program.
type OwnImports struct {
	// Of is what each file imports, a type's import and a re-export among them, in the order it names them.
	Of map[tspath.PathKey][]tspath.PathKey
	// Everywhere is the files that can change another's types without being imported
	// (program_facts.DeclaresBeyondItsImports), as one that declares a global can.
	Everywhere []tspath.PathKey
}

// ThatSee is each file whose types can rest on one of files, and whether that is every file, as it is once one of them
// can change another's types without being imported. A file sees itself, what it imports, and what that imports.
func (imports *OwnImports) ThatSee(files []tspath.PathKey) (map[tspath.PathKey]bool, bool) {
	importers := map[tspath.PathKey][]tspath.PathKey{}
	for importer, imported := range imports.Of {
		for _, pathKey := range imported {
			importers[pathKey] = append(importers[pathKey], importer)
		}
	}
	see := map[tspath.PathKey]bool{}
	next := slices.Clone(files)
	for len(next) > 0 {
		pathKey := next[len(next)-1]
		next = next[:len(next)-1]
		if !see[pathKey] {
			see[pathKey] = true
			next = append(next, importers[pathKey]...)
		}
	}
	return see, slices.ContainsFunc(imports.Everywhere, func(pathKey tspath.PathKey) bool { return see[pathKey] })
}
