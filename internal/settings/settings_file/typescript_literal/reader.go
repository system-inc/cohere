package typescript_literal

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

const (
	// InterfaceName is the one name a Cohere.ts imports and the one type its literal satisfies, which cohere's package
	// exports.
	InterfaceName = "CohereConfigurationInterface"
	// ModuleSpecifier is the one module a Cohere.ts imports from, the path cohere's package exports the type at.
	ModuleSpecifier = "@system-inc/cohere/CohereConfiguration"
	// importStatement is the one import the file holds, as it is written in messages.
	importStatement = "`import type { " + InterfaceName + " } from '" + ModuleSpecifier + "';`"
)

// jsonNumber is the source text of a number JSON accepts, so the text goes into the output unchanged.
var jsonNumber = regexp.MustCompile(`^(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

// reader turns one parsed Cohere.ts into JSON, refusing the first thing it cannot read as data.
type reader struct {
	sourceFile *ast.SourceFile
}

// refuseAt is an error reading `line <line>, column <column>: <why>` for a byte offset in the file. It names no file,
// as the reader of JSON with comments names none: every caller puts the file's path in front.
func (literalReader *reader) refuseAt(position int, why string) error {
	line, column := scanner.GetLineAndCharacterOfPosition(literalReader.sourceFile, position)
	return fmt.Errorf("line %d, column %d: %s", line+1, column+1, why)
}

// refuse is refuseAt for the first token of a node, after its leading trivia.
func (literalReader *reader) refuse(node *ast.Node, why string) error {
	return literalReader.refuseAt(scanner.GetTokenPosOfNode(node, literalReader.sourceFile, false), why)
}

// firstTokenAfter is the offset of the first token past the start of a node that has none of its own, past any
// trivia, so an error for it lands on code and not on the whitespace or comment before it.
func (literalReader *reader) firstTokenAfter(node *ast.Node) int {
	return scanner.SkipTrivia(literalReader.sourceFile.Text(), node.Pos())
}

// lineOf is the one-based line a node's first token sits on.
func (literalReader *reader) lineOf(node *ast.Node) int {
	line, _ := scanner.GetLineAndCharacterOfPosition(literalReader.sourceFile,
		scanner.GetTokenPosOfNode(node, literalReader.sourceFile, false))
	return line + 1
}

// readFile checks the file's statements are the one import and the one export default, then reads the literal.
func (literalReader *reader) readFile() (string, error) {
	var importDeclaration *ast.Node
	var exportAssignment *ast.Node
	for _, statement := range literalReader.sourceFile.Statements.Nodes {
		switch {
		case statement.Kind == ast.KindImportDeclaration:
			if importDeclaration != nil {
				return "", literalReader.refuse(
					statement,
					"a second import: the file imports only "+importStatement+" so remove this one",
				)
			}
			importError := literalReader.checkImport(statement)
			if importError != nil {
				return "", importError
			}
			importDeclaration = statement
		case statement.Kind == ast.KindExportAssignment && statement.AsExportAssignment().IsExportEquals:
			return "", literalReader.refuse(
				statement,
				"an `export =`: write `export default { ... } satisfies "+InterfaceName+";` instead",
			)
		case statement.Kind == ast.KindExportAssignment:
			// A decorator or a modifier before `export default` would be dropped from what is read, so it is refused.
			if hasModifiers(statement) {
				return "", literalReader.refuse(statement, "a decorator or modifier before `export default`: write "+
					"`export default { ... } satisfies "+InterfaceName+";` with nothing before it")
			}
			if exportAssignment != nil {
				return "", literalReader.refuse(
					statement,
					"a second `export default`: the file holds one settings object, so merge them into the first",
				)
			}
			exportAssignment = statement
		default:
			return "", literalReader.refuse(statement, "a statement other than the import and the `export default`: "+
				"cohere reads the settings without running them, so move the value into the object")
		}
	}

	if exportAssignment == nil {
		return "", literalReader.refuseAt(literalReader.firstTokenAfter(literalReader.sourceFile.EndOfFileToken),
			"no `export default`: write `export default { ... } satisfies "+InterfaceName+";`")
	}
	if importDeclaration == nil {
		return "", literalReader.refuse(
			exportAssignment,
			"no import: write "+importStatement+" above the settings so the file type-checks",
		)
	}

	return literalReader.readExport(exportAssignment)
}

// checkImport refuses an import that is anything but the type-only import of the settings type, unrenamed.
func (literalReader *reader) checkImport(declaration *ast.Node) error {
	importDeclaration := declaration.AsImportDeclaration()
	why := "an import of something else: the file imports only " + importStatement + " so write exactly that"

	clause := importDeclaration.ImportClause
	if clause == nil || clause.AsImportClause().PhaseModifier != ast.KindTypeKeyword || clause.Name() != nil {
		return literalReader.refuse(declaration, why)
	}
	bindings := clause.AsImportClause().NamedBindings
	if bindings == nil || bindings.Kind != ast.KindNamedImports || len(bindings.AsNamedImports().Elements.Nodes) != 1 {
		return literalReader.refuse(declaration, why)
	}
	specifier := bindings.AsNamedImports().Elements.Nodes[0]
	if specifier.AsImportSpecifier().IsTypeOnly || specifier.AsImportSpecifier().PropertyName != nil ||
		specifier.Name().Text() != InterfaceName {
		return literalReader.refuse(declaration, why)
	}
	moduleSpecifier := importDeclaration.ModuleSpecifier
	if moduleSpecifier.Kind != ast.KindStringLiteral ||
		moduleSpecifier.Text() != ModuleSpecifier ||
		importDeclaration.Attributes != nil {
		return literalReader.refuse(declaration, why)
	}
	return nil
}

// readExport reads the object literal an `export default <literal> satisfies CohereConfigurationInterface` holds.
func (literalReader *reader) readExport(assignment *ast.Node) (string, error) {
	expression := assignment.AsExportAssignment().Expression
	if expression.Kind != ast.KindSatisfiesExpression {
		// What the export holds is refused for itself first, a call or a cast, since that is the first thing to fix.
		if _, valueError := literalReader.readValue(expression); valueError != nil {
			return "", valueError
		}
		return "", literalReader.refuse(expression, "an `export default` with no `satisfies`: write `satisfies "+
			InterfaceName+"` after the object so a typo is caught where it is typed")
	}

	satisfies := expression.AsSatisfiesExpression()
	typeNode := satisfies.Type
	if typeNode.Kind != ast.KindTypeReference ||
		typeNode.AsTypeReferenceNode().TypeName.Kind != ast.KindIdentifier ||
		typeNode.AsTypeReferenceNode().TypeName.Text() != InterfaceName {
		return "", literalReader.refuse(typeNode, "a `satisfies` of another type: write `satisfies "+InterfaceName+"`")
	}
	if typeNode.AsTypeReferenceNode().TypeArguments != nil {
		return "", literalReader.refuse(
			typeNode,
			"type arguments on `"+InterfaceName+"`: write `satisfies "+InterfaceName+"` with none",
		)
	}
	if satisfies.Expression.Kind != ast.KindObjectLiteralExpression {
		return "", literalReader.refuse(
			satisfies.Expression,
			"settings that are not an object: write `{ ... }` before `satisfies`",
		)
	}
	return literalReader.readValue(satisfies.Expression)
}

// readValue is the JSON for one expression, refusing every kind that is not a plain value.
func (literalReader *reader) readValue(expression *ast.Node) (string, error) {
	switch expression.Kind {
	case ast.KindObjectLiteralExpression:
		return literalReader.readObject(expression)
	case ast.KindArrayLiteralExpression:
		return literalReader.readArray(expression)
	case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
		return quote(expression.Text()), nil
	case ast.KindNumericLiteral:
		return literalReader.readNumber(expression, "")
	case ast.KindPrefixUnaryExpression:
		return literalReader.readNegative(expression)
	case ast.KindTrueKeyword:
		return "true", nil
	case ast.KindFalseKeyword:
		return "false", nil
	case ast.KindNullKeyword:
		return "null", nil
	}
	return "", literalReader.refuse(expression, valueRefusal(expression.Kind))
}

// readNegative is the JSON for a minus sign before a number, the one unary operator the file accepts.
func (literalReader *reader) readNegative(expression *ast.Node) (string, error) {
	prefix := expression.AsPrefixUnaryExpression()
	if prefix.Operator != ast.KindMinusToken || prefix.Operand.Kind != ast.KindNumericLiteral {
		return "", literalReader.refuse(
			expression,
			"an operator before a value: cohere reads its settings without running them, so write the value itself",
		)
	}
	return literalReader.readNumber(prefix.Operand, "-")
}

// readNumber is a numeric literal's source text when JSON accepts it as written. The parser's own text for a number
// is its value ("16" for 0x10), so the source text is what is checked and what is kept.
func (literalReader *reader) readNumber(literal *ast.Node, sign string) (string, error) {
	start := scanner.GetTokenPosOfNode(literal, literalReader.sourceFile, false)
	sourceText := literalReader.sourceFile.Text()[start:literal.End()]
	if !jsonNumber.MatchString(sourceText) {
		return "", literalReader.refuse(
			literal,
			"the number `"+sourceText+"` is not a JSON number: write it as a decimal number such as 120 or 0.5",
		)
	}
	return sign + sourceText, nil
}

// readArray is the JSON for an array literal.
func (literalReader *reader) readArray(literal *ast.Node) (string, error) {
	var output strings.Builder
	output.WriteString("[")
	for index, element := range literal.AsArrayLiteralExpression().Elements.Nodes {
		if index > 0 {
			output.WriteString(",")
		}
		switch element.Kind {
		case ast.KindSpreadElement:
			return "", literalReader.refuse(
				element,
				"a spread element: cohere reads its settings without running them, so write the items themselves",
			)
		case ast.KindOmittedExpression:
			// An empty slot has no token of its own, so the error sits on the comma that closes it.
			return "", literalReader.refuseAt(
				literalReader.firstTokenAfter(element),
				"an empty slot in an array: write the value, or null",
			)
		}
		value, valueError := literalReader.readValue(element)
		if valueError != nil {
			return "", valueError
		}
		output.WriteString(value)
	}
	output.WriteString("]")
	return output.String(), nil
}

// readObject is the JSON for an object literal, keys in source order, refusing a key written twice.
func (literalReader *reader) readObject(literal *ast.Node) (string, error) {
	var output strings.Builder
	output.WriteString("{")
	firstLines := map[string]int{}
	for index, property := range literal.AsObjectLiteralExpression().Properties.Nodes {
		if property.Kind != ast.KindPropertyAssignment {
			return "", literalReader.refuse(property, propertyRefusal(property.Kind))
		}
		// `a?: 1`, `a!: 1`, `public a: 1` and `async a: 1` parse as a property and would read as `a: 1`, so each is
		// refused rather than read as less than its author wrote.
		if hasModifiers(property) || property.PostfixToken() != nil || property.AsPropertyAssignment().Type != nil {
			return "", literalReader.refuse(property, "a key with a modifier, a type or a `?` or `!` after it: write "+
				"`name: value` and nothing more")
		}
		name := property.Name()
		switch name.Kind {
		case ast.KindIdentifier, ast.KindStringLiteral:
		case ast.KindComputedPropertyName:
			return "", literalReader.refuse(property, "a computed key: write the key as a name or a string")
		case ast.KindNumericLiteral:
			return "", literalReader.refuse(property, "a numeric key: write the key as a string such as '120'")
		default:
			return "", literalReader.refuse(
				property,
				"a key that is not a name or a string: write the key as a name or a string",
			)
		}
		key := name.Text()
		firstLine, seen := firstLines[key]
		if seen {
			return "", literalReader.refuse(name, fmt.Sprintf(
				"the key `%s` is written twice in this object, first on line %d: "+
					"JSON keeps only the last value, so keep one", key, firstLine))
		}
		firstLines[key] = literalReader.lineOf(name)

		value, valueError := literalReader.readValue(property.AsPropertyAssignment().Initializer)
		if valueError != nil {
			return "", valueError
		}
		if index > 0 {
			output.WriteString(",")
		}
		output.WriteString(quote(key))
		output.WriteString(":")
		output.WriteString(value)
	}
	output.WriteString("}")
	return output.String(), nil
}

// hasModifiers reports whether node is written with a modifier or a decorator.
func hasModifiers(node *ast.Node) bool {
	modifiers := node.Modifiers()
	return modifiers != nil && len(modifiers.Nodes) > 0
}
