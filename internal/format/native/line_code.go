package native

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/format/printing"
	ecmascripttext "github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comment_ranges"
)

// lineCode answers what a line of a file holds besides comments.
type lineCode struct {
	// text is the file's text with a space for each byte of its comments, their line breaks kept, and for the braces of
	// a JSX child that holds nothing else, `{/* words */}`, which are no code either.
	text string
	// arrowStarts are where its arrow functions start, since TypeScript reports one that doesn't fit at its `(`.
	arrowStarts []int
}

func codeOf(sourceFile *ast.SourceFile, comments []comment_ranges.Range) lineCode {
	text := []byte(sourceFile.Text())
	blank := func(start int, end int) {
		for index := start; index < end; index++ {
			if text[index] != '\n' && text[index] != '\r' {
				text[index] = ' '
			}
		}
	}
	for _, comment := range comments {
		blank(comment.Start, comment.End)
	}
	var code lineCode
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		start := scanner.SkipTrivia(sourceFile.Text(), node.Pos())
		switch {
		case ast.IsArrowFunction(node):
			code.arrowStarts = append(code.arrowStarts, start)
		case node.Kind == ast.KindJsxExpression && node.AsJsxExpression().Expression == nil:
			blank(start, node.End())
		}
		return node.ForEachChild(visit)
	}
	visit(sourceFile.AsNode())
	code.text = string(text)
	return code
}

// isEmpty is whether the line from start to end holds nothing but comments and blanks.
func (code lineCode) isEmpty(start int, end int) bool {
	line := strings.TrimRight(code.text[start:end], "\r\n\u2028\u2029")
	return printing.SkipBlanks(line, 0, false) == len(line)
}

// canHoldError is whether TypeScript could report a type error on the line from start to end: it names something, or
// opens an object, an array, an element or an arrow function. A line that starts by closing what lines above it opened,
// as `) {` does, or holds operators alone, can't.
func (code lineCode) canHoldError(start int, end int) bool {
	line := ecmascripttext.TrimWhitespace(code.text[start:end])
	if strings.Trim(line, "{}()[]<>,;:?|&=!+-*/%^~.@ \t") != "" {
		return true
	}
	return !strings.HasPrefix(line, ")") && !strings.HasPrefix(line, "}") && !strings.HasPrefix(line, "]") &&
		strings.ContainsAny(line, "{[<") ||
		slices.ContainsFunc(code.arrowStarts, func(arrow int) bool { return start <= arrow && arrow < end })
}
