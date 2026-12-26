package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// booleanOutcomeField is one field a shape holds, as far as nexus/consistency-no-boolean-outcome asks about it: a
// property, a method or an accessor, a schema's field, and a spread, whose fields aren't read.
type booleanOutcomeField struct {
	// name is empty for a field written in quotes or brackets, and for a spread.
	name string
	// isOwn is whether the shape is written with it, in any of an interface's pieces, rather than inheriting it.
	isOwn bool
	// isOptional is whether it is written with a `?`.
	isOptional bool
	// mayBeMissing is whether it is optional or its type admits undefined or null. One that can't be read may not be.
	mayBeMissing bool
	// isFunction and isBoolean are whether it holds a function or a boolean and nothing else, undefined and null aside.
	isFunction bool
	isBoolean  bool
}

// isCompanion reports a field that holds what an operation gave back or why it failed. A handler, `clearError`, and a
// switch, `showErrors`, hold neither.
func (field booleanOutcomeField) isCompanion() bool {
	return isResultCompanionName(field.name) && !field.isFunction && !field.isBoolean
}

// describesAThing reports a field that is always there and isn't what a result always holds. What a result holds
// beside its flag depends on how it went, so it may be missing, `orderId?`. A field that can't be is true of the thing
// the shape describes, a job's `id` or its `retry()`, and the flag is that thing's state. A boolean under a
// companion's name, `error` beside `success`, is a second flag and says neither. names are those of every field beside
// it.
func (field booleanOutcomeField) describesAThing(names map[string]bool) bool {
	if field.mayBeMissing {
		return false
	}
	return field.isFunction || !(isBooleanOutcomeFlagName(field.name) || isResultCompanionName(field.name) ||
		isResultEnvelopeName(field.name, names))
}

// booleanOutcomeFieldsOf is every field a shape holds, an interface's in all its pieces and those it inherits. fields
// is nil without a checker, which leaves the members written in shape itself, each by its type as written.
func booleanOutcomeFieldsOf(fields *schemaFieldReader, shape *ast.Node) []booleanOutcomeField {
	held := []booleanOutcomeField{}
	switch {
	case shape.Kind == ast.KindObjectLiteralExpression:
		for _, member := range booleanOutcomeMembers(shape) {
			held = append(held, booleanOutcomeSchemaField(fields, member))
		}
	case fields == nil:
		for _, member := range booleanOutcomeMembers(shape) {
			if member.Name() != nil {
				held = append(held, booleanOutcomeWrittenField(member))
			}
		}
	default:
		pieces := []*ast.Node{shape}
		shapeType := fields.typeChecker.GetTypeAtLocation(shape)
		if shape.Kind == ast.KindInterfaceDeclaration {
			// The name's symbol is the merged one, which holds the pieces other files declare too.
			if symbol := fields.typeChecker.GetSymbolAtLocation(shape.Name()); symbol != nil {
				pieces = symbol.Declarations()
			}
		}
		for _, property := range fields.typeChecker.GetPropertiesOfType(shapeType) {
			held = append(held, booleanOutcomeTypeField(fields.typeChecker, property, pieces))
		}
		// A type that can be called is a function with fields on it, or a class, and its call is there as a method is.
		if len(fields.typeChecker.GetSignaturesOfType(shapeType, checker.SignatureKindCall)) > 0 ||
			len(fields.typeChecker.GetSignaturesOfType(shapeType, checker.SignatureKindConstruct)) > 0 {
			held = append(held, booleanOutcomeField{isFunction: true})
		}
	}
	return held
}

// booleanOutcomeSchemaField reads a member of the fields handed to `Schema.output`. A spread is a field that can't be
// read.
func booleanOutcomeSchemaField(fields *schemaFieldReader, member *ast.Node) booleanOutcomeField {
	field := booleanOutcomeField{name: booleanOutcomeMemberName(member), isOwn: true}
	if member.Kind == ast.KindPropertyAssignment || member.Kind == ast.KindShorthandPropertyAssignment {
		field.readTypes(fields.typeChecker, fields.typesHeld(member.Name()))
	}
	return field
}

// booleanOutcomeTypeField reads a property of a type by the checker. pieces are the declarations the shape is written
// in.
func booleanOutcomeTypeField(
	typeChecker *checker.Checker,
	property *ast.Symbol,
	pieces []*ast.Node,
) booleanOutcomeField {
	field := booleanOutcomeField{name: property.Name(), isOptional: property.Flags()&ast.SymbolFlagsOptional != 0}
	field.readTypes(typeChecker, []*checker.Type{typeChecker.GetTypeOfSymbol(property)})
	field.mayBeMissing = field.mayBeMissing || field.isOptional
	for _, declaration := range property.Declarations() {
		if slices.Contains(pieces, declaration.Parent) {
			field.isOwn = true
			field.name = booleanOutcomeMemberName(declaration)
		}
		// Without strict null checks a type leaves out the null it is written with.
		if declaration.Kind == ast.KindPropertySignature && admitsNoValueAsWritten(declaration.Type()) {
			field.mayBeMissing = true
		}
	}
	return field
}

// booleanOutcomeWrittenField reads a member of an interface or a type literal as it is written.
func booleanOutcomeWrittenField(member *ast.Node) booleanOutcomeField {
	isOptional := member.QuestionToken() != nil
	written := member.Type()
	isMethod := member.Kind == ast.KindMethodSignature
	return booleanOutcomeField{
		name:         booleanOutcomeMemberName(member),
		isOwn:        true,
		isOptional:   isOptional,
		mayBeMissing: isOptional || (!isMethod && admitsNoValueAsWritten(written)),
		// A method has no name here, so it is no companion and needs nothing said of it.
		isFunction: !isMethod && written != nil && written.Kind == ast.KindFunctionType,
		isBoolean:  !isMethod && written != nil && written.Kind == ast.KindBooleanKeyword,
	}
}

// readTypes sets what a field holds by its types, one for each schema it may be, and nothing where there is none.
func (field *booleanOutcomeField) readTypes(typeChecker *checker.Checker, held []*checker.Type) {
	functions, booleans, others := 0, 0, 0
	for _, each := range held {
		for part := range type_checking.UnionTypePartsSequence(each) {
			switch {
			case part.Flags()&(checker.TypeFlagsUndefined|checker.TypeFlagsNull) != 0:
				field.mayBeMissing = true
			case part.Flags()&checker.TypeFlagsBooleanLike != 0:
				booleans++
			case len(typeChecker.GetSignaturesOfType(part, checker.SignatureKindCall)) > 0:
				functions++
			default:
				others++
			}
		}
	}
	field.isFunction = functions > 0 && booleans == 0 && others == 0
	field.isBoolean = booleans > 0 && functions == 0 && others == 0
}

// extendsWhatCannotBeResolved reports an interface that extends a type the checker couldn't find, which may hold any
// field.
func extendsWhatCannotBeResolved(fields *schemaFieldReader, shape *ast.Node) bool {
	return fields != nil && extendsAnother(shape) &&
		slices.ContainsFunc(ast.GetExtendsHeritageClauseElements(shape), func(extended *ast.Node) bool {
			inherited := fields.typeChecker.GetTypeAtLocation(extended)
			return inherited == nil || type_checking.IsTypeAnyType(inherited)
		})
}

// extendsAnother reports an interface that holds another's members too, so one member of its own isn't all it holds.
func extendsAnother(shape *ast.Node) bool {
	return shape.Kind == ast.KindInterfaceDeclaration && shape.AsInterfaceDeclaration().HeritageClauses != nil
}

// admitsNoValueAsWritten reports a type written as undefined or null, or as a union with one of them.
func admitsNoValueAsWritten(typeNode *ast.Node) bool {
	if typeNode == nil {
		return false
	}
	switch typeNode.Kind {
	case ast.KindUndefinedKeyword:
		return true
	case ast.KindLiteralType:
		return typeNode.AsLiteralTypeNode().Literal.Kind == ast.KindNullKeyword
	case ast.KindParenthesizedType:
		return admitsNoValueAsWritten(typeNode.AsParenthesizedTypeNode().Type)
	case ast.KindUnionType:
		return slices.ContainsFunc(typeNode.AsUnionTypeNode().Types.Nodes, admitsNoValueAsWritten)
	}
	return false
}
