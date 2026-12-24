package core

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// functionReading is a function of this file, read for what one call of it does to the object it is handed. The loop
// itself is read as one with no function.
//
//	function printHours(day: Date) { log(day.getHours()); }     printHours(day); is no step
//	function advance(day: Date) { day.setDate(4); }             advance(day); is one
//
// The answer is the one the loop would get if the function's body stood in it, with one difference. A body can lose
// sight of the object, `const next = day;`, and then a call nobody reads still counts as a step, since an ordinary loop
// reported by mistake is worse than a forgotten step missed.
type functionReading struct {
	changes changesInPlace

	function *ast.Node

	// isUnread is whether nobody reads the call's value, and so nobody reads what the function gives back.
	isUnread bool

	// loopName is the declaration of the name in the loop's condition, which a function can also change by that name.
	loopName *ast.Node

	// read holds what has been read since the loop, so functions that call each other are each read once. Whatever is
	// found anywhere makes the answer yes, so a second reading has nothing to add.
	read map[readParameter]bool
}

// readParameter is a parameter as one kind of call reads it.
type readParameter struct {
	parameter *ast.Node
	isUnread  bool
}

// givesBack reports whether child is what the function being read gives back, to a call whose value nobody reads.
func (reading functionReading) givesBack(child *ast.Node) bool {
	return reading.isUnread && unmodifiedLoopNearestFunction(child) == reading.function
}

// isChange reports whether an occurrence of a name in what is being read is there to change the object it holds: a
// field of it written or deleted, one of its methods called, or the object handed to a function.
func (reading functionReading) isChange(identifier *ast.Node) bool {
	value := pastErasedWrappers(identifier)
	isMember := false
	for ast.IsAccessExpression(value.Parent) && accessedObject(value.Parent) == value {
		member := value.Parent
		value = pastErasedWrappers(member)
		if type_checking.IsWriteTarget(member) || ast.IsDeleteExpression(value.Parent) {
			return true
		}
		if ast.IsCallExpression(value.Parent) && value.Parent.Expression() == value {
			return isUnread(value.Parent, reading) || reading.changes.isLibrarySetter(member)
		}
		isMember = true
	}
	return !isMember && (reading.isHandedToBeChanged(value) || reading.isUnread && reading.goesOutOfSight(value))
}

// isHandedToBeChanged reports whether value, the object itself, is an argument of a call that may change it. A function
// of this file is read. Any other may change it where nobody reads the call's value.
func (reading functionReading) isHandedToBeChanged(value *ast.Node) bool {
	// `Reflect.apply(advance, null, [day])` and `travel({ day, nights })` hand the day on.
	argument := pastLiterals(value)
	call := argument.Parent
	if !ast.IsCallOrNewExpression(call) || !slices.Contains(call.Arguments(), argument) {
		return false
	}
	callee := pastErasedWrappersWithin(call.Expression())
	if reading.changes.isLibraryFunction(callee) {
		if isFirstArgumentChanger(callee) {
			return call.Arguments()[0] == value
		}
		if !reading.changes.handsArgumentsOn(callee, call, argument) {
			return false
		}
	}
	declarations := reading.changes.declarationsOf(callee)
	if isUnread(call, reading) && (argument != value || !isAlwaysTheseFunctions(declarations)) {
		return true
	}
	return argument == value && slices.ContainsFunc(declarations, func(declaration *ast.Node) bool {
		function := functionDeclaredBy(declaration)
		return function != nil && function.Body() != nil && reading.isChangedByBody(function, call, argument)
	})
}

// pastLiterals is the outermost list or object that value is written into, `[day]`, `{ day }` or `{ stay: { day } }`,
// and value itself where there is none.
func pastLiterals(value *ast.Node) *ast.Node {
	outermost := value
	for {
		literal := outermost.Parent
		if ast.IsPropertyAssignment(literal) || ast.IsShorthandPropertyAssignment(literal) {
			literal = literal.Parent
		}
		if !ast.IsArrayLiteralExpression(literal) && !ast.IsObjectLiteralExpression(literal) {
			return outermost
		}
		outermost = pastErasedWrappers(literal)
	}
}

// isAlwaysTheseFunctions reports whether a call of what declarations declare runs a body written there and no other. An
// import, a `declare`d function, a parameter, a `let`, a field and a method that a subclass can override may all run
// something else.
func isAlwaysTheseFunctions(declarations []*ast.Node) bool {
	hasBody := false
	for _, declaration := range declarations {
		switch declaration.Kind {
		case ast.KindFunctionDeclaration, ast.KindFunctionExpression:
		case ast.KindVariableDeclaration:
			if !ast.IsVarConst(declaration) {
				return false
			}
		case ast.KindMethodDeclaration:
			if !classMethodsUseThisIsPrivate(declaration) {
				return false
			}
		default:
			return false
		}
		// An overload has no body, and the function it belongs to has one.
		function := functionDeclaredBy(declaration)
		hasBody = hasBody || function != nil && function.Body() != nil
	}
	return hasBody
}

// functionDeclaredBy is the function a declaration names: itself, or the one its name is given, and nil for any other.
func functionDeclaredBy(declaration *ast.Node) *ast.Node {
	if ast.IsFunctionLikeDeclaration(declaration) {
		return declaration
	}
	if !ast.IsVariableDeclaration(declaration) && !ast.IsPropertyAssignment(declaration) &&
		!ast.IsPropertyDeclaration(declaration) {
		return nil
	}
	if given := declaration.Initializer(); given != nil {
		if function := pastErasedWrappersWithin(given); ast.IsFunctionExpressionOrArrowFunction(function) {
			return function
		}
	}
	return nil
}

// isChangedByBody reports whether function's body changes the object that call, in what is being read, hands it as
// argument, or, where nobody reads the call's value, may change it out of sight.
func (reading functionReading) isChangedByBody(function *ast.Node, call *ast.Node, argument *ast.Node) bool {
	within := functionReading{
		changes:  reading.changes,
		function: function,
		isUnread: isUnread(call, reading),
		loopName: reading.loopName,
		read:     reading.read,
	}
	parameters := function.Parameters()
	if len(parameters) > 0 && ast.IsThisParameter(parameters[0]) {
		parameters = parameters[1:]
	}
	position := slices.Index(call.Arguments(), argument)
	if position >= len(parameters) || slices.ContainsFunc(call.Arguments()[:position], ast.IsSpreadElement) {
		return within.isUnread
	}
	parameter := parameters[position]
	occurrences := reading.changes.referencesByDeclaration[parameter]
	// A list of the rest and a pattern aren't the object by one name.
	if parameter.AsParameterDeclaration().DotDotDotToken != nil || !ast.IsIdentifier(parameter.Name()) {
		return within.isUnread
	}
	// A parameter given another value, `day = new Date(day)`, may hold either where it's changed. A change there isn't
	// certain, so it counts only where nobody reads the call's value.
	if !within.isUnread && slices.ContainsFunc(occurrences, reference.WritesToBinding) {
		return false
	}
	key := readParameter{parameter: parameter, isUnread: within.isUnread}
	if within.read[key] {
		return false
	}
	within.read[key] = true
	return slices.ContainsFunc(occurrences, func(occurrence *ast.Node) bool {
		// Another value for the parameter leaves the caller's object as it was.
		return !reference.WritesToBinding(occurrence) && within.isChange(occurrence)
	}) || within.isUnread && (within.isLoopNameChanged() || within.usesArguments())
}

// isLoopNameChanged reports whether the function being read changes what the loop's condition reads by the condition's
// own name, `const step = (from: Date) => { day = addDays(from, 1); };`.
func (reading functionReading) isLoopNameChanged() bool {
	occurrences := reading.changes.referencesByDeclaration[reading.loopName]
	return slices.ContainsFunc(occurrences, func(occurrence *ast.Node) bool {
		return functionInLoopIsUnder(occurrence, reading.function) &&
			(functionInLoopWritesTo(occurrence) || reading.isChange(occurrence))
	})
}

// usesArguments reports whether the function being read uses `arguments`, which holds the object by no name.
func (reading functionReading) usesArguments() bool {
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		return ast.IsIdentifier(node) && node.Text() == "arguments" && functionInLoopIsReadableReference(node) ||
			node.ForEachChild(visit)
	}
	return visit(reading.function)
}

// goesOutOfSight reports whether value, the object itself, goes on from where it stands under another name, where
// nothing more is known of it: `const next = day;`, `this.day = day;`, `log(step({ day }));`. A comparison, a template
// and a member read take nothing on, and isChange has judged a call that is handed the object itself.
func (reading functionReading) goesOutOfSight(value *ast.Node) bool {
	child := value
	for {
		parent := child.Parent
		switch parent.Kind {
		case ast.KindParameter:
			return parent.Name() != child
		case ast.KindIfStatement, ast.KindPrefixUnaryExpression, ast.KindTypeOfExpression:
			return false
		case ast.KindTemplateSpan:
			return ast.IsTaggedTemplateExpression(parent.Parent.Parent)
		case ast.KindReturnStatement, ast.KindArrowFunction:
			return !reading.givesBack(child)
		case ast.KindCallExpression, ast.KindNewExpression:
			return child != value && !reading.changes.isKeptByLibrary(parent, child)
		case ast.KindConditionalExpression:
			if parent.AsConditionalExpression().Condition == child {
				return false
			}
		case ast.KindBinaryExpression:
			operator := parent.AsBinaryExpression().OperatorToken.Kind
			if !ast.IsLogicalOrCoalescingBinaryOperator(operator) {
				return operator == ast.KindCommaToken || ast.IsAssignmentOperator(operator)
			}
		case ast.KindShorthandPropertyAssignment, ast.KindPropertyAssignment, ast.KindObjectLiteralExpression,
			ast.KindArrayLiteralExpression:
		default:
			return true
		}
		child = pastErasedWrappers(parent)
	}
}
