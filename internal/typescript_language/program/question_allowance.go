package program

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// instantiationAllowance is how many types the checker works out for one statement before it takes the statement for
// one that never ends, raises TS2589 and answers `any` (instantiateTypeWithAlias in the compiler's checker.go).
const instantiationAllowance = 5_000_000

// questionAllowance gives a rule the checker's whole allowance at each call into it, as the checker gives each
// statement it checks, and says when one call spent it all.
//
// The checker starts its count again at a statement, and at some questions, an expression's type among them, and never
// at one about a declared type or a symbol. So without this every rule asks on what the last one left: on a clean
// project, one file whose types cost much to work out left every later rule and file reading `any` for its own
// (#yt7tswg).
//
// The zero value is the allowance of a rule that reads no types, which is never spent.
type questionAllowance struct {
	typeChecker *checker.Checker
	// quiet is a node the checker has nothing to check of when it is handed one it put off.
	quiet *ast.Node
}

func newQuestionAllowance(
	subject rule.Entry,
	typeChecker *checker.Checker,
	sourceFile *ast.SourceFile,
) questionAllowance {
	if !subject.NeedsTypeChecker {
		return questionAllowance{}
	}
	return questionAllowance{typeChecker: typeChecker, quiet: sourceFile.EndOfFileToken}
}

// renew starts the checker's count again. Checking a node it put off is how the checker does so itself, and the end of
// a file is a node with nothing in it to check, so the count is all that changes.
func (allowance questionAllowance) renew() {
	if allowance.typeChecker != nil {
		checker.CheckerCheckDeferredNode(allowance.typeChecker, allowance.quiet)
	}
}

// isSpent is whether the last question left nothing of the allowance, so the checker is answering `any` for types it
// has not worked out.
//
// The checker also stops a hundred types deep, which it counts nowhere. A type that nests so far is the project's own
// error wherever a file declares or uses it, and the type check reports it there.
func (allowance questionAllowance) isSpent() bool {
	return allowance.typeChecker != nil &&
		checker.InstantiationCountOfChecker(allowance.typeChecker) >= instantiationAllowance
}
