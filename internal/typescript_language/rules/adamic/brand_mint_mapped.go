package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

/*
 * A mapped phantom brand is the phantom brand written once for a whole union of keys (Adamic's ruling on #x4mtxmv):
 *
 *     export type ValidatedType<Base, Validation extends SchemaValidationIdentifierType> = Base & {
 *         readonly [Key in Validation]: undefined;
 *     };
 *
 * It is the same brand as the written-out one when the mapped type is phantom-shaped (mappedPhantomAlias): held by a
 * type alias, every value written `undefined`, every member readonly and required, no `as` clause; and its key
 * resolves to a finite union of string literals. Each key it resolves to is judged as a written key is: named like
 * the base's own (primitiveMember), it is no brand.
 *
 * A cast mints it only when every phantom member of the target was made by that alias's own mapped type node, read
 * from the checker's link from a mapped member to the mapped type it belongs to (mappedMemberDeclaration), and the
 * cast sits in the alias's module. So `Record<'EmailAddress', undefined>`, another alias's mapped type, a `Pick` or
 * an `Omit` of the brand, and a written-out `{ readonly EmailAddress: undefined }` are none of its mints, in any
 * module. An alias that only instantiates it, `type EmailAddressType = ValidatedType<string, 'EmailAddress'>`,
 * changes nothing: its members are still ValidatedType's, so it is minted only in ValidatedType's module.
 *
 * Every key the alias's constraint admits takes part in the key seal both ways (phantomKeyIndex.declaringFiles): no
 * other module may write a phantom member with a key it admits, nor hold another phantom-shaped mapped alias
 * admitting one, and a written-out mint of a key it admits is none, in its own module too. Only a phantom-shaped
 * alias seals, so a library's optional or writable helper valued undefined, `{ [K in keyof T]?: undefined }`, is no
 * brand and seals nothing, while every alias that could mint is one that seals.
 */

// mappedPhantomBrand is primitive intersected with objects read as a mapped phantom brand, or false when it is none.
// The one mapped phantom alias among the objects names the node every member must have been made by.
func mappedPhantomBrand(
	typeChecker *checker.Checker,
	primitive *checker.Type,
	objects []*checker.Type,
) (brandMint, bool) {
	mint := brandMint{base: primitive}
	for _, object := range objects {
		if object.ObjectFlags()&checker.ObjectFlagsMapped == 0 || object.Symbol() == nil {
			continue
		}
		for _, declaration := range object.Symbol().Declarations() {
			alias := mappedBrandAlias(typeChecker, declaration)
			if alias == nil || declaration == mint.mapped {
				continue
			}
			// Two aliases' mapped types are two brands, and a cast to both has no one module to mint it.
			if mint.mapped != nil {
				return brandMint{}, false
			}
			mint.mapped, mint.declarations = declaration, []*ast.Node{declaration, alias}
		}
	}
	if mint.mapped == nil {
		return brandMint{}, false
	}
	// A key the alias's constraint doesn't list is one only a checker error lets an instantiation hold.
	admitted, _ := mappedPhantomKeys(typeChecker, mint.mapped)
	for _, object := range objects {
		if len(checker.CheckerGetSignaturesOfType(typeChecker, object, checker.SignatureKindCall)) != 0 ||
			len(checker.CheckerGetSignaturesOfType(typeChecker, object, checker.SignatureKindConstruct)) != 0 ||
			len(typeChecker.GetIndexInfosOfType(object)) != 0 {
			return brandMint{}, false
		}
		for _, member := range checker.CheckerGetPropertiesOfType(typeChecker, object) {
			if !phantomBrandMember(typeChecker, member) || primitiveMember(primitive.Flags(), member.Name()) {
				return brandMint{}, false
			}
			if mappedMemberDeclaration(typeChecker, member) != mint.mapped {
				return brandMint{}, false
			}
			if !slices.Contains(admitted, member.Name()) {
				return brandMint{}, false
			}
			mint.keys = append(mint.keys, member.Name())
		}
	}
	// An instantiation whose key is a type parameter has no member yet, and a brand with none mints nothing.
	if len(mint.keys) == 0 {
		return brandMint{}, false
	}
	return mint, true
}

// mappedMemberDeclaration is the mapped type node that made member, or nil when member is no mapped type's own.
// The checker links each member a mapped type makes to the mapped type it belongs to, and that type's symbol is
// the mapped type node's, kept through every instantiation. A member carrying declarations was copied from another
// type's property, a homomorphic mapping's, so it is no member the node wrote.
func mappedMemberDeclaration(typeChecker *checker.Checker, member *ast.Symbol) *ast.Node {
	// Only a mapped member has the link; asking it of any other symbol finds no containing type.
	if member.CheckFlags()&ast.CheckFlagsMapped == 0 || len(member.Declarations()) != 0 {
		return nil
	}
	mapped := typeChecker.GetMappedTypeSymbolOfProperty(member)
	if mapped == nil {
		return nil
	}
	declarations := mapped.Declarations()
	if len(declarations) != 1 || declarations[0].Kind != ast.KindMappedType {
		return nil
	}
	return declarations[0]
}

// mappedBrandAlias is the type alias declaration holding node as a mapped phantom brand, or nil when node is none: a
// phantom-shaped mapped alias (mappedPhantomAlias) whose keys are a finite union of string literals.
func mappedBrandAlias(typeChecker *checker.Checker, node *ast.Node) *ast.Node {
	alias := mappedPhantomAlias(node)
	if alias == nil {
		return nil
	}
	if keys, finite := mappedPhantomKeys(typeChecker, node); !finite || len(keys) == 0 {
		return nil
	}
	return alias
}

// mappedPhantomAlias is the type alias declaration holding node as a phantom-shaped mapped type, or nil when node is
// none: written as the alias's type, or a part of it through parentheses and intersections, as
// `Base & { readonly [Key in Validation]: undefined }`, with every value written `undefined`, no `as` clause, and
// modifiers that keep every member readonly and required. It reads only what is written, so the key index's walk
// asks it with no checker, and every alias that can mint is one the seal counts.
func mappedPhantomAlias(node *ast.Node) *ast.Node {
	if node.Kind != ast.KindMappedType {
		return nil
	}
	mapped := node.AsMappedTypeNode()
	if !phantomTypeNode(mapped.Type) || mapped.NameType != nil ||
		mapped.Members != nil && len(mapped.Members.Nodes) != 0 || !mappedPhantomModifiers(mapped) {
		return nil
	}
	alias := node.Parent
	for alias != nil && (alias.Kind == ast.KindIntersectionType || alias.Kind == ast.KindParenthesizedType) {
		alias = alias.Parent
	}
	if alias == nil || alias.Kind != ast.KindTypeAliasDeclaration {
		return nil
	}
	return alias
}

// mappedPhantomModifiers is a mapped type's modifiers making every member readonly and required: `readonly` or
// `+readonly` written, and no `?` or `+?`. `-?` only says what an unmodified member already is. Requiring readonly
// written is stricter than refusing `-readonly` alone, and fails closed: a writable mapped type is no phantom alias,
// so it neither mints nor seals (accepted on #x4mtxmv), and ValidatedType writes it.
func mappedPhantomModifiers(mapped *ast.MappedTypeNode) bool {
	if mapped.ReadonlyToken == nil || mapped.ReadonlyToken.Kind == ast.KindMinusToken {
		return false
	}
	return mapped.QuestionToken == nil || mapped.QuestionToken.Kind == ast.KindMinusToken
}

// mappedPhantomKeys is every key a mapped type node admits, its key constraint read through the checker down to its
// base constraint, and whether that is a finite union of string literals. A constraint of `string`, a template
// literal, a number, a symbol, an enum or `keyof` admits keys no list holds, and an `as` clause renames them.
func mappedPhantomKeys(typeChecker *checker.Checker, node *ast.Node) ([]string, bool) {
	mapped := node.AsMappedTypeNode()
	if mapped.NameType != nil || mapped.TypeParameter == nil {
		return nil, false
	}
	constraint := mapped.TypeParameter.AsTypeParameterDeclaration().Constraint
	if constraint == nil {
		return nil, false
	}
	keyType := checker.CheckerGetTypeFromTypeNode(typeChecker, constraint)
	if keyType != nil && keyType.Flags()&checker.TypeFlagsInstantiable != 0 {
		keyType = checker.CheckerGetBaseConstraintOfType(typeChecker, keyType)
	}
	if keyType == nil {
		return nil, false
	}
	parts := []*checker.Type{keyType}
	if keyType.Flags()&checker.TypeFlagsUnion != 0 {
		parts = keyType.Types()
	}
	keys := make([]string, 0, len(parts))
	for _, part := range parts {
		if part.Flags()&checker.TypeFlagsStringLiteral == 0 || part.Flags()&checker.TypeFlagsEnumLiteral != 0 {
			return nil, false
		}
		key, isString := part.AsLiteralType().Value().(string)
		if !isString {
			return nil, false
		}
		keys = append(keys, key)
	}
	return keys, true
}

// mappedPhantomAdmits is whether a mapped phantom type node admits key as one of its members: every key, when its
// constraint is no finite union of string literals, since a key it can't list is one it may make.
func mappedPhantomAdmits(typeChecker *checker.Checker, node *ast.Node, key string) bool {
	keys, finite := mappedPhantomKeys(typeChecker, node)
	return !finite || slices.Contains(keys, key)
}
