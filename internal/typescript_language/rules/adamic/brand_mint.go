package adamic

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
)

/*
 * A brand mint is the one cast that makes a phantom brand (adamic docs/rulings.md, the Nov 5 brand-mint entry,
 * and Adamic's ruling on #c9cnbv3):
 *
 *     type EmailAddressType = string & { readonly __emailAddress: undefined };
 *     export function emailAddressFrom(text: string): EmailAddressType | undefined {
 *         return text.includes('@') ? (text as unknown as EmailAddressType) : undefined;
 *     }
 *
 * Recognized by exactly Adamic's predicate: the form `value as unknown as Brand`, where Brand extends exactly one
 * base, every declaration of Brand's own adds only phantom members (typed `undefined`, never keyed by a symbol),
 * and value relates to the base by the checker's relation, never typed `any` or `unknown`. A redeclared member,
 * a method, a signature, an index entry, or a type parameter target (`<T>(x: string): T => x as unknown as T`)
 * makes it no mint, and the cast keeps its refusal.
 *
 * A brand over a primitive base reads two ways: an intersection, `string & { readonly __emailAddress: undefined }`,
 * Adamic's phantom brand (rulings.md, the Nov 1 supersession of the Oct 8 entry), and an interface extending one
 * base, `interface TaggedNode extends Node { readonly __tagged: undefined }`, which can only extend an object.
 *
 * The rule admits a recognized mint only in the source file that declares the brand, and only over a primitive
 * base: no string carries a phantom member without a cast, so a module that alone may cast to its brand alone
 * makes it. Over an object base an object literal writes a string-keyed phantom member with no cast at all, so no
 * mint rule can seal it, and the cast stays refused. Each phantom member must also be written as the key index reads
 * one (writtenPhantomKey), and its key declared in no other module (phantomKeyIndex), since the brand's name alone
 * seals nothing.
 *
 * A brand written once for a union of keys, `Base & { readonly [Key in Validation]: undefined }`, is the same brand
 * read through its mapped type (mappedPhantomBrand). One whose phantom members sit inside a mark keyed by a symbol
 * only its module names, `Base & { readonly [validated]: { readonly [Key in Validation]: undefined } }`, is a marked
 * brand (markedBrand), the one kind minted over object fields too: no literal outside that module can write its key,
 * and a spread, which copies the key, is adamic/no-mark-construction's to judge.
 */
type brandMint struct {
	// value is the innermost value's type, what the mint brands, and valueNode the expression that has it.
	value     *checker.Type
	valueNode *ast.Node
	// base is the one type the brand extends: `string`, or the interface's base instantiated as the brand is. A
	// marked brand over object fields has none, and fields holds them instead.
	base *checker.Type
	// fields is the object types a marked brand over object fields extends, every part of it but its marks
	// (markedBrand), and empty for every other brand.
	fields []*checker.Type
	// markKey is the unique symbol a marked brand's marks are keyed by (sealedMarkKey), and nil for any other brand.
	markKey *ast.Symbol
	// declarations is every declaration that makes the brand: each phantom member's own, the interface's, and
	// the alias naming it. Whether one file holds all of them is the module rule's question.
	declarations []*ast.Node
	// keys is the brand's phantom keys, the names of its phantom members, which the key seal looks up program-wide.
	keys []string
	// mapped is the alias's own mapped type node that made every phantom member of a mapped phantom brand
	// (mappedPhantomBrand), or of a marked brand's marks (markedBrand), and nil for a brand whose members are
	// written out.
	mapped *ast.Node
}

// brandablePrimitiveFlags is the primitives a phantom brand extends, Adamic's: string, number, boolean and bigint,
// and void and undefined for tsc's __String (Adamic's rulings on #yth65gz, Nov 10, and #c16zyyt, Dec 19). A primitive
// is brandable once primitiveMember knows every name it has: bigint's prototype names are constructor,
// toLocaleString, toString and valueOf, measured on Node, all Object.prototype's, and a boxed bigint has no own
// names. Symbol isn't brandable, since its names aren't in the inventory.
const brandablePrimitiveFlags = checker.TypeFlagsStringLike | checker.TypeFlagsNumberLike |
	checker.TypeFlagsBooleanLike | checker.TypeFlagsBigIntLike | checker.TypeFlagsVoid | checker.TypeFlagsUndefined

// overPrimitive is a brand whose base is a primitive, the one kind a mint rule can seal.
func (mint brandMint) overPrimitive() bool {
	return mint.base != nil && mint.base.Flags()&brandablePrimitiveFlags != 0
}

// declaringModule is the one source file that holds every declaration of the brand, the module that may mint it,
// or nil when there is none. A brand whose alias and phantom members sit in two files has no one module, so it is
// minted in neither.
func (mint brandMint) declaringModule() *ast.SourceFile {
	var module *ast.SourceFile
	for _, declaration := range mint.declarations {
		file := ast.GetSourceFileOfNode(declaration)
		if module != nil && file != module {
			return nil
		}
		module = file
	}
	return module
}

// brandMintOf is the mint node makes, recognized by Adamic's predicate, or false when it is none: an `as`
// whose operand is a cast to unknown, to a target phantomBrand calls a brand, of a value related to its base. A
// marked brand (markedBrand) is minted by a plain cast as well, `Object.freeze(fields) as CalendarDateType`, as
// Adamic's ruling on #dbm1b37 writes it, and every mint is judged from the value under each hop to unknown (Adamic on
// #9crvbxd, Dec 20 10:02), never from unknown.
func brandMintOf(typeChecker *checker.Checker, node *ast.Node, target *checker.Type) (brandMint, bool) {
	if node.Kind != ast.KindAsExpression {
		return brandMint{}, false
	}
	// The hop to unknown is part of the mint's form, the spelling tsc accepts for a required undefined member.
	valueNode := ast.SkipParentheses(node.Expression())
	hops := 0
	for valueNode.Kind == ast.KindAsExpression && valueNode.Type() != nil &&
		checker.CheckerGetTypeFromTypeNode(typeChecker, valueNode.Type()).Flags()&checker.TypeFlagsUnknown != 0 {
		valueNode = ast.SkipParentheses(valueNode.Expression())
		hops++
	}
	// A plain cast mints only a marked brand, which is always an intersection, so any other plain cast asks nothing.
	if hops == 0 && target.Flags()&checker.TypeFlagsIntersection == 0 {
		return brandMint{}, false
	}
	// The innermost value is what's judged, so one typed any or unknown, or holding an any, has nothing to judge.
	value := typeChecker.GetTypeAtLocation(valueNode)
	if value == nil || value.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0 ||
		type_checking.CanBeUnsafeAssignment(typeChecker, value) {
		return brandMint{}, false
	}
	mint, branded := phantomBrand(typeChecker, target)
	if !branded {
		return brandMint{}, false
	}
	// A fresh literal is widened first, as the upcast test widens it: a key the base does not declare is width
	// subtyping, which Adamic's relation accepts.
	related := value
	if type_checking.IsObjectType(value) && checker.ObjectFlagsOfType(value)&checker.ObjectFlagsObjectLiteral != 0 {
		related = checker.CheckerGetWidenedType(typeChecker, value)
	}
	// A plain cast mints only a marked brand, and only when it is no upcast: one tsc relates already claims
	// nothing, and the upcast test admits it as it admits any other.
	if hops == 0 && (mint.markKey == nil || checker.CheckerIsTypeAssignableTo(typeChecker, related, target)) {
		return brandMint{}, false
	}
	if mint.base != nil && !checker.CheckerIsTypeAssignableTo(typeChecker, related, mint.base) {
		return brandMint{}, false
	}
	for _, field := range mint.fields {
		if !checker.CheckerIsTypeAssignableTo(typeChecker, related, field) {
			return brandMint{}, false
		}
	}
	mint.value, mint.valueNode = value, valueNode
	return mint, true
}

// modulePathFrom is module's path as the refusal in sourceFile names it, relative to sourceFile's directory, so a
// message reads the same on every machine.
func modulePathFrom(sourceFile *ast.SourceFile, module string) string {
	relative, relativeError := filepath.Rel(filepath.Dir(sourceFile.FileName().AsString()), module)
	if relativeError != nil {
		return module
	}
	if !strings.HasPrefix(relative, ".") {
		relative = "./" + relative
	}
	return filepath.ToSlash(relative)
}

// phantomBrand is target read as a phantom brand, its base and its own declarations, or false when it is none.
// A type parameter is no brand: it has no declarations of its own to judge, so a generic forger stays refused.
func phantomBrand(typeChecker *checker.Checker, target *checker.Type) (brandMint, bool) {
	if target.Flags()&checker.TypeFlagsIntersection != 0 {
		if mint, marked := markedBrand(typeChecker, target); marked {
			return mint, true
		}
		return primitiveBrand(typeChecker, target)
	}
	return phantomExtension(typeChecker, target)
}

// primitiveBrand is Adamic's phantom brand: one brandable primitive intersected with object types that add only
// phantom members, no signature and no index entry, each named nothing the primitive has.
func primitiveBrand(typeChecker *checker.Checker, target *checker.Type) (brandMint, bool) {
	var primitive *checker.Type
	var objects []*checker.Type
	for _, part := range target.Types() {
		switch {
		case part.Flags()&brandablePrimitiveFlags != 0:
			// Two primitives would need a relation per base; a brand extends one.
			if primitive != nil {
				return brandMint{}, false
			}
			primitive = part
		case part.Flags()&checker.TypeFlagsObject != 0:
			objects = append(objects, part)
		default:
			return brandMint{}, false
		}
	}
	if primitive == nil || len(objects) == 0 {
		return brandMint{}, false
	}
	// A mapped type's members are no property signatures, so a brand holding one is read as a mapped phantom brand
	// or not at all: its members carry no declaration a written brand's judgment could read.
	if slices.ContainsFunc(objects, func(object *checker.Type) bool {
		return object.ObjectFlags()&checker.ObjectFlagsMapped != 0
	}) {
		return mappedPhantomBrand(typeChecker, primitive, objects)
	}
	mint := brandMint{base: primitive}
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
			// Judged from what is written, never from the member's type alone: a getter or a method typed
			// undefined is no phantom property signature.
			for _, declaration := range member.Declarations() {
				if !writtenPhantomKey(declaration, member.Name()) {
					return brandMint{}, false
				}
				mint.declarations = append(mint.declarations, declaration)
			}
			mint.keys = append(mint.keys, member.Name())
		}
	}
	// A brand that adds no member is its primitive, and a cast to it mints nothing.
	if len(mint.declarations) == 0 {
		return brandMint{}, false
	}
	if alias := target.Alias(); alias != nil && alias.Symbol() != nil {
		mint.declarations = append(mint.declarations, alias.Symbol().Declarations()...)
	}
	return mint, true
}

// phantomExtension is Adamic's object brand: an interface that extends exactly one base and adds nothing to it but
// phantom members, judged from what the interface itself declares, so a member that redeclares one of the base's
// (`v: number` over `v: number | string`) is no phantom one (Language's must on #b5w3ycg, Nov 5).
func phantomExtension(typeChecker *checker.Checker, target *checker.Type) (brandMint, bool) {
	if target.Flags()&checker.TypeFlagsObject == 0 || flow.IsClassInstance(target) {
		return brandMint{}, false
	}
	declared := target
	var arguments []*checker.Type
	if target.ObjectFlags()&checker.ObjectFlagsReference != 0 && target.Target() != nil {
		declared = target.Target()
		arguments = checker.CheckerGetTypeArguments(typeChecker, target)
	}
	if declared.ObjectFlags()&checker.ObjectFlagsInterface == 0 || declared.AsInterfaceType() == nil {
		return brandMint{}, false
	}
	bases := checker.CheckerGetBaseTypes(typeChecker, declared)
	if len(bases) != 1 {
		return brandMint{}, false
	}
	mint := brandMint{base: bases[0]}
	if parameters := declared.AsInterfaceType().TypeParameters(); len(parameters) > 0 {
		if len(arguments) < len(parameters) {
			return brandMint{}, false
		}
		mint.base = checker.CheckerInstantiateType(typeChecker, mint.base,
			checker.NewTypeMapper(parameters, arguments[:len(parameters)]))
	}
	for _, kind := range []checker.SignatureKind{checker.SignatureKindCall, checker.SignatureKindConstruct} {
		if len(checker.CheckerGetSignaturesOfType(typeChecker, target, kind)) !=
			len(checker.CheckerGetSignaturesOfType(typeChecker, mint.base, kind)) {
			return brandMint{}, false
		}
	}
	if len(typeChecker.GetIndexInfosOfType(target)) != len(typeChecker.GetIndexInfosOfType(mint.base)) {
		return brandMint{}, false
	}
	symbol := declared.Symbol()
	if symbol == nil {
		return brandMint{}, false
	}
	var members []string
	for _, declaration := range symbol.Declarations() {
		if declaration.Kind != ast.KindInterfaceDeclaration {
			return brandMint{}, false
		}
		mint.declarations = append(mint.declarations, declaration)
		for _, member := range declaration.AsInterfaceDeclaration().Members.Nodes {
			if member.Kind != ast.KindPropertySignature || member.Name() == nil {
				return brandMint{}, false
			}
			property := typeChecker.GetSymbolAtLocation(member.Name())
			if property == nil || !phantomBrandMember(typeChecker, property) ||
				!writtenPhantomKey(member, property.Name()) ||
				checker.CheckerGetPropertyOfType(typeChecker, mint.base, property.Name()) != nil {
				return brandMint{}, false
			}
			members = append(members, property.Name())
		}
	}
	if len(members) == 0 {
		return brandMint{}, false
	}
	mint.keys = members
	// Every property the target has is the base's or one of those, so nothing reaches it another way.
	for _, property := range checker.CheckerGetPropertiesOfType(typeChecker, target) {
		if checker.CheckerGetPropertyOfType(typeChecker, mint.base, property.Name()) == nil &&
			!slices.Contains(members, property.Name()) {
			return brandMint{}, false
		}
	}
	return mint, true
}

// phantomBrandMember is Adamic's one test of a phantom brand member, for a primitive's brand and an object's alike:
// keyed by a name, never a symbol, and typed so a read finds nothing there.
func phantomBrandMember(typeChecker *checker.Checker, member *ast.Symbol) bool {
	return !checker.IsKnownSymbol(member) && phantomField(checker.CheckerGetTypeOfSymbol(typeChecker, member))
}

// phantomField is a member type a read of an absent member honestly gives: undefined, void, or a union of them, as
// an optional member's type holds undefined.
func phantomField(memberType *checker.Type) bool {
	if memberType.Flags()&checker.TypeFlagsUnion != 0 {
		for _, part := range memberType.Types() {
			if !phantomField(part) {
				return false
			}
		}
		return true
	}
	return memberType.Flags()&(checker.TypeFlagsVoid|checker.TypeFlagsUndefined) != 0
}

// These inventories are the own names of boxed primitives and their whole prototype chains, Adamic's, observed on
// Node. The checker's library is smaller than JavaScript's, so its declarations alone cannot prove a name absent.
var (
	// Go whitespace: a literal written here, names parted by single spaces.
	phantomObjectNames = strings.Fields(
		"__defineGetter__ __defineSetter__ __lookupGetter__ __lookupSetter__ __proto__ constructor hasOwnProperty " +
			"isPrototypeOf propertyIsEnumerable toLocaleString toString valueOf",
	)
	// Go whitespace: a literal written here, names parted by single spaces.
	phantomStringNames = strings.Fields(
		"anchor at big blink bold charAt charCodeAt codePointAt concat endsWith fixed fontcolor fontsize includes " +
			"indexOf isWellFormed italics lastIndexOf length link localeCompare match matchAll normalize padEnd " +
			"padStart repeat replace replaceAll search slice small split startsWith strike sub substr substring sup " +
			"toLocaleLowerCase toLocaleUpperCase toLowerCase toUpperCase toWellFormed trim trimEnd trimLeft " +
			"trimRight trimStart",
	)
	phantomNumberNames = strings.Fields("toExponential toFixed toPrecision") // Go whitespace: a literal written here
)

// primitiveMember is a name a primitive of flags has, on itself or its prototype chain, so a brand member by that
// name redeclares the base's own and is no phantom one. Boolean and bigint have only the object names, so neither
// reaches a list of its own.
func primitiveMember(flags checker.TypeFlags, name string) bool {
	if flags&(checker.TypeFlagsVoid|checker.TypeFlagsUndefined) != 0 {
		return false
	}
	if slices.Contains(phantomObjectNames, name) {
		return true
	}
	if flags&checker.TypeFlagsStringLike != 0 {
		if slices.Contains(phantomStringNames, name) {
			return true
		}
		// A string has every nonnegative integer index below its length. Noncanonical spellings such as 00
		// and -0 aren't a string's own properties.
		index, parseError := strconv.ParseUint(name, 10, 64)
		return parseError == nil && index < 1<<53 && strconv.FormatUint(index, 10) == name
	}
	return flags&checker.TypeFlagsNumberLike != 0 && slices.Contains(phantomNumberNames, name)
}
