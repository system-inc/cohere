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
		reach.beforeAnchor = scanner.SkipTrivia(source, braces.Pos())
		reach.before = append(reach.before, core.NewTextRange(scanner.SkipTrivia(source, sibling.Pos()), sibling.End()))
	} else {
		reach.readBefore(scanner.SkipTrivia(source, braces.Pos()))
	}
	if sibling := siblingOf(source, braces, 1); sibling != nil {
		reach.afterStart = braces.End()
		reach.after = append(reach.after, core.NewTextRange(scanner.SkipTrivia(source, sibling.Pos()), sibling.End()))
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
		start := scanner.SkipTrivia(source, node.Pos())
		if start < first || reach.index.LineOf(start) != reach.directive.StartLine {
			return node.ForEachChild(visit)
		}
		reach.after = append(reach.after, core.NewTextRange(start, node.End()))
		startsAtFirst = startsAtFirst || start == first
		return false
	}
	reach.sourceFile.AsNode().ForEachChild(visit)
	if startsAtFirst {
		return
	}
	if statement := reach.statementAround(first); statement != nil {
		reach.after = append(reach.after, core.NewTextRange(first, statement.End()))
	}
}

// readBefore reads the code of the covered line in front of start, the comment's: the outermost statement, element,
// property or argument that ends there, and where none does, as after an opening brace, the statement so far.
//
// Formatting gives a comment behind an opening brace, bracket or tag a line of its own, the first inside. A comment for
// its own line has nothing to cover there, so one that stands there is read as if it stood behind what opened.
func (reach *statementReach) readBefore(start int) {
	source := reach.sourceFile.Text()
	reach.beforeAnchor = start
	end := len(strings.TrimRightFunc(source[:start], text.IsWhitespace))
	if end == 0 {
		return
	}
	if reach.index.LineOf(end-1) != reach.directive.StartLine {
		// Braces with no element in front of them are the first child of theirs, whose opening tag ends here.
		if isFirstChild := source[start] == '{'; isFirstChild || strings.ContainsRune("{[(", rune(source[end-1])) {
			reach.before = append(reach.before, core.NewTextRange(reach.headOf(end-1), start))
		}
		return
	}
	endBeforeSign := len(strings.TrimRightFunc(strings.TrimRight(source[:end], ",;"), text.IsWhitespace))
	var ended *ast.Node
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.End() == end || node.End() == endBeforeSign {
			ended = node
			return true
		}
		return node.ForEachChild(visit)
	}
	reach.sourceFile.AsNode().ForEachChild(visit)
	if ended == nil {
		ended = reach.statementAround(end - 1)
	}
	if ended != nil {
		reach.before = append(reach.before, core.NewTextRange(scanner.SkipTrivia(source, ended.Pos()), start))
	}
}

// statementAround is the innermost statement, class member or JSX element that position is in, other than a block,
// which is part of the statement it belongs to.
func (reach *statementReach) statementAround(position int) *ast.Node {
	var around *ast.Node
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if position < node.Pos() || position >= node.End() {
			return false
		}
		if ast.IsStatement(node) && !ast.IsBlock(node) || ast.IsClassElement(node) || ast.IsJsxElement(node) ||
			ast.IsJsxSelfClosingElement(node) {
			around = node
		}
		return node.ForEachChild(visit)
	}
	reach.sourceFile.AsNode().ForEachChild(visit)
	return around
}

// headOf is where the code begins that opens a block or a list at position: the start of its statement, class member,
// property, array element or JSX element, each of which has a line of its own once formatted, or the end of the block
// before it, as for an `else`.
func (reach *statementReach) headOf(position int) int {
	source := reach.sourceFile.Text()
	head := position
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if position < node.Pos() || position >= node.End() {
			if ast.IsBlock(node) && node.End() <= position {
				head = node.End()
			}
			return false
		}
		if ast.IsStatement(node) && !ast.IsBlock(node) || ast.IsClassElement(node) ||
			ast.IsObjectLiteralElement(node) || ast.IsArrayLiteralExpression(node.Parent) ||
			ast.IsJsxElement(node) || ast.IsJsxExpression(node) {
			head = scanner.SkipTrivia(source, node.Pos())
		}
		return node.ForEachChild(visit)
	}
	reach.sourceFile.AsNode().ForEachChild(visit)
	return head
}

// isAmongElements is whether a comment on a line of its own above position's would stand among the children of a JSX
// element, where only one in braces is a comment: whether that line begins in an element's text.
func isAmongElements(sourceFile *ast.SourceFile, position int) bool {
	lineBreak := strings.LastIndexByte(sourceFile.Text()[:position], '\n')
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if lineBreak < node.Pos() || lineBreak >= node.End() {
			return false
		}
		return node.Kind == ast.KindJsxText || node.ForEachChild(visit)
	}
	return sourceFile.AsNode().ForEachChild(visit)
}
