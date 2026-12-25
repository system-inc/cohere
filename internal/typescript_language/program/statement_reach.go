package program

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comment_ranges"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
)

// oneLineMost is how many columns of code may have stood on one line before it was formatted: twice the default line
// width, since the lines that get broken up are the ones over it.
const oneLineMost = 240

// statementReach is the code a one-line disable comment may have shared a line with before formatting broke that line
// up: what the comment stands on, as far as it can have been one line.
type statementReach struct {
	sourceFile *ast.SourceFile
	index      *suppression.Index
	directive  *suppression.Directive
	// spans is the code the comment stands on, and anchor the place in it nearest the comment that is on the covered
	// line: its first token for a comment above the code, and for one after the code where the comment begins.
	spans  []core.TextRange
	anchor int
	// comments is every comment of the file, read once for all of its reaches.
	comments func() []comment_ranges.Range
}

// newStatementReach reads what directive stands on. It stands on nothing when its line holds no code, or only the end
// of something, and then it reaches nothing.
func newStatementReach(
	sourceFile *ast.SourceFile,
	index *suppression.Index,
	directive *suppression.Directive,
	comments func() []comment_ranges.Range,
) *statementReach {
	reach := &statementReach{sourceFile: sourceFile, index: index, directive: directive, comments: comments}
	if directive.Kind == suppression.KindNextLine {
		reach.readBelow()
	} else {
		reach.readBefore()
	}
	return reach
}

// holds is whether the code at position may have shared the covered line: it is in what the comment stands on, on
// another line, and nothing between the two says they were ever apart. A blank line does, since formatting adds none.
// So does a comment that ends its line, and more code than one line holds.
func (reach *statementReach) holds(position int) bool {
	line := reach.index.LineOf(position)
	from, to := reach.anchor, position
	if reach.directive.Kind == suppression.KindNextLine {
		if line <= reach.directive.EndLine {
			return false
		}
	} else {
		if line >= reach.directive.StartLine {
			return false
		}
		from, to = position, reach.anchor
	}
	isInside := slices.ContainsFunc(reach.spans, func(span core.TextRange) bool {
		return position >= span.Pos() && position < span.End()
	})
	return isInside && fitsOneLine(reach.sourceFile.Text()[from:to]) &&
		!slices.ContainsFunc(reach.comments(), func(comment comment_ranges.Range) bool {
			return comment.Start >= from && comment.End <= to && (!comment.IsBlock ||
				strings.Contains(reach.sourceFile.Text()[comment.Start:comment.End], "\n"))
		})
}

// fitsOneLine is whether code has no blank line in it and is short enough for one line, its line breaks and indents
// counted as a space each.
func fitsOneLine(code string) bool {
	columns, breaks := 0, 0
	isAfterBlank := false
	for _, character := range code {
		if text.IsWhitespace(character) {
			if character == '\n' {
				breaks++
			}
			if !isAfterBlank {
				columns++
			}
			isAfterBlank = true
		} else {
			breaks, isAfterBlank = 0, false
			columns++
		}
		if breaks > 1 || columns > oneLineMost {
			return false
		}
	}
	return true
}

// readBelow reads the code of the line under the comment: the outermost statements, elements, properties or arguments
// that start on it, and where it opens with a word or a sign in the middle of a statement, such as `else` or `.then`,
// the rest of that statement.
func (reach *statementReach) readBelow() {
	source := reach.sourceFile.Text()
	first := reach.directive.End
	for first < len(source) && reach.index.LineOf(first) <= reach.directive.StartLine {
		if reach.index.LineOf(first) == reach.directive.StartLine && text.WhitespaceSize(source, first) == 0 {
			break
		}
		first++
	}
	if first >= len(source) || reach.index.LineOf(first) != reach.directive.StartLine {
		return
	}
	reach.anchor = first
	startsAtFirst := false
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		start := firstTokenOf(source, node)
		line := reach.index.LineOf(start)
		switch {
		case node.Flags&ast.NodeFlagsReparsed != 0 || node.End() <= first || start >= node.End():
		case node.Kind != ast.KindSourceFile && line == reach.directive.StartLine && start >= first:
			reach.spans = append(reach.spans, core.NewTextRange(start, node.End()))
			startsAtFirst = startsAtFirst || start == first
		case line <= reach.directive.StartLine:
			node.ForEachChild(visit)
		}
		return false
	}
	visit(reach.sourceFile.AsNode())
	opening := source[first:]
	if startsAtFirst || strings.ContainsRune(")}]>", rune(opening[0])) ||
		strings.HasPrefix(opening, "</") || strings.HasPrefix(opening, "/>") {
		return
	}
	if statement := reach.statementAround(first); statement != nil {
		reach.spans = append(reach.spans, core.NewTextRange(first, statement.End()))
	}
}

// readBefore reads the code in front of the comment on its line: the outermost statement, element, property or argument
// that ends there, and where none does, as after an opening brace, the statement so far.
func (reach *statementReach) readBefore() {
	source := reach.sourceFile.Text()
	reach.anchor = reach.directive.Position
	if braces := emptyJsxChildAround(reach.sourceFile.AsNode(), reach.directive.Position); braces != nil {
		reach.anchor = firstTokenOf(source, braces)
	}
	end := len(strings.TrimRightFunc(source[:reach.anchor], text.IsWhitespace))
	if end == 0 || reach.index.LineOf(end-1) != reach.directive.StartLine {
		return
	}
	endBeforeSign := len(strings.TrimRightFunc(strings.TrimRight(source[:end], ",;"), text.IsWhitespace))
	var ended *ast.Node
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		switch {
		case node.Flags&ast.NodeFlagsReparsed != 0 || node.End() < endBeforeSign || node.Pos() >= end:
		case node.End() == end || node.End() == endBeforeSign:
			ended = node
			return true
		default:
			return node.ForEachChild(visit)
		}
		return false
	}
	reach.sourceFile.AsNode().ForEachChild(visit)
	if ended == nil {
		ended = reach.statementAround(end - 1)
	}
	if ended != nil {
		reach.spans = append(reach.spans, core.NewTextRange(firstTokenOf(source, ended), reach.anchor))
	}
}

// statementAround is the innermost statement or class member that position is in, other than a block, which is part of
// the one it belongs to.
func (reach *statementReach) statementAround(position int) *ast.Node {
	var around *ast.Node
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Flags&ast.NodeFlagsReparsed != 0 || position < node.Pos() || position >= node.End() {
			return false
		}
		if ast.IsStatement(node) && !ast.IsBlock(node) || ast.IsClassElement(node) {
			around = node
		}
		node.ForEachChild(visit)
		return true
	}
	reach.sourceFile.AsNode().ForEachChild(visit)
	return around
}

// firstTokenOf is where node's first token begins, or the first word of a JSX element's text, whose blanks are part of
// it.
func firstTokenOf(source string, node *ast.Node) int {
	if node.Kind != ast.KindJsxText {
		return scanner.SkipTrivia(source, node.Pos())
	}
	return node.End() - len(strings.TrimLeftFunc(source[node.Pos():node.End()], text.IsWhitespace))
}
