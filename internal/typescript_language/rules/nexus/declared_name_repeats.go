package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// The rules that judge a name by what its declaration holds, nexus/consistency-require-boolean-name,
// nexus/consistency-require-time-unit and nexus/consistency-no-answer-in-outcome-name, judge a name once, where it was
// chosen. These are the questions they share: whether a declaration holds a value at all, and, once
// declaredNameOwnership has said the name is this file's, whether it only repeats a declaration judged elsewhere, and
// whether it names a record's entry rather than what its value means.

// declaresHeldValue reports whether node is the name of a declaration that holds a value, a binding's or a member's,
// and false for a read, a function, a method, a type, or a destructured `{ timeout }`, whose name is the member's.
func declaresHeldValue(node *ast.Node) bool {
	key := node
	parent := node.Parent
	if parent != nil && parent.Kind == ast.KindComputedPropertyName && node.Kind == ast.KindStringLiteral {
		key = parent
		parent = parent.Parent
	}
	if parent == nil || parent.Name() != key {
		return false
	}
	switch parent.Kind {
	case ast.KindVariableDeclaration, ast.KindParameter, ast.KindPropertySignature, ast.KindPropertyDeclaration,
		ast.KindGetAccessor, ast.KindSetAccessor:
		return true
	case ast.KindBindingElement:
		// `{ timeout }` takes the member's name, judged where the member is declared. `{ timeout: waitTime }` and an
		// array's element choose a name of their own.
		return parent.AsBindingElement().PropertyName != nil || parent.Parent.Kind != ast.KindObjectBindingPattern
	case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
		return parent.Parent.Kind == ast.KindObjectLiteralExpression
	}
	return false
}

// repeatsJudgedDeclaration reports a name that only repeats one declared elsewhere, which is judged there, once: a
// setter beside its getter, a member redeclaring one its class or interface inherits, and a key its literal's
// contextual type gives, a mapped type's among them.
func repeatsJudgedDeclaration(ruleContext rule.Context, node *ast.Node) bool {
	member := node.Parent
	if member.Kind == ast.KindComputedPropertyName {
		member = member.Parent
	}
	switch member.Kind {
	case ast.KindPropertySignature, ast.KindMethodSignature:
		return redeclaresInheritedMember(ruleContext, member.Parent, node, false)
	case ast.KindMethodDeclaration:
		if member.Parent.Kind == ast.KindObjectLiteralExpression {
			return keyFollowsContextualType(ruleContext, member, node)
		}
		return redeclaresInheritedMember(ruleContext, member.Parent, node, ast.IsStatic(member))
	case ast.KindSetAccessor:
		if symbol := member.Symbol(); symbol != nil {
			for _, declaration := range symbol.Declarations() {
				if declaration.Kind == ast.KindGetAccessor {
					return true
				}
			}
		}
		return redeclaresInheritedMember(ruleContext, member.Parent, node, ast.IsStatic(member))
	case ast.KindPropertyDeclaration, ast.KindGetAccessor:
		return redeclaresInheritedMember(ruleContext, member.Parent, node, ast.IsStatic(member))
	case ast.KindParameter:
		if ast.IsParameterPropertyDeclaration(member, member.Parent) {
			return redeclaresInheritedMember(ruleContext, member.Parent.Parent, node, false)
		}
	case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
		return keyFollowsContextualType(ruleContext, member, node)
	}
	return false
}

// keyFollowsContextualType reports a key, member's name, whose literal's contextual type has a property of that name,
// so the type fixes the name and the literal only fills it. The ownership judgment already leaves a key a named
// declaration gives; this reaches a mapped type's keys too, which have none: an entity's columns in a `where`, the
// relations a load names, a selection over a schema's fields, each spelled where the schema is. Inferences from the
// literal itself are left out, so a generic call's own argument is typed by its parameter's constraint, never by
// itself. A key a contextual type gives only through an index signature is no repeat of a declaration, and is
// namesRecordEntry's. A key the alternatives declaring it give two owners, an outside contract and the project, is
// no repeat either: which declaration it repeats is the question, so it fails closed and is judged here
// (abbreviatedContextOwnersDisagree).
func keyFollowsContextualType(ruleContext rule.Context, member *ast.Node, name *ast.Node) bool {
	contextual := ruleContext.TypeChecker.GetContextualType(member.Parent, checker.ContextFlagsIgnoreNodeInferences)
	return contextHasProperty(ruleContext, contextual, declaredNameText(name)) &&
		!abbreviatedContextOwnersDisagree(ruleContext, contextual, declaredNameText(name), member.Parent)
}

// namesRecordEntry reports a key, node, of an object literal whose contextual type, or an alternative of it, gives it
// only through a string or template index signature: `Record<string, boolean>`, GraphQL variables typed
// `Record<string, unknown>`, a table of topics or of test cases. Such a key names an entry, so `{ Account: false }`
// isn't asked to read `isAccount` (#pvndexe). It is asked after repeatsJudgedDeclaration, so a key any alternative
// declares as a member has already gone to that declaration, and only a key nothing declares reaches here, or one
// whose declaring alternatives disagree about its owner, which a member declares and so names no entry. The
// judgment is these rules' alone and is no part of the shared ownership: the word rules still judge a record key's
// spelling, since a spelling is ours wherever we write it.
func namesRecordEntry(ruleContext rule.Context, node *ast.Node) bool {
	member := node.Parent
	if member.Kind != ast.KindPropertyAssignment && member.Kind != ast.KindShorthandPropertyAssignment &&
		(member.Kind != ast.KindMethodDeclaration || member.Parent.Kind != ast.KindObjectLiteralExpression) {
		return false
	}
	contextual := ruleContext.TypeChecker.GetContextualType(member.Parent, checker.ContextFlagsIgnoreNodeInferences)
	return !contextHasProperty(ruleContext, contextual, declaredNameText(node)) &&
		contextIndexGives(ruleContext, contextual, declaredNameText(node))
}

// contextIndexGives reports whether any alternative of contextualType (type_checking.ContextualAlternatives) has an
// index signature that applies to a key named name, as the checker decides it (getApplicableIndexInfo). Any and
// unknown give no key.
func contextIndexGives(ruleContext rule.Context, contextualType *checker.Type, name string) bool {
	for _, alternative := range type_checking.ContextualAlternatives(ruleContext.TypeChecker, contextualType) {
		if checker.CheckerGetApplicableIndexInfo(
			ruleContext.TypeChecker,
			alternative,
			ruleContext.TypeChecker.GetStringLiteralType(name),
		) != nil {
			return true
		}
	}
	return false
}

// contextHasProperty reports whether any alternative of contextualType (type_checking.ContextualAlternatives) has a
// property named name: a member of a union's or an intersection's member, of a type parameter's constraint, or of
// what a `NoInfer` wraps, as Assert.has's shape is typed. A contextual type the checker couldn't resolve never
// reaches here: the ownership judgment already leaves its keys, since its declaration may give the name once it
// exists (abbreviatedContextDeclaresProperty).
func contextHasProperty(ruleContext rule.Context, contextualType *checker.Type, name string) bool {
	for _, alternative := range type_checking.ContextualAlternatives(ruleContext.TypeChecker, contextualType) {
		if ruleContext.TypeChecker.GetPropertyOfType(alternative, name) != nil {
			return true
		}
	}
	return false
}

// redeclaresInheritedMember reports whether owner, a class or an interface, inherits a member of name's spelling from
// a type it extends or implements, so the name was chosen there. A static member is asked of the base class's
// constructor, which an implemented interface doesn't describe. A private name is no inherited member's.
func redeclaresInheritedMember(ruleContext rule.Context, owner *ast.Node, name *ast.Node, static bool) bool {
	if name.Kind == ast.KindPrivateIdentifier {
		return false
	}
	heritage := abbreviatedHeritage(owner)
	if heritage == nil {
		return false
	}
	for _, clause := range heritage.Nodes {
		if static && clause.AsHeritageClause().Token == ast.KindImplementsKeyword {
			continue
		}
		for _, base := range clause.AsHeritageClause().Types.Nodes {
			baseType := ruleContext.TypeChecker.GetTypeAtLocation(base)
			if static {
				baseType = ruleContext.TypeChecker.GetTypeAtLocation(base.Expression())
			}
			if baseType == nil || rule.IsUnresolvedType(baseType) {
				continue
			}
			if ruleContext.TypeChecker.GetPropertyOfType(baseType, declaredNameText(name)) != nil {
				return true
			}
		}
	}
	return false
}
