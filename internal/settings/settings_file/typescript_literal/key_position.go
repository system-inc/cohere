package typescript_literal

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"

	ecmascripttext "github.com/system-inc/cohere/internal/text"
)

// topLevelProperty is the property named key in the object literal a Cohere.ts exports, or nil when the file holds no
// such object or does not write the key. The object is read as `export default { ... }` with or without a `satisfies`
// after it, the one place settings sit.
func topLevelProperty(sourceFile *ast.SourceFile, key string) *ast.Node {
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindExportAssignment || statement.AsExportAssignment().IsExportEquals {
			continue
		}
		expression := statement.AsExportAssignment().Expression
		if expression.Kind == ast.KindSatisfiesExpression {
			expression = expression.AsSatisfiesExpression().Expression
		}
		if expression.Kind != ast.KindObjectLiteralExpression {
			return nil
		}
		for _, property := range expression.AsObjectLiteralExpression().Properties.Nodes {
			if property.Kind != ast.KindPropertyAssignment {
				continue
			}
			name := property.Name()
			if (name.Kind == ast.KindIdentifier || name.Kind == ast.KindStringLiteral) && name.Text() == key {
				return property
			}
		}
	}
	return nil
}

// KeyPosition is the one-based line and column of a top-level key's name in a Cohere.ts, and whether the file's
// settings object writes it. It parses the text again and reads nothing but where the key sits, so a caller asks it
// only when it is about to refuse the key, and a clean run never pays for it.
func KeyPosition(text string, key string) (int, int, bool) {
	sourceFile := parseText(text)
	property := topLevelProperty(sourceFile, key)
	if property == nil {
		return 0, 0, false
	}
	line, column := scanner.GetLineAndCharacterOfPosition(
		sourceFile,
		scanner.GetTokenPosOfNode(property.Name(), sourceFile, false),
	)
	return line + 1, column + 1, true
}

// WithoutKey is text, a Cohere.ts or the TypeScript a settings file's object is about to become, with the top-level
// key taken out: its property, the comma that follows it, a comment after it on its line, and the comments on lines of
// their own directly above it, which describe it. Every other comment stays. The text is returned as it was when the
// file's settings object does not write the key. The spans come from the parser's own positions, so a key's name
// inside a string or a comment is never mistaken for the key.
func WithoutKey(text string, key string) string {
	sourceFile := parseText(text)
	property := topLevelProperty(sourceFile, key)
	if property == nil {
		return text
	}
	var factory ast.NodeFactory

	start := scanner.GetTokenPosOfNode(property, sourceFile, false)
	var above []ast.CommentRange
	for commentRange := range scanner.GetLeadingCommentRanges(&factory, text, property.Pos()) {
		above = append(above, commentRange)
	}
	// Walked from the property upward, a comment joins the removal while it sits on a line of its own and the line
	// below it is the one the removal starts on: a blank line between them ends it, since the comment is then about
	// what follows the gap.
	for index := len(above) - 1; index >= 0; index-- {
		commentStart := above[index].Pos()
		if !startsItsLine(text, commentStart) || lineOf(sourceFile, above[index].End())+1 != lineOf(sourceFile, start) {
			break
		}
		start = commentStart
	}

	end := property.End()
	if next := scanner.SkipTrivia(text, end); next < len(text) && text[next] == ',' {
		end = next + 1
	}
	for commentRange := range scanner.GetTrailingCommentRanges(&factory, text, end) {
		end = commentRange.End()
	}

	// A property that has its lines to itself takes them whole, so no blank line is left where it was.
	if startsItsLine(text, start) {
		start = strings.LastIndexByte(text[:start], '\n') + 1
		lineEnd := strings.IndexByte(text[end:], '\n')
		if lineEnd >= 0 && ecmascripttext.TrimWhitespace(text[end:end+lineEnd]) == "" {
			end += lineEnd + 1
		}
	} else {
		// One that shares its line leaves the spaces around it as one run, not two.
		end += len(text[end:]) - len(strings.TrimLeft(text[end:], " \t"))
	}
	return text[:start] + text[end:]
}

// startsItsLine reports whether only whitespace sits before position on its line.
func startsItsLine(text string, position int) bool {
	return ecmascripttext.TrimWhitespace(text[strings.LastIndexByte(text[:position], '\n')+1:position]) == ""
}

// lineOf is the zero-based line a byte offset sits on.
func lineOf(sourceFile *ast.SourceFile, position int) int {
	line, _ := scanner.GetLineAndCharacterOfPosition(sourceFile, position)
	return line
}
