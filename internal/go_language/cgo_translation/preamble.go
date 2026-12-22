package cgo_translation

import (
	"go/ast"
	"slices"
)

// importedPath is how a file spells the path of the package that stands for C, and unsafePath that of the one the tool
// imports in its place.
const (
	importedPath = `"C"`
	unsafePath   = `"unsafe"`
)

// IsTranslation is whether file is a translation that took its author's positions (Reposition): its import of "C" is
// then one of unsafe under a blank name, the two at one place, which no file anyone wrote can hold.
func IsTranslation(file *ast.File) bool {
	for _, declaration := range file.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if !isGeneral {
			continue
		}
		for _, specification := range general.Specs {
			if imported, isImport := specification.(*ast.ImportSpec); isImport && standsForC(imported) {
				return true
			}
		}
	}
	return false
}

// standsForC is whether imported is the tool's import in place of one of "C".
func standsForC(imported *ast.ImportSpec) bool {
	return imported.Name != nil && imported.Path.Value == unsafePath && imported.Name.Pos() == imported.Path.Pos()
}

// CommentsInGo are file's comment groups but for its Preambles, which are C: the ones a rule may read as their author's
// words.
func CommentsInGo(file *ast.File) []*ast.CommentGroup {
	preambles := Preambles(file)
	if len(preambles) == 0 {
		return file.Comments
	}
	return slices.DeleteFunc(slices.Clone(file.Comments), func(group *ast.CommentGroup) bool {
		return slices.Contains(preambles, group)
	})
}

// Preambles are the comment groups of file that the cgo tool hands the C compiler: the one right above each import of
// "C", as cmd/cgo finds it, on the import itself or on the declaration that holds it alone. Each is C in Go's comment
// marks, so no rule of ours that reads a comment as prose, or a line as Go, has anything to say of it. file is as its
// author wrote it, or a translation of it.
func Preambles(file *ast.File) []*ast.CommentGroup {
	var preambles []*ast.CommentGroup
	for _, declaration := range file.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if !isGeneral {
			continue
		}
		for _, specification := range general.Specs {
			imported, isImport := specification.(*ast.ImportSpec)
			if !isImport || imported.Path.Value != importedPath && !standsForC(imported) {
				continue
			}
			switch {
			case imported.Doc != nil:
				preambles = append(preambles, imported.Doc)
			case len(general.Specs) == 1 && general.Doc != nil:
				preambles = append(preambles, general.Doc)
			}
		}
	}
	return preambles
}
