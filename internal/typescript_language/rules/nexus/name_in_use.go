package nexus

import (
	"strings"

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
// It is the one answer for nexus's rules on a name, nexus/consistency-no-interface-prefix,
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

// useOfMeaning is useOfName for node, a declaration of any kind, asked only of what a name of its meaning could clash
// with: values, types or both. TypeScript keeps a value and a type of one name apart, so `const IPAddress` can be
// `IpAddress` beside `type IpAddress`, and the two read as a pair. An import can be of either, so it always counts.
func useOfMeaning(
	ruleContext rule.Context,
	program rule.Program,
	node *ast.Node,
	name string,
	meaning ast.SymbolFlags,
) (nameUse, string) {
	symbol := symbolInReach(node, name)
	if symbol == nil || symbol.Flags()&(meaning|ast.SymbolFlagsAlias) != 0 {
		return useOfName(ruleContext, program, node, name)
	}
	if isHiddenWhereUsed(ruleContext, node, name) {
		return nameInFile, ""
	}
	if isNameOfGlobal(ruleContext.TypeChecker, program, name) {
		return nameOfGlobal, ""
	}
	return nameFree, ""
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
// A name only an inner scope has is in use where node is used in that scope (isHiddenWhereUsed), and free otherwise.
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
	symbol := symbolInReach(node, name)
	if symbol == nil && isHiddenWhereUsed(ruleContext, node, name) {
		return nameInFile, ""
	}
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

// isHiddenWhereUsed is whether node, were it named name, would be hidden from one of its own uses by what an inner
// scope has of that name. `function wrap<EntityInterface>(entity: IEntity)` would take its own type parameter for the
// interface, with nothing to say so. Where the inner scope uses no node, the rename changes no meaning, and no-shadow
// reports the inner name after it.
//
// The file is walked only when it says name anywhere, and few files do.
func isHiddenWhereUsed(ruleContext rule.Context, node *ast.Node, name string) bool {
	declared := node.Name()
	if declared == nil || ruleContext.TypeChecker == nil || !strings.Contains(ruleContext.SourceFile.Text(), name) {
		return false
	}
	outer := symbolInReach(node, name)
	isHiddenAt := func(child *ast.Node) bool {
		inner := symbolInReach(child, name)
		return inner != nil && inner != outer
	}
	isHidden := false
	var visit func(child *ast.Node) bool
	visit = func(child *ast.Node) bool {
		if child.Kind == ast.KindIdentifier && child.Text() == declared.Text() && child.Parent.Name() != child &&
			isHiddenAt(child) {
			referred := ruleContext.TypeChecker.GetSymbolAtLocation(child)
			for _, declaration := range rule.DeclarationsIn(ruleContext.SourceFile, referred) {
				isHidden = isHidden || declaration == node
			}
		}
		if child.Kind == ast.KindShorthandPropertyAssignment && child.Name().Text() == declared.Text() &&
			isHiddenAt(child) {
			referred := ruleContext.TypeChecker.GetShorthandAssignmentValueSymbol(child)
			for _, declaration := range rule.DeclarationsIn(ruleContext.SourceFile, referred) {
				isHidden = isHidden || declaration == node
			}
		}
		return isHidden || child.ForEachChild(visit)
	}
	ruleContext.SourceFile.AsNode().ForEachChild(visit)
	return isHidden
}

// symbolInReach is symbolInFile with the names a scope keeps outside its table of locals: a class's or an interface's
// type parameters, which are among its members, and the name of a class or a function expression, which only its own
// body sees. What a rule reports rests on symbolInFile, and what it suggests on this.
func symbolInReach(node *ast.Node, name string) *ast.Symbol {
	for scope := node.Parent; scope != nil; scope = scope.Parent {
		if symbol := localSymbol(scope, name); symbol != nil {
			return symbol
		}
		switch scope.Kind {
		case ast.KindClassDeclaration, ast.KindClassExpression, ast.KindInterfaceDeclaration:
			if member := scope.Symbol().Members().Get(name); member != nil &&
				member.Flags()&ast.SymbolFlagsTypeParameter != 0 {
				return member
			}
		}
		if (scope.Kind == ast.KindClassExpression || scope.Kind == ast.KindFunctionExpression) &&
			scope.Name() != nil && scope.Name().Text() == name {
			return scope.Symbol()
		}
	}
	return nil
}

// isNameOfGlobal is whether name is a global's that a default library or an installed package declares: the language's
// `Map`, the platform's `Event`, a type or a value. A type that took the name would hide the global from the code
// around it, a class expression's from its own body. A global the program declares itself is not asked about.
func isNameOfGlobal(typeChecker *checker.Checker, program rule.Program, name string) bool {
	return typeChecker != nil && program != nil &&
		rule.IsDeclaredByLibrary(program, typeChecker.GetGlobalSymbol(name, ast.SymbolFlagsAll, nil))
}
