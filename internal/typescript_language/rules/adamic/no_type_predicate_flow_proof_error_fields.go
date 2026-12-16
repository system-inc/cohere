package adamic

import (
	"errors"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

/*
 * `Error.isError` and each optional field a claim adds to Error, tested in its own branch (#fx409cc, 3.3).
 *
 *     valid:   interface CodedErrorInterface extends Error { code?: string }
 *              function isCodedError(value: unknown): value is CodedErrorInterface {
 *                  return Error.isError(value) && (!('code' in value) || typeof value.code === 'string');
 *              }
 *
 * `Error.isError` is a built-in predicate (predicateBuiltinPredicates), so on its own it proves `value is Error`. A
 * claim that adds fields to Error is proven when the brand is joined by `&&` to one test per added field, and:
 *
 *   - the claim is an object type, not a union, with no index or call signature, assignable to the brand's Error;
 *   - every member it shares with Error has Error's type and optionality, untested;
 *   - every member it adds is optional, and tested by exactly one branch, a `||` of tests on that field alone;
 *   - each test is one the proof accepts on its own: `!('code' in value)`, which is true when the field is absent;
 *     `value.code === undefined` or `=== null`, read as a value of that type, an absent field reading undefined; and
 *     `typeof value.code === 'string'` with a primitive's name, `object` and `function` aside, read as that type;
 *   - the branch accepts an absent field, by `in` or by `=== undefined`, and the types it accepts make exactly the
 *     field's declared type, read as checker.CheckerGetNonMissingTypeOfSymbol reads it: with undefined under
 *     exactOptionalPropertyTypes off, and without it under the option, where a present undefined isn't the type.
 *
 * Then the true side is the claim: the brand proves Error, and each branch proves its field absent or of its type. The
 * false side holds nothing: the brand's false side is the checker's, and a branch answers false only for a field
 * present with a value its type rules out, so the value is no value of the claim. A test on a field the claim doesn't
 * add, a member left untested, a required member, or a branch whose types miss or widen the field's, refuses.
 */

// errorFieldTest is one branch of a field test: the field's name, whether a branch answers true for it absent, and
// the types of the present values it answers true for.
type errorFieldTest struct {
	key    string
	absent bool
	types  []*checker.Type
}

// errorFieldsReturn is the brand call and the field tests, in order, when a return's value is `Error.isError(value)`
// joined by `&&` to one or more field tests (errorFieldBranch), and nils otherwise.
func (proof *noTypePredicateFlowProof) errorFieldsReturn(expression *ast.Node) (*ast.Node, []errorFieldTest) {
	var fields []errorFieldTest
	node := expression
	for node.Kind == ast.KindBinaryExpression &&
		node.AsBinaryExpression().OperatorToken.Kind == ast.KindAmpersandAmpersandToken {
		field, ok := proof.errorFieldBranch(node.AsBinaryExpression().Right)
		if !ok {
			return nil, nil
		}
		fields = append([]errorFieldTest{field}, fields...)
		node = ast.SkipParentheses(node.AsBinaryExpression().Left)
	}
	if len(fields) == 0 || !proof.errorBrand(node) {
		return nil, nil
	}
	return node, fields
}

// errorBrand reports whether node is the default library's `Error.isError` on the unchanged parameter, a built-in
// predicate the proof trusts (builtinPredicate), named isError by the member the checker resolves.
func (proof *noTypePredicateFlowProof) errorBrand(node *ast.Node) bool {
	if node.Kind != ast.KindCallExpression {
		return false
	}
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression {
		return false
	}
	member := proof.ruleContext.TypeChecker.GetSymbolAtLocation(callee.Name())
	return member != nil && member.Name() == "isError" && proof.builtinPredicate(node)
}

// errorFieldBranch reads a field test: a `||` of tests on one field of the parameter, each errorFieldDisjunct.
func (proof *noTypePredicateFlowProof) errorFieldBranch(written *ast.Node) (errorFieldTest, bool) {
	field := errorFieldTest{}
	var read func(node *ast.Node) bool
	read = func(written *ast.Node) bool {
		node := ast.SkipParentheses(written)
		if node.Kind == ast.KindBinaryExpression &&
			node.AsBinaryExpression().OperatorToken.Kind == ast.KindBarBarToken {
			return read(node.AsBinaryExpression().Left) && read(node.AsBinaryExpression().Right)
		}
		key, absent, accepted := proof.errorFieldDisjunct(node)
		if key == "" || (field.key != "" && key != field.key) {
			return false
		}
		field.key = key
		if absent {
			field.absent = true
		} else {
			field.types = append(field.types, accepted)
		}
		return true
	}
	if !read(written) {
		return errorFieldTest{}, false
	}
	return field, true
}

// errorFieldDisjunct reads one test on a field of the parameter: its field's name, and either that it answers true
// for the field absent, `!('code' in value)`, or the type of the present values it answers true for. An empty name
// when it is no such test.
func (proof *noTypePredicateFlowProof) errorFieldDisjunct(node *ast.Node) (string, bool, *checker.Type) {
	typeChecker := proof.ruleContext.TypeChecker
	if node.Kind == ast.KindPrefixUnaryExpression &&
		node.AsPrefixUnaryExpression().Operator == ast.KindExclamationToken {
		operand := ast.SkipParentheses(node.AsPrefixUnaryExpression().Operand)
		if operand.Kind != ast.KindBinaryExpression ||
			operand.AsBinaryExpression().OperatorToken.Kind != ast.KindInKeyword {
			return "", false, nil
		}
		key := ast.SkipParentheses(operand.AsBinaryExpression().Left)
		if key.Kind != ast.KindStringLiteral ||
			!proof.reference(ast.SkipParentheses(operand.AsBinaryExpression().Right)) {
			return "", false, nil
		}
		return key.Text(), true, nil
	}
	if node.Kind != ast.KindBinaryExpression ||
		node.AsBinaryExpression().OperatorToken.Kind != ast.KindEqualsEqualsEqualsToken {
		return "", false, nil
	}
	binary := node.AsBinaryExpression()
	for _, sides := range [][2]*ast.Node{{binary.Left, binary.Right}, {binary.Right, binary.Left}} {
		value, far := ast.SkipParentheses(sides[0]), ast.SkipParentheses(sides[1])
		if key := proof.errorFieldRead(value); key != "" {
			switch {
			case far.Kind == ast.KindNullKeyword:
				return key, false, typeChecker.GetNullType()
			case far.Kind == ast.KindIdentifier && proof.literal(far):
				return key, false, typeChecker.GetUndefinedType()
			}
			return "", false, nil
		}
		if value.Kind == ast.KindTypeOfExpression && far.Kind == ast.KindStringLiteral {
			key := proof.errorFieldRead(ast.SkipParentheses(value.AsTypeOfExpression().Expression))
			if key == "" {
				return "", false, nil
			}
			switch far.Text() {
			case "string":
				return key, false, typeChecker.GetStringType()
			case "number":
				return key, false, typeChecker.GetNumberType()
			case "boolean":
				return key, false, typeChecker.GetBooleanType()
			case "bigint":
				return key, false, typeChecker.GetBigIntType()
			case "symbol":
				return key, false, typeChecker.GetESSymbolType()
			}
			return "", false, nil
		}
	}
	return "", false, nil
}

// errorFieldRead is the field's name when node reads a field off the unchanged parameter by name, `value.code`, with
// no optional chain, and "" otherwise.
func (proof *noTypePredicateFlowProof) errorFieldRead(node *ast.Node) string {
	if node.Kind != ast.KindPropertyAccessExpression ||
		node.Flags&ast.NodeFlagsOptionalChain != 0 ||
		!proof.reference(ast.SkipParentheses(node.AsPropertyAccessExpression().Expression)) {
		return ""
	}
	name := node.AsPropertyAccessExpression().Name()
	if name.Kind != ast.KindIdentifier {
		return ""
	}
	return name.Text()
}

// errorFieldsRefusal is why the claim isn't the brand's Error with fields tests prove, or nil when it is.
func (proof *noTypePredicateFlowProof) errorFieldsRefusal(brand *ast.Node, fields []errorFieldTest) error {
	typeChecker := proof.ruleContext.TypeChecker
	claim := typeChecker.GetTypePredicateOfSignature(typeChecker.GetResolvedSignature(brand))
	if claim == nil || claim.Type() == nil {
		return errors.New("`Error.isError` has no claim to build on")
	}
	errorType := claim.Type()
	target := proof.target
	if target.Flags()&checker.TypeFlagsUnion != 0 || target.Flags()&checker.TypeFlagsObject == 0 &&
		target.Flags()&checker.TypeFlagsIntersection == 0 {
		return errors.New("the claim isn't one object type that adds fields to Error")
	}
	if len(typeChecker.GetIndexInfosOfType(target)) != 0 ||
		len(typeChecker.GetSignaturesOfType(target, checker.SignatureKindCall)) != 0 ||
		len(typeChecker.GetSignaturesOfType(target, checker.SignatureKindConstruct)) != 0 ||
		!typeChecker.IsTypeAssignableTo(target, errorType) {
		return errors.New(
			"the claim isn't Error with fields added: it has a signature, or it isn't assignable to Error",
		)
	}
	tested := map[string]errorFieldTest{}
	for _, field := range fields {
		if _, twice := tested[field.key]; twice {
			return errors.New("`" + field.key + "` is tested in more than one branch")
		}
		tested[field.key] = field
	}
	for _, property := range typeChecker.GetPropertiesOfType(target) {
		name := property.Name()
		field, isTested := tested[name]
		delete(tested, name)
		if shared := typeChecker.GetPropertyOfType(errorType, name); shared != nil {
			if isTested ||
				property.Flags()&ast.SymbolFlagsOptional != shared.Flags()&ast.SymbolFlagsOptional ||
				!checker.CheckerIsTypeIdenticalTo(typeChecker,
					typeChecker.GetTypeOfSymbol(property), typeChecker.GetTypeOfSymbol(shared)) {
				return errors.New("`" + name + "` is Error's own member, and the claim changes or tests it")
			}
			continue
		}
		if property.Flags()&ast.SymbolFlagsOptional == 0 {
			return errors.New("`" + name + "` is a member the claim adds to Error, and it isn't optional")
		}
		if isTested {
			declared := checker.CheckerGetNonMissingTypeOfSymbol(typeChecker, property)
			accepted := typeChecker.GetUnionType(field.types)
			absent := field.absent
			for _, each := range field.types {
				absent = absent || each == typeChecker.GetUndefinedType()
			}
			if !absent || !checker.CheckerIsTypeIdenticalTo(typeChecker, accepted, declared) {
				return errors.New("`" + name + "` is tested as " + typeChecker.TypeToString(accepted) +
					", which isn't its declared " + typeChecker.TypeToString(declared) + " with the field absent")
			}
			continue
		}
		return errors.New("`" + name + "` is a member the claim adds to Error, and no branch tests it")
	}
	for _, field := range fields {
		if _, left := tested[field.key]; left {
			return errors.New("`" + field.key + "` is tested, and the claim doesn't add it to Error")
		}
	}
	return nil
}

// returnedErrorFields proves a return whose value is the brand joined to field tests (errorFieldsReturn), on each path
// both ways: the true side is the claim, once errorFieldsRefusal holds. The false side holds nothing: the brand's
// false side, from a claim assignable to its Error, is never, and a branch answering false rules its field's value
// out of the claim.
func (proof *noTypePredicateFlowProof) returnedErrorFields(
	brand *ast.Node,
	fields []errorFieldTest,
	paths []predicateFlowPath,
) error {
	if refusal := proof.errorFieldsRefusal(brand, fields); refusal != nil {
		return refusal
	}
	for range paths {
		proof.trueTypes = append(proof.trueTypes, proof.target)
	}
	return nil
}
