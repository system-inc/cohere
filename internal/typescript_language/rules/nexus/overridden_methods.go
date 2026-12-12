package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// overriddenMethods returns the method declarations and signatures a class method overrides or implements, at any
// depth. It is how a doc tag on a contract reaches every method that fulfills it:
// nexus/correctness-no-caller-data-mutation reads `@mutates` this way, and
// nexus/performance-no-independent-await-in-loop reads `@runsInOrder`.
//
// Each class or interface is asked for its base types (the class it extends, the interfaces it
// extends) and its implemented interfaces, and each base for a member of the method's name. That
// member's declarations are what the method overrides, and their own containers are asked in turn, so
// an override of an override still reaches the tagged declaration.
func overriddenMethods(ruleContext rule.Context, method *ast.Node) []*ast.Node {
	name := method.Name()
	if name == nil || (name.Kind != ast.KindIdentifier && name.Kind != ast.KindStringLiteral) {
		return nil
	}
	var overridden []*ast.Node
	seen := map[*ast.Node]bool{}
	queue := []*ast.Node{method.Parent}
	for len(queue) > 0 {
		container := queue[0]
		queue = queue[1:]
		if container == nil || seen[container] || container.Symbol() == nil {
			continue
		}
		seen[container] = true
		var bases []*checker.Type
		if declared := checker.CheckerGetDeclaredTypeOfSymbol(
			ruleContext.TypeChecker,
			container.Symbol(),
		); declared != nil &&
			checker.ObjectFlagsOfType(declared)&(checker.ObjectFlagsInterface|checker.ObjectFlagsClass) != 0 {
			bases = checker.CheckerGetBaseTypes(ruleContext.TypeChecker, declared)
		}
		for _, implemented := range ast.GetImplementsHeritageClauseElements(container) {
			if implementedType := ruleContext.TypeChecker.GetTypeAtLocation(
				implemented.AsNode(),
			); implementedType != nil {
				bases = append(bases, implementedType)
			}
		}
		for _, base := range bases {
			member := checker.CheckerGetPropertyOfType(ruleContext.TypeChecker, base, name.Text())
			if member == nil {
				continue
			}
			for _, declaration := range member.Declarations() {
				if declaration.Kind != ast.KindMethodDeclaration && declaration.Kind != ast.KindMethodSignature {
					continue
				}
				overridden = append(overridden, declaration)
				queue = append(queue, declaration.Parent)
			}
		}
	}
	return overridden
}
