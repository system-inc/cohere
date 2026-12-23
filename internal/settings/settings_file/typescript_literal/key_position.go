package typescript_literal

import (
	"cmp"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"

	ecmascripttext "github.com/system-inc/cohere/internal/text"
)

// topLevelProperty is the property named key in the object literal a Cohere.ts exports, or nil when the file holds no
// such object or does not write the key.
func topLevelProperty(sourceFile *ast.SourceFile, key string) *ast.Node {
	return propertyOf(settingsObject(sourceFile), key)
}

// settingsObject is the object literal a Cohere.ts exports, or nil when the file holds none. It is read as
// `export default { ... }` with or without a `satisfies` after it, the one place settings sit.
func settingsObject(sourceFile *ast.SourceFile) *ast.Node {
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
		return expression
	}
	return nil
}

// propertyOf is the property named key in object, or nil when object is nil or no object literal, or doesn't write it.
func propertyOf(object *ast.Node, key string) *ast.Node {
	if object == nil || object.Kind != ast.KindObjectLiteralExpression {
		return nil
	}
	for _, property := range object.AsObjectLiteralExpression().Properties.Nodes {
		if property.Kind != ast.KindPropertyAssignment {
			continue
		}
		name := property.Name()
		if (name.Kind == ast.KindIdentifier || name.Kind == ast.KindStringLiteral) && name.Text() == key {
			return property
		}
	}
	return nil
}

// entryOf is the property named name inside the object the top-level key holds, `rules` and a rule's name say, or nil.
func entryOf(sourceFile *ast.SourceFile, key string, name string) *ast.Node {
	block := topLevelProperty(sourceFile, key)
	if block == nil {
		return nil
	}
	return propertyOf(block.AsPropertyAssignment().Initializer, name)
}

// KeyPosition is the one-based line and column of a top-level key's name in a Cohere.ts, and whether the file's
// settings object writes it. It parses the text again and reads nothing but where the key sits, so a caller asks it
// only when it is about to refuse the key, and a clean run never pays for it.
func KeyPosition(text string, key string) (int, int, bool) {
	sourceFile := parseText(text)
	return positionOf(sourceFile, topLevelProperty(sourceFile, key))
}

// EntryPosition is KeyPosition for the entry named name inside the object the top-level key holds.
func EntryPosition(text string, key string, name string) (int, int, bool) {
	sourceFile := parseText(text)
	return positionOf(sourceFile, entryOf(sourceFile, key, name))
}

// positionOf is the one-based line and column of property's name, and whether there is one.
func positionOf(sourceFile *ast.SourceFile, property *ast.Node) (int, int, bool) {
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
	removed := removalOf(sourceFile, text, property)
	return text[:removed.Start] + text[removed.End:]
}

// Removal is the bytes of a Cohere.ts that taking a property out takes with it, from Start up to End.
type Removal struct {
	Start int
	End   int
}

// EntryRemovals is what taking entries out of a Cohere.ts takes with it, in the order they stand and none overlapping:
// for each top-level key, the names inside its object. Each entry goes as WithoutKey takes a key out, and a key whose
// every entry goes, goes whole. A name the file doesn't write is passed over.
func EntryRemovals(text string, entries map[string][]string) []Removal {
	sourceFile := parseText(text)
	var removals []Removal
	for key, names := range entries {
		var taken []*ast.Node
		for _, name := range names {
			if entry := entryOf(sourceFile, key, name); entry != nil && !slices.Contains(taken, entry) {
				taken = append(taken, entry)
			}
		}
		if len(taken) == 0 {
			continue
		}
		block := topLevelProperty(sourceFile, key)
		if len(taken) == len(block.AsPropertyAssignment().Initializer.AsObjectLiteralExpression().Properties.Nodes) {
			taken = []*ast.Node{block}
		}
		for _, property := range taken {
			removals = append(removals, removalOf(sourceFile, text, property))
		}
	}
	slices.SortFunc(removals, func(one Removal, other Removal) int { return cmp.Compare(one.Start, other.Start) })
	return removals
}

// removalOf is the bytes that go with property, as WithoutKey says.
func removalOf(sourceFile *ast.SourceFile, text string, property *ast.Node) Removal {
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
	return Removal{Start: start, End: end}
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
