package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/phantom_brand"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
)

// freezeNames is the default library's function a marked object's mint freezes its fields with, by name.
var freezeNames = []string{"freeze"}

/*
 * A marked brand is a base intersected with a mark: one member keyed by a unique symbol its module declares and never
 * exports, whose value holds the brand's phantom members (Adamic's rulings on #dbm1b37, Dec 20, 13:46 and 14:02):
 *
 *     declare const validated: unique symbol;      // Validated.ts, never exported
 *     export type ValidatedType<Base, Validation extends SchemaValidationIdentifierType> = Base & {
 *         readonly [validated]: { readonly [Key in Validation]: undefined };
 *     };
 *     export type CalendarDateType = ValidatedType<CalendarDateFieldsInterface, 'CalendarDate'>;
 *
 * The mark's value is a phantom-shaped mapped type (phantom_brand.MappedAlias) or a type literal of written phantom
 * members, and its literals, that value's keys, are the brand's keys. Ownership and the key seal read them as they read
 * a mapped brand's (brandKeyOwners, phantomKeyIndex), so 'CalendarDate' is owned by the module exporting
 * CalendarDateType, never by Validated.ts, and a cast mints only the literals its source doesn't already carry inside
 * the same key (carriedMappedKeys). One key holds every mark, and width subtyping inside it keeps a nested format
 * assignable to its parent and a value with two marks assignable to either. A mark valued by the literal itself,
 * `{ readonly [validated]: Validation }`, is no brand: a union of literals is wider than one, so an unchecked IP
 * address would pass as an IPv4 one.
 *
 * No other module can name the key, so no type literal anywhere writes the mark, and since its literals sit inside it,
 * none can collide with the base's own names. A key that is imported, exported, initialized, declared in a script or
 * in a `declare global` block, or typed as anything but `unique symbol` is one another module may write, and the type
 * is no brand.
 *
 * The base is one brandable primitive, or object types, the fields a format checks. A primitive can't carry a member,
 * so only a cast makes one marked; an object can, through a spread, so its mint asks more (overFrozenFields), and a
 * marked object made any other way is no mint, and adamic/no-mark-construction reports it.
 */

// markedBrand is target, an intersection, read as a marked brand, or false when it is none.
func markedBrand(typeChecker *checker.Checker, target *checker.Type) (brandMint, bool) {
	var mint brandMint
	var marks []*ast.Symbol
	for _, part := range target.Types() {
		switch {
		case part.Flags()&brandablePrimitiveFlags != 0:
			// Two primitives would need a relation per base; a brand extends one.
			if mint.base != nil {
				return brandMint{}, false
			}
			mint.base = part
		case part.Flags()&checker.TypeFlagsObject != 0:
			if member := markMemberOf(typeChecker, part); member != nil {
				marks = append(marks, member)
			} else {
				mint.fields = append(mint.fields, part)
			}
		default:
			return brandMint{}, false
		}
	}
	if len(marks) == 0 {
		return brandMint{}, false
	}
	// A primitive has no fields, so an object beside one is a written brand, which the mark doesn't make; and a mark
	// with no base under it marks nothing.
	if mint.base != nil && len(mint.fields) != 0 || mint.base == nil && len(mint.fields) == 0 {
		return brandMint{}, false
	}
	written := false
	for _, member := range marks {
		declaration := member.Declarations()[0]
		key := sealedMarkKey(typeChecker, declaration)
		// Two keys are two brands, and a cast to both has no one module to mint it.
		if key == nil || mint.markKey != nil && key != mint.markKey {
			return brandMint{}, false
		}
		if mint.markKey == nil {
			mint.markKey = key
			mint.declarations = append(mint.declarations, key.Declarations()...)
		}
		value := checker.CheckerGetTypeOfSymbol(typeChecker, member)
		if value.Flags()&checker.TypeFlagsObject == 0 ||
			len(checker.CheckerGetSignaturesOfType(typeChecker, value, checker.SignatureKindCall)) != 0 ||
			len(checker.CheckerGetSignaturesOfType(typeChecker, value, checker.SignatureKindConstruct)) != 0 ||
			len(typeChecker.GetIndexInfosOfType(value)) != 0 {
			return brandMint{}, false
		}
		if value.ObjectFlags()&checker.ObjectFlagsMapped != 0 {
			mapping, read := markedMappedValue(typeChecker, mint.mapped, declaration, value)
			if written || !read {
				return brandMint{}, false
			}
			if mint.mapped == nil {
				mint.mapped = mapping.mapped
				mint.declarations = append(mint.declarations, mapping.mapped, mapping.alias)
			}
			mint.keys = append(mint.keys, mapping.keys...)
			continue
		}
		if mint.mapped != nil {
			return brandMint{}, false
		}
		written = true
		mint.declarations = append(mint.declarations, declaration)
		for _, property := range checker.CheckerGetPropertiesOfType(typeChecker, value) {
			if !phantomBrandMember(typeChecker, property) || len(property.Declarations()) == 0 {
				return brandMint{}, false
			}
			for _, propertyDeclaration := range property.Declarations() {
				if !writtenPhantomKey(propertyDeclaration, property.Name()) {
					return brandMint{}, false
				}
				mint.declarations = append(mint.declarations, propertyDeclaration)
			}
			mint.keys = append(mint.keys, property.Name())
		}
	}
	// A mark that holds no member yet, its keys a type parameter, mints nothing.
	if len(mint.keys) == 0 {
		return brandMint{}, false
	}
	if alias := target.Alias(); written && alias != nil && alias.Symbol() != nil {
		mint.declarations = append(mint.declarations, alias.Symbol().Declarations()...)
	}
	return mint, true
}

// markedMapping is a mark's value read as a mapped phantom brand's members (markedMappedValue): the mapped type node
// written as the mark's own value, the mapped phantom alias holding it, and the keys its members are.
type markedMapping struct {
	mapped *ast.Node
	alias  *ast.Node
	keys   []string
}

// markedMappedValue reads value, the type of a mark member declared at declaration, as a mapped phantom brand's
// members: every member made by the mapped type written as the mark's own value, held by a mapped phantom alias whose
// constraint admits it. It is false when they are none, or when they are another alias's than held, the mapped type
// node an earlier mark of the same brand was read from, if any.
func markedMappedValue(
	typeChecker *checker.Checker,
	held *ast.Node,
	declaration *ast.Node,
	value *checker.Type,
) (markedMapping, bool) {
	mapping := markedMapping{mapped: declaration.Type()}
	if mapping.mapped == nil || mapping.mapped.Kind != ast.KindMappedType {
		return markedMapping{}, false
	}
	mapping.alias = mappedBrandAlias(typeChecker, mapping.mapped)
	if mapping.alias == nil || held != nil && held != mapping.mapped {
		return markedMapping{}, false
	}
	admitted, _ := mappedPhantomKeys(typeChecker, mapping.mapped)
	for _, property := range checker.CheckerGetPropertiesOfType(typeChecker, value) {
		if !phantomBrandMember(typeChecker, property) ||
			mappedMemberDeclaration(typeChecker, property) != mapping.mapped ||
			!slices.Contains(admitted, property.Name()) {
			return markedMapping{}, false
		}
		mapping.keys = append(mapping.keys, property.Name())
	}
	return mapping, true
}

// markMemberOf is part's one member when part is written as a mark (phantom_brand.MarkMember), keyed by a symbol, with
// no signature and no index entry beside it, or nil when it is none. Whether the symbol is one only its module names
// is sealedMarkKey's question.
func markMemberOf(typeChecker *checker.Checker, part *checker.Type) *ast.Symbol {
	if flow.IsClassInstance(part) ||
		len(checker.CheckerGetSignaturesOfType(typeChecker, part, checker.SignatureKindCall)) != 0 ||
		len(checker.CheckerGetSignaturesOfType(typeChecker, part, checker.SignatureKindConstruct)) != 0 ||
		len(typeChecker.GetIndexInfosOfType(part)) != 0 {
		return nil
	}
	properties := checker.CheckerGetPropertiesOfType(typeChecker, part)
	if len(properties) != 1 || !checker.IsKnownSymbol(properties[0]) || len(properties[0].Declarations()) != 1 ||
		!phantom_brand.MarkMember(properties[0].Declarations()[0]) {
		return nil
	}
	return properties[0]
}

// sealedMarkKey is the symbol a mark member declared at declaration is keyed by, when no other module can name it, or
// nil when one can: a `declare const` typed `unique symbol` with no initializer, at the top of a module, never
// exported by a modifier or an export list. The name in the brackets resolves to it in the mark's own file, so a key
// imported from anywhere is one its module exports, and one in a script or a `declare global` block is every file's.
func sealedMarkKey(typeChecker *checker.Checker, declaration *ast.Node) *ast.Symbol {
	key := typeChecker.GetSymbolAtLocation(declaration.Name().Expression())
	if key == nil || key.Flags()&ast.SymbolFlagsAlias != 0 || !declaredMarkKey(key) {
		return nil
	}
	statement := key.Declarations()[0].Parent.Parent
	if ast.HasSyntacticModifier(statement, ast.ModifierFlagsExport) ||
		exportedFromItsModule(typeChecker, statement, key) {
		return nil
	}
	sourceFile := ast.GetSourceFileOfNode(statement)
	if statement.Parent != sourceFile.AsNode() || !ast.IsExternalModule(sourceFile) {
		return nil
	}
	return key
}

// declaredMarkKey is whether key is written as a mark's key: one `declare const` typed `unique symbol` with no
// initializer, so it holds nothing at run time, wherever it sits and whether or not it is exported. A mint asks more
// of it (sealedMarkKey), and adamic/no-mark-construction reads a mark by it alone.
func declaredMarkKey(key *ast.Symbol) bool {
	if len(key.Declarations()) != 1 {
		return false
	}
	variable := key.Declarations()[0]
	if variable.Kind != ast.KindVariableDeclaration || variable.Initializer() != nil || !ast.IsVarConst(variable) {
		return false
	}
	typeNode := variable.Type()
	if typeNode == nil || typeNode.Kind != ast.KindTypeOperator ||
		typeNode.AsTypeOperatorNode().Operator != ast.KindUniqueKeyword ||
		typeNode.AsTypeOperatorNode().Type.Kind != ast.KindSymbolKeyword {
		return false
	}
	statement := variable.Parent.Parent
	return statement != nil && statement.Kind == ast.KindVariableStatement &&
		ast.HasSyntacticModifier(statement, ast.ModifierFlagsAmbient)
}

// overFrozenFields is whether mint, of a brand over object fields, is one a mark can seal (Adamic's ruling on
// #dbm1b37): the brand is marked by a sealed key, every field of its base is readonly, with no index entry or
// signature to write through, and the value it marks is lib's own `Object.freeze` of the fields, so the made value
// can't be written either, at run time or in its type. A string-keyed object brand is none: a literal writes its key.
func overFrozenFields(typeChecker *checker.Checker, program rule.Program, mint brandMint) bool {
	if mint.markKey == nil || mint.base != nil || len(mint.fields) == 0 || mint.valueNode == nil {
		return false
	}
	for _, field := range mint.fields {
		if len(checker.CheckerGetSignaturesOfType(typeChecker, field, checker.SignatureKindCall)) != 0 ||
			len(checker.CheckerGetSignaturesOfType(typeChecker, field, checker.SignatureKindConstruct)) != 0 ||
			len(typeChecker.GetIndexInfosOfType(field)) != 0 {
			return false
		}
		for _, property := range checker.CheckerGetPropertiesOfType(typeChecker, field) {
			if !checker.CheckerIsReadonlySymbol(typeChecker, property) {
				return false
			}
		}
	}
	call := ast.SkipParentheses(mint.valueNode)
	return call.Kind == ast.KindCallExpression &&
		libraryFunction(typeChecker, program, call.Expression(), freezeNames) == "ObjectConstructor.freeze"
}
