package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// uppercaseInitialismInheritedText is for a member whose new spelling something its class or interface extends or
// implements has, with an option for each way it can.
var (
	uppercaseInitialismInheritedText = policy.MessageOf(
		"nexus/consistency-no-uppercase-initialism",
		"uppercaseInitialismInherited",
	)
	uppercaseInitialismInheritedByClass     = uppercaseInitialismInheritedText.Option("inherited", "extendedClass")
	uppercaseInitialismInheritedByUnnamed   = uppercaseInitialismInheritedText.Option("inherited", "unnamedClass")
	uppercaseInitialismInheritedImplemented = uppercaseInitialismInheritedText.Option("inherited", "implemented")
	uppercaseInitialismInheritedByInterface = uppercaseInitialismInheritedText.Option("inherited", "extendedInterface")
)

// uppercaseInitialismInheritedMessage is the finding for name, a member's, when what its class or interface extends or
// implements has suggestion already, and false for any other name. A member so renamed would override the base's, or be
// refused where that one is private, and neither is what a respelling means to do.
func uppercaseInitialismInheritedMessage(
	ruleContext rule.Context,
	name *ast.Node,
	suggestion string,
) (rule.Message, bool) {
	base := baseHavingMember(ruleContext, name, suggestion)
	if base == nil {
		return rule.Message{}, false
	}
	values := map[string]string{"name": name.Text(), "suggestedName": suggestion}
	clause := base.Parent
	inherited := uppercaseInitialismInheritedByClass
	switch {
	case clause.Parent.Kind == ast.KindInterfaceDeclaration:
		inherited = uppercaseInitialismInheritedByInterface
	case clause.AsHeritageClause().Token == ast.KindImplementsKeyword:
		inherited = uppercaseInitialismInheritedImplemented
	}
	if baseName := heritageName(base); baseName != "" {
		values["baseName"] = baseName
	} else {
		// Only a class can extend something with no name, what a call returns.
		inherited = uppercaseInitialismInheritedByUnnamed
	}
	return rule.Message{
		Id:          uppercaseInitialismInheritedText.Id,
		Description: uppercaseInitialismInheritedText.Render(values, inherited),
	}, true
}

// heritageName is the name base, one thing a class or interface extends or implements, is written with, its last part
// where it is named through a module or a namespace, or "" for one with no name. A class extends an expression, and an
// implemented or extended type is a reference to one.
func heritageName(base *ast.Node) string {
	var named *ast.Node
	if base.Kind == ast.KindTypeReference {
		named = base.AsTypeReferenceNode().TypeName
	} else {
		named = base.Expression()
	}
	switch named.Kind {
	case ast.KindIdentifier:
		return named.Text()
	case ast.KindPropertyAccessExpression:
		return named.Name().Text()
	case ast.KindQualifiedName:
		return named.AsQualifiedName().Right.Text()
	}
	return ""
}

// baseHavingMember is what the class or interface of name's member extends or implements that has a member called
// suggestion, static where name's is, or nil. One a base declares private counts, since TypeScript refuses the clash. A
// private `#name` meets no other class's, so it is asked nothing. A base that doesn't resolve has no member anyone
// knows of, so it takes no name.
//
// The bases' members are what heritageDeclaresMember reads of the name a member has now, so the rule's findings rest on
// nothing they didn't.
func baseHavingMember(ruleContext rule.Context, name *ast.Node, suggestion string) *ast.Node {
	owner := memberOwner(name.Parent)
	if owner == nil || name.Kind == ast.KindPrivateIdentifier || ruleContext.TypeChecker == nil {
		return nil
	}
	for base, baseType := range heritageTypes(ruleContext, owner, ast.IsStatic(name.Parent)) {
		if baseType != nil && ruleContext.TypeChecker.GetPropertyOfType(baseType, suggestion) != nil {
			return base
		}
	}
	return nil
}

// memberOwner is the class, interface, type or enum that node is a member of, a parameter property's class among them,
// or nil when node is no member.
func memberOwner(node *ast.Node) *ast.Node {
	switch node.Kind {
	case ast.KindMethodDeclaration, ast.KindMethodSignature, ast.KindPropertyDeclaration, ast.KindPropertySignature,
		ast.KindGetAccessor, ast.KindSetAccessor, ast.KindEnumMember:
		return node.Parent
	case ast.KindParameter:
		if ast.IsParameterPropertyDeclaration(node, node.Parent) {
			return node.Parent.Parent
		}
	}
	return nil
}
