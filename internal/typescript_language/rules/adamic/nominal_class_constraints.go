package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
	"github.com/system-inc/cohere/policy"
)

// The constraint findings' messages, beside the rule's others in `policy/messages/typescript/nominal-class.json`.
var (
	nominalClassConstraintNotAnInstanceText = policy.MessageOf(
		"adamic/nominal-class",
		"constraintNotAnInstance",
	)
	nominalClassConstraintTypeArgumentsDifferText = policy.MessageOf(
		"adamic/nominal-class",
		"constraintTypeArgumentsDiffer",
	)
)

// constraintSite is one inferred type argument of a call, paired with its type parameter's constraint as the call
// instantiates it: the site walked, and the parameter it names.
type constraintSite struct {
	site          flow.Site
	typeParameter *checker.Type
}

/*
 * constraintSites are a call's type arguments, each against its type parameter's constraint (#gd0ytqw).
 *
 *     function f<T extends Box<Animal>>(value: T): void {}
 *     f(dogBox);    T is inferred as Box<Dog>, which the constraint Box<Animal> accepts by shape
 *
 * The argument flows into `value: T`, and T is Box<Dog>, so the plain site pairs Box<Dog> with Box<Dog> and has
 * nothing to say; the comparison a parameter typed Box<Animal> would make has moved into the constraint, and the
 * body reads the value as a Box<Animal>. So the constraint is judged as that parameter is: the checker's resolved
 * signature for the call is the generic one instantiated with its type arguments, inferred or written, its mapper
 * takes each type parameter to its argument, and the constraint, instantiated by the same mapper as tsc's own
 * checkTypeArguments does, is the target. A function's, a method's, an arrow's and a class's constructor's type
 * parameters are all the resolved signature's target's. A written `f<Box<Dog>>(dogBox)` is the same hole, the
 * argument meeting a parameter of its own type again, so a written type argument is judged too, and its finding sits
 * on it. A type parameter with no constraint, or one whose constraint has no class in it, gives the judge nothing to
 * rule on.
 *
 * Only the type parameters the call itself instantiates are its: the generic signature must be one the callee offers
 * (instantiatesAtTheCall). `new DogHolder()` of a `class DogHolder extends Holder<Box<Dog>>`, or its `super()`,
 * reaches Holder's constructor already instantiated by the heritage clause, so the resolved signature's target is
 * Holder's generic one though nothing at the call chose its arguments, and the call is no site of the constraint.
 */
func constraintSites(typeChecker *checker.Checker, call *ast.Node) []constraintSite {
	signature := typeChecker.GetResolvedSignature(call)
	if signature == nil || signature.Target() == nil || !instantiatesAtTheCall(typeChecker, call, signature.Target()) {
		return nil
	}
	mapper := checker.MapperOfSignature(signature)
	if mapper == nil {
		return nil
	}
	var sites []constraintSite
	for index, typeParameter := range signature.Target().TypeParameters() {
		constraint := typeChecker.GetConstraintOfTypeParameter(typeParameter)
		if constraint == nil {
			continue
		}
		target := checker.CheckerInstantiateType(typeChecker, constraint, mapper)
		source := checker.CheckerInstantiateType(typeChecker, typeParameter, mapper)
		if source == nil || target == nil || source == target {
			continue
		}
		sites = append(sites, constraintSite{
			site: flow.Site{
				Node:   typeArgumentNode(typeChecker, call, index, source),
				Source: source,
				Target: target,
			},
			typeParameter: typeParameter,
		})
	}
	return sites
}

// instantiatesAtTheCall reports whether generic, the resolved signature's target, is one of the signatures the call's
// callee offers, so the call itself chose its type arguments: a call's call signatures, and a `new`'s construct
// signatures, read off the callee's type as the checker reads them to resolve the call. A `super()` call is read
// for call signatures, and the base constructor offers its generic signature only as a construct signature, so a
// `super()` never matches, as it should not: it takes no type arguments, and the base's come from the heritage
// clause.
func instantiatesAtTheCall(typeChecker *checker.Checker, call *ast.Node, generic *checker.Signature) bool {
	kind := checker.SignatureKindCall
	if call.Kind == ast.KindNewExpression {
		kind = checker.SignatureKindConstruct
	}
	callee := typeChecker.GetTypeAtLocation(call.Expression())
	if callee == nil {
		return false
	}
	return slices.Contains(checker.CheckerGetSignaturesOfType(typeChecker, callee, kind), generic)
}

// typeArgumentNode is the node a finding about the call's index-th type argument sits on: the type argument as the
// call writes it, or for an inferred one, the first argument whose type is that type argument, as dogBox is in
// `f(dogBox)`, or else the callee, when the argument was inferred from a part of one.
func typeArgumentNode(typeChecker *checker.Checker, call *ast.Node, index int, typeArgument *checker.Type) *ast.Node {
	if written := call.TypeArguments(); index < len(written) {
		return written[index]
	}
	for _, argument := range call.Arguments() {
		if typeChecker.GetTypeAtLocation(argument) == typeArgument {
			return argument
		}
	}
	return call.Expression()
}
