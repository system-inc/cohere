package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// narrowCatchConstantDepth is how many constants deep a test is followed to the expression that holds it, `const
// isRaceRefill = isErrorNumberException(error) && error.code === 'ENOTEMPTY'`, enough for a name built from a
// name, and a bound on a chain that never ends.
const narrowCatchConstantDepth = 4

// narrowCatchBaseDepth is how many bases deep a class is followed to Error, past any hierarchy the house writes and
// short of a cycle a broken program could declare.
const narrowCatchBaseDepth = 16

// narrowCatchNarrowing is one catch's guard over its block's graph: it closes the edge each narrowing test of the
// binding takes when the test holds, and remembers whether any did, so a catch that narrows on one kind and lets the
// rest out is told from a blanket fallback.
type narrowCatchNarrowing struct {
	judgment      *narrowCatchJudgment
	block         *ast.Node
	bindingSymbol *ast.Symbol
	seen          bool
	// errorType is the global `Error` as the block sees it, read once and only when a test names a type.
	errorType *checker.Type
	errorRead bool
}

// guards says whether a test's edge is the one a narrowing test of the binding takes. A test negated reaches here
// with its edges swapped by the graph, so truth is read from the edge and never from the syntax.
func (narrowing *narrowCatchNarrowing) guards(test *ast.Node, truth bool) bool {
	narrowsOnTrue, narrowsOnFalse := narrowing.narrowingOf(test, 0)
	if test.Kind == ast.KindCaseClause {
		narrowsOnTrue, narrowsOnFalse = narrowing.narrowsCase(test), false
	}
	if !narrowsOnTrue && !narrowsOnFalse {
		return false
	}
	narrowing.seen = true
	if truth {
		return narrowsOnTrue
	}
	return narrowsOnFalse
}

// narrowsCase says whether a switch's `case` narrows into its body: its test is a literal, on a discriminant that is
// a property read off the binding.
func (narrowing *narrowCatchNarrowing) narrowsCase(clause *ast.Node) bool {
	switchStatement := clause.Parent.Parent
	return narrowing.isPropertyOfBinding(switchStatement.AsSwitchStatement().Expression) &&
		isNarrowingLiteral(clause.AsCaseClause().Expression)
}

// narrowingOf says on which of an expression's values the binding is narrowed: whether its holding means the binding
// is of a kind the expression names, and whether its failing does.
//
// The tests that narrow are `binding instanceof X`; a call that tests the binding, passed it and answering a boolean
// or a type predicate on it, `isNotFound(error)`, or answering a type predicate on a property of it,
// `Array.isArray(error.errors)`; a member check on it, `'errors' in error`; a property read off the binding compared
// with a literal, which narrows where it holds for `===` and `==` and where it fails for `!==` and `!=`; and a parse
// of the binding compared with `undefined`, which narrows where the parse's answer is defined. `!` swaps the two, an
// `&&` holds narrowed when either side does and fails narrowed when both do, and an `||` the other way round. A
// constant the block declares stands for the expression it holds, so a test named once and read at the branch narrows
// there.
func (narrowing *narrowCatchNarrowing) narrowingOf(expression *ast.Node, depth int) (bool, bool) {
	if expression == nil || depth > narrowCatchConstantDepth {
		return false, false
	}
	unwrapped := skipCasts(expression)
	switch unwrapped.Kind {
	case ast.KindPrefixUnaryExpression:
		unary := unwrapped.AsPrefixUnaryExpression()
		if unary.Operator != ast.KindExclamationToken {
			return false, false
		}
		narrowsOnTrue, narrowsOnFalse := narrowing.narrowingOf(unary.Operand, depth)
		return narrowsOnFalse, narrowsOnTrue
	case ast.KindBinaryExpression:
		binary := unwrapped.AsBinaryExpression()
		switch binary.OperatorToken.Kind {
		case ast.KindAmpersandAmpersandToken:
			leftOnTrue, leftOnFalse := narrowing.narrowingOf(binary.Left, depth)
			rightOnTrue, rightOnFalse := narrowing.narrowingOf(binary.Right, depth)
			return leftOnTrue || rightOnTrue, leftOnFalse && rightOnFalse
		case ast.KindBarBarToken:
			leftOnTrue, leftOnFalse := narrowing.narrowingOf(binary.Left, depth)
			rightOnTrue, rightOnFalse := narrowing.narrowingOf(binary.Right, depth)
			return leftOnTrue && rightOnTrue, leftOnFalse || rightOnFalse
		case ast.KindInstanceOfKeyword:
			return narrowing.judgment.isBinding(binary.Left, narrowing.bindingSymbol) &&
				!narrowing.instancesTakeEveryError(binary.Right), false
		case ast.KindInKeyword:
			// `'errors' in error` holds only for the errors carrying that member, and `'message' in error` for every
			// one. A key that isn't a literal can't be told from a member every Error has.
			return isNarrowingLiteral(binary.Left) &&
				narrowing.judgment.isBinding(binary.Right, narrowing.bindingSymbol) &&
				!narrowing.everyErrorHas(binary.Left), false
		case ast.KindEqualsEqualsEqualsToken, ast.KindEqualsEqualsToken:
			// A parse's answer narrows where it is not undefined, so a test that it is narrows where it fails.
			if narrowing.comparesParseWithUndefined(binary) {
				return false, true
			}
			return narrowing.comparesPropertyWithLiteral(binary), false
		case ast.KindExclamationEqualsEqualsToken, ast.KindExclamationEqualsToken:
			if narrowing.comparesParseWithUndefined(binary) {
				return true, false
			}
			return false, narrowing.comparesPropertyWithLiteral(binary)
		}
	case ast.KindCallExpression:
		return narrowing.isTestOfBinding(unwrapped), false
	case ast.KindIdentifier:
		if initializer := narrowing.constantInitializer(unwrapped); initializer != nil {
			return narrowing.narrowingOf(initializer, depth+1)
		}
	}
	return false, false
}

// constantInitializer is the expression a name holds when the name is a constant the block declares with one, or
// nil: a `let` may hold something else by the time the branch reads it, and a constant from outside the catch
// can't hold a test of its binding.
func (narrowing *narrowCatchNarrowing) constantInitializer(identifier *ast.Node) *ast.Node {
	symbol := narrowing.judgment.ruleContext.TypeChecker.GetSymbolAtLocation(identifier)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}
	declaration := symbol.ValueDeclaration()
	if declaration.Kind != ast.KindVariableDeclaration || !ast.IsVarConst(declaration) ||
		declaration.Name().Kind != ast.KindIdentifier ||
		declaration.Pos() < narrowing.block.Pos() || declaration.End() > narrowing.block.End() {
		return nil
	}
	return declaration.Initializer()
}

// comparesPropertyWithLiteral says whether a comparison sets a property read off the binding against a literal,
// either way round.
func (narrowing *narrowCatchNarrowing) comparesPropertyWithLiteral(binary *ast.BinaryExpression) bool {
	return narrowing.isPropertyOfBinding(binary.Left) && isNarrowingLiteral(binary.Right) ||
		narrowing.isPropertyOfBinding(binary.Right) && isNarrowingLiteral(binary.Left)
}

// comparesParseWithUndefined says whether a comparison sets a parse of the binding against `undefined`, either way
// round: `failure === undefined`, where `const failure = failureOf(error)`. A parse answers undefined for an error it
// doesn't recognize, so where its answer is defined the binding is one it handles.
func (narrowing *narrowCatchNarrowing) comparesParseWithUndefined(binary *ast.BinaryExpression) bool {
	return narrowing.isParseOfBinding(binary.Left) && narrowing.isUndefined(binary.Right) ||
		narrowing.isParseOfBinding(binary.Right) && narrowing.isUndefined(binary.Left)
}

// isParseOfBinding says whether an expression names a local the block declares, bound to a call the binding is
// passed to, and never written after its declaration: a `const`, or a `let` the block assigns nowhere. A local
// written again may hold something other than the parse's answer by the time the test reads it.
func (narrowing *narrowCatchNarrowing) isParseOfBinding(expression *ast.Node) bool {
	identifier := skipCasts(expression)
	if identifier.Kind != ast.KindIdentifier {
		return false
	}
	symbol := narrowing.judgment.ruleContext.TypeChecker.GetSymbolAtLocation(identifier)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return false
	}
	declaration := symbol.ValueDeclaration()
	if declaration.Kind != ast.KindVariableDeclaration || declaration.Name().Kind != ast.KindIdentifier ||
		declaration.Pos() < narrowing.block.Pos() || declaration.End() > narrowing.block.End() ||
		declaration.Initializer() == nil {
		return false
	}
	call := skipCasts(declaration.Initializer())
	if call.Kind != ast.KindCallExpression || !narrowing.passesBinding(call) {
		return false
	}
	return ast.IsVarConst(declaration) || !narrowing.writtenInBlock(symbol)
}

// passesBinding says whether a call is passed the binding itself as one of its arguments.
func (narrowing *narrowCatchNarrowing) passesBinding(call *ast.Node) bool {
	arguments := call.AsCallExpression().Arguments
	if arguments == nil {
		return false
	}
	for _, argument := range arguments.Nodes {
		if narrowing.judgment.isBinding(argument, narrowing.bindingSymbol) {
			return true
		}
	}
	return false
}

// writtenInBlock says whether the block writes a local anywhere: an assignment of any kind to it, a destructuring one
// among them, an increment, or a loop binding it.
func (narrowing *narrowCatchNarrowing) writtenInBlock(symbol *ast.Symbol) bool {
	typeChecker := narrowing.judgment.ruleContext.TypeChecker
	written := false
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if written {
			return true
		}
		if node.Kind == ast.KindIdentifier && ast.IsAssignmentTarget(node) {
			// A shorthand property's name is the property's to the checker; the local it writes, in `({ failure } =
			// other)`, is its value's symbol.
			named := typeChecker.GetSymbolAtLocation(node)
			if parent := node.Parent; parent != nil && parent.Kind == ast.KindShorthandPropertyAssignment {
				named = typeChecker.GetShorthandAssignmentValueSymbol(parent)
			}
			if named == symbol {
				written = true
				return true
			}
		}
		node.ForEachChild(visit)
		return written
	}
	narrowing.block.ForEachChild(visit)
	return written
}

// everyErrorHas says whether the global Error has the member a literal key names, so an `in` check for it holds for
// every error.
func (narrowing *narrowCatchNarrowing) everyErrorHas(key *ast.Node) bool {
	errorType := narrowing.globalErrorType()
	return errorType != nil &&
		narrowing.judgment.ruleContext.TypeChecker.GetPropertyOfType(errorType, ast.SkipParentheses(key).Text()) != nil
}

// isUndefined says whether an expression is the global `undefined`, by the checker's reading of its type.
func (narrowing *narrowCatchNarrowing) isUndefined(expression *ast.Node) bool {
	identifier := ast.SkipParentheses(expression)
	if identifier.Kind != ast.KindIdentifier || identifier.Text() != "undefined" {
		return false
	}
	identifierType := narrowing.judgment.ruleContext.TypeChecker.GetTypeAtLocation(identifier)
	return identifierType != nil && identifierType.Flags()&checker.TypeFlagsUndefined != 0
}

// isPropertyOfBinding says whether an expression reads a property off the binding, through any chain of property
// reads, optional or not, element reads by a literal key, and casts: `error.code`, `error?.response.status`,
// `error['code']`, `(error as NodeJS.ErrnoException).code`.
func (narrowing *narrowCatchNarrowing) isPropertyOfBinding(expression *ast.Node) bool {
	if expression == nil {
		return false
	}
	current := skipCasts(expression)
	read := false
	for {
		switch current.Kind {
		case ast.KindPropertyAccessExpression:
			current = skipCasts(current.AsPropertyAccessExpression().Expression)
			read = true
			continue
		case ast.KindElementAccessExpression:
			element := current.AsElementAccessExpression()
			if !isNarrowingLiteral(element.ArgumentExpression) {
				return false
			}
			current = skipCasts(element.Expression)
			read = true
			continue
		}
		return read && narrowing.judgment.isBinding(current, narrowing.bindingSymbol)
	}
}

// isTestOfBinding says whether a call tests the binding: the signature the checker resolves for it answers a type
// predicate on the parameter the binding is passed to, `isNotFound(value: unknown): value is NotFoundError`, or
// answers a boolean and is passed the binding, `isSqliteBusyError(error: unknown): boolean`. The house is retiring
// type predicates (adamic/no-type-predicate), so a boolean test is how most catches name what they handle. An
// assertion signature, `asserts value is T`, is no test, and neither is a predicate to a type every Error is, such
// as `value is Record<string, unknown>`. A boolean test's answer can't be read, so one that holds for every error,
// `isObjectRecord(error): boolean`, still narrows: a known limit, which only its name gives away. A type predicate on
// a property of the binding, `Array.isArray(error.errors)`, tests it too; a boolean call on one,
// `Boolean(error.message)`, doesn't, so the known limit stays where it was.
func (narrowing *narrowCatchNarrowing) isTestOfBinding(call *ast.Node) bool {
	arguments := call.AsCallExpression().Arguments
	if arguments == nil || len(arguments.Nodes) == 0 {
		return false
	}
	typeChecker := narrowing.judgment.ruleContext.TypeChecker
	signature := typeChecker.GetResolvedSignature(call)
	if signature == nil {
		return false
	}
	if predicate := typeChecker.GetTypePredicateOfSignature(signature); predicate != nil {
		if predicate.Kind() != checker.TypePredicateKindIdentifier {
			return false
		}
		index := int(predicate.ParameterIndex())
		if index < 0 || index >= len(arguments.Nodes) {
			return false
		}
		// A predicate on a property of the binding, `Array.isArray(error.errors)`, holds only for the errors whose
		// property is of its type.
		if narrowing.isPropertyOfBinding(arguments.Nodes[index]) {
			// One the property's own type already meets, `isText(error.message)`, holds for every error.
			propertyType := typeChecker.GetTypeAtLocation(arguments.Nodes[index])
			return propertyType != nil && !typeChecker.IsTypeAssignableTo(propertyType, predicate.Type())
		}
		return narrowing.judgment.isBinding(arguments.Nodes[index], narrowing.bindingSymbol) &&
			!narrowing.takesEveryError(predicate.Type())
	}
	if typeChecker.GetReturnTypeOfSignature(signature).Flags()&checker.TypeFlagsBooleanLike == 0 {
		return false
	}
	for _, argument := range arguments.Nodes {
		if narrowing.judgment.isBinding(argument, narrowing.bindingSymbol) {
			return true
		}
	}
	return false
}

// isNarrowingLiteral says whether an expression is a literal a property can be told apart by: a string, a number, a
// bigint, or a template with no substitutions.
func isNarrowingLiteral(expression *ast.Node) bool {
	if expression == nil {
		return false
	}
	switch ast.SkipParentheses(expression).Kind {
	case ast.KindStringLiteral, ast.KindNumericLiteral, ast.KindBigIntLiteral, ast.KindNoSubstitutionTemplateLiteral:
		return true
	}
	return false
}

// instancesTakeEveryError says whether an `instanceof` test's right side constructs a type every Error is, so the
// test holds for every error and narrows nothing: `Error` itself, `Object`, or a value typed `any`. The instances
// are read as the checker narrows by them: the type of its `prototype`, else what its construct signatures return.
// The prototype comes first because a lib constructor inherits Error's signatures, so `TypeError` also constructs
// an Error by signature while its prototype is a TypeError. A right side the checker can't read narrows, since
// nothing says it doesn't.
func (narrowing *narrowCatchNarrowing) instancesTakeEveryError(constructor *ast.Node) bool {
	typeChecker := narrowing.judgment.ruleContext.TypeChecker
	constructorType := typeChecker.GetTypeAtLocation(constructor)
	if constructorType == nil {
		return false
	}
	if constructorType.Flags()&checker.TypeFlagsAny != 0 {
		return true
	}
	if prototype := typeChecker.GetPropertyOfType(constructorType, "prototype"); prototype != nil {
		if prototypeType := typeChecker.GetTypeOfSymbol(prototype); prototypeType.Flags()&checker.TypeFlagsAny == 0 {
			return narrowing.takesEveryError(prototypeType)
		}
	}
	for _, signature := range typeChecker.GetSignaturesOfType(constructorType, checker.SignatureKindConstruct) {
		if narrowing.takesEveryError(typeChecker.GetReturnTypeOfSignature(signature)) {
			return true
		}
	}
	return false
}

// takesEveryError says whether every Error is of a type, read through the checker and never by a name: `any` or
// `unknown`; a union with such a member; a type the global Error is assignable to, `Error` or `Object`; or an object
// type with no required member Error lacks, `Record<string, unknown>` or `{ message: string }`. A class or interface
// derived from Error, `TypeError` or `class NotFoundError extends Error {}`, is told apart at run time by
// `instanceof` even when it adds no member, so it takes only its own errors.
func (narrowing *narrowCatchNarrowing) takesEveryError(candidate *checker.Type) bool {
	errorType := narrowing.globalErrorType()
	if candidate == nil || errorType == nil {
		return false
	}
	typeChecker := narrowing.judgment.ruleContext.TypeChecker
	switch {
	case candidate.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0:
		return true
	case candidate.Flags()&checker.TypeFlagsUnion != 0:
		for _, member := range candidate.Types() {
			if narrowing.takesEveryError(member) {
				return true
			}
		}
		return false
	case narrowing.derivesFromError(candidate, errorType.Symbol(), 0):
		return false
	case typeChecker.IsTypeAssignableTo(errorType, candidate):
		return true
	case candidate.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0:
		return false
	}
	for _, property := range typeChecker.GetPropertiesOfType(candidate) {
		isRequired := property.Flags()&ast.SymbolFlagsOptional == 0
		if isRequired && typeChecker.GetPropertyOfType(errorType, property.Name()) == nil {
			return false
		}
	}
	return true
}

// derivesFromError says whether a class or interface has the global Error among its bases, through any number of
// them, without being Error itself.
func (narrowing *narrowCatchNarrowing) derivesFromError(
	candidate *checker.Type,
	errorSymbol *ast.Symbol,
	depth int,
) bool {
	if candidate == nil || errorSymbol == nil || depth > narrowCatchBaseDepth {
		return false
	}
	declared := candidate
	if candidate.ObjectFlags()&checker.ObjectFlagsReference != 0 && candidate.Target() != nil {
		declared = candidate.Target()
	}
	if declared.Symbol() == errorSymbol {
		return false
	}
	for _, base := range narrowing.judgment.ruleContext.TypeChecker.GetBaseTypes(declared) {
		baseDeclared := base
		if base.ObjectFlags()&checker.ObjectFlagsReference != 0 && base.Target() != nil {
			baseDeclared = base.Target()
		}
		if baseDeclared.Symbol() == errorSymbol || narrowing.derivesFromError(base, errorSymbol, depth+1) {
			return true
		}
	}
	return false
}

// globalErrorType is the `Error` the block's names resolve to, the lib's interface in every program the rule
// judges, or nil in one without it.
func (narrowing *narrowCatchNarrowing) globalErrorType() *checker.Type {
	if narrowing.errorRead {
		return narrowing.errorType
	}
	narrowing.errorRead = true
	typeChecker := narrowing.judgment.ruleContext.TypeChecker
	symbol := typeChecker.ResolveName("Error", narrowing.block, ast.SymbolFlagsType, false)
	if symbol != nil {
		narrowing.errorType = typeChecker.GetDeclaredTypeOfSymbol(symbol)
	}
	return narrowing.errorType
}
