package comment_ranges

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text"
)

// finder gathers a file's comments as it walks the tree. seen holds where each it found starts.
type finder struct {
	text  string
	found []Range
	seen  map[int]bool
}

func (finder *finder) visit(node *ast.Node) {
	cursor := node.Pos()
	hasChildren := false
	node.ForEachChild(func(child *ast.Node) bool {
		// In a JavaScript file the parser adds nodes made from JSDoc tags, each standing where its tag does, inside a
		// comment. A gap measured to one would cut that comment short.
		if child.Flags&ast.NodeFlagsReparsed != 0 {
			return false
		}
		hasChildren = true
		if child.Pos() >= cursor {
			finder.scanGap(cursor, child.Pos())
		}
		finder.visit(child)
		if child.End() > cursor {
			cursor = child.End()
		}
		return false
	})
	if !hasChildren {
		switch node.Kind {
		case ast.KindJsxText:
		case ast.KindStringLiteral, ast.KindNumericLiteral, ast.KindBigIntLiteral, ast.KindRegularExpressionLiteral,
			ast.KindNoSubstitutionTemplateLiteral, ast.KindTemplateHead, ast.KindTemplateMiddle, ast.KindTemplateTail:
			finder.scanTrivia(node.Pos(), node.End())
		default:
			// A childless node that is not a literal is trivia and tokens, like `{/* comment */}`, an
			// empty JSX expression whose comment sits between its braces.
			finder.scanGap(node.Pos(), node.End())
		}
		return
	}
	finder.scanGap(cursor, node.End())
}

// scanTrivia records the comments in the trivia that starts at position, stopping at the first token.
func (finder *finder) scanTrivia(position int, end int) {
	cursor := position
	for cursor < end {
		next, isTrivia := finder.skipOneTrivia(cursor, end)
		if !isTrivia {
			return
		}
		cursor = next
	}
}

// scanGap records the comments in text that holds only trivia and tokens that are not nodes:
// punctuation, keywords and operators. Quoted text is skipped as a guard, should a string ever sit in
// a gap, so its contents can never be read as a comment.
func (finder *finder) scanGap(position int, end int) {
	cursor := position
	for cursor < end {
		next, isTrivia := finder.skipOneTrivia(cursor, end)
		if isTrivia {
			cursor = next
			continue
		}
		switch quote := finder.text[cursor]; quote {
		case '"', '\'', '`':
			cursor++
			for cursor < end && finder.text[cursor] != quote {
				if finder.text[cursor] == '\\' {
					cursor++
				}
				cursor++
			}
			cursor++
		default:
			cursor++
		}
	}
}

// skipOneTrivia skips one whitespace character or one comment at a position, recording the comment, and
// reports whether there was trivia there at all.
func (finder *finder) skipOneTrivia(position int, end int) (int, bool) {
	rest := finder.text[position:end]
	switch {
	case strings.HasPrefix(rest, "//"):
		cursor := position + 2
		for cursor < end && text.LineTerminatorSize(finder.text, cursor) == 0 {
			cursor++
		}
		finder.add(Range{Start: position, End: cursor})
		return cursor, true
	case strings.HasPrefix(rest, "/*"):
		closed := end
		if closing := strings.Index(rest[2:], "*/"); closing >= 0 {
			closed = position + 2 + closing + 2
		}
		finder.add(Range{Start: position, End: closed, IsBlock: true})
		return closed, true
	}
	if size := text.WhitespaceSize(finder.text, position); size > 0 {
		return position + size, true
	}
	return position, false
}

func (finder *finder) add(comment Range) {
	if finder.seen[comment.Start] {
		return
	}
	finder.seen[comment.Start] = true
	finder.found = append(finder.found, comment)
}
