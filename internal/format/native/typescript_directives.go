package native

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/format/estree"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comment_ranges"
)

/*
 * Formatting never hides a type error (#p7p4dwt). TypeScript looks for a `@ts-ignore` or a `@ts-expect-error` upward
 * from an error, line by line, past a line that is blank or opens with `//` and no other, and it counts only a space
 * and a tab as blank. So a block comment under a directive keeps it from the code below, and so does a line comment
 * behind a no-break space. Taking such a line out, or writing its blank as a plain one, brings the directive to the
 * code, and a type error there is then hidden with nothing said. Prettier does both.
 */

// typeScriptDirective is one comment of a text that spells `@ts-ignore` or `@ts-expect-error`, and what it stands over.
type typeScriptDirective struct {
	// name is the directive as it is written, `@ts-ignore`.
	name string
	// start is where its comment starts.
	start int
	// over is what the directive stands over.
	over directiveCover
}

// directiveCover is what a directive stands over: what TypeScript finds walking down from it.
type directiveCover string

const (
	// coverCode is code, whose type errors the directive hides.
	coverCode directiveCover = "Code"
	// coverEnd is a line TypeScript walks no further than with nothing on it to hide an error of, such as `});`, `) {`
	// or a lone `?`, or the end of the file.
	coverEnd directiveCover = "End"
	// coverComment is a line TypeScript doesn't look past that holds no code, so the directive hides nothing. A comment
	// that spells a directive TypeScript doesn't read as one stands over the same.
	coverComment directiveCover = "Comment"
)

// freedByFormatting is the first directive of source that formatted, its formatted text, brings to code, or nil.
func freedByFormatting(fileName string, source string, formatted string) error {
	if source == formatted {
		return nil
	}
	before := typeScriptDirectives(fileName, source)
	if len(before) == 0 {
		return nil
	}
	freed := firstFreed(before, typeScriptDirectives(fileName, formatted))
	if freed == nil {
		return nil
	}
	line, column := lineAndColumn(source, freed.start)
	return FreedDirectiveError{Directive: freed.name, Line: line, Column: column}
}

// freedByRemoval is the name of the first directive of text that is brought to code once spans are taken out, or "".
func freedByRemoval(fileName string, text string, spans []textSpan) string {
	before := slices.DeleteFunc(typeScriptDirectives(fileName, text), func(directive typeScriptDirective) bool {
		// A comment taken out may name one in its reason.
		return slices.ContainsFunc(spans, func(span textSpan) bool {
			return span.Start <= directive.start && directive.start < span.End
		})
	})
	if len(before) == 0 {
		return ""
	}
	freed := firstFreed(before, typeScriptDirectives(fileName, withoutSpans(text, spans)))
	if freed == nil {
		return ""
	}
	return freed.name
}

// firstFreed is the first directive of before, a text's, that stands over a comment there and over code in after, the
// directives of the same text changed, or nil. A directive is known by its place among them. Its place among the
// comments says nothing, since the formatter may write two that stand side by side in the other order.
func firstFreed(before []typeScriptDirective, after []typeScriptDirective) *typeScriptDirective {
	for index := range before {
		if index < len(after) && before[index].over == coverComment && after[index].over == coverCode {
			return &before[index]
		}
	}
	return nil
}

// typeScriptDirectives is each comment of a TypeScript or JavaScript text that spells `@ts-ignore` or
// `@ts-expect-error`, in order, or none for a text that spells neither, which is never parsed for them.
func typeScriptDirectives(fileName string, text string) []typeScriptDirective {
	if !javaScriptFamily(fileName) || directiveSpelledIn(text) == "" {
		return nil
	}
	sourceFile := estree.ParseSourceFile(fileName, text)
	comments := comment_ranges.Of(sourceFile)
	code := codeOf(sourceFile, comments)
	lineStarts := scanner.GetECMALineStarts(sourceFile)

	var directives []typeScriptDirective
	for _, comment := range comments {
		name := directiveSpelledIn(text[comment.Start:comment.End])
		if name == "" {
			continue
		}
		directive := typeScriptDirective{name: name, start: comment.Start, over: coverEnd}
		for below := scanner.GetECMALineOfPosition(sourceFile, comment.End) + 1; below < len(lineStarts); below++ {
			start, end := int(lineStarts[below]), len(text)
			if below+1 < len(lineStarts) {
				end = int(lineStarts[below+1])
			}
			if code.isEmpty(start, end) {
				if !isPassedByTypeScript(text[start:end]) {
					directive.over = coverComment
				}
				continue
			}
			if directive.over == coverEnd && code.canHoldError(start, end) {
				directive.over = coverCode
			}
			break
		}
		// The parser says where a directive's own line starts: its comment, or a block comment's last line.
		if !slices.ContainsFunc(sourceFile.CommentDirectives, func(read ast.CommentDirective) bool {
			return comment.Start <= read.Loc.Pos() && read.Loc.Pos() < comment.End
		}) {
			directive.over = coverComment
		}
		directives = append(directives, directive)
	}
	return directives
}

// directiveSpelledIn is the first of TypeScript's two directives that text spells, or "".
func directiveSpelledIn(text string) string {
	const ignore = "@ts-ignore"
	const expectError = "@ts-expect-error"
	ignoreAt, expectErrorAt := strings.Index(text, ignore), strings.Index(text, expectError)
	switch {
	case ignoreAt >= 0 && (expectErrorAt < 0 || ignoreAt < expectErrorAt):
		return ignore
	case expectErrorAt >= 0:
		return expectError
	}
	return ""
}

// isPassedByTypeScript is whether TypeScript looks past line for a directive above it: typescript-go's
// isCommentOrBlankLine, compiler/program.go.
func isPassedByTypeScript(line string) bool {
	rest := strings.TrimLeft(line, " \t")
	return rest == "" || rest[0] == '\r' || rest[0] == '\n' || strings.HasPrefix(rest, "//")
}
