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
	// nameInFile is a name the file has and keeps (useInFile).
	nameInFile
	// nameGivenUp is a name the file has, on nothing but a type that is told to take a free name in its place
	// (useInFile).
	nameGivenUp
	// nameOfGlobal is a name a global has (isNameOfGlobal).
	nameOfGlobal
)

// useOfName is what already has name, which a rule would suggest for node, a type's declaration or an export of one.
// For nameGivenUp it hands back the new name of the type that has it, and "" for every other use. A rule that suggests
// such a name says to rename that type first: a class and an interface of one name merge, with no error to say so.
//
// It is the one answer for nexus's rules on a type's name, nexus/consistency-no-interface-prefix,
// nexus/consistency-require-type-suffix and nexus/consistency-no-uppercase-initialism, so what one of them suggests
// another never calls taken. It is asked only of a name being reported, for its message. program is ruleContext's,
// handed on by name so each rule that asks is held to declare what is read of it.
func useOfName(
	ruleContext rule.Context,
	program rule.Program,
	node *ast.Node,
	name string,
) (nameUse, string) {
	use, newName := useInFile(ruleContext, program, node, name)
	if use != nameInFile && isNameOfGlobal(ruleContext.TypeChecker, program, name) {
		return nameOfGlobal, ""
	}
	return use, newName
}

// useInFile is what has name in node's own file, other than node: nameFree, nameInFile or nameGivenUp, with the new
// name useOfName hands back. A class expression's name is seen only inside it, so it meets nothing. An export can take
// the name of what it exports, unless the file exports that already.
//
// A type nexus/consistency-require-type-suffix tells to take another name gives its own up: `interface Order` is told
// `OrderInterface`, so `class IOrder` beside it can be `Order` after it. A function, a constant, an import and a type a
// library or another module named (isNamedByAnotherModule) keep theirs, and so does a type whose new name is in use
// too. So does every type where node could not stay at name either: `interface IAPIResponse` beside `interface
// ApiResponse` ends at the same `ApiResponseInterface`. Only the file's own declarations are read, so what another file
// merges into a type here changes nothing.
//
// A global interface restating one of TypeScript's own, which that rule leaves too, is not asked about: telling one
// reads the compiler's own library files, and nexus/consistency-no-uppercase-initialism may read no file's text on the
// key its findings are kept by.
func useInFile(
	ruleContext rule.Context,
	program rule.Program,
	node *ast.Node,
	name string,
) (nameUse, string) {
	if node.Kind == ast.KindClassExpression {
		return nameFree, ""
	}
	if node.Kind == ast.KindExportSpecifier && node.PropertyName().Text() == name {
		module := ast.GetSourceFileOfNode(node).AsNode().Symbol()
		if module != nil && module.Exports().Get(name) != nil {
			return nameInFile, ""
		}
		return nameFree, ""
	}
	symbol := symbolInFile(node, name)
	if symbol == nil {
		return nameFree, ""
	}
	if nameWithTypeSuffix(node, name) != name {
		return nameInFile, ""
	}
	givenUpFor := ""
	for _, declaration := range rule.DeclarationsIn(ruleContext.SourceFile, symbol) {
		newName := nameWithTypeSuffix(declaration, name)
		if newName == name || isNamedByAnotherModule(ruleContext, declaration) {
			return nameInFile, ""
		}
		if use, _ := useOfName(ruleContext, program, declaration, newName); use != nameFree {
			return nameInFile, ""
		}
		givenUpFor = newName
	}
	if givenUpFor == "" {
		return nameFree, ""
	}
	return nameGivenUp, givenUpFor
}

// isNameOfGlobal is whether name is a global's that a default library or an installed package declares: the language's
// `Map`, the platform's `Event`, a type or a value. A type that took the name would hide the global from the code
// around it, a class expression's from its own body. A global the program declares itself is not asked about.
func isNameOfGlobal(typeChecker *checker.Checker, program rule.Program, name string) bool {
	return typeChecker != nil && program != nil &&
		rule.IsDeclaredByLibrary(program, typeChecker.GetGlobalSymbol(name, ast.SymbolFlagsAll, nil))
}
