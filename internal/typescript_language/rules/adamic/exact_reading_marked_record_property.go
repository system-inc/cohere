package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

/*
 * # A marked readonly record on a readonly property (#3b0v08n, Adamic's ruling on form 3; this is 2b, the property)
 *
 * The marker on the value type of a readonly property signature's record, `readonly byStatus: Readonly<Record<K,
 * ExactType<V>>>`, says what 2a's parameter says (exact_reading_marked_record.go): each value the record holds carries
 * exactly the keys V names, so an element read through the property, `holder.byStatus[key]`, is exact for any key.
 * The record is written inline or through the one alias 2a's hop follows, keyed as 2a admits, on a property signature
 * that is no carrier and sits outside a declaration file (exactMarkedRecordPropertyMarker). On a writable property or
 * a writable Record the marker is misplaced, reported, and declares nothing.
 *
 * It rides the property contract (exact_property.go, exact_acquisition.go). Every slot where a value acquires a type
 * carrying the record (exactMarkedRecordNames) judges the value under the property by its origin
 * (exactAcquisition.recordHeld), as 2a judges a call's argument (exactMarkedRecordAcquired): a fresh literal of exact
 * values, another marked record, a parameter's or a read off another such property, a record built key by key, or an
 * unwidened literal binding nothing else touches, Adamic's pin refused among the rest. A source whose own type carries
 * the record keeps it where the value types fit (exactMarkedRecordFits). `any`, an assertion, a type argument and a
 * class implementing such a type are refused as the property contract refuses them, and no class field holds one.
 *
 * The record is one object every holder of the type reaches, so 2a's only-read rule holds wherever the property is
 * read, and is reported where it is broken (exactRecordPropertyUse), never by refusing trust in one function, which a
 * write in another would get past: a read of the property must be the object of a member read, neither written nor
 * deleted, a comparison or a test, a pass straight to a sealed marked record parameter (exact_record_seal.go), or a
 * value put under another such property. Anything else, `Object.assign`, an alias, a destructured binding, a pass to
 * any other call, can write a value no acquisition checked. A value of a type carrying the record, seen as a type
 * whose same-named property doesn't carry it (recordSeenAsUnmarked), is reported too, since a use through that view
 * is no use of the property.
 *
 * The property's whole type may also be a type parameter of its interface, of the type alias whose type literal holds
 * it, or of a function around it, whose constraint, as written, is the marked record (exactMarkedRecordTypeParameterOf,
 * Adamic's ruling): the holder's acquisitions are the check, each against the value type of its instantiation.
 * `Object.keys`, `Object.values` and `Object.entries` of the record read it (exact_reading_marked_record_yield.go).
 *
 * What it doesn't see: reflection over the holder, `Object.values(holder)`, `Object.entries(holder)` or a `for...in`,
 * which reaches the record without naming the property.
 */

// exactMarkedRecordPropertyMarker is the marker a property signature declares a marked record with, or nil: the
// signature sits outside a declaration file, its whole type, or `| undefined`, is the record as 2a reads one
// (exactMarkedRecordOf), never a function type a carrier holds, or a type parameter constrained to it
// (exactMarkedRecordTypeParameterOf), its key is one Adamic admits, and its V names no type parameter. Whether it is
// readonly is exactMarkedRecordPropertyDeclared's.
func exactMarkedRecordPropertyMarker(typeChecker *checker.Checker, declaration *ast.Node) *ast.Node {
	if declaration == nil || declaration.Kind != ast.KindPropertySignature || declaration.Type() == nil {
		return nil
	}
	if file := ast.GetSourceFileOfNode(declaration); file == nil || file.IsDeclarationFile {
		return nil
	}
	annotation := exactPastUndefined(declaration.Type())
	if annotation == nil {
		return nil
	}
	marker, key := exactMarkedRecordOf(typeChecker, annotation)
	if marker == nil {
		marker, key = exactMarkedRecordTypeParameterOf(typeChecker, annotation)
	}
	if marker == nil || !exactMarkedRecordKeyAllowed(typeChecker, key) ||
		exactMarkerTypeParameter(typeChecker, marker) != nil {
		return nil
	}
	return marker
}

/*
 * exactMarkedRecordTypeParameterOf is the marker and key of the marked record a property's whole type, annotation,
 * names through a type parameter (Adamic's ruling on 2b): one declared by an interface or a type alias, whose type
 * literal holds the property, or by a function around it, whose constraint, as written, is the marked record through
 * the one alias hop (exactMarkedRecordOf). The holder's acquisitions are the check, at whatever instantiation, so the
 * parameter declares something though no call binds it. A class's type parameter, a mapped type's, an `infer` and any
 * other annotation give nil and nil.
 */
func exactMarkedRecordTypeParameterOf(typeChecker *checker.Checker, annotation *ast.Node) (*ast.Node, *checker.Type) {
	if annotation.Kind != ast.KindTypeReference {
		return nil, nil
	}
	symbol := typeChecker.GetSymbolAtLocation(annotation.AsTypeReferenceNode().TypeName)
	if symbol == nil || symbol.Flags()&ast.SymbolFlagsTypeParameter == 0 || len(symbol.Declarations()) == 0 {
		return nil, nil
	}
	declaration := symbol.Declarations()[0]
	owner := declaration.Parent
	if owner == nil || owner.Kind != ast.KindInterfaceDeclaration && owner.Kind != ast.KindTypeAliasDeclaration &&
		!ast.IsFunctionLike(owner) {
		return nil, nil
	}
	// A missing constraint names no record, which exactMarkedRecordOf reads as nil.
	return exactMarkedRecordOf(typeChecker, declaration.AsTypeParameterDeclaration().Constraint)
}

// exactMarkedRecordPropertyDeclared is whether a declaration is a `readonly` property signature declaring a marked
// record (exactMarkedRecordPropertyMarker).
func exactMarkedRecordPropertyDeclared(typeChecker *checker.Checker, declaration *ast.Node) bool {
	return exactMarkedRecordPropertyMarker(typeChecker, declaration) != nil &&
		ast.HasSyntacticModifier(declaration, ast.ModifierFlagsReadonly)
}

// exactMarkedRecordCarried is whether a value of subjectType holds a marked record under name, read as
// exactPropertyCarried reads an `@exact` property: through a type parameter's constraint, in every union member that
// supplies it, and in an intersection while no other member supplies it unmarked.
func exactMarkedRecordCarried(typeChecker *checker.Checker, subjectType *checker.Type, name string) bool {
	return exactCarriedBy(typeChecker, subjectType, name, exactMarkedRecordPropertyDeclared, 0)
}

// exactMarkedRecordNames are the names of the marked records a value of subjectType holds (exactMarkedRecordCarried).
func exactMarkedRecordNames(typeChecker *checker.Checker, subjectType *checker.Type) []string {
	return exactNamesBy(typeChecker, subjectType, exactMarkedRecordPropertyDeclared)
}

// exactMarkedRecordSymbol is whether some declaration of a property symbol, a union's own among them, declares a
// marked record (exactMarkedRecordPropertyDeclared).
func exactMarkedRecordSymbol(typeChecker *checker.Checker, symbol *ast.Symbol) bool {
	return symbol != nil && slices.ContainsFunc(symbol.Declarations(), func(declaration *ast.Node) bool {
		return exactMarkedRecordPropertyDeclared(typeChecker, declaration)
	})
}

// exactMarkedRecordPropertyRead is whether an expression, past parentheses, reads a property its holder's type carries
// as a marked record (exactMarkedRecordCarried): `holder.byStatus`.
func exactMarkedRecordPropertyRead(typeChecker *checker.Checker, expression *ast.Node) bool {
	node := ast.SkipParentheses(expression)
	if node.Kind != ast.KindPropertyAccessExpression {
		return false
	}
	access := node.AsPropertyAccessExpression()
	name := access.Name()
	return name.Kind == ast.KindIdentifier &&
		exactMarkedRecordCarried(typeChecker, typeChecker.GetTypeAtLocation(access.Expression), name.Text())
}

// exactMarkedRecordFits is whether a marked record of source, put where one of slot is wanted, names no key in its
// values that slot's leave out: the two are one type, past `null` and `undefined`, or source's value type fits slot's
// (exactKeysFit), as 2a reads another marked record's fit.
func exactMarkedRecordFits(typeChecker *checker.Checker, source *checker.Type, slot *checker.Type) bool {
	if source == nil || slot == nil {
		return false
	}
	sourceRecord, slotRecord := typeChecker.GetNonNullableType(source), typeChecker.GetNonNullableType(slot)
	return exactTypesIdentical(typeChecker, sourceRecord, slotRecord) ||
		exactKeysFit(typeChecker, exactMarkedRecordValueType(typeChecker, sourceRecord, ""),
			exactMarkedRecordValueType(typeChecker, slotRecord, ""))
}

// exactMarkedRecordUseAllowed is whether a read of a property declaring a marked record, access, only reads the
// record: the object of a member read, neither written nor deleted (exactOnlyMemberRead), an argument passed straight
// to a sealed marked record parameter (exactRecordSeal.passedOn), a value put under another such property
// (exactPutUnderMarkedRecord), one only inspected (exactInspectedOnly), or the argument of lib's `Object.keys`,
// `Object.values` or `Object.entries` (exactReadByObjectReader).
func exactMarkedRecordUseAllowed(typeChecker *checker.Checker, access *ast.Node) bool {
	outer := access
	for outer.Parent != nil && outer.Parent.Kind == ast.KindParenthesizedExpression {
		outer = outer.Parent
	}
	return exactOnlyMemberRead(outer) || newExactRecordSeal(typeChecker).passedOn(outer) ||
		exactPutUnderMarkedRecord(typeChecker, outer) || exactInspectedOnly(outer) ||
		exactReadByObjectReader(typeChecker, outer)
}

// exactInspectedOnly is whether a reference is only inspected, a use through which nothing can write the record or
// carry it off: an operand of `===`, `!==`, `==` or `!=`, the operand of `typeof` or `!`, or the condition an `if` or
// a conditional expression tests.
func exactInspectedOnly(reference *ast.Node) bool {
	outer := reference
	for outer.Parent != nil && outer.Parent.Kind == ast.KindParenthesizedExpression {
		outer = outer.Parent
	}
	parent := outer.Parent
	if parent == nil {
		return false
	}
	switch parent.Kind {
	case ast.KindBinaryExpression:
		switch parent.AsBinaryExpression().OperatorToken.Kind {
		case ast.KindEqualsEqualsEqualsToken, ast.KindExclamationEqualsEqualsToken, ast.KindEqualsEqualsToken,
			ast.KindExclamationEqualsToken:
			return true
		}
	case ast.KindTypeOfExpression:
		return true
	case ast.KindPrefixUnaryExpression:
		return parent.AsPrefixUnaryExpression().Operator == ast.KindExclamationToken
	case ast.KindIfStatement:
		return parent.Expression() == outer
	case ast.KindConditionalExpression:
		return parent.AsConditionalExpression().Condition == outer
	}
	return false
}

// exactPutUnderMarkedRecord is whether a reference is a field's or a shorthand's value in an object literal whose
// contextual type carries a marked record under that field (exactMarkedRecordCarried), so that slot's acquisition
// judges it, and every later use of it there is the property's, which the only-read rule reads. A destructuring
// target has no such contextual type.
func exactPutUnderMarkedRecord(typeChecker *checker.Checker, reference *ast.Node) bool {
	field := reference.Parent
	if field == nil {
		return false
	}
	switch field.Kind {
	case ast.KindPropertyAssignment:
		if field.AsPropertyAssignment().Initializer != reference {
			return false
		}
	case ast.KindShorthandPropertyAssignment:
		if field.Name() != reference {
			return false
		}
	default:
		return false
	}
	literal := field.Parent
	key, named := exactMemberKeyName(typeChecker, field.Name())
	if !named || literal == nil || literal.Kind != ast.KindObjectLiteralExpression {
		return false
	}
	contextual := checker.CheckerGetContextualType(typeChecker, literal, checker.ContextFlagsNone)
	return contextual != nil && exactMarkedRecordCarried(typeChecker, contextual, key)
}

// exactMarkedRecordShed is the name of a marked record a value of source holds (names, its exactMarkedRecordNames)
// that target doesn't keep marked (exactMarkedRecordCarried), naming it unmarked or not at all, so a use through
// target, `Object.values` and a `for...in` among them, reaches the record past every rule; "" when target keeps each.
func exactMarkedRecordShed(typeChecker *checker.Checker, names []string, target *checker.Type) string {
	for _, name := range names {
		// No target, a place no type keeps it, carries nothing.
		if !exactMarkedRecordCarried(typeChecker, target, name) {
			return name
		}
	}
	return ""
}

/*
 * exactHolderShed is the first marked record a holder's value at node, whose type holds names, keeps none of where
 * the value goes, and where that is, as the report says it; "" and "" when the value keeps every one. Generalized
 * from a view naming the property unmarked on system_cohere_lint's review of #3b0v08n: a holder put anywhere its type
 * doesn't keep the record marked, `{}`, `object`, `unknown`, `any`, an index signature, a type parameter or an
 * interface without it, is a write path the contract can't see, as `Object.values(holder)` taking lib's `{}`
 * overload is. These keep it:
 *
 *  - a read of a known member, `holder.name` or `holder['name']`, a call of it, a comparison or a test
 *    (exactInspectedOnly), `name in holder`, and a statement that discards it;
 *  - an unannotated const of it, of its own type, or an object pattern without a rest, whose members are read by name;
 *  - `Object.keys(holder)`, which yields its keys, strings that hold no record;
 *  - and any place whose contextual type keeps every record marked: an argument, an initializer, an assignment, a
 *    return, a literal's member or a spread into a literal, past parentheses, `!` and an assertion's own type.
 *
 * Anything else reads no type that keeps it, a `for...in` and an element read by a key it can't name among them.
 */
func exactHolderShed(typeChecker *checker.Checker, node *ast.Node, names []string) (string, string) {
	outer := node
	for outer.Parent != nil && (outer.Parent.Kind == ast.KindParenthesizedExpression ||
		outer.Parent.Kind == ast.KindNonNullExpression) {
		outer = outer.Parent
	}
	parent := outer.Parent
	if parent == nil || len(names) == 0 {
		return "", ""
	}
	switch parent.Kind {
	case ast.KindPropertyAccessExpression, ast.KindCallExpression:
		if parent.Expression() == outer {
			return "", ""
		}
	case ast.KindElementAccessExpression:
		if parent.Expression() == outer {
			if argument := parent.AsElementAccessExpression().ArgumentExpression; argument != nil &&
				ast.IsStringOrNumericLiteralLike(argument) {
				return "", ""
			}
			return names[0], "where a key it can't name reads it"
		}
	case ast.KindExpressionStatement:
		return "", ""
	case ast.KindVariableDeclaration:
		if parent.Initializer() == outer && parent.Type() == nil && exactHolderPatternKeeps(parent.Name()) {
			return "", ""
		}
	case ast.KindBinaryExpression:
		// A plain assignment's target is written, not put anywhere: what it acquires is the flow walker's to judge.
		binary := parent.AsBinaryExpression()
		if binary.OperatorToken.Kind == ast.KindEqualsToken && binary.Left == outer ||
			binary.OperatorToken.Kind == ast.KindInKeyword && binary.Right == outer ||
			binary.OperatorToken.Kind == ast.KindEqualsToken && binary.Right == outer &&
				ast.SkipParentheses(binary.Left).Kind == ast.KindObjectLiteralExpression &&
				exactHolderPatternKeeps(ast.SkipParentheses(binary.Left)) {
			return "", ""
		}
	}
	if exactInspectedOnly(outer) {
		return "", ""
	}
	if reader, argument := exactObjectReader(typeChecker, parent); reader == "keys" && argument == outer {
		return "", ""
	}
	// A shorthand's name is its value, and the checker gives it the type its literal's property wants.
	contextual := checker.CheckerGetContextualType(typeChecker, outer, checker.ContextFlagsNone)
	name := exactMarkedRecordShed(typeChecker, names, contextual)
	if name == "" {
		return "", ""
	}
	if contextual == nil {
		return name, "where no type keeps it"
	}
	return name, "where `" + typeChecker.TypeToString(contextual) + "` is wanted"
}

// exactHolderPatternKeeps is whether a binding's name or an assignment's target, holding a holder whole, keeps every
// record it holds marked: a name, which takes the holder's own type, or an object pattern without a rest, whose
// members are read by name and each judged there. An array pattern or a rest takes what no type keeps marked.
func exactHolderPatternKeeps(pattern *ast.Node) bool {
	switch pattern.Kind {
	case ast.KindIdentifier:
		return true
	case ast.KindObjectBindingPattern:
		for _, element := range pattern.AsBindingPattern().Elements.Nodes {
			if element.AsBindingElement().DotDotDotToken != nil {
				return false
			}
		}
		return true
	case ast.KindObjectLiteralExpression:
		for _, member := range pattern.AsObjectLiteralExpression().Properties.Nodes {
			if member.Kind == ast.KindSpreadAssignment {
				return false
			}
		}
		return true
	}
	return false
}
