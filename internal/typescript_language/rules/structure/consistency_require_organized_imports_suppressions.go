package structure

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/system-inc/cohere/internal/text"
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
//
// # A comment for one line, among the imports
//
// It travels with an import, so the fix runs where that keeps it on the line it silences (staysOnItsLine).
//
// # A comment for the whole file
//
// TypeScript reads a `@ts-nocheck` or a `@jsx` for the whole file, and only above the first statement
// (isReadForTheWholeFile). Among the imports one either works, under a header and above the first import, or does
// nothing. Sorting could end the one and begin the other: a `@ts-nocheck` between two imports, lifted above them both,
// turns type checking off for the file. So one among the imports holds the fix back, whether it works there or not.
func movesASuppression(
	sourceFile *ast.SourceFile,
	fileComments []comments.Comment,
	section organizedImportSection,
) bool {
	for _, comment := range fileComments {
		if comment.Range.Pos() >= section.sectionEnd {
			return false
		}
		// The file's description is written back above every import, where a directive like `'use client'` had it.
		isDescription := section.descriptionBlock != nil && comment.Range == section.descriptionBlock.Range
		isAmongImports := comment.Range.Pos() >= section.sectionStart && !isDescription
		isRange := opensOrClosesARange(comment)
		if isAmongImports && (isRange || isReadForTheWholeFile(comment)) {
			return true
		}
		if !isRange && isSuppressionComment(sourceFile, comment) && !staysOnItsLine(sourceFile, section, comment) {
			return true
		}
	}
	return false
}

// staysOnItsLine reports whether a comment that silences one line silences that line, and no other, once the rendering
// is written back. Three places keep it there:
//
//	inside an import, when the line it silences is inside that import too
//	after an import, on the line that import ends, for a disable of the comment's own line
//	above an import, for any other, when nothing but comments stands between, each on a line of its own
//
// The rendering writes an import's comments on lines of their own right above it, and drops the headers and blank lines
// among them. So a comment that wasn't written that way would come to silence something else: one with a blank line or
// a header under it, one trailing the import before, or one on the line its import begins. No import carries a
// comment above the section, or one beside a `'use client'` directive.
func staysOnItsLine(sourceFile *ast.SourceFile, section organizedImportSection, comment comments.Comment) bool {
	sourceText := sourceFile.Text()
	disable, isDisable := directives.ParseDisable(comment.Text)
	silencesItsOwnLine := isDisable && disable.Scope == directives.ScopeSameLine

	for index, declaration := range section.importDeclarations {
		start, end := tokenStart(sourceFile, declaration), declaration.End()
		if comment.Range.Pos() >= start && comment.Range.End() <= end {
			return silencesItsOwnLine || strings.Contains(sourceText[comment.Range.End():end], "\n")
		}
		carried := section.classified[index].carried
		position := slices.IndexFunc(carried, func(other comments.Comment) bool { return other.Range == comment.Range })
		switch {
		case position < 0:
			continue
		case sharesALineWithAnotherImport(sourceFile, section.importDeclarations, index):
			return false
		case comment.Range.Pos() >= end:
			return silencesItsOwnLine
		default:
			return !silencesItsOwnLine && isStackedOver(sourceText, carried[position:], start)
		}
	}
	return false
}

// sharesALineWithAnotherImport reports an import with another before or after it on its line, which one comment
// silences together and the rendering writes on two lines.
func sharesALineWithAnotherImport(sourceFile *ast.SourceFile, importDeclarations []*ast.Node, index int) bool {
	sourceText := sourceFile.Text()
	isOnOneLine := func(above int) bool {
		between := sourceText[importDeclarations[above].End():tokenStart(sourceFile, importDeclarations[above+1])]
		return !strings.Contains(between, "\n")
	}
	return index > 0 && isOnOneLine(index-1) || index+1 < len(importDeclarations) && isOnOneLine(index)
}

// isStackedOver reports whether an import's comments stand right above it as the rendering writes them: one line ending
// after each and nothing else, and so no blank line, nor a header or a second comment on the line, which the rendering
// drops. The comments may end with the one that trails the import, which is not looked at.
func isStackedOver(sourceText string, carried []comments.Comment, importStart int) bool {
	for index, comment := range carried {
		if comment.Range.Pos() >= importStart {
			break
		}
		next := importStart
		if index+1 < len(carried) {
			next = min(next, carried[index+1].Range.Pos())
		}
		between := sourceText[comment.Range.End():next]
		if text.TrimWhitespace(between) != "" || strings.Count(between, "\n") != 1 {
			return false
		}
	}
	return true
}

// isReadForTheWholeFile reports a comment TypeScript reads for the whole file when it stands above the first statement:
// `// @ts-check`, `// @ts-nocheck`, `/// <reference ... />`, and `@jsx`, `@jsxFrag`, `@jsxImportSource` and
// `@jsxRuntime` in a block. It asks the compiler, by giving it the comment as a file of its own. The file the comment
// is in says only which of its comments are read where they stand.
func isReadForTheWholeFile(comment comments.Comment) bool {
	options := ast.SourceFileParseOptions{FileName: "/Comment.ts"}
	alone := parser.ParseSourceFile(options, comment.Text, core.ScriptKindTS)
	return len(alone.Pragmas) > 0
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
