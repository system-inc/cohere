package comment_ranges

import (
	"strings"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text"
)

// finder gathers a file's comments as it walks the tree.
type finder struct {
	text string
	// start is where the file's code and comments begin: past the first line of a script that names what runs it.
	start int
	found []Range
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
	cursor := max(position, finder.start)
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
//
// Only a slash opens a comment, so every other byte but a quote is passed over unasked: the letters of names, the
// blanks and the marks are most of a file. No byte of a character outside ASCII is a slash or a quote.
func (finder *finder) scanGap(position int, end int) {
	cursor := max(position, finder.start)
	for cursor < end {
		switch character := finder.text[cursor]; character {
		case '/':
			next, isTrivia := finder.skipOneTrivia(cursor, end)
			if !isTrivia {
				next = cursor + 1
			}
			cursor = next
		case '"', '\'', '`':
			cursor++
			for cursor < end && finder.text[cursor] != character {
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
		finder.found = append(finder.found, Range{Start: position, End: cursor})
		return cursor, true
	case strings.HasPrefix(rest, "/*"):
		closed := end
		if closing := strings.Index(rest[2:], "*/"); closing >= 0 {
			closed = position + 2 + closing + 2
		}
		finder.found = append(finder.found, Range{Start: position, End: closed, IsBlock: true})
		return closed, true
	// TypeScript's scanner walks past a zero width space and a next line character, which are no whitespace to
	// JavaScript.
	case strings.HasPrefix(rest, "\u200b"), strings.HasPrefix(rest, "\u0085"):
		_, size := utf8.DecodeRuneInString(rest)
		return position + size, true
	}
	if size := text.WhitespaceSize(finder.text, position); size > 0 {
		return position + size, true
	}
	return position, false
}
