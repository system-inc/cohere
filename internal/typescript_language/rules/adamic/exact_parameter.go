package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

/*
 * # An exact parameter (#tyf8b6f, Adamic's ruling on #xvatt4g)
 *
 * Exactness is a contract checked at every call, told by a declaration rather than a name. A function, method or
 * constructor whose parameter is annotated `ExactType<Shape>` (exact_marker.go, which says where the marker counts)
 * promises its body that the parameter's value carries exactly the keys the parameter's type names, and asks every
 * call to keep the promise, read by the one reader, exactMarkingOf. With both parameters marked,
 *
 *     function mergedShapeOf<Shape, Additional>(shape: ExactType<Shape>, additional: ExactType<Additional>):
 *         Shape & Additional {
 *         return { ...shape, ...additional };     two exact values: no hidden key overwrites the first's
 *     }
 *
 * passes adamic/single-spread, and every call of it is held to the contract.
 *
 * Every argument a marked parameter receives is one of these (exactHeld):
 *
 *  - a fresh object literal whose members are exact as an exact const's are (a field, a getter or a method with a
 *    literal key or a computed one the checker types as exactly one key, or a spread of an exact value), past
 *    parentheses, `as const` and `satisfies`;
 *  - an exact const or a readonly member path into one (exactConst);
 *  - a value already held exact: another marked parameter the function never writes, or a readonly field
 *    assigned only exact values (its initializer, a parameter property's marked parameter, and every
 *    `this.field = value` in the class), a read of a property its holder's type marks (exact_property.go),
 *    or an unannotated const whose initializer is one;
 *  - a conditional both of whose branches are.
 *
 * and its type names no key the parameter's type, as the call instantiates it, leaves out (exactKeysFit): `const
 * Second = { y: 1, x: 'a' }` is exact, and passed where `{ y: number }` is wanted the parameter would hold an `x`
 * its type hides. A field's every write is held to its declared type the same way.
 *
 * The marker is read on a parameter of a function declaration, a class's method or constructor, a method or call
 * signature, or a property signature typed as a function, which is how a method is written under
 * `method-signature-style: property` (exactContractCarrier). A carrier in a declaration file, and an arrow function
 * or a function expression, declares nothing, so no body trusts it.
 *
 * A doc tag, `@exact <parameter>`, would name its parameter as text, so a rename would turn it off silently
 * (#6bjfem3). The tag declares nothing: adamic/single-spread reports it wherever a doc comment carries it
 * (exactContractTagName).
 *
 * # Every way to reach the body
 *
 * The trust inside the body holds only if every way to reach it goes through a checked call, so what can't be
 * checked is reported (exact_parameter_reach.go). The marker is part of the method's contract and TypeScript's types
 * erase it, so a view that drops the marker drops the contract while the marked body still runs: a view may keep
 * the restriction, never shed it (Adamic's ruling on #tyf8b6f, `Adamic.md#shapes.exact-contract-views`, the same
 * shape as `readonly` seen again as writable). Each road is refused where the marker would be lost:
 *
 *  - an argument that isn't exact, a spread argument reaching a marked position, and a default value that isn't;
 *  - road 1, a type the class or interface extends or implements whose same-named member lacks the marker, reported
 *    at the heritage clause, unless that member marks the parameter there too;
 *  - road 2, the function, method or class named without being called: assigned, passed, returned, destructured,
 *    used as a JSX tag, a template tag or a decorator. Reported at the name, unless the slot it is put in has a
 *    type whose signature's own declaration marks the same parameters, a property signature typed as a function
 *    with a marked parameter, so a call through the slot is checked. A class may also be extended, constructed and
 *    asked `instanceof`, and its statics read. A function so held, seen in turn as a function type whose signature
 *    lacks the marker, is reported where it is put;
 *  - road 3, lib's `call`, `apply` or `bind` on it, and `Reflect.apply` and every other call taking it as an
 *    argument, reported at the name, since the arguments they pass get no contract check. Judging `call`'s
 *    arguments instead would need the signature the name resolves to instantiated for them, which no resolved call
 *    gives, so they stay reported;
 *  - road 4, an override in a subclass that marks a parameter the base class's member doesn't, reported at the
 *    override, since calls through the base type are unchecked. An unmarked override of a marked member is fine:
 *    its body's spread isn't trusted, and its callers still pass exact arguments. Every overload of one function
 *    marks the same positions, since a call resolves to an overload and runs the one body;
 *  - an instance seen as a type whose same-named method isn't marked (seenAsUnmarked): a class instance, or a value
 *    of an interface with a marked method, put where a structural type with an unmarked `merge` is wanted, at every
 *    slot the flow walker finds and every type argument a call infers against its constraint;
 *  - a decorator on the marked method, its parameters, or the class of a marked constructor, which receives the
 *    function itself;
 *  - a field that overrides a base's field held exact without being held exact itself, since a value of the base
 *    type may hold the subclass's.
 *
 * What it doesn't see: a key computed at run time (`schema[key]`), reflection over a prototype
 * (`Object.getOwnPropertyDescriptor`), and a value seen as `any`, each the business of rules of their own; and a
 * readonly field written by lib's `Object.assign` or `Object.defineProperty`, which no-hidden-key-write passes since
 * the key is declared, the same hole an exact const's readonly member path has. A property a type marks has that
 * hole closed: no-hidden-key-write reports those writes of a marked key.
 */

// exactContractCarrier is the declaration whose parameters' markers declare a callable declaration's exact
// parameters: a function declaration, a class's method or constructor, or a method or call signature itself, and for
// a function type the property signature it types. nil for any other declaration, whose markers no body trusts.
func exactContractCarrier(declaration *ast.Node) *ast.Node {
	if declaration == nil {
		return nil
	}
	switch declaration.Kind {
	case ast.KindFunctionDeclaration, ast.KindConstructor, ast.KindMethodSignature, ast.KindCallSignature:
		return declaration
	case ast.KindMethodDeclaration:
		// An object literal's method is copied by a spread of its object, which keeps no contract.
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

// exactMarking is what a carrier's markers declare: each marked parameter by its position among the parameters a
// call passes, a `this` parameter being none of them.
type exactMarking struct {
	marked map[int]*ast.Node
}

// markedPositions are an exactMarking's marked positions in order.
func markedPositions(marked map[int]*ast.Node) []int {
	positions := make([]int, 0, len(marked))
	for position := range marked {
		positions = append(positions, position)
	}
	slices.Sort(positions)
	return positions
}

// exactMarkingOf reads what a carrier declares exact: each parameter whose own annotation is the ExactType marker
// (exactMarkerOf), on a type parameter only where (c) admits it, and each declaring a marked readonly record
// (exactMarkedRecordParameter), whose every call the record's acquisition judges. A carrier in a declaration file
// declares nothing.
func exactMarkingOf(typeChecker *checker.Checker, carrier *ast.Node) exactMarking {
	var marking exactMarking
	if carrier == nil {
		return marking
	}
	file := ast.GetSourceFileOfNode(carrier)
	if file == nil || file.IsDeclarationFile {
		return marking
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
		if reference == nil {
			if reference, _ = exactMarkerBesideClass(typeChecker, parameter); reference != nil {
				typeParameter = exactMarkerTypeParameter(typeChecker, reference)
			}
		}
		if (reference != nil &&
			(typeParameter == nil || exactTypeParameterBound(typeChecker, typeParameter, reference, parameter))) ||
			exactMarkedRecordParameter(typeChecker, parameter) != nil {
			if marking.marked == nil {
				marking.marked = map[int]*ast.Node{}
			}
			marking.marked[position] = parameter
		}
		position++
	}
	return marking
}

// exactParameterAt is the parameter a carrier declares at a call's position, and whether a rest parameter, which no
// marker counts on, takes it. nil and false when a call passes nothing there.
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

// exactParameterHeld is whether symbol is a parameter its own function marks ExactType, a function with a body
// of its own that never writes the parameter. A marked readonly record isn't one: what its contract holds exact is a
// value read from it (exactMarkedRecordRead), never the record as a whole. Nor is one marked beside a class, whose
// value may be an instance.
func exactParameterHeld(typeChecker *checker.Checker, symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	declaration := symbol.ValueDeclaration()
	if declaration == nil || declaration.Kind != ast.KindParameter ||
		exactMarkedRecordParameter(typeChecker, declaration) != nil || !exactMarksWhole(typeChecker, declaration) {
		return false
	}
	function := declaration.Parent
	if exactContractCarrier(function) != function || function.Body() == nil {
		return false
	}
	for _, parameter := range exactMarkingOf(typeChecker, function).marked {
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
	return exactKeysFitAmong(typeChecker, source, slices.Collect(type_checking.UnionTypePartsSequence(slot)))
}

// exactKeysFitAmong is exactKeysFit for a slot told by the members of its type a value may be held to.
func exactKeysFitAmong(typeChecker *checker.Checker, source *checker.Type, slotParts []*checker.Type) bool {
	for part := range type_checking.UnionTypePartsSequence(source) {
		if part.Flags()&checker.TypeFlagsNullable != 0 {
			continue
		}
		var written spreadWrites
		written.spreadType(typeChecker, part)
		fit := false
		for _, slotPart := range slotParts {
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
