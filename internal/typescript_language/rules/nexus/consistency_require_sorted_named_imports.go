package nexus

import (
	"sort"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// consistencyRequireSortedNamedImportsText is the rule's message, whose wording lives in
// `policy/messages/consistency-require-sorted-named-imports.json`.
var consistencyRequireSortedNamedImportsText = policy.MessageOf(
	"nexus/consistency-require-sorted-named-imports",
	"namesNotSorted",
)

// lineBreakCharacters are the characters ECMAScript ends a line at.
const lineBreakCharacters = "\n\r\u2028\u2029"

// messageNamesNotSorted is the finding, naming the first specifier written after one it sorts before.
func messageNamesNotSorted(name string, previous string) rule.Message {
	return rule.Message{
		Id: consistencyRequireSortedNamedImportsText.Id,
		Description: consistencyRequireSortedNamedImportsText.Render(map[string]string{
			"name":     name,
			"previous": previous,
		}),
	}
}

// ConsistencyRequireSortedNamedImports reports a list of named imports or re-exports that is out of alphabetical
// order, and its fix puts the list in order (#5ych8bq, Kirk's ruling of Dec 5).
//
//	valid:   import { arrayCompact, arrayFromLength, swapArrayElements } from '@nexus/source/collections/Array';
//	invalid: import { swapArrayElements, arrayCompact, arrayFromLength } from '@nexus/source/collections/Array';
//
// This is a house rule, not a port: ESLint's sort-imports sorts members by their local name, and this sorts by the
// name the module exports.
//
// # The four forms it reads
//
// `import { }`, `import type { }`, `export { } from` and `export type { } from`, wherever they sit, an ambient
// module's body included. A local `export { a, b }` is left alone: it names no module, nothing reads it against a
// module's exports, and it is often grouped by meaning. A default or namespace binding sits outside the braces and is
// never moved.
//
// # The order
//
// A specifier sorts by the name the module exports: `{ a as zebra }` sorts as `a`, `{ default as Thing }` as
// `default`, and a string name, `{ 'a-b' as c }`, by its text with escapes read. The exported name is the one a
// reader looks up in the module, and it keeps one module's names in the same order in every file whatever each
// file calls them. Two specifiers of one exported name, `export { a, a as b } from`, sort by their local names.
// `type` is not part of the name, so `{ alpha, type Zed }` is in order.
//
// Names compare with case folded, then byte by byte, so the order is total: `Array, swap` and `arrayCompact,
// swapArrayElements` both read in order, and `AB, Ab, ab` breaks its tie with uppercase first. Folding is Go's
// strings.ToLower, one rune at a time with no locale, so `É` folds to `é` and `İ` to `i`, and the comparison after
// folding is by UTF-8 bytes, which is code point order: every non-ASCII letter sorts after `z`, and `_` and the
// digits sort before `a`. The rule asks for one stable order that a fix can reach, not a dictionary's collation.
//
// # The fix
//
// It moves each specifier's own text, its `type` keyword, its alias and any comment inside it with it, into the
// position its name sorts to, and leaves the punctuation and whitespace between positions where they were, so a
// trailing comma stays a trailing comma and a one-line list stays on one line. A comment rides with the specifier
// it sits beside, the way the formatter wraps them: one on the same line after a specifier, after its comma or in
// place of it, is the specifier's; one on the lines above a specifier, or on its line before it, is the
// specifier's too; one before a comma on the specifier's line stays glued to it. A comment on the brace's own line
// stays with the brace, and one on its own line after the last specifier stays above the closing brace.
//
// The fix declines, and the finding is reported with no fix, when a comment would change what it sits beside on
// landing: a trailing comment moved into a position with another specifier after it on the same line, a comment
// that sat on lines of its own moved to a line that already holds code, a comma written on the line after its
// specifier, or a comment after the last comma of a one-line list. Each is rare, and each is a list a reader puts
// in order by hand.
//
// The structure/consistency-require-organized-imports fix moves whole import declarations. A statement it leaves
// alone keeps its text as written, and where it merges a module's statements into one it writes their names in this
// rule's order, by the exported name and then the local name with case folded and `type` ignored. Its headings read
// only each import's module path, which no order of names changes. So the two never undo each other, and when both
// fixes touch one file the fix pass applies one per pass and asks the other again over the text that landed, which
// converges.
//
// It reads only the file it is handed, so its findings cache like any one-file rule's.
var ConsistencyRequireSortedNamedImports = rule.Rule[rule.NoOptions]{
	Name: "nexus/consistency-require-sorted-named-imports",
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindImportDeclaration: func(node *ast.Node) {
				named := imports.BindingsOf(node).Named
				if len(named) < 2 {
					return
				}
				// The named specifiers' parent is the braces they sit in, which the fix rewrites the inside of.
				braces := named[0].Parent
				if braces == nil || braces.Kind != ast.KindNamedImports {
					return
				}
				checkSortedNames(ruleContext, braces, named)
			},
			ast.KindExportDeclaration: func(node *ast.Node) {
				declaration := node.AsExportDeclaration()
				// A local `export { a, b }` names no module, so it is left in the order its author grouped it.
				if declaration.ModuleSpecifier == nil || declaration.ExportClause == nil {
					return
				}
				if declaration.ExportClause.Kind != ast.KindNamedExports {
					return
				}
				elements := declaration.ExportClause.AsNamedExports().Elements
				if elements == nil || len(elements.Nodes) < 2 {
					return
				}
				checkSortedNames(ruleContext, declaration.ExportClause, elements.Nodes)
			},
		}
	},
}

// checkSortedNames reports one list whose specifiers are out of order, once, on its braces, with the fix that sorts
// it when the fix can move every comment safely.
func checkSortedNames(ruleContext rule.Context, braces *ast.Node, specifiers []*ast.Node) {
	misplaced := -1
	for index := 1; index < len(specifiers); index++ {
		if compareSpecifiers(specifiers[index-1], specifiers[index]) > 0 {
			misplaced = index
			break
		}
	}
	if misplaced < 0 {
		return
	}

	message := messageNamesNotSorted(
		ruleContext.NodeText(specifiers[misplaced]),
		ruleContext.NodeText(specifiers[misplaced-1]),
	)

	order := make([]int, len(specifiers))
	for index := range order {
		order[index] = index
	}
	sort.SliceStable(order, func(first int, second int) bool {
		return compareSpecifiers(specifiers[order[first]], specifiers[order[second]]) < 0
	})

	bracesRange := rule.TokenRange(ruleContext.SourceFile, braces)
	interior, reorderable := reorderedInterior(ruleContext.SourceFile.Text(), bracesRange, specifiers, order,
		func(specifier *ast.Node) core.TextRange {
			return rule.TokenRange(ruleContext.SourceFile, specifier)
		})
	if !reorderable {
		ruleContext.ReportNode(braces, message)
		return
	}
	ruleContext.ReportNodeWithFixes(braces, message,
		rule.ReplaceRange(core.NewTextRange(bracesRange.Pos()+1, bracesRange.End()-1), interior))
}

// compareSpecifiers orders two specifiers by the name the module exports, then by the local name, so two
// re-exports of one name still have one order.
func compareSpecifiers(first *ast.Node, second *ast.Node) int {
	if byExported := compareNames(exportedNameOf(first), exportedNameOf(second)); byExported != 0 {
		return byExported
	}
	return compareNames(localNameOf(first), localNameOf(second))
}

// compareNames compares with case folded, and breaks a tie by bytes, which puts uppercase first.
func compareNames(first string, second string) int {
	if folded := strings.Compare(strings.ToLower(first), strings.ToLower(second)); folded != 0 {
		return folded
	}
	return strings.Compare(first, second)
}

// exportedNameOf is the name a specifier reads from the module: the name before `as`, or its only name.
func exportedNameOf(specifier *ast.Node) string {
	name := specifier.PropertyNameOrName()
	if name == nil {
		return ""
	}
	return name.Text()
}

// localNameOf is the name after `as`, or the only name.
func localNameOf(specifier *ast.Node) string {
	name := specifier.Name()
	if name == nil {
		return ""
	}
	return name.Text()
}

// specifierPosition is one specifier's place in the list as written: the text that moves when it moves, and the
// punctuation that stays where it is.
type specifierPosition struct {
	// moverStart and moverEnd bound what moves: the specifier's leading comments, its own text, and any comment
	// between it and its comma on its line.
	moverStart int
	moverEnd   int
	// separatorEnd is past the comma after the specifier, or moverEnd when it has none. The comma stays put.
	separatorEnd int
	// trailingEnd is past the comment trailing the specifier on its line, or separatorEnd when it has none. The
	// comment moves, with the whitespace before it.
	trailingEnd int
	// leadingOnOwnLines is whether the comments moving with the specifier sit on lines above it, so its new place
	// must start a line too.
	leadingOnOwnLines bool
}

// reorderedInterior is the text between the braces with the specifiers moved into the given order, and whether
// every comment could move with its specifier and keep its meaning. order[slot] is the index of the specifier that
// lands in the slot'th position.
func reorderedInterior(
	text string,
	bracesRange core.TextRange,
	specifiers []*ast.Node,
	order []int,
	tokenRangeOf func(*ast.Node) core.TextRange,
) (string, bool) {
	openBrace, closeBrace := bracesRange.Pos(), bracesRange.End()-1
	if openBrace < 0 || closeBrace >= len(text) || text[openBrace] != '{' || text[closeBrace] != '}' {
		return "", false
	}

	positions := make([]specifierPosition, len(specifiers))
	for index, specifier := range specifiers {
		positions[index].moverStart = tokenRangeOf(specifier).Pos()
	}

	// The comments between the opening brace and the first specifier: those on the brace's line stay with it, the
	// rest lead the first specifier.
	header := splitAtLineBreak(text, openBrace+1, positions[0].moverStart)
	if len(header.later) > 0 {
		positions[0].moverStart = header.later[0].Pos()
		positions[0].leadingOnOwnLines = true
	} else if header.lineBreak < 0 && len(header.sameLine) > 0 {
		positions[0].moverStart = header.sameLine[0].Pos()
	}

	for index, specifier := range specifiers {
		position := &positions[index]
		isLast := index == len(specifiers)-1
		nextStart := closeBrace
		if !isLast {
			nextStart = positions[index+1].moverStart
		}

		position.moverEnd = specifier.End()
		commaAt := scanner.SkipTrivia(text, position.moverEnd)
		hasComma := commaAt < len(text) && text[commaAt] == ','
		if !hasComma && (!isLast || commaAt != closeBrace) {
			return "", false
		}

		regionStart := position.moverEnd
		if hasComma {
			// A comment between a specifier and its comma stays glued to the specifier, and a comma on a later line
			// than its specifier is a layout this does not move.
			beforeComma := splitAtLineBreak(text, position.moverEnd, commaAt)
			if beforeComma.lineBreak >= 0 {
				return "", false
			}
			if len(beforeComma.sameLine) > 0 {
				position.moverEnd = beforeComma.sameLine[len(beforeComma.sameLine)-1].End()
			}
			position.separatorEnd = commaAt + 1
			regionStart = commaAt + 1
		} else {
			position.separatorEnd = position.moverEnd
		}
		position.trailingEnd = position.separatorEnd

		region := splitAtLineBreak(text, regionStart, nextStart)
		switch {
		case region.lineBreak >= 0:
			// The comments before the line ends trail this specifier, and the ones on the lines below lead the next.
			if len(region.sameLine) > 0 {
				position.trailingEnd = region.sameLine[len(region.sameLine)-1].End()
			}
			if !isLast && len(region.later) > 0 {
				positions[index+1].moverStart = region.later[0].Pos()
				positions[index+1].leadingOnOwnLines = true
			}
		case !isLast:
			// One line to the next specifier, so a comment here sits before it and leads it.
			if len(region.sameLine) > 0 {
				positions[index+1].moverStart = region.sameLine[0].Pos()
			}
		case hasComma:
			// After the last comma on the closing brace's line, a comment trails nothing it could move with.
			if len(region.sameLine) > 0 {
				return "", false
			}
		default:
			// The last specifier, no comma, the closing brace on its line: a block comment before the brace is glued
			// to the specifier, as one before a comma is.
			if len(region.sameLine) > 0 {
				position.moverEnd = region.sameLine[len(region.sameLine)-1].End()
				position.separatorEnd = position.moverEnd
				position.trailingEnd = position.moverEnd
			}
		}
	}

	var builder strings.Builder
	cursor := openBrace + 1
	for slot := range positions {
		gapBefore := text[cursor:positions[slot].moverStart]
		mover := positions[order[slot]]
		// A comment on lines of its own must still start a line where it lands, or it would read as the comment
		// trailing whatever now sits before it.
		if mover.leadingOnOwnLines && !holdsLineBreak(gapBefore) {
			return "", false
		}
		trailing := text[mover.separatorEnd:mover.trailingEnd]
		gapAfter := text[positions[slot].trailingEnd:closeBrace]
		if slot+1 < len(positions) {
			gapAfter = text[positions[slot].trailingEnd:positions[slot+1].moverStart]
		}
		// A trailing comment needs the line to end after it, or the next specifier would sit inside a line comment,
		// or after a block comment it would then read as leading.
		if trailing != "" && !holdsLineBreak(leadingWhitespace(gapAfter)) {
			return "", false
		}
		builder.WriteString(gapBefore)
		builder.WriteString(text[mover.moverStart:mover.moverEnd])
		builder.WriteString(text[positions[slot].moverEnd:positions[slot].separatorEnd])
		builder.WriteString(trailing)
		cursor = positions[slot].trailingEnd
	}
	builder.WriteString(text[cursor:closeBrace])
	return builder.String(), true
}

// triviaSplit is the comments in a stretch of trivia, split at its first line break outside a comment.
type triviaSplit struct {
	sameLine  []ast.CommentRange
	later     []ast.CommentRange
	lineBreak int
}

// splitAtLineBreak reads the comments from start up to the next token, which the caller names as end, and splits
// them at the first line break that is not inside a comment. lineBreak is that break's offset, or -1.
func splitAtLineBreak(text string, start int, end int) triviaSplit {
	split := triviaSplit{lineBreak: -1}
	cursor := start
	for _, comment := range commentsFrom(text, start) {
		if comment.Pos() >= end {
			break
		}
		if split.lineBreak < 0 {
			if offset := strings.IndexAny(text[cursor:comment.Pos()], lineBreakCharacters); offset >= 0 {
				split.lineBreak = cursor + offset
			}
		}
		if split.lineBreak < 0 {
			split.sameLine = append(split.sameLine, comment)
		} else {
			split.later = append(split.later, comment)
		}
		cursor = comment.End()
	}
	if split.lineBreak < 0 && cursor < end {
		if offset := strings.IndexAny(text[cursor:end], lineBreakCharacters); offset >= 0 {
			split.lineBreak = cursor + offset
		}
	}
	return split
}

// commentsFrom is every comment from a position up to the next token, in order.
//
// The scanner reads them in two calls: its trailing read stops at the first line break, and its leading read
// collects only after one, so the two together are the whole run, the pairing comments.All makes at every node.
func commentsFrom(text string, position int) []ast.CommentRange {
	var factory ast.NodeFactory
	found := []ast.CommentRange{}
	for commentRange := range scanner.GetTrailingCommentRanges(&factory, text, position) {
		found = append(found, commentRange)
	}
	for commentRange := range scanner.GetLeadingCommentRanges(&factory, text, position) {
		found = append(found, commentRange)
	}
	return found
}

// holdsLineBreak reports whether the text holds a line break.
func holdsLineBreak(text string) bool {
	return strings.ContainsAny(text, lineBreakCharacters)
}

// leadingWhitespace is the text's opening run of whitespace, line breaks included, up to its first comment or code.
func leadingWhitespace(text string) string {
	return text[:len(text)-len(strings.TrimLeft(text, " \t\v\f"+lineBreakCharacters))]
}
