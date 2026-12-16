package adamic

import (
	"errors"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * A recursive union proved by recursion (Adamic.md#narrowing.recursive-predicate, #fx409cc 3.2).
 *
 *     valid:   type LiteralType = string | number | boolean | null | readonly LiteralType[];
 *              function isLiteral(value: unknown): value is LiteralType {
 *                  if (value === null || typeof value === 'string' || typeof value === 'number' ||
 *                      typeof value === 'boolean') { return true; }
 *                  return Array.isArray(value) && value.every(isLiteral);
 *              }
 *
 * A return of `Array.isArray(value) && value.every(<this predicate>)` proves the claim's array member by induction on
 * depth: true, every element answered true, so each is a value of the claim and the array is its array member; false,
 * some element answered false, so it isn't, and the array is no value of that member. A cyclic array recurses until
 * the stack throws, a loud stop rather than a lie. It holds when:
 *
 *   - `Array.isArray` is the built-in predicate the proof trusts, on the unchanged parameter;
 *   - `every` is the default library's, of Array or ReadonlyArray, read off the unchanged parameter with no optional
 *     chain. An overload a program merges into Array makes `Array.isArray`'s receiver the program's too, which the
 *     trust refuses, and one merged into ReadonlyArray is never the one a call resolves to, since lib's overload that
 *     takes any callback is tried before it, so the symbol is the whole test. Its honesty is the guard's:
 *     adamic/no-instanceof-redefinition reports an `every` written onto Array.prototype or onto an array, and one a
 *     class extending Array defines;
 *   - its one argument is the predicate itself, by symbol: a function declaration's name nothing in its file writes, or
 *     the `const` the function is bound to. A call to any other function, a mutual recursion among them, refuses;
 *   - the claim's array of itself, an array whose element type is the claim, is `readonly`. A writable one would let
 *     the narrowed view write a value of the claim into an array another view holds at a narrower element type. Any
 *     other array member is no value the induction proves, so the true side never makes it and the false side keeps
 *     it, and the predicate is reported unless the rest of the body proves it.
 *
 * The true side is that array member. The false side, from the claim, is what `Array.isArray`'s false side leaves,
 * with its true side less the array member, which the induction rules out, and must hold nothing. Anything else
 * the true side of `Array.isArray` leaves, an object made an array by intersection, stays and refuses.
 *
 * A `for...of` over the array testing each element is the alternative spelling Adamic names, and needs no guard; the
 * proof refuses a loop today, so it is reported.
 */

// recursiveReturn is the `Array.isArray` call and the `every` call when a return's value is
// `Array.isArray(value) && value.every(<this predicate>)` as recursiveEvery and the trusted built-in predicate read it,
// and nils otherwise.
func (proof *noTypePredicateFlowProof) recursiveReturn(expression *ast.Node) (*ast.Node, *ast.Node) {
	if expression.Kind != ast.KindBinaryExpression ||
		expression.AsBinaryExpression().OperatorToken.Kind != ast.KindAmpersandAmpersandToken {
		return nil, nil
	}
	// The left is any built-in predicate the proof trusts on the parameter, and only `Array.isArray` leaves a value
	// whose `every` is lib's Array's: after `ArrayBuffer.isView` or `Error.isError`, recursiveEvery refuses the call.
	isArray := ast.SkipParentheses(expression.AsBinaryExpression().Left)
	every := ast.SkipParentheses(expression.AsBinaryExpression().Right)
	if !proof.recursiveEvery(every) || !proof.builtinPredicate(isArray) {
		return nil, nil
	}
	return isArray, every
}

// recursiveEvery reports whether call is `value.every(<this predicate>)`: lib's `every` (predicateArrayEvery) read off
// the unchanged parameter with no optional chain, handed the predicate itself (recursiveSelf) and nothing else.
func (proof *noTypePredicateFlowProof) recursiveEvery(call *ast.Node) bool {
	typeChecker := proof.ruleContext.TypeChecker
	if call.Kind != ast.KindCallExpression || call.Flags&ast.NodeFlagsOptionalChain != 0 {
		return false
	}
	callee := ast.SkipParentheses(call.AsCallExpression().Expression)
	arguments := call.AsCallExpression().Arguments.Nodes
	if callee.Kind != ast.KindPropertyAccessExpression ||
		!proof.reference(ast.SkipParentheses(callee.Expression())) ||
		len(arguments) != 1 ||
		!proof.recursiveSelf(ast.SkipParentheses(arguments[0])) ||
		proof.trustsBuiltin.arrayEvery == nil ||
		!proof.trustsBuiltin.arrayEvery(typeChecker.GetSymbolAtLocation(callee.Name())) {
		return false
	}
	return true
}

// recursiveSelf reports whether written names the function this proof judges, by symbol: a function declaration's
// name, when nothing in its file writes the name, or a `const` bound to the function, past parentheses.
func (proof *noTypePredicateFlowProof) recursiveSelf(written *ast.Node) bool {
	typeChecker := proof.ruleContext.TypeChecker
	if written.Kind != ast.KindIdentifier {
		return false
	}
	symbol := typeChecker.GetSymbolAtLocation(written)
	if symbol == nil {
		return false
	}
	function := proof.function
	if function.Kind == ast.KindFunctionDeclaration {
		if function.Name() == nil || typeChecker.GetSymbolAtLocation(function.Name()) != symbol {
			return false
		}
		return !recursiveNameWritten(typeChecker, ast.GetSourceFileOfNode(function).AsNode(), symbol)
	}
	holder := function.Parent
	for holder != nil && holder.Kind == ast.KindParenthesizedExpression {
		holder = holder.Parent
	}
	return holder != nil &&
		holder.Kind == ast.KindVariableDeclaration &&
		ast.IsVarConst(holder) &&
		holder.Name().Kind == ast.KindIdentifier &&
		typeChecker.GetSymbolAtLocation(holder.Name()) == symbol
}

// recursiveNameWritten reports whether anything under node assigns to symbol's name, which a function declaration's
// binding allows within its scope, so a call through it may reach another function.
func recursiveNameWritten(typeChecker *checker.Checker, node *ast.Node, symbol *ast.Symbol) bool {
	written := false
	var visit ast.Visitor
	visit = func(current *ast.Node) bool {
		if current.Kind == ast.KindIdentifier &&
			ast.IsAssignmentTarget(current) &&
			typeChecker.GetSymbolAtLocation(current) == symbol {
			written = true
			return true
		}
		return current.ForEachChild(visit)
	}
	node.ForEachChild(visit)
	return written
}

// recursiveArrayMember is the claim's array member that holds the claim itself, an array whose one type argument is
// the claim, when it is `readonly`, and a refusal otherwise. Any other array member is no business of the induction:
// the true sides never make it, so the union of the true returns proveBody holds identical to the claim misses it, and
// the false side keeps it (returnedRecursive).
func (proof *noTypePredicateFlowProof) recursiveArrayMember() (*checker.Type, error) {
	typeChecker := proof.ruleContext.TypeChecker
	readonlyArray := checker.GlobalsOfChecker(typeChecker).Get("ReadonlyArray")
	for _, member := range hasOwnMembers(proof.target) {
		if !proof.recursiveHoldsClaim(member) {
			continue
		}
		if readonlyArray == nil ||
			member.ObjectFlags()&checker.ObjectFlagsReference == 0 ||
			member.Target() != checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, readonlyArray) {
			return nil, errors.New("the claim's array member " + typeChecker.TypeToString(member) +
				" isn't readonly, so the narrowed view could write into an array another view holds at a narrower " +
				"element type")
		}
		return member, nil
	}
	return nil, errors.New("the claim has no readonly array of itself for the recursion to prove")
}

// recursiveHoldsClaim reports whether member is an array whose one type argument is the claim itself: the claim's
// array member the induction proves, read-only or, as mutableArrays reads it for the false side, not.
func (proof *noTypePredicateFlowProof) recursiveHoldsClaim(member *checker.Type) bool {
	typeChecker := proof.ruleContext.TypeChecker
	if !checker.CheckerIsArrayOrTupleType(typeChecker, member) {
		return false
	}
	arguments := typeChecker.GetTypeArguments(member)
	return len(arguments) == 1 && checker.CheckerIsTypeIdenticalTo(typeChecker, arguments[0], proof.target)
}

// returnedRecursive proves a return of `Array.isArray(value) && value.every(<this predicate>)` (recursiveReturn), on
// each path both ways: the true side is the claim's readonly array member, by induction, and the false side, from the
// claim, joins `Array.isArray`'s false side to its true side less the arrays of the claim, and must hold nothing.
func (proof *noTypePredicateFlowProof) returnedRecursive(isArray *ast.Node, paths []predicateFlowPath) error {
	typeChecker := proof.ruleContext.TypeChecker
	arrayMember, refusal := proof.recursiveArrayMember()
	if refusal != nil {
		return refusal
	}
	claimed := proof.mutableArrays(proof.target)
	for _, path := range paths {
		proof.trueTypes = append(proof.trueTypes, arrayMember)
		remaining := []*checker.Type{proof.narrowed(predicateBranch(path, isArray, false), claimed)}
		for _, member := range hasOwnMembers(proof.narrowed(predicateBranch(path, isArray, true), claimed)) {
			if !proof.recursiveHoldsClaim(member) {
				remaining = append(remaining, member)
			}
		}
		if proof.mayHold(typeChecker.GetUnionType(remaining)) {
			return errors.New("false return can still contain " + typeChecker.TypeToString(proof.target))
		}
	}
	return nil
}

// predicateArrayEvery reports whether symbol is the default library's `every` of Array or ReadonlyArray, as any
// array's instantiation of it: a method of that name with a declaration in one of those interfaces in a default
// library. An overload a program merges in beside it keeps it lib's, since a write to it is still a write to every
// array's answer.
func predicateArrayEvery(program rule.Program, symbol *ast.Symbol) bool {
	if symbol == nil || symbol.Name() != "every" {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		holder := declaration.Parent
		if declaration.Kind != ast.KindMethodSignature || holder == nil ||
			holder.Kind != ast.KindInterfaceDeclaration || holder.Name() == nil {
			continue
		}
		name := holder.Name().Text()
		file := ast.GetSourceFileOfNode(declaration)
		if (name == "Array" || name == "ReadonlyArray") &&
			file != nil &&
			rule.IsSourceFileDefaultLibrary(program, file) {
			return true
		}
	}
	return false
}
