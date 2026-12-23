package rule

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// FileNamesIdentifierHolding is whether a file's code spells an identifier that holds part, `ExactTypeOf` for
// `ExactType`, or a string that does, since an import or export may write one in place of a name. A comment that says
// it is no answer, so the answer rests on the file's syntax alone and a rule keyed on shapes may ask it of any file
// (TypeReachShapes).
//
// A name is read as it is spelled and never as it decodes, so one written with an escape, `Exact\u0054ype`, is none.
// That is what lets the file's text rule it out first, which spares walking every file of a program: a token's spelling
// is in the text, so a text without part has no such token, whatever a comment beside it says.
func FileNamesIdentifierHolding(sourceFile *ast.SourceFile, part string) bool {
	if !strings.Contains(sourceFile.Text(), part) {
		return false
	}
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier || node.Kind == ast.KindStringLiteral {
			spelled := TokenRange(sourceFile, node)
			if strings.Contains(sourceFile.Text()[spelled.Pos():spelled.End()], part) {
				return true
			}
		}
		return node.ForEachChild(visit)
	}
	return sourceFile.AsNode().ForEachChild(visit)
}
