package flow

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// methodTypes are one interface's methods seen under two types, and functions that are generic in their own ways.
const methodTypes = `interface Animal { readonly name: string }
interface Dog extends Animal { readonly bark: 'woof' }
interface Filler<X> {
    free<A>(value: A): X;
    bounded<A extends X>(value: A): void;
    chained<A extends X, B extends { readonly value: A }>(value: B): void;
    crossed<A extends B, B extends X>(value: A, other: B): void;
    selfBound<A extends { readonly next: A; readonly held: X }>(value: A): void;
}
declare function box<A extends string>(value: A): { held: A };
interface Bounds {
    none<A>(value: A): void;
    dog<A extends Dog>(value: A): void;
    animal<A extends Animal>(value: A): void;
}`

// onlySignature is the one call signature of subjectType, or of its method where one is named.
func onlySignature(
	test *testing.T,
	typeChecker *checker.Checker,
	subjectType *checker.Type,
	method string,
) *checker.Signature {
	test.Helper()
	signed := subjectType
	if method != "" {
		property := checker.CheckerGetPropertyOfType(typeChecker, subjectType, method)
		if property == nil {
			test.Fatalf("no method %s", method)
		}
		signed = checker.CheckerGetTypeOfSymbol(typeChecker, property)
	}
	signatures := checker.CheckerGetSignaturesOfType(typeChecker, signed, checker.SignatureKindCall)
	if len(signatures) != 1 {
		test.Fatalf("%d signatures, want 1", len(signatures))
	}
	return signatures[0]
}

// TestAMethodIsMatchedToItselfWhereItsBoundsAllow: one declaration seen twice is matched, with no type parameter of its
// own left, unless a bound of the target's lets in an argument the source's doesn't. Two declarations never are, nor
// is one declaration already given its type arguments.
func TestAMethodIsMatchedToItselfWhereItsBoundsAllow(test *testing.T) {
	test.Parallel()
	const dogs = "Filler<Dog>"
	const animals = "Filler<Animal>"
	for name, row := range map[string]struct {
		source, sourceMethod string
		target, targetMethod string
		matched              bool
	}{
		"no bound":                             {dogs, "free", animals, "free", true},
		"a narrower bound":                     {dogs, "bounded", animals, "bounded", false},
		"a wider bound":                        {animals, "bounded", dogs, "bounded", true},
		"a narrower bound behind another":      {dogs, "chained", animals, "chained", false},
		"a wider bound behind another":         {animals, "chained", dogs, "chained", true},
		"a bound that is another's name":       {animals, "crossed", dogs, "crossed", true},
		"a narrower bound of the second alone": {dogs, "crossed", animals, "crossed", false},
		"a narrower bound that names itself":   {dogs, "selfBound", animals, "selfBound", false},
		"a wider bound that names itself":      {animals, "selfBound", dogs, "selfBound", true},
		"two declarations":                     {"Bounds", "animal", "Bounds", "dog", false},
		"a declaration given its arguments":    {"typeof box", "", "typeof box<'a'>", "", false},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			withTypes(test, methodTypes, map[string]string{"source": row.source, "target": row.target},
				func(typeChecker *checker.Checker, named func(name string) *checker.Type) {
					source := onlySignature(test, typeChecker, named("source"), row.sourceMethod)
					target := onlySignature(test, typeChecker, named("target"), row.targetMethod)
					if len(source.TypeParameters()) == 0 || source == target {
						test.Fatal("the source is not a generic signature of its own")
					}
					matched := NewWalker(typeChecker).matchedTo(source, target)
					if row.matched != (matched != nil) {
						test.Fatalf("matched %t, want %t", matched != nil, row.matched)
					}
					if matched != nil && len(matched.TypeParameters()) != 0 {
						test.Error("the matched signature still has type parameters of its own")
					}
				})
		})
	}
}

// TestAMissingBoundIsUnknown: every argument of an unbounded type parameter is allowed, so a source with no bound takes
// whatever a target's bound does, and a target with none may pass what a source's bound refuses. Two views of one
// declaration both have a bound or both have none, so this asks two declarations.
func TestAMissingBoundIsUnknown(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source, target string
		holds          bool
	}{
		"no bound on the source": {"none", "dog", true},
		"no bound on the target": {"dog", "none", false},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			withTypes(test, methodTypes, map[string]string{"bounds": "Bounds"},
				func(typeChecker *checker.Checker, named func(name string) *checker.Type) {
					source := onlySignature(test, typeChecker, named("bounds"), row.source)
					target := onlySignature(test, typeChecker, named("bounds"), row.target)
					if holds := NewWalker(typeChecker).boundsHold(source, target); holds != row.holds {
						test.Errorf("the bounds hold: %t, want %t", holds, row.holds)
					}
				})
		})
	}
}
