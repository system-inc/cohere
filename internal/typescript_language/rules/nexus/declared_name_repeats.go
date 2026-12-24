package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// The rules that judge a name by what its declaration holds, nexus/consistency-require-boolean-name,
// nexus/consistency-require-time-unit, nexus/consistency-no-duration-at-name and
// nexus/consistency-no-answer-in-outcome-name, judge a name once, where it was chosen. These are the questions they
// share: whether a declaration holds a value at all, and of which type, and, once declaredNameOwnership has said the
// name is this file's, whether it only repeats a declaration judged elsewhere, and whether it names a record's entry
// rather than what its value means.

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

// opensWithCapital reports a name spelled as a type is, `Boolean` or `ArrayUnique`. On a member it is another
// vocabulary's word, a scalar's or a registered rule's, since none of ours is spelled so.
func opensWithCapital(name string) bool {
	return name != "" && name[0] >= 'A' && name[0] <= 'Z'
}

// namedDeclaration is the declaration that node names, which a key written `['timeout']` names through its brackets.
func namedDeclaration(node *ast.Node) *ast.Node {
	if node.Parent.Kind == ast.KindComputedPropertyName {
		return node.Parent.Parent
	}
	return node.Parent
}

// declaredNameType is the type of what a name declares. A key written `['timeout']` is a string to the checker where
// it is written, so its type is asked of the member it names.
func declaredNameType(ruleContext rule.Context, node *ast.Node) *checker.Type {
	if node.Parent.Kind != ast.KindComputedPropertyName {
		return ruleContext.TypeChecker.GetTypeAtLocation(node)
	}
	symbol := namedDeclaration(node).Symbol()
	if symbol == nil {
		return nil
	}
	return ruleContext.TypeChecker.GetTypeOfSymbol(symbol)
}

// repeatsJudgedDeclaration reports a name that only repeats one declared elsewhere, which is judged there, once: a
// setter beside its getter, a member redeclaring one its class or interface inherits, and a key its literal's
// contextual type gives, a mapped type's among them. So is a member typed by reference to another of the same name,
// `timeout: RetryInterface['timeout']` (referencedMemberName). program is the rule's own, handed in by name so each
// rule declares what this reads of it: which declarations are the default library's.
func repeatsJudgedDeclaration(ruleContext rule.Context, program rule.Program, node *ast.Node) bool {
	member := namedDeclaration(node)
	source, isReference := referencedMemberName(program, ruleContext.TypeChecker, member)
	if isReference && source == declaredNameText(node) {
		return true
	}
	switch member.Kind {
	case ast.KindPropertySignature:
		return redeclaresInheritedMember(ruleContext, member.Parent, node, false)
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

// referencedMemberName is the name of the member another one's declared type is taken from by reference, `timeout` in
// `waitTime: RetryInterface['timeout']`, alone, beside undefined or null or with them taken away (typeAlone), and false
// for any other type. The name is read off the reference as written, so it asks nothing of the file that declares the
// source.
func referencedMemberName(program rule.Program, typeChecker *checker.Checker, member *ast.Node) (string, bool) {
	if !isTypedMember(member) {
		return "", false
	}
	return indexedAccessName(typeAlone(program, typeChecker, member.Type()))
}

// isTypedMember reports a member that may take another's type: a property signature, a class's property, a getter or a
// parameter property. A lone parameter is a binding, whose name is its function's to choose whatever its type.
func isTypedMember(member *ast.Node) bool {
	return member.Kind == ast.KindPropertySignature || member.Kind == ast.KindPropertyDeclaration ||
		member.Kind == ast.KindGetAccessor ||
		(member.Kind == ast.KindParameter && ast.IsParameterPropertyDeclaration(member, member.Parent))
}

// indexedAccessName is the key of an indexed access by a string literal, `Source['key']`, and false for any other
// type, or none.
func indexedAccessName(typeNode *ast.Node) (string, bool) {
	if typeNode == nil || typeNode.Kind != ast.KindIndexedAccessType {
		return "", false
	}
	index := typeNode.AsIndexedAccessTypeNode().IndexType
	if index.Kind != ast.KindLiteralType || index.AsLiteralTypeNode().Literal.Kind != ast.KindStringLiteral {
		return "", false
	}
	return index.AsLiteralTypeNode().Literal.Text(), true
}

// typeAlone is the type a member's annotation is, through parentheses and TypeScript's NonNullable, alone or in a union
// whose other members are undefined or null, and nil for no annotation or a union of more. Adding undefined or null to
// a type, or taking them away, leaves it the same member's.
func typeAlone(program rule.Program, typeChecker *checker.Checker, annotation *ast.Node) *ast.Node {
	unwrapped := annotation
	for unwrapped != nil && unwrapped.Kind == ast.KindParenthesizedType {
		unwrapped = unwrapped.AsParenthesizedTypeNode().Type
	}
	if unwrapped == nil {
		return nil
	}
	if argument := nonNullableArgument(program, typeChecker, unwrapped); argument != nil {
		return typeAlone(program, typeChecker, argument)
	}
	if unwrapped.Kind != ast.KindUnionType {
		return unwrapped
	}
	var alone *ast.Node
	for _, alternative := range unwrapped.AsUnionTypeNode().Types.Nodes {
		switch {
		case alternative.Kind == ast.KindUndefinedKeyword:
		case alternative.Kind == ast.KindLiteralType &&
			alternative.AsLiteralTypeNode().Literal.Kind == ast.KindNullKeyword:
		case alone == nil:
			alone = typeAlone(program, typeChecker, alternative)
			if alone == nil {
				return nil
			}
		default:
			return nil
		}
	}
	return alone
}

// nonNullableArgument is the type TypeScript's own NonNullable is handed, and nil for any other type. It is told by its
// symbol, the default library's, so a type of ours named NonNullable is none.
func nonNullableArgument(program rule.Program, typeChecker *checker.Checker, typeNode *ast.Node) *ast.Node {
	if typeNode.Kind != ast.KindTypeReference {
		return nil
	}
	typeArguments := typeNode.TypeArguments()
	if len(typeArguments) != 1 {
		return nil
	}
	symbol := typeChecker.GetSymbolAtLocation(typeNode.AsTypeReferenceNode().TypeName)
	if symbol == nil || symbol.Name() != "NonNullable" || !rule.IsSymbolFromDefaultLibrary(program, symbol) {
		return nil
	}
	return typeArguments[0]
}

// contextualTypeApartFrom is the type the surroundings of a literal, an object's or an array's, give it, with nothing
// taken from the literal itself. Every rule that asks this asks it here, which a guard holds
// (internal/testing/guard/contextual_type_questions_test.go).
//
// That question alone would resolve a call around the literal with the literal's part of its types unknown, and the
// checker types a function's parameters only once. Asking the ordinary question first resolves that call whole, so a
// function in it keeps the types the call really gives, whichever rule reads them later. The checker keeps the answer,
// so a literal's later keys cost next to nothing.
func contextualTypeApartFrom(typeChecker *checker.Checker, literal *ast.Node) *checker.Type {
	typeChecker.GetContextualType(literal, checker.ContextFlagsNone)
	return typeChecker.GetContextualType(literal, checker.ContextFlagsIgnoreNodeInferences)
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
	contextual := contextualTypeApartFrom(ruleContext.TypeChecker, member.Parent)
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
	member := namedDeclaration(node)
	if member.Kind != ast.KindPropertyAssignment && member.Kind != ast.KindShorthandPropertyAssignment {
		return false
	}
	contextual := contextualTypeApartFrom(ruleContext.TypeChecker, member.Parent)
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
