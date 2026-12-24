package core

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/scope"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// changesInPlace answers whether a loop changes the object a name in its condition holds, without assigning the name.
//
//	while(day < departure) { nights.push(formatDay(day)); day.setUTCDate(day.getUTCDate() + 1); }
//
// `<` compares what a `Date` holds, and its own method changes that, so the loop ends. ESLint asks only whether a name
// is written and reports it. This is where cohere is deliberately quieter (#d9pafdf).
//
// Three questions, and all three have to say yes:
//
//	is the object read for what it holds?   `day < end` and `+day` do, and `node !== last` asks which object it is
//	does the loop do something to it?       a field written, or a call that is made for what it changes
//	can it change at all?                   a number or a string can't, so `log(count);` leaves `count` as it was
//
// A call is made for what it changes when nobody reads its value, `advance(day);`. In `nights.push(formatDay(day))`
// somebody does, and that line alone is what is left of a loop that forgot its step, which is the mistake the rule is
// for. A call whose value is read counts only where the change can be seen: a library's `set...` method, or a function
// of this file that changes its parameter. `printHours(day);` forgets the step as well, and nobody reads its value, so
// a function whose body is certain to be the one in this file is read there too (functionReading).
//
// It is asked only of a name about to be reported, and the type last of all, so a file with no such loop pays nothing.
type changesInPlace struct {
	ruleContext rule.Context

	// program is ruleContext's, named where the rule makes this, so what the rule reads of it is said there.
	program rule.Program

	referencesByDeclaration map[*ast.Node][]*ast.Node
}

func newChangesInPlace(
	ruleContext rule.Context,
	program rule.Program,
	referencesByDeclaration map[*ast.Node][]*ast.Node,
) changesInPlace {
	return changesInPlace{
		ruleContext:             ruleContext,
		program:                 program,
		referencesByDeclaration: referencesByDeclaration,
	}
}

// reach reports whether something able to run in the condition's loop changes the object its name holds.
func (changes changesInPlace) reach(condition *unmodifiedLoopCondition) bool {
	if !isReadForWhatItHolds(condition.identifier) {
		return false
	}
	loop := functionReading{loopName: condition.declaration, read: map[readParameter]bool{}}
	for _, identifier := range changes.referencesByDeclaration[condition.declaration] {
		if unmodifiedLoopHasModifierInLoop(changes.ruleContext, condition, identifier,
			changes.referencesByDeclaration) && changes.isChange(identifier, loop) {
			return changes.mayHoldObject(condition.identifier)
		}
	}
	return false
}

// isReadForWhatItHolds reports whether the operator nearest a name in a condition turns an object into what it holds: a
// comparison by size, arithmetic, `+day`, a template, or `key in taken`. `===`, `==`, `instanceof`, `!node` and a bare
// name ask which object it is, or whether there is one, and no change to the object moves that answer.
func isReadForWhatItHolds(identifier *ast.Node) bool {
	child := pastErasedWrappers(identifier)
	for {
		parent := child.Parent
		switch parent.Kind {
		case ast.KindPrefixUnaryExpression:
			return parent.AsPrefixUnaryExpression().Operator != ast.KindExclamationToken
		case ast.KindTemplateSpan:
			return true
		case ast.KindConditionalExpression:
			// `(isLate ? day : start) < end` compares the day, and `day ? 1 : 0` only asks whether there is one.
			if parent.AsConditionalExpression().Condition == child {
				return false
			}
		case ast.KindBinaryExpression:
			operator := parent.AsBinaryExpression().OperatorToken.Kind
			if !ast.IsLogicalOrCoalescingBinaryOperator(operator) {
				return operator != ast.KindInstanceOfKeyword && ast.IsRelationalOperatorOrHigher(operator)
			}
		default:
			return false
		}
		child = pastErasedWrappers(parent)
	}
}

// isChange reports whether an occurrence of a name is there to change the object it holds: a field of it written or
// deleted, one of its methods called, or the object handed to a function. within is the function the occurrence is read
// in, which the loop reaches by a call, and has none for the loop itself.
func (changes changesInPlace) isChange(identifier *ast.Node, within functionReading) bool {
	value := pastErasedWrappers(identifier)
	isMember := false
	for ast.IsAccessExpression(value.Parent) && accessedObject(value.Parent) == value {
		member := value.Parent
		value = pastErasedWrappers(member)
		if type_checking.IsWriteTarget(member) || ast.IsDeleteExpression(value.Parent) {
			return true
		}
		if ast.IsCallExpression(value.Parent) && value.Parent.Expression() == value {
			return isUnread(value.Parent, within) || changes.isLibrarySetter(member)
		}
		isMember = true
	}
	return !isMember && (changes.isHandedToBeChanged(value, within) ||
		within.isUnread && changes.goesOutOfSight(value, within))
}

// isLibrarySetter reports whether member is a `set...` method of the default library, `day.setDate`, which changes its
// object whether or not the value it gives back is read.
func (changes changesInPlace) isLibrarySetter(member *ast.Node) bool {
	return ast.IsPropertyAccessExpression(member) && strings.HasPrefix(member.Name().Text(), "set") &&
		rule.IsSymbolFromDefaultLibrary(
			changes.program, changes.ruleContext.TypeChecker.GetSymbolAtLocation(member.Name()))
}

// isHandedToBeChanged reports whether value, the object itself, is an argument of a call that may change it. A function
// of this file is read. Any other may change it where nobody reads the call's value.
func (changes changesInPlace) isHandedToBeChanged(value *ast.Node, within functionReading) bool {
	argument := value
	for ast.IsArrayLiteralExpression(argument.Parent) {
		// `Reflect.apply(advance, null, [day])` hands the day on.
		argument = pastErasedWrappers(argument.Parent)
	}
	call := argument.Parent
	if !ast.IsCallOrNewExpression(call) || !slices.Contains(call.Arguments(), argument) {
		return false
	}
	callee := pastErasedWrappersWithin(call.Expression())
	if changes.isLibraryFunction(callee) {
		if isFirstArgumentChanger(callee) {
			return call.Arguments()[0] == value
		}
		if !changes.handsArgumentsOn(callee, call, argument) {
			return false
		}
	}
	declarations := changes.declarationsOf(callee)
	if isUnread(call, within) && (argument != value || !isAlwaysTheseFunctions(declarations)) {
		return true
	}
	return argument == value && slices.ContainsFunc(declarations, func(declaration *ast.Node) bool {
		function := functionDeclaredBy(declaration)
		return function != nil && function.Body() != nil && changes.isChangedByBody(function, call, argument, within)
	})
}

// isLibraryFunction reports whether callee is a function the default library declares, or a method of the global
// `console`, which `@types/node` declares in a project without the DOM's types.
func (changes changesInPlace) isLibraryFunction(callee *ast.Node) bool {
	name := callee
	if ast.IsPropertyAccessExpression(callee) {
		name = callee.Name()
		if object := callee.Expression(); ast.IsIdentifier(object) && object.Text() == "console" &&
			scope.IsGlobalName(changes.ruleContext, object) {
			return true
		}
	}
	return ast.IsIdentifier(name) && rule.IsSymbolFromDefaultLibrary(
		changes.program, changes.ruleContext.TypeChecker.GetSymbolAtLocation(name))
}

// firstArgumentChangers are the default library's functions that exist to change the object they are handed first.
var firstArgumentChangers = map[string]bool{
	"Object.assign": true, "Object.defineProperties": true, "Object.defineProperty": true,
	"Object.setPrototypeOf": true, "Reflect.defineProperty": true, "Reflect.deleteProperty": true,
	"Reflect.set": true, "Reflect.setPrototypeOf": true,
}

func isFirstArgumentChanger(callee *ast.Node) bool {
	return ast.IsPropertyAccessExpression(callee) && ast.IsIdentifier(callee.Expression()) &&
		firstArgumentChangers[callee.Expression().Text()+"."+callee.Name().Text()]
}

// handsArgumentsOn reports whether a library function passes argument to a function of the project's: one it is called
// on, `advance.call(null, day)`, or one it is handed beside it, `setTimeout(advance, 0, day)`.
func (changes changesInPlace) handsArgumentsOn(callee *ast.Node, call *ast.Node, argument *ast.Node) bool {
	if ast.IsPropertyAccessExpression(callee) {
		switch callee.Name().Text() {
		case "apply", "bind", "call":
			return true
		}
	}
	return slices.ContainsFunc(call.Arguments(), func(other *ast.Node) bool {
		return other != argument && len(type_checking.CollectAllCallSignatures(
			changes.ruleContext.TypeChecker, changes.ruleContext.TypeChecker.GetTypeAtLocation(other))) > 0
	})
}

// isUnread reports whether nobody reads the value of a call: it is a statement or a loop's update, or stands where its
// value goes on to one, `await advance(day);`. What a function gives back, `() => advance(day)`, counts as read, since
// the one who calls the function may be asking, unless that call is known and nobody reads it (functionReading).
func isUnread(call *ast.Node, within functionReading) bool {
	child := pastErasedWrappers(call)
	for {
		parent := child.Parent
		switch parent.Kind {
		case ast.KindExpressionStatement, ast.KindVoidExpression:
			return true
		case ast.KindReturnStatement, ast.KindArrowFunction:
			return within.givesBack(child)
		case ast.KindForStatement:
			return parent.AsForStatement().Condition != child
		case ast.KindAwaitExpression:
		case ast.KindConditionalExpression:
			if parent.AsConditionalExpression().Condition == child {
				return false
			}
		case ast.KindBinaryExpression:
			binary := parent.AsBinaryExpression()
			isComma := binary.OperatorToken.Kind == ast.KindCommaToken
			if binary.Left == child {
				return isComma
			}
			if !isComma && !ast.IsLogicalOrCoalescingBinaryOperator(binary.OperatorToken.Kind) {
				return false
			}
		default:
			return false
		}
		child = pastErasedWrappers(parent)
	}
}

// mayHoldObject reports whether the type of a name leaves room for an object. A type that is all numbers, strings,
// booleans and the like can't change in place, and one that doesn't say, `any` or an unbounded type parameter, might.
func (changes changesInPlace) mayHoldObject(identifier *ast.Node) bool {
	held := type_checking.GetConstrainedTypeAtLocation(changes.ruleContext.TypeChecker, identifier)
	for part := range type_checking.UnionTypePartsSequence(held) {
		// A branded number, `number & { unit: 'Day' }`, is a number.
		if !slices.ContainsFunc(type_checking.IntersectionTypeParts(part), func(piece *checker.Type) bool {
			return type_checking.IsTypeFlagSet(piece, checker.TypeFlagsPrimitive)
		}) {
			return true
		}
	}
	return false
}

// erasedWrappers are what TypeScript lets stand around an expression and erases: parentheses, `as`, `<T>`, `satisfies`
// and `!`.
const erasedWrappers = ast.OEKParentheses | ast.OEKAssertions

// pastErasedWrappers is the outermost expression that is expression once those are gone.
func pastErasedWrappers(expression *ast.Node) *ast.Node {
	outermost := expression
	for ast.IsOuterExpression(outermost.Parent, erasedWrappers) {
		outermost = outermost.Parent
	}
	return outermost
}

// pastErasedWrappersWithin is the expression they stand around.
func pastErasedWrappersWithin(expression *ast.Node) *ast.Node {
	return ast.SkipOuterExpressions(expression, erasedWrappers)
}
