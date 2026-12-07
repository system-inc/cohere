package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// narrowCatchConstantDepth is how many constants deep a test is followed to the expression that holds it, `const
// isRaceRefill = isErrorNumberException(error) && error.code === 'ENOTEMPTY'`, enough for a name built from a
// name, and a bound on a chain that never ends.
const narrowCatchConstantDepth = 4

// narrowCatchNarrowing is one catch's guard over its block's graph: it closes the edge each narrowing test of the
// binding takes when the test holds, and remembers whether any did, so a catch that narrows on one kind and lets the
// rest out is told from a blanket fallback.
type narrowCatchNarrowing struct {
	judgment      *narrowCatchJudgment
	block         *ast.Node
	bindingSymbol *ast.Symbol
	seen          bool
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
// or a type predicate on it, `isNotFound(error)`; and a property read off the binding compared with a literal, which
// narrows where it holds for `===` and `==` and where it fails for `!==` and `!=`. `!` swaps the two, an `&&` holds
// narrowed when either side does and fails narrowed when both do, and an `||` the other way round. A constant the
// block declares stands for the expression it holds, so a test named once and read at the branch narrows there.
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
			return narrowing.judgment.isBinding(binary.Left, narrowing.bindingSymbol), false
		case ast.KindEqualsEqualsEqualsToken, ast.KindEqualsEqualsToken:
			return narrowing.comparesPropertyWithLiteral(binary), false
		case ast.KindExclamationEqualsEqualsToken, ast.KindExclamationEqualsToken:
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
// assertion signature, `asserts value is T`, is no test.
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
		return index >= 0 && index < len(arguments.Nodes) &&
			narrowing.judgment.isBinding(arguments.Nodes[index], narrowing.bindingSymbol)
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
