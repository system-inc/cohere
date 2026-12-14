package adamic

import (
	"errors"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// noTypePredicateInferredJudge proves inferred claims (no_type_predicate_flow_proof_inferred.go), and answers for an
// inferred claim's call whether this file's callee proves its own claim. Each callee's answer is kept, since many
// forwarders call one helper.
type noTypePredicateInferredJudge struct {
	ruleContext rule.Context
	cellProofs  func() *predicateCellProofs
	proven      map[*ast.Node]bool

	// visiting holds the callees whose proof is under way, so a cycle of forwarders proves none of them.
	visiting map[*ast.Node]bool
}

// newNoTypePredicateInferredJudge is a judge for one file, with the cell verifier's fixed point a written callee's
// proof may ask for.
func newNoTypePredicateInferredJudge(
	ruleContext rule.Context,
	cellProofs func() *predicateCellProofs,
) *noTypePredicateInferredJudge {
	return &noTypePredicateInferredJudge{
		ruleContext: ruleContext,
		cellProofs:  cellProofs,
		proven:      map[*ast.Node]bool{},
		visiting:    map[*ast.Node]bool{},
	}
}

// refusal is why the inferred claim of function isn't proven, or nil when it is. claim is the checker's predicate for
// the function's own signature, an identifier claim with a type.
func (judge *noTypePredicateInferredJudge) refusal(function *ast.Node, claim *checker.TypePredicate) error {
	index := int(claim.ParameterIndex())
	if index < 0 || index >= len(function.Parameters()) {
		return errors.New("the predicate must name an unchanged plain parameter")
	}
	parameter := function.Parameters()[index]
	if !ast.IsIdentifier(parameter.Name()) ||
		parameter.AsParameterDeclaration().Initializer != nil ||
		parameter.AsParameterDeclaration().DotDotDotToken != nil {
		return errors.New("the predicate must name an unchanged plain parameter")
	}
	proof := &noTypePredicateFlowProof{
		ruleContext:  judge.ruleContext,
		function:     function,
		parameter:    parameter,
		declared:     judge.ruleContext.TypeChecker.GetTypeAtLocation(parameter.Name()),
		target:       claim.Type(),
		inferred:     true,
		provenCallee: judge.provenCallee,
	}
	return proof.proveParameterAndBody()
}

// provenCallee reports whether this file's function declaration proves the claim it makes: its written predicate by
// units 1 and 2's proof, or the one tsc infers for it by this file's. A `this` claim, an assertion and a callee on a
// cycle of calls back to itself are not proven. A disable never enters it: a body that doesn't prove its claim isn't
// proven, whatever silences the finding on it. It keeps each callee's answer in judge.proven, and marks a callee in
// judge.visiting while its proof is under way.
func (judge *noTypePredicateInferredJudge) provenCallee(declaration *ast.Node) bool {
	if answer, known := judge.proven[declaration]; known {
		return answer
	}
	if judge.visiting[declaration] {
		return false
	}
	judge.visiting[declaration] = true
	answer := judge.proveCallee(declaration)
	delete(judge.visiting, declaration)
	judge.proven[declaration] = answer
	return answer
}

// proveCallee is provenCallee's answer before it is kept.
func (judge *noTypePredicateInferredJudge) proveCallee(declaration *ast.Node) bool {
	if written := declaration.Type(); written != nil {
		if written.Kind != ast.KindTypePredicate ||
			written.AsTypePredicateNode().AssertsModifier != nil ||
			!predicateHasBodyToProve(written) {
			return false
		}
		return predicateRefusal(judge.ruleContext, written, judge.cellProofs) == nil
	}
	if !predicateInferenceCandidate(declaration) {
		return false
	}
	signature := judge.ruleContext.TypeChecker.GetSignatureFromDeclaration(declaration)
	if signature == nil {
		return false
	}
	claim := judge.ruleContext.TypeChecker.GetTypePredicateOfSignature(signature)
	if claim == nil || claim.Kind() != checker.TypePredicateKindIdentifier || claim.Type() == nil {
		return false
	}
	return judge.refusal(declaration, claim) == nil
}
