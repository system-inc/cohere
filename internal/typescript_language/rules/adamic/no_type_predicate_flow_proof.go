package adamic

import (
	"errors"
	"fmt"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * The flow proof of a written predicate's body, ported from Adamic's stage 0 (go/compiler/lower's
 * predicate_flow_proof.go and proveFlowPredicate in lowering_predicates.go, at adamic 90001153) as near to
 * verbatim as cohere allows. Both run on the same pinned TypeScript checker, so a path here asks the checker
 * exactly what stage 0's asks it. A predicate tsc infers is held to the same proof against its inferred claim
 * (predicateInferredFlowRefusal), as stage 0's proveInferredPredicate holds it.
 *
 * The walk is syntactic. It keeps a list of paths, each a chain of synthetic flow nodes starting at a fresh
 * `FlowFlagsStart` and holding only the conditions it trusted, and at each return it asks the checker's own
 * getFlowTypeOfReferenceEx what the parameter narrows to along that chain. A true return must narrow to a
 * type assignable to the claim, with no nominal mismatch, and the union of the true returns must be
 * identical to the claim. A false return must leave the claim `never`. An assertion's every normal return
 * must narrow to exactly the claim, and `asserts condition` is taken only on a boolean parameter, whose
 * claim is then `true`. A statement the walk doesn't know refuses.
 *
 * Every place it differs from stage 0 accepts less:
 *
 *   - Any default, rest or binding-pattern parameter refuses, and the write scan reads every parameter as
 *     well as the body, since another parameter's default can rewrite the tested one (W1).
 *   - Effects are found by an allow-list, not stage 0's deny-list. A statement keeps what was proven only
 *     when it is made of identifiers, literals, `typeof`, `!`, `===`, `!==`, `&&`, `||`, `??` and
 *     parentheses. A tagged template, a `+` reaching a user's toString or a relational comparison reaching
 *     valueOf runs code no deny-list names (W2).
 *   - `instanceof` refuses a class whose static side has its own `Symbol.hasInstance`, since that method,
 *     not the prototype chain, answers the test (W3).
 *   - A body naming `arguments` or `eval` refuses, since either can rewrite a parameter (W4).
 *   - A discriminant is trusted only when the field's type in every object member of the parameter's type
 *     is made of string, boolean or non-enum number literals, where stage 0 asks its enum machinery.
 *   - A call that never returns ends a path only when its callee is this file's own function declaration
 *     (predicateNeverCall), read through rule.DeclarationsIn, so an imported body is never read. There is no
 *     prelude, so no `panic`.
 *
 * Nine places take more than stage 0 does today. An object shape is proven field by field when the unchanged
 * parameter is tested an object and every member of the claim is tested by reading it directly, composed by the
 * proof since tsc narrows each member and not the parameter (no_type_predicate_flow_proof_object_shape.go), by
 * Adamic.md#narrowing.object-shape, ruled on #tv4mket, which stage 0 owes as #xwkxcwh (i).
 * `Array.isArray(parameter[N])` on a union of tuples decides which
 * member the parameter is when every member's item at N is decided an array or not, which the proof reads itself
 * since tsc narrows nothing on the parameter (no_type_predicate_flow_proof_array_position.go), by
 * Adamic.md#narrowing.array-position-discriminant, ruled on #fx409cc, which stage 0 owes. A truthiness test of the
 * parameter, `if(c)` or `!c`, is trusted for any claim when every member of the parameter's type is `true`, `false`,
 * `undefined` or `null` (predicateExactTruthiness), where stage 0 trusts it only for an assertion of `true`. Its
 * falsy branch then leaves exactly `false`, `undefined` or `null`, so Nexus's `asserts condition is false` over
 * `if(condition) throw` is proven, as the spelling `condition !== false` that another rule refuses already was, and
 * stage 0 owes it. The other six: `instanceof` against a default library's built-in, such as `Date`,
 * `File` or `Uint8Array`, is trusted as a class is (predicateBuiltinInstance), by
 * Adamic.md#narrowing.builtin-instanceof, and stage 0 owes it as form (f) of #xwkxcwh, lowering a built-in's
 * `instanceof` to its runtime kind. A call to `Array.isArray`, `ArrayBuffer.isView` or `Error.isError` is trusted as a
 * test of its argument's kind (predicateBuiltinPredicateCall), by Adamic.md#narrowing.builtin-predicates, which stage 0
 * owes as form (g). And a claim that differs from what the body proves only by readonly, on arrays, tuples and
 * properties, is proven (sameWithoutReadonly), by Adamic's amendment of Adamic.md#narrowing.proven-predicates on
 * #m9vy9pw: wherever a true return, the union of the true returns or an assertion's return is held to the claim, and
 * the false side starts from the claim with a read-only array read as a mutable one, which holds the same values. And
 * a return of `Object.hasOwn` on a trusted exact const proves the key is one of its declared keys, read by the proof
 * itself since tsc narrows nothing on the call (no_type_predicate_flow_proof_has_own.go), by
 * Adamic.md#narrowing.has-own-key.
 * Two come from #fx409cc, each read by the proof itself: `Error.isError` joined to one branch per optional field a
 * claim adds to Error (no_type_predicate_flow_proof_error_fields.go), and a recursive union's readonly array member
 * proved by `Array.isArray(value) && value.every(<this predicate>)` (no_type_predicate_flow_proof_recursive.go), by
 * Adamic.md#narrowing.recursive-predicate.
 */

// noTypePredicateFlowProof is one predicate's proof: the function it is written on, its parameter, the type the
// parameter arrives as, the claimed type, and the true returns' types collected so far.
type noTypePredicateFlowProof struct {
	ruleContext rule.Context
	function    *ast.Node
	parameter   *ast.Node
	declared    *checker.Type
	target      *checker.Type
	assertion   bool
	trueTypes   []*checker.Type

	// lyingTest is why check refused a test that would otherwise have passed, for the refusal to name.
	lyingTest string

	// inferred is whether the claim is one tsc inferred, which check also proves by Adamic's inferred-predicate
	// forms and by a call to a proven predicate (no_type_predicate_flow_proof_inferred.go). A written claim never
	// is, so units 1 and 2's proof of it is unchanged.
	inferred bool

	// trustsCallee answers, for an inferred claim's call that hands the parameter to a predicate, whether the
	// callee's claim stands (noTypePredicateInferredJudge.trustsCallee), and is nil for a written claim.
	trustsCallee func(call *ast.Node) bool

	// trustsBuiltin answers whether `instanceof` against a symbol that isn't a class is a built-in's Adamic trusts
	// (predicateBuiltinInstance), and whether a call is one of the built-in predicates Adamic trusts
	// (predicateBuiltinPredicateCall), over the program the rule was handed.
	trustsBuiltin predicateBuiltinTrust

	// builtinClaims holds the claim of each built-in predicate a test this proof trusted calls, as its declaration
	// in the default library writes it, `any[]` for `Array.isArray`. builtinReading reads each at `unknown`.
	builtinClaims map[*checker.Type]bool

	// provenFunction answers, for a callee an object shape's member test or `every` names, the program function
	// declaration it is when the gate proves that function's claim (noTypePredicateInferredJudge.provenFunction), and
	// nil otherwise or when no judge was handed in.
	provenFunction func(callee *ast.Node) *ast.Node
}

// predicateBuiltinTrust answers which built-ins the proofs trust, made by newPredicateBuiltinTrust over the rule's
// program: instance, whether `instanceof` against a symbol is trusted as a built-in's (predicateBuiltinInstance),
// predicateCall, whether a call is to a built-in predicate Adamic trusts (predicateBuiltinPredicateCall), hasOwnCall,
// whether a call is the default library's `Object.hasOwn` (predicateLibraryHasOwnCall), arrayEvery, whether a symbol
// is lib's `every` of an array (predicateArrayEvery).
type predicateBuiltinTrust struct {
	instance      func(symbol *ast.Symbol) bool
	predicateCall func(call *ast.Node) bool
	hasOwnCall    func(call *ast.Node) bool
	arrayEvery    func(symbol *ast.Symbol) bool
}

// newPredicateBuiltinTrust is predicateBuiltinInstance, predicateBuiltinPredicateCall, predicateLibraryHasOwnCall and
// predicateArrayEvery asked over program, so the read shows at the rule's call site as ctx.Program handed to it. Over
// no program it trusts nothing.
func newPredicateBuiltinTrust(typeChecker *checker.Checker, program rule.Program) predicateBuiltinTrust {
	return predicateBuiltinTrust{
		arrayEvery: func(symbol *ast.Symbol) bool {
			return program != nil && predicateArrayEvery(program, symbol)
		},
		instance: func(symbol *ast.Symbol) bool {
			return program != nil && predicateBuiltinInstance(typeChecker, program, symbol) != nil
		},
		predicateCall: func(call *ast.Node) bool {
			return program != nil && predicateBuiltinPredicateCall(typeChecker, program, call)
		},
		hasOwnCall: func(call *ast.Node) bool {
			return program != nil && predicateLibraryHasOwnCall(typeChecker, program, call)
		},
	}
}

// predicateFlowPath is one path through the body: the chain of trusted conditions reaching it, and whether
// any condition on it was a check (a path restarted by an effect holds none).
type predicateFlowPath struct {
	flow    *ast.FlowNode
	checked bool

	// positions are the `Array.isArray(parameter[N])` tests the path passed, which the checker narrows the parameter
	// by none of, so narrowed applies each itself (no_type_predicate_flow_proof_array_position.go). A path restarted by
	// an effect holds none, which is what keeps a write to the position from standing behind a test made before it.
	positions []predicateArrayPosition
}

// errorConditionNeedsBoolean is the flow proof's refusal of an `asserts condition` over a parameter that isn't
// boolean, a shape only the cell verifier can prove, so predicateRefusal shows that prover's reason instead.
var errorConditionNeedsBoolean = errors.New("asserts cond needs a boolean parameter")

// predicateHasBodyToProve reports whether a written predicate is the return type of a function with a body,
// naming a parameter: the only written claim the flow proof judges. A `this` predicate, a declared function, an
// overload and a predicate in a type position have no body proving them.
func predicateHasBodyToProve(node *ast.Node) bool {
	function := node.Parent
	return node.AsTypePredicateNode().ParameterName.Kind == ast.KindIdentifier &&
		ast.IsFunctionLike(function) &&
		function.Type() == node &&
		function.Body() != nil
}

// predicateFlowRefusal is why a predicate predicateHasBodyToProve takes is not proven by its body, or nil
// when it is. provenFunction answers which callees an object shape may lean on, and may be nil.
func predicateFlowRefusal(
	ruleContext rule.Context,
	trustsBuiltin predicateBuiltinTrust,
	node *ast.Node,
	provenFunction func(callee *ast.Node) *ast.Node,
) error {
	annotation := node.AsTypePredicateNode()
	function := node.Parent
	var parameter *ast.Node
	for _, candidate := range function.Parameters() {
		if ast.IsIdentifier(candidate.Name()) && candidate.Name().Text() == annotation.ParameterName.Text() {
			parameter = candidate
			break
		}
	}
	proof := &noTypePredicateFlowProof{
		ruleContext:    ruleContext,
		function:       function,
		parameter:      parameter,
		assertion:      annotation.AssertsModifier != nil,
		trustsBuiltin:  trustsBuiltin,
		provenFunction: provenFunction,
	}
	if parameter == nil ||
		parameter.AsParameterDeclaration().Initializer != nil ||
		parameter.AsParameterDeclaration().DotDotDotToken != nil {
		return errors.New("the predicate must name an unchanged plain parameter")
	}
	proof.declared = ruleContext.TypeChecker.GetTypeAtLocation(parameter.Name())
	if annotation.Type != nil {
		proof.target = ruleContext.TypeChecker.GetTypeFromTypeNode(annotation.Type)
	} else {
		// asserts condition is accepted only for a boolean parameter, with a proven true postcondition.
		proof.target = predicateTrueType(ruleContext.TypeChecker)
		if proof.declared.Flags()&checker.TypeFlagsBooleanLike == 0 || proof.target == nil {
			return errorConditionNeedsBoolean
		}
	}
	return proof.proveParameterAndBody()
}

// proveParameterAndBody is the proof once its parameter, the type it arrives as and the claim are known: the
// refusals of a body naming `arguments` or `eval`, of a written parameter and of a parameter with a default, a rest
// or a pattern, then the walk of the body.
func (proof *noTypePredicateFlowProof) proveParameterAndBody() error {
	if name := predicateDynamicScopeName(proof.function.Body()); name != "" {
		return fmt.Errorf("the body names `%s`, which can rewrite a parameter the body tests", name)
	}
	// A rebinding changes the value being tested, not the caller's argument. Include writes in nested
	// closures, even if the checker happens to retain a narrowing across their calls, and in every
	// parameter's default, which runs before the body does.
	parameterSymbol := predicateSymbol(proof.ruleContext.TypeChecker, proof.parameter.Name())
	assigned := false
	var visit ast.Visitor
	visit = func(current *ast.Node) bool {
		if current.Kind == ast.KindIdentifier &&
			predicateValueSymbol(proof.ruleContext.TypeChecker, current) == parameterSymbol &&
			ast.IsAssignmentTarget(current) {
			assigned = true
		}
		current.ForEachChild(visit)
		return false
	}
	for _, each := range proof.function.Parameters() {
		each.ForEachChild(visit)
	}
	proof.function.Body().ForEachChild(visit)
	if assigned {
		return errors.New("the predicate parameter is assigned")
	}
	for _, each := range proof.function.Parameters() {
		declaration := each.AsParameterDeclaration()
		if declaration.Initializer != nil || declaration.DotDotDotToken != nil || !ast.IsIdentifier(each.Name()) {
			return errors.New(
				"a parameter has a default, a rest or a pattern, which runs before the body tests anything",
			)
		}
	}
	return proof.proveBody()
}

// predicateDynamicScopeName is `arguments` or `eval` when the body names either, and "" otherwise. A sloppy
// function's arguments object aliases its parameters, and a direct eval can assign any binding in scope,
// strict code included.
func predicateDynamicScopeName(body *ast.Node) string {
	found := ""
	var visit ast.Visitor
	visit = func(current *ast.Node) bool {
		propertyName := current.Parent != nil &&
			ast.IsPropertyAccessExpression(current.Parent) &&
			current.Parent.Name() == current
		if current.Kind == ast.KindIdentifier &&
			(current.Text() == "arguments" || current.Text() == "eval") &&
			!propertyName {
			found = current.Text()
			return true
		}
		return current.ForEachChild(visit)
	}
	visit(body)
	return found
}

func (proof *noTypePredicateFlowProof) proveBody() error {
	body := proof.function.Body()
	paths := []predicateFlowPath{{flow: &ast.FlowNode{Flags: ast.FlowFlagsStart}}}
	var remaining []predicateFlowPath
	var bodyError error
	if body.Kind == ast.KindBlock {
		remaining, bodyError = proof.statement(body, paths)
	} else {
		bodyError = proof.returned(body, paths)
	}
	if bodyError != nil {
		return bodyError
	}
	for _, path := range remaining {
		if !proof.assertion {
			return errors.New("implicit return is not a proven boolean")
		}
		if normalReturnError := proof.normalReturn(path); normalReturnError != nil {
			return normalReturnError
		}
	}
	if !proof.assertion &&
		len(proof.trueTypes) > 0 &&
		!proof.sameClaim(
			proof.ruleContext.TypeChecker.GetUnionType(proof.trueTypes),
			proof.builtinReading(proof.target),
		) {
		return errors.New("the body's true narrowing does not match " +
			proof.ruleContext.TypeChecker.TypeToString(proof.target))
	}
	return nil
}

// narrowed is what the checker narrows the parameter to along path, starting from initial, then cut by each
// array-position test the path passed (arrayPositionNarrowing), which the checker doesn't narrow the parameter by.
func (proof *noTypePredicateFlowProof) narrowed(path predicateFlowPath, initial *checker.Type) *checker.Type {
	narrowed := withoutNoInfer(checker.CheckerGetFlowTypeOfReferenceEx(
		proof.ruleContext.TypeChecker,
		proof.parameter.Name(),
		proof.declared,
		initial,
		proof.function,
		path.flow,
	))
	for _, position := range path.positions {
		narrowed = proof.arrayPositionNarrowing(narrowed, position)
	}
	return narrowed
}

// branch is path once expression has been tested and found truth: the condition joins its chain for the checker, and
// an array-position test (arrayPositionTest), whole or under `!`, joins its positions for narrowed.
func (proof *noTypePredicateFlowProof) branch(
	path predicateFlowPath,
	expression *ast.Node,
	truth bool,
) predicateFlowPath {
	flags := ast.FlowFlagsFalseCondition
	if truth {
		flags = ast.FlowFlagsTrueCondition
	}
	positions := path.positions
	if position, tested := proof.arrayPositionTest(expression, truth); tested {
		positions = append(slices.Clone(path.positions), position)
	}
	return predicateFlowPath{
		flow:      &ast.FlowNode{Flags: flags, Node: expression, Antecedent: path.flow},
		checked:   true,
		positions: positions,
	}
}

func (proof *noTypePredicateFlowProof) normalReturn(path predicateFlowPath) error {
	narrowed := proof.builtinReading(proof.narrowed(path, proof.declared))
	target := proof.builtinReading(proof.target)
	exact := checker.CheckerIsTypeIdenticalTo(proof.ruleContext.TypeChecker, narrowed, target) &&
		proof.nominalMismatch(narrowed, target, map[[2]*checker.Type]bool{}) == nil
	if !path.checked || !exact && !proof.sameWithoutReadonly(narrowed, target, map[[2]*checker.Type]bool{}) {
		return errors.New("normal return has not narrowed " +
			proof.parameter.Name().Text() +
			" to " +
			proof.ruleContext.TypeChecker.TypeToString(proof.target))
	}
	return nil
}

func (proof *noTypePredicateFlowProof) returned(written *ast.Node, paths []predicateFlowPath) error {
	typeChecker := proof.ruleContext.TypeChecker
	if proof.assertion {
		if written != nil {
			return errors.New("an assertion must return without a value")
		}
		for _, path := range paths {
			if normalReturnError := proof.normalReturn(path); normalReturnError != nil {
				return normalReturnError
			}
		}
		return nil
	}
	if written == nil {
		return errors.New("return has no boolean check")
	}
	expression := ast.SkipParentheses(written)
	if keys, guard := proof.hasOwnReturn(expression); keys != nil {
		return proof.returnedHasOwn(guard, keys, paths)
	}
	if brand, fields := proof.errorFieldsReturn(expression); brand != nil {
		return proof.returnedErrorFields(brand, fields, paths)
	}
	if isArray, every := proof.recursiveReturn(expression); every != nil {
		return proof.returnedRecursive(isArray, paths)
	}
	literal := expression.Kind == ast.KindTrueKeyword || expression.Kind == ast.KindFalseKeyword
	if !literal && !proof.check(expression) {
		// Tried only once the trusted checks refuse, so a discriminant on a declared union is proven as it always was.
		if members, isShape := proof.objectShapeReturn(expression); isShape {
			return proof.returnedObjectShape(members, paths)
		}
		return proof.untrusted("return expression is not a trusted check on " + proof.parameter.Name().Text())
	}
	for _, path := range paths {
		for _, truth := range []bool{true, false} {
			if literal && truth != (expression.Kind == ast.KindTrueKeyword) {
				continue
			}
			branch := path
			if !literal {
				branch = proof.branch(path, expression, truth)
			}
			// For a false path, an argument initially in the claimed type must be impossible, as for inferred
			// predicates. That proves the caller's else narrowing independently of the true-return comparison.
			if truth {
				narrowed := proof.builtinReading(proof.narrowed(branch, proof.declared))
				target := proof.builtinReading(proof.target)
				if !branch.checked || !proof.withinClaim(narrowed, target) {
					return errors.New("true return narrows to " +
						typeChecker.TypeToString(narrowed) +
						", not " +
						typeChecker.TypeToString(proof.target))
				}
				proof.trueTypes = append(proof.trueTypes, narrowed)
			} else if proof.mayHold(proof.narrowed(branch, proof.mutableArrays(proof.target))) {
				return errors.New("false return can still contain " + typeChecker.TypeToString(proof.target))
			}
		}
	}
	return nil
}

// predicatePathLimit is how many paths the walk follows before it refuses, as stage 0's does.
const predicatePathLimit = 256

func (proof *noTypePredicateFlowProof) statement(
	node *ast.Node,
	paths []predicateFlowPath,
) ([]predicateFlowPath, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	if len(paths) > predicatePathLimit {
		return nil, errors.New("too many return paths to prove")
	}
	switch node.Kind {
	case ast.KindBlock:
		remaining := paths
		for _, statement := range node.AsBlock().Statements.Nodes {
			var statementError error
			remaining, statementError = proof.statement(statement, remaining)
			if statementError != nil {
				return nil, statementError
			}
		}
		return remaining, nil
	case ast.KindIfStatement:
		statement := node.AsIfStatement()
		if !proof.check(statement.Expression) {
			return nil, proof.untrusted("branch is not a trusted parameter check")
		}
		var then []predicateFlowPath
		var otherwise []predicateFlowPath
		for _, path := range paths {
			then = append(then, proof.branch(path, statement.Expression, true))
			otherwise = append(otherwise, proof.branch(path, statement.Expression, false))
		}
		then, statementError := proof.statement(statement.ThenStatement, then)
		if statementError != nil {
			return nil, statementError
		}
		if statement.ElseStatement != nil {
			otherwise, statementError = proof.statement(statement.ElseStatement, otherwise)
			if statementError != nil {
				return nil, statementError
			}
		}
		return append(then, otherwise...), nil
	case ast.KindReturnStatement:
		return nil, proof.returned(node.AsReturnStatement().Expression, paths)
	case ast.KindThrowStatement:
		return nil, nil
	case ast.KindEmptyStatement:
		return paths, nil
	case ast.KindExpressionStatement, ast.KindVariableStatement:
		// A `using` declaration's disposal runs after the return has been decided, where no restart reaches.
		if node.Kind == ast.KindVariableStatement &&
			node.AsVariableStatement().DeclarationList.Flags&ast.NodeFlagsUsing != 0 {
			return nil, errors.New("return paths through a using declaration are not verified")
		}
		// A call that never returns ends the path as a throw does: a function of this file whose one body is
		// proven never to return and that can't be replaced. Its arguments run first, but nothing after it does.
		if node.Kind == ast.KindExpressionStatement &&
			predicateNeverCall(proof.ruleContext, node.Expression(), map[*ast.Node]bool{}) {
			return nil, nil
		}
		if !predicateKeepsFacts(node) {
			// Unknown calls and all writes can invalidate discriminants through an alias. Starting over also
			// prevents the checker from retaining stale readonly-property facts.
			restarted := make([]predicateFlowPath, len(paths))
			for index := range restarted {
				restarted[index] = predicateFlowPath{flow: &ast.FlowNode{Flags: ast.FlowFlagsStart}}
			}
			return restarted, nil
		}
		return paths, nil
	default:
		return nil, fmt.Errorf("return paths through %s are not verified", node.Kind)
	}
}

// check recognizes only independently trusted narrowing expressions, with no calls, aliases, casts or
// computed property accesses. The checker still decides what each branch proves. A bare reference to the parameter,
// a truthiness test, is trusted for `asserts condition` and `asserts c is true`, as stage 0 trusts it, and for any
// claim on a parameter whose truthiness is exact (predicateExactTruthiness), which stage 0 owes.
func (proof *noTypePredicateFlowProof) check(written *ast.Node) bool {
	node := ast.SkipParentheses(written)
	if node.Kind == ast.KindPrefixUnaryExpression &&
		node.AsPrefixUnaryExpression().Operator == ast.KindExclamationToken {
		return proof.check(node.AsPrefixUnaryExpression().Operand)
	}
	if proof.assertion && proof.target == predicateTrueType(proof.ruleContext.TypeChecker) && proof.reference(node) {
		return true
	}
	if proof.reference(node) && predicateExactTruthiness(proof.declared) {
		return true
	}
	if proof.inferred && (proof.provenCall(node) || proof.booleanTag(node)) {
		return true
	}
	if proof.builtinPredicate(node) || proof.arrayPositionCheck(node) {
		return true
	}
	if node.Kind != ast.KindBinaryExpression {
		return false
	}
	binary := node.AsBinaryExpression()
	switch binary.OperatorToken.Kind {
	case ast.KindAmpersandAmpersandToken, ast.KindBarBarToken:
		return proof.check(binary.Left) && proof.check(binary.Right)
	case ast.KindInKeyword:
		return proof.inferred && proof.objectPresence(binary)
	case ast.KindInstanceOfKeyword:
		if !proof.reference(ast.SkipParentheses(binary.Left)) || binary.Right.Kind != ast.KindIdentifier {
			return false
		}
		symbol := proof.ruleContext.TypeChecker.GetSymbolAtLocation(binary.Right)
		if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
			symbol = proof.ruleContext.TypeChecker.GetAliasedSymbol(symbol)
		}
		if symbol == nil ||
			symbol.Flags()&ast.SymbolFlagsClass == 0 && !proof.trustsBuiltin.instance(symbol) {
			return false
		}
		if proof.answersInstanceOf(symbol) {
			proof.lyingTest = "`" + binary.Right.Text() + "` answers instanceof with its own Symbol.hasInstance"
			return false
		}
		return true
	case ast.KindEqualsEqualsEqualsToken, ast.KindExclamationEqualsEqualsToken:
		if proof.tagCanLie(binary.Left) || proof.tagCanLie(binary.Right) {
			return false
		}
		return proof.comparison(binary.Left, binary.Right) || proof.comparison(binary.Right, binary.Left)
	}
	return false
}

// predicateExactTruthiness reports whether a truthiness test of a parameter arriving as declared is exact: every
// member of its type is `true`, `false`, `undefined` or `null`, so the falsy values it can hold are `false`,
// `undefined` and `null` and nothing else, and what the checker narrows each branch to is exactly what the test
// decided. A member that is a number, a string, a bigint, an object, `void`, a type parameter or anything else
// refuses, since `0`, the empty string, `0n` and `NaN` are falsy too and an object can't be read by its truthiness
// at all. The checker still decides what each branch proves, held to the claim as any trusted test is.
func predicateExactTruthiness(declared *checker.Type) bool {
	members := []*checker.Type{declared}
	if declared.Flags()&checker.TypeFlagsUnion != 0 {
		members = declared.Types()
	}
	for _, member := range members {
		if member.Flags()&(checker.TypeFlagsBooleanLike|checker.TypeFlagsUndefined|checker.TypeFlagsNull) == 0 {
			return false
		}
	}
	return true
}

// comparison reports whether `value === far` or `!==` tests the parameter against a value that is one literal:
// literal syntax for any claim, and for an inferred claim also Adamic's forms (a) to (c), a unit value that isn't
// literal syntax and a field read through an optional chain (no_type_predicate_flow_proof_inferred.go).
func (proof *noTypePredicateFlowProof) comparison(value, far *ast.Node) bool {
	if proof.checkedValue(value) && proof.literal(far) {
		return true
	}
	if !proof.inferred || (!proof.literal(far) && !proof.unitValue(far)) {
		return false
	}
	return proof.checkedValue(value) || proof.optionalField(value) && !proof.mayBeUndefined(far)
}

// predicateBuiltinInstance is the instance type `instanceof` against symbol narrows to when symbol is a built-in
// Adamic trusts as it trusts a class (Adamic.md#narrowing.builtin-instanceof), and nil otherwise. The built-in is a
// `var` with a construct signature beside an interface of the same name, as lib declares `Date`, `File` and
// `Uint8Array`, and:
//
//   - every declaration of the name, the var's and the interface's, is in a default library, so a program's or a
//     third party's `declare var`, or one merging into lib's, is a claim nobody checks and refuses;
//   - `prototype` is typed as the interface (predicateWidestInstance), the type tsc narrows to: the interface itself,
//     or for a generic one its widest instantiation, `Uint8Array<ArrayBufferLike>`, a type every runtime instance
//     has. `Array`, whose `prototype` is `any[]`, and `Map<any, any>` refuse;
//   - every construct signature returns that interface, with its own type parameters read at their constraints, and
//     what it returns is assignable to the prototype's type, so whatever `new` makes is what the test claims. A
//     program's own construct signature merged into the constructor's interface is held to it too. The second
//     half matters for an instantiation narrower than the widest at a type parameter the interface takes
//     contravariantly or invariantly: `new (): Cell<string>` beside a `Cell<unknown>` prototype, when `Cell` takes
//     its value in a function-typed property. No bundled library declares one today, and any default library can.
//
// A claim narrower than the widest instantiation, `value is Uint8Array<ArrayBuffer>`, is the flow proof's to refuse,
// since the narrowing is wider than the claim.
//
// Nothing here stops a program from rewriting what `instanceof` asks of a built-in: assigning the global,
// defining its `Symbol.hasInstance`, or making an object from its prototype without its constructor.
// adamic/no-instanceof-redefinition reports each, and the trust holds only beside it.
func predicateBuiltinInstance(typeChecker *checker.Checker, program rule.Program, symbol *ast.Symbol) *checker.Type {
	if symbol.Flags()&ast.SymbolFlagsVariable == 0 ||
		symbol.Flags()&ast.SymbolFlagsInterface == 0 ||
		!rule.HasDeclarations(symbol) ||
		!rule.IsDeclaredOnlyInDefaultLibraries(program, symbol) {
		return nil
	}
	declared := checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, symbol)
	constructor := typeChecker.GetTypeOfSymbol(symbol)
	prototype := typeChecker.GetPropertyOfType(constructor, "prototype")
	if prototype == nil {
		return nil
	}
	instance := typeChecker.GetTypeOfSymbol(prototype)
	if !predicateWidestInstance(typeChecker, declared, instance) {
		return nil
	}
	signatures := typeChecker.GetSignaturesOfType(constructor, checker.SignatureKindConstruct)
	if len(signatures) == 0 {
		return nil
	}
	for _, signature := range signatures {
		made := typeChecker.GetReturnTypeOfSignature(signature)
		if parameters := signature.TypeParameters(); len(parameters) != 0 {
			constraints := make([]*checker.Type, len(parameters))
			for index, parameter := range parameters {
				constraints[index] = predicateConstraint(typeChecker, parameter)
			}
			made = checker.CheckerInstantiateType(typeChecker, made, checker.NewTypeMapper(parameters, constraints))
		}
		if !predicateInstanceOf(made, declared) || !typeChecker.IsTypeAssignableTo(made, instance) {
			return nil
		}
	}
	return instance
}

// predicateInstanceOf reports whether a type is the interface declared, itself or, for a generic one, a reference to
// it with any type arguments.
func predicateInstanceOf(proven, declared *checker.Type) bool {
	return proven == declared ||
		proven.Flags()&checker.TypeFlagsObject != 0 &&
			proven.ObjectFlags()&checker.ObjectFlagsReference != 0 &&
			proven.Target() == declared
}

// predicateWidestInstance reports whether instance is the interface declared at its widest: the interface itself
// when it isn't generic, and otherwise a reference to it whose every type argument is identical to its type
// parameter's constraint (predicateConstraint), with no `any` anywhere in an argument.
func predicateWidestInstance(typeChecker *checker.Checker, declared, instance *checker.Type) bool {
	if !predicateGenericReference(typeChecker, declared) {
		return instance == declared
	}
	if instance == declared || !predicateInstanceOf(instance, declared) {
		return false
	}
	parameters := typeChecker.GetTypeArguments(declared)
	arguments := typeChecker.GetTypeArguments(instance)
	if len(arguments) != len(parameters) {
		return false
	}
	for index, parameter := range parameters {
		widest := predicateConstraint(typeChecker, parameter)
		if !checker.CheckerIsTypeIdenticalTo(typeChecker, arguments[index], widest) ||
			predicateHoldsAny(typeChecker, arguments[index], map[*checker.Type]bool{}) {
			return false
		}
	}
	return true
}

// predicateConstraint is a type parameter's constraint, and `unknown` for one with none, the widest type it can
// stand for.
func predicateConstraint(typeChecker *checker.Checker, parameter *checker.Type) *checker.Type {
	if constraint := typeChecker.GetConstraintOfTypeParameter(parameter); constraint != nil {
		return constraint
	}
	return typeChecker.GetUnknownType()
}

// predicateHoldsAny reports whether a type is `any` or holds it as a member of a union or an intersection or as a
// type argument, at any depth.
//
// Mutates: seen holds the types already asked, so a recursive type is asked once.
func predicateHoldsAny(typeChecker *checker.Checker, proven *checker.Type, seen map[*checker.Type]bool) bool {
	if seen[proven] {
		return false
	}
	seen[proven] = true
	if proven.Flags()&checker.TypeFlagsAny != 0 {
		return true
	}
	var inner []*checker.Type
	if proven.Flags()&(checker.TypeFlagsUnion|checker.TypeFlagsIntersection) != 0 {
		inner = proven.Types()
	} else if proven.Flags()&checker.TypeFlagsObject != 0 && proven.ObjectFlags()&checker.ObjectFlagsReference != 0 {
		inner = typeChecker.GetTypeArguments(proven)
	}
	for _, member := range inner {
		if predicateHoldsAny(typeChecker, member, seen) {
			return true
		}
	}
	return false
}

// predicateBuiltinPredicate is one entry of predicateBuiltinPredicates: the name of a global constructor the default
// library declares, and of the static predicate on it.
type predicateBuiltinPredicate struct {
	global string
	member string
}

// predicateBuiltinPredicates is Adamic.md#narrowing.builtin-predicates' closed list: the default library's intrinsics
// whose answer the engine decides from the argument's own kind, both ways, so a call to one proves its declaration's
// claim. `Array.isArray` is true exactly for an Array exotic object, another realm's included, `ArrayBuffer.isView`
// exactly for a typed array or a DataView, and `Error.isError` exactly for a value with an [[ErrorData]] slot, another
// realm's included (#fx409cc), where the target's lib declares it. Only Adamic's ruling adds a name. A library
// function whose claim is its callback's, such as `every`, `filter` or `find`, is a forwarder and never belongs here.
// adamic/no-instanceof-redefinition reports each write to a listed predicate (predicateTrustedLibraryFunction), and
// the trust holds only beside it.
var predicateBuiltinPredicates = []predicateBuiltinPredicate{
	{global: "Array", member: "isArray"},
	{global: "ArrayBuffer", member: "isView"},
	{global: "Error", member: "isError"},
}

// predicateBuiltinPredicateCall reports whether call, which isn't an optional call, calls a predicate of
// predicateBuiltinPredicates on its global, `Array.isArray(...)` or `globalThis.Array.isArray(...)`, as the checker
// resolves it: the receiver is the global by that name and the member the predicate by that name
// (predicateBuiltinPredicateFromLibrary decides that each is the default library's own). A program's own `Array`, a
// `const` bound to the global and a destructured `isArray` are refused. Which argument it tests is the caller's to
// check.
func predicateBuiltinPredicateCall(typeChecker *checker.Checker, program rule.Program, call *ast.Node) bool {
	if call.Kind != ast.KindCallExpression || call.Flags&ast.NodeFlagsOptionalChain != 0 {
		return false
	}
	callee := ast.SkipParentheses(call.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression {
		return false
	}
	owner := ast.SkipParentheses(callee.Expression())
	if owner.Kind == ast.KindPropertyAccessExpression {
		owner = owner.Name()
	}
	if owner.Kind != ast.KindIdentifier {
		return false
	}
	receiver := typeChecker.GetSymbolAtLocation(owner)
	member := typeChecker.GetSymbolAtLocation(callee.Name())
	if receiver == nil || member == nil {
		return false
	}
	listed := false
	for _, predicate := range predicateBuiltinPredicates {
		listed = listed || receiver.Name() == predicate.global && member.Name() == predicate.member
	}
	return listed &&
		predicateBuiltinPredicateFromLibrary(program, receiver, member, typeChecker.GetResolvedSignature(call))
}

// predicateBuiltinPredicateFromLibrary reports whether a listed predicate's call reaches the default library's own
// declaration: its receiver is a variable every declaration of which is a default library's, so neither a program's
// shadowing binding nor one merging into lib's; its member has a default library's declaration; and the signature the
// checker resolved the call to is declared in a default library, not an overload the program merges into lib's
// interface, whose claim is the program's word.
func predicateBuiltinPredicateFromLibrary(
	program rule.Program,
	receiver, member *ast.Symbol,
	signature *checker.Signature,
) bool {
	if signature == nil || signature.Declaration() == nil {
		return false
	}
	file := ast.GetSourceFileOfNode(signature.Declaration())
	return receiver.Flags()&ast.SymbolFlagsVariable != 0 &&
		rule.HasDeclarations(receiver) &&
		rule.IsDeclaredOnlyInDefaultLibraries(program, receiver) &&
		rule.IsSymbolFromDefaultLibrary(program, member) &&
		file != nil &&
		rule.IsSourceFileDefaultLibrary(program, file)
}

// predicateTrustedLibraryFunctions are the default library's functions whose answer a proof trusts: each built-in
// predicate, and `Object.hasOwn`, which no_type_predicate_flow_proof_has_own.go reads as a test of a record's keys.
// adamic/no-instanceof-redefinition reports each write to one (predicateTrustedLibraryFunction), since a program that
// writes over one makes every proof resting on it lie.
var predicateTrustedLibraryFunctions = append(
	slices.Clone(predicateBuiltinPredicates),
	predicateBuiltinPredicate{global: "Object", member: "hasOwn"},
)

// predicateTrustedLibraryFunction reports whether symbol is a function of predicateTrustedLibraryFunctions as the
// default library declares it: the property of that name on the type of the global of that name, with a default
// library's declaration. A write to it is a write to every call's answer, whatever object it is written through.
func predicateTrustedLibraryFunction(typeChecker *checker.Checker, program rule.Program, symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	// An array's `every`, which the recursive proof trusts (no_type_predicate_flow_proof_recursive.go), is an
	// instance method, so it is known by its declaration rather than as a global's property.
	if predicateArrayEvery(program, symbol) {
		return true
	}
	for _, predicate := range predicateTrustedLibraryFunctions {
		global := checker.GlobalsOfChecker(typeChecker).Get(predicate.global)
		if global != nil &&
			typeChecker.GetPropertyOfType(typeChecker.GetTypeOfSymbol(global), predicate.member) == symbol {
			return rule.IsSymbolFromDefaultLibrary(program, symbol)
		}
	}
	return false
}

// builtinPredicate reports whether written, past parentheses, calls a built-in predicate Adamic trusts
// (predicateBuiltinPredicateCall) with the unchanged parameter as its one argument, and keeps the claim lib declares
// for it in builtinClaims. The checker narrows the parameter along the test by that claim, both ways.
func (proof *noTypePredicateFlowProof) builtinPredicate(written *ast.Node) bool {
	node := ast.SkipParentheses(written)
	if node.Kind != ast.KindCallExpression {
		return false
	}
	arguments := node.AsCallExpression().Arguments.Nodes
	if len(arguments) != 1 ||
		!proof.reference(ast.SkipParentheses(arguments[0])) ||
		proof.trustsBuiltin.predicateCall == nil ||
		!proof.trustsBuiltin.predicateCall(node) {
		return false
	}
	claim := proof.ruleContext.TypeChecker.GetTypePredicateOfSignature(
		proof.ruleContext.TypeChecker.GetResolvedSignature(node),
	)
	if claim == nil || claim.Kind() != checker.TypePredicateKindIdentifier || claim.Type() == nil {
		return false
	}
	if proof.builtinClaims == nil {
		proof.builtinClaims = map[*checker.Type]bool{}
	}
	proof.builtinClaims[claim.Type()] = true
	return true
}

// builtinReading is a narrowed type, or a claim, with each member that is a trusted built-in predicate's claim as lib
// writes it read at `unknown` (predicateClaimAtUnknown): lib's `arg is any[]` says only that the value is an array,
// which is `unknown[]`. An `any` there would make the true side assignable to any claimed array, `string[]` too, so
// the proof compares what the test proves. A claim of `any[]` reads the same, and its `any` is the array rules' to
// report. A body that trusted no built-in predicate is read as it is.
func (proof *noTypePredicateFlowProof) builtinReading(proven *checker.Type) *checker.Type {
	if len(proof.builtinClaims) == 0 {
		return proven
	}
	typeChecker := proof.ruleContext.TypeChecker
	members := []*checker.Type{proven}
	if proven.Flags()&checker.TypeFlagsUnion != 0 {
		members = proven.Types()
	}
	read := make([]*checker.Type, len(members))
	changed := false
	for index, member := range members {
		read[index] = member
		if proof.builtinClaims[member] {
			read[index] = predicateClaimAtUnknown(typeChecker, member)
			changed = changed || read[index] != member
		}
	}
	if !changed {
		return proven
	}
	return typeChecker.GetUnionType(read)
}

// mayHold reports whether a claim the false side narrowed still holds a value. Never holds none, and neither does a
// member the checker made by intersecting a primitive with a trusted built-in predicate's claim, `string & any[]`,
// since an array and a buffer view are objects and never a primitive: the checker keeps such an intersection where
// the runtime test rules it out. An object with the claim, `{ tag: string } & any[]`, still holds an array that carries
// the field.
func (proof *noTypePredicateFlowProof) mayHold(proven *checker.Type) bool {
	if proven.Flags()&checker.TypeFlagsNever != 0 {
		return false
	}
	if len(proof.builtinClaims) == 0 {
		return true
	}
	members := []*checker.Type{proven}
	if proven.Flags()&checker.TypeFlagsUnion != 0 {
		members = proven.Types()
	}
	for _, member := range members {
		if member.Flags()&checker.TypeFlagsIntersection == 0 {
			return true
		}
		primitive, claimed := false, false
		for _, part := range member.Types() {
			primitive = primitive || part.Flags()&checker.TypeFlagsPrimitive != 0
			claimed = claimed || proof.builtinClaims[part]
		}
		if !primitive || !claimed {
			return true
		}
	}
	return false
}

// predicateClaimAtUnknown is a generic built-in's instantiation with each `any` type argument read as `unknown`,
// `unknown[]` for `any[]`, and any other type as it is.
func predicateClaimAtUnknown(typeChecker *checker.Checker, claim *checker.Type) *checker.Type {
	if claim.Flags()&checker.TypeFlagsObject == 0 ||
		claim.ObjectFlags()&checker.ObjectFlagsReference == 0 ||
		claim.Target() == nil ||
		claim.Target() == claim {
		return claim
	}
	parameters := typeChecker.GetTypeArguments(claim.Target())
	arguments := typeChecker.GetTypeArguments(claim)
	if len(parameters) != len(arguments) {
		return claim
	}
	read := make([]*checker.Type, len(arguments))
	changed := false
	for index, argument := range arguments {
		read[index] = argument
		if argument.Flags()&checker.TypeFlagsAny != 0 {
			read[index] = typeChecker.GetUnknownType()
			changed = true
		}
	}
	if !changed {
		return claim
	}
	return checker.CheckerInstantiateType(typeChecker, claim.Target(), checker.NewTypeMapper(parameters, read))
}

// answersInstanceOf reports whether a class's static side, or a built-in constructor's, has a `Symbol.hasInstance`
// of its own or an ancestor's, rather than the one every function has from the global `Function`: Node runs that
// method for `instanceof`, while TypeScript narrows by the class. `Function.prototype[Symbol.hasInstance]` can't be
// written or redefined, so the global's is the prototype walk whatever a program declares of it.
func (proof *noTypePredicateFlowProof) answersInstanceOf(class *ast.Symbol) bool {
	typeChecker := proof.ruleContext.TypeChecker
	name := checker.CheckerGetPropertyNameForKnownSymbolName(typeChecker, "hasInstance")
	hasInstance := typeChecker.GetPropertyOfType(typeChecker.GetTypeOfSymbol(class), name)
	if hasInstance == nil {
		return false
	}
	function := checker.GlobalsOfChecker(typeChecker).Get("Function")
	if function == nil {
		return true
	}
	functionType := checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, function)
	return typeChecker.GetPropertyOfType(functionType, name) != hasInstance
}

// tagCanLie reports whether written, past parentheses, reads a field off the parameter whose tags can lie in
// the type the parameter arrives as: a comparison on it proves no layout, whatever it's compared with. Stage 0
// refuses an open numeric enum's tag, or two enums' that share a value. This refuses more: any member whose
// field isn't made of string, boolean or non-enum number literals.
func (proof *noTypePredicateFlowProof) tagCanLie(written *ast.Node) bool {
	value := ast.SkipParentheses(written)
	if value.Kind != ast.KindPropertyAccessExpression ||
		!proof.checkedValue(value) && !(proof.inferred && proof.optionalField(value)) {
		return false
	}
	field := value.AsPropertyAccessExpression().Name().Text()
	members := []*checker.Type{proof.declared}
	if proof.declared.Flags()&checker.TypeFlagsUnion != 0 {
		members = proof.declared.Types()
	}
	for _, member := range members {
		if member.Flags()&checker.TypeFlagsPrimitive != 0 {
			continue
		}
		property := proof.ruleContext.TypeChecker.GetPropertyOfType(member, field)
		if property == nil || !predicateLiteralTag(proof.ruleContext.TypeChecker.GetTypeOfSymbol(property)) {
			proof.lyingTest = "`" + field + "` is a tag that can lie: in " +
				proof.ruleContext.TypeChecker.TypeToString(member) +
				" it isn't made of string, boolean or non-enum number literals"
			return true
		}
	}
	return false
}

// predicateLiteralTag reports whether a field's type is made only of string, boolean and number literals,
// with no enum literal among them.
func predicateLiteralTag(field *checker.Type) bool {
	members := []*checker.Type{field}
	if field.Flags()&checker.TypeFlagsUnion != 0 {
		members = field.Types()
	}
	literals := checker.TypeFlagsStringLiteral | checker.TypeFlagsBooleanLiteral | checker.TypeFlagsNumberLiteral
	for _, member := range members {
		if member.Flags()&checker.TypeFlagsEnumLiteral != 0 || member.Flags()&literals == 0 {
			return false
		}
	}
	return true
}

// untrusted refuses a check, naming the test that can lie when that was why, and reason otherwise.
func (proof *noTypePredicateFlowProof) untrusted(reason string) error {
	if proof.lyingTest == "" {
		return errors.New(reason)
	}
	return errors.New(proof.lyingTest)
}

func (proof *noTypePredicateFlowProof) reference(node *ast.Node) bool {
	return node.Kind == ast.KindIdentifier &&
		proof.ruleContext.TypeChecker.GetSymbolAtLocation(node) ==
			proof.ruleContext.TypeChecker.GetSymbolAtLocation(proof.parameter.Name())
}

func (proof *noTypePredicateFlowProof) checkedValue(written *ast.Node) bool {
	node := ast.SkipParentheses(written)
	if proof.reference(node) {
		return true
	}
	if node.Kind == ast.KindTypeOfExpression {
		return proof.reference(ast.SkipParentheses(node.AsTypeOfExpression().Expression))
	}
	return node.Kind == ast.KindPropertyAccessExpression &&
		proof.reference(ast.SkipParentheses(node.AsPropertyAccessExpression().Expression)) &&
		node.Flags&ast.NodeFlagsOptionalChain == 0
}

func (proof *noTypePredicateFlowProof) literal(written *ast.Node) bool {
	node := ast.SkipParentheses(written)
	switch node.Kind {
	case ast.KindStringLiteral, ast.KindNumericLiteral, ast.KindNullKeyword, ast.KindTrueKeyword, ast.KindFalseKeyword:
		return true
	case ast.KindIdentifier:
		return node.Text() == "undefined" &&
			proof.ruleContext.TypeChecker.GetSymbolAtLocation(node) ==
				proof.ruleContext.TypeChecker.GetUndefinedSymbol()
	}
	return false
}

// predicateKeepsFacts reports whether an expression or variable statement runs no code of the program's: each
// expression in it is made of identifiers, literals, `typeof`, `!`, `===`, `!==`, `&&`, `||`, `??` and
// parentheses, and each variable binds a plain name. Anything else may call a function, a getter, a toString
// or a valueOf, which can invalidate a discriminant through an alias.
func predicateKeepsFacts(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindExpressionStatement:
		return predicateInertExpression(node.Expression())
	case ast.KindVariableStatement:
		declarationList := node.AsVariableStatement().DeclarationList.AsVariableDeclarationList()
		for _, declaration := range declarationList.Declarations.Nodes {
			if !ast.IsIdentifier(declaration.Name()) {
				return false
			}
			if initializer := declaration.Initializer(); initializer != nil && !predicateInertExpression(initializer) {
				return false
			}
		}
		return true
	}
	return false
}

// predicateInertExpression reports whether evaluating an expression can run none of the program's code.
func predicateInertExpression(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindIdentifier,
		ast.KindStringLiteral,
		ast.KindNumericLiteral,
		ast.KindBigIntLiteral,
		ast.KindNoSubstitutionTemplateLiteral,
		ast.KindTrueKeyword,
		ast.KindFalseKeyword,
		ast.KindNullKeyword:
		return true
	case ast.KindParenthesizedExpression:
		return predicateInertExpression(node.AsParenthesizedExpression().Expression)
	case ast.KindTypeOfExpression:
		return predicateInertExpression(node.AsTypeOfExpression().Expression)
	case ast.KindPrefixUnaryExpression:
		return node.AsPrefixUnaryExpression().Operator == ast.KindExclamationToken &&
			predicateInertExpression(node.AsPrefixUnaryExpression().Operand)
	case ast.KindBinaryExpression:
		switch node.AsBinaryExpression().OperatorToken.Kind {
		case ast.KindEqualsEqualsEqualsToken,
			ast.KindExclamationEqualsEqualsToken,
			ast.KindAmpersandAmpersandToken,
			ast.KindBarBarToken,
			ast.KindQuestionQuestionToken:
			return predicateInertExpression(node.AsBinaryExpression().Left) &&
				predicateInertExpression(node.AsBinaryExpression().Right)
		}
	}
	return false
}

// predicateSameFileFunction is the function declaration a bare callee names when it is this file's own and
// nothing can stand in for it: the file is a module, so no script elsewhere declares the name too, and the
// callee's symbol is a function merging with nothing (asked of symbol.Flags), with one declaration here and a
// body. Otherwise it is nil. A method, a function value or a parameter can be replaced through an alias, so the
// body read wouldn't be the one that runs, and an imported function is never read, which keeps the rule off
// another file's body (rule.DeclarationsIn).
func predicateSameFileFunction(ruleContext rule.Context, callee *ast.Node) *ast.Node {
	if !ast.IsIdentifier(callee) || !ast.IsExternalModule(ruleContext.SourceFile) {
		return nil
	}
	symbol := predicateSymbol(ruleContext.TypeChecker, callee)
	otherMeanings := (ast.SymbolFlagsValue | ast.SymbolFlagsType | ast.SymbolFlagsNamespace) &^ ast.SymbolFlagsFunction
	if symbol == nil ||
		symbol.Flags()&ast.SymbolFlagsFunction == 0 ||
		symbol.Flags()&otherMeanings != 0 {
		return nil
	}
	declarations := rule.DeclarationsIn(ruleContext.SourceFile, symbol)
	if len(declarations) != 1 ||
		declarations[0].Kind != ast.KindFunctionDeclaration ||
		declarations[0].Body() == nil {
		return nil
	}
	return declarations[0]
}

// predicateNeverCall reports whether node is a call that never returns: its callee is this file's own function
// (predicateSameFileFunction), its return type is `never`, and its one body never returns
// (predicateNeverStatement). A never annotation alone is not evidence. Both provers end a path at one.
//
// Mutates: visiting holds the declarations on the walk's path, each marked going in and deleted coming out, so
// the caller's set comes back as it went in.
func predicateNeverCall(ruleContext rule.Context, node *ast.Node, visiting map[*ast.Node]bool) bool {
	bare := ast.SkipParentheses(node)
	if bare.Kind != ast.KindCallExpression {
		return false
	}
	declaration := predicateSameFileFunction(ruleContext, ast.SkipParentheses(bare.AsCallExpression().Expression))
	if declaration == nil || visiting[declaration] {
		return false
	}
	signature := ruleContext.TypeChecker.GetSignatureFromDeclaration(declaration)
	if signature == nil ||
		ruleContext.TypeChecker.GetReturnTypeOfSignature(signature).Flags()&checker.TypeFlagsNever == 0 {
		return false
	}
	visiting[declaration] = true
	proved := predicateNeverStatement(ruleContext, declaration.Body(), visiting)
	delete(visiting, declaration)
	return proved
}

// predicateNeverStatement reports whether a statement never completes normally: it throws, or calls a never call
// (predicateNeverCall), on every path through it.
//
// Mutates: visiting as predicateNeverCall does.
func predicateNeverStatement(ruleContext rule.Context, node *ast.Node, visiting map[*ast.Node]bool) bool {
	switch node.Kind {
	case ast.KindThrowStatement:
		return true
	case ast.KindExpressionStatement:
		return predicateNeverCall(ruleContext, node.AsExpressionStatement().Expression, visiting)
	case ast.KindReturnStatement:
		expression := node.AsReturnStatement().Expression
		return expression != nil && predicateNeverCall(ruleContext, expression, visiting)
	case ast.KindIfStatement:
		branch := node.AsIfStatement()
		return branch.ElseStatement != nil &&
			predicateNeverStatement(ruleContext, branch.ThenStatement, visiting) &&
			predicateNeverStatement(ruleContext, branch.ElseStatement, visiting)
	case ast.KindBlock:
		for _, statement := range node.AsBlock().Statements.Nodes {
			if predicateNeverStatement(ruleContext, statement, visiting) {
				return true
			}
			if predicateNormalExit(statement) {
				return false
			}
		}
	}
	return false
}

// predicateNormalExit reports whether a statement holds control flow that may escape a block or override a
// pending throw. Ordinary statements before a terminal throw are harmless to non-return, even if they mutate
// state: they are never used as surviving narrowing facts.
func predicateNormalExit(node *ast.Node) bool {
	if ast.IsFunctionLike(node) {
		return false
	}
	switch node.Kind {
	case ast.KindReturnStatement, ast.KindBreakStatement, ast.KindContinueStatement, ast.KindTryStatement:
		return true
	}
	found := false
	node.ForEachChild(func(child *ast.Node) bool {
		if predicateNormalExit(child) {
			found = true
		}
		return found
	})
	return found
}

// nominalMismatch follows nominal class slots inside structural types too, and answers the class a value
// can't be seen as, or nil. It is stage 0's for unions, type parameters, class instances (nominalAncestor) and
// plain objects and functions. Where stage 0 asks more of its own machinery, this answers a mismatch, which
// refuses: a constructor type, a generic container that isn't the same type, and a class argument that is an
// enum.
//
// Mutates: seen is the walk's set of type pairs already compared, shared with every call it makes so a
// recursive type is compared once.
func (proof *noTypePredicateFlowProof) nominalMismatch(
	from, to *checker.Type,
	seen map[[2]*checker.Type]bool,
) *checker.Type {
	typeChecker := proof.ruleContext.TypeChecker
	if from == nil ||
		to == nil ||
		from == to ||
		from.Flags()&(checker.TypeFlagsNever|checker.TypeFlagsUndefined) != 0 ||
		seen[[2]*checker.Type{from, to}] {
		return nil
	}
	seen[[2]*checker.Type{from, to}] = true
	if from.Flags()&checker.TypeFlagsUnion != 0 {
		for _, member := range from.Types() {
			if found := proof.nominalMismatch(member, to, seen); found != nil {
				return found
			}
		}
		return nil
	}
	if to.Flags()&checker.TypeFlagsUnion != 0 {
		var failure *checker.Type
		for _, member := range to.Types() {
			if !typeChecker.IsTypeAssignableTo(from, member) {
				continue
			}
			if found := proof.nominalMismatch(from, member, seen); found != nil {
				failure = found
			} else {
				return nil
			}
		}
		return failure
	}
	if from.Flags()&checker.TypeFlagsTypeParameter != 0 {
		if constraint := typeChecker.GetBaseConstraintOfType(from); constraint != nil {
			return proof.nominalMismatch(constraint, to, seen)
		}
		return nil
	}
	if len(typeChecker.GetSignaturesOfType(to, checker.SignatureKindConstruct)) > 0 {
		return to
	}
	if isClassInstance(to) {
		if !proof.nominalAncestor(from, to, seen) {
			return to
		}
		return nil
	}
	if from.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 ||
		to.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 {
		return nil
	}
	fromSignatures := typeChecker.GetSignaturesOfType(from, checker.SignatureKindCall)
	toSignatures := typeChecker.GetSignaturesOfType(to, checker.SignatureKindCall)
	if len(fromSignatures) > 0 && len(toSignatures) > 0 {
		for index, parameter := range toSignatures[0].Parameters() {
			if index >= len(fromSignatures[0].Parameters()) {
				break
			}
			if found := proof.nominalMismatch(
				typeChecker.GetTypeOfSymbol(parameter),
				typeChecker.GetTypeOfSymbol(fromSignatures[0].Parameters()[index]),
				seen,
			); found != nil {
				return found
			}
		}
		return proof.nominalMismatch(
			typeChecker.GetReturnTypeOfSignature(fromSignatures[0]),
			typeChecker.GetReturnTypeOfSignature(toSignatures[0]),
			seen,
		)
	}
	if predicateGenericReference(typeChecker, from) || predicateGenericReference(typeChecker, to) {
		return to
	}
	for _, property := range typeChecker.GetPropertiesOfType(to) {
		if property.Flags()&ast.SymbolFlagsMethod != 0 {
			continue
		}
		inside := typeChecker.GetPropertyOfType(from, property.Name())
		if inside == nil {
			continue
		}
		source, target := typeChecker.GetTypeOfSymbol(inside), typeChecker.GetTypeOfSymbol(property)
		if found := proof.nominalMismatch(source, target, seen); found != nil {
			return found
		}
		if !typeChecker.IsReadonlySymbol(property) {
			if found := proof.nominalMismatch(target, source, seen); found != nil {
				return found
			}
		}
	}
	return nil
}

// predicateGenericReference reports whether a type is a reference with type arguments: an array, a tuple, or
// an instance of a generic interface, whose arguments stage 0 compares by container and this doesn't.
func predicateGenericReference(typeChecker *checker.Checker, proven *checker.Type) bool {
	return proven.Flags()&checker.TypeFlagsObject != 0 &&
		proven.ObjectFlags()&checker.ObjectFlagsReference != 0 &&
		len(typeChecker.GetTypeArguments(proven)) > 0
}

// nominalAncestor reports whether source is an instance of target's class or a subclass of it, with the same
// type arguments. A generic class's bases are walked by stage 0 with its arguments put in, which needs the
// class's declaration, so here a generic class has no ancestors and fails closed.
func (proof *noTypePredicateFlowProof) nominalAncestor(
	source, target *checker.Type,
	seen map[[2]*checker.Type]bool,
) bool {
	typeChecker := proof.ruleContext.TypeChecker
	resolved := source
	if source.Flags()&checker.TypeFlagsTypeParameter != 0 {
		if constraint := typeChecker.GetBaseConstraintOfType(source); constraint != nil {
			resolved = constraint
		}
	}
	if !isClassInstance(resolved) {
		return false
	}
	if resolved.Symbol() == target.Symbol() {
		from, to := typeChecker.GetTypeArguments(resolved), typeChecker.GetTypeArguments(target)
		if len(from) != len(to) {
			return false
		}
		for index := range from {
			if !checker.CheckerIsTypeIdenticalTo(typeChecker, from[index], to[index]) ||
				predicateHoldsEnum(from[index]) ||
				predicateHoldsEnum(to[index]) ||
				proof.nominalMismatch(from[index], to[index], seen) != nil ||
				proof.nominalMismatch(to[index], from[index], seen) != nil {
				return false
			}
		}
		return true
	}
	if len(typeChecker.GetTypeArguments(resolved)) > 0 {
		return false
	}
	classType := resolved
	if resolved.ObjectFlags()&checker.ObjectFlagsReference != 0 && resolved.Target() != nil {
		classType = resolved.Target()
	}
	for _, base := range typeChecker.GetBaseTypes(classType) {
		if proof.nominalAncestor(base, target, seen) {
			return true
		}
	}
	return false
}

// predicateHoldsEnum reports whether a type is an enum's or a union holding one, whose assignability stage 0
// judges by the enum's identity.
func predicateHoldsEnum(proven *checker.Type) bool {
	members := []*checker.Type{proven}
	if proven.Flags()&checker.TypeFlagsUnion != 0 {
		members = proven.Types()
	}
	for _, member := range members {
		if member.Flags()&checker.TypeFlagsEnumLike != 0 {
			return true
		}
	}
	return false
}

// isClassInstance is the instance side of a class, generic or not.
func isClassInstance(proven *checker.Type) bool {
	if proven.Flags()&checker.TypeFlagsObject == 0 {
		return false
	}
	if proven.ObjectFlags()&checker.ObjectFlagsClass != 0 {
		return true
	}
	return proven.ObjectFlags()&checker.ObjectFlagsReference != 0 &&
		proven.Target() != nil &&
		proven.Target().ObjectFlags()&checker.ObjectFlagsClass != 0
}

// sameClaim reports whether what the true returns narrow to, together, is the claim: identical to it, or identical
// once readonly is erased on both sides (sameWithoutReadonly).
func (proof *noTypePredicateFlowProof) sameClaim(proven, claimed *checker.Type) bool {
	return checker.CheckerIsTypeIdenticalTo(proof.ruleContext.TypeChecker, proven, claimed) ||
		proof.sameWithoutReadonly(proven, claimed, map[[2]*checker.Type]bool{})
}

// withinClaim reports whether what one true return narrows to lies inside the claim: assignable to it with no
// nominal mismatch, or, member by member, assignable so or identical to a member of the claim, or the claim itself,
// once readonly is erased (sameWithoutReadonly).
func (proof *noTypePredicateFlowProof) withinClaim(narrowed, claimed *checker.Type) bool {
	typeChecker := proof.ruleContext.TypeChecker
	inside := func(member *checker.Type) bool {
		return typeChecker.IsTypeAssignableTo(member, claimed) &&
			proof.nominalMismatch(member, claimed, map[[2]*checker.Type]bool{}) == nil
	}
	if inside(narrowed) {
		return true
	}
	claims := []*checker.Type{claimed}
	if claimed.Flags()&checker.TypeFlagsUnion != 0 {
		claims = append(claims, claimed.Types()...)
	}
	members := []*checker.Type{narrowed}
	if narrowed.Flags()&checker.TypeFlagsUnion != 0 {
		members = narrowed.Types()
	}
	for _, member := range members {
		if inside(member) {
			continue
		}
		matched := false
		for _, claim := range claims {
			matched = matched || proof.sameWithoutReadonly(member, claim, map[[2]*checker.Type]bool{})
		}
		if !matched {
			return false
		}
	}
	return true
}

// sameWithoutReadonly reports whether two types are identical once every readonly modifier on arrays, tuples and
// properties is erased on both sides (Adamic.md#narrowing.proven-predicates, amended on #m9vy9pw). Readonly limits
// what a holder may write, never which values belong, so `readonly unknown[]` and `unknown[]` hold the same values.
// Nothing else erases: a wider element type, an optional property, an index signature's readonly and a class's
// nominal identity stay exact, so a type this doesn't walk into, a union, an intersection, an array, a tuple or a
// plain object type, must be identical with no nominal mismatch either way.
//
// Mutates: visiting holds the pairs under comparison, each marked going in and deleted coming out, so a recursive
// type compared with itself is taken as the same where it comes back, and the caller's set comes back as it went in.
func (proof *noTypePredicateFlowProof) sameWithoutReadonly(
	left, right *checker.Type,
	visiting map[[2]*checker.Type]bool,
) bool {
	if left == right {
		return true
	}
	pair := [2]*checker.Type{left, right}
	if visiting[pair] {
		return true
	}
	visiting[pair] = true
	defer delete(visiting, pair)
	typeChecker := proof.ruleContext.TypeChecker
	combined := checker.TypeFlagsUnion | checker.TypeFlagsIntersection
	if left.Flags()&combined != 0 || right.Flags()&combined != 0 {
		return left.Flags()&combined == right.Flags()&combined &&
			proof.everyMemberMatches(left.Types(), right.Types(), visiting) &&
			proof.everyMemberMatches(right.Types(), left.Types(), visiting)
	}
	if typeChecker.IsArrayType(left) && typeChecker.IsArrayType(right) {
		return proof.sameWithoutReadonly(
			typeChecker.GetTypeArguments(left)[0],
			typeChecker.GetTypeArguments(right)[0],
			visiting,
		)
	}
	if checker.IsTupleType(left) && checker.IsTupleType(right) {
		leftFlags := left.Target().AsTupleType().ElementFlags()
		rightFlags := right.Target().AsTupleType().ElementFlags()
		leftElements, rightElements := typeChecker.GetTypeArguments(left), typeChecker.GetTypeArguments(right)
		if len(leftFlags) != len(rightFlags) ||
			len(leftElements) < len(leftFlags) ||
			len(rightElements) < len(rightFlags) {
			return false
		}
		for index := range leftFlags {
			if leftFlags[index] != rightFlags[index] ||
				!proof.sameWithoutReadonly(leftElements[index], rightElements[index], visiting) {
				return false
			}
		}
		return true
	}
	if proof.plainObject(left) && proof.plainObject(right) {
		leftProperties := typeChecker.GetPropertiesOfType(left)
		if len(leftProperties) != len(typeChecker.GetPropertiesOfType(right)) {
			return false
		}
		for _, property := range leftProperties {
			other := typeChecker.GetPropertyOfType(right, property.Name())
			if other == nil ||
				property.Flags()&ast.SymbolFlagsOptional != other.Flags()&ast.SymbolFlagsOptional ||
				!proof.sameWithoutReadonly(
					typeChecker.GetTypeOfSymbol(property),
					typeChecker.GetTypeOfSymbol(other),
					visiting,
				) {
				return false
			}
		}
		return true
	}
	return checker.CheckerIsTypeIdenticalTo(typeChecker, left, right) &&
		proof.nominalMismatch(left, right, map[[2]*checker.Type]bool{}) == nil &&
		proof.nominalMismatch(right, left, map[[2]*checker.Type]bool{}) == nil
}

// everyMemberMatches reports whether each of members is the same as one of others once readonly is erased
// (sameWithoutReadonly).
//
// Mutates: visiting as sameWithoutReadonly's.
func (proof *noTypePredicateFlowProof) everyMemberMatches(
	members, others []*checker.Type,
	visiting map[[2]*checker.Type]bool,
) bool {
	for _, member := range members {
		matched := false
		for _, other := range others {
			if proof.sameWithoutReadonly(member, other, visiting) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

// plainObject reports whether a type is an object type sameWithoutReadonly compares by its properties alone: not an
// array, a tuple, a class instance or a generic interface's instantiation, with no call or construct signature and
// no index signature.
func (proof *noTypePredicateFlowProof) plainObject(proven *checker.Type) bool {
	typeChecker := proof.ruleContext.TypeChecker
	return proven.Flags()&checker.TypeFlagsObject != 0 &&
		!typeChecker.IsArrayType(proven) &&
		!checker.IsTupleType(proven) &&
		!isClassInstance(proven) &&
		!predicateGenericReference(typeChecker, proven) &&
		len(typeChecker.GetSignaturesOfType(proven, checker.SignatureKindCall)) == 0 &&
		len(typeChecker.GetSignaturesOfType(proven, checker.SignatureKindConstruct)) == 0 &&
		len(typeChecker.GetIndexInfosOfType(proven)) == 0
}

// mutableArrays is a claim with each read-only array among its members, `readonly T[]`, read as `T[]`, which holds
// the same values. The false side narrows the claim along the tests, and the checker never takes a read-only array
// out by `Array.isArray`, whose `any[]` it is no subtype of, though the runtime answer rules it out as surely as a
// mutable one.
func (proof *noTypePredicateFlowProof) mutableArrays(claimed *checker.Type) *checker.Type {
	typeChecker := proof.ruleContext.TypeChecker
	globals := checker.GlobalsOfChecker(typeChecker)
	array, readonlyArray := globals.Get("Array"), globals.Get("ReadonlyArray")
	if array == nil || readonlyArray == nil {
		return claimed
	}
	mutable := checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, array)
	readonly := checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, readonlyArray)
	if len(typeChecker.GetTypeArguments(mutable)) != 1 {
		return claimed
	}
	members := []*checker.Type{claimed}
	if claimed.Flags()&checker.TypeFlagsUnion != 0 {
		members = claimed.Types()
	}
	read := make([]*checker.Type, len(members))
	changed := false
	for index, member := range members {
		read[index] = member
		if member.Flags()&checker.TypeFlagsObject != 0 &&
			member.ObjectFlags()&checker.ObjectFlagsReference != 0 &&
			member.Target() == readonly &&
			len(typeChecker.GetTypeArguments(member)) != 0 {
			read[index] = checker.CheckerInstantiateType(typeChecker, mutable, checker.NewTypeMapper(
				typeChecker.GetTypeArguments(mutable),
				typeChecker.GetTypeArguments(member)[:1],
			))
			changed = true
		}
	}
	if !changed {
		return claimed
	}
	return typeChecker.GetUnionType(read)
}

// withoutNoInfer is T for a NoInfer<T>, and any other type as it is. The checker holds NoInfer<T> as a
// substitution type whose constraint is unknown, and types every use of it as T.
func withoutNoInfer(proven *checker.Type) *checker.Type {
	unwrapped := proven
	for unwrapped.Flags()&checker.TypeFlagsSubstitution != 0 &&
		unwrapped.AsSubstitutionType().SubstConstraint().Flags()&checker.TypeFlagsUnknown != 0 {
		unwrapped = unwrapped.AsSubstitutionType().BaseType()
	}
	return unwrapped
}

// predicateSymbol is what a name refers to, through an import to what it imports where it has no value
// meaning of its own, and an exported declaration as its export symbol, so one declaration is one symbol.
func predicateSymbol(typeChecker *checker.Checker, node *ast.Node) *ast.Symbol {
	symbol := typeChecker.GetSymbolAtLocation(node)
	if symbol == nil {
		return nil
	}
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 &&
		(symbol.Flags()&ast.SymbolFlagsValue == 0 || ast.IsPartOfTypeNode(node)) {
		symbol = typeChecker.GetAliasedSymbol(symbol)
	}
	return typeChecker.GetExportSymbolOfSymbol(symbol)
}

// predicateValueSymbol is the symbol an identifier reads or writes as a value, as predicateSymbol gives it. A
// shorthand property's name is the property to GetSymbolAtLocation, so `{ x }` and `({ x } = other)` are
// resolved to the variable they read and write.
func predicateValueSymbol(typeChecker *checker.Checker, node *ast.Node) *ast.Symbol {
	if parent := node.Parent; parent == nil ||
		parent.Kind != ast.KindShorthandPropertyAssignment ||
		parent.Name() != node {
		return predicateSymbol(typeChecker, node)
	}
	symbol := typeChecker.GetShorthandAssignmentValueSymbol(node.Parent)
	if symbol == nil {
		return nil
	}
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 &&
		(symbol.Flags()&ast.SymbolFlagsValue == 0 || ast.IsPartOfTypeNode(node)) {
		symbol = typeChecker.GetAliasedSymbol(symbol)
	}
	return typeChecker.GetExportSymbolOfSymbol(symbol)
}

// predicateTrueType is the checker's `true` literal, the claim of `asserts condition`, or nil if the checker's
// boolean were ever built otherwise, which refuses.
func predicateTrueType(typeChecker *checker.Checker) *checker.Type {
	for _, member := range typeChecker.GetBooleanType().Types() {
		if value, isBoolean := member.AsLiteralType().Value().(bool); isBoolean && value {
			return member
		}
	}
	return nil
}
