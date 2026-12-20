package adamic

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/doc_tags"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// exactTag declares a parameter exact, `@exact <parameter>`, in the doc of the function, method or constructor
// that declares it.
const exactTag = "exact"

/*
 * # An exact parameter (#tyf8b6f, Adamic's ruling on #xvatt4g)
 *
 * Exactness is a contract checked at every call, told by a declaration rather than a name. A function, method or
 * constructor whose parameter is annotated `ExactType<Shape>` (exact_marker.go, which says where the marker counts),
 * or whose own doc says `@exact <parameter>`, the same contract in a doc tag, promises its body that the parameter's
 * value carries exactly the keys the parameter's type names, and asks every call to keep the promise. Everything
 * below holds for the marker as for the tag, read by the one reader, exactTagsOf. With `@exact shape` and `@exact
 * additional` in its doc,
 *
 *     function mergedShapeOf<Shape, Additional>(shape: Shape, additional: Additional) {
 *         return { ...shape, ...additional };     two exact values: no hidden key overwrites the first's
 *     }
 *
 * passes adamic/single-spread, and every call of it is held to the contract.
 *
 * Every argument an `@exact` parameter receives is one of these (exactHeld):
 *
 *  - a fresh object literal whose members are exact as an exact const's are (a field, a getter or a method with a
 *    literal key or a computed one the checker types as exactly one key, or a spread of an exact value), past
 *    parentheses, `as const` and `satisfies`;
 *  - an exact const or a readonly member path into one (exactConst);
 *  - a value already held exact: another `@exact` parameter the function never writes, or a readonly field
 *    assigned only exact values (its initializer, a parameter property's `@exact` parameter, and every
 *    `this.field = value` in the class), a read of a property its holder's type tags `@exact` (exact_property.go),
 *    or an unannotated const whose initializer is one;
 *  - a conditional both of whose branches are.
 *
 * and its type names no key the parameter's type, as the call instantiates it, leaves out (exactKeysFit): `const
 * Second = { y: 1, x: 'a' }` is exact, and passed where `{ y: number }` is wanted the parameter would hold an `x`
 * its type hides. A field's every write is held to its declared type the same way.
 *
 * The tag is read from a function declaration, a class's method or constructor, a method or call signature, or
 * a property signature typed as a function, which is how a method is written under `method-signature-style:
 * property` (exactTagCarrier). The first word after the tag names a parameter; the rest is free. A tag naming no
 * parameter, `this`, a rest parameter or a destructured one is reported where it is written and declares nothing.
 * A tag in a declaration file, or on an arrow function or function expression, whose doc belongs to its variable,
 * is not read, so no body trusts it.
 *
 * # Every way to reach the body
 *
 * The trust inside the body holds only if every way to reach it goes through a checked call, so what can't be
 * checked is reported (exact_parameter_reach.go). The tag is part of the method's contract and TypeScript's types
 * don't carry it, so a view that drops the tag drops the contract while the tagged body still runs: a view may keep
 * the restriction, never shed it (Adamic's ruling on #tyf8b6f, `Adamic.md#shapes.exact-contract-views`, the same
 * shape as `readonly` seen again as writable). Each road is refused where the tag would be lost:
 *
 *  - an argument that isn't exact, a spread argument reaching a tagged position, and a default value that isn't;
 *  - road 1, a type the class or interface extends or implements whose same-named member lacks the tag, reported at
 *    the heritage clause, unless that member carries `@exact` there too;
 *  - road 2, the function, method or class named without being called: assigned, passed, returned, destructured,
 *    used as a JSX tag, a template tag or a decorator. Reported at the name, unless the slot it is put in has a
 *    type whose signature's own declaration tags the same parameters, a property signature carrying `@exact`, so a
 *    call through the slot is checked. A class may also be extended, constructed and asked `instanceof`, and its
 *    statics read. A function so held, seen in turn as a function type whose signature lacks the tag, is reported
 *    where it is put;
 *  - road 3, lib's `call`, `apply` or `bind` on it, and `Reflect.apply` and every other call taking it as an
 *    argument, reported at the name, since the arguments they pass get no contract check. Judging `call`'s
 *    arguments instead would need the signature the name resolves to instantiated for them, which no resolved call
 *    gives, so they stay reported;
 *  - road 4, an override in a subclass that adds `@exact` where the base class's member lacks it, reported at the
 *    override, since calls through the base type are unchecked. An untagged override of a tagged member is fine:
 *    its body's spread isn't trusted, and its callers still pass exact arguments. Every overload of one function
 *    says the same tags, since a call resolves to an overload and runs the one body;
 *  - an instance seen as a type whose same-named method isn't tagged (seenAsUntagged): a class instance, or a value
 *    of an interface with a tagged method, put where a structural type with an untagged `merge` is wanted, at every
 *    slot the flow walker finds and every type argument a call infers against its constraint;
 *  - a decorator on the tagged method, its parameters, or the class of a tagged constructor, which receives the
 *    function itself;
 *  - a field that overrides a base's field held exact without being held exact itself, since a value of the base
 *    type may hold the subclass's.
 *
 * What it doesn't see: a key computed at run time (`schema[key]`), reflection over a prototype
 * (`Object.getOwnPropertyDescriptor`), and a value seen as `any`, each the business of rules of their own; and a
 * readonly field written by lib's `Object.assign` or `Object.defineProperty`, which no-hidden-key-write passes since
 * the key is declared, the same hole an exact const's readonly member path has. A property a type tags `@exact` has
 * that hole closed: no-hidden-key-write reports those writes of a tagged key.
 */

// exactTagCarrier is the declaration whose doc declares a callable declaration's `@exact` parameters: a function
// declaration, a class's method or constructor, or a method or call signature itself, and for a function type the
// property signature it types. nil for any other declaration, whose doc no body trusts.
func exactTagCarrier(declaration *ast.Node) *ast.Node {
	if declaration == nil {
		return nil
	}
	switch declaration.Kind {
	case ast.KindFunctionDeclaration, ast.KindConstructor, ast.KindMethodSignature, ast.KindCallSignature:
		return declaration
	case ast.KindMethodDeclaration:
		// An object literal's method is copied by a spread of its object, whose type keeps no tag.
		if declaration.Parent != nil && ast.IsClassLike(declaration.Parent) {
			return declaration
		}
	case ast.KindPropertySignature:
		if declared := declaration.Type(); declared != nil && declared.Kind == ast.KindFunctionType {
			return declaration
		}
	case ast.KindFunctionType:
		if parent := declaration.Parent; parent != nil && parent.Kind == ast.KindPropertySignature &&
			parent.Type() == declaration {
			return parent
		}
	}
	return nil
}

// exactParameterList is a carrier's parameters: its own, or for a property signature its function type's.
func exactParameterList(carrier *ast.Node) []*ast.Node {
	if carrier.Kind == ast.KindPropertySignature {
		return carrier.Type().Parameters()
	}
	return carrier.Parameters()
}

// exactTagging is what a carrier's `@exact` tags declare: each tagged parameter by its position among the
// parameters a call passes, a `this` parameter being none of them, and each tag that names no such parameter.
type exactTagging struct {
	tagged  map[int]*ast.Node
	unknown []*ast.Node
}

// taggedPositions are an exactTagging's tagged positions in order.
func taggedPositions(tagged map[int]*ast.Node) []int {
	positions := make([]int, 0, len(tagged))
	for position := range tagged {
		positions = append(positions, position)
	}
	slices.Sort(positions)
	return positions
}

// exactTagsOf reads what a carrier declares exact: each parameter its `@exact` tags name, each parameter whose own
// annotation is the ExactType marker (exactMarkerOf), on a type parameter only where (c) admits it, and each declaring
// a marked readonly record (exactMarkedRecordParameter), whose every call the record's acquisition judges. A carrier
// in a declaration file declares nothing.
func exactTagsOf(typeChecker *checker.Checker, carrier *ast.Node) exactTagging {
	var tagging exactTagging
	if carrier == nil {
		return tagging
	}
	file := ast.GetSourceFileOfNode(carrier)
	if file == nil || file.IsDeclarationFile {
		return tagging
	}
	for _, tag := range doc_tags.Named(file, carrier, exactTag) {
		name, _, _ := strings.Cut(doc_tags.Reason(file, tag), " ")
		position, parameter := exactParameterNamed(carrier, name)
		if parameter == nil {
			tagging.unknown = append(tagging.unknown, tag)
			continue
		}
		if tagging.tagged == nil {
			tagging.tagged = map[int]*ast.Node{}
		}
		tagging.tagged[position] = parameter
	}
	position := 0
	for _, parameter := range exactParameterList(carrier) {
		if ast.IsThisParameter(parameter) {
			continue
		}
		if !exactParameterNameable(parameter) {
			position++
			continue
		}
		reference, typeParameter := exactMarkerOf(typeChecker, parameter)
		if (reference != nil &&
			(typeParameter == nil || exactTypeParameterBound(typeChecker, typeParameter, reference, parameter))) ||
			exactMarkedRecordParameter(typeChecker, parameter) != nil {
			if tagging.tagged == nil {
				tagging.tagged = map[int]*ast.Node{}
			}
			tagging.tagged[position] = parameter
		}
		position++
	}
	return tagging
}

// exactParameterNamed is the parameter of a carrier a tag names, and its position among those a call passes: a
// plain name, neither `this` nor a rest parameter. -1 and nil when there is none.
func exactParameterNamed(carrier *ast.Node, name string) (int, *ast.Node) {
	position := 0
	for _, parameter := range exactParameterList(carrier) {
		if ast.IsThisParameter(parameter) {
			continue
		}
		parameterName := parameter.Name()
		if name != "" && parameterName != nil && parameterName.Kind == ast.KindIdentifier &&
			parameterName.Text() == name && parameter.AsParameterDeclaration().DotDotDotToken == nil {
			return position, parameter
		}
		position++
	}
	return -1, nil
}

// exactParameterAt is the parameter a carrier declares at a call's position, and whether a rest parameter, which no
// tag can name, takes it. nil and false when a call passes nothing there.
func exactParameterAt(carrier *ast.Node, position int) (*ast.Node, bool) {
	index := 0
	for _, parameter := range exactParameterList(carrier) {
		if ast.IsThisParameter(parameter) {
			continue
		}
		if parameter.AsParameterDeclaration().DotDotDotToken != nil {
			return parameter, true
		}
		if index == position {
			return parameter, false
		}
		index++
	}
	return nil, false
}

// exactParameterHeld is whether symbol is a parameter its own function's doc tags `@exact`, a function with a body
// of its own that never writes the parameter. A marked readonly record isn't one: what its contract holds exact is a
// value read from it (exactMarkedRecordRead), never the record as a whole.
func exactParameterHeld(typeChecker *checker.Checker, symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	declaration := symbol.ValueDeclaration()
	if declaration == nil || declaration.Kind != ast.KindParameter ||
		exactMarkedRecordParameter(typeChecker, declaration) != nil {
		return false
	}
	function := declaration.Parent
	if exactTagCarrier(function) != function || function.Body() == nil {
		return false
	}
	for _, parameter := range exactTagsOf(typeChecker, function).tagged {
		if parameter == declaration {
			return !type_checking.SymbolWrittenUnder(typeChecker, function, symbol)
		}
	}
	return false
}

/*
 * exactKeysFit is whether an exact value of type source, put into a slot of type slot, keeps exactly the keys the
 * slot's type names: each member of source's union, `null` and `undefined` passed over, is identical to a member of
 * the slot's or names only keys and index signatures one of them declares (declaresEveryKey). The value is a value of
 * one member, so one member declaring it is enough. A member that is or holds a type parameter, or is `any` or
 * `unknown`, can be shown to fit only by being identical, since its instantiation may name keys its constraint
 * doesn't. A `null` or `undefined` member of the slot declares nothing.
 */
func exactKeysFit(typeChecker *checker.Checker, source *checker.Type, slot *checker.Type) bool {
	if source == nil || slot == nil {
		return false
	}
	if source == slot || checker.CheckerIsTypeIdenticalTo(typeChecker, source, slot) {
		return true
	}
	for part := range type_checking.UnionTypePartsSequence(source) {
		if part.Flags()&checker.TypeFlagsNullable != 0 {
			continue
		}
		var written spreadWrites
		written.spreadType(typeChecker, part)
		fit := false
		for slotPart := range type_checking.UnionTypePartsSequence(slot) {
			if slotPart.Flags()&checker.TypeFlagsNullable != 0 {
				continue
			}
			if part == slotPart || checker.CheckerIsTypeIdenticalTo(typeChecker, part, slotPart) ||
				(!written.anything && !holdsTypeParameter(slotPart) &&
					declaresEveryKey(typeChecker, slotPart, written)) {
				fit = true
				break
			}
		}
		if !fit {
			return false
		}
	}
	return true
}
