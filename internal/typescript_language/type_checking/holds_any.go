package type_checking

import "github.com/microsoft/TypeScript/tsc/shim/checker"

// HoldsAny reports whether a type is `any` or holds it anywhere a value of the type can carry one, at any depth: a
// member of a union or an intersection, a type argument of a reference (`any[]`, `Promise<any>`), and, for an object
// type that is no reference (a type literal, a non-generic interface), the type of each property and each index
// signature's value, and, for an anonymous one (`() => any`, a method's type), each call or construct signature's
// parameters and return. A reference's own members are not walked, so `string[]` doesn't answer for the `thisArg?:
// any` the default library gives Array's methods; its arguments are what a value of it holds. It isn't vendored, as
// the rest of the package is.
func HoldsAny(typeChecker *checker.Checker, subject *checker.Type) bool {
	return holdsAny(typeChecker, subject, map[*checker.Type]bool{})
}

// holdsAny is HoldsAny over the types already asked.
// Mutates: seen holds the types already asked, so a recursive type is asked once
func holdsAny(typeChecker *checker.Checker, subject *checker.Type, seen map[*checker.Type]bool) bool {
	if subject == nil || seen[subject] {
		return false
	}
	seen[subject] = true
	flags := subject.Flags()
	if flags&checker.TypeFlagsAny != 0 {
		return true
	}
	if flags&(checker.TypeFlagsUnion|checker.TypeFlagsIntersection) != 0 {
		for _, member := range subject.Types() {
			if holdsAny(typeChecker, member, seen) {
				return true
			}
		}
		return false
	}
	if flags&checker.TypeFlagsObject == 0 {
		return false
	}
	if subject.ObjectFlags()&checker.ObjectFlagsReference != 0 {
		for _, argument := range typeChecker.GetTypeArguments(subject) {
			if holdsAny(typeChecker, argument, seen) {
				return true
			}
		}
		return false
	}
	for _, property := range typeChecker.GetPropertiesOfType(subject) {
		if holdsAny(typeChecker, checker.CheckerGetTypeOfSymbol(typeChecker, property), seen) {
			return true
		}
	}
	for _, index := range typeChecker.GetIndexInfosOfType(subject) {
		if holdsAny(typeChecker, index.ValueType(), seen) {
			return true
		}
	}
	if subject.ObjectFlags()&checker.ObjectFlagsAnonymous == 0 {
		return false
	}
	for _, signature := range append(GetCallSignatures(typeChecker, subject), GetConstructSignatures(typeChecker,
		subject)...) {
		for _, parameter := range signature.Parameters() {
			if holdsAny(typeChecker, checker.CheckerGetTypeOfSymbol(typeChecker, parameter), seen) {
				return true
			}
		}
		if holdsAny(typeChecker, typeChecker.GetReturnTypeOfSignature(signature), seen) {
			return true
		}
	}
	return false
}
