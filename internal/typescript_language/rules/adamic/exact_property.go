package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/doc_tags"
)

/*
 * # An exact property (#thx4gr8, Adamic's ruling widening Adamic.md#shapes.exact-contract-views)
 *
 * A readonly property signature is declared exact by its annotation, `readonly shape: ExactType<Shape>`
 * (exact_marker.go), or by a bare `@exact` in its doc, the same contract in a doc tag. Everything below holds for the
 * marker as for the tag, read by the one reader, exactPropertyTag.
 *
 * The parameter contract (exact_parameter.go) is shallow: `facts.shape` read through an `@exact` parameter `facts` is
 * no exact value, since nothing checked what `facts` holds under `shape`. A readonly property signature whose own doc
 * says `@exact` moves the check to the type,
 *
 *     interface ObjectSchemaFactsInterface<Shape> {
 *         readonly shape: Shape;     its doc comment a bare `@exact`
 *     }
 *
 * and every value that acquires the type is held to give that property an exact value, so a read of `x.shape` through
 * it is exact (exactPropertyCarried, which exactReading.member trusts under a held reading). The tag takes no name;
 * anything after it is free.
 *
 * # Where a value acquires the type
 *
 * Every slot the flow walker finds (flow.Listeners): an object literal typed by it, a return, an argument, a variable
 * or field initializer, an assignment, an element or property of a literal, and every widening from another type,
 * nested parts of a wider value included. A spread into a literal is judged with the literal, whose last write of the
 * property is the spread's. At each, for each tagged property the slot's type carries (exactPropertyNames: a union's
 * members the value is assignable to, an intersection's, a type parameter's constraint's):
 *
 *  - a source whose own type carries the tag keeps its exactness, a value of the interface and `A & Interface` among
 *    them, as does a class field held exact (heldField);
 *  - any other value shows its property exact (exactPropertyHeld): an object literal whose last write of the property
 *    is an exact value (exactHeld) or a spread of a value that shows it, a conditional both of whose branches do, or a
 *    member path the reading trusts (exactReading.member);
 *  - and either way the property's type names no key the slot's leaves out (exactKeysFit), since `Interface<Wide>` seen
 *    as `Interface<Narrow>` holds a key its type hides.
 *
 * A source typed `any` shows nothing, and is reported wherever its slot holds a tagged property, at any depth.
 *
 * # Refused
 *
 *  - a tagged property that isn't `readonly`, which a write through the type could replace, reported at the tag, and
 *    carrying nothing;
 *  - an `as` or `<Type>` assertion into a type carrying a tagged property its operand's type doesn't carry, whatever
 *    the operand: the assertion is no acquisition the contract checks;
 *  - a class that implements a type carrying a tagged property, whose own property isn't a readonly field held exact;
 *  - a call binding a type parameter whose constraint carries a tagged property to a type that doesn't, unless every
 *    argument passed as that parameter shows its property exact. An inferred binding with no such argument, or an
 *    explicit one, is reported at the type argument, or at the callee when it was inferred from a part of an argument.
 *
 * `Object.assign`, `Object.defineProperty`, `Object.defineProperties`, `Reflect.set` and `Reflect.defineProperty`
 * writing a tagged key, or a key they can't read, onto a target whose type carries a tagged property are reported by
 * adamic/no-hidden-key-write, the library's writes being that rule's. A readonly-to-writable view of the property is
 * adamic/invariant-mutable's.
 *
 * # Reads through a union
 *
 * A read of `x.shape` through a union is exact only when every member that can supply `shape` carries the tag. An
 * intersection carries it when some member does and no member supplies the property untagged: `{ ...facts, shape }`,
 * whose type is `Facts & { shape: Wide }` for a generic `facts`, carries nothing.
 *
 * A tag in a declaration file is not read, as the parameter's isn't.
 */

// exactPropertyDepth bounds how far a type parameter's constraints, or a target holding a tagged type for an `any`
// source, are followed.
const exactPropertyDepth = 6

// exactPropertyTag is what declares a property signature exact, when it is no carrier of parameter tags
// (exactTagCarrier) and sits outside a declaration file: its `@exact` tag, or else its ExactType marker (exactMarkerOf)
// on a known shape.
// nil when it carries neither.
func exactPropertyTag(typeChecker *checker.Checker, declaration *ast.Node) *ast.Node {
	if declaration == nil || declaration.Kind != ast.KindPropertySignature || exactTagCarrier(declaration) != nil {
		return nil
	}
	file := ast.GetSourceFileOfNode(declaration)
	if file == nil || file.IsDeclarationFile {
		return nil
	}
	tags := doc_tags.Named(file, declaration, exactTag)
	if len(tags) == 0 {
		// A property's marker on a type parameter is one no call binds (c).
		if reference, typeParameter := exactMarkerOf(typeChecker, declaration); typeParameter == nil {
			return reference
		}
		return nil
	}
	return tags[0]
}

// exactPropertyDeclared is whether a declaration is a `readonly` property signature declared exact, by its tag or its
// marker (exactPropertyTag).
func exactPropertyDeclared(typeChecker *checker.Checker, declaration *ast.Node) bool {
	return exactPropertyTag(typeChecker, declaration) != nil &&
		ast.HasSyntacticModifier(declaration, ast.ModifierFlagsReadonly)
}

// exactPropertyCarried is whether a value of subjectType holds an exact value under name: its readonly property of
// that name is declared `@exact`, through a type parameter's constraint, in every union member that supplies it, and
// in an intersection member while no other member supplies it untagged.
func exactPropertyCarried(typeChecker *checker.Checker, subjectType *checker.Type, name string) bool {
	return exactCarriedBy(typeChecker, subjectType, name, exactPropertyDeclared, 0)
}

// exactCarriedBy is exactPropertyCarried for the declarations declared says hold the contract: the `@exact` property's
// (exactPropertyDeclared), or a marked readonly record's (exactMarkedRecordPropertyDeclared).
func exactCarriedBy(typeChecker *checker.Checker, subjectType *checker.Type, name string,
	declared func(*checker.Checker, *ast.Node) bool, depth int) bool {
	if subjectType == nil || depth > exactPropertyDepth {
		return false
	}
	flags := subjectType.Flags()
	switch {
	case flags&(checker.TypeFlagsUnion|checker.TypeFlagsIntersection) != 0:
		carried := false
		for _, member := range subjectType.Types() {
			if member.Flags()&checker.TypeFlagsNullable != 0 || !exactPropertySupplied(typeChecker, member, name) {
				continue
			}
			if !exactCarriedBy(typeChecker, member, name, declared, depth+1) {
				return false
			}
			carried = true
		}
		return carried
	case flags&checker.TypeFlagsInstantiable != 0:
		constraint := checker.CheckerGetBaseConstraintOfType(typeChecker, subjectType)
		if constraint == nil || constraint == subjectType {
			return false
		}
		return exactCarriedBy(typeChecker, constraint, name, declared, depth+1)
	case flags&checker.TypeFlagsObject != 0:
		property := checker.CheckerGetPropertyOfType(typeChecker, subjectType, name)
		if property == nil || !checker.CheckerIsReadonlySymbol(typeChecker, property) {
			return false
		}
		return slices.ContainsFunc(property.Declarations(), func(declaration *ast.Node) bool {
			return declared(typeChecker, declaration)
		})
	}
	return false
}

// exactPropertySupplied is whether a value of subjectType has a property of that name, through its apparent type.
func exactPropertySupplied(typeChecker *checker.Checker, subjectType *checker.Type, name string) bool {
	return checker.CheckerGetPropertyOfType(typeChecker, checker.CheckerGetApparentType(typeChecker, subjectType),
		name) != nil
}

// exactPropertyNames are the names of the properties a value of subjectType holds exact (exactPropertyCarried): a
// type parameter's constraint's, an object's or an intersection's own, and every member's of a union.
func exactPropertyNames(typeChecker *checker.Checker, subjectType *checker.Type) []string {
	return exactNamesBy(typeChecker, subjectType, exactPropertyDeclared)
}

// exactNamesBy is exactPropertyNames for the declarations declared says hold the contract, as exactCarriedBy reads
// them.
func exactNamesBy(typeChecker *checker.Checker, subjectType *checker.Type,
	declared func(*checker.Checker, *ast.Node) bool) []string {
	if subjectType == nil {
		return nil
	}
	if subjectType.Flags()&checker.TypeFlagsUnion != 0 {
		var names []string
		for _, member := range subjectType.Types() {
			for _, name := range exactNamesBy(typeChecker, member, declared) {
				if !slices.Contains(names, name) {
					names = append(names, name)
				}
			}
		}
		return names
	}
	subject := subjectType
	if subject.Flags()&checker.TypeFlagsTypeParameter != 0 {
		subject = checker.CheckerGetBaseConstraintOfType(typeChecker, subjectType)
		if subject == nil || subject == subjectType || subject.Flags()&checker.TypeFlagsTypeParameter != 0 {
			return nil
		}
	}
	if subject.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 {
		return nil
	}
	var names []string
	for _, property := range checker.CheckerGetPropertiesOfType(typeChecker,
		checker.CheckerGetApparentType(typeChecker, subject)) {
		if property.Flags()&ast.SymbolFlagsProperty == 0 || !slices.ContainsFunc(property.Declarations(),
			func(declaration *ast.Node) bool { return declared(typeChecker, declaration) }) {
			continue
		}
		if exactCarriedBy(typeChecker, subject, property.Name(), declared, 0) {
			names = append(names, property.Name())
		}
	}
	return names
}

// exactPropertyType is the type of subjectType's property name, through its apparent type, or nil.
func exactPropertyType(typeChecker *checker.Checker, subjectType *checker.Type, name string) *checker.Type {
	property := checker.CheckerGetPropertyOfType(typeChecker, checker.CheckerGetApparentType(typeChecker, subjectType),
		name)
	if property == nil {
		return nil
	}
	return checker.CheckerGetTypeOfSymbol(typeChecker, property)
}

// exactAssertion is the `as` or `<Type>` assertion whose operand expression is, past parentheses, or nil. `as const`
// names no type.
func exactAssertion(expression *ast.Node) *ast.Node {
	outer := expression
	for outer.Parent != nil && outer.Parent.Kind == ast.KindParenthesizedExpression {
		outer = outer.Parent
	}
	parent := outer.Parent
	if parent == nil || parent.Kind != ast.KindAsExpression && parent.Kind != ast.KindTypeAssertionExpression ||
		parent.Expression() != outer || parent.Type() == nil || ast.IsConstTypeReference(parent.Type()) {
		return nil
	}
	return parent
}

// argumentsOfTypeParameter are the arguments a call passes as parameters declared as typeParameter itself, which the
// binding of typeParameter is inferred from or, when written, held to.
func argumentsOfTypeParameter(typeChecker *checker.Checker, call *ast.Node, typeParameter *checker.Type) []*ast.Node {
	signature := typeChecker.GetResolvedSignature(call)
	if signature == nil || signature.Target() == nil {
		return nil
	}
	parameters := signature.Target().Parameters()
	var passed []*ast.Node
	for index, argument := range call.Arguments() {
		if index >= len(parameters) || argument.Kind == ast.KindSpreadElement {
			break
		}
		if isRestParameterSymbol(parameters[index]) {
			break
		}
		if checker.CheckerGetTypeOfSymbol(typeChecker, parameters[index]) == typeParameter {
			passed = append(passed, argument)
		}
	}
	return passed
}

// isRestParameterSymbol is a parameter declared `...name`.
func isRestParameterSymbol(parameter *ast.Symbol) bool {
	declaration := parameter.ValueDeclaration()
	return declaration != nil && declaration.Kind == ast.KindParameter &&
		declaration.AsParameterDeclaration().DotDotDotToken != nil
}
