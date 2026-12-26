package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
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
	// subject is the name a message makes its suggestion from: the shape's own, or its function's, and empty for none.
	subject string
	// isDeclared is whether it is an interface or an alias, whose name can say it is a state.
	isDeclared bool
	// isPromised is whether it is a function's promised answer.
	isPromised bool
	// isSchema is whether subject is a const that holds a schema, which a suggestion names as one.
	isSchema bool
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
	flags := []*ast.Node{}
	for _, member := range members {
		// A schema's field may have a flag's name and hold something else.
		if isBooleanOutcomeFlagMember(member) &&
			(member.Kind == ast.KindPropertySignature || holdsBareBoolean(fields, member)) {
			flags = append(flags, member)
		}
	}
	// A type or a schema named External writes down a shape someone outside the project decides. A flag is asked,
	// through the helper the name rules ask, so every rule draws a contract's edge in one place.
	if len(flags) == 0 || rule.IsExternalContractMember(flags[0]) {
		return nil
	}
	held := booleanOutcomeFieldsOf(fields, shape)
	if len(members) == 1 && len(held) == 1 && !extendsAnother(shape) {
		if !place.isWholeResult {
			// A flag on its own is state, wherever the shape isn't all that something answers.
			return nil
		}
		return &booleanOutcome{flag: flags[0], isLone: true, place: place}
	}
	flag := booleanOutcomeFlagWithCompanion(flags, held, place)
	if flag == nil {
		return nil
	}

	names := map[string]bool{}
	for _, field := range held {
		names[field.name] = true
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
	// A shape whose every field may be left out is a change to something, or a filter for it.
	if !place.isWholeResult &&
		!slices.ContainsFunc(held, func(field booleanOutcomeField) bool { return !field.isOptional }) {
		return nil
	}
	if place.nameKind != booleanOutcomeNameResult && (extendsWhatCannotBeResolved(fields, shape) ||
		slices.ContainsFunc(held, func(field booleanOutcomeField) bool { return field.describesAThing(names) })) {
		return nil
	}
	return &booleanOutcome{flag: flag, place: place}
}

// booleanOutcomeFlagWithCompanion is the first of a shape's flags that has a companion among the fields it is written
// with, and nil when none has. One that says error, `isError`, has only a companion that says why: beside a message, a
// value or data it says how to draw or read what they hold. In a shape that is all something answers it says how that
// went, so there it has every companion.
func booleanOutcomeFlagWithCompanion(
	flags []*ast.Node,
	held []booleanOutcomeField,
	place booleanOutcomePlace,
) *ast.Node {
	for _, flag := range flags {
		needsError := !place.isWholeResult && isErrorFlagName(booleanOutcomeMemberName(flag))
		if slices.ContainsFunc(held, func(field booleanOutcomeField) bool {
			return field.isOwn && field.isCompanion() && (!needsError || isErrorCompanionName(field.name))
		}) {
			return flag
		}
	}
	return nil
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
	// The member's own name is read first, so a shape's members aren't all read again for each of them.
	if !isBooleanOutcomeFlagMember(member) {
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

// booleanOutcomeMemberName is the name a field is written with, and empty for one written in quotes or brackets, for a
// method and an accessor, whose names say what they do, and for an index signature and a spread.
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
		if function := functionPromising(program, fields.typeChecker, shape); function != nil {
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
	if isHookAnswerName(name) {
		nameKind = booleanOutcomeNameState
	}
	return booleanOutcomePlace{
		name:          name,
		nameKind:      nameKind,
		declaration:   kind + " " + name,
		subject:       name,
		isDeclared:    true,
		isWholeResult: nameKind == booleanOutcomeNameResult,
	}
}

// returnedOutcomePlace is the place of a function's return type, which has no name, so a message names the function.
func returnedOutcomePlace(function *ast.Node) booleanOutcomePlace {
	place := booleanOutcomePlace{declaration: "a function's return type", isPromised: true, isWholeResult: true}
	if name := outcomeFunctionName(function); name != "" {
		place.subject = name
		place.declaration = "the return type of " + name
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
		if name := named.Name(); name != nil &&
			(name.Kind == ast.KindIdentifier || name.Kind == ast.KindPrivateIdentifier) {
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
				place.isSchema = true
			}
			return place
		default:
			return place
		}
		current = parent
	}
}

// functionPromising is the function whose written return type is a Promise of a type literal, alone or beside undefined
// or null, inside the Promise or out. One that answers at once is none: a selector, a reducer and a store's snapshot
// say what something is now in the very shape an operation says how it went, and nothing written tells the two apart.
func functionPromising(program rule.Program, typeChecker *checker.Checker, literal *ast.Node) *ast.Node {
	current := literal
	isPromised := false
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
			isPromised = true
		case ast.KindFunctionDeclaration, ast.KindFunctionExpression, ast.KindArrowFunction, ast.KindMethodDeclaration,
			ast.KindMethodSignature, ast.KindFunctionType, ast.KindCallSignature:
			// A parameter and a type parameter each hold their type themselves, so what is left is the return type.
			if !isPromised {
				return nil
			}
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
