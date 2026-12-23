package adamic

import (
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// boundPrograms are Adamic's programs on #v3jnc6w, a to f and h1 to h4. Two views of one generic function have the same
// type parameters, and what differs may be only their bounds: a caller of `animals.fill` picks Animal, which the dogs'
// body never allowed, and it barks. tsc 6.0.3 accepts each, as a method and as a property, and each throws in Node.
var boundPrograms = map[string]struct {
	source string
	// slot is the type parameter the finding names, and span the value being widened.
	slot string
	span string
}{
	"a, the bound direct": {
		animals + `interface Filler<X extends Animal> { fill<T extends X>(box: { value: T }): string }
declare const dogs: Filler<Dog>; const animals: Filler<Animal> = dogs;`,
		"dogs.fill<T>", "dogs",
	},
	"b, the bound through this": {
		animals + `interface Row<X extends Animal> {
    readonly kept: X;
    admit<T extends this['kept']>(box: { value: T }): string;
}
declare const dogs: Row<Dog>; const animals: Row<Animal> = dogs;`,
		"dogs.admit<T>", "dogs",
	},
	"e, the bound through a second parameter": {
		animals + `interface Pairer<X extends Animal> { pair<T extends X, K extends { value: T }>(box: K): string }
declare const dogs: Pairer<Dog>; const animals: Pairer<Animal> = dogs;`,
		"dogs.pair<T>", "dogs",
	},
	"f, no writable slot in sight": {
		animals + `interface Greeter<X extends Animal> { greet<T extends X>(value: T): string }
declare const dogs: Greeter<Dog>; const animals: Greeter<Animal> = dogs;`,
		"dogs.greet<T>", "dogs",
	},
	"a writable slot in a function property's parameter": {
		animals + `interface Filler<X extends Animal> { fill: <T extends X>(box: { value: T }) => string }
declare const dogs: Filler<Dog>; const animals: Filler<Animal> = dogs;`,
		"dogs.fill<T>", "dogs",
	},
	"h1, a method's return": {
		`interface Maker<K extends string> { make<T extends { readonly kind: K }>(from: T): { readonly kind: T['kind'] } }
declare const onlyA: Maker<'a'>; const every: Maker<string> = onlyA;`,
		"onlyA.make<T>", "onlyA",
	},
	"h2, a function property's return": {
		`interface Maker<K extends string> { make: <T extends { readonly kind: K }>(from: T) => { readonly kind: T['kind'] } }
declare const onlyA: Maker<'a'>; const every: Maker<string> = onlyA;`,
		"onlyA.make<T>", "onlyA",
	},
	"h3, a function property's readonly parameter": {
		animals + `interface Filler<X extends Animal> { fill: <T extends X>(box: { readonly value: T }) => string }
declare const dogs: Filler<Dog>; const animals: Filler<Animal> = dogs;`,
		"dogs.fill<T>", "dogs",
	},
	"h3, its types written in place": {
		`interface Filler<X extends { readonly name: string }> { fill: <T extends X>(box: { readonly value: T }) => string }
declare const dogs: Filler<{ readonly name: string; readonly bark: () => string }>;
const animals: Filler<{ readonly name: string }> = dogs;`,
		"dogs.fill<T>", "dogs",
	},
	"h4, a type parameter no parameter shows": {
		`interface Source<K extends string> { read: <T extends { readonly kind: K }>() => { readonly kind: T['kind'] } }
declare const onlyA: Source<'a'>; const every: Source<string> = onlyA;`,
		"onlyA.read<T>", "onlyA",
	},
}

// TestInvariantMutableReadsAGenericFunctionsBounds: each of Adamic's programs is reported once, at the widening, by the
// name of the type parameter whose bound the wider type loosened.
func TestInvariantMutableReadsAGenericFunctionsBounds(test *testing.T) {
	test.Parallel()
	for name, fixture := range boundPrograms {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if count := typeErrorCount(test, fixture.source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			result := runAdamic(test, InvariantMutable, fixture.source)
			rule_testing.ExpectFindings(test, result, "typeParameterNarrowed")
			expectSpans(test, fixture.source, result, fixture.span)
			if message := result.Diagnostics[0].Message.Description; !strings.Contains(message, "`"+fixture.slot+"`") {
				test.Errorf("the message does not name %s: %s", fixture.slot, message)
			}
		})
	}
}

// TestTscRefusesABoundWrittenPlainly: Adamic's two controls on #v3jnc6w. The same functions with nothing for tsc to
// erase are its own to refuse, one whose parameter is the interface's X itself and one that is two declarations, so the
// rows above are the shape tsc lets through.
func TestTscRefusesABoundWrittenPlainly(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"i4, no type parameter of its own": `interface Filler<X extends Animal> { fill: (value: X) => string }
declare const dogs: Filler<Dog>; export const seen: Filler<Animal> = dogs;`,
		"i5, two declarations": `declare const dogs: <T extends Dog>(value: T) => string;
export const seen: <T extends Animal>(value: T) => string = dogs;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if count := typeErrorCount(test, animals+source); count != 1 {
				test.Errorf("tsgo diagnostics: %d, want 1", count)
			}
		})
	}
}

// TestNominalClassKeepsAPackagesGenericMethod: Adamic's i3 on #v3jnc6w. invariant-mutable goes into no class instance,
// so a bound behind one is never offered it, and nominal-class reports the pair for its type arguments. The class is a
// package's, which is where that rule leaves some calls unjudged.
func TestNominalClassKeepsAPackagesGenericMethod(test *testing.T) {
	test.Parallel()
	source := `import { Kennel } from 'kennel';
declare const dogs: Kennel<{ readonly name: string; readonly bark: () => string }>;
export const seen: Kennel<{ readonly name: string }> = dogs;`
	files := map[string]string{
		"Case.ts": source,
		"node_modules/kennel/package.json": `{ "name": "kennel", "version": "1.0.0", "type": "module", ` +
			`"types": "index.d.ts" }`,
		"node_modules/kennel/index.d.ts": `export declare class Kennel<X extends { readonly name: string }> {
    constructor(use: (value: X) => string);
    run<T extends X>(value: T): { readonly text: string };
}`,
	}
	nominal := runAdamicIn(test, NominalClass, files, "Case.ts")
	if len(nominal.Diagnostics) != 1 {
		test.Fatalf("nominal-class found %d, want 1", len(nominal.Diagnostics))
	}
	expectSpans(test, source, nominal, "dogs")
	rule_testing.ExpectClean(test, runAdamicIn(test, InvariantMutable, files, "Case.ts"))
}

// schemaTypes is Zod's `pipe` with nothing else of Zod in it: what it returns holds the caller's own T's optout. The
// method before it takes a parameter that differs, so the walk has been inside one by the time it comes to pipe.
const schemaTypes = `interface Schema<Out> {
    readonly out?: Out;
    readonly optout: 'optional' | undefined;
    each(visit: (held: Out) => void): void;
    pipe<T extends Schema<Out>>(target: T): { readonly optout: T['optout'] };
}
declare const flag: Schema<boolean>;
`

// runIndexedAccessWriteBeside runs adamic/no-indexed-access-write over source with adamic/invariant-mutable set as
// setting says, and no-unsafe-return off, so that every site is walked, the top of a file among them.
func runIndexedAccessWriteBeside(
	test *testing.T,
	source string,
	setting rule_testing.GuardSetting,
) rule_testing.Result {
	test.Helper()
	files := map[string]string{"Case.ts": source}
	for name, contents := range adamicSupport {
		files[name] = contents
	}
	return rule_testing.RunTypedFilesGuarded(test, NoIndexedAccessWrite, files, "Case.ts",
		rule.Given[rule.NoOptions]{}, rule_testing.Guards{
			noIndexedAccessWriteGuard: rule_testing.GuardOffHere, noIndexedAccessWriteBoundGuard: setting,
		})
}

// TestIndexedAccessWriteLeavesAFailedBoundToInvariantMutable: a Schema<boolean> seen as a Schema<unknown> loosens the
// bound of pipe's T, and nothing else. In Node the piped schema's optout is always the caller's T's, so no slot of T's
// is filled with less. The bound is the hole, and invariant-mutable reports it at each of these sites. Where that rule
// is off for the file nothing else would, and where it only warns this rule's error would become a warning, so T is
// read as its bound in either and the site is reported, true or not.
func TestIndexedAccessWriteLeavesAFailedBoundToInvariantMutable(test *testing.T) {
	test.Parallel()
	for name, site := range map[string]string{
		"the top of a file":  "export const seen: Schema<unknown> = flag;",
		"a static field":     "export class Store { static readonly seen: Schema<unknown> = flag; }",
		"a method":           "export class Store { seen(): Schema<unknown> { return flag; } }",
		"a generic function": "export function see<Value>(value: Value): [Value, Schema<unknown>] { return [value, flag]; }",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := schemaTypes + site
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			left := runIndexedAccessWriteBeside(test, source, rule_testing.GuardOnHereOffElsewhere)
			rule_testing.ExpectClean(test, left)
			for _, setting := range []rule_testing.GuardSetting{
				rule_testing.GuardOffHere, rule_testing.GuardWarnsHere,
			} {
				alone := runIndexedAccessWriteBeside(test, source, setting)
				rule_testing.ExpectFindings(test, alone, "indexedAccessWrite")
				expectSpans(test, source, alone, "flag")
			}
			bound := runAdamic(test, InvariantMutable, source)
			rule_testing.ExpectFindings(test, bound, "typeParameterNarrowed")
			expectSpans(test, source, bound, "flag")
		})
	}
}

// TestIndexedAccessWriteKnownFalseFindingAtAnOpenBound: a known false finding, pinned so that taking it away is seen,
// which is #y1hm78d's to do. It is what `z.boolean().optional()` seen as a `z.ZodType` still gives inside a class or a
// generic function. The schema `or` returns holds what First does, so pipe's bound on it is open, and the walk reads
// pipe's T as that bound. In Node the piped schema's optout is the caller's T's here too, and nothing goes wrong.
func TestIndexedAccessWriteKnownFalseFindingAtAnOpenBound(test *testing.T) {
	test.Parallel()
	source := `type Output<Held> = Held extends { readonly out: infer Out } ? Out : never;
interface Schema<Out> {
    readonly out: Out;
    readonly optout: 'optional' | undefined;
    or<First extends Schema<unknown>>(first: First): Schema<Out | Output<First>>;
    pipe<T extends Schema<Out>>(target: T): { readonly optout: T['optout'] };
}
declare const flag: Schema<boolean>;
export class Store { static readonly seen: Schema<unknown> = flag; }`
	if count := typeErrorCount(test, source); count != 0 {
		test.Fatalf("tsgo diagnostics: %d, want 0", count)
	}
	result := runIndexedAccessWriteBeside(test, source, rule_testing.GuardOnEverywhere)
	rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
	expectSpans(test, source, result, "flag")
	if message := result.Diagnostics[0].Message.Description; !strings.Contains(message, `T["optout"]`) {
		test.Errorf("the message names another slot: %s", message)
	}
}

// openForms is a form read by its keys, as Structure's useForm hands it to an onSubmit handler, and Data the type a
// shape of schemas describes, its optional keys and its required ones flattened into one.
const openForms = `interface Form<Values> {
    readonly read: <Key extends keyof Values & string>(key: Key) => Values[Key];
}
type Handler<Values> = (properties: { value: Values; form: Form<Values> }) => unknown;
interface Schema<Out> { readonly out: Out }
type Shapes = Readonly<Record<string, Schema<unknown>>>;
type Output<Field> = Field extends Schema<infer Out> ? Out : never;
type Flatten<Whole> = { [Key in keyof Whole]: Whole[Key] };
type Data<Shape extends Shapes> = Flatten<
    { [Key in keyof Shape as undefined extends Output<Shape[Key]> ? Key : never]?: Output<Shape[Key]> } & {
        [Key in keyof Shape as undefined extends Output<Shape[Key]> ? never : Key]: Output<Shape[Key]>;
    }
>;
`

// TestABoundWithATypeParameterLeftOpenIsNotJudged: `NoInfer<Values>` is Values, so each pair of views here is one
// type, and no bound is loosened. The checker can't show that one bound fits the other while Values is open, so "not
// assignable" says nothing, and neither rule reports it.
func TestABoundWithATypeParameterLeftOpenIsNotJudged(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"NoInfer over two halves": openForms + `export function see<Left, Right>(held: Form<Left & Right>): ` +
			`Form<NoInfer<Left & Right>> { return held; }`,
		"useForm's submit handler": openForms + `export function see<Shape extends Shapes>(
    held: Handler<NoInfer<Data<Shape>>> | undefined,
): Handler<Data<Shape>> | undefined {
    return held;
}`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			rule_testing.ExpectClean(test, runAdamic(test, InvariantMutable, source))
			rule_testing.ExpectClean(test, runIndexedAccessWriteBeside(test, source, rule_testing.GuardOnEverywhere))
		})
	}
}

// TestAnOpenBoundIsReadAsItIsWithNoneJudged: where a bound that fails still holds a type parameter, the walk infers,
// so each rule says what it says with no bound judged. The first two are open only inside a property, one on each side.
// The last is a `T['value']` itself, and its source is given a number or undefined.
func TestAnOpenBoundIsReadAsItIsWithNoneJudged(test *testing.T) {
	test.Parallel()
	const rows = `interface Rows<X> { add<Row extends { readonly held: X }>(row: Row): void }
export function see<Kind extends Animal>(held: `
	allowed := animals + rows + `Rows<Kind>): Rows<Animal> { return held; }`
	picked := animals + rows + `Rows<Dog>): Rows<Kind> { return held; }`
	for _, source := range []string{allowed, picked} {
		result := runAdamic(test, InvariantMutable, source)
		rule_testing.ExpectFindings(test, result, "methodParameterNarrowed")
		expectSpans(test, source, result, "held")
	}

	const declaration = `interface Filler<X> { fill<U extends X>(value: U): string }`
	access := seeAs(declaration, "Filler", "T['value']", "number | undefined")
	written := runIndexedAccessWriteBeside(test, access, rule_testing.GuardOnEverywhere)
	rule_testing.ExpectFindings(test, written, "indexedAccessWrite")
	expectSpans(test, access, written, "source")
	for _, source := range []string{allowed, picked, access} {
		if count := typeErrorCount(test, source); count != 0 {
			test.Fatalf("tsgo diagnostics: %d, want 0", count)
		}
	}
}

// TestInvariantMutableKnownGapInAnOpenBound: a known gap, pinned so that closing it is seen. ob2 is Adamic's on
// #nxbvnaz: called as `widen<'a' | 'b', 'a'>`, it hands a maker that knows only 'a' to a caller who may pass a 'b', and
// it throws in Node. The bound the maker needs is B, an open type parameter, so the walk doesn't judge it, though
// nothing but B fits one. ob3 is the same with no function around it, and its closed bound is reported.
func TestInvariantMutableKnownGapInAnOpenBound(test *testing.T) {
	test.Parallel()
	const maker = `interface Maker<K extends string> {
    readonly make: <T extends { readonly kind: K }>(from: T) => string;
}
`
	open := maker + `export function widen<A extends string, B extends A>(narrow: Maker<B>): Maker<A> {
    return narrow;
}`
	closed := maker + `declare const only: Maker<'a'>;
export const wide: Maker<'a' | 'b'> = only;`
	for _, source := range []string{open, closed} {
		if count := typeErrorCount(test, source); count != 0 {
			test.Fatalf("tsgo diagnostics: %d, want 0", count)
		}
	}
	rule_testing.ExpectClean(test, runAdamic(test, InvariantMutable, open))
	result := runAdamic(test, InvariantMutable, closed)
	rule_testing.ExpectFindings(test, result, "typeParameterNarrowed")
	expectSpans(test, closed, result, "only")
}

// TestInvariantMutableJudgesAClosedBoundBesideAnOpenOne: a function with a bound of each kind that fails is reported at
// the closed one, which is a hole whatever the open one is.
func TestInvariantMutableJudgesAClosedBoundBesideAnOpenOne(test *testing.T) {
	test.Parallel()
	source := animals + `interface Both<X, Values> {
    readonly put: <Key extends keyof Values & string, T extends X>(key: Key, value: T) => void;
}
export function see<Left, Right>(held: Both<Dog, Left & Right>): Both<Animal, NoInfer<Left & Right>> {
    return held;
}`
	if count := typeErrorCount(test, source); count != 0 {
		test.Fatalf("tsgo diagnostics: %d, want 0", count)
	}
	result := runAdamic(test, InvariantMutable, source)
	rule_testing.ExpectFindings(test, result, "typeParameterNarrowed")
	expectSpans(test, source, result, "held")
	if message := result.Diagnostics[0].Message.Description; !strings.Contains(message, "`held.put<T>`") {
		test.Errorf("the message does not name the closed bound: %s", message)
	}
}

// TestAJudgedBoundHidesNoSlot: a value seen as one of two types is wrong when both are. The first is wrong for its
// bound, Animal where the value allows Dog, and the second for a parameter of the same two types. Recorded as met, the
// bound would have the second passed by, and the site with it.
func TestAJudgedBoundHidesNoSlot(test *testing.T) {
	test.Parallel()
	source := animals + `interface Filler<X> { readonly fill: <T extends X>(box: { readonly value: T }) => string }
interface Taker<X> { take(value: X): void }
interface Both<X> extends Filler<X>, Taker<X> {}
declare const dogs: Both<Dog>;
export const seen: Filler<Animal> | Taker<Animal> = dogs;`
	if count := typeErrorCount(test, source); count != 0 {
		test.Fatalf("tsgo diagnostics: %d, want 0", count)
	}
	result := runAdamic(test, InvariantMutable, source)
	rule_testing.ExpectFindings(test, result, "typeParameterNarrowed")
	expectSpans(test, source, result, "dogs")
}

// TestIndexedAccessWriteKeepsWhatInvariantMutableCannotSee: invariant-mutable judges a method's parameter whole
// (#bbtfx99) and leaves a class instance to nominal-class, so a bound that fails inside either is one it never reports,
// and this rule still says what inferring finds there. The wide shelf's body asks a maker for a 'b' and is handed the
// 'a' one, a TypeError in Node that tsc accepts and no other rule reports. The class is Adamic's i3 on #nxbvnaz with
// what it returns written as T's own, which a project with nominal-class off would hear of from this rule alone.
func TestIndexedAccessWriteKeepsWhatInvariantMutableCannotSee(test *testing.T) {
	test.Parallel()
	const make = "make<T extends { readonly kind: K }>(from: T): { readonly kind: T['kind'] }"
	for name, source := range map[string]string{
		"inside a method's parameter": "interface Maker<K extends string> { " + make + ` }
interface Shelf<K extends string> { use(maker: Maker<K>): string }
declare const held: Shelf<string>;
export const seen: Shelf<'a'> = held;`,
		"inside a class instance": "declare class Maker<K extends string> { " + make + ` }
declare const held: Maker<'a'>;
export const seen: Maker<string> = held;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			result := runIndexedAccessWriteBeside(test, source, rule_testing.GuardOnEverywhere)
			rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
			expectSpans(test, source, result, "held")
			rule_testing.ExpectClean(test, runAdamic(test, InvariantMutable, source))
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
			// With invariant-mutable on the walk judges a bound that fails, and with it off it infers there.
			for _, setting := range []rule_testing.GuardSetting{
				rule_testing.GuardOnEverywhere, rule_testing.GuardOffHere,
			} {
				result := runIndexedAccessWriteBeside(test, source, setting)
				rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
				expectSpans(test, source, result, "source")
			}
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
