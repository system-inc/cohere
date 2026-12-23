package flow

import (
	"slices"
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

// TestOneDeclarationIsMatchedToItself: one declaration seen twice is matched, with no type parameter of its own left,
// and hands back each type parameter whose bound the target loosened. One whose own name is in its bound is open, and
// so is inferred where it fails. A walk that isn't offered the bounds, and one
// where no rule reports one, is told to infer where a bound fails. Two declarations are never matched, nor is one
// already given its type arguments.
func TestOneDeclarationIsMatchedToItself(test *testing.T) {
	test.Parallel()
	const dogs = "Filler<Dog>"
	const animals = "Filler<Animal>"
	for name, row := range map[string]struct {
		source, sourceMethod string
		target, targetMethod string
		matched              bool
		failed               []string
	}{
		"no bound":                             {dogs, "free", animals, "free", true, nil},
		"a narrower bound":                     {dogs, "bounded", animals, "bounded", true, []string{"A"}},
		"a wider bound":                        {animals, "bounded", dogs, "bounded", true, nil},
		"a narrower bound behind another":      {dogs, "chained", animals, "chained", true, []string{"A"}},
		"a wider bound behind another":         {animals, "chained", dogs, "chained", true, nil},
		"a bound that is another's name":       {animals, "crossed", dogs, "crossed", true, nil},
		"a narrower bound of the second alone": {dogs, "crossed", animals, "crossed", true, []string{"B"}},
		"a narrower bound that names itself":   {dogs, "selfBound", animals, "selfBound", false, nil},
		"a wider bound that names itself":      {animals, "selfBound", dogs, "selfBound", true, nil},
		"two declarations":                     {"Bounds", "animal", "Bounds", "dog", false, nil},
		"a declaration given its arguments":    {"typeof box", "", "typeof box<'a'>", "", false, nil},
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
					walker := NewWalker(typeChecker)
					walker.bounds = true
					matched, bounds := walker.matchedTo(source, target)
					if row.matched != (matched != nil) {
						test.Fatalf("matched %t, want %t", matched != nil, row.matched)
					}
					if matched != nil && len(matched.TypeParameters()) != 0 {
						test.Error("the matched signature still has type parameters of its own")
					}
					var failed []string
					for _, bound := range bounds {
						failed = append(failed, bound.name)
					}
					if !slices.Equal(failed, row.failed) {
						test.Errorf("the bounds of %v failed, want %v", failed, row.failed)
					}
					infers := !row.matched || len(row.failed) != 0
					walker.unjudged = 1
					if inside, _ := walker.matchedTo(source, target); infers != (inside == nil) {
						test.Errorf("where no rule reports a bound the walk infers: %t, want %t", inside == nil, infers)
					}
					walker.unjudged, walker.bounds = 0, false
					if unasked, _ := walker.matchedTo(source, target); infers != (unasked == nil) {
						test.Errorf("offered no bounds, the walk infers: %t, want %t", unasked == nil, infers)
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
		fails          bool
	}{
		"no bound on the source": {"none", "dog", false},
		"no bound on the target": {"dog", "none", true},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			withTypes(test, methodTypes, map[string]string{"bounds": "Bounds"},
				func(typeChecker *checker.Checker, named func(name string) *checker.Type) {
					source := onlySignature(test, typeChecker, named("bounds"), row.source)
					target := onlySignature(test, typeChecker, named("bounds"), row.target)
					if _, hold := NewWalker(typeChecker).failedBounds(source, target); row.fails == hold {
						test.Errorf("the bounds hold: %t, want a failure: %t", hold, row.fails)
					}
				})
		})
	}
}
