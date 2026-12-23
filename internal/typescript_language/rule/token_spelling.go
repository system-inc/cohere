package rule

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

// TokenSpelling is node as its file spells it, each token a space apart, with no comment and none of the file's own
// spacing. Empty for a node of no file.
//
// So it rests on the file's syntax alone, and a rule on shapes may ask it of a node any file declares
// (TypeReachShapes), to compare two declarations or to name one, where the file's text would bring in a comment beside
// it that no key holds.
//
// A template, a regular expression, a string and the text inside an element are taken whole from the parse, and only
// what stands between them is scanned. A scanner alone can't tell where one of them begins, which takes a parser: it
// reads the quote in `/'/` as a string, and a template's closing backtick as another's opening, and runs on through
// the comments after it.
func TokenSpelling(node *ast.Node) string {
	sourceFile := ast.GetSourceFileOfNode(node)
	if sourceFile == nil {
		return ""
	}
	span := TokenRange(sourceFile, node)
	var tokens []string
	position := span.Pos()
	scanTo := func(end int) {
		if position >= end {
			return
		}
		// The scanner stands on the token at its start when it is made, so that one is read before it moves on.
		tokenScanner := scanner.GetScannerForSourceFile(sourceFile, position)
		for tokenScanner.Token() != ast.KindEndOfFile && tokenScanner.TokenStart() < end {
			tokens = append(tokens, tokenScanner.TokenText())
			tokenScanner.Scan()
		}
	}
	for _, literal := range literalsWithin(node) {
		literalSpan := TokenRange(sourceFile, literal)
		// The spacing alone between two elements is an element's text too, and no token.
		if literalSpan.Pos() < literalSpan.End() {
			scanTo(literalSpan.Pos())
			tokens = append(tokens, sourceFile.Text()[literalSpan.Pos():literalSpan.End()])
			position = literalSpan.End()
		}
	}
	scanTo(span.End())
	return strings.Join(tokens, " ")
}

// literalsWithin is each literal of node a scanner alone can't read, in the order the file has them.
func literalsWithin(node *ast.Node) []*ast.Node {
	switch node.Kind {
	case ast.KindTemplateHead,
		ast.KindTemplateMiddle,
		ast.KindTemplateTail,
		ast.KindNoSubstitutionTemplateLiteral,
		ast.KindRegularExpressionLiteral,
		ast.KindStringLiteral,
		ast.KindJsxText:
		return []*ast.Node{node}
	}
	var literals []*ast.Node
	node.ForEachChild(func(child *ast.Node) bool {
		// One made from a doc comment sits inside that comment, which is no token.
		if child.Flags&ast.NodeFlagsReparsed == 0 {
			literals = append(literals, literalsWithin(child)...)
		}
		return false
	})
	return literals
}
