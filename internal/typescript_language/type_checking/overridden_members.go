package type_checking

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// OverriddenMethods returns the method declarations and signatures a class method overrides or implements, at any
// depth. It is how a contract, a marker in a parameter's or return type or a doc tag, reaches every method that
// fulfills it: nexus/correctness-no-caller-data-mutation reads `MutatedType` and `@mutates` this way, and
// nexus/performance-no-independent-await-in-loop reads `RunsInOrderType` and `@runsInOrder`.
func OverriddenMethods(typeChecker *checker.Checker, method *ast.Node) []*ast.Node {
	return OverriddenMembers(typeChecker, method, isMethodDeclaration)
}

// isMethodDeclaration is a method declaration or an interface's method signature.
func isMethodDeclaration(declaration *ast.Node) bool {
	return declaration.Kind == ast.KindMethodDeclaration || declaration.Kind == ast.KindMethodSignature
}

// OverriddenMembers returns the declarations a class or interface member overrides or implements, at any depth, of
// the kinds counts admits. adamic/single-spread reads every kind, since a member an `@exact` method overrides is a
// way to call it whether it is written as a method or as a property holding a function.
//
// Each class or interface is asked for its base types (the class it extends, the interfaces it extends) and its
// implemented interfaces, and each base for a member of the member's name. That member's declarations of the kinds
// counts admits are what the member overrides, and their own containers are asked in turn, so an override of an
// override still reaches the declaration it overrides. A parameter property's container is its constructor's class.
func OverriddenMembers(
	typeChecker *checker.Checker,
	member *ast.Node,
	counts func(declaration *ast.Node) bool,
) []*ast.Node {
	name := member.Name()
	if name == nil || (name.Kind != ast.KindIdentifier && name.Kind != ast.KindStringLiteral) {
		return nil
	}
	var overridden []*ast.Node
	seen := map[*ast.Node]bool{}
	queue := []*ast.Node{memberContainer(member)}
	for len(queue) > 0 {
		container := queue[0]
		queue = queue[1:]
		if container == nil || seen[container] || container.Symbol() == nil {
			continue
		}
		seen[container] = true
		var bases []*checker.Type
		if declared := checker.CheckerGetDeclaredTypeOfSymbol(
			typeChecker,
			container.Symbol(),
		); declared != nil &&
			checker.ObjectFlagsOfType(declared)&(checker.ObjectFlagsInterface|checker.ObjectFlagsClass) != 0 {
			bases = checker.CheckerGetBaseTypes(typeChecker, declared)
		}
		for _, implemented := range ast.GetImplementsHeritageClauseElements(container) {
			if implementedType := typeChecker.GetTypeAtLocation(implemented.AsNode()); implementedType != nil {
				bases = append(bases, implementedType)
			}
		}
		for _, base := range bases {
			baseMember := checker.CheckerGetPropertyOfType(typeChecker, base, name.Text())
			if baseMember == nil {
				continue
			}
			for _, declaration := range baseMember.Declarations() {
				if !counts(declaration) {
					continue
				}
				overridden = append(overridden, declaration)
				queue = append(queue, memberContainer(declaration))
			}
		}
	}
	return overridden
}

// memberContainer is the class or interface a member is declared in: its parent, or for a parameter property, the
// class whose constructor declares it.
func memberContainer(member *ast.Node) *ast.Node {
	if member.Kind == ast.KindParameter && member.Parent != nil {
		return member.Parent.Parent
	}
	return member.Parent
}
