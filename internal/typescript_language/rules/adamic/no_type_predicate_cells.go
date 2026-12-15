package adamic

import (
	"errors"
	"fmt"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * The cell verifier, the second prover of a written predicate's body, ported from Adamic's stage 0
 * (go/compiler/lower's predicate_verifier.go, and provePredicate, its fixed point and proveConditionAssertion in
 * lowering_predicates_proof.go, at adamic 90001153) as near to verbatim as cohere allows. Stage 0 admits a body
 * either prover proves, and so does the rule (predicateRefusal).
 *
 * It splits every value the parameter can hold into cells and walks the body once per cell, evaluating each test
 * to true, false or either. For a claimed type the cells are the eight results of `typeof`, and the claim must be
 * made of string, number, boolean and undefined, no literals, so each cell lies wholly inside the claim or wholly
 * outside it: a return in a cell inside may only be true, one outside only false, and an assertion may return
 * normally only inside. For `asserts value` with no type the cells are truthy and falsy, and a normal return is
 * allowed only in the truthy one, which proves the condition over a parameter of any type, where the flow proof
 * takes a boolean alone. Its facts are the parameter's typeof and truthiness and the truths of locals it bound,
 * which only a write in the body could change, and its grammar holds no write and no function, so an effect
 * between the test and the return can't stale them.
 *
 * A call is allowed only to a helper whose own body this verifier proved, passed the parameter as its predicate
 * parameter: the helper's summary, the truths it returns in each cell, stands in for the call. Summaries start
 * empty and this file's predicates are verified pass after pass until a pass proves nothing new, so a cycle, a
 * recursive helper or one proven only by its annotation never gets one.
 *
 * A call to `Array.isArray` or `ArrayBuffer.isView` on the parameter is allowed too, as the flow proof allows it
 * (predicateBuiltinPredicateCall, Adamic.md#narrowing.builtin-predicates), and takes more than stage 0 does today.
 * Each answers true only for an object, so it is false in every typeof cell but `object` and in the falsy cell, and
 * either in those two.
 *
 * Every place it differs from stage 0 accepts less:
 *
 *   - No kind mode. Stage 0 also partitions by the tags the program's predicates name, which asks whole-program
 *     questions about every place a kind is built. A discriminant proves through the flow proof alone.
 *   - The fixed point is this file's, not the program's. A helper is this file's own function declaration, named
 *     bare, merging with nothing, in a module (predicateSameFileFunction), so an imported helper is opaque, no
 *     other file's body is read, and the rule keeps TypeReachShapes.
 *   - A call that never returns is the flow proof's (predicateNeverCall): bare and same-file, with no namespace
 *     member and no prelude `panic`.
 *   - A body naming `arguments` or `eval` refuses, as in the flow proof.
 *   - A `this` predicate in the file is no helper, where stage 0 would read its parameter's name.
 *   - An assertion is no helper whose value a test reads, since it returns undefined; stage 0 never meets one,
 *     since tsc refuses testing a void.
 */

// predicateTruth is the set of values an expression can take in one cell: true, false, or either.
type predicateTruth uint8

const (
	predicateTrue   predicateTruth = 1
	predicateFalse  predicateTruth = 2
	predicateEither predicateTruth = 3
)

// predicateTypeofCells are the cells of a claimed type, the eight results of `typeof`.
var predicateTypeofCells = []string{
	"string", "number", "boolean", "undefined", "object", "function", "symbol", "bigint",
}

// predicateTruthinessCells are the cells of `asserts condition`.
var predicateTruthinessCells = []string{"truthy", "falsy"}

// predicateCellPath is one path through a body in one cell: the cell's index, and the truth of each local the
// path has bound.
type predicateCellPath struct {
	cell   int
	locals map[*ast.Symbol]predicateTruth
}

// noTypePredicateCells is the cell verifier, which walks bodies cell by cell. summaries is each helper's proven
// truths, by cell, keyed by its declaration, and is nil for a condition assertion, whose cells no helper's summary
// is made over. trustsBuiltin answers whether a call is to a built-in predicate Adamic trusts.
type noTypePredicateCells struct {
	ruleContext   rule.Context
	trustsBuiltin predicateBuiltinTrust
	truthiness    bool
	cells         []string
	summaries     map[*ast.Node][]predicateTruth
}

// predicateCellProofs is the typeof cells' fixed point over this file's predicates: each declaration's summary,
// or the refusal its verify gave in the last pass, the one that proved nothing new, and how many passes it took.
type predicateCellProofs struct {
	summaries map[*ast.Node][]predicateTruth
	failures  map[*ast.Node]error
	passes    int
}

// predicateCellFixedPoint verifies every predicate with a body in this file, pass after pass in the file's order,
// until a pass proves nothing new. Only a body verified with the summaries already proven gets one, and a summary
// is never dropped, so each pass but the last proves at least one more and the passes are at most the predicates
// and one.
func predicateCellFixedPoint(ruleContext rule.Context, trustsBuiltin predicateBuiltinTrust) *predicateCellProofs {
	var declarations []*ast.Node
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if ast.IsFunctionLike(node) &&
			node.Type() != nil &&
			node.Type().Kind == ast.KindTypePredicate &&
			node.Body() != nil {
			declarations = append(declarations, node)
		}
		node.ForEachChild(visit)
		return false
	}
	ruleContext.SourceFile.AsNode().ForEachChild(visit)
	verifier := &noTypePredicateCells{
		ruleContext:   ruleContext,
		trustsBuiltin: trustsBuiltin,
		cells:         predicateTypeofCells,
		summaries:     map[*ast.Node][]predicateTruth{},
	}
	proofs := &predicateCellProofs{summaries: verifier.summaries, failures: map[*ast.Node]error{}}
	for {
		proofs.passes++
		changed := false
		for _, declaration := range declarations {
			if _, proven := verifier.summaries[declaration]; proven {
				continue
			}
			summary, verifyError := verifier.verify(declaration)
			if verifyError == nil {
				verifier.summaries[declaration] = summary
				delete(proofs.failures, declaration)
				changed = true
			} else {
				proofs.failures[declaration] = verifyError
			}
		}
		if !changed {
			return proofs
		}
	}
}

// predicateCellRefusal is why the cell verifier doesn't prove a predicate predicateHasBodyToProve takes, or nil
// when it does. proofs is this file's fixed point, run the first time a claimed type asks for it.
func predicateCellRefusal(
	ruleContext rule.Context,
	trustsBuiltin predicateBuiltinTrust,
	node *ast.Node,
	proofs func() *predicateCellProofs,
) error {
	annotation := node.AsTypePredicateNode()
	if annotation.Type == nil {
		if annotation.AssertsModifier != nil {
			return predicateConditionAssertionRefusal(ruleContext, trustsBuiltin, node)
		}
		return errors.New("an assertion without a target type is not proved")
	}
	if !predicatePrimitiveTarget(ruleContext.TypeChecker.GetTypeAtLocation(annotation.Type)) {
		return errors.New("the target has an unsupported runtime contract")
	}
	point := proofs()
	if _, proven := point.summaries[node.Parent]; proven {
		return nil
	}
	if failure, failed := point.failures[node.Parent]; failed {
		return failure
	}
	return errors.New("unconverged helper proof")
}

// predicateConditionAssertionRefusal proves `asserts condition` by truthiness: every possible input is truthy or
// falsy, and a normal return must be reachable in the truthy cell alone. Neither the parameter's type nor the
// annotation is trusted.
func predicateConditionAssertionRefusal(
	ruleContext rule.Context,
	trustsBuiltin predicateBuiltinTrust,
	node *ast.Node,
) error {
	declaration := node.Parent
	verifier := &noTypePredicateCells{
		ruleContext:   ruleContext,
		trustsBuiltin: trustsBuiltin,
		truthiness:    true,
		cells:         predicateTruthinessCells,
	}
	parameter := verifier.parameter(declaration)
	if parameter == nil || len(declaration.TypeParameters()) != 0 {
		return errors.New("a non-parameter assertion has no truthiness proof")
	}
	if predicateCellParametersChange(declaration) {
		return errors.New("parameter initialization may change the asserted input")
	}
	if declaration.Body().Kind != ast.KindBlock {
		return errors.New("an assertion needs a proved normal return path")
	}
	if name := predicateDynamicScopeName(declaration.Body()); name != "" {
		return fmt.Errorf("the body names `%s`, which can rewrite a parameter the body tests", name)
	}
	for cell := range verifier.cells {
		check := func(returned *ast.Node, _ predicateTruth) error {
			if verifier.cells[cell] != "truthy" {
				return errors.New("normal return does not establish the asserted condition's truthiness")
			}
			return nil
		}
		paths, statementsError := verifier.statements(
			declaration.Body().AsBlock().Statements.Nodes,
			parameter,
			[]predicateCellPath{{cell: cell, locals: map[*ast.Symbol]predicateTruth{}}},
			check,
		)
		if statementsError != nil {
			return statementsError
		}
		if len(paths) != 0 {
			if checkError := check(declaration.Body(), predicateTrue); checkError != nil {
				return checkError
			}
		}
	}
	return nil
}

// predicateCellParametersChange reports whether any parameter has a default, a rest or a pattern, any of which
// runs code before the body tests anything.
func predicateCellParametersChange(declaration *ast.Node) bool {
	for _, parameter := range declaration.Parameters() {
		declared := parameter.AsParameterDeclaration()
		if declared.Initializer != nil || declared.DotDotDotToken != nil || !ast.IsIdentifier(parameter.Name()) {
			return true
		}
	}
	return false
}

// parameter is the symbol of the plain parameter a declaration's predicate names, or nil, as for a `this`
// predicate.
func (verifier *noTypePredicateCells) parameter(declaration *ast.Node) *ast.Symbol {
	predicate := declaration.Type().AsTypePredicateNode()
	if predicate.ParameterName.Kind != ast.KindIdentifier {
		return nil
	}
	for _, parameter := range declaration.Parameters() {
		if ast.IsIdentifier(parameter.Name()) && parameter.Name().Text() == predicate.ParameterName.Text() {
			return verifier.ruleContext.TypeChecker.GetSymbolAtLocation(parameter.Name())
		}
	}
	return nil
}

// wanted reports whether a claimed type holds every value of a typeof cell, and false with ok false when the
// claim isn't made of whole typeof cells.
func (verifier *noTypePredicateCells) wanted(subjectType *checker.Type, cell string) (bool, bool) {
	if subjectType.Flags()&checker.TypeFlagsUnion != 0 {
		answer := false
		for _, memberType := range subjectType.Types() {
			yes, ok := verifier.wanted(memberType, cell)
			if !ok {
				return false, false
			}
			answer = answer || yes
		}
		return answer, true
	}
	if !predicatePrimitiveTarget(subjectType) {
		return false, false
	}
	kinds := map[string]checker.TypeFlags{
		"string":    checker.TypeFlagsString,
		"number":    checker.TypeFlagsNumber,
		"boolean":   checker.TypeFlagsBoolean,
		"undefined": checker.TypeFlagsUndefined,
	}
	return subjectType.Flags()&kinds[cell] != 0, true
}

// verify proves one declaration's claimed type over the typeof cells, and returns its summary: the truths its
// returns take in each cell.
func (verifier *noTypePredicateCells) verify(declaration *ast.Node) ([]predicateTruth, error) {
	parameter := verifier.parameter(declaration)
	if parameter == nil || len(declaration.TypeParameters()) != 0 {
		return nil, errors.New("a generic or non-parameter target has no body proof")
	}
	if predicateCellParametersChange(declaration) {
		return nil, errors.New("parameter initialization may mutate the tested input before this return path")
	}
	predicate := declaration.Type().AsTypePredicateNode()
	if predicate.Type == nil {
		return nil, errors.New("an assertion without a target type is not proved")
	}
	if name := predicateDynamicScopeName(declaration.Body()); name != "" {
		return nil, fmt.Errorf("the body names `%s`, which can rewrite a parameter the body tests", name)
	}
	target := verifier.ruleContext.TypeChecker.GetTypeAtLocation(predicate.Type)
	summary := make([]predicateTruth, len(verifier.cells))
	for index, cell := range verifier.cells {
		wanted, ok := verifier.wanted(target, cell)
		if !ok {
			return nil, errors.New("the target has an unsupported runtime contract")
		}
		path := predicateCellPath{cell: index, locals: map[*ast.Symbol]predicateTruth{}}
		check := func(node *ast.Node, result predicateTruth) error {
			if predicate.AssertsModifier != nil {
				if !wanted {
					return errors.New("normal return does not establish the asserted target")
				}
			} else {
				// A bare return gives undefined, which a caller reads as false, so it is no boolean, as the flow
				// proof says. The walk records it as a normal return, which an assertion's is.
				if node.Kind == ast.KindReturnStatement && node.AsReturnStatement().Expression == nil {
					return errors.New("return has no boolean check")
				}
				if result&predicateTrue != 0 && !wanted {
					return errors.New("true return does not establish the target")
				}
				if result&predicateFalse != 0 && wanted {
					return errors.New("false return does not exclude the target")
				}
			}
			summary[index] |= result
			return nil
		}
		body := declaration.Body()
		if body.Kind != ast.KindBlock {
			result, expressionError := verifier.expression(body, parameter, path)
			if expressionError != nil {
				return nil, expressionError
			}
			if checkError := check(body, result); checkError != nil {
				return nil, checkError
			}
			continue
		}
		paths, statementsError := verifier.statements(
			body.AsBlock().Statements.Nodes,
			parameter,
			[]predicateCellPath{path},
			check,
		)
		if statementsError != nil {
			return nil, statementsError
		}
		if len(paths) > 0 {
			if predicate.AssertsModifier == nil {
				return nil, errors.New("normal return has no boolean result")
			}
			if checkError := check(body, predicateTrue); checkError != nil {
				return nil, checkError
			}
		}
	}
	return summary, nil
}

// expression is the truths an expression takes in path's cell. Anything outside its grammar refuses: a write, a
// function, a property read, and a call to anything but a proven helper or a trusted built-in predicate.
func (verifier *noTypePredicateCells) expression(
	node *ast.Node,
	parameter *ast.Symbol,
	path predicateCellPath,
) (predicateTruth, error) {
	bare := ast.SkipParentheses(node)
	switch bare.Kind {
	case ast.KindTrueKeyword:
		return predicateTrue, nil
	case ast.KindFalseKeyword:
		return predicateFalse, nil
	case ast.KindIdentifier:
		if verifier.truthiness && verifier.sameParameter(bare, parameter) {
			if verifier.cells[path.cell] == "truthy" {
				return predicateTrue, nil
			}
			return predicateFalse, nil
		}
		if value, bound := path.locals[verifier.ruleContext.TypeChecker.GetSymbolAtLocation(bare)]; bound {
			return value, nil
		}
		return predicateEither, nil
	case ast.KindPrefixUnaryExpression:
		expression := bare.AsPrefixUnaryExpression()
		if expression.Operator == ast.KindExclamationToken {
			truth, expressionError := verifier.expression(expression.Operand, parameter, path)
			return predicateNot(truth), expressionError
		}
	case ast.KindBinaryExpression:
		expression := bare.AsBinaryExpression()
		if ast.IsAssignmentOperator(expression.OperatorToken.Kind) {
			return 0, errors.New("mutation invalidates the facts before this return path")
		}
		if expression.OperatorToken.Kind == ast.KindAmpersandAmpersandToken ||
			expression.OperatorToken.Kind == ast.KindBarBarToken {
			left, expressionError := verifier.expression(expression.Left, parameter, path)
			if expressionError != nil {
				return 0, expressionError
			}
			right, expressionError := verifier.expression(expression.Right, parameter, path)
			if expressionError != nil {
				return 0, expressionError
			}
			return predicateCombine(left, right, expression.OperatorToken.Kind == ast.KindAmpersandAmpersandToken), nil
		}
		if expression.OperatorToken.Kind == ast.KindEqualsEqualsEqualsToken ||
			expression.OperatorToken.Kind == ast.KindExclamationEqualsEqualsToken {
			for _, pair := range [][2]*ast.Node{
				{expression.Left, expression.Right},
				{expression.Right, expression.Left},
			} {
				test := ast.SkipParentheses(pair[0])
				constant := pair[1]
				if test.Kind != ast.KindTypeOfExpression ||
					!verifier.sameParameter(test.AsTypeOfExpression().Expression, parameter) ||
					constant.Kind != ast.KindStringLiteral {
					continue
				}
				yes := verifier.cells[path.cell] == constant.Text()
				if expression.OperatorToken.Kind == ast.KindExclamationEqualsEqualsToken {
					yes = !yes
				}
				if yes {
					return predicateTrue, nil
				}
				return predicateFalse, nil
			}
		}
		// Pure comparisons outside the known partition provide no narrowing fact.
		if expression.OperatorToken.Kind == ast.KindGreaterThanToken ||
			expression.OperatorToken.Kind == ast.KindLessThanToken {
			if verifier.pure(expression.Left) && verifier.pure(expression.Right) {
				return predicateEither, nil
			}
		}
	case ast.KindCallExpression:
		call := bare.AsCallExpression()
		if len(call.Arguments.Nodes) == 1 &&
			verifier.sameParameter(call.Arguments.Nodes[0], parameter) &&
			verifier.trustsBuiltin.predicateCall != nil &&
			verifier.trustsBuiltin.predicateCall(bare) {
			// A built-in predicate answers true only for an object, which is truthy.
			if cell := verifier.cells[path.cell]; cell == "object" || cell == "truthy" {
				return predicateEither, nil
			}
			return predicateFalse, nil
		}
		if len(call.Arguments.Nodes) != 1 ||
			!verifier.sameParameter(call.Arguments.Nodes[0], parameter) ||
			!ast.IsIdentifier(call.Expression) {
			break
		}
		if helper := predicateSameFileFunction(verifier.ruleContext, call.Expression); helper != nil {
			if values, proven := verifier.summaries[helper]; proven {
				// This summary partitions the helper's predicate parameter, not an arbitrary argument with the
				// same caller symbol.
				claim := verifier.ruleContext.TypeChecker.GetTypePredicateOfSignature(
					verifier.ruleContext.TypeChecker.GetSignatureFromDeclaration(helper),
				)
				if claim == nil || claim.ParameterIndex() != 0 {
					return 0, errors.New("helper argument 0 does not occupy its predicate parameter; pass the " +
						"tested value at the helper's predicate parameter index")
				}
				// An assertion's summary says where it returns, not what: it returns undefined, so its value tests
				// falsy where the summary says true. tsc refuses testing a void, and stage 0 judges only programs
				// that compile, while the rule also reads ones that don't.
				if claim.Kind() != checker.TypePredicateKindIdentifier {
					return 0, errors.New("an assertion helper returns no boolean on this return path")
				}
				return values[path.cell], nil
			}
		}
		return 0, errors.New("unconverged or opaque helper on this return path")
	}
	return 0, errors.New("opaque test or possible mutation on this return path")
}

// sameParameter reports whether node, past parentheses, names the predicate's parameter.
func (verifier *noTypePredicateCells) sameParameter(node *ast.Node, parameter *ast.Symbol) bool {
	bare := ast.SkipParentheses(node)
	return ast.IsIdentifier(bare) && verifier.ruleContext.TypeChecker.GetSymbolAtLocation(bare) == parameter
}

// pure reports whether an operand of a comparison is a name or a literal.
func (verifier *noTypePredicateCells) pure(node *ast.Node) bool {
	bare := ast.SkipParentheses(node)
	return bare.Kind == ast.KindIdentifier || bare.Kind == ast.KindNumericLiteral || bare.Kind == ast.KindStringLiteral
}

// statements walks a statement list along every path in paths and returns the paths that reach its end. Each
// return is handed to check with its truths, a branch is followed in each direction its condition can take, and
// a branch that never returns (predicateNeverStatement) ends its paths. A statement outside the grammar refuses.
func (verifier *noTypePredicateCells) statements(
	nodes []*ast.Node,
	parameter *ast.Symbol,
	paths []predicateCellPath,
	check func(*ast.Node, predicateTruth) error,
) ([]predicateCellPath, error) {
	reached := paths
	for _, statement := range nodes {
		var next []predicateCellPath
		for _, path := range reached {
			switch statement.Kind {
			case ast.KindBlock:
				result, statementsError := verifier.statements(
					statement.AsBlock().Statements.Nodes,
					parameter,
					[]predicateCellPath{path},
					check,
				)
				if statementsError != nil {
					return nil, statementsError
				}
				next = append(next, result...)
			case ast.KindReturnStatement:
				result := predicateTrue
				if expression := statement.AsReturnStatement().Expression; expression != nil {
					value, expressionError := verifier.expression(expression, parameter, path)
					if expressionError != nil {
						return nil, expressionError
					}
					result = value
				}
				if checkError := check(statement, result); checkError != nil {
					return nil, checkError
				}
			case ast.KindIfStatement:
				branch := statement.AsIfStatement()
				condition, expressionError := verifier.expression(branch.Expression, parameter, path)
				if expressionError != nil {
					return nil, expressionError
				}
				for _, side := range []struct {
					truth predicateTruth
					body  *ast.Node
				}{{predicateTrue, branch.ThenStatement}, {predicateFalse, branch.ElseStatement}} {
					if condition&side.truth == 0 {
						continue
					}
					branchPath := copyPredicateCellPath(path)
					if side.body != nil &&
						predicateNeverStatement(verifier.ruleContext, side.body, map[*ast.Node]bool{}) {
						continue
					}
					if side.body == nil {
						next = append(next, branchPath)
						continue
					}
					result, statementsError := verifier.statements(
						[]*ast.Node{side.body},
						parameter,
						[]predicateCellPath{branchPath},
						check,
					)
					if statementsError != nil {
						return nil, statementsError
					}
					next = append(next, result...)
				}
			case ast.KindVariableStatement:
				for _, declaration := range statement.AsVariableStatement().
					DeclarationList.AsVariableDeclarationList().Declarations.Nodes {
					variable := declaration.AsVariableDeclaration()
					if !ast.IsIdentifier(declaration.Name()) || variable.Initializer == nil {
						return nil, errors.New("an unproven alias on this return path")
					}
					value, expressionError := verifier.expression(variable.Initializer, parameter, path)
					if expressionError != nil {
						return nil, expressionError
					}
					path.locals[verifier.ruleContext.TypeChecker.GetSymbolAtLocation(declaration.Name())] = value
				}
				next = append(next, path)
			case ast.KindExpressionStatement:
				expression := statement.AsExpressionStatement().Expression
				if predicateNeverCall(verifier.ruleContext, expression, map[*ast.Node]bool{}) {
					continue
				}
				if verifier.truthiness && expression.Kind == ast.KindCallExpression {
					return nil, errors.New("a failure helper can return normally on this normal return path")
				}
				_, expressionError := verifier.expression(expression, parameter, path)
				if expressionError != nil {
					return nil, expressionError
				}
				next = append(next, path)
			default:
				return nil, errors.New("unsupported control flow or mutation on this return path")
			}
		}
		reached = next
	}
	return reached, nil
}

// predicatePrimitiveTarget reports whether a claimed type is made of string, number, boolean and undefined, with
// no literal among them, so that each typeof cell lies wholly inside it or wholly outside.
func predicatePrimitiveTarget(subjectType *checker.Type) bool {
	if subjectType.Flags()&checker.TypeFlagsUnion != 0 {
		for _, memberType := range subjectType.Types() {
			if !predicatePrimitiveTarget(memberType) {
				return false
			}
		}
		return true
	}
	// Literal refinements need value partitions, not just typeof partitions.
	return subjectType.Flags()&(checker.TypeFlagsString|checker.TypeFlagsNumber|checker.TypeFlagsBoolean|
		checker.TypeFlagsUndefined) != 0 &&
		subjectType.Flags()&(checker.TypeFlagsLiteral|checker.TypeFlagsAny|checker.TypeFlagsUnknown|
			checker.TypeFlagsTypeParameter) == 0
}

// predicateNot is the truths of `!` over an operand's.
func predicateNot(truth predicateTruth) predicateTruth {
	return (truth&predicateTrue)<<1 | (truth&predicateFalse)>>1
}

// predicateCombine is the truths of `&&`, when and is true, or of `||`, over its operands'.
func predicateCombine(left, right predicateTruth, and bool) predicateTruth {
	var result predicateTruth
	for _, x := range []predicateTruth{predicateTrue, predicateFalse} {
		for _, y := range []predicateTruth{predicateTrue, predicateFalse} {
			if left&x == 0 || right&y == 0 {
				continue
			}
			yes := x == predicateTrue || y == predicateTrue
			if and {
				yes = x == predicateTrue && y == predicateTrue
			}
			if yes {
				result |= predicateTrue
			} else {
				result |= predicateFalse
			}
		}
	}
	return result
}

// copyPredicateCellPath is path with its own copy of the locals, for one side of a branch.
func copyPredicateCellPath(path predicateCellPath) predicateCellPath {
	copied := predicateCellPath{cell: path.cell, locals: map[*ast.Symbol]predicateTruth{}}
	for symbol, value := range path.locals {
		copied.locals[symbol] = value
	}
	return copied
}
