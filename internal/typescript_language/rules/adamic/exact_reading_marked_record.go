package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

/*
 * # Values read from an exact record (#3b0v08n, Adamic's ruling on form 3; this is 2a, the parameter)
 *
 * The marker on a readonly Record's value type, `byKey: Readonly<Record<K, ExactType<V>>>`, says each value the record
 * holds carries exactly the keys V names, so an element read through it, `byKey[key]`, is exact for any key: a key
 * the record lacks reads `undefined`, which holds no key (#ac1acn6). It is (b)'s amendment for form 3:
 *
 *  - Where it counts: as the whole type, or `| undefined`, of a parameter a marker counts on (exactContractCarrier), or
 *    as the constraint of that function's own type parameter which is a parameter's whole type, as (c) has it. Each is
 *    written inline, or through one alias whose body as written is the marked record itself: a non-generic alias, or
 *    a generic one whose key the use's type arguments fill (exactMarkedRecordOf). Nothing deeper is followed, and any
 *    other body, a conditional, a mapped type, an intersection or a second alias, fails closed. `Readonly` and
 *    `Record` are lib's own, the checker's globals, so a module's alias of either name counts for nothing. A readonly
 *    property's record is 2b's (exact_reading_marked_record_property.go). One on a writable Record is misplaced.
 *  - The key K: `string`, `number`, a literal union of them, or a type parameter whose constraint the checker resolves
 *    to one of those (exactMarkedRecordKeyAllowed). A key that is or can include `symbol` (`PropertyKey`, `keyof any`)
 *    is reported (exactRecordKey) and declares nothing: a spread copies a symbol key the record's type can't name.
 *  - V naming a type parameter of its own declares nothing, reported as (c) reports such a marker.
 *  - Every call's argument for it is an acquisition, judged by origin (exactMarkedRecordAcquired): a fresh object
 *    literal whose every value is exact and names no key V leaves out, another marked record's parameter, a record
 *    built key by key (exact_reading_record_build.go) whose every written value is so, or a const bound to such a
 *    literal that nothing else touches. A default value is one too. Anything else is reported (inexactRecordArgument).
 *  - The pin, Adamic's: a binding of a literal is an acquisition only when nothing writes, passes or captures it.
 *    `const lit = { k: exact }; use(lit); lit.k = wide;` is reported at `lit` in `use(lit)`: the readonly view keeps
 *    no write through the binding out. Every other reference to the binding, in its whole region, has to be a plain
 *    read of one of its members (exactOnlyMemberRead), and a capture anywhere refuses it, as a key-by-key build's does.
 *
 *  - Inside its function the record stays held only while every use of it reads it (exact_record_seal.go): an element
 *    read, a comparison or a test, a pass to a sealed marked record parameter, or a put under a readonly property
 *    declaring one. `Readonly` stops no write through a call, so a pass anywhere else, `Object.assign`, an alias or a
 *    spread into it refuses the trust for the whole function. The record passed on is the caller's own object, so
 *    the pass keeps the trust only where the callee is sealed: a function declaration called by its name whose
 *    parameter, through every pass on of its own, only reads. A method's body may be an override's, which no marker
 *    binds. Adamic's ruling names the acquisitions; this rule for the uses is system_cohere_lint's, form 1's shape.
 *
 * The record rides the parameter contract's carrier (exactTagsOf), so every road there holds for it too: a view
 * dropping the marker, `call`, `apply` and `bind`, overloads and overrides that disagree. It isn't an exact value as a
 * whole (exactParameterHeld leaves it out): what the ruling trusts is a value read from it.
 */

// exactGlobalAlias is whether typeNode, as written, is a reference with arity type arguments to the checker's global
// of that name: lib's own `Readonly` or `Record`, never a module's alias that shadows it.
func exactGlobalAlias(typeChecker *checker.Checker, typeNode *ast.Node, name string, arity int) bool {
	if typeNode == nil || typeNode.Kind != ast.KindTypeReference || len(typeNode.TypeArguments()) != arity {
		return false
	}
	typeName := typeNode.AsTypeReferenceNode().TypeName
	if typeName.Kind != ast.KindIdentifier || typeName.Text() != name {
		return false
	}
	global := checker.GlobalsOfChecker(typeChecker).Get(name)
	symbol := typeChecker.GetSymbolAtLocation(typeName)
	return global != nil && symbol != nil && checker.SkipAlias(symbol, typeChecker) == global
}

// exactMarkedRecordShape is the ExactType reference and the key node of a type node written as the marked record,
// `Readonly<Record<K, ExactType<V>>>` past parentheses, and nils for any other node.
func exactMarkedRecordShape(typeChecker *checker.Checker, typeNode *ast.Node) (marker *ast.Node, key *ast.Node) {
	readonly := skipParenthesizedTypes(typeNode)
	if !exactGlobalAlias(typeChecker, readonly, "Readonly", 1) {
		return nil, nil
	}
	record := skipParenthesizedTypes(readonly.TypeArguments()[0])
	if !exactGlobalAlias(typeChecker, record, "Record", 2) {
		return nil, nil
	}
	reference := skipParenthesizedTypes(record.TypeArguments()[1])
	if reference == nil || reference.Kind != ast.KindTypeReference || len(reference.TypeArguments()) != 1 ||
		!type_checking.NewContractMarkers(typeChecker).Names(reference.AsTypeReferenceNode().TypeName,
			type_checking.ExactMarker) {
		return nil, nil
	}
	return reference, record.TypeArguments()[0]
}

// exactMarkedRecordOf is the marker of the marked record a type node names, and the type of its key: the node
// itself, or one alias it names whose body as written is the record (Adamic's hop for form 3). A generic alias's key
// may be one of its own type parameters, filled by the use's type argument; a key naming one any other way, a
// missing argument, and every other body fail closed. nil and nil when it names none.
func exactMarkedRecordOf(typeChecker *checker.Checker, typeNode *ast.Node) (*ast.Node, *checker.Type) {
	if marker, key := exactMarkedRecordShape(typeChecker, typeNode); marker != nil {
		return marker, checker.CheckerGetTypeFromTypeNode(typeChecker, key)
	}
	reference := skipParenthesizedTypes(typeNode)
	if reference == nil || reference.Kind != ast.KindTypeReference {
		return nil, nil
	}
	symbol := typeChecker.GetSymbolAtLocation(reference.AsTypeReferenceNode().TypeName)
	if symbol == nil {
		return nil, nil
	}
	declarations := checker.SkipAlias(symbol, typeChecker).Declarations()
	if len(declarations) != 1 || declarations[0].Kind != ast.KindTypeAliasDeclaration {
		return nil, nil
	}
	alias := declarations[0]
	marker, key := exactMarkedRecordShape(typeChecker, alias.Type())
	if marker == nil {
		return nil, nil
	}
	parameters := alias.TypeParameters()
	if exactMarkerTypeParameter(typeChecker, marker) != nil {
		// V naming the alias's own type parameter is filled at each use, which the marker as written can't say.
		return nil, nil
	}
	keyNode := skipParenthesizedTypes(key)
	for index, parameter := range parameters {
		if keyNode.Kind == ast.KindTypeReference && len(keyNode.TypeArguments()) == 0 &&
			typeChecker.GetSymbolAtLocation(keyNode.AsTypeReferenceNode().TypeName) == parameter.Symbol() {
			if index >= len(reference.TypeArguments()) {
				return nil, nil
			}
			return marker, checker.CheckerGetTypeFromTypeNode(typeChecker, reference.TypeArguments()[index])
		}
	}
	if exactNamesAnyOf(typeChecker, key, parameters) {
		return nil, nil
	}
	return marker, checker.CheckerGetTypeFromTypeNode(typeChecker, key)
}

// exactNamesAnyOf is whether a type node names, anywhere in it, one of the given type parameter declarations.
func exactNamesAnyOf(typeChecker *checker.Checker, typeNode *ast.Node, parameters []*ast.Node) bool {
	found := false
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if found {
			return true
		}
		if node.Kind == ast.KindIdentifier {
			for _, parameter := range parameters {
				if typeChecker.GetSymbolAtLocation(node) == parameter.Symbol() {
					found = true
					return true
				}
			}
		}
		return node.ForEachChild(visit)
	}
	visit(typeNode)
	return found
}

// exactMarkedRecordKeyAllowed is whether a record keyed by keyType may carry the marker: every member of it `string`,
// `number`, or a literal of either, or a type parameter whose base constraint is such a key. `symbol`, `any`, a
// template literal type and anything else fail closed.
func exactMarkedRecordKeyAllowed(typeChecker *checker.Checker, keyType *checker.Type) bool {
	if keyType == nil {
		return false
	}
	for part := range type_checking.UnionTypePartsSequence(keyType) {
		if part.Flags()&(checker.TypeFlagsString|checker.TypeFlagsNumber|checker.TypeFlagsStringOrNumberLiteral) != 0 {
			continue
		}
		if part.Flags()&checker.TypeFlagsTypeParameter == 0 {
			return false
		}
		constraint := checker.CheckerGetBaseConstraintOfType(typeChecker, part)
		if constraint == nil || constraint == part || constraint.Flags()&checker.TypeFlagsTypeParameter != 0 ||
			!exactMarkedRecordKeyAllowed(typeChecker, constraint) {
			return false
		}
	}
	return true
}

// exactMarkedRecordParameter is the marker a parameter's type declares a marked record with, or nil: its whole type,
// or `| undefined`, is the record (exactMarkedRecordOf), or is a type parameter its own function declares whose
// constraint, as written, is, and the record's key is one Adamic admits.
func exactMarkedRecordParameter(typeChecker *checker.Checker, parameter *ast.Node) *ast.Node {
	if parameter == nil || parameter.Kind != ast.KindParameter || parameter.Type() == nil {
		return nil
	}
	annotation := exactPastUndefined(parameter.Type())
	if annotation == nil {
		return nil
	}
	if marker, key := exactMarkedRecordOf(typeChecker, annotation); marker != nil {
		if !exactMarkedRecordKeyAllowed(typeChecker, key) {
			return nil
		}
		return marker
	}
	reference := skipParenthesizedTypes(annotation)
	if reference.Kind != ast.KindTypeReference || len(reference.TypeArguments()) != 0 {
		return nil
	}
	symbol := typeChecker.GetSymbolAtLocation(reference.AsTypeReferenceNode().TypeName)
	if symbol == nil || symbol.Flags()&ast.SymbolFlagsTypeParameter == 0 || len(symbol.Declarations()) == 0 {
		return nil
	}
	declaration := symbol.Declarations()[0]
	if declaration.Parent != parameter.Parent {
		return nil
	}
	constraint := declaration.AsTypeParameterDeclaration().Constraint
	if constraint == nil {
		return nil
	}
	marker, key := exactMarkedRecordOf(typeChecker, constraint)
	if marker == nil || !exactMarkedRecordKeyAllowed(typeChecker, key) {
		return nil
	}
	return marker
}

// exactMarkedRecordHeld is whether symbol is a parameter declaring a marked record (exactMarkedRecordParameter) of a
// function with a body of its own that never writes it and uses it only as exactRecordSeal.onlyRead allows, so every
// value read from it is one an acquisition checked.
func exactMarkedRecordHeld(typeChecker *checker.Checker, symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	declaration := symbol.ValueDeclaration()
	if declaration == nil || declaration.Kind != ast.KindParameter {
		return false
	}
	function := declaration.Parent
	if exactContractCarrier(function) != function || function.Body() == nil {
		return false
	}
	if file := ast.GetSourceFileOfNode(function); file == nil || file.IsDeclarationFile ||
		!exactParameterNameable(declaration) {
		return false
	}
	return exactMarkedRecordParameter(typeChecker, declaration) != nil &&
		!type_checking.SymbolWrittenUnder(typeChecker, function, symbol) &&
		newExactRecordSeal(typeChecker).onlyRead(function.Body(), symbol)
}

// exactElementReadOf is whether a reference is the object of an element read, `reference[key]`, neither written nor
// deleted.
func exactElementReadOf(reference *ast.Node) bool {
	access := reference.Parent
	if access == nil || access.Kind != ast.KindElementAccessExpression || access.Expression() != reference {
		return false
	}
	return exactOnlyMemberRead(reference)
}

// exactMarkedRecordRead is whether an element access reads a value from a marked record its base names: a parameter
// held as one (exactMarkedRecordHeld), or a read off a property declaring one (exactMarkedRecordPropertyRead), so the
// value is exact whatever the key, or reads one straight off lib's `Object.values` or `Object.entries` of one
// (exactYieldOf).
func exactMarkedRecordRead(typeChecker *checker.Checker, access *ast.Node) bool {
	base := ast.SkipParentheses(access.AsElementAccessExpression().Expression)
	if base.Kind == ast.KindIdentifier && exactMarkedRecordHeld(typeChecker, typeChecker.GetSymbolAtLocation(base)) ||
		exactMarkedRecordPropertyRead(typeChecker, base) {
		return true
	}
	return exactYieldOf(typeChecker, access, access) == yieldValue
}

// exactMarkedRecordPlaced is whether a marker reference is a marked record's value where (b) admits one for form 3,
// and whether its key is one Adamic admits: the record is the whole type, or `| undefined`, of a parameter a marker
// counts on or of a readonly property signature (2b, exact_reading_marked_record_property.go), the constraint of a
// carrier's, an interface's or a type alias's own type parameter, or the body of a type alias, whose key each use fills
// and so is judged there. placed false for any other reference, for a writable property, and for a writable Record.
func exactMarkedRecordPlaced(typeChecker *checker.Checker, reference *ast.Node) (placed bool, keyAllowed bool) {
	record := reference.Parent
	for record != nil && record.Kind == ast.KindParenthesizedType {
		record = record.Parent
	}
	if !exactGlobalAlias(typeChecker, record, "Record", 2) ||
		skipParenthesizedTypes(record.TypeArguments()[1]) != reference {
		return false, false
	}
	readonly := record.Parent
	for readonly != nil && readonly.Kind == ast.KindParenthesizedType {
		readonly = readonly.Parent
	}
	if !exactGlobalAlias(typeChecker, readonly, "Readonly", 1) {
		return false, false
	}
	outer := readonly
	for outer.Parent != nil && outer.Parent.Kind == ast.KindParenthesizedType {
		outer = outer.Parent
	}
	keyType := checker.CheckerGetTypeFromTypeNode(typeChecker, record.TypeArguments()[0])
	holder := outer.Parent
	if holder != nil && holder.Kind == ast.KindUnionType && exactPastUndefined(holder) == readonly {
		outer = holder
		holder = holder.Parent
	}
	switch {
	case holder == nil:
		return false, false
	case holder.Kind == ast.KindParameter:
		if holder.Type() != outer || exactContractCarrier(holder.Parent) == nil || !exactParameterNameable(holder) {
			return false, false
		}
		return true, exactMarkedRecordKeyAllowed(typeChecker, keyType)
	case holder.Kind == ast.KindPropertySignature:
		// The record is the property's whole type, so the property holds no function and is no carrier.
		if holder.Type() != outer || !ast.HasSyntacticModifier(holder, ast.ModifierFlagsReadonly) {
			return false, false
		}
		return true, exactMarkedRecordKeyAllowed(typeChecker, keyType)
	case holder.Kind == ast.KindTypeParameter:
		// An interface's or a type alias's parameter types a readonly property that holds the record (2b).
		owner := holder.Parent
		if holder.AsTypeParameterDeclaration().Constraint != outer || exactContractCarrier(owner) == nil &&
			owner.Kind != ast.KindInterfaceDeclaration && owner.Kind != ast.KindTypeAliasDeclaration {
			return false, false
		}
		return true, exactMarkedRecordKeyAllowed(typeChecker, keyType)
	case holder.Kind == ast.KindTypeAliasDeclaration:
		return holder.Type() == outer, true
	}
	return false, false
}

// exactMarkedRecordValueType is the type a marked record of recordType holds under key, or under any key when key is
// "": the property's own for a record of literal keys, else its index signature's, read through a type parameter's
// constraint. nil when neither says.
func exactMarkedRecordValueType(typeChecker *checker.Checker, recordType *checker.Type, key string) *checker.Type {
	if recordType == nil {
		return nil
	}
	subject := recordType
	if subject.Flags()&checker.TypeFlagsTypeParameter != 0 {
		subject = checker.CheckerGetBaseConstraintOfType(typeChecker, recordType)
		if subject == nil || subject == recordType {
			return nil
		}
	}
	apparent := checker.CheckerGetApparentType(typeChecker, subject)
	if key != "" {
		if property := checker.CheckerGetPropertyOfType(typeChecker, apparent, key); property != nil {
			return checker.CheckerGetTypeOfSymbol(typeChecker, property)
		}
	}
	for _, index := range typeChecker.GetIndexInfosOfType(apparent) {
		return index.ValueType()
	}
	if key == "" {
		if properties := checker.CheckerGetPropertiesOfType(typeChecker, apparent); len(properties) > 0 {
			return checker.CheckerGetTypeOfSymbol(typeChecker, properties[0])
		}
	}
	return nil
}

// exactMarkedRecordAcquired is whether value, put where a marked record of slotType is wanted, is an acquisition
// Adamic admits: a fresh object literal whose values are exact and fit (markedRecordLiteral), another marked record, a
// parameter's or a read off a property declaring one (exactMarkedRecordPropertyRead), whose value type names no key
// slotType's leaves out, a record built key by key whose every written value is so and which nothing but a member read
// touches after, or a const bound to such a literal (markedRecordBinding).
func exactMarkedRecordAcquired(typeChecker *checker.Checker, nominalClasses func() bool, value *ast.Node,
	slotType *checker.Type) bool {
	reading := newExactReading(typeChecker, true, nominalClasses)
	node := ast.SkipParentheses(value)
	if literal := objectLiteralPastWrappers(node); literal != nil {
		return reading.markedRecordLiteral(literal, slotType)
	}
	if exactMarkedRecordPropertyRead(typeChecker, node) {
		return exactMarkedRecordFits(typeChecker, typeChecker.GetTypeAtLocation(node), slotType)
	}
	if node.Kind != ast.KindIdentifier {
		return false
	}
	return exactMarkedRecordAcquiredFrom(typeChecker, nominalClasses, node, typeChecker.GetSymbolAtLocation(node),
		slotType)
}

// exactMarkedRecordAcquiredFrom is exactMarkedRecordAcquired for a name, node, read as symbol: a shorthand member's
// name reads its value's binding, not the property its symbol at the name is.
func exactMarkedRecordAcquiredFrom(typeChecker *checker.Checker, nominalClasses func() bool, node *ast.Node,
	symbol *ast.Symbol, slotType *checker.Type) bool {
	reading := newExactReading(typeChecker, true, nominalClasses)
	if exactMarkedRecordHeld(typeChecker, symbol) {
		// The record's own keys are any its type allows, so its fit is its value type's: the same record, or a value
		// type naming no key the slot's leaves out.
		return exactMarkedRecordFits(typeChecker, typeChecker.GetTypeAtLocation(node), slotType)
	}
	valueType := exactMarkedRecordValueType(typeChecker, slotType, "")
	if valueType != nil && reading.recordBuiltWith(symbol, node, func(written *ast.Node) bool {
		return reading.fits(written, valueType)
	}, true) {
		return true
	}
	return reading.markedRecordBinding(symbol, node, slotType)
}

// markedRecordLiteral is whether an object literal is a marked record's acquisition: every member a property
// assignment of one key it names, never `__proto__`, whose value is exact and names no key the record's value type
// under that key leaves out. A shorthand member, a spread, a method and an accessor fail closed.
func (reading *exactReading) markedRecordLiteral(literal *ast.Node, slotType *checker.Type) bool {
	for _, member := range literal.AsObjectLiteralExpression().Properties.Nodes {
		if member.Kind != ast.KindPropertyAssignment {
			return false
		}
		name := member.Name()
		key, named := exactMemberKeyName(reading.typeChecker, name)
		if !named || key == "__proto__" && name.Kind != ast.KindComputedPropertyName {
			return false
		}
		valueType := exactMarkedRecordValueType(reading.typeChecker, slotType, key)
		if valueType == nil || !reading.fits(member.AsPropertyAssignment().Initializer, valueType) {
			return false
		}
	}
	return true
}

// markedRecordBinding is whether symbol, read at read, is an unannotated const bound to an object literal that is a
// marked record's acquisition (markedRecordLiteral), which nothing else touches: every other reference in the
// binding's region is a plain read of a member (exactOnlyMemberRead), and none is in a function or a class static
// block, which could run whenever it is called. Adamic's pin is the write through the binding this refuses.
func (reading *exactReading) markedRecordBinding(symbol *ast.Symbol, read *ast.Node, slotType *checker.Type) bool {
	if symbol == nil {
		return false
	}
	declaration := symbol.ValueDeclaration()
	if declaration == nil || declaration.Kind != ast.KindVariableDeclaration || !ast.IsVarConst(declaration) {
		return false
	}
	variable := declaration.AsVariableDeclaration()
	if variable.Name().Kind != ast.KindIdentifier || variable.Type != nil || variable.Initializer == nil {
		return false
	}
	literal := objectLiteralPastWrappers(variable.Initializer)
	if literal == nil || !reading.markedRecordLiteral(literal, slotType) {
		return false
	}
	container := exactBindingContainer(declaration)
	if container == nil || exactCapturedBetween(read, container) {
		return false
	}
	untouched := true
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if !untouched {
			return true
		}
		if node.Kind == ast.KindIdentifier && node != read && node != variable.Name() &&
			exactReferenceTo(reading.typeChecker, node, symbol) &&
			(exactCapturedBetween(node, container) || !exactOnlyMemberRead(node)) {
			untouched = false
			return true
		}
		return node.ForEachChild(visit)
	}
	container.ForEachChild(visit)
	return untouched
}

// exactOnlyMemberRead is whether a reference is only the object of a member read: `reference.key` or
// `reference[key]`, neither written nor deleted. A member a marked record's acquisition admits holds an exact object,
// which no call can take as `this`, so a call through the read needs no case of its own.
func exactOnlyMemberRead(reference *ast.Node) bool {
	access := reference.Parent
	if access == nil || (access.Kind != ast.KindPropertyAccessExpression &&
		access.Kind != ast.KindElementAccessExpression) || access.Expression() != reference ||
		type_checking.IsWriteTarget(access) {
		return false
	}
	outer := access
	for outer.Parent != nil && outer.Parent.Kind == ast.KindParenthesizedExpression {
		outer = outer.Parent
	}
	return outer.Parent == nil || outer.Parent.Kind != ast.KindDeleteExpression
}

// exactMemberKeyName is the one key a member's name writes, the language's own property name for it, and whether it
// names one (namesOneKey's reading).
func exactMemberKeyName(typeChecker *checker.Checker, name *ast.Node) (string, bool) {
	if name == nil {
		return "", false
	}
	switch name.Kind {
	case ast.KindIdentifier, ast.KindStringLiteral:
		return name.Text(), true
	case ast.KindNumericLiteral:
		// The scanner keeps a numeric literal's value in its own spelling, `0x10` as "16", the key it writes.
		return name.Text(), true
	case ast.KindComputedPropertyName:
		return singleKeyName(typeChecker.GetTypeAtLocation(name.Expression()))
	}
	return "", false
}
