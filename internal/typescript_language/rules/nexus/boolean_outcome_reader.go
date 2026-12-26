package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/react"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// thirdPartyRequestFieldNames are TanStack Query's field names, which Structure's older read and
// write hooks keep for their callers. A declaration carrying one beside its flag is that request
// shape, whose naming is not decided here. The skip retires when those hooks leave.
var thirdPartyRequestFieldNames = map[string]bool{
	"isLoading": true, "isPending": true, "isFetching": true, "isRefetching": true, "status": true,
}

// The words after a shape's own name that say what kind of declaration it is.
var (
	booleanOutcomeTypeRoleWords   = booleanVerbSet("interface type")
	booleanOutcomeSchemaRoleWords = booleanVerbSet("output schema")
)

// booleanOutcome is a shape that says how something went in one boolean.
type booleanOutcome struct {
	// flag is the member that says it.
	flag *ast.Node
	// isLone is whether the flag is all the shape holds.
	isLone bool
	place  booleanOutcomePlace
}

// booleanOutcomePlace is where a shape is written, as far as what a flag in it means depends on it.
type booleanOutcomePlace struct {
	// name is the interface's, the alias's, or the const's an output schema is held by, and empty for a shape with no
	// name of its own, a return type's among them.
	name     string
	nameKind booleanOutcomeNameKind
	// declaration is how a message names the shape.
	declaration string
	// subject is the name a message makes its suggestion from: the shape's own, or its function's.
	subject string
	// isWholeResult is whether the shape is all that something answers, so a flag alone in it is all its caller learns.
	isWholeResult bool
}

// booleanOutcomeOf is the outcome a shape is, an interface, a type literal or an object literal, and nil when it is
// none. nexus/consistency-no-boolean-outcome reports its flag, and nexus/consistency-require-boolean-name asks the same
// question and leaves the flag to that rule, since its repair is a named outcome, not a better name for the boolean.
//
// The names are read first, which nearly every shape stops at, and the checker is asked only of a shape that holds a
// flag by its name. program is the rule's own, handed in by name so each rule declares what this reads of it: its
// `paths` and which declarations are the default library's. fields reads the file's schema fields through its checker,
// and is nil where there is none, which leaves interfaces and type aliases.
func booleanOutcomeOf(program rule.Program, fields *schemaFieldReader, shape *ast.Node) *booleanOutcome {
	members := booleanOutcomeMembers(shape)
	if !slices.ContainsFunc(members, isBooleanOutcomeFlagMember) {
		return nil
	}
	place, isPlace := booleanOutcomePlaceOf(program, fields, shape)
	if !isPlace || place.nameKind == booleanOutcomeNameState {
		return nil
	}
	flag := booleanOutcomeFlagAmong(fields, members)
	// A type or a schema named External writes down a shape someone outside the project decides. The flag is asked,
	// through the helper the name rules ask, so every rule draws a contract's edge in one place.
	if flag == nil || rule.IsExternalContractMember(flag) {
		return nil
	}
	if len(members) == 1 && !extendsAnother(shape) {
		if !place.isWholeResult {
			// A flag on its own is state, wherever the shape isn't all that something answers.
			return nil
		}
		return &booleanOutcome{flag: flag, isLone: true, place: place}
	}

	hasCompanion := false
	names := map[string]bool{}
	for _, member := range members {
		name := booleanOutcomeMemberName(member)
		names[name] = true
		hasCompanion = hasCompanion || (member != flag && isResultCompanionName(name))
	}
	if !hasCompanion {
		return nil
	}
	for name := range thirdPartyRequestFieldNames {
		if names[name] {
			return nil
		}
	}
	// isSuccess and isError together describe one settled state from two sides, which is TanStack Query's shape too.
	if names["isSuccess"] && names["isError"] {
		return nil
	}
	if place.nameKind != booleanOutcomeNameResult &&
		(slices.ContainsFunc(members, func(member *ast.Node) bool { return describesAThing(fields, member) }) ||
			inheritsFromAThing(fields, shape)) {
		return nil
	}
	return &booleanOutcome{flag: flag, place: place}
}

// isBooleanOutcomeFlag reports a name, node, that is the flag of an outcome, which
// nexus/consistency-no-boolean-outcome reports.
func isBooleanOutcomeFlag(program rule.Program, fields *schemaFieldReader, node *ast.Node) bool {
	member := node.Parent
	switch member.Kind {
	case ast.KindPropertySignature, ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
	default:
		return false
	}
	outcome := booleanOutcomeOf(program, fields, member.Parent)
	return outcome != nil && outcome.flag == member
}

// booleanOutcomeMembers are the members a shape is written with, and none for any other node.
func booleanOutcomeMembers(shape *ast.Node) []*ast.Node {
	var members *ast.NodeList
	switch shape.Kind {
	case ast.KindInterfaceDeclaration:
		members = shape.AsInterfaceDeclaration().Members
	case ast.KindTypeLiteral:
		members = shape.AsTypeLiteralNode().Members
	case ast.KindObjectLiteralExpression:
		members = shape.AsObjectLiteralExpression().Properties
	}
	if members == nil {
		return nil
	}
	return members.Nodes
}

// booleanOutcomeMemberName is the name a field is written with, and empty for one written in quotes or brackets and
// for a member that is no field: a method, an index signature, a spread.
func booleanOutcomeMemberName(member *ast.Node) string {
	switch member.Kind {
	case ast.KindPropertySignature, ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
		if name := member.Name(); name != nil && name.Kind == ast.KindIdentifier {
			return name.Text()
		}
	}
	return ""
}

// isBooleanOutcomeFlagMember reports a member with a flag's name, and in a type, one that is a bare boolean. A literal
// `success: true` is an arm of a union that is told apart already.
func isBooleanOutcomeFlagMember(member *ast.Node) bool {
	if !isBooleanOutcomeFlagName(booleanOutcomeMemberName(member)) {
		return false
	}
	return member.Kind != ast.KindPropertySignature ||
		(member.Type() != nil && member.Type().Kind == ast.KindBooleanKeyword)
}

// booleanOutcomeFlagAmong is the first member that is a flag, and nil when a schema's field has the name and holds
// something else.
func booleanOutcomeFlagAmong(fields *schemaFieldReader, members []*ast.Node) *ast.Node {
	for _, member := range members {
		if isBooleanOutcomeFlagMember(member) &&
			(member.Kind == ast.KindPropertySignature || holdsBareBoolean(fields, member)) {
			return member
		}
	}
	return nil
}

// holdsBareBoolean reports a schema's field that holds true or false and nothing else, but undefined where it is
// optional, as a `?` leaves a type's.
func holdsBareBoolean(fields *schemaFieldReader, member *ast.Node) bool {
	held := fields.typesHeld(member.Name())
	return len(held) > 0 && !slices.ContainsFunc(held, func(each *checker.Type) bool {
		booleans := 0
		for part := range type_checking.UnionTypePartsSequence(each) {
			switch {
			case part.Flags()&checker.TypeFlagsBooleanLike != 0:
				booleans++
			case part.Flags()&checker.TypeFlagsUndefined == 0:
				return true
			}
		}
		// A boolean is the union of its two literals.
		return booleans != 2
	})
}

// describesAThing reports a field that is neither a flag nor a companion and is always there. What a result holds
// beside its flag depends on how it went, so it may be missing, `orderId?`. A field that can't be is true of the thing
// the shape describes, a job's `id` or `startedAt`, and the flag is that thing's state. A schema's member that can't be
// read may be such a field, so it counts as one.
func describesAThing(fields *schemaFieldReader, member *ast.Node) bool {
	if isResultFieldName(booleanOutcomeMemberName(member)) {
		return false
	}
	switch member.Kind {
	case ast.KindPropertySignature:
		return member.QuestionToken() == nil && !admitsNoValueAsWritten(member.Type())
	case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
		held := fields.typesHeld(member.Name())
		return !slices.ContainsFunc(held, admitsNoValue)
	case ast.KindSpreadAssignment:
		return true
	}
	return false
}

// inheritsFromAThing reports an interface that extends one with a field describesAThing would say yes to, `FailedJob`
// extending `Job`, each read by its type since it is written elsewhere. A type that can't be resolved may hold such a
// field, so it counts as one. With no checker an interface is judged by its own members.
func inheritsFromAThing(fields *schemaFieldReader, shape *ast.Node) bool {
	if fields == nil || !extendsAnother(shape) {
		return false
	}
	typeChecker := fields.typeChecker
	for _, extended := range ast.GetExtendsHeritageClauseElements(shape) {
		inherited := typeChecker.GetTypeAtLocation(extended)
		if inherited == nil || type_checking.IsTypeAnyType(inherited) {
			return true
		}
		for _, property := range typeChecker.GetPropertiesOfType(inherited) {
			// A method is no field, as one of the shape's own is none.
			if property.Flags()&(ast.SymbolFlagsOptional|ast.SymbolFlagsMethod) == 0 &&
				!isResultFieldName(property.Name()) && !admitsNoValue(typeChecker.GetTypeOfSymbol(property)) {
				return true
			}
		}
	}
	return false
}

// admitsNoValue reports a type that is undefined or null, or a union with one of them.
func admitsNoValue(valueType *checker.Type) bool {
	return slices.ContainsFunc(type_checking.UnionTypeParts(valueType), func(part *checker.Type) bool {
		return part.Flags()&(checker.TypeFlagsUndefined|checker.TypeFlagsNull) != 0
	})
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

// extendsAnother reports an interface that holds another's members too, so one member of its own isn't all it holds.
func extendsAnother(shape *ast.Node) bool {
	return shape.Kind == ast.KindInterfaceDeclaration && shape.AsInterfaceDeclaration().HeritageClauses != nil
}

// booleanOutcomePlaceOf is where a shape is written, and false where a flag in it is never judged: a literal inside a
// field, a parameter's type, a member of a union.
func booleanOutcomePlaceOf(
	program rule.Program,
	fields *schemaFieldReader,
	shape *ast.Node,
) (booleanOutcomePlace, bool) {
	switch {
	case shape.Kind == ast.KindInterfaceDeclaration:
		return declaredOutcomePlace(shape, "interface"), true
	case shape.Kind == ast.KindTypeLiteral && shape.Parent.Kind == ast.KindTypeAliasDeclaration:
		// Only a bare type literal is a struct. A union alias is already discriminated and is the shape this rule
		// steers toward.
		return declaredOutcomePlace(shape.Parent, "type"), true
	case fields == nil:
	case shape.Kind == ast.KindTypeLiteral:
		if function := functionReturning(program, fields.typeChecker, shape); function != nil {
			return returnedOutcomePlace(function), true
		}
	case shape.Kind == ast.KindObjectLiteralExpression:
		if output := outputSchemaOf(program, fields.typeChecker, shape); output != nil {
			return outputOutcomePlace(output), true
		}
	}
	return booleanOutcomePlace{}, false
}

// declaredOutcomePlace is the place of an interface or a type alias. A flag alone in one is state unless the name says
// it is how something went.
func declaredOutcomePlace(declaration *ast.Node, kind string) booleanOutcomePlace {
	name := declaration.Name().Text()
	nameKind := booleanOutcomeNameKindOf(name, booleanOutcomeTypeRoleWords)
	return booleanOutcomePlace{
		name:          name,
		nameKind:      nameKind,
		declaration:   kind + " " + name,
		subject:       name,
		isWholeResult: nameKind == booleanOutcomeNameResult,
	}
}

// returnedOutcomePlace is the place of a function's return type, which has no name, so a message names the function. A
// React hook answers what something is now each time its component renders, not how an operation went.
func returnedOutcomePlace(function *ast.Node) booleanOutcomePlace {
	place := booleanOutcomePlace{declaration: "a function's return type", isWholeResult: true}
	if name := outcomeFunctionName(function); name != "" {
		place.subject = name
		place.declaration = "the return type of " + name
		if react.IsHookName(name) {
			place.nameKind = booleanOutcomeNameState
		}
	}
	return place
}

// outcomeFunctionName is the name a function is written or held under, a member's that is typed as one among them, and
// empty for one with none.
func outcomeFunctionName(function *ast.Node) string {
	named := function
	if function.Name() == nil {
		named = function.Parent
		for named != nil && (named.Kind == ast.KindParenthesizedExpression || named.Kind == ast.KindParenthesizedType) {
			named = named.Parent
		}
	}
	if named == nil {
		return ""
	}
	switch named.Kind {
	case ast.KindFunctionDeclaration, ast.KindFunctionExpression, ast.KindMethodDeclaration, ast.KindMethodSignature,
		ast.KindVariableDeclaration, ast.KindParameter, ast.KindPropertyAssignment, ast.KindPropertyDeclaration,
		ast.KindPropertySignature, ast.KindTypeAliasDeclaration:
		if name := named.Name(); name != nil && name.Kind == ast.KindIdentifier {
			return name.Text()
		}
	}
	return ""
}

// outputOutcomePlace is the place of the fields handed to a call of `Schema.output`, named by the const that holds the
// schema, through whatever modifiers follow the call.
func outputOutcomePlace(output *ast.Node) booleanOutcomePlace {
	place := booleanOutcomePlace{declaration: "an output schema", isWholeResult: true}
	current := output
	for {
		parent := current.Parent
		switch parent.Kind {
		case ast.KindParenthesizedExpression, ast.KindAsExpression, ast.KindSatisfiesExpression:
		case ast.KindPropertyAccessExpression, ast.KindCallExpression:
			if parent.Expression() != current {
				return place
			}
		case ast.KindVariableDeclaration:
			if name := parent.Name(); name.Kind == ast.KindIdentifier {
				place.name = name.Text()
				place.nameKind = booleanOutcomeNameKindOf(place.name, booleanOutcomeSchemaRoleWords)
				place.declaration = "schema " + place.name
				place.subject = place.name
			}
			return place
		default:
			return place
		}
		current = parent
	}
}

// functionReturning is the function whose written return type a type literal is: alone, beside undefined or null, or
// what its Promise resolves to. A getter's type is a member's, and a constructor answers its class.
func functionReturning(program rule.Program, typeChecker *checker.Checker, literal *ast.Node) *ast.Node {
	current := literal
	for {
		parent := current.Parent
		switch parent.Kind {
		case ast.KindParenthesizedType:
		case ast.KindUnionType:
			if slices.ContainsFunc(parent.AsUnionTypeNode().Types.Nodes, func(alternative *ast.Node) bool {
				return alternative != current && !admitsNoValueAsWritten(alternative)
			}) {
				return nil
			}
		case ast.KindTypeReference:
			if !isPromiseReference(program, typeChecker, parent) {
				return nil
			}
		case ast.KindFunctionDeclaration, ast.KindFunctionExpression, ast.KindArrowFunction, ast.KindMethodDeclaration,
			ast.KindMethodSignature, ast.KindFunctionType, ast.KindCallSignature:
			// A parameter and a type parameter each hold their type themselves, so what is left is the return type.
			return parent
		default:
			return nil
		}
		current = parent
	}
}

// isPromiseReference reports a reference to the default library's Promise, told by its symbol, so a type of ours under
// the name is none.
func isPromiseReference(program rule.Program, typeChecker *checker.Checker, reference *ast.Node) bool {
	symbol := typeChecker.GetSymbolAtLocation(reference.AsTypeReferenceNode().TypeName)
	return symbol != nil && symbol.Name() == "Promise" && rule.IsSymbolFromDefaultLibrary(program, symbol)
}

// outputSchemaOf is the call of Nexus's `Schema.output` an object literal is the fields of, and nil for any other
// literal. The builder is told by where it is declared, through any import, so a look-alike's is none.
func outputSchemaOf(program rule.Program, typeChecker *checker.Checker, literal *ast.Node) *ast.Node {
	fields := literal
	for fields.Parent.Kind == ast.KindParenthesizedExpression || fields.Parent.Kind == ast.KindAsExpression ||
		fields.Parent.Kind == ast.KindSatisfiesExpression {
		fields = fields.Parent
	}
	call := fields.Parent
	if call.Kind != ast.KindCallExpression {
		return nil
	}
	builder := schemaCalleeSymbol(typeChecker, call.Expression())
	if builder == nil || builder.Name() != schemaFieldOutputName ||
		!slices.ContainsFunc(builder.Declarations(), func(declaration *ast.Node) bool {
			return mapped_module.IsDeclaredIn(program, schemaFieldModule, declaration)
		}) {
		return nil
	}
	return call
}
