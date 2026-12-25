// Package comment_ranges finds the comments of a parsed file from its tree.
package comment_ranges

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

// Range is one comment's byte range in its file, delimiters included, and whether it is a block comment.
type Range struct {
	Start, End int
	IsBlock    bool
}

// Of returns every comment of a file, in source order.
//
// Comments live in the trivia between tokens, so this scans the gaps between a node's children (trivia, punctuation
// and keywords, which are tokens rather than nodes) and the leading trivia of each leaf. A leaf's own text is never
// scanned, because a string, a template or a regular expression can hold `//` without holding a comment.
//
// The text of a JSX element is a leaf that is all text, so it is skipped whole: `<p>// not a comment</p>` is words on
// a page. So is a script's first line, `#!/usr/bin/env node`, which the tree counts among its first token's trivia.
//
// A node's children stand in source order, so each gap is scanned once and the comments come in order. That holds for a
// file that parsed without errors.
func Of(sourceFile *ast.SourceFile) []Range {
	source := sourceFile.Text()
	finder := &finder{text: source, start: len(scanner.GetShebang(source))}
	finder.visit(sourceFile.AsNode())
	return finder.found
}
