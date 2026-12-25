package type_checking

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// EndsTheProgram is whether function is Node's own `process.exit` or `process.abort`, by who declares it: as a member
// of `process`, or imported by itself from `node:process`, whatever it's called there. An `exit` of the project's is
// another function, which may throw or come back.
func EndsTheProgram(typeChecker *checker.Checker, function *ast.Node) bool {
	name := function
	if ast.IsPropertyAccessExpression(function) {
		name = function.Name()
	}
	if !ast.IsIdentifier(name) {
		return false
	}
	method := typeChecker.GetSymbolAtLocation(name)
	if method != nil && method.Flags()&ast.SymbolFlagsAlias != 0 {
		method = checker.SkipAlias(method, typeChecker)
	}
	if !rule.IsDeclaredOnlyInDeclarationFiles(method) || method.Name() != "exit" && method.Name() != "abort" {
		return false
	}
	process := method.Parent()
	return process != nil && process.Name() == "Process" && process.Parent() != nil &&
		process.Parent().Name() == "NodeJS"
}
