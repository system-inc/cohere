package program

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
)

// jsxBlanks is the characters that show as nothing in JSX text around a line break.
const jsxBlanks = " \t\r\n"

// deadDirectiveRemoval works out how each directive of a file that keeps no name is taken out. One alone on its line
// takes the line along, so no blank line stays where it was, unless that would make another comment silence a line it
// doesn't silence now. A directive is asked about after every one above it.
type deadDirectiveRemoval struct {
	sourceFile *ast.SourceFile
	index      *suppression.Index
	// wholeLinesFrom is, for each directive whose lines go, by its place in the index, where the lines that go with it
	// start: its own, or those of the first of the dead directives right above it.
	wholeLinesFrom map[int]int
}

// fixOf is the repair that takes out the directive at directiveIndex, or none, and then which of TypeScript's own
// comments above keeps it from having one.
//
// A `disable-next-line` above it silences the line it is on. If that one is dead too, both go in this repair, never
// this one alone, since the other would then silence the code below. If that one stays, this one leaves its line blank,
// and so does each dead one under it.
func (removal *deadDirectiveRemoval) fixOf(directiveIndex int) (fixes []rule.Fix, blockedBy string) {
	directives := removal.index.Directives()
	directive := directives[directiveIndex]
	source := removal.sourceFile.Text()
	start, end := removal.withBraces(directive.Position, directive.End)
	if blockedBy = removal.typeScriptDirectiveFreed(start, end); blockedBy != "" {
		return nil, blockedBy
	}
	inPlace := []rule.Fix{{
		Range: core.NewTextRange(directive.Position, directive.End),
		Text:  withoutDeadNames(source[directive.Position:directive.End], nil),
	}}
	if _, _, isAlone := text.WholeLines(source, start, end); !isAlone {
		return inPlace, ""
	}
	line := removal.index.LineOf(start)
	from := start
	for aboveIndex := directiveIndex - 1; aboveIndex >= 0; aboveIndex-- {
		if removal.index.LineOf(directives[aboveIndex].End) < line-1 {
			break
		}
		if directives[aboveIndex].Kind != suppression.KindNextLine {
			continue
		}
		aboveFrom, goes := removal.wholeLinesFrom[aboveIndex]
		if !goes {
			return inPlace, ""
		}
		from = aboveFrom
	}
	removal.wholeLinesFrom[directiveIndex] = from
	wholeStart, wholeEnd, _ := text.WholeLines(source, from, end)
	return []rule.Fix{{Range: core.NewTextRange(wholeStart, wholeEnd)}}, ""
}

// typeScriptDirectiveFreed is the `@ts-ignore` or `@ts-expect-error` that would silence the type errors of the code
// below once source[start:end] is taken out, or "". TypeScript looks for one upward from the error, past blank lines
// and lines that open with `//` and no others, so a block comment is what keeps one above it from reaching the code.
// Comments that share the block's lines don't count as keeping it, since they may be taken out in the same pass.
//
// TypeScript looks past spaces and tabs alone, so a line that opens with another blank, a no-break space say, keeps one
// from the code too. That line doesn't count either, since the formatter takes such a blank out. A line comment behind
// one keeps a directive away as a block does. A line comment behind a block may go, since the block stays.
func (removal *deadDirectiveRemoval) typeScriptDirectiveFreed(start int, end int) string {
	source := removal.sourceFile.Text()
	taken := source[start:end]
	lineStart := strings.LastIndexByte(source[:start], '\n') + 1
	before := source[lineStart:start]
	after, _, _ := strings.Cut(source[end:], "\n")
	switch {
	case !holdsOnlyComments(before):
		return ""
	case strings.HasPrefix(taken, "//") && (strings.Trim(before, " \t") == "" || withoutBlanks(before) != ""):
		return ""
	case !holdsOnlyComments(after) && !strings.Contains(taken, "\n"):
		// The code beside the block is on the line the directive reaches already.
		return ""
	}
	for lineStart > 0 {
		lineEnd := lineStart - 1
		lineStart = strings.LastIndexByte(source[:lineEnd], '\n') + 1
		for _, above := range removal.sourceFile.CommentDirectives {
			if above.Loc.Pos() < lineStart || above.Loc.Pos() > lineEnd {
				continue
			}
			if above.Kind == ast.CommentDirectiveKindExpectError {
				return "@ts-expect-error"
			}
			return "@ts-ignore"
		}
		if line := withoutBlanks(source[lineStart:lineEnd]); line != "" && !strings.HasPrefix(line, "//") {
			return ""
		}
	}
	return ""
}

// holdsOnlyComments is whether part of a line has nothing but comments and blanks in it, the last comment closed there
// or not.
func holdsOnlyComments(line string) bool {
	return scanner.SkipTrivia(line, 0) == len(line)
}

// withoutBlanks is part of a line from its first character that is no blank to TypeScript's scanner, which knows each
// one text.WholeLines does.
func withoutBlanks(line string) string {
	return line[scanner.SkipTriviaEx(line, 0, &scanner.SkipTriviaOptions{StopAtComments: true}):]
}

// withBraces is the comment from start to end with the braces that hold it and nothing else, where it is a child of a
// JSX element, the braces are alone on their lines, and what is around them reads the same without them, or the comment
// alone.
//
// Alone is by JSX's own blanks, a space, a tab and a line ending. Any other, a no-break space say, is text on the page.
//
// Two texts with only such braces between them are two, `one` and `two` on lines of their own showing as `onetwo`.
// Without the braces they are one text, whose line break shows as a space.
func (removal *deadDirectiveRemoval) withBraces(start int, end int) (int, int) {
	source := removal.sourceFile.Text()
	before := strings.TrimRightFunc(source[:start], text.IsWhitespace)
	after := strings.TrimLeftFunc(source[end:], text.IsWhitespace)
	if !strings.HasSuffix(before, "{") || !strings.HasPrefix(after, "}") {
		return start, end
	}
	braces := emptyJsxChildAround(removal.sourceFile.AsNode(), start)
	if braces == nil {
		return start, end
	}
	children := braces.Parent.Children().Nodes
	place := 0
	for index, child := range children {
		if child == braces {
			place = index
		}
	}
	showsText := func(from int, step int) bool {
		for index := from; index >= 0 && index < len(children); index += step {
			child := children[index]
			isBlank := child.Kind == ast.KindJsxText && strings.Trim(source[child.Pos():child.End()], jsxBlanks) == ""
			if !isEmptyJsxExpression(child) && !isBlank {
				return child.Kind == ast.KindJsxText
			}
		}
		return false
	}
	if showsText(place-1, -1) && showsText(place+1, 1) {
		return start, end
	}
	bracesStart, bracesEnd := len(before)-1, len(source)-len(after)+1
	lineStart := strings.LastIndexByte(source[:bracesStart], '\n') + 1
	rest, _, _ := strings.Cut(source[bracesEnd:], "\n")
	if strings.Trim(source[lineStart:bracesStart]+rest, jsxBlanks) != "" {
		return start, end
	}
	return bracesStart, bracesEnd
}

// emptyJsxChildAround is the braces with no expression in them, a child of a JSX element or fragment, that position is
// in, or nil.
func emptyJsxChildAround(node *ast.Node, position int) *ast.Node {
	if position < node.Pos() || position >= node.End() {
		return nil
	}
	if isEmptyJsxExpression(node) && !ast.IsJsxAttribute(node.Parent) {
		return node
	}
	var found *ast.Node
	node.ForEachChild(func(child *ast.Node) bool {
		found = emptyJsxChildAround(child, position)
		return found != nil
	})
	return found
}

// isEmptyJsxExpression is whether node is a pair of JSX braces with no expression in them, a comment at most.
func isEmptyJsxExpression(node *ast.Node) bool {
	return node.Kind == ast.KindJsxExpression && node.AsJsxExpression().Expression == nil
}
