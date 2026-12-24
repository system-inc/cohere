package core

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// functionReading is a function of this file, read for what one call of it does to the object it is handed. The loop
// itself is read as one with no function.
//
//	function printHours(day: Date) { log(day.getHours()); }     printHours(day); is no step
//	function advance(day: Date) { day.setDate(4); }             advance(day); is one
//
// The answer is the one the loop would get if the function's body stood in it, with one difference. A body can lose sight
// of the object, `const next = day;`, and then a call nobody reads still counts as a step, since an ordinary loop
// reported by mistake is worse than a forgotten step missed.
type functionReading struct {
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

// declarationsOf is what this file declares callee as: a name, or a member of an object.
func (changes changesInPlace) declarationsOf(callee *ast.Node) []*ast.Node {
	name := callee
	if ast.IsPropertyAccessExpression(callee) {
		name = callee.Name()
	}
	if !ast.IsMemberName(name) {
		return nil
	}
	return rule.DeclarationsIn(
		changes.ruleContext.SourceFile, changes.ruleContext.TypeChecker.GetSymbolAtLocation(name))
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

// isChangedByBody reports whether function's body changes the object call hands it as argument, or, where nobody reads
// the call's value, may change it out of sight.
func (changes changesInPlace) isChangedByBody(
	function *ast.Node, call *ast.Node, argument *ast.Node, caller functionReading,
) bool {
	within := functionReading{
		function: function, isUnread: isUnread(call, caller), loopName: caller.loopName, read: caller.read,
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
	occurrences := changes.referencesByDeclaration[parameter]
	// A list of the rest, a pattern, and a parameter given another value, `day = new Date(day)`, aren't the object by one
	// name throughout.
	if parameter.AsParameterDeclaration().DotDotDotToken != nil || !ast.IsIdentifier(parameter.Name()) ||
		slices.ContainsFunc(occurrences, reference.WritesToBinding) {
		return within.isUnread
	}
	key := readParameter{parameter: parameter, isUnread: within.isUnread}
	if within.read[key] {
		return false
	}
	within.read[key] = true
	return slices.ContainsFunc(occurrences, func(occurrence *ast.Node) bool {
		return changes.isChange(occurrence, within)
	}) || within.isUnread && (changes.isLoopNameChangedIn(within) || changes.hasUnindexedUse(within, parameter))
}

// isLoopNameChangedIn reports whether the function being read changes what the loop's condition reads by the condition's
// own name, `const step = (from: Date) => { day = addDays(from, 1); };`.
func (changes changesInPlace) isLoopNameChangedIn(within functionReading) bool {
	return slices.ContainsFunc(changes.referencesByDeclaration[within.loopName], func(occurrence *ast.Node) bool {
		return functionInLoopIsUnder(occurrence, within.function) &&
			(functionInLoopWritesTo(occurrence) || changes.isChange(occurrence, within))
	})
}

// hasUnindexedUse reports whether the function being read uses its parameter where the index of references doesn't show
// it: through `arguments`, or in `{ day }`, where the checker names the property and not the parameter.
func (changes changesInPlace) hasUnindexedUse(within functionReading, parameter *ast.Node) bool {
	found := false
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		switch node.Kind {
		case ast.KindIdentifier:
			found = found || node.Text() == "arguments" && functionInLoopIsReadableReference(node)
		case ast.KindShorthandPropertyAssignment:
			found = found || node.Name().Text() == parameter.Name().Text() &&
				changes.goesOutOfSight(node.Name(), within)
		}
		return found || node.ForEachChild(visit)
	}
	return visit(within.function)
}

// goesOutOfSight reports whether value, the object itself, goes on from where it stands under another name, where
// nothing more is known of it: `const next = day;`, `this.day = day;`, `advance({ day });`. A comparison, a template and
// a member read take nothing on, and isChange has judged a call that is handed the object itself.
func (changes changesInPlace) goesOutOfSight(value *ast.Node, within functionReading) bool {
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
			return !within.givesBack(child)
		case ast.KindCallExpression, ast.KindNewExpression:
			return child != value && !changes.isKeptByLibrary(parent, child)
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

// isKeptByLibrary reports whether argument goes to a function of the default library that hands it to nobody,
// `visits.push({ day })`.
func (changes changesInPlace) isKeptByLibrary(call *ast.Node, argument *ast.Node) bool {
	callee := pastErasedWrappersWithin(call.Expression())
	return changes.isLibraryFunction(callee) && !changes.handsArgumentsOn(callee, call, argument)
}
