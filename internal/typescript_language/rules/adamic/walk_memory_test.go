package adamic

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// twoMembers is a program with two members of one type written where `ONE` and `TWO` stand in source: two fields, or
// two members of a union.
type twoMembers struct {
	source string
	one    string
	two    string
}

// inEachOrder is the program with its two members as listed and swapped.
func (members twoMembers) inEachOrder() map[string]string {
	return map[string]string{
		"as listed": strings.NewReplacer("ONE", members.one, "TWO", members.two).Replace(members.source),
		"swapped":   strings.NewReplacer("ONE", members.two, "TWO", members.one).Replace(members.source),
	}
}

// heldTwice is one shape holding an Out in each of two members, and a value of it seen wider. In is what a method
// takes, which is widened the other way.
func heldTwice(one string, two string) twoMembers {
	return twoMembers{animals + `
interface Box<X> { pet: X }
interface Held<In, Out> { ONE; TWO }
declare const dogs: Held<Animal, Dog>;
const seen: Held<Dog, Animal> = dogs;`, one, two}
}

// TestAWalkJudgesEverySlotOfTheSameTwoTypes: a pair of types is fine in one slot and a hole in another, so the walk
// asks its judge at each slot it meets them in, whichever comes first (#ks3mzze). Every row is a program tsc 6.0.3
// accepts and Node throws a TypeError on, in both orders.
func TestAWalkJudgesEverySlotOfTheSameTwoTypes(test *testing.T) {
	test.Parallel()
	noIndexedAccessWrite := func(test *testing.T, source string) rule_testing.Result {
		test.Helper()
		return runAdamic(test, NoIndexedAccessWrite, source)
	}
	noOptionalWidening := func(test *testing.T, source string) rule_testing.Result {
		test.Helper()
		return runWideningGuarded(test, map[string]string{"Case.ts": source}, exactConstGuardsOn)
	}
	noVoidWidening := func(test *testing.T, source string) rule_testing.Result {
		test.Helper()
		return runAdamic(test, NoVoidWidening, source)
	}
	nominalClass := func(test *testing.T, source string) rule_testing.Result {
		test.Helper()
		return runAdamic(test, NominalClass, source)
	}
	for name, row := range map[string]struct {
		run     func(test *testing.T, source string) rule_testing.Result
		members twoMembers
		id      string
		span    string
	}{
		"a readonly field and a mutable one": {
			runInvariantMutable, heldTwice(`readonly first: Out`, `second: Out`), "mutableWidening", "dogs",
		},
		"a function's return and a mutable field": {
			runInvariantMutable, heldTwice(`readonly make: () => Out`, `pet: Out`), "mutableWidening", "dogs",
		},
		"a method's parameter and a mutable field": {
			runInvariantMutable, heldTwice(`put(pet: In): void`, `pet: Out`), "mutableWidening", "dogs",
		},
		"the same types at two depths": {
			runInvariantMutable, heldTwice(`readonly inner: { readonly pet: Out }`, `pet: Out`),
			"mutableWidening", "dogs",
		},
		// The parameter is judged whole and not gone into, so what lies inside the field is still to be walked.
		"a method's parameter and a readonly field holding a hole": {
			runInvariantMutable, heldTwice(`put(box: Box<In>): void`, `readonly box: Box<Out>`),
			"mutableWidening", "dogs",
		},
		// T's own `value` is a T['value'], and its `other` is any number.
		"a type parameter's own property and another": {
			noIndexedAccessWrite,
			twoMembers{
				`interface Two { readonly value: number; readonly other: number }
function view<T extends Two>(source: T): { ONE; TWO } { return source; }`,
				`readonly value: T['value']`, `readonly other: T['value']`,
			}, "indexedAccessWrite", "source",
		},
		// Loose.inner can be swapped for a value hiding `y`, and First.fixed can't.
		"an exact part and one that can be swapped": {
			noOptionalWidening,
			twoMembers{
				`const Shared = { x: 1 };
const Loose = { inner: Shared };
const First = { fixed: Shared, loose: Loose } as const;
interface View { readonly x: number; readonly y?: string }
const seen: { ONE; TWO } = First;`,
				`readonly fixed: View`, `readonly loose: { readonly inner: View }`,
			}, "optionalWidening", "First",
		},
		"a promise proven empty and one that isn't": {
			noVoidWidening,
			twoMembers{
				`interface Both<X> { ONE; TWO }
const hidden: () => void = () => 'x';
async function quiet(): Promise<void> {}
async function loud(): Promise<void> { return hidden(); }
const both = { quiet, loud };
const seen: Both<number | void> = both;`,
				`readonly quiet: () => Promise<X>`, `readonly loud: () => Promise<X>`,
			}, "voidWidening", "both",
		},
		// A pair found wrong is still wrong for a union's next member.
		"two members of a union sharing a mutable field": {
			runInvariantMutable,
			twoMembers{
				animals + `declare const dogs: { pets: Dog[] };
const seen: ONE | TWO = dogs;`,
				`{ pets: Animal[] }`, `{ pets: Animal[]; name?: string }`,
			}, "mutableWidening", "dogs",
		},
		// nominal-class reads nothing of a slot but its two types, so only a union brings it one it must judge again.
		"two members of a union sharing a class": {
			nominalClass,
			twoMembers{
				animals + `class Kennel<X> { pet: X; constructor(pet: X) { this.pet = pet; } }
declare const dogs: { readonly home: Kennel<Dog> };
const seen: ONE | TWO = dogs;`,
				`{ readonly home: Kennel<Animal> }`, `{ readonly home: Kennel<Animal>; readonly name?: string }`,
			}, "typeArgumentsDiffer", "dogs",
		},
	} {
		for order, source := range row.members.inEachOrder() {
			test.Run(name+", "+order, func(test *testing.T) {
				test.Parallel()
				if count := typeErrorCount(test, source); count != 0 {
					test.Fatalf("%d type errors, so it is not a program tsc accepts", count)
				}
				result := row.run(test, source)
				rule_testing.ExpectFindings(test, result, row.id)
				expectSpans(test, source, result, row.span)
			})
		}
	}
}

// TestAWalkFindsAShedMarkerInEachMemberOfAUnion: exact-parameter-reach's walk, run by single-spread, asks again of a
// pair it found wrong under a union's first member, as every other judge's does.
func TestAWalkFindsAShedMarkerInEachMemberOfAUnion(test *testing.T) {
	test.Parallel()
	rows := map[string]exactRow{}
	for order, source := range (twoMembers{
		`class Marked {
	merge(shape: ExactType<{ a: number }>): object { return { ...base, ...shape }; }
}
interface Loose { merge(shape: { a: number }): object }
declare const held: { readonly schema: Marked };
const seen: ONE | TWO = held;`,
		`{ readonly schema: Loose }`, `{ readonly schema: Loose; readonly name?: string }`,
	}).inEachOrder() {
		rows[order] = exactRow{source, []string{"seenAsUnmarked"}, []string{"held"}}
	}
	runExactRows(test, rows)
}

// TestAWalkJudgesAPairMetAgainInsideItself: a type that holds itself is met again in its own slot, and is judged there
// and not gone into twice. A mutable slot can take a ring of animals, whose pet the dogs then bark (Node, #ks3mzze).
func TestAWalkJudgesAPairMetAgainInsideItself(test *testing.T) {
	test.Parallel()
	const ring = animals + `interface Ring<X> { readonly pet: X; next: Ring<X> }
interface Fixed<X> { readonly pet: X; readonly next: Fixed<X> }
declare const dogs: Ring<Dog>;
declare const fixed: Fixed<Dog>;
`
	test.Run("in a mutable slot", func(test *testing.T) {
		test.Parallel()
		source := ring + `const seen: Ring<Animal> = dogs;`
		result := runInvariantMutable(test, source)
		rule_testing.ExpectFindings(test, result, "mutableWidening")
		expectSpans(test, source, result, "dogs")
	})
	test.Run("in a readonly slot", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectClean(test, runInvariantMutable(test, ring+`const seen: Fixed<Animal> = fixed;`))
	})
}

// TestAWalkStaysCleanWhereNoSlotOfTheSameTwoTypesIsAHole: the shapes above with nothing to write, in both orders.
func TestAWalkStaysCleanWhereNoSlotOfTheSameTwoTypesIsAHole(test *testing.T) {
	test.Parallel()
	for name, members := range map[string]twoMembers{
		"two readonly fields":              heldTwice(`readonly first: Out`, `readonly second: Out`),
		"a function's return and a field":  heldTwice(`readonly make: () => Out`, `readonly pet: Out`),
		"a method's parameter and a field": heldTwice(`put(pet: In): void`, `readonly pet: Out`),
		// The value is fine as the member that only reads it.
		"a union with a member that only reads": {
			animals + `declare const dogs: { pets: Dog[] };
const seen: ONE | TWO = dogs;`,
			`{ pets: Animal[] }`, `{ readonly pets: readonly Animal[] }`,
		},
	} {
		for order, source := range members.inEachOrder() {
			test.Run(name+", "+order, func(test *testing.T) {
				test.Parallel()
				rule_testing.ExpectClean(test, runInvariantMutable(test, source))
			})
		}
	}
}

// TestAPairWithSplitWriteTypesIsGoneIntoAtEveryMeeting: an accessor pair and a field of the same two read types are
// each walked into, though the first is met at the walk's last step, where what it holds is out of reach. Each row is
// accepted by tsc 6.0.3 and throws in Node.
func TestAPairWithSplitWriteTypesIsGoneIntoAtEveryMeeting(test *testing.T) {
	test.Parallel()
	const deep = animals + `interface Pen<X> { readonly home: { pet: X } }
interface Deep<X> {
	readonly a: { readonly b: { readonly c: { readonly d: { readonly e: { readonly f: X } } } } };
}
declare const pen: Pen<Dog>;
`
	for name, source := range map[string]string{
		"a deep field, then an accessor pair": deep + `class Yard {
	declare readonly deep: Deep<{ readonly kept: Pen<Dog> }>;
	get held(): Pen<Dog> { return pen; }
	set held(value: Pen<Animal> | null) { void value; }
}
interface Seen {
	readonly deep: Deep<{ readonly kept: Pen<Animal> }>;
	get held(): Pen<Animal>;
	set held(value: Pen<Animal> | null);
}
declare const yard: Yard;
const seen: Seen = yard;`,
		"a deep accessor pair, then a field": deep + `class Door {
	get kept(): Pen<Dog> { return pen; }
	set kept(value: Pen<Animal> | null) { void value; }
}
interface SeenDoor { get kept(): Pen<Animal>; set kept(value: Pen<Animal> | null) }
declare const yard: { readonly deep: Deep<Door>; readonly held: Pen<Dog> };
const seen: { readonly deep: Deep<SeenDoor>; readonly held: Pen<Animal> } = yard;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("%d type errors, so it is not a program tsc accepts", count)
			}
			result := runInvariantMutable(test, source)
			rule_testing.ExpectFindings(test, result, "mutableWidening")
			expectSpans(test, source, result, "yard")
		})
	}
}
