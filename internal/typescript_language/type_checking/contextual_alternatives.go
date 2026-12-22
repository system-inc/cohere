package type_checking

import (
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// ContextualReading is the type the checker reads in place of contextual when it types an object literal by it
// (getApparentTypeOfContextualType): a substitution's base type, as `NoInfer<T>` makes one, and any other
// instantiable type's base constraint, a type parameter's, an indexed access's or a conditional's. Any other type is
// read as itself, and an instantiable type with no constraint is nil. One step only: a union it returns is still a
// union, which ContextualAlternatives splits.
//
// `Assert.has(actual, shape)` types its shape `NoInfer<AssertShapeType<Value>>`, a substitution over the union
// `Value | AssertShapeMatcherInterface | { ... }`. The checker gives a union a property only where every member has
// it, and the matcher has only `matcher`, so a key of the shape that Value declares is no property of the
// substitution until its base is split.
func ContextualReading(typeChecker *checker.Checker, contextual *checker.Type) *checker.Type {
	if contextual == nil {
		return nil
	}
	flags := contextual.Flags()
	if flags&checker.TypeFlagsSubstitution != 0 {
		return contextual.AsSubstitutionType().BaseType()
	}
	if flags&checker.TypeFlagsInstantiable != 0 {
		return checker.CheckerGetBaseConstraintOfType(typeChecker, contextual)
	}
	return contextual
}

// ContextualAlternatives are the types a literal's contextual type offers its keys: each member of a union or an
// intersection, at any depth, each read through ContextualReading first, so a key one alternative declares is found
// in that alternative even where the checker's union of them has no such property. The rules that ask whose a
// literal's key is read the key's declaration off these: the shared ownership judgment and the repeat and record
// questions the boolean and time-unit rules ask. A type that reads as nothing gives no alternative, and neither does a
// primitive, nor an intersection holding one, as a branded `string & { brand }` is: an object literal is never one, and
// the checker never types a literal's key by a primitive's members (getTypeOfPropertyOfContextualType reads structured
// types alone), so `{ at }` returned as `ReportInterface | string` fills the interface's `at`, never lib's
// `String.prototype.at`.
func ContextualAlternatives(typeChecker *checker.Checker, contextual *checker.Type) []*checker.Type {
	return contextualAlternatives(
		typeChecker,
		contextual,
		checker.TypeFlagsUnionOrIntersection,
		map[*checker.Type]bool{},
	)
}

// ContextualUnionAlternatives are ContextualAlternatives with an intersection kept whole, for a question about one
// alternative's property as a whole: the checker combines an intersection's members into one property, declared by
// each member that declares it, where a union's members each offer their own.
func ContextualUnionAlternatives(typeChecker *checker.Checker, contextual *checker.Type) []*checker.Type {
	return contextualAlternatives(typeChecker, contextual, checker.TypeFlagsUnion, map[*checker.Type]bool{})
}

// contextualAlternatives are contextual's alternatives, splitting the types split names.
// Mutates: seen holds the types already read, so a type reached twice, or through itself, is read once
func contextualAlternatives(
	typeChecker *checker.Checker,
	contextual *checker.Type,
	split checker.TypeFlags,
	seen map[*checker.Type]bool,
) []*checker.Type {
	if contextual == nil || seen[contextual] {
		return nil
	}
	seen[contextual] = true
	read := ContextualReading(typeChecker, contextual)
	if read != contextual {
		return contextualAlternatives(typeChecker, read, split, seen)
	}
	if isPrimitiveAlternative(contextual) {
		return nil
	}
	if contextual.Flags()&split == 0 {
		return []*checker.Type{contextual}
	}
	alternatives := []*checker.Type{}
	for _, member := range contextual.Types() {
		alternatives = append(alternatives, contextualAlternatives(typeChecker, member, split, seen)...)
	}
	return alternatives
}

// isPrimitiveAlternative reports a primitive, or an intersection holding one, as a branded `string & { brand }` is.
func isPrimitiveAlternative(contextual *checker.Type) bool {
	if contextual.Flags()&checker.TypeFlagsPrimitive != 0 {
		return true
	}
	if contextual.Flags()&checker.TypeFlagsIntersection == 0 {
		return false
	}
	for _, member := range contextual.Types() {
		if member.Flags()&checker.TypeFlagsPrimitive != 0 {
			return true
		}
	}
	return false
}
