package program

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

// surroundings is what a line written into a file would stand in, which decides how a comment is written there.
type surroundings int

const (
	// surroundedByCode takes a comment as it is.
	surroundedByCode surroundings = iota
	// surroundedByElements is beside an element of a page, where only a comment in braces is one.
	surroundedByElements
	// surroundedByText is inside a string or a template, or between two lines of words in an element, where a comment
	// takes out the space between them.
	surroundedByText
)

// surroundingsAbove is what a line written above position's would stand in.
func surroundingsAbove(sourceFile *ast.SourceFile, position int) surroundings {
	source := sourceFile.Text()
	lineBreak := strings.LastIndexByte(source[:position], '\n')
	found := surroundedByCode
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if lineBreak < node.Pos() || lineBreak >= node.End() {
			return false
		}
		switch node.Kind {
		case ast.KindJsxText:
			found = surroundedByText
			if strings.Trim(source[node.Pos():lineBreak], jsxBlanks) == "" ||
				strings.Trim(source[lineBreak:node.End()], jsxBlanks) == "" {
				found = surroundedByElements
			}
		case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral, ast.KindTemplateHead,
			ast.KindTemplateMiddle, ast.KindTemplateTail:
			if lineBreak >= scanner.SkipTrivia(source, node.Pos()) {
				found = surroundedByText
			}
		}
		return node.ForEachChild(visit)
	}
	sourceFile.AsNode().ForEachChild(visit)
	return found
}
