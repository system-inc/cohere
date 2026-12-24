package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// nameUse is what already has a name, if anything does.
type nameUse int

const (
	// nameFree is a name nothing has.
	nameFree nameUse = iota
	// nameInFile is a name the file has and keeps (isNameKeptInFile).
	nameInFile
	// nameOfGlobal is a name a global has (isNameOfGlobal).
	nameOfGlobal
)

// useOfName is what already has name, which a rule would suggest for node, a type's declaration or an export of one.
//
// It is the one answer for nexus's rules on a type's name, nexus/consistency-no-interface-prefix,
// nexus/consistency-require-type-suffix and nexus/consistency-no-uppercase-initialism, so what one of them suggests
// another never calls taken. It is asked only of a name being reported, for its message. program is ruleContext's,
// handed on by name so each rule that asks is held to declare what is read of it.
func useOfName(ruleContext rule.Context, program rule.Program, node *ast.Node, name string) nameUse {
	switch {
	case isNameKeptInFile(ruleContext, node, name):
		return nameInFile
	case isNameOfGlobal(ruleContext.TypeChecker, program, name):
		return nameOfGlobal
	}
	return nameFree
}

// isNameKeptInFile is whether node, renamed name, would meet something else of that name in its file that keeps it. A
// class expression's name is seen only inside it, so it meets nothing. An export can take the name of what it exports,
// unless the file exports that already.
//
// A type nexus/consistency-require-type-suffix tells to take another name gives its own up: `interface Order` is told
// `OrderInterface`, so `class IOrder` beside it can be `Order`. A function, a constant, an import and a type a library
// or another module named (isNamedByAnotherModule) keep theirs. So does every type where node could not stay at name
// either: `interface IAPIResponse` beside `interface ApiResponse` ends at the same `ApiResponseInterface`.
//
// A global interface restating one of TypeScript's own, which that rule leaves too, is not asked about: telling one
// reads the compiler's own library files, and nexus/consistency-no-uppercase-initialism may read no file's text on the
// key its findings are kept by.
func isNameKeptInFile(ruleContext rule.Context, node *ast.Node, name string) bool {
	if node.Kind == ast.KindClassExpression {
		return false
	}
	if node.Kind == ast.KindExportSpecifier && node.PropertyName().Text() == name {
		module := ast.GetSourceFileOfNode(node).AsNode().Symbol()
		return module != nil && module.Exports().Get(name) != nil
	}
	symbol := symbolInFile(node, name)
	if symbol == nil {
		return false
	}
	if nameWithTypeSuffix(node, name) != name {
		return true
	}
	for _, declaration := range rule.DeclarationsIn(ruleContext.SourceFile, symbol) {
		if nameWithTypeSuffix(declaration, name) == name || isNamedByAnotherModule(ruleContext, declaration) {
			return true
		}
	}
	return false
}

// isNameOfGlobal is whether name is a global's that a default library or an installed package declares: the language's
// `Map`, the platform's `Event`, a type or a value. A type that took the name would hide the global from the code
// around it, a class expression's from its own body. A global the program declares itself is not asked about.
func isNameOfGlobal(typeChecker *checker.Checker, program rule.Program, name string) bool {
	return typeChecker != nil && program != nil &&
		rule.IsDeclaredByLibrary(program, typeChecker.GetGlobalSymbol(name, ast.SymbolFlagsAll, nil))
}
