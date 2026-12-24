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

// TestAWalkGoesIntoAPairAgainWhereItsPartsAreHeld: a value just built has slots no one else holds, so the walk passes
// them by, and the same two types held by someone are walked in full, whichever comes first. Every row is a program tsc
// 6.0.3 accepts and Node throws a TypeError on (#ks3mzze).
func TestAWalkGoesIntoAPairAgainWhereItsPartsAreHeld(test *testing.T) {
	test.Parallel()
	const held = animals + `interface Pen<X> { pet: X }
interface Crate<X> { readonly pets: X[] }
interface Ring<X> { pet: X; readonly next: Ring<X> | undefined }
const kennel: Dog[] = [rex];
`
	one := func(source string) twoMembers { return twoMembers{source: held + source} }
	for name, row := range map[string]struct {
		members twoMembers
		id      string
		span    string
	}{
		"a pen a function builds and one it holds": {twoMembers{
			held + `const pen: Pen<Dog> = { pet: rex };
const yard = { make: (): Pen<Dog> => ({ pet: rex }), home: pen };
const seen: { ONE; TWO } = yard;`,
			`readonly make: () => Pen<Animal>`, `readonly home: Pen<Animal>`,
		}, "mutableWidening", "yard"},
		// Both crates are built, and only one of them holds an array built with it.
		"a literal's own array and one it was given": {twoMembers{
			held + `const fresh = (): Crate<Dog> => ({ pets: [rex] });
const given = (): Crate<Dog> => ({ pets: kennel });
const yard = { fresh, given };
const seen: { ONE; TWO } = yard;`,
			`readonly fresh: () => Crate<Animal>`, `readonly given: () => Crate<Animal>`,
		}, "mutableWidening", "yard"},
		// Seen as a tuple, the crate is the first literal alone, and as an array it is either of the two.
		"a literal alone and beside another": {twoMembers{
			held + `const make = (): readonly [Crate<Dog>, Crate<Dog>] => [{ pets: [rex] }, { pets: kennel }];
const yard = { one: make, all: make };
const seen: { ONE; TWO } = yard;`,
			`readonly one: () => readonly [Crate<Animal>, object]`, `readonly all: () => readonly Crate<Animal>[]`,
		}, "mutableWidening", "yard"},
		// Two lists of two crates start with the same one: the first row, and the first crate of each row. Only the
		// second list has the crate that holds the kennel's own array.
		"two lists that start with one literal": {twoMembers{
			held + `type Rows = readonly [readonly [Crate<Dog>, Crate<Dog>], readonly [Crate<Dog>]];
const make = (): Rows => [[{ pets: [rex] }, { pets: [rex] }], [{ pets: kennel }]];
const yard = { one: make, all: make };
const seen: { ONE; TWO } = yard;`,
			`readonly one: () => readonly [readonly Crate<Animal>[], object]`,
			`readonly all: () => readonly (readonly [Crate<Animal>, ...object[]])[]`,
		}, "mutableWidening", "yard"},
		// Sink<X>['put'] is the method's own type in a field, whose parameters the walk pairs as a function's.
		"a method and a field of its type": {twoMembers{
			held + `interface Sink<X> { ONE; TWO }
declare const dogs: Sink<Dog>;
const seen: Sink<Animal> = dogs;`,
			`readonly run: Sink<X>['put']`, `put(pet: X): void`,
		}, "methodParameterNarrowed", "dogs"},
		// The pet lies in a member of the union the two slots hold, and that member's own slots are the held pen's.
		"a pen that may be missing, built and held": {twoMembers{
			held + `class DogPen { pet: Dog = rex; }
declare const pen: Pen<Dog> | undefined;
const yard = { make: (): Pen<Dog> | undefined => new DogPen(), home: pen };
const seen: { ONE; TWO } = yard;`,
			`readonly make: () => Pen<Animal> | undefined`, `readonly home: Pen<Animal> | undefined`,
		}, "mutableWidening", "yard"},
		// The held tag has nothing to write, so the walk goes on, and into the crate after it in full.
		"a crate after a tag built and held": {twoMembers{
			held + `interface Tag<X> { readonly pet: X }
class DogTag { readonly pet: Dog = rex; }
declare const tag: Tag<Dog>;
declare const crate: Crate<Dog>;
const yard = { make: (): Tag<Dog> => new DogTag(), tag, crate };
const seen: { ONE; TWO; readonly crate: Crate<Animal> } = yard;`,
			`readonly make: () => Tag<Animal>`, `readonly tag: Tag<Animal>`,
		}, "mutableWidening", "yard"},
		"a new ring and the one it holds": {one(`class DogRing {
	pet: Dog = rex;
	readonly next: DogRing | undefined;
	constructor(next: DogRing | undefined) { this.next = next; }
}
declare const first: DogRing;
const seen: Ring<Animal> = new DogRing(first);`), "mutableWidening", "new DogRing(first)"},
		"a new element and the one it holds": {one(`declare const first: Ring<Dog>;
const all: Ring<Animal>[] = [...['a'].map((): Ring<Dog> => ({ pet: rex, next: first }))];`),
			"mutableWidening", "['a'].map((): Ring<Dog> => ({ pet: rex, next: first }))"},
	} {
		orders := row.members.inEachOrder()
		if row.members.one == "" {
			orders = map[string]string{"in the one order it has": row.members.source}
		}
		for order, source := range orders {
			test.Run(name+", "+order, func(test *testing.T) {
				test.Parallel()
				if count := typeErrorCount(test, source); count != 0 {
					test.Fatalf("%d type errors, so it is not a program tsc accepts", count)
				}
				result := runInvariantMutable(test, source)
				rule_testing.ExpectFindings(test, result, row.id)
				expectSpans(test, source, result, row.span)
			})
		}
	}
	test.Run("two pens a function builds", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectClean(test, runInvariantMutable(test, held+
			`const yard = { one: (): Pen<Dog> => ({ pet: rex }), two: (): Pen<Dog> => ({ pet: rex }) };
const seen: { readonly one: () => Pen<Animal>; readonly two: () => Pen<Animal> } = yard;`))
	})
}

// TestAWalkMeetsNothingLaterForASecondLook: what a type holds is met as near the top as if the type were gone into
// once, though it comes back just built after it was held, or held after it was built. Going into it again on the way
// would meet its last field first two steps deeper, past the walk's end, and pass it by at the top (#y1hm78d). Each
// row's hole lies at the walk's last step, a write that throws in Node.
func TestAWalkMeetsNothingLaterForASecondLook(test *testing.T) {
	test.Parallel()
	const rings = animals + `interface Far<X> {
	readonly a: { readonly b: { readonly c: { readonly d: { readonly e: { readonly f: { pet: X } } } } } };
}
declare const far: Far<Dog>;
`
	for name, row := range map[string]struct{ source, span string }{
		"held, after it was built": {`class DogRing {
	readonly next: DogRing | undefined = undefined;
	readonly far: Far<Dog> = far;
}
interface Rings { readonly next: Rings | undefined; readonly far: Far<Animal> }
const seen: Rings = new DogRing();`, "new DogRing()"},
		"built, after it was held": {`class DogRing {
	readonly copy = (): DogRing => new DogRing();
	readonly far: Far<Dog> = far;
}
interface Rings { readonly copy: () => Rings; readonly far: Far<Animal> }
declare const dogs: DogRing;
const seen: Rings = dogs;`, "dogs"},
		"written as a literal, after it was built": {`class DogRing {
	readonly copy: () => DogRing = (): DogRing => ({ copy: this.copy, far: far });
	readonly far: Far<Dog> = far;
}
interface Rings { readonly copy: () => Rings; readonly far: Far<Animal> }
const seen: Rings = new DogRing();`, "new DogRing()"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := rings + row.source
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("%d type errors, so it is not a program tsc accepts", count)
			}
			result := runInvariantMutable(test, source)
			rule_testing.ExpectFindings(test, result, "mutableWidening")
			expectSpans(test, source, result, row.span)
		})
	}
}

// TestAWalkJudgesALiteralsOwnSlotsAfterTheSamePairJustBuilt: a value built out of view covers what lies inside the same
// one written as a literal, and not its own slots, which the first may have met past the walk's last step. Here the far
// shelf's `home` lies one step too deep, and the near one's a step from the top. tsc 6.0.3 accepts it, and a Cat put in
// the near shelf's kennel throws in Node.
func TestAWalkJudgesALiteralsOwnSlotsAfterTheSamePairJustBuilt(test *testing.T) {
	test.Parallel()
	for order, source := range (twoMembers{
		animals + `interface Shelf<X> { readonly home: X }
interface Deep<X> {
	readonly a: { readonly b: { readonly c: { readonly d: { readonly e: { readonly f: X } } } } };
}
class Kennel<X> { pet: X; constructor(pet: X) { this.pet = pet; } }
declare const mine: Kennel<Dog>;
class DogShelf { readonly home: Kennel<Dog> = mine; }
const far = (): Shelf<Kennel<Dog>> => new DogShelf();
const near = (): Shelf<Kennel<Dog>> => ({ home: mine });
const yard = { deep: { a: { b: { c: { d: { e: { f: far } } } } } }, near };
const seen: { ONE; TWO } = yard;`,
		`readonly deep: Deep<() => Shelf<Kennel<Animal>>>`, `readonly near: () => Shelf<Kennel<Animal>>`,
	}).inEachOrder() {
		test.Run(order, func(test *testing.T) {
			test.Parallel()
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("%d type errors, so it is not a program tsc accepts", count)
			}
			result := runAdamic(test, NominalClass, source)
			rule_testing.ExpectFindings(test, result, "typeArgumentsDiffer")
			expectSpans(test, source, result, "yard")
		})
	}
}

// TestAWalkKnownGapPastASpread: a known gap, pinned so that closing it is seen. A spread's own `pets` is written again
// after it, so the walk passes that field by, and doesn't come back for it in the copy a spread litter makes of its
// own type. tsc 6.0.3 accepts it and Node throws. With nothing written after it, the spread is reported.
func TestAWalkKnownGapPastASpread(test *testing.T) {
	test.Parallel()
	const litters = animals + `const kennel: Dog[] = [rex];
class Litter { readonly pets: Dog[] = kennel; readonly copy = (): Litter => new Litter(); }
declare const litter: Litter;
interface Litters { readonly pets: Animal[]; readonly copy: () => Litters }
`
	source := litters + `const seen: Litters = { ...litter, pets: [] };`
	if count := typeErrorCount(test, source); count != 0 {
		test.Fatalf("%d type errors, so it is not a program tsc accepts", count)
	}
	rule_testing.ExpectClean(test, runInvariantMutable(test, source))
	held := litters + `const seen: Litters = { ...litter };`
	rule_testing.ExpectFindings(test, runInvariantMutable(test, held), "mutableWidening")
}
