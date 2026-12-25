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
	// before is the code in front of the comment and after the code behind it, each with the place to measure from:
	// where the comment begins, and where the code behind it does, or for a comment in JSX braces where those end.
	before, after            []core.TextRange
	beforeAnchor, afterStart int
	// comments is every comment of the file, read once for all of its reaches.
	comments func() []comment_ranges.Range
}

// newStatementReach reads what directive stands on: for a comment above its line, the code of that line, and for one on
// its line, the code on each side of it. It stands on nothing where that is no code, or only the end of something, and
// then it reaches nothing.
func newStatementReach(
	sourceFile *ast.SourceFile,
	index *suppression.Index,
	directive *suppression.Directive,
	comments func() []comment_ranges.Range,
) *statementReach {
	reach := &statementReach{sourceFile: sourceFile, index: index, directive: directive, comments: comments}
	if directive.Kind == suppression.KindNextLine {
		reach.readAfter(directive.End)
		return reach
	}
	braces := emptyJsxChildAround(sourceFile.AsNode(), directive.Position)
	if braces == nil {
		reach.readBefore(directive.Position)
		reach.readAfter(directive.End)
		return reach
	}
	source := sourceFile.Text()
	if sibling := siblingOf(source, braces, -1); sibling != nil {
		reach.beforeAnchor = firstTokenOf(source, braces)
		reach.before = append(reach.before, core.NewTextRange(firstTokenOf(source, sibling), sibling.End()))
	} else {
		reach.readBefore(firstTokenOf(source, braces))
	}
	if sibling := siblingOf(source, braces, 1); sibling != nil {
		reach.afterStart = braces.End()
		reach.after = append(reach.after, core.NewTextRange(firstTokenOf(source, sibling), sibling.End()))
	}
	return reach
}

// siblingOf is the nearest child of a JSX element to braces, one of its children, in the direction of step, past blanks
// and the `{' '}` that formatting writes for a space where it breaks a line. So a comment in braces has the element it
// stood beside, though formatting gives each a line of its own.
func siblingOf(source string, braces *ast.Node, step int) *ast.Node {
	children := braces.Parent.Children().Nodes
	for place := slices.Index(children, braces) + step; place >= 0 && place < len(children); place += step {
		child := children[place]
		if child.Kind == ast.KindJsxText && strings.Trim(source[child.Pos():child.End()], jsxBlanks) == "" ||
			child.Kind == ast.KindJsxExpression && source[child.Pos():child.End()] == "{' '}" {
			continue
		}
		return child
	}
	return nil
}

// holds is whether the code at position may have shared the comment's line: it is in what the comment stands on, on
// another line, and nothing between the two says they were ever apart. A blank line does, since formatting adds none.
// So does a comment that ends its line, and more code than one line holds.
func (reach *statementReach) holds(position int) bool {
	line := reach.index.LineOf(position)
	spans, from, to := reach.after, reach.afterStart, position
	if line < reach.directive.StartLine {
		spans, from, to = reach.before, position, reach.beforeAnchor
	}
	isInside := line != reach.directive.StartLine && slices.ContainsFunc(spans, func(span core.TextRange) bool {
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

// readAfter reads the code of the covered line behind end, the comment's: the outermost statements, elements,
// properties or arguments that start there, and where it opens with a word or a sign in the middle of a statement, such
// as `else` or `.then`, the rest of that statement.
func (reach *statementReach) readAfter(end int) {
	source := reach.sourceFile.Text()
	first := end
	for first < len(source) && reach.index.LineOf(first) <= reach.directive.StartLine {
		if reach.index.LineOf(first) == reach.directive.StartLine && text.WhitespaceSize(source, first) == 0 {
			break
		}
		first++
	}
	if first >= len(source) || reach.index.LineOf(first) != reach.directive.StartLine {
		return
	}
	reach.afterStart = first
	startsAtFirst := false
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		start := firstTokenOf(source, node)
		line := reach.index.LineOf(start)
		switch {
		case node.Flags&ast.NodeFlagsReparsed != 0 || node.End() <= first || start >= node.End():
		case node.Kind != ast.KindSourceFile && line == reach.directive.StartLine && start >= first:
			reach.after = append(reach.after, core.NewTextRange(start, node.End()))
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
		reach.after = append(reach.after, core.NewTextRange(first, statement.End()))
	}
}

// readBefore reads the code of the covered line in front of start, the comment's: the outermost statement, element,
// property or argument that ends there, and where none does, as after an opening brace, the statement so far.
func (reach *statementReach) readBefore(start int) {
	source := reach.sourceFile.Text()
	reach.beforeAnchor = start
	end := len(strings.TrimRightFunc(source[:start], text.IsWhitespace))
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
		reach.before = append(reach.before, core.NewTextRange(firstTokenOf(source, ended), start))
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
