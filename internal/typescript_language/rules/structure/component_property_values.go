package structure

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// libraryWritesValue reports whether the library itself writes value among what component takes for propertyName:
// `Pulse` of `variant?: 'Pulse' | ButtonVariant`. It reads the property's type as written, from a declaration in a
// file isCountedFile holds for, and not what the type comes to alone. A name reached through `keyof` may be one a
// project added to the interface, and the type doesn't say which.
//
// The properties are those the component's own declaration takes, and the element isn't asked. The checker answers
// that by resolving the element whole, its other attributes among them, and in a callback that would settle a
// parameter's type before the call around it is resolved (symbolNamedBy). It costs types all the same, so a rule asks
// only when it's about to report.
func libraryWritesValue(
	typeChecker *checker.Checker,
	component *ast.Symbol,
	propertyName string,
	value string,
	isCountedFile func(sourceFile *ast.SourceFile) bool,
) bool {
	componentType := checker.CheckerGetTypeOfSymbol(typeChecker, component)
	// A function or a wrapper such as `memo` gives is called with its properties, and a class is constructed with them.
	for _, signature := range append(type_checking.GetCallSignatures(typeChecker, componentType),
		type_checking.GetConstructSignatures(typeChecker, componentType)...) {
		if len(signature.Parameters()) == 0 {
			continue
		}
		taken := checker.CheckerGetTypeOfSymbol(typeChecker, signature.Parameters()[0])
		// Each part of a union by itself, since the whole union has only the properties every part has.
		for _, properties := range type_checking.UnionTypeParts(taken) {
			property := checker.CheckerGetPropertyOfType(typeChecker, properties, propertyName)
			// A property two types declare is one they agree on, so a string only one of them writes isn't taken.
			if property == nil || !checker.CheckerIsTypeAssignableTo(typeChecker,
				typeChecker.GetStringLiteralType(value), checker.CheckerGetTypeOfSymbol(typeChecker, property)) {
				continue
			}
			for _, declaration := range property.Declarations() {
				if isCountedFile(ast.GetSourceFileOfNode(declaration)) &&
					typeWritesString(typeChecker, declaration.Type(), value, isCountedFile, nil) {
					return true
				}
			}
		}
	}
	return false
}

// typeWritesString reports whether a written type holds value as a string of its own: alone, in a union, in
// parentheses, or in an alias declared in a file isCountedFile holds for. within are the aliases it's being read inside
// of, which it doesn't enter again, so one that names itself ends.
func typeWritesString(
	typeChecker *checker.Checker,
	written *ast.Node,
	value string,
	isCountedFile func(sourceFile *ast.SourceFile) bool,
	within []*ast.Node,
) bool {
	if written == nil {
		return false
	}
	switch written.Kind {
	case ast.KindLiteralType:
		literal := written.AsLiteralTypeNode().Literal
		return ast.IsStringLiteralLike(literal) && literal.Text() == value
	case ast.KindParenthesizedType:
		return typeWritesString(typeChecker, written.Type(), value, isCountedFile, within)
	case ast.KindUnionType:
		for _, part := range written.AsUnionTypeNode().Types.Nodes {
			if typeWritesString(typeChecker, part, value, isCountedFile, within) {
				return true
			}
		}
	case ast.KindTypeReference:
		named := typeChecker.GetSymbolAtLocation(written.AsTypeReferenceNode().TypeName)
		if named == nil {
			return false
		}
		for _, declaration := range checker.SkipAlias(named, typeChecker).Declarations() {
			if declaration.Kind != ast.KindTypeAliasDeclaration || slices.Contains(within, declaration) ||
				!isCountedFile(ast.GetSourceFileOfNode(declaration)) {
				continue
			}
			inside := append(slices.Clone(within), declaration)
			if typeWritesString(typeChecker, declaration.Type(), value, isCountedFile, inside) {
				return true
			}
		}
	}
	return false
}
