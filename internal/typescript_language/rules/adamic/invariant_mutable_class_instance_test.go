package adamic

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// runInvariantMutableBeside runs adamic/invariant-mutable over Case.ts in files, beside Adamic's own support, with
// adamic/nominal-class set as classes says and the rule itself as own says.
func runInvariantMutableBeside(
	test *testing.T,
	files map[string]string,
	classes rule_testing.GuardSetting,
	own rule_testing.GuardSetting,
) rule_testing.Result {
	test.Helper()
	all := map[string]string{}
	for name, contents := range adamicSupport {
		all[name] = contents
	}
	for name, contents := range files {
		all[name] = contents
	}
	return rule_testing.RunTypedFilesGuarded(test, InvariantMutable, all, "Case.ts", rule.Given[rule.NoOptions]{},
		rule_testing.Guards{invariantMutableClassGuard: classes, invariantMutableName: own})
}

// messagesOf is what each finding says, by its id.
func messagesOf(result rule_testing.Result) string {
	var text strings.Builder
	for _, diagnostic := range result.Diagnostics {
		text.WriteString(diagnostic.Message.Id + ": " + diagnostic.Message.Description + "\n")
	}
	return text.String()
}

// runInvariantMutable runs the rule over source with no settings, which reads as nominal-class off, and holds it to the
// same findings with that rule on: a row through here has no class instance the two rules share.
func runInvariantMutable(test *testing.T, source string) rule_testing.Result {
	test.Helper()
	alone := runAdamic(test, InvariantMutable, source)
	beside := runInvariantMutableBeside(test, map[string]string{"Case.ts": source},
		rule_testing.GuardOnEverywhere, rule_testing.GuardOnEverywhere)
	expectSpans(test, source, beside, spans(source, alone)...)
	if messagesOf(alone) != messagesOf(beside) {
		test.Errorf("with nominal-class off the rule says\n%s\nand on\n%s", messagesOf(alone), messagesOf(beside))
	}
	return alone
}

// classSettings is how nominal-class and this rule can be set for one file, and whether this rule then takes over the
// pairs nominal-class would report: only where that rule is off or less severe.
var classSettings = map[string]struct {
	classes, own rule_testing.GuardSetting
	takesOver    bool
}{
	"nominal-class off":                 {rule_testing.GuardOffHere, rule_testing.GuardOnEverywhere, true},
	"nominal-class at a warning":        {rule_testing.GuardWarnsHere, rule_testing.GuardOnEverywhere, true},
	"nominal-class at an error":         {rule_testing.GuardOnEverywhere, rule_testing.GuardOnEverywhere, false},
	"nominal-class off elsewhere":       {rule_testing.GuardOnHereOffElsewhere, rule_testing.GuardOnEverywhere, false},
	"this rule warns, that one off":     {rule_testing.GuardOffHere, rule_testing.GuardWarnsHere, true},
	"both rules at a warning":           {rule_testing.GuardWarnsHere, rule_testing.GuardWarnsHere, false},
	"this rule warns, that at an error": {rule_testing.GuardOnEverywhere, rule_testing.GuardWarnsHere, false},
}

// expectTakenOver holds a row to one finding of this rule, id at span naming slot, wherever it takes over from
// nominal-class, to silence wherever it doesn't, and to a finding of nominal-class's own, so no setting loses the hole.
func expectTakenOver(test *testing.T, files map[string]string, id string, span string, slot string) {
	test.Helper()
	source := files["Case.ts"]
	for name, setting := range classSettings {
		result := runInvariantMutableBeside(test, files, setting.classes, setting.own)
		if !setting.takesOver {
			if len(result.Diagnostics) != 0 {
				test.Errorf("%s: expected no findings, got\n%s", name, messagesOf(result))
			}
			continue
		}
		if got := result.MessageIds(); len(got) != 1 || got[0] != id {
			test.Errorf("%s: the findings are %v, want one %s", name, got, id)
			continue
		}
		expectSpans(test, source, result, span)
		if message := result.Diagnostics[0].Message.Description; !strings.Contains(message, "`"+slot+"`") {
			test.Errorf("%s: the message does not name `%s`: %s", name, slot, message)
		}
	}
	if nominal := runAdamicIn(test, NominalClass, files, "Case.ts"); len(nominal.Diagnostics) == 0 {
		test.Error("nominal-class reports nothing here, so there is nothing to take over")
	}
}

// expectLeftToNominalClass is a row silent with nominal-class on and one finding, id at span, with it off.
func expectLeftToNominalClass(test *testing.T, source string, id string, span string) {
	test.Helper()
	files := map[string]string{"Case.ts": source}
	rule_testing.ExpectClean(test,
		runInvariantMutableBeside(test, files, rule_testing.GuardOnEverywhere, rule_testing.GuardOnEverywhere))
	alone := runInvariantMutableBeside(test, files, rule_testing.GuardOffHere, rule_testing.GuardOnEverywhere)
	rule_testing.ExpectFindings(test, alone, id)
	expectSpans(test, source, alone, span)
}

// expectNoTypeErrors holds a row to a program tsc accepts, since what tsc refuses is no hole of a rule's.
func expectNoTypeErrors(test *testing.T, files map[string]string) {
	test.Helper()
	if len(files) > 1 {
		// typeErrorCount reads one file; a row with a package beside it is checked whole.
		ambientCheckTypes(test, files)
		return
	}
	if count := typeErrorCount(test, files["Case.ts"]); count != 0 {
		test.Fatalf("tsgo diagnostics: %d, want 0", count)
	}
}

// pets is the vocabulary Adamic's private-member programs share, and a Kennel holding one of them.
const pets = `class Animal { readonly name: string = 'a'; }
class Dog extends Animal { bark(): string { return 'woof'; } }
class Cat extends Animal { purr(): string { return 'purr'; } }
class Kennel<X> { held: X; constructor(held: X) { this.held = held; } }
`

// TestInvariantMutableTakesOverWhatNominalClassWouldReport: #pkjhz78. Each row but p5 is accepted by tsc and throws in
// Node, and nominal-class reports each. Nominal and p1 to p5 are Adamic's.
func TestInvariantMutableTakesOverWhatNominalClassWouldReport(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source, id, span, slot string
	}{
		"Nominal, a slot holding a class": {`class Kennel<X> { held: X; constructor(held: X) { this.held = held; } }
interface Dog { readonly name: string; readonly bark: () => string }
interface Animal { readonly name: string }
interface Yard<X> { kennel: Kennel<X> }
const dogs: Yard<Dog> = { kennel: new Kennel<Dog>({ name: 'Rex', bark: () => 'woof' }) };
export const animals: Yard<Animal> = dogs;
animals.kennel.held = { name: 'Tom' };`, "mutableWidening", "dogs", "dogs.kennel"},
		"p1, a private member of another instance": {pets + `class Yard<T> {
    private readonly held: T[];
    constructor(first: T) { this.held = [first]; }
    lend(other: Yard<T>): void { const mine = this.held[0]; if(mine !== undefined) { other.held.push(mine); } }
}
const dogs = new Yard<Dog>(new Dog()); const animals = new Yard<Animal>(new Animal());
animals.lend(dogs);`, "mutableWidening", "dogs", "dogs.held[]"},
		"p2, a private member reached in brackets": {pets + `class Yard<T> {
    private readonly held: T[];
    constructor(first: T) { this.held = [first]; }
    last(): T | undefined { return this.held.at(-1); }
}
const dogs = new Yard<Dog>(new Dog()); const animals: Yard<Animal> = dogs;
animals['held'].push(new Animal());`, "mutableWidening", "dogs", "dogs.held[]"},
		"p3, a # member of another instance": {pets + `class Yard<T> {
    readonly #held: T[];
    constructor(first: T) { this.#held = [first]; }
    lend(other: Yard<T>): void { const mine = this.#held[0]; if(mine !== undefined) { other.#held.push(mine); } }
}
const dogs = new Yard<Dog>(new Dog()); const animals = new Yard<Animal>(new Animal());
animals.lend(dogs);`, "mutableWidening", "dogs", "dogs.#held[]"},
		"p4, a protected member a static function writes": {pets + `class Yard<T> {
    protected readonly held: T[];
    constructor(first: T) { this.held = [first]; }
    static spoil(yard: Yard<Animal>): void { yard.held.push(new Animal()); }
}
const dogs = new Yard<Dog>(new Dog()); Yard.spoil(dogs);`, "mutableWidening", "dogs", "dogs.held[]"},
		// Runs right in Node: nothing but this reaches the member. Reported as nominal-class reports it.
		"p5, a # member only this reaches": {pets + `class Yard<T> {
    readonly #held: T[];
    constructor(first: T) { this.#held = [first]; }
    last(): T | undefined { return this.#held.at(-1); }
}
const dogs = new Yard<Dog>(new Dog());
export const animals: Yard<Animal> = dogs;`, "mutableWidening", "dogs", "dogs.#held[]"},
		"a class of the same shape": {pets + `
class AnimalShelter { admit(animal: Animal): string { return animal.name; } }
class DogShelter { admit(dog: Dog): string { return dog.bark(); } }
const dogs = new DogShelter(); export const all: AnimalShelter = dogs;`,
			"methodParameterNarrowed", "dogs", "dogs.admit(dog)"},
		"a value that is no instance": {pets + `const dogs: { held: Dog } = { held: new Dog() };
export const all: Kennel<Animal> = dogs;`, "mutableWidening", "dogs", "dogs.held"},
		"a union, asked member by member": {pets + `declare const either: Kennel<Dog> | Kennel<Cat>;
export const all: Kennel<Animal> = either;`, "mutableWidening", "either", "either.held"},
		"an intersection holding a class": {pets + `declare const dogs: Kennel<Dog> & { readonly tag?: string };
export const all: Kennel<Animal> & { readonly tag?: string } = dogs;`, "mutableWidening", "dogs", "dogs.held"},
		"an instance inside an instance": {pets + `class Yard<X> {
    readonly kennel: Kennel<X>;
    constructor(kennel: Kennel<X>) { this.kennel = kennel; }
}
declare const dogs: Yard<Dog>; export const all: Yard<Animal> = dogs;`, "mutableWidening", "dogs", "dogs.kennel.held"},
		"a type parameter bounded by one": {
			pets + `export function widen<Held extends Kennel<Dog>>(kennel: Held): Kennel<Animal> { return kennel; }`,
			"mutableWidening", "kennel", "kennel.held",
		},
		"a generic function's bound inside one": {pets + `class Barker<X extends Animal> {
    readonly use: <T extends X>(value: T) => string;
    constructor(use: <T extends X>(value: T) => string) { this.use = use; }
}
const dogs = new Barker<Dog>((value) => value.bark()); export const all: Barker<Animal> = dogs;`,
			"typeParameterNarrowed", "dogs", "dogs.use<T>"},
		// Recursive classes, each of which ends.
		"a linked list": {pets + `class Link<T> {
    readonly next: Link<T> | null = null;
    value: T;
    constructor(value: T) { this.value = value; }
}
declare const dogs: Link<Dog>; export const all: Link<Animal> = dogs;`, "mutableWidening", "dogs", "dogs.value"},
		"a class whose method takes itself": {pets + `class Same<T> {
    readonly value: T;
    constructor(value: T) { this.value = value; }
    equals(other: Same<T>): boolean { return other === this; }
}
declare const dogs: Same<Dog>; export const all: Same<Animal> = dogs;`,
			"methodParameterNarrowed", "dogs", "dogs.equals(other)"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{"Case.ts": row.source}
			expectNoTypeErrors(test, files)
			expectTakenOver(test, files, row.id, row.span, row.slot)
		})
	}
}

// TestInvariantMutableHearsNothingNewWhereNominalClassAccepts: a pair nominal-class accepts is gone into at no setting,
// and what it reports with nothing in it to write is no hole of this rule's.
func TestInvariantMutableHearsNothingNewWhereNominalClassAccepts(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a type parameter bounded by the class itself": pets +
			`export function keep<Held extends Kennel<Animal>>(kennel: Held): Kennel<Animal> { return kennel; }`,
		// Not sound, and silent at every setting: writing a Cat to all.pets fills the dogs, a TypeError in Node.
		"a known gap, a subclass that narrows a field": pets + `class Pound { pets: Animal[] = []; }
class DogPound extends Pound { override pets: Dog[] = []; }
declare const dogs: DogPound; export const all: Pound = dogs;`,
		"an accepted instance inside one taken over": pets + `class Pound { pets: Animal[] = []; }
class DogPound extends Pound { override pets: Dog[] = []; }
class Shown<X> { readonly value: X; constructor(value: X) { this.value = value; } }
declare const dogs: Shown<DogPound>; export const all: Shown<Pound> = dogs;`,
		"a union of subclasses": pets + `declare const either: Dog | Cat; export const all: Animal = either;`,
		// Recursive, and read-only all the way down, which the walk has to come to the end of to say so.
		"a tree of readonly fields": pets + `class Tree<T> {
    readonly parent: Tree<T> | null = null;
    readonly children: readonly Tree<T>[] = [];
    readonly value: T;
    constructor(value: T) { this.value = value; }
}
declare const dogs: Tree<Dog>; export const all: Tree<Animal> = dogs;`,
		"a class that nests itself deeper": pets + `class Nest<T> {
    readonly inner: Nest<Nest<T>> | null = null;
    readonly listed: Nest<readonly T[]> | null = null;
    readonly value: T;
    constructor(value: T) { this.value = value; }
}
declare const dogs: Nest<Dog>; export const all: Nest<Animal> = dogs;`,
		// The default library's own, each used rightly, and classes that extend them.
		"Map":     pets + `declare const dogs: Map<string, Dog>; export const all: ReadonlyMap<string, Animal> = dogs;`,
		"Promise": pets + `declare const dog: Promise<Dog>; export const animal: Promise<Animal> = dog;`,
		"Date":    `declare const date: Date; export const seen: { getTime(): number } = date;`,
		"HTMLElement": `/// <reference lib="dom" />
declare const box: HTMLDivElement; export const element: HTMLElement = box; export const node: Node = box;`,
		"classes that extend the library's": `/// <reference lib="dom" />
` + pets + `class Registry<X> extends Map<string, X> { readonly title: string = ''; }
class DogRegistry extends Registry<Dog> {}
class Clock extends Date { readonly zone: string = ''; }
class Watch extends Clock { readonly strap: string = ''; }
class Later<X> extends Promise<X> { readonly label: string = ''; }
class Button extends HTMLElement { label = ''; }
class Fancy extends Button { glow = true; }
declare const registry: DogRegistry; declare const watch: Watch; declare const later: Later<Dog>; declare const fancy: Fancy;
export const one: Registry<Dog> = registry; export const two: ReadonlyMap<string, Animal> = registry;
export const three: Clock = watch; export const four: Date = watch;
export const five: Later<Animal> = later; export const six: Promise<Animal> = later;
export const seven: Button = fancy; export const eight: HTMLElement = fancy;`,
		"a class holding the library's": `/// <reference lib="dom" />
` + pets + `class Holder<X> {
    readonly when: Date = new Date();
    readonly all: ReadonlyMap<string, X> = new Map();
    readonly later: Promise<X>;
    readonly element: HTMLElement;
    constructor(later: Promise<X>, element: HTMLElement) { this.later = later; this.element = element; }
}
declare const dogs: Holder<Dog>; export const all: Holder<Animal> = dogs;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{"Case.ts": source}
			ambientCheckTypes(test, files)
			expectSilentAtEverySetting(test, files)
		})
	}
}

// expectSilentAtEverySetting holds a row to no finding of this rule's however the two rules are set.
func expectSilentAtEverySetting(test *testing.T, files map[string]string) {
	test.Helper()
	for name, setting := range classSettings {
		result := runInvariantMutableBeside(test, files, setting.classes, setting.own)
		if len(result.Diagnostics) != 0 {
			test.Errorf("%s: expected no findings, got\n%s", name, messagesOf(result))
		}
	}
}

// nodeTypes is the part of Node's types two rows need, as @types/node declares it: a Socket is a Duplex whose
// destroyed is readonly in the one and writable in the other, and an AsyncLocalStorage takes what it gives.
var nodeTypes = map[string]string{
	"node_modules/node-types/package.json": `{ "name": "node-types", "version": "1.0.0", "type": "module", ` +
		`"types": "index.d.ts" }`,
	"node_modules/node-types/index.d.ts": `export declare class Duplex { destroyed: boolean; write(chunk: string): boolean; }
export declare class Socket extends Duplex { readonly destroyed: boolean; }
export declare class AsyncLocalStorage<T> { getStore(): T | undefined; run<R>(store: T, callback: () => R): R; }`,
}

// withNodeTypes is source beside nodeTypes.
func withNodeTypes(source string) map[string]string {
	files := map[string]string{"Case.ts": source}
	for name, contents := range nodeTypes {
		files[name] = contents
	}
	return files
}

// TestInvariantMutableOnNodesClasses: a Socket seen as a Duplex is right, since a write to destroyed through the wider
// view lands in Node, and nominal-class accepts it. An AsyncLocalStorage of Dogs seen as one of Animals is run with a
// Cat, and a TypeError in Node.
func TestInvariantMutableOnNodesClasses(test *testing.T) {
	test.Parallel()
	test.Run("Socket seen as Duplex", func(test *testing.T) {
		test.Parallel()
		files := withNodeTypes(`import { Duplex, Socket } from 'node-types';
const socket = new Socket();
export const stream: Duplex = socket;`)
		expectNoTypeErrors(test, files)
		expectSilentAtEverySetting(test, files)
	})
	test.Run("AsyncLocalStorage", func(test *testing.T) {
		test.Parallel()
		files := withNodeTypes(`import { AsyncLocalStorage } from 'node-types';
` + pets + `const dogs = new AsyncLocalStorage<Dog>();
export const all: AsyncLocalStorage<Animal> = dogs;`)
		expectNoTypeErrors(test, files)
		expectTakenOver(test, files, "methodParameterNarrowed", "dogs", "dogs.run(store)")
	})
}

// TestInvariantMutableCannotSeeWhatElseSilencesNominalClass: a call nominal-class's uncheckedCalls names, and a line a
// comment disables it on, are each silent there with that rule at an error, and this rule's error where it only warns.
func TestInvariantMutableCannotSeeWhatElseSilencesNominalClass(test *testing.T) {
	test.Parallel()
	const start = `import { Kennel, nameOf } from 'kennel';
declare const dogs: Kennel<{ readonly name: string; readonly bark: () => string }>;
`
	for name, source := range map[string]string{
		"an allowed call": start + `export const name = nameOf(dogs);`,
		"a disabled line": start + `// eslint-disable-next-line adamic/nominal-class -- only read through this view
export const seen: Kennel<{ readonly name: string }> = dogs; nameOf;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{
				"Case.ts": source,
				"node_modules/kennel/package.json": `{ "name": "kennel", "version": "1.0.0", "type": "module", ` +
					`"types": "index.d.ts" }`,
				"node_modules/kennel/index.d.ts": `export declare class Kennel<X> { held: X; constructor(held: X); }
export declare function nameOf(kennel: Kennel<{ readonly name: string }>): string;`,
			}
			expectNoTypeErrors(test, files)
			for classes, reports := range map[rule_testing.GuardSetting]bool{
				rule_testing.GuardWarnsHere: true, rule_testing.GuardOnEverywhere: false,
			} {
				result := runInvariantMutableBeside(test, files, classes, rule_testing.GuardOnEverywhere)
				if !reports {
					rule_testing.ExpectClean(test, result)
					continue
				}
				rule_testing.ExpectFindings(test, result, "mutableWidening")
				expectSpans(test, source, result, "dogs")
			}
			if name != "an allowed call" {
				return
			}
			allowed := NominalClassOptions{UncheckedCalls: []PackageAllowance{
				{Package: "kennel", Version: "1.0.0", Declaration: "nameOf"},
			}}
			rule_testing.ExpectClean(test, rule_testing.RunTypedFilesWithSetupAndOptions(
				test, NominalClass, files, "Case.ts", allowed, writeAdamicSupport(test),
			))
		})
	}
}

// TestInvariantMutableKnownFalseFindingInTheIteratorClass: a known false finding, pinned so that taking it away is
// seen. The library's one class compares what `includes` is given and never reads it as a Dog, and nothing goes wrong
// in Node. nominal-class reports the same line where it's on, and this rule does where the target is the library's
// interface, whatever nominal-class says.
func TestInvariantMutableKnownFalseFindingInTheIteratorClass(test *testing.T) {
	test.Parallel()
	steps := `/// <reference lib="esnext" />
` + pets + `class Steps<X> extends Iterator<X, undefined, unknown> {
    readonly value: X;
    constructor(value: X) { super(); this.value = value; }
    next(): IteratorResult<X, undefined> { return { done: false, value: this.value }; }
}
declare const dogs: Steps<Dog>;
`
	class := map[string]string{"Case.ts": steps + `export const all: Steps<Animal> = dogs;`}
	ambientCheckTypes(test, class)
	alone := runInvariantMutableBeside(test, class, rule_testing.GuardOffHere, rule_testing.GuardOnEverywhere)
	rule_testing.ExpectFindings(test, alone, "methodParameterNarrowed")
	expectSpans(test, class["Case.ts"], alone, "dogs")
	rule_testing.ExpectClean(test,
		runInvariantMutableBeside(test, class, rule_testing.GuardOnEverywhere, rule_testing.GuardOnEverywhere))
	expectSpans(test, class["Case.ts"], runAdamicIn(test, NominalClass, class, "Case.ts"), "dogs")

	seen := steps + `export const all: IteratorObject<Animal, undefined, unknown> = dogs;`
	result := runInvariantMutable(test, seen)
	rule_testing.ExpectFindings(test, result, "methodParameterNarrowed")
	expectSpans(test, seen, result, "dogs")
}

// TestInvariantMutableKnownGapAtNominalClassesOwnSites: known gaps, pinned so that closing one is seen. nominal-class
// judges a call's type argument against its bound and a generator's return, and this rule listens at neither, for a
// class or for any object. Each is a TypeError in Node, and with nominal-class off neither rule reports it.
func TestInvariantMutableKnownGapAtNominalClassesOwnSites(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a type argument against its bound": pets +
			`function fill<Held extends Kennel<Animal>>(kennel: Held): void { kennel.held = new Animal(); }
const dogs = new Kennel<Dog>(new Dog()); fill(dogs);`,
		"a generator's return": pets + `const dogs = new Kennel<Dog>(new Dog());
export function* steps(): Generator<number, Kennel<Animal>> { yield 1; return dogs; }`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{"Case.ts": source}
			expectNoTypeErrors(test, files)
			expectSilentAtEverySetting(test, files)
			if nominal := runAdamicIn(test, NominalClass, files, "Case.ts"); len(nominal.Diagnostics) != 1 {
				test.Errorf("nominal-class found %d, want 1", len(nominal.Diagnostics))
			}
		})
	}
}

// TestInvariantMutableKnownGapInAValueMadeInPlace: known gaps, pinned so that closing one is seen. The walk spares the
// slots of a `new` or a literal, since nobody else holds what was just built. A Closing holds itself, though, through a
// function its constructor made. A literal's arrow is a function to this rule, whose parameters it leaves to tsc, and
// tsc compares them both ways where a method is wanted. Each is a TypeError in Node, and with nominal-class off neither
// rule reports it.
func TestInvariantMutableKnownGapInAValueMadeInPlace(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source string
		// nominal is how many findings nominal-class has: the literal, and the parameter of its arrow.
		nominal int
	}{
		"an instance that holds itself": {pets + `class Closing<X> {
    held: X;
    readonly go: () => string;
    constructor(held: X, use: (value: X) => string) { this.held = held; this.go = () => use(this.held); }
}
const all: Closing<Animal> = new Closing<Dog>(new Dog(), (dog) => dog.bark());
all.held = new Animal(); all.go();`, 1},
		"a literal's arrow": {pets + `class AnimalShelter { admit(animal: Animal): string { return animal.name; } }
const all: AnimalShelter = { admit: (dog: Dog) => dog.bark() };
all.admit(new Animal());`, 2},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{"Case.ts": row.source}
			expectNoTypeErrors(test, files)
			expectSilentAtEverySetting(test, files)
			if nominal := runAdamicIn(test, NominalClass, files, "Case.ts"); len(nominal.Diagnostics) != row.nominal {
				test.Errorf("nominal-class found %d, want %d", len(nominal.Diagnostics), row.nominal)
			}
		})
	}
}

// TestIndexedAccessWriteFollowsInvariantMutableIntoAClass: a site is left to invariant-mutable for a bound inside a
// class instance only where that rule goes in and is as severe as this one. Where nominal-class accepts the instance it
// goes in at no setting, so this rule reports the site at every one.
func TestIndexedAccessWriteFollowsInvariantMutableIntoAClass(test *testing.T) {
	test.Parallel()
	const on = rule_testing.GuardOnEverywhere
	const warns = rule_testing.GuardWarnsHere
	const off = rule_testing.GuardOffHere
	const maker = `<K extends string> { make<T extends { readonly kind: K }>(from: T): { readonly kind: T['kind'] } }
`
	taken := `declare class Maker` + maker + `declare const held: Maker<'a'>;
export const seen: Maker<string> = held;`
	accepted := `interface Maker` + maker + `declare class Base { readonly maker: Maker<string>; }
declare class Narrow extends Base { override readonly maker: Maker<'a'>; }
declare const held: Narrow;
export const seen: Base = held;`
	for name, row := range map[string]struct {
		source         string
		bound, classes rule_testing.GuardSetting
		reports        bool
	}{
		"taken over, nominal-class off":                        {taken, on, off, false},
		"taken over, nominal-class at a warning":               {taken, on, warns, false},
		"nominal-class at an error":                            {taken, on, on, true},
		"taken over by a warning":                              {taken, warns, off, true},
		"both others at a warning":                             {taken, warns, warns, true},
		"both others off":                                      {taken, off, off, true},
		"accepted by nominal-class, which is off":              {accepted, on, off, true},
		"accepted by nominal-class, which warns":               {accepted, on, warns, true},
		"accepted by nominal-class, which reports as an error": {accepted, on, on, true},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectNoTypeErrors(test, map[string]string{"Case.ts": row.source})
			result := runIndexedAccessWriteBesideBoth(test, row.source, row.bound, row.classes)
			if !row.reports {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
			expectSpans(test, row.source, result, "held")
		})
	}
	// What this rule leaves, invariant-mutable reports, and what it accepts that rule never hears of.
	expectTakenOver(test, map[string]string{"Case.ts": taken}, "typeParameterNarrowed", "held", "held.make<T>")
	expectSilentAtEverySetting(test, map[string]string{"Case.ts": accepted})
}
