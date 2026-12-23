package program

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// instantiationAllowance is how many types the checker works out for one statement before it takes the statement for
// one that never ends (instantiateTypeWithAlias in the compiler's checker.go).
const instantiationAllowance = 5_000_000

// givenUpCodes are the errors the checker raises where it stops short of an answer and gives one all the same:
//
//   - `any` for a type that costs too many others or nests too deep (TS2589, TS5114, TS5115), for a union too large
//     (TS2590), and for a reference in a body too large to follow (TS2563), after which it follows no other;
//   - "no" for two types too costly to compare (TS2859).
//
// These are all it raises. At two more limits it says nothing, to a rule or to the project's own check: past a hundred
// comparisons deep it takes two types for related, and past a hundred conditional constraints deep a type for
// unconstrained.
var givenUpCodes = map[int32]bool{2563: true, 2589: true, 2590: true, 2859: true, 5114: true, 5115: true}

// questionAllowance gives a rule the checker's whole allowance at each call into it, as the checker gives each
// statement it checks, and says when the checker gave up on a question during one.
//
// The checker starts its count again at a statement, and at some questions, an expression's type among them, and never
// at one about a declared type or a symbol. So without this every rule asks on what the last one left: on a clean
// project, one file whose types cost much to work out left every later rule and file reading `any` for its own
// (#yt7tswg).
//
// One serves a worker, for its one checker. A nil one is a rule's that reads no types, which is never spent.
type questionAllowance struct {
	typeChecker *checker.Checker
	// quiet is a node the checker has nothing to check of when it is handed one it put off.
	quiet *ast.Node

	// errors is how many errors the checker held when they were last read, and givenUp how many of them said it had
	// given up on a question.
	errors  int
	givenUp int
	// givenUpBefore and workedOutBefore are how often it had given up, and how many types it had worked out in all,
	// when the allowance was last renewed.
	givenUpBefore   int
	workedOutBefore uint32
	// wasSpent is whether any question ever spent it.
	wasSpent bool
}

// startFile has the allowance serve questions asked through typeChecker about sourceFile, until the next file.
func (allowance *questionAllowance) startFile(typeChecker *checker.Checker, sourceFile *ast.SourceFile) {
	if allowance.typeChecker != typeChecker {
		*allowance = questionAllowance{typeChecker: typeChecker}
	}
	allowance.quiet = sourceFile.EndOfFileToken
}

// renew starts the checker's count again and notes where it stands. Checking a node it put off is how the checker
// starts its own count, and the end of a file is a node with nothing in it to check, so only the count changes.
func (allowance *questionAllowance) renew() {
	if allowance == nil {
		return
	}
	checker.CheckerCheckDeferredNode(allowance.typeChecker, allowance.quiet)
	// What was raised since the last call, by the type check or another rule's read, is no part of this one.
	allowance.countErrors()
	allowance.givenUpBefore = allowance.givenUp
	allowance.workedOutBefore = allowance.typeChecker.TotalInstantiationCount
}

// isSpent is whether the checker gave up on a question since the allowance was renewed (givenUpCodes), so an answer it
// gave can't be trusted.
//
// It is told by the error the checker raises each time, which it never takes back, and not by its count, which any
// question about an expression starts again. The checker keeps one of two equal errors, so a second question that ends
// as an earlier one did adds none. So once a question has spent an allowance, which fails the run, a call that works
// out as many types as one allowance holds is taken to have spent its own.
func (allowance *questionAllowance) isSpent() bool {
	if allowance == nil {
		return false
	}
	allowance.countErrors()
	if allowance.givenUp > allowance.givenUpBefore {
		allowance.wasSpent = true
		return true
	}
	return allowance.wasSpent &&
		allowance.typeChecker.TotalInstantiationCount-allowance.workedOutBefore >= instantiationAllowance
}

// countErrors reads the checker's errors again if it holds more than when they were last read. It asks the checker
// nothing: the list is read as it stands.
func (allowance *questionAllowance) countErrors() {
	raised := checker.DiagnosticsOfChecker(allowance.typeChecker)
	held := ast.CountOfDiagnosticsCollection(raised)
	if held == allowance.errors {
		return
	}
	allowance.errors, allowance.givenUp = held, 0
	for _, diagnostic := range raised.GetDiagnostics() {
		if givenUpCodes[diagnostic.Code()] {
			allowance.givenUp++
		}
	}
}
