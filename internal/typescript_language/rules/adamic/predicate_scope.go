package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// predicateScope is what a proof reads the functions it proves through: the file they sit in, which is the judged one
// or, for a callee an inferred claim forwards to, the callee's own.
//
// It is no rule.Context, since a context's SourceFile is taken for the judged file and its text read freely. A proof in
// another file reads that file's nodes and types alone, which are all its shape holds (rule.TypeReachShapes).
type predicateScope struct {
	typeChecker *checker.Checker
	sourceFile  *ast.SourceFile

	// trustsExact is the exact-const trust (trustsExactConsts), and trustsArrays the trust that no array carries a
	// member its type hides, which adamic/no-hidden-key-write keeps. Both ask about every file the program lints and
	// the judged one, whichever file the proof reads, so they answer the same in each scope.
	trustsExact  func() exactConstTrust
	trustsArrays func() exactConstTrust

	// quote is a node as the judged file writes it, for the reason a finding gives. A proof in another file only
	// answers whether it holds, so nothing is quoted there.
	quote func(node *ast.Node) string
}

// predicateScopeOf is the scope of the file ruleContext is on.
func predicateScopeOf(ruleContext rule.Context) predicateScope {
	return predicateScope{
		typeChecker: ruleContext.TypeChecker,
		sourceFile:  ruleContext.SourceFile,
		trustsExact: func() exactConstTrust { return trustsExactConsts(ruleContext, noTypePredicateName) },
		trustsArrays: func() exactConstTrust {
			return trustsUnder(ruleContext, noTypePredicateName, []string{NoHiddenKeyWrite.Name})
		},
		quote: func(node *ast.Node) string {
			return ruleContext.SourceFile.Text()[node.Pos():node.End()]
		},
	}
}

// in is the scope of a function in file: this one when file is its own.
func (scope predicateScope) in(file *ast.SourceFile) predicateScope {
	if file == scope.sourceFile {
		return scope
	}
	other := scope
	other.sourceFile = file
	other.quote = func(*ast.Node) string { return "" }
	return other
}
