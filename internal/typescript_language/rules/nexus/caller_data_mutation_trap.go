package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// callerDataMutationIsTrap says whether a function is a trap of a `Proxy`, written in an object where the language's
// ProxyHandler is wanted or in a class that implements it:
//
//	new Proxy(order, { set(target, key, value) { return Reflect.set(target, key, value); } })
//
// The language calls it when somebody writes to the proxy, and carrying that write out is its whole job, so what it's
// handed is nobody's to protect from it.
//
// It's known by who declares the member it stands for, so an interface that extends ProxyHandler counts, and one of the
// project's own by the same name doesn't.
func callerDataMutationIsTrap(ruleContext rule.Context, function *ast.Node) bool {
	member := function
	if ast.IsFunctionExpressionOrArrowFunction(function) {
		member = ast.WalkUpParenthesizedExpressions(function.Parent)
	}
	if member.Kind != ast.KindMethodDeclaration && member.Kind != ast.KindPropertyAssignment {
		return false
	}
	isTraps := func(declaration *ast.Node) bool {
		handler := declaration.Parent
		return handler.Kind == ast.KindInterfaceDeclaration && handler.Name().Text() == "ProxyHandler" &&
			rule.IsSourceFileDefaultLibrary(ruleContext.Program, ast.GetSourceFileOfNode(declaration))
	}
	if member.Parent.Kind != ast.KindObjectLiteralExpression {
		return slices.ContainsFunc(type_checking.OverriddenMethods(ruleContext.TypeChecker, member), isTraps)
	}
	wanted := checker.CheckerGetContextualType(ruleContext.TypeChecker, member.Parent, checker.ContextFlagsNone)
	if wanted == nil || !ast.IsPropertyNameLiteral(member.Name()) {
		return false
	}
	for part := range type_checking.UnionTypePartsSequence(wanted) {
		wantedMember := checker.CheckerGetPropertyOfType(ruleContext.TypeChecker, part, member.Name().Text())
		if wantedMember != nil && slices.ContainsFunc(wantedMember.Declarations(), isTraps) {
			return true
		}
	}
	return false
}
