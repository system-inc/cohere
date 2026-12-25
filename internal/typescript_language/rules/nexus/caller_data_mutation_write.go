package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// callerDataMutationWrite is the change a node makes where it stands. It's the one answer to what a node writes to, for
// everything in nexus/correctness-no-caller-data-mutation that asks: the rule, the reader of what a helper does, and
// whether a copy was given a member of its own. Two lists of the ways to write would come to disagree.
type callerDataMutationWrite struct {
	// at is what a finding points at.
	at *ast.Node
	// holder is the expression whose value is changed: the object a property is written in, the list that is pushed to.
	holder *ast.Node
	// method is the name of the library's method that makes the change, nil for a property or an element written by the
	// language itself. Whether it is the library's is isMade's to say.
	method *ast.Node
	// isHanded says holder is handed to method, as to `Object.assign`, rather than what method is called on.
	isHanded bool
	// arguments are the rest of what such a method is handed: what to copy, or the key and the value.
	arguments []*ast.Node
}

// callerDataMutationHandedWriters are the default library's functions that change a value they're handed, by what
// declares them. `Reflect.set` changes its receiver where it's given one, and each of the others its first argument.
var callerDataMutationHandedWriters = map[string]map[string]bool{
	"ObjectConstructor": {"assign": true, "defineProperty": true, "defineProperties": true, "setPrototypeOf": true},
	"Reflect":           {"set": true, "defineProperty": true, "deleteProperty": true, "setPrototypeOf": true},
}

// callerDataMutationHandedWriterNames is the name of each of those, the gate a call passes before any checker question.
var callerDataMutationHandedWriterNames = callerDataMutationNamesOf(callerDataMutationHandedWriters)

// callerDataMutationNamesOf is every name in a table of methods by what declares them.
func callerDataMutationNamesOf(writers map[string]map[string]bool) map[string]bool {
	names := map[string]bool{}
	for _, declared := range writers {
		for name := range declared {
			names[name] = true
		}
	}
	return names
}

// callerDataMutationWriteAt is the change a node makes, read from how it's written alone, and whether it makes one:
//
//   - a property or an element that is assigned by any operator, stepped by `++` or `--`, deleted, or a target in a
//     pattern or in a loop's head, `[lines[0], lines[1]] = [lines[1], lines[0]]`;
//   - a call of a method that changes the collection it's called on, `lines.push(line)`;
//   - a call of a function that changes what it's handed, `Object.assign(order, patch)`, `Reflect.set(order, key, 0)`.
//
// A call is one only where isMade says so too, which asks the checker. A Map has a `set` as `Reflect` has, so that name
// is read by what it's called on, and isMade says whether that was right.
func callerDataMutationWriteAt(node *ast.Node) (callerDataMutationWrite, bool) {
	switch node.Kind {
	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
		if type_checking.IsWriteTarget(node) || callerDataMutationIsDeleted(node) {
			return callerDataMutationWrite{at: node, holder: node.Expression()}, true
		}
	case ast.KindCallExpression:
		callee := ast.SkipParentheses(node.Expression())
		if callee.Kind != ast.KindPropertyAccessExpression {
			break
		}
		method := callee.Name()
		if method.Kind != ast.KindIdentifier {
			break
		}
		isCollections := correctnessNoCallerDataMutationWriterNames[method.Text()]
		if callerDataMutationHandedWriterNames[method.Text()] &&
			(!isCollections || callerDataMutationIsNamedReflect(callee.Expression())) {
			return callerDataMutationHandedWrite(method, node.Arguments())
		}
		if isCollections {
			return callerDataMutationWrite{at: callee, holder: callee.Expression(), method: method}, true
		}
	}
	return callerDataMutationWrite{}, false
}

// callerDataMutationHandedWrite is the change a function makes to what it's handed, none where it's handed nothing.
func callerDataMutationHandedWrite(method *ast.Node, arguments []*ast.Node) (callerDataMutationWrite, bool) {
	if len(arguments) == 0 {
		return callerDataMutationWrite{}, false
	}
	changed := arguments[0]
	if method.Text() == "set" && len(arguments) == 4 {
		// `Reflect.set(target, key, value, receiver)`.
		changed = arguments[3]
	}
	return callerDataMutationWrite{
		at: changed, holder: changed, method: method, isHanded: true, arguments: arguments[1:],
	}, true
}

// callerDataMutationIsNamedReflect says whether an expression is written as `Reflect`, or ends in it.
func callerDataMutationIsNamedReflect(expression *ast.Node) bool {
	written := ast.SkipParentheses(expression)
	if written.Kind == ast.KindPropertyAccessExpression {
		written = written.Name()
	}
	return written.Kind == ast.KindIdentifier && written.Text() == "Reflect"
}

// callerDataMutationIsDeleted says whether an expression is what a `delete` takes away.
func callerDataMutationIsDeleted(expression *ast.Node) bool {
	return ast.WalkUpParenthesizedExpressions(expression.Parent).Kind == ast.KindDeleteExpression
}

// callerDataMutationOnlyChangesPlaces says whether what is written to is an element of a list, in an assignment that
// gives elements of lists each other's places and does nothing else, `[cards[0], cards[1]] = [cards[1]!, cards[0]!]`:
// each target is one of the values, and each value one of the targets. The rule doesn't judge such a write by itself.
// Everything else that asks what a node writes to still sees it.
func callerDataMutationOnlyChangesPlaces(typeChecker *checker.Checker, target *ast.Node) bool {
	pattern := callerDataMutationOutermost(target).Parent
	if pattern.Kind != ast.KindArrayLiteralExpression || pattern.Parent.Kind != ast.KindBinaryExpression {
		return false
	}
	switch assignment := pattern.Parent; assignment.Parent.Kind {
	case ast.KindArrayLiteralExpression, ast.KindPropertyAssignment:
		// In a longer pattern the value is only a default, `[[cards[0], cards[1]] = [cards[1]!, cards[0]!]] = hands`.
		return false
	}
	given := ast.SkipOuterExpressions(
		pattern.Parent.AsBinaryExpression().Right,
		ast.OEKParentheses|ast.OEKAssertions,
	)
	if given.Kind != ast.KindArrayLiteralExpression || len(given.Elements()) != len(pattern.Elements()) {
		return false
	}
	countIn := func(elements []*ast.Node, sought *ast.Node) int {
		count := 0
		for _, element := range elements {
			if callerDataMutationIsReadAlike(element, sought) {
				count++
			}
		}
		return count
	}
	isAnyMoved := false
	for index, element := range pattern.Elements() {
		written := ast.SkipOuterExpressions(element, ast.OEKParentheses|ast.OEKAssertions)
		value := given.Elements()[index]
		if written.Kind != ast.KindElementAccessExpression || !checker.CheckerIsArrayOrTupleType(
			typeChecker,
			type_checking.GetConstrainedTypeAtLocation(typeChecker, written.Expression()),
		) || countIn(given.Elements(), written) != 1 || countIn(pattern.Elements(), value) != 1 {
			return false
		}
		isAnyMoved = isAnyMoved || !callerDataMutationIsReadAlike(written, value)
	}
	return isAnyMoved
}

// callerDataMutationIsReadAlike says whether two expressions in one statement read the same thing, by how they're
// written, whatever parentheses, casts and `!` stand in them: the same variable, and the same property or place in it.
// One that runs or changes something on the way, `cards[at++]`, reads another thing each time.
func callerDataMutationIsReadAlike(one *ast.Node, other *ast.Node) bool {
	first := ast.SkipOuterExpressions(one, ast.OEKParentheses|ast.OEKAssertions)
	second := ast.SkipOuterExpressions(other, ast.OEKParentheses|ast.OEKAssertions)
	if first.Kind != second.Kind {
		return false
	}
	switch first.Kind {
	case ast.KindIdentifier, ast.KindStringLiteral, ast.KindNumericLiteral:
		return first.Text() == second.Text()
	case ast.KindThisKeyword:
		return true
	case ast.KindPropertyAccessExpression:
		return first.Name().Text() == second.Name().Text() &&
			callerDataMutationIsReadAlike(first.Expression(), second.Expression())
	case ast.KindElementAccessExpression:
		return callerDataMutationIsReadAlike(first.Expression(), second.Expression()) &&
			callerDataMutationIsReadAlike(
				first.AsElementAccessExpression().ArgumentExpression,
				second.AsElementAccessExpression().ArgumentExpression,
			)
	case ast.KindBinaryExpression:
		left, right := first.AsBinaryExpression(), second.AsBinaryExpression()
		return left.OperatorToken.Kind == right.OperatorToken.Kind &&
			!ast.IsAssignmentOperator(left.OperatorToken.Kind) &&
			callerDataMutationIsReadAlike(left.Left, right.Left) &&
			callerDataMutationIsReadAlike(left.Right, right.Right)
	}
	return false
}

// isMade says whether the change is made at all: a call only looks like one until its method is the library's own.
func (write callerDataMutationWrite) isMade(ruleContext rule.Context) bool {
	writers := correctnessNoCallerDataMutationWriters
	if write.isHanded {
		writers = callerDataMutationHandedWriters
	}
	return write.method == nil || correctnessNoCallerDataMutationIsWriter(ruleContext, write.method, writers)
}

// mayAddAccessor says whether the change may put a getter or a setter in its holder, by defining a property or by
// giving it a prototype, `box.__proto__ = base` among the ways. What's written to the holder afterwards may run code.
func (write callerDataMutationWrite) mayAddAccessor() bool {
	if write.method == nil {
		name := ast.GetElementOrPropertyAccessName(write.at)
		return name != nil && name.Text() == "__proto__"
	}
	switch write.method.Text() {
	case "defineProperty", "defineProperties", "setPrototypeOf":
		return true
	}
	return false
}

// members are what the change writes in its holder: the property the holder's type declares, or nil for one it doesn't,
// an element, a key of a `Record`, a name `Object.assign` adds, or the prototype. Empty for a call that changes a
// collection, whose elements are the collection's own, and for an `Object.assign` that copies nothing.
func (write callerDataMutationWrite) members(ruleContext rule.Context) []*ast.Symbol {
	typeChecker := ruleContext.TypeChecker
	if write.method == nil {
		return []*ast.Symbol{callerDataMutationMemberOf(typeChecker, write.at)}
	}
	var members []*ast.Symbol
	if len(write.arguments) == 0 || write.holder.Kind == ast.KindSpreadElement {
		// `Object.assign(...both)` doesn't show which value is changed.
		return members
	}
	holder := typeChecker.GetTypeAtLocation(write.holder)
	add := func(name string) {
		for part := range type_checking.UnionTypePartsSequence(holder) {
			members = append(members, checker.CheckerGetPropertyOfType(typeChecker, part, name))
		}
	}
	switch write.method.Text() {
	case "assign", "defineProperties":
		for _, copied := range write.arguments {
			names, isOpen := callerDataMutationNamesIn(typeChecker, copied)
			for _, name := range names {
				add(name)
			}
			if isOpen {
				members = append(members, nil)
			}
		}
		return members
	case "set", "defineProperty", "deleteProperty":
		if key := ast.SkipParentheses(write.arguments[0]); ast.IsStringOrNumericLiteralLike(key) {
			add(key.Text())
			return members
		}
	}
	return []*ast.Symbol{nil}
}

// callerDataMutationNamesIn is the names of the properties a value has, by its type, which `Object.assign` copies and
// `Object.defineProperties` defines. isOpen says it may have others: one with keys worked out as it runs, an `any`, a
// type parameter's, and a list spread over the arguments, `Object.assign(order, ...patches)`.
func callerDataMutationNamesIn(typeChecker *checker.Checker, copied *ast.Node) (names []string, isOpen bool) {
	if copied.Kind == ast.KindSpreadElement {
		return nil, true
	}
	if literal := ast.SkipParentheses(copied); literal.Kind == ast.KindObjectLiteralExpression &&
		len(literal.Properties()) == 0 {
		return nil, false
	}
	for part := range type_checking.UnionTypePartsSequence(typeChecker.GetTypeAtLocation(copied)) {
		if type_checking.IsTypeFlagSet(part, checker.TypeFlagsPrimitive) {
			continue
		}
		properties := typeChecker.GetPropertiesOfType(part)
		for _, property := range properties {
			names = append(names, property.Name())
		}
		isOpen = isOpen || len(properties) == 0 || len(typeChecker.GetIndexInfosOfType(part)) != 0 ||
			type_checking.IsTypeFlagSet(part, checker.TypeFlagsInstantiable)
	}
	return names, isOpen
}

// landsInData says whether the change lands in data the project declares, rather than in a host's object
// (correctnessNoCallerDataMutationWritesData). One made through an accessor a decorator installs doesn't, and accessor
// is then the note key that is counted under. An `Object.assign` lands there when any property it copies does.
func (write callerDataMutationWrite) landsInData(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
) (isData bool, accessor string) {
	switch {
	case write.method == nil:
		if !correctnessNoCallerDataMutationWritesData(ruleContext, write.at) {
			return false, ""
		}
		note, isInstalled := write.installedAccessorOn(
			ruleContext,
			markers,
			callerDataMutationMemberOf(ruleContext.TypeChecker, write.at),
		)
		return !isInstalled, note
	case !write.isHanded:
		// The collection is the parameter itself, or data reached from it.
		receiver := ast.SkipParentheses(write.holder)
		return receiver.Kind == ast.KindIdentifier ||
			correctnessNoCallerDataMutationWritesData(ruleContext, receiver), ""
	}
	for _, member := range write.members(ruleContext) {
		if member == nil || len(member.Declarations()) == 0 {
			if write.takesNewMembers(ruleContext) {
				return true, ""
			}
			continue
		}
		if !correctnessNoCallerDataMutationIsDataProperty(member) {
			continue
		}
		note, isInstalled := write.installedAccessorOn(ruleContext, markers, member)
		if !isInstalled {
			return true, ""
		}
		accessor = note
	}
	return false, accessor
}

// takesNewMembers says whether a property the holder's type doesn't declare is data once it's put there. In a function
// it's not: `Object.assign(run, { label })` gives a function something to carry, which is how one gets a property.
func (write callerDataMutationWrite) takesNewMembers(ruleContext rule.Context) bool {
	holder := ruleContext.TypeChecker.GetTypeAtLocation(write.holder)
	for part := range type_checking.UnionTypePartsSequence(holder) {
		if len(type_checking.GetCallSignatures(ruleContext.TypeChecker, part)) != 0 ||
			len(type_checking.GetConstructSignatures(ruleContext.TypeChecker, part)) != 0 {
			return false
		}
	}
	return correctnessNoCallerDataMutationHoldsData(ruleContext, write.holder)
}

// installedAccessorOn is correctnessNoCallerDataMutationInstalledAccessorOf for one member the change writes. A
// `delete` removes the accessor itself, a property that is defined takes its place, and no setter runs for either.
func (write callerDataMutationWrite) installedAccessorOn(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	member *ast.Symbol,
) (string, bool) {
	runsSetter := write.method == nil && !callerDataMutationIsDeleted(write.at) ||
		write.isHanded && (write.method.Text() == "assign" || write.method.Text() == "set")
	if member == nil || !runsSetter {
		return "", false
	}
	return correctnessNoCallerDataMutationInstalledAccessorOf(ruleContext, markers, member)
}

// callerDataMutationGift is a member that is given a value the code shows: the name of the property, or
// callerDataMutationAnyKey for one named by a key in brackets, and the value.
type callerDataMutationGift struct {
	property string
	value    *ast.Node
}

// gives are the members the change gives a value in its holder: by a plain `=`, or by a literal handed to
// `Object.assign`, `Object.assign(copy, { address: { ...copy.address } })`. What a value that isn't written out brings
// isn't known to be new, and it may take the place of what a literal before it gave, so only what comes after the last
// of those counts. A member given by `Reflect.set` or by a property's definition isn't counted.
func (write callerDataMutationWrite) gives() []callerDataMutationGift {
	if write.method == nil {
		value := type_checking.AssignedValue(write.at)
		switch {
		case value == nil:
			return nil
		case write.at.Kind == ast.KindElementAccessExpression:
			return []callerDataMutationGift{{callerDataMutationAnyKey, value}}
		}
		return []callerDataMutationGift{{write.at.Name().Text(), value}}
	}
	var gifts []callerDataMutationGift
	if write.method.Text() != "assign" {
		return gifts
	}
	for _, copied := range slices.Backward(write.arguments) {
		literal := ast.SkipParentheses(copied)
		if literal.Kind != ast.KindObjectLiteralExpression {
			return gifts
		}
		for _, member := range slices.Backward(literal.Properties()) {
			if member.Kind == ast.KindSpreadAssignment {
				return gifts
			}
			property, isNamed := ast.TryGetTextOfPropertyName(member.Name())
			if !isNamed {
				property = callerDataMutationAnyKey
			}
			switch member.Kind {
			case ast.KindPropertyAssignment:
				gifts = append(gifts, callerDataMutationGift{property, member.Initializer()})
			case ast.KindShorthandPropertyAssignment:
				gifts = append(gifts, callerDataMutationGift{property, member.Name()})
			}
		}
	}
	return gifts
}

// callerDataMutationMemberOf is the property an access names, nil for an element reached by a computed key. Only a name
// or a literal key names one: `buffer[offset]` asked about `offset` answers with the variable.
func callerDataMutationMemberOf(typeChecker *checker.Checker, access *ast.Node) *ast.Symbol {
	if access.Kind == ast.KindPropertyAccessExpression {
		return typeChecker.GetSymbolAtLocation(access.Name())
	}
	if key := access.AsElementAccessExpression().ArgumentExpression; ast.IsStringOrNumericLiteralLike(key) {
		return typeChecker.GetSymbolAtLocation(key)
	}
	return nil
}
