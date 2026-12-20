// Package phantom_brand reads, from what is written, whether a type is an Adamic phantom brand's: a value type written
// `undefined` or `void` (TypeNode), and a mapped type written as the phantom brand for a whole union of keys, held by a
// type alias (MappedAlias), as nexus's ValidatedType writes it:
//
//	export type ValidatedType<Base, Validation extends SchemaValidationIdentifierType> = Base & {
//	    readonly [Key in Validation]: undefined;
//	};
//
// or as the value of a mark, one member keyed by a symbol (MarkMember), as Adamic ruled it on #dbm1b37:
//
//	declare const validated: unique symbol;
//	export type ValidatedType<Base, Validation extends SchemaValidationIdentifierType> = Base & {
//	    readonly [validated]: { readonly [Key in Validation]: undefined };
//	};
//
// adamic/no-unchecked-cast mints and seals a mapped brand only in those forms (Adamic's ruling on #x4mtxmv), and
// @typescript-eslint/consistent-indexed-object-style leaves that form alone, since its repair would rewrite the brand
// to a `Record` the mint refuses. It sits on the shared shelf so both read the one predicate and can't drift, and a
// rule package imports only leaf packages (TestRulePackagesStayLeaves). It asks no checker, so the brand rule's key
// index walks every file with it before any checker is asked.
package phantom_brand

import "github.com/microsoft/TypeScript/tsc/shim/ast"

// TypeNode is whether typeNode is a type written `undefined` or `void`, parenthesized or in a union of them, what a
// read of an absent member honestly gives.
func TypeNode(typeNode *ast.Node) bool {
	if typeNode == nil {
		return false
	}
	switch typeNode.Kind {
	case ast.KindUndefinedKeyword, ast.KindVoidKeyword:
		return true
	case ast.KindParenthesizedType:
		return TypeNode(typeNode.Type())
	case ast.KindUnionType:
		for _, part := range typeNode.AsUnionTypeNode().Types.Nodes {
			if !TypeNode(part) {
				return false
			}
		}
		return true
	}
	return false
}

// MappedAlias is the type alias declaration holding node as a phantom-shaped mapped type, or nil when node is none:
// written as the alias's type, or a part of it through parentheses and intersections, as
// `Base & { readonly [Key in Validation]: undefined }`, or as the value of a mark member (MarkMember) in a type
// literal standing there, as `Base & { readonly [validated]: { readonly [Key in Validation]: undefined } }`, with
// every value written `undefined`, no `as` clause, and modifiers that keep every member readonly and required. It
// reads only what is written, so the brand rule's key index asks it with no checker, and every alias that can mint is
// one the seal counts: whether a mark's key is a symbol its module keeps to itself is the brand rule's question, asked
// of the checker when a cast mints.
func MappedAlias(node *ast.Node) *ast.Node {
	if node.Kind != ast.KindMappedType {
		return nil
	}
	mapped := node.AsMappedTypeNode()
	if !TypeNode(mapped.Type) || mapped.NameType != nil ||
		mapped.Members != nil && len(mapped.Members.Nodes) != 0 || !mappedModifiers(mapped) {
		return nil
	}
	alias := node.Parent
	if alias != nil && MarkMember(alias) && alias.Type() == node {
		alias = alias.Parent.Parent
	}
	for alias != nil && (alias.Kind == ast.KindIntersectionType || alias.Kind == ast.KindParenthesizedType) {
		alias = alias.Parent
	}
	if alias == nil || alias.Kind != ast.KindTypeAliasDeclaration {
		return nil
	}
	return alias
}

// MarkMember is whether node is written as a mark's member: a property signature, written `readonly` and required,
// whose name is an identifier in brackets, `[validated]`, and which is the only member of its type literal. Its key
// is a symbol when the checker says so; the brand rule asks that, and whether the module declaring the symbol keeps it
// to itself.
func MarkMember(node *ast.Node) bool {
	if node.Kind != ast.KindPropertySignature || node.Parent == nil || node.Parent.Kind != ast.KindTypeLiteral ||
		node.PostfixToken() != nil || !ast.HasSyntacticModifier(node, ast.ModifierFlagsReadonly) {
		return false
	}
	name := node.Name()
	if name == nil || name.Kind != ast.KindComputedPropertyName || name.Expression().Kind != ast.KindIdentifier {
		return false
	}
	members := node.Parent.AsTypeLiteralNode().Members
	return members != nil && len(members.Nodes) == 1
}

// mappedModifiers is a mapped type's modifiers making every member readonly and required: `readonly` or `+readonly`
// written, and no `?` or `+?`. `-?` only says what an unmodified member already is. Requiring readonly written is
// stricter than refusing `-readonly` alone, and fails closed: a writable mapped type is no phantom alias, so it
// neither mints nor seals (accepted on #x4mtxmv), and ValidatedType writes it.
func mappedModifiers(mapped *ast.MappedTypeNode) bool {
	if mapped.ReadonlyToken == nil || mapped.ReadonlyToken.Kind == ast.KindMinusToken {
		return false
	}
	return mapped.QuestionToken == nil || mapped.QuestionToken.Kind == ast.KindMinusToken
}
