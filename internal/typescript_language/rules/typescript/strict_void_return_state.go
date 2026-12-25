package typescript

import (
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/unread_value"
)

const (
	strictVoidReturnName          = "@typescript-eslint/strict-void-return"
	strictVoidReturnExecutorGuard = "no-promise-executor-return"
	strictVoidReturnPromiseGuard  = "@typescript-eslint/no-misused-promises"
)

type strictVoidReturnState struct {
	ruleContext rule.Context

	// program is ruleContext's, named where the rule makes its state, so what the rule reads of it is said there.
	program rule.Program

	settings StrictVoidReturnOptions

	// placesLeft is placesLeftToPromiseRule, asked of the settings once for the file and only where a function gives
	// back a value, since most files hold none that does.
	placesLeft func() checkedVoidPlaces
}

func newStrictVoidReturnState(
	ruleContext rule.Context,
	program rule.Program,
	settings StrictVoidReturnOptions,
) *strictVoidReturnState {
	return &strictVoidReturnState{
		ruleContext: ruleContext,
		program:     program,
		settings:    settings,
		placesLeft:  sync.OnceValue(func() checkedVoidPlaces { return placesLeftToPromiseRule(ruleContext) }),
	}
}

// isVoidReturningFunctionType answers upstream's helper of the same name.
//
// Every call signature's return type is split into union constituents, and the whole thing counts
// as void-returning only when there is at least one constituent and every one of them is `void`.
// The emptiness test matters: a type with no call signatures is not a void-returning function, and
// without it every non-function contextual type would qualify vacuously.
func (state *strictVoidReturnState) isVoidReturningFunctionType(subject *checker.Type) bool {
	if subject == nil {
		return false
	}
	// The contextual type is split into union constituents before signatures are read, and leaving
	// that out was a real defect rather than a nicety. `let foo: (() => void) | null` gives a
	// contextual type of `(() => void) | null`, and asking a union for its own call signatures
	// returns none, so the whole rule went silent on every optional or nullable callback position.
	// Measured: three corpus cases turn on exactly that shape.
	//
	// `tsutils.getCallSignaturesOfType`, which upstream calls, does this splitting itself. The shim
	// exposes the raw checker method, which does not.
	found := 0
	for part := range type_checking.UnionTypePartsSequence(subject) {
		for _, signature := range checker.CheckerGetSignaturesOfType(
			state.ruleContext.TypeChecker,
			part,
			checker.SignatureKindCall,
		) {
			returnType := checker.CheckerGetReturnTypeOfSignature(state.ruleContext.TypeChecker, signature)
			for constituent := range type_checking.UnionTypePartsSequence(returnType) {
				found++
				if !type_checking.IsTypeFlagSet(constituent, checker.TypeFlagsVoid) {
					return false
				}
			}
		}
	}
	return found > 0
}

// checkAgainstBaseTypes answers upstream's `getBaseTypesOfClassMember` loop.
//
// A class member that overrides or implements one declared elsewhere is judged against what the
// base declared rather than against a contextual type, because there is no contextual position: the
// member simply sits in a class body. `class Bar extends Foo { cb = Math.random }` reports when
// `Foo.cb` is typed `() => void`.
//
// Upstream reports at most one finding per member however many bases match, and that is reproduced:
// two base types both expecting void would otherwise report the same member twice.
//
// Returns whether a base was found expecting a void function, so the caller can skip the ordinary
// contextual path rather than reporting the same member through two routes.
func (state *strictVoidReturnState) checkAgainstBaseTypes(member *ast.Node) bool {
	if state.ruleContext.TypeChecker == nil {
		return false
	}
	name := member.Name()
	if name == nil {
		return false
	}
	memberSymbol := state.ruleContext.TypeChecker.GetSymbolAtLocation(name)
	if memberSymbol == nil {
		return false
	}

	class := member.Parent
	if class == nil {
		return false
	}
	heritage := strictVoidReturnHeritageClauses(class)
	if heritage == nil {
		return false
	}

	for _, clause := range heritage.Nodes {
		types := clause.AsHeritageClause().Types
		if types == nil {
			continue
		}
		for _, baseTypeNode := range types.Nodes {
			baseType := state.ruleContext.TypeChecker.GetTypeAtLocation(baseTypeNode)
			if baseType == nil {
				continue
			}
			baseMemberSymbol := checker.CheckerGetPropertyOfType(
				state.ruleContext.TypeChecker,
				baseType,
				memberSymbol.Name(),
			)
			if baseMemberSymbol == nil {
				continue
			}
			baseMemberType := state.ruleContext.TypeChecker.GetTypeOfSymbolAtLocation(baseMemberSymbol, member)
			if baseMemberType == nil || !state.isVoidReturningFunctionType(baseMemberType) {
				continue
			}
			// The value judged is the member's own function: a property's initializer, or the
			// method itself.
			subject := member
			if member.Kind == ast.KindPropertyDeclaration {
				initializer := member.AsPropertyDeclaration().Initializer
				if initializer == nil {
					return true
				}
				subject = initializer
			}
			state.reportIfNonVoidFunction(subject)
			// At most one finding per member, however many bases match.
			return true
		}
	}
	return false
}

// reportIfNonVoidFunctionAtProperty checks a shorthand method against its property's expected type.
//
// A method has no initializer expression, so `getContextualType` has nothing to ask about. The
// expected type is read from the property name instead, which the checker resolves against the
// contextual object type, and the method itself is then judged exactly as a function literal would
// be. Upstream reaches the same place through its own object-property path.
func (state *strictVoidReturnState) reportIfNonVoidFunctionAtProperty(property *ast.Node) {
	if state.ruleContext.TypeChecker == nil {
		return
	}
	name := property.Name()
	if name == nil {
		return
	}
	// The property's expected type comes from the enclosing object's contextual type, looked up by
	// name. Asking the method's own name for a contextual type answers nil, measured, because a
	// method name is a declaration rather than a value position.
	object := property.Parent
	if object == nil || object.Kind != ast.KindObjectLiteralExpression {
		return
	}
	objectExpected := checker.CheckerGetContextualType(state.ruleContext.TypeChecker, object, 0)
	if objectExpected == nil {
		return
	}
	propertyName, readable := strictVoidReturnPropertyName(name)
	if !readable {
		return
	}
	var expected *checker.Type
	for part := range type_checking.UnionTypePartsSequence(objectExpected) {
		symbol := checker.CheckerGetPropertyOfType(state.ruleContext.TypeChecker, part, propertyName)
		if symbol == nil {
			continue
		}
		if candidate := state.ruleContext.TypeChecker.GetTypeOfSymbolAtLocation(symbol, property); candidate != nil {
			expected = candidate
			break
		}
	}
	if expected == nil || !state.isVoidReturningFunctionType(expected) {
		return
	}
	state.reportIfNonVoidFunction(property)
}

// checkExpression is upstream's `checkExpressionNode`, and reports whether the position expected a
// void function.
func (state *strictVoidReturnState) checkExpression(node *ast.Node) bool {
	if node == nil || state.ruleContext.TypeChecker == nil {
		return false
	}
	expected := checker.CheckerGetContextualType(state.ruleContext.TypeChecker, node, 0)
	if expected == nil || !state.isVoidReturningFunctionType(expected) {
		return false
	}
	state.reportIfNonVoidFunction(node)
	return true
}

// allowedReturnFlags is the set of return types a void position tolerates.
func (state *strictVoidReturnState) allowedReturnFlags() checker.TypeFlags {
	allowed := checker.TypeFlagsVoid | checker.TypeFlagsNever | checker.TypeFlagsUndefined
	if state.settings.AllowReturnAny {
		allowed |= checker.TypeFlagsAny
	}
	return allowed
}

// isNonVoidFunctionValue answers whether the value is a function with a return this rule does not
// accept, from the value's own type alone. It is the first step of reportIfNonVoidFunction, which
// is silent whenever this is false, so a position whose expected type is costly to resolve asks it
// before asking the position (#hekjpw3). With no checker it has no type to answer from, and is false.
func (state *strictVoidReturnState) isNonVoidFunctionValue(node *ast.Node) bool {
	if state.ruleContext.TypeChecker == nil {
		return false
	}
	allowed := state.allowedReturnFlags()

	actual := checker.CheckerGetApparentType(
		state.ruleContext.TypeChecker,
		state.ruleContext.TypeChecker.GetTypeAtLocation(node),
	)
	if actual == nil {
		return false
	}

	// Already void: every constituent of every call signature's return type is acceptable.
	acceptable := true
	sawOne := false
	for part := range type_checking.UnionTypePartsSequence(actual) {
		for _, signature := range checker.CheckerGetSignaturesOfType(
			state.ruleContext.TypeChecker,
			part,
			checker.SignatureKindCall,
		) {
			returnType := checker.CheckerGetReturnTypeOfSignature(state.ruleContext.TypeChecker, signature)
			for constituent := range type_checking.UnionTypePartsSequence(returnType) {
				sawOne = true
				if !type_checking.IsTypeFlagSet(constituent, allowed) {
					acceptable = false
				}
			}
		}
	}
	// No call signatures means nothing to complain about here, and upstream's `every` over an
	// empty list is vacuously true, so both land on the same silence.
	return sawOne && !acceptable
}

// reportIfNonVoidFunction is the decision tree, and its order is upstream's.
func (state *strictVoidReturnState) reportIfNonVoidFunction(node *ast.Node) {
	if !state.isNonVoidFunctionValue(node) {
		return
	}
	if state.isLeftToPromiseRule(node) || state.isPromiseKept(node) {
		// The promise is passed over, and it is the whole of an async function and of one that says what it gives
		// back. Any other may give back a plain value on a line of its own, which no-misused-promises says nothing of.
		if !strictVoidReturnIsAsync(node) && strictVoidReturnTypeAnnotation(node) == nil {
			state.reportReturns(node, true)
		}
		return
	}

	isArrow := node.Kind == ast.KindArrowFunction
	isFunctionExpression := node.Kind == ast.KindFunctionExpression
	// A shorthand method reaches here from the object-property arm and is a function literal for
	// every purpose below: it can be async, it can carry a return annotation, and it has a block
	// body whose returns are its own.
	isMethod := node.Kind == ast.KindMethodDeclaration || node.Kind == ast.KindGetAccessor
	if !isArrow && !isFunctionExpression && !isMethod {
		// Not a function literal, so there is nothing to point inside. Upstream reports the node. Here a
		// function given by name is judged as the call of it (#f3b03hs).
		if unread_value.IsStatementByName(state.ruleContext, node) {
			return
		}
		state.ruleContext.ReportNode(node, strictVoidReturnNonVoidFunctionMessage())
		return
	}

	if strictVoidReturnIsGenerator(node) {
		state.ruleContext.ReportRange(
			strictVoidReturnHeadRange(state.ruleContext, node),
			strictVoidReturnNonVoidFunctionMessage(),
		)
		return
	}

	if strictVoidReturnIsAsync(node) {
		state.ruleContext.ReportRange(
			strictVoidReturnHeadRange(state.ruleContext, node),
			strictVoidReturnAsyncFunctionMessage(),
		)
		return
	}

	// A sync function literal.

	// A concise arrow body is its own return, and it reports on the body rather than on the
	// function or on a `return` keyword there is none of. This branch sits before the annotation
	// check, which matters: a shorthand arrow with a non-void annotation reports here rather than
	// at the annotation. Missing it cost 54 of 107 reporting cases on the first writing, all of
	// them this shape, because the block-body walk below has nothing to walk.
	//
	// The parentheses are unwrapped for the span. ESTree has no parenthesis node, so upstream's body
	// in `(chunk) => (total += chunk)` is the assignment and its finding starts at `total`; reporting
	// our `ParenthesizedExpression` pointed one column early.
	if body := strictVoidReturnBody(node); body != nil && body.Kind != ast.KindBlock {
		if state.isLeftToExecutorRule(node, body) ||
			unread_value.IsStatement(state.ruleContext, state.program, body) {
			return
		}
		state.ruleContext.ReportNode(ast.SkipParentheses(body), strictVoidReturnNonVoidReturnMessage())
		return
	}

	// An explicit non-void return annotation is reported at the annotation rather than at the
	// function.
	if annotation := strictVoidReturnTypeAnnotation(node); annotation != nil {
		if annotation.Kind != ast.KindVoidKeyword {
			state.ruleContext.ReportNode(annotation, strictVoidReturnNonVoidFunctionMessage())
			return
		}
	}

	// Otherwise every offending return statement is reported, at its `return` keyword.
	state.reportReturns(node, false)
}

// reportReturns reports each `return` of a value in the braces of function, at the keyword. arePromisesLeft passes over
// a promise, where no-misused-promises has judged the function for it, or none is lost.
func (state *strictVoidReturnState) reportReturns(function *ast.Node, arePromisesLeft bool) {
	body := strictVoidReturnBody(function)
	if body == nil || body.Kind != ast.KindBlock {
		return
	}
	typeChecker := state.ruleContext.TypeChecker
	for _, statement := range strictVoidReturnWalkStatements(body) {
		argument := statement.AsReturnStatement().Expression
		if argument == nil {
			continue
		}
		returnType := typeChecker.GetTypeAtLocation(argument)
		if type_checking.IsTypeFlagSet(returnType, state.allowedReturnFlags()) ||
			state.isLeftToExecutorRule(function, argument) ||
			arePromisesLeft && type_checking.IsThenableType(typeChecker, argument, returnType) {
			continue
		}
		state.ruleContext.ReportRange(scanner.GetRangeOfTokenAtPosition(state.ruleContext.SourceFile, statement.Pos()),
			strictVoidReturnNonVoidReturnMessage())
	}
}

// isLeftToPromiseRule is whether no-misused-promises has judged node, a function where nothing should be given back, so
// that one place has one finding at most. That rule says what goes wrong with a promise, and this one only that a value
// isn't wanted. Its own judgment is asked, so a place it doesn't look at, an item of a list or what a short arrow
// function gives back, stays this rule's.
//
// A promise that rule finds and leaves alone, because nothing is lost, is left alone here too. Reporting it would only
// bring the finding back under another name.
func (state *strictVoidReturnState) isLeftToPromiseRule(node *ast.Node) bool {
	return voidPlaces{typeChecker: state.ruleContext.TypeChecker}.isJudged(node, state.placesLeft())
}

// isPromiseKept is whether node is a function that gives back a promise, handed to a call that waits for it or never
// runs it (libraryCalls). That holds whatever no-misused-promises is set to, so this rule sees it for itself.
func (state *strictVoidReturnState) isPromiseKept(node *ast.Node) bool {
	calls := libraryCalls{typeChecker: state.ruleContext.TypeChecker, program: state.program}
	return calls.isLosslessFor(node) &&
		voidPlaces{typeChecker: state.ruleContext.TypeChecker}.returnsThenable(node)
}

// placesLeftToPromiseRule is the kinds of place no-misused-promises looks at in this file, by its own options, and none
// where it is off or only warns beside an error of this rule's.
func placesLeftToPromiseRule(ruleContext rule.Context) checkedVoidPlaces {
	if !ruleContext.RuleAsSevereFor(strictVoidReturnPromiseGuard, strictVoidReturnName) {
		return checkedVoidPlaces{}
	}
	given, isTold := rule.RuleOptionsFor(ruleContext, NoMisusedPromises)
	if !isTold {
		return checkedVoidPlaces{}
	}
	// Ignored: a rule given no options reads the zero value, whose defaults checkedVoidPlaces fills in.
	options, _ := given.Read()
	return options.checkedVoidPlaces()
}

// isLeftToExecutorRule is whether `no-promise-executor-return` speaks of given, a plain value function gives back as a
// promise's setup function. It names what goes wrong there, a forgotten `resolve`, so one place has one finding. Where
// that rule is off for the file, or only warns, this one judges the value itself.
func (state *strictVoidReturnState) isLeftToExecutorRule(function *ast.Node, given *ast.Node) bool {
	typeChecker := state.ruleContext.TypeChecker
	return unread_value.IsPromiseSetup(state.ruleContext, function) &&
		!unread_value.MayBePromise(typeChecker, given, typeChecker.GetTypeAtLocation(given)) &&
		state.ruleContext.RuleAsSevereFor(strictVoidReturnExecutorGuard, strictVoidReturnName)
}

// checkCall is upstream's `checkFunctionCallNode`.
//
// It does not simply ask the contextual type of each argument, and the reason is overloads:
// `getContextualType` resolves to the first overload's parameter type even when another overload is
// the one that matches, so a call like `addEventListener` whose overloads differ in callback return
// type would be judged against the wrong one. Upstream therefore collects the expected return type
// from every signature and only trusts the contextual type when there is a single signature or when
// all of them agree that the position is void.
func (state *strictVoidReturnState) checkCall(node *ast.Node) {
	if state.ruleContext.TypeChecker == nil {
		return
	}

	var arguments *ast.NodeList
	var callee *ast.Node
	signatureKind := checker.SignatureKindCall
	if node.Kind == ast.KindCallExpression {
		call := node.AsCallExpression()
		arguments, callee = call.Arguments, call.Expression
	} else {
		newExpression := node.AsNewExpression()
		arguments, callee = newExpression.Arguments, newExpression.Expression
		signatureKind = checker.SignatureKindConstruct
	}
	if arguments == nil || len(arguments.Nodes) == 0 || callee == nil {
		return
	}

	calleeType := state.ruleContext.TypeChecker.GetTypeAtLocation(callee)
	if calleeType == nil {
		return
	}
	signatures := []*checker.Signature{}
	for constituent := range type_checking.UnionTypePartsSequence(calleeType) {
		signatures = append(signatures,
			checker.CheckerGetSignaturesOfType(state.ruleContext.TypeChecker, constituent, signatureKind)...)
	}

	for index, argument := range arguments.Nodes {
		if argument.Kind == ast.KindSpreadElement {
			continue
		}

		expectedReturns := []*checker.Type{}
		for _, signature := range signatures {
			parameters := checker.ParametersOfSignature(signature)
			if index >= len(parameters) {
				continue
			}
			parameterType := state.ruleContext.TypeChecker.GetTypeOfSymbolAtLocation(parameters[index], callee)
			if parameterType == nil {
				continue
			}
			for constituent := range type_checking.UnionTypePartsSequence(parameterType) {
				for _, parameterSignature := range checker.CheckerGetSignaturesOfType(
					state.ruleContext.TypeChecker, constituent, checker.SignatureKindCall) {
					expectedReturns = append(expectedReturns,
						checker.CheckerGetReturnTypeOfSignature(state.ruleContext.TypeChecker, parameterSignature))
				}
			}
		}

		allReturnVoid := true
		for _, returnType := range expectedReturns {
			// A type parameter is treated like void, because `getTypeOfSymbolAtLocation` hands back
			// an unresolved `T` even for overloads that do match, and there is no way to tell which
			// generic overload applies.
			if !strictVoidReturnIsVoid(returnType) &&
				!strictVoidReturnIsNullishOrAny(returnType) &&
				!type_checking.IsTypeParameter(returnType) {
				allReturnVoid = false
				break
			}
		}

		if (len(signatures) == 1 || allReturnVoid) && state.checkExpression(argument) {
			continue
		}

		anyVoid := false
		everyNullishOrAny := true
		for _, returnType := range expectedReturns {
			if strictVoidReturnIsVoid(returnType) {
				anyVoid = true
			}
			if !strictVoidReturnIsNullishOrAny(returnType) {
				everyNullishOrAny = false
			}
		}
		if anyVoid && everyNullishOrAny {
			state.reportIfNonVoidFunction(argument)
		}
	}
}
