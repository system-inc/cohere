package adamic

import (
	"errors"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// noTypePredicateInferredJudge proves inferred claims (no_type_predicate_flow_proof_inferred.go), and answers for an
// inferred claim's call whether the callee's claim stands. Each callee's answer is kept, since many forwarders call
// one helper, and so is each other file's cell fixed point.
type noTypePredicateInferredJudge struct {
	ruleContext rule.Context
	cellProofs  func() *predicateCellProofs
	proven      map[*ast.Node]bool

	// programSource and describe read the program the constructor was handed, so the reads show at the rule's call
	// site as ctx.Program handed to it: whether a file is the program's own source, not a declaration file, a
	// default library or an installed package's (predicateProgramSourceFile), and what a signature's declaration is
	// (rule.SignatureDeclarationOf).
	programSource func(file *ast.SourceFile) bool
	describe      func(signature *checker.Signature) rule.SignatureDeclaration

	// trustsBuiltin reads the same program for whether `instanceof` a symbol is a trusted built-in's
	// (predicateBuiltinInstance), and whether a call is to a trusted built-in predicate
	// (predicateBuiltinPredicateCall).
	trustsBuiltin predicateBuiltinTrust

	// otherCells is the cell verifier's fixed point of each other file a callee is proven in, computed the first time
	// one of its predicates is asked.
	otherCells map[*ast.SourceFile]*predicateCellProofs

	// visiting holds the callees whose proof is under way, so a cycle of forwarders proves none of them, across files
	// as within one.
	visiting map[*ast.Node]bool
}

// newNoTypePredicateInferredJudge is a judge for one file, with the program the rule reads and the cell verifier's
// fixed point a written callee's proof in that file may ask for.
func newNoTypePredicateInferredJudge(
	ruleContext rule.Context,
	program rule.Program,
	cellProofs func() *predicateCellProofs,
) *noTypePredicateInferredJudge {
	return &noTypePredicateInferredJudge{
		ruleContext: ruleContext,
		cellProofs:  cellProofs,
		programSource: func(file *ast.SourceFile) bool {
			return program != nil && predicateProgramSourceFile(program, file)
		},
		describe: func(signature *checker.Signature) rule.SignatureDeclaration {
			return rule.SignatureDeclarationOf(program, signature)
		},
		trustsBuiltin: newPredicateBuiltinTrust(ruleContext.TypeChecker, program),
		proven:        map[*ast.Node]bool{},
		otherCells:    map[*ast.SourceFile]*predicateCellProofs{},
		visiting:      map[*ast.Node]bool{},
	}
}

// predicateProgramSourceFile reports whether file is one of the program's own source files: not a declaration file, a
// default library or a file the compiler found by searching node_modules.
func predicateProgramSourceFile(program rule.Program, file *ast.SourceFile) bool {
	return file != nil &&
		!file.IsDeclarationFile &&
		!rule.IsSourceFileDefaultLibrary(program, file) &&
		!program.IsSourceFileFromExternalLibrary(file)
}

// frame is the rule context a proof of a function in file runs in: this run's, with file as its own, so the callee's
// helpers and never-calls are read from its own file as its own run reads them. A proof reports nothing, so a frame
// for another file reports nowhere, and has no file cache.
func (judge *noTypePredicateInferredJudge) frame(file *ast.SourceFile) rule.Context {
	if file == judge.ruleContext.SourceFile {
		return judge.ruleContext
	}
	framed := judge.ruleContext
	framed.SourceFile = file
	framed.Report = func(rule.Diagnostic) {
		// A proof only answers; nothing it finds in another file is this file's finding.
	}
	framed.RecordNote = func(string) {
		// A note belongs to the file the run is walking, not the one a callee is proven in.
	}
	framed.FileCache = nil
	return framed
}

// cells is the cell verifier's fixed point over file's predicates, run the first time it is asked.
func (judge *noTypePredicateInferredJudge) cells(file *ast.SourceFile) func() *predicateCellProofs {
	if file == judge.ruleContext.SourceFile {
		return judge.cellProofs
	}
	return func() *predicateCellProofs {
		if proofs, known := judge.otherCells[file]; known {
			return proofs
		}
		proofs := predicateCellFixedPoint(judge.frame(file), judge.trustsBuiltin)
		judge.otherCells[file] = proofs
		return proofs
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
		ruleContext:   judge.frame(ast.GetSourceFileOfNode(function)),
		function:      function,
		parameter:     parameter,
		declared:      judge.ruleContext.TypeChecker.GetTypeAtLocation(parameter.Name()),
		target:        claim.Type(),
		inferred:      true,
		trustsCallee:  judge.trustsCallee,
		trustsBuiltin: judge.trustsBuiltin,
	}
	return proof.proveParameterAndBody()
}

// trustsCallee reports whether an inferred claim's call to a predicate counts as proof, by what the call reaches:
//
//   - a function declaration of the program, named bare or through a namespace, whose claim the gate proves on its
//     body, in its own file's frame, wherever that file is and whatever settings it has (programFunction,
//     provenCallee);
//   - a `value is T` claim in a type position of the program's own source, a function type, an interface's or a
//     type literal's method or call signature, or an abstract method, which stands as the type position's silence
//     stands, on every producer of the type judged where it is written (Adamic.md#narrowing.claim-without-body);
//   - nothing else: a concrete method, whose overrides are producers no proof here closes over, an overload, and any
//     declaration in a declaration file, a default library or an installed package.
func (judge *noTypePredicateInferredJudge) trustsCallee(call *ast.Node) bool {
	callee := ast.SkipParentheses(call.AsCallExpression().Expression)
	if declaration := judge.programFunction(callee); declaration != nil {
		return judge.provenCallee(declaration)
	}
	described := judge.describe(judge.ruleContext.TypeChecker.GetResolvedSignature(call))
	if !described.InProgramSource {
		return false
	}
	switch described.Kind {
	case ast.KindFunctionType, ast.KindMethodSignature, ast.KindCallSignature:
		return true
	case ast.KindMethodDeclaration:
		return described.Abstract && !described.HasBody
	}
	return false
}

// provenFunction is the program function declaration a callee names (programFunction) when the gate proves the claim
// it makes (provenCallee), and nil otherwise: the predicate an object shape's member test calls or hands to `every`
// (no_type_predicate_flow_proof_object_shape.go). The judge's visiting set is what keeps a cycle of such callees from
// proving any of them.
func (judge *noTypePredicateInferredJudge) provenFunction(callee *ast.Node) *ast.Node {
	declaration := judge.programFunction(callee)
	if declaration == nil || !judge.provenCallee(declaration) {
		return nil
	}
	return declaration
}

// programFunction is the function declaration a callee names, bare or as a namespace's member, when it is the
// program's own and nothing can stand in for it: the callee's symbol is a function merging with nothing, with one
// declaration and a body, in a module file of the program's own source. Otherwise it is nil. A method, a function
// value or a parameter can hold another function, and is no program function here.
func (judge *noTypePredicateInferredJudge) programFunction(callee *ast.Node) *ast.Node {
	named := callee
	if callee.Kind == ast.KindPropertyAccessExpression {
		named = callee.AsPropertyAccessExpression().Name()
	}
	if !ast.IsIdentifier(named) {
		return nil
	}
	symbol := predicateSymbol(judge.ruleContext.TypeChecker, named)
	otherMeanings := (ast.SymbolFlagsValue | ast.SymbolFlagsType | ast.SymbolFlagsNamespace) &^ ast.SymbolFlagsFunction
	if symbol == nil ||
		symbol.Flags()&ast.SymbolFlagsFunction == 0 ||
		symbol.Flags()&otherMeanings != 0 ||
		len(symbol.Declarations()) != 1 {
		return nil
	}
	declaration := symbol.Declarations()[0]
	file := ast.GetSourceFileOfNode(declaration)
	if declaration.Kind != ast.KindFunctionDeclaration ||
		declaration.Body() == nil ||
		file == nil ||
		!ast.IsExternalModule(file) ||
		!judge.programSource(file) {
		return nil
	}
	return declaration
}

// provenCallee reports whether a function declaration of the program proves the claim it makes: its written predicate
// by units 1 and 2's proof, or the one tsc infers for it by the inferred proof, each in its own file's frame. A `this`
// claim, an assertion and a callee on a cycle of calls back to itself are not proven. A disable never enters it: a
// callee a disable silences is still refused by its proof, so it is not proven and its forwarders keep reporting. Nor
// does the rule's setting for the callee's file: the proof is computed here, and a setting can't change what a body
// proves. It keeps each callee's answer in judge.proven, and marks a callee in judge.visiting while its proof is under
// way.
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
	file := ast.GetSourceFileOfNode(declaration)
	if written := declaration.Type(); written != nil {
		if written.Kind != ast.KindTypePredicate ||
			written.AsTypePredicateNode().AssertsModifier != nil ||
			!predicateHasBodyToProve(written) {
			return false
		}
		return predicateRefusal(
			judge.frame(file), judge.trustsBuiltin, written, judge.cells(file), judge.provenFunction,
		) == nil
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
