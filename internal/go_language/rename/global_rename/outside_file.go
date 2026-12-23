package global_rename

import "go/ast"

// outsideFile is what one file outside the load holds, enough to tell whether it can see a package-level name
// and whether its only spellings of that name are declarations of its own.
type outsideFile struct {
	filename    string
	directory   string
	packageName string
	imports     map[string]bool
	// dotImports holds each package whose exported names are among the file's own.
	dotImports map[string]bool
	// declarations maps a name to the identifiers of the file's top-level declarations of it, by kind.
	declarations map[string][]outsideDeclaration
	// spellings counts each name's identifiers in the file, declarations included.
	spellings map[string]int
	// wanted holds each name an interface written in the file gives a method, and methods each name a method declared
	// in it has.
	wanted  map[string]bool
	methods map[string]bool
	// receivers holds each type the file declares a method of.
	receivers map[string]bool
	// embedding holds each type the file declares as a struct that embeds one that may be the workspace's.
	embedding map[string]bool
	// isJoining is whether the methods of a struct in the file come from more than one type, one that may be the
	// workspace's among them, so the nearest of a name is the one it gives.
	isJoining bool
	// why is what keeps the file out of the load, as a clause.
	why string
	// isBroken is whether it does not parse, so nothing says what it spells or imports.
	isBroken bool
}

// outsideDeclaration is one top-level declaration in a file outside the load.
type outsideDeclaration struct {
	kind   string
	offset int
	doc    *ast.CommentGroup
}
