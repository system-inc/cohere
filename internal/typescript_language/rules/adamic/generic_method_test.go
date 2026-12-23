package adamic

import (
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestInvariantMutableReadsAGenericMethodsBounds: Adamic's programs on #v3jnc6w. Two views of one generic method have
// the same type parameters, and what differs may be only their bounds: a caller of `animals.fill` picks Animal, which
// the dogs' body never allowed, and barks. tsc 6.0.3 accepts each, and each throws in Node.
func TestInvariantMutableReadsAGenericMethodsBounds(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		id     string
	}{
		"a, the bound direct": {
			`interface Filler<X extends Animal> { fill<T extends X>(box: { value: T }): string }
declare const dogs: Filler<Dog>; const animals: Filler<Animal> = dogs;`,
			"methodParameterNarrowed",
		},
		"b, the bound through this": {
			`interface Row<X extends Animal> { readonly kept: X; admit<T extends this['kept']>(box: { value: T }): string }
declare const dogs: Row<Dog>; const animals: Row<Animal> = dogs;`,
			"methodParameterNarrowed",
		},
		"e, the bound through a second parameter": {
			`interface Pairer<X extends Animal> { pair<T extends X, K extends { value: T }>(box: K): string }
declare const dogs: Pairer<Dog>; const animals: Pairer<Animal> = dogs;`,
			"methodParameterNarrowed",
		},
		"f, no writable slot in sight": {
			`interface Greeter<X extends Animal> { greet<T extends X>(value: T): string }
declare const dogs: Greeter<Dog>; const animals: Greeter<Animal> = dogs;`,
			"methodParameterNarrowed",
		},
		// A function property is no method, so its parameter isn't judged by itself, and the slot inside it is.
		"a function property": {
			`interface Filler<X extends Animal> { fill: <T extends X>(box: { value: T }) => string }
declare const dogs: Filler<Dog>; const animals: Filler<Animal> = dogs;`,
			"mutableWidening",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := animals + fixture.source
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			result := runAdamic(test, InvariantMutable, source)
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, source, result, "dogs")
		})
	}
}

// TestInvariantMutableStaysCleanOnAGenericMethodSeenTwice: a generic method whose type parameters mean the same under
// both types hides nothing. The last two are clean because only one declaration given no type arguments is matched to
// itself: matched by order alone, First would be read as Second, and `box` as a function of `unknown`.
func TestInvariantMutableStaysCleanOnAGenericMethodSeenTwice(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"c, the source's bound wider": `interface Reader<in X extends Animal> { read<T extends X>(box: { value: T }): string }
declare const every: Reader<Animal>; const dogs: Reader<Dog> = every;`,
		"no bound": `interface Shelf<X> { readonly kept: X; swap<T>(box: { value: T }): T }
declare const dogs: Shelf<Dog>; const all: Shelf<Animal> = dogs;`,
		"two methods whose type parameters come in another order": `interface Pairs { pair<Second, First>(first: First, second: Second): void }
declare const pairs: { pair<First, Second>(first: First, second: Second): void }; const seen: Pairs = pairs;`,
		"a function given its type arguments": `declare function box<Value>(value: Value): { take: (value: Value) => void };
const strings: typeof box<string> = box;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if count := typeErrorCount(test, animals+source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			rule_testing.ExpectClean(test, runAdamic(test, InvariantMutable, animals+source))
		})
	}
}

// TestInvariantMutableKnownGapInAMethodsParameter: a known gap, pinned so that closing it is seen. Adamic's d and g1
// on #v3jnc6w each write a Cat into a box of dogs and throw in Node, and the rule is silent: the writable slot is
// inside a method's parameter, which is judged whole and never gone into (#bbtfx99), whether or not the method has a
// type parameter beside it.
func TestInvariantMutableKnownGapInAMethodsParameter(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"d, beside a type parameter": `interface Shelf<X extends Animal> { put<T>(tag: T, box: { value: X }): T }
declare const all: Shelf<Animal>; const dogs: Shelf<Dog> = all;`,
		"g1, with none": `interface Shelf<X extends Animal> { put(box: { value: X }): void }
declare const all: Shelf<Animal>; const dogs: Shelf<Dog> = all;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if count := typeErrorCount(test, animals+source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			rule_testing.ExpectClean(test, runAdamic(test, InvariantMutable, animals+source))
		})
	}
}

// seeAs is a generic function that returns its source, one interface over from, as the same interface over to.
func seeAs(declaration string, name string, from string, to string) string {
	return declaration + "\nexport function see<T extends { readonly value: number }>(source: " + name + "<" + from +
		">): " + name + "<" + to + "> { return source; }"
}

// TestIndexedAccessWriteReadsBesideAGenericMethodsTypeParameter: a generic method seen under two types is matched to
// itself, and what differs beside its type parameters is still judged, as Adamic's d has it on #v3jnc6w.
func TestIndexedAccessWriteReadsBesideAGenericMethodsTypeParameter(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		declaration string
		// from and to are what the interface holds on each side, a method's parameter being read the other way round.
		from, to string
	}{
		"what a method returns": {`interface Shelf<X> { swap<U>(tag: U): readonly [U, X] }`, "number", "T['value']"},
		"what a method takes":   {`interface Shelf<X> { swap<U>(tag: U, held: X): U }`, "T['value']", "number"},
		"what a function property returns": {
			`interface Shelf<X> { readonly swap: <U>(tag: U) => readonly [U, X] }`, "number", "T['value']",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := seeAs(fixture.declaration, "Shelf", fixture.from, fixture.to)
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			result := runAdamic(test, NoIndexedAccessWrite, source)
			rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
			expectSpans(test, source, result, "source")
		})
	}
}

// TestIndexedAccessWriteKnownGapInAGenericMethodsBound: a known gap, pinned so that closing it is seen. These are
// Adamic's a, e and f on #v3jnc6w with an indexed access as the source's bound: a caller of the wider view may pass
// any number where the source's body was promised a `T['value']`. tsc takes a number for a `T['value']`, which is the
// hole this rule is for, and so takes the one bound for the other, whether the walk infers there or matches.
func TestIndexedAccessWriteKnownGapInAGenericMethodsBound(test *testing.T) {
	test.Parallel()
	for name, declaration := range map[string]string{
		"a, the bound direct": `interface Filler<X> { fill<U extends X>(box: { value: U }): string }`,
		"e, the bound through a second parameter": `interface Filler<X> { fill<U extends X, K extends { value: U }>(` +
			`box: K): string }`,
		"f, no writable slot in sight": `interface Filler<X> { fill<U extends X>(value: U): string }`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := seeAs(declaration, "Filler", "T['value']", "number")
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			rule_testing.ExpectClean(test, runAdamic(test, NoIndexedAccessWrite, source))
		})
	}
}

// lateTypes is an interface whose first fields make a walk large, 300 pairs met, and whose `held` is five steps in,
// where the walk has three left. Filler's two instantiations differ, and no indexed access is among the fields.
func lateTypes(declarations string) string {
	return typesAfter(300, declarations)
}

// typesAfter is lateTypes with that many fields first, none for a walk that stays small.
func typesAfter(fields int, declarations string) string {
	var source strings.Builder
	source.WriteString(declarations + "\ninterface Late<Filler, Held> {\n")
	for field := range fields {
		index := strconv.Itoa(field)
		source.WriteString("    readonly f" + index + ": { readonly g" + index + ": Filler };\n")
	}
	source.WriteString("    readonly a: { readonly b: { readonly c: { readonly d: { readonly held: Held } } } };\n}\n")
	return source.String()
}

// TestIndexedAccessWriteFindsALateSlotInALargeWalk: late in a large walk, a pair that can lead to no indexed access in
// the steps left is passed by. Each row reaches its access by one more kind of step and on the walk's last, so a step
// the question leaves out, or a no given where the steps run out, loses the finding.
func TestIndexedAccessWriteFindsALateSlotInALargeWalk(test *testing.T) {
	test.Parallel()
	const declarations = `interface Getter<V> { get(): { readonly at: V } }
interface Putter<V> { put(value: { readonly at: V }): void }
interface End<V> { readonly at: { readonly end: V } }
interface Split<V> { get held(): End<V>; set held(value: 1 | End<V>) }`
	for name, row := range map[string]struct {
		held string
		// swapped is a parameter, whose pair has the other side as its target.
		swapped bool
		// from is what the source holds where it isn't held over number.
		from string
	}{
		"the slot itself":                         {held: `V`},
		"properties":                              {held: `{ readonly x: { readonly y: { readonly z: V } } }`},
		"an array's element":                      {held: `readonly { readonly x: { readonly y: V } }[]`},
		"a tuple's element":                       {held: `readonly [1, End<V>]`},
		"a map's value":                           {held: `ReadonlyMap<string, { readonly x: { readonly y: V } }>`},
		"a union's member":                        {held: `undefined | { readonly y: V }`},
		"an intersection's member":                {held: `(readonly V[]) & { readonly tag: 1 }`},
		"a function's return":                     {held: `() => { readonly x: { readonly y: V } }`},
		"a function's parameter":                  {held: `(value: End<V>) => void`, swapped: true},
		"a method's return":                       {held: `Getter<V>`},
		"a method's parameter":                    {held: `Putter<V>`, swapped: true},
		"an accessor":                             {held: `Split<V>`},
		"a type that holds itself on the way out": {held: `Chain<V>`},
		// The library's own `call`, which every function has, is generic and takes a V for its type parameter from a
		// part of the target the walk doesn't go into, a `this`.
		"a function's call": {
			held: `{ call(this: (this: V) => void, held: unknown): void }`, from: `(this: number) => void`,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			chain := "\ninterface Chain<V> { readonly self: Chain<V>; readonly next: { readonly end: V } }"
			alias := "\ntype Held<V> = " + row.held + ";\n"
			from, to := "Late<1, Held<number>>", "Late<number, Held<T['value']>>"
			if row.from != "" {
				from = "Late<1, " + row.from + ">"
			}
			if row.swapped {
				from, to = "Late<1, Held<T['value']>>", "Late<number, Held<number>>"
			}
			source := lateTypes(declarations+chain) + alias +
				"export function see<T extends { readonly value: number }>(source: " + from + "): " + to +
				" { return source; }\n"
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			result := runAdamic(test, NoIndexedAccessWrite, source)
			rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
			expectSpans(test, source, result, "source")
		})
	}
}

// TestIndexedAccessWriteFindsASlotAUnionCollapsesInto: a union or an intersection over a method's own type parameters
// may become one type once the walk instantiates the method, and what it holds is then a step nearer than it stood.
// Each row's A and B both become `T['value']`, from two parameters too far in for the walk to come to, and the slot it
// collapses into is on the walk's last step. A large walk finds each as a small one does. The first two are
// system_cohere_lint's on #v3jnc6w.
func TestIndexedAccessWriteFindsASlotAUnionCollapsesInto(test *testing.T) {
	test.Parallel()
	const declarations = `interface Of<V> { readonly of: V }
interface Maybe<V> { readonly of?: V }
type Give<V> = () => V;
type One<V> = readonly [V];
interface Far<V> { readonly p: { readonly p: { readonly p: { readonly p: V } } } }
interface Either { take<A, B>(first: Of<A>, second: Of<B>, either: A | B): void }
interface Both { take<A, B>(first: Of<A>, second: Of<B>, both: A & B): void }
interface Plain<V> { take(first: Of<V>, second: Of<V>, either: number): void }
type Generic = <A, B>(first: Far<A>, second: Far<B>) => (slot: Held<A, B>) => void;
type Taken<V> = (first: Far<V>, second: Far<V>) => (slot: Seen) => void;
`
	for name, row := range map[string]struct {
		// held is the slot's type over A and B, and seen what the other side puts in it.
		held, seen string
		// from and to are the two sides where the row names its own, in place of Generic and Taken.
		from, to string
	}{
		"a union of two type parameters": {
			held: "A | B", seen: "number", from: "{ readonly x: Either }", to: "{ readonly x: Plain<T['value']> }",
		},
		"an intersection of two type parameters": {
			held: "A & B", seen: "number", from: "{ readonly x: Both }", to: "{ readonly x: Plain<T['value']> }",
		},
		"a union of two objects":             {held: "Of<A> | Of<B>", seen: "Of<number>"},
		"an intersection of two objects":     {held: "Of<A> & Of<B>", seen: "Of<number>"},
		"a union with an intersection in it": {held: "Of<A> | (Of<A> & Of<B>)", seen: "Of<number>"},
		"a union under a property":           {held: "Of<A | B>", seen: "Of<number>"},
		"a union of two functions":           {held: "Give<A> | Give<B>", seen: "Give<number>"},
		"a union of two arrays":              {held: "readonly A[] | readonly B[]", seen: "readonly number[]"},
		"a union spread into a tuple":        {held: "readonly [...(One<A> | One<B>)]", seen: "One<number>"},
		"a union of two sets":                {held: "ReadonlySet<A> | ReadonlySet<B>", seen: "ReadonlySet<number>"},
		"optional members made required":     {held: "Required<Maybe<A> | Maybe<B>>", seen: "Of<number>"},
		"a mapped type over known keys":      {held: "{ readonly [Key in 'of']: A | B }", seen: "Of<number>"},
	} {
		for _, fields := range []int{0, 300} {
			test.Run(name+" after "+strconv.Itoa(fields)+" fields", func(test *testing.T) {
				test.Parallel()
				from, to := "Generic", "Taken<T['value']>"
				if row.from != "" {
					from, to = row.from, row.to
				}
				slot := "type Held<A, B> = " + row.held + ";\ntype Seen = " + row.seen + ";"
				source := typesAfter(fields, declarations+slot) +
					"export function see<T extends { readonly value: number }>(source: Late<1, " + from +
					">): Late<number, " + to + "> { return source; }\n"
				if count := typeErrorCount(test, source); count != 0 {
					test.Fatalf("tsgo diagnostics: %d, want 0", count)
				}
				result := runAdamic(test, NoIndexedAccessWrite, source)
				rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
				expectSpans(test, source, result, "source")
			})
		}
	}
}

// TestOnlyAWalkForIndexedAccessesLeavesALatePair: invariant-mutable reports slots that are no indexed access, so its
// walk is asked nothing late, and a hole five steps into a large type is found.
func TestOnlyAWalkForIndexedAccessesLeavesALatePair(test *testing.T) {
	test.Parallel()
	source := animals + lateTypes("") + `
declare const kennel: Late<1, { pet: Dog }>;
const pen: Late<number, { pet: Animal }> = kennel;`
	if count := typeErrorCount(test, source); count != 0 {
		test.Fatalf("tsgo diagnostics: %d, want 0", count)
	}
	result := runAdamic(test, InvariantMutable, source)
	rule_testing.ExpectFindings(test, result, "mutableWidening")
	expectSpans(test, source, result, "kennel")
}
