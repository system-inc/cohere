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
	source := sourceFile.Text()
	braces := emptyJsxChildAround(sourceFile.AsNode(), directive.Position)
	isAbove := directive.Kind == suppression.KindNextLine
	if braces == nil || isAbove && !isBeforeComment(source, braces) {
		if !isAbove {
			reach.readBefore(directive.Position)
		}
		reach.readAfter(directive.End)
		return reach
	}
	if isAbove {
		// The code is behind the other comment, which formatting gives the line this one covers.
	} else if sibling := siblingOf(source, braces, -1); sibling != nil {
		reach.beforeAnchor = scanner.SkipTrivia(source, braces.Pos())
		reach.before = append(reach.before, core.NewTextRange(scanner.SkipTrivia(source, sibling.Pos()), sibling.End()))
	} else {
		reach.readBefore(scanner.SkipTrivia(source, firstOfComments(source, braces).Pos()))
	}
	if sibling := siblingOf(source, braces, 1); sibling != nil {
		reach.afterStart = braces.End()
		reach.after = append(reach.after, core.NewTextRange(scanner.SkipTrivia(source, sibling.Pos()), sibling.End()))
	}
	return reach
}

// siblingOf is the nearest child of a JSX element to braces, one of its children, in the direction of step, past
// blanks, the `{' '}` that formatting writes for a space where it breaks a line, and other comments in braces. So a
// comment in braces has the element it stood beside, though formatting gives each a line of its own.
func siblingOf(source string, braces *ast.Node, step int) *ast.Node {
	children := braces.Parent.Children().Nodes
	for place := slices.Index(children, braces) + step; place >= 0 && place < len(children); place += step {
		child := children[place]
		if isJsxBlank(source, child) || isEmptyJsxExpression(child) {
			continue
		}
		return child
	}
	return nil
}

// isBeforeComment is whether another comment in braces comes after braces, with nothing but blanks between them.
func isBeforeComment(source string, braces *ast.Node) bool {
	children := braces.Parent.Children().Nodes
	for _, child := range children[slices.Index(children, braces)+1:] {
		if !isJsxBlank(source, child) {
			return isEmptyJsxExpression(child)
		}
	}
	return false
}

// firstOfComments is the first of the comments in braces that braces is among, with nothing but blanks between them.
func firstOfComments(source string, braces *ast.Node) *ast.Node {
	first := braces
	children := braces.Parent.Children().Nodes
	for _, child := range slices.Backward(children[:slices.Index(children, braces)]) {
		if isEmptyJsxExpression(child) {
			first = child
		} else if !isJsxBlank(source, child) {
			break
		}
	}
	return first
}

// isJsxBlank is whether a child of a JSX element is only blanks, or the `{' '}` that formatting writes for one.
func isJsxBlank(source string, child *ast.Node) bool {
	return child.Kind == ast.KindJsxText && strings.Trim(source[child.Pos():child.End()], jsxBlanks) == "" ||
		child.Kind == ast.KindJsxExpression && source[child.Pos():child.End()] == "{' '}"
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
	first := reach.pastComments(end)
	for first < len(source) && reach.index.LineOf(first) < reach.directive.StartLine {
		first = reach.pastComments(first + 1)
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
	end := reach.beforeComments(start)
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

// pastComments is the first place from position on that is no blank and in no comment.
func (reach *statementReach) pastComments(position int) int {
	source := reach.sourceFile.Text()
	place := position
	for place < len(source) {
		if size := text.WhitespaceSize(source, place); size > 0 {
			place += size
			continue
		}
		next := slices.IndexFunc(reach.comments(), func(comment comment_ranges.Range) bool {
			return comment.Start == place
		})
		if next < 0 {
			break
		}
		place = reach.comments()[next].End
	}
	return place
}

// beforeComments is the end of the code in front of position, past blanks and comments.
func (reach *statementReach) beforeComments(position int) int {
	source := reach.sourceFile.Text()
	end := len(strings.TrimRightFunc(source[:position], text.IsWhitespace))
	for _, comment := range slices.Backward(reach.comments()) {
		if comment.End == end {
			end = len(strings.TrimRightFunc(source[:comment.Start], text.IsWhitespace))
		}
	}
	return end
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
