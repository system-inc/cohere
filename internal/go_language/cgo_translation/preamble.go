package cgo_translation

import "go/ast"

// importedPath is how a file spells the path of the package that stands for C.
const importedPath = `"C"`

// Preambles are the comment groups of file, as written, that the cgo tool hands the C compiler: the one right above each
// import of "C", as cmd/cgo finds it, on the import itself or on the declaration that holds it alone. Each is C in Go's
// comment marks, so no rule of ours that reads a comment as prose, or a line as Go, has anything to say of it. A
// translation has none, since it imports no "C".
func Preambles(file *ast.File) []*ast.CommentGroup {
	var preambles []*ast.CommentGroup
	for _, declaration := range file.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if !isGeneral {
			continue
		}
		for _, specification := range general.Specs {
			imported, isImport := specification.(*ast.ImportSpec)
			if !isImport || imported.Path.Value != importedPath {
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
