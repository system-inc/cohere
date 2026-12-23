package program

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// TypeDiagnosticParts is a check's syntactic, bind and semantic diagnostics, kept apart so the semantic
// ones can be recorded per file. With any syntactic diagnostic the check stops there, as the compiler's own
// does, and those two are empty.
type TypeDiagnosticParts struct {
	Syntactic []*ast.Diagnostic
	Bind      []*ast.Diagnostic
	Semantic  []*ast.Diagnostic

	// Global is the checkers' errors that belong to no file, a missing global type say, read as part of the check. A
	// checker keeps every error raised in it, so one read later may be a rule's question's (#cwa99jn). All leaves them
	// out, since they are reported with syntactic errors or without.
	Global []*ast.Diagnostic
}

// GlobalsClean is whether the check found no error that belongs to no file, among its global errors or its files',
// where an incremental check puts those it raised while checking one.
func (parts TypeDiagnosticParts) GlobalsClean() bool {
	return len(parts.Global) == 0 &&
		!slices.ContainsFunc(parts.Semantic, func(diagnostic *ast.Diagnostic) bool { return diagnostic.File() == nil })
}

// All is the parts in the order AllDiagnostics returns them.
func (parts TypeDiagnosticParts) All() []*ast.Diagnostic {
	if len(parts.Syntactic) > 0 {
		return parts.Syntactic
	}
	return append(append([]*ast.Diagnostic{}, parts.Bind...), parts.Semantic...)
}
