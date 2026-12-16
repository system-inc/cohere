package type_checking

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// HoldsAny reports whether a type is `any` or holds it anywhere a value of the type can carry one, at any depth: a
// member of a union or an intersection, a type argument of a reference (`any[]`, `Promise<any>`), and, for an object
// type, the type of each property, each index signature's value, and each call or construct signature's parameters
// and return, so `{ a: any }`, `() => any` and an `interface Holder<T> { get(): any }` answer too.
//
// A type the default library declares is not walked into, only its type arguments, decided by its declarations'
// source files as rule.IsSymbolFromDefaultLibrary decides it: lib gives Array's methods a `thisArg?: any` and Date's
// toJSON a `key?: any` no value of ours carries, so `string[]` and `Date` hold none. A package's declaration files are
// walked as the program's are. With no program, nothing is taken for lib's and everything is walked.
//
// The rule asking declares ReadsDefaultLibrary. It isn't vendored, as the rest of the package is.
func HoldsAny(typeChecker *checker.Checker, program rule.Program, subject *checker.Type) bool {
	return holdsAny(typeChecker, program, subject, map[*checker.Type]bool{})
}

// holdsAny is HoldsAny over the types already asked.
// Mutates: seen holds the types already asked, so a recursive type is asked once
func holdsAny(
	typeChecker *checker.Checker,
	program rule.Program,
	subject *checker.Type,
	seen map[*checker.Type]bool,
) bool {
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
			if holdsAny(typeChecker, program, member, seen) {
				return true
			}
		}
		return false
	}
	if flags&checker.TypeFlagsObject == 0 {
		return false
	}
	declared := subject.Symbol()
	if subject.ObjectFlags()&checker.ObjectFlagsReference != 0 {
		for _, argument := range typeChecker.GetTypeArguments(subject) {
			if holdsAny(typeChecker, program, argument, seen) {
				return true
			}
		}
		if subject.Target() != nil {
			declared = subject.Target().Symbol()
		}
	}
	if program != nil && declaredInDefaultLibrary(program, declared) {
		return false
	}
	for _, property := range typeChecker.GetPropertiesOfType(subject) {
		if holdsAny(typeChecker, program, checker.CheckerGetTypeOfSymbol(typeChecker, property), seen) {
			return true
		}
	}
	for _, index := range typeChecker.GetIndexInfosOfType(subject) {
		if holdsAny(typeChecker, program, index.ValueType(), seen) {
			return true
		}
	}
	for _, signature := range append(GetCallSignatures(typeChecker, subject), GetConstructSignatures(typeChecker,
		subject)...) {
		for _, parameter := range signature.Parameters() {
			if holdsAny(typeChecker, program, checker.CheckerGetTypeOfSymbol(typeChecker, parameter), seen) {
				return true
			}
		}
		if holdsAny(typeChecker, program, typeChecker.GetReturnTypeOfSignature(signature), seen) {
			return true
		}
	}
	return false
}

// declaredInDefaultLibrary reports whether a type's symbol has a declaration in a default library file, as
// rule.IsSymbolFromDefaultLibrary decides it. A type with no symbol is no library's.
func declaredInDefaultLibrary(program rule.Program, symbol *ast.Symbol) bool {
	return symbol != nil && rule.IsSymbolFromDefaultLibrary(program, symbol)
}
