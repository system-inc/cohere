package structure

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/directives"
)

// movesASuppression reports whether writing the rendering back would change what a comment that silences a check
// covers.
//
// Such a comment's meaning is its place, and the fix moves the lines around it. A suppression that comes to cover
// something else is the one failure here that hides, so the section is reported without a fix, and a reader moves the
// comment onto what it belongs to.
//
// # A range
//
// A range runs from its disable to its enable, or to the end of the file, and covers whatever stands between them. One
// that opens or closes among the imports would travel with the import under it: the imports it covers change, and an
// enable that sorts above its disable leaves the rule off for the rest of the file. One that opens and closes outside
// the section covers all of it or none, in any order, so it holds back nothing.
//
// # A comment for one line, above the section
//
// A comment above the first import is outside the compared section by design (only a `Dependencies` header, or a
// next-line suppression the import owns, moves the boundary earlier), so the fix leaves it where it was, over a group
// header or over whichever import sorts first. That is what keeps a license header in place. A next-line disable
// written directly above the first import is not this shape, because the section takes it in and the import carries it
// (ownedSuppressionsStart). What reaches here is every other: one with a blank line or another comment under it, one
// trailing code above the section, and a `@ts-ignore` or `@ts-expect-error`.
func movesASuppression(
	sourceFile *ast.SourceFile,
	fileComments []comments.Comment,
	section organizedImportSection,
) bool {
	for _, comment := range fileComments {
		if comment.Range.Pos() >= section.sectionEnd {
			return false
		}
		isAbove := comment.Range.End() <= section.sectionStart
		// The file's description is written back above every import, where a directive like `'use client'` had it.
		isDescription := section.descriptionBlock != nil && comment.Range == section.descriptionBlock.Range
		if opensOrClosesARange(comment) {
			if !isAbove && !isDescription {
				return true
			}
			continue
		}
		if isAbove && isSuppressionComment(sourceFile, comment) {
			return true
		}
	}
	return false
}

// opensOrClosesARange reports a disable or an enable with no `-line` or `-next-line`. One written as a line comment
// counts too: it does nothing yet, and its reader is told to write it as a block comment, where it stands
// (directives.ParseLineCommentRange).
func opensOrClosesARange(comment comments.Comment) bool {
	if _, isLineComment := directives.ParseLineCommentRange(comment.Text); isLineComment {
		return true
	}
	scopeWord, _ := directives.Recognize(comment.Text)
	return scopeWord == directives.ScopeWordDisable || scopeWord == directives.ScopeWordEnable
}
