package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// callerDataMutationMakesItsOwn says whether a `new` of a class makes an object that nobody else has, and that runs no
// code when it's written to, as an object literal does. The file has to declare the class, whole and by itself: what
// a base class, a decorator or a declaration elsewhere does with the object isn't read. Nothing in the class may be an
// accessor or a prototype of the object's own, and nothing that runs as the object is made may let it out.
func callerDataMutationMakesItsOwn(ruleContext rule.Context, class *ast.Node) bool {
	name := ast.SkipParentheses(class)
	if name.Kind != ast.KindIdentifier {
		return false
	}
	symbol := reference.ReadSymbol(ruleContext.TypeChecker, name)
	declarations := rule.DeclarationsIn(ruleContext.SourceFile, symbol)
	if len(declarations) != 1 || len(symbol.Declarations()) != 1 {
		return false
	}
	declared := declarations[0]
	return declared.Kind == ast.KindClassDeclaration && declared.Flags&ast.NodeFlagsAmbient == 0 &&
		ast.GetClassExtendsHeritageElement(declared) == nil && !callerDataMutationHoldsDecorator(declared) &&
		!slices.ContainsFunc(declared.Members(), func(member *ast.Node) bool {
			switch {
			case callerDataMutationMayBringAccessor(member) || ast.HasAccessorModifier(member):
				return true
			case member.Kind == ast.KindConstructor && member.Body() != nil:
				return callerDataMutationLetsThisOut(member, false) || ast.ForEachReturnStatement(member.Body(),
					func(statement *ast.Node) bool { return statement.Expression() != nil })
			case member.Kind == ast.KindPropertyDeclaration && !ast.IsStatic(member):
				return callerDataMutationLetsThisOut(member, false)
			}
			return false
		})
}

// callerDataMutationHoldsDecorator says whether a decorator stands on a node or anywhere in it.
func callerDataMutationHoldsDecorator(node *ast.Node) bool {
	return node.Kind == ast.KindDecorator || node.ForEachChild(callerDataMutationHoldsDecorator)
}

// callerDataMutationLetsThisOut says whether anything in a constructor or a field may hand on the object that's being
// made. A `this` before a dot, `this.size`, only reaches into it. Any other may be kept, one that a method is called on
// is handed to the method, and one in a function may be read whenever that runs.
func callerDataMutationLetsThisOut(node *ast.Node, isInFunction bool) bool {
	return node.ForEachChild(func(child *ast.Node) bool {
		if child.Kind != ast.KindThisKeyword {
			return callerDataMutationLetsThisOut(child, isInFunction || ast.IsFunctionLike(child))
		}
		if isInFunction || node.Kind != ast.KindPropertyAccessExpression {
			return true
		}
		member := callerDataMutationOutermost(node)
		around := member.Parent
		return around.Kind == ast.KindCallExpression && around.Expression() == member ||
			around.Kind == ast.KindTaggedTemplateExpression
	})
}
