package adamic

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
)

// animals is the probes' shared vocabulary: a Dog is an Animal that barks, and a cat written through an
// Animal-typed name is what makes each hole a TypeError.
const animals = `
interface Animal { readonly name: string }
interface Dog extends Animal { readonly bark: () => string }
declare const rex: Dog;
`

// TestInvariantMutableFiresOnEveryProvenHole: each case is a probe tsc 6.0.3 accepts and Node fails on,
// and the finding sits on the value being widened.
func TestInvariantMutableFiresOnEveryProvenHole(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		// h03
		"a mutable property": {animals + `
const kennel: { pet: Dog } = { pet: rex };
const pen: { pet: Animal } = kennel;
pen.pet = { name: 'Tom' };`, "kennel"},
		// h04
		"a map's value": {animals + `
const dogs = new Map<string, Dog>();
const others: Map<string, Animal> = dogs;`, "dogs"},
		// h13
		"an argument": {animals + `
function adopt(all: Animal[]): void { all.push({ name: 'Tom' }); }
const dogs: Dog[] = [rex];
adopt(dogs);`, "dogs"},
		// h19
		"a returned type parameter array": {animals + `
function widen<Item extends Animal>(items: Item[]): Animal[] { return items; }`, "items"},
		// h20
		"an upcast": {animals + `
const dogs: Dog[] = [rex];
(dogs as Animal[]).push({ name: 'Tom' });`, "dogs"},
		"an assignment": {animals + `
const dogs: Dog[] = [rex];
let all: Animal[] = [];
all = dogs;`, "dogs"},
		"a mutable array under a readonly property": {animals + `
const kennel: { readonly dogs: Dog[] } = { dogs: [rex] };
const pen: { readonly dogs: Animal[] } = kennel;`, "kennel"},
		"an array inside an object literal": {animals + `
const dogs: Dog[] = [rex];
const pen: { readonly all: Animal[] } = { all: dogs };`, "dogs"},
		"a literal type in a mutable slot": {`
const circle: { kind: 'Circle' } = { kind: 'Circle' };
const shape: { kind: string } = circle;`, "circle"},
		"a union slot that may be missing": {animals + `
const dogs: Dog[] = [rex];
const maybe: Animal[] | undefined = dogs;`, "dogs"},
		"shared elements in a new array": {animals + `
const kennels: { pet: Dog }[] = [{ pet: rex }];
const pens: { pet: Animal }[] = kennels.map((kennel) => kennel);`, "kennels.map((kennel) => kennel)"},
		// t4 on #drbrp8c: a function can hand back what it holds, so its result is walked like any value.
		"a function's shared result": {animals + `
const kennel: Dog[] = [rex];
const dogsOf = (): Dog[] => kennel;
const animalsOf: () => Animal[] = dogsOf;`, "dogsOf"},
		// #jpdf48x: a literal returned holds what the function does one level down, so that level is still shared.
		"a held array in a returned literal": {animals + `
const kennel: Dog[] = [rex];
const kennelOf = (): { pets: Dog[] } => ({ pets: kennel });
const wide: () => { pets: Animal[] } = kennelOf;`, "kennelOf"},
		// #qq4haam, const-probe.tgz's r1 and r2: a local value built here, which escapes before the return.
		"a local value also cached": {animals + `
const cache: Dog[][] = [];
const kennelOf = (): { pets: Dog[] } => { const pets = [rex]; cache.push(pets); return { pets }; };
const wide: () => { pets: Animal[] } = kennelOf;`, "kennelOf"},
		// A `.map` handing back the elements it is given builds the array, not what is in it.
		"a local map of held elements": {
			`interface Row { id?: string } declare const rows: { id: string }[]; const make = (): { rows: { id: string }[] } => { const kept = rows.map((row) => row); return { rows: kept }; }; const wide: () => { rows: Row[] } = make;`,
			"make",
		},
		"a local value captured": {animals + `
let later: () => Dog[] = () => [];
const kennelOf = (): { pets: Dog[] } => { const pets = [rex]; later = () => pets; return { pets }; };
const wide: () => { pets: Animal[] } = kennelOf;`, "kennelOf"},
		"a module's value, not a local": {animals + `
const pets = [rex];
const kennelOf = (): { pets: Dog[] } => { return { pets }; };
const wide: () => { pets: Animal[] } = kennelOf;`, "kennelOf"},
		// A spread after the last write may be what the literal holds there.
		"a part a later spread may write": {animals + `
declare const holder: { pets: Dog[] };
const kennelOf = (): { pets: Dog[] } => ({ pets: [rex], ...holder });
const wide: () => { pets: Animal[] } = kennelOf;`, "kennelOf"},
		// #jpdf48x, function-probe.tgz's r2: one return of two hands back what the function holds.
		"a function's one held return": {animals + `
const kennel: Dog[] = [rex];
function dogsOf(fresh: boolean): Dog[] { if(fresh) { return []; } return kennel; }
const animalsOf: (fresh: boolean) => Animal[] = dogsOf;`, "dogsOf"},
		"a mutable callback slot": {animals + `
const handler: { onAnimal: (animal: Dog) => void } = { onAnimal: (dog) => { dog.bark(); } };
const wide: { onAnimal: (animal: never) => void } = handler;`, "handler"},
		// #53w68gt: a type parameter target is written through its constraint, and pack.push stores a
		// Pack[number] where narrow holds only Narrow[number].
		"a type parameter target": {animals + `
function admit<Pack extends Animal[], Narrow extends Pack>(narrow: Narrow, extra: Pack[number]): void {
	const pack: Pack = narrow;
	pack.push(extra);
}`, "narrow"},
		"a type parameter target behind a readonly property": {animals + `
function admit<Pack extends { readonly all: Animal[] }, Narrow extends Pack>(narrow: Narrow): Pack {
	return narrow;
}`, "narrow"},
		// #sse0s6s shape 1, Adamic's type_rules_parameter_* rows (codex/shared-ssa-unit-a 66ad9bb): a parameter source
		// is the value its constraint holds or narrower, so seen as a wider type with a writable slot, a write through
		// it reaches the caller's. Probes p1_* on the task: tsc 6.0.3 accepts, Node reads undefined as a string.
		"a constrained parameter returned wider (parameter_min)": {`interface Animal { readonly name: string; }
interface Dog extends Animal { readonly bark: string; }
function view<Pack extends Dog[]>(dogs: Pack): Animal[] {
 return dogs;
}
console.log('accepted');`, "dogs"},
		"a constrained parameter as a wider array (parameter_array)": {`interface Animal { readonly name: string; }
interface Dog extends Animal { readonly bark: string; }
function store<Pack extends Dog[]>(dogs: Pack): void {
 const animals: Animal[] = dogs;
 animals[0] = { name: 'cat' };
}
const dogs: Dog[] = [{ name: 'old', bark: 'woof' }];
store(dogs);
for (const dog of dogs) { console.log(dog.bark); }`, "dogs"},
		"a constrained parameter as a wider map (parameter_map)": {`interface Animal { readonly name: string; }
interface Dog extends Animal { readonly bark: string; }
function store<Pack extends Map<string, Dog>>(dogs: Pack): void {
 const animals: Map<string, Animal> = dogs;
 animals.set('pet', { name: 'cat' });
}
const dogs = new Map<string, Dog>([['pet', { name: 'old', bark: 'woof' }]]);
store(dogs);
for (const dog of dogs.values()) { console.log(dog.bark); }`, "dogs"},
		"a constrained parameter as a wider field (parameter_field)": {`interface Animal { readonly name: string; }
interface Dog extends Animal { readonly bark: string; }
function store<Pack extends { pet: Dog }>(dogs: Pack): void {
 const animals: { pet: Animal } = dogs;
 animals.pet = { name: 'cat' };
 console.log(dogs.pet.bark);
}
store({ pet: { name: 'old', bark: 'woof' } });`, "dogs"},
		// Beyond the rows, probe p1_constraint_is_the_target: the constraint is the target itself, and the caller's
		// Dog[] is still what pack holds, so relating the constraint alone would miss it.
		"a parameter seen as its own constraint": {animals + `
function store<Pack extends Animal[]>(pack: Pack): void {
	const all: Animal[] = pack;
	all.push({ name: 'cat' });
}`, "pack"},
		// #vnhypqh, probe p5: a container the constraint holds in a field, the field typed alike on both sides.
		"a parameter's field holding an array": {animals + `
function store<Pack extends { pets: Animal[] }>(pack: Pack): void {
	const wide: { pets: Animal[] } = pack;
	wide.pets.push({ name: 'cat' });
}`, "pack"},
		"a parameter's field holding a map, named": {animals + `
interface Kennel { readonly pets: Map<string, Animal> }
function store<Pack extends Kennel>(pack: Pack): Kennel { return pack; }`, "pack"},
		// #53w68gt: an intersection's array member is a slot like any array.
		"an intersection target": {animals + `
declare const tagged: Dog[] & { tag: string };
const wide: Animal[] & { tag: string } = tagged;`, "tagged"},
		"an intersection source": {animals + `
declare const tagged: Dog[] & { tag: string };
const all: Animal[] = tagged;`, "tagged"},
		// #b9a0wgy: an intersection of objects, as either side; pen.pet = cat reaches kennel.
		"an object intersection target": {animals + `
interface Named { readonly label: string }
const kennel: { pet: Dog } & Named = { pet: rex, label: 'kennel' };
const pen: { pet: Animal } & Named = kennel;`, "kennel"},
		"an object intersection source": {animals + `
interface Named { readonly label: string }
const kennel: { pet: Dog } & Named = { pet: rex, label: 'kennel' };
const pen: { pet: Animal } = kennel;`, "kennel"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, InvariantMutable, fixture.source)
			rule_testing.ExpectFindings(test, result, "mutableWidening")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// TestInvariantMutableStaysCleanWhereNothingCanBeWrittenThrough: read-only targets, fresh literals, the
// same type, and a class instance (nominal-class's) are not this rule's holes.
func TestInvariantMutableStaysCleanWhereNothingCanBeWrittenThrough(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		// h14
		"a readonly array": animals + `const dogs: Dog[] = [rex]; const all: readonly Animal[] = dogs;`,
		// h11
		"a fresh literal":       animals + `const pen: { pet: Animal } = { pet: rex };`,
		"a fresh array literal": animals + `const all: Animal[] = [rex, rex];`,
		"a spread copy":         animals + `const dogs: Dog[] = [rex]; const all: Animal[] = [...dogs];`,
		"a readonly property": animals +
			`const kennel: { pet: Dog } = { pet: rex }; const pen: { readonly pet: Animal } = kennel;`,
		"a read-only map": animals +
			`const dogs = new Map<string, Dog>(); const all: ReadonlyMap<string, Animal> = dogs;`,
		"the same type": animals + `const dogs: Dog[] = [rex]; const same: Dog[] = dogs;`,
		"a class instance": animals +
			`class Box<Item> { item: Item; constructor(item: Item) { this.item = item; } } const box: Box<Animal> = new Box<Dog>(rex);`,
		"a width-only widening": `const point = { x: 1, y: 2 }; const flat: { x: number } = point;`,
		"a callback argument":   animals + `const dogs: Dog[] = [rex]; dogs.forEach((dog) => dog.bark());`,
		// t1 on #drbrp8c: a union slot is judged whole. Judged member by member, its `null` read as a slot a
		// handler could be written into; every element seen as an Element reported onfullscreenchange that way.
		"a union slot": `interface Handler { readonly run: (label: string) => string } interface SameHandler { readonly run: (label: string) => string } declare const source: { onEvent: Handler | null }; const wide: { onEvent: SameHandler | null } = source;`,
		// t1b on #drbrp8c: what the wider slot can hold is assignable back, so writing it is safe. The two slot
		// types differ (one is readonly), so identity would report it. The readonly is the target's: the source's
		// `readonly name` made writable is shape 1 of #gvzdft9, a hole of its own.
		"a slot assignable back": `declare const source: { pet: { name: string } }; const wide: { pet: { readonly name: string } } = source;`,
		"an any element":         `declare const loose: any[]; const strict: string[] = loose;`,
		"a new array from map":   animals + `const dogs: Dog[] = [rex]; const all: Animal[] = dogs.map((dog) => dog);`,
		"a new map":              animals + `const all: Map<string, Animal> = new Map<string, Dog>([['Rex', rex]]);`,
		"Object.values": animals +
			`declare const byName: { readonly [name: string]: Dog }; const all: Animal[] = Object.values(byName);`,
		"a conditional literal": `declare const flag: boolean; const maybe: { kind: string } | undefined = flag ? { kind: 'Circle' } : undefined;`,
		// #53w68gt's near-misses: a constraint with no writable slot, the same parameter, an unconstrained one,
		// and an intersection whose array member is the same and whose other member is read-only.
		"a type parameter with a readonly constraint": animals +
			`function admit<Pack extends readonly Animal[], Narrow extends Pack>(narrow: Narrow): Pack { const pack: Pack = narrow; return pack; }`,
		"a type parameter constrained to a readonly shape": animals +
			`function admit<Pack extends Animal, Narrow extends Pack>(narrow: Narrow): Pack { return narrow; }`,
		"an unconstrained type parameter": `function hold<Item, Other extends Item>(other: Other): Item { return other; }`,
		// #53w68gt's measured false findings, each a pair that is no flow into the parameter.
		"a generic method seen under two receivers": `class Entity { name = ''; clone<T extends this>(): T { return this as T; } } class Session extends Entity { token = ''; } declare const session: Readonly<Session & object>; const wide: Readonly<Session> = session;`,
		"a union member the parameter is not":       `class Tracked { name = ''; } function insert<Entity extends Tracked>(entity: Readonly<Entity> | readonly Entity[]): readonly Entity[] { const entities: readonly Entity[] = Array.isArray(entity) ? entity : [entity]; return entities; }`,
		"a parameter narrowed to non-null":          `function keep<Value extends { items: string[] } | null>(value: Value, set: (next: Value) => void): void { if(value !== null) { set(value); } }`,
		// #sse0s6s shape 1's near-misses: a read-only view, the parameter itself, a constraint with nothing to write,
		// a class constraint (nominal-class's), and `this`, which is the class's own instance.
		"a constrained parameter seen read-only": animals +
			`function view<Pack extends Dog[]>(dogs: Pack): readonly Animal[] { return dogs; }`,
		"a constrained parameter seen as itself": animals +
			`function keep<Pack extends Dog[]>(dogs: Pack): Pack { const same: Pack = dogs; return same; }`,
		"a parameter whose constraint is readonly": animals +
			`function view<Item extends Dog>(item: Item): Animal { return item; }`,
		"a parameter constrained by a class": animals +
			`class Kennel { pets: Dog[] = []; } function keep<Held extends Kennel>(kennel: Held): Kennel { return kennel; }`,
		"this as its class": `class Chain { items: string[] = []; next(): Chain { return this; } }`,
		// The findings judging every parameter source whole measured on ahra and adamic, none with a Node probe: a
		// parameter given to a function taking its constraint, a parameter whose constraint is an object filtered by
		// a callback taking that object, a readonly slot holding one, and `this` seen as an interface its class
		// implements (adamic's reuse_spread_method_alias.a).
		"a parameter given where its constraint is taken":    `declare function observe(target: { id: string }): void; function watch<Item extends { id: string; title: string }>(item: Item): void { observe(item); }`,
		"a parameter filtered by its constraint's predicate": `function readable(turn: { content: string }): boolean { return turn.content !== ''; } function keep<Turn extends { content: string }>(turns: readonly Turn[]): Turn[] { return turns.filter(readable); }`,
		"a parameter behind a readonly slot":                 `interface Document { kind: string } function read<Shape extends Document>(operation: { readonly document: Shape }): string { const wide: { readonly document: Document } = operation; return wide.document.kind; }`,
		// #vnhypqh's near-misses: a read-only view of the field and a field holding no container. And a container two
		// fields down, which is not sound (probe p6 on #vnhypqh, Node throws): it pins the depth bound over the known
		// gap #k96ahyf, since at any depth the DOM's ownerDocument.adoptedStyleSheets reports every T extends Element.
		"a parameter's field seen read-only": animals +
			`function view<Pack extends { pets: Animal[] }>(pack: Pack): { readonly pets: readonly Animal[] } { return pack; }`,
		"a parameter's field holding a value":                            `function view<Pack extends { name: string }>(pack: Pack): { name: string } { return pack; }`,
		"a container two fields down pins the depth bound over #k96ahyf": `interface Sheet { readonly href: string } interface Page { readonly owner: { sheets: Sheet[] } } declare function observe(page: Page): void; function watch<Item extends Page>(item: Item): void { observe(item); }`,
		"this as an interface its class implements":                      `interface Tree { tag: string; keep(): string } const kept: Tree[] = []; class Real implements Tree { tag = 't'; keep(): string { kept.push(this); return 'kept'; } }`,
		// #b9a0wgy's near-misses: a readonly member, and a brand, whose object member is a phantom.
		"an object intersection with a readonly member": animals +
			`interface Named { readonly label: string } const kennel: { pet: Dog } & Named = { pet: rex, label: 'kennel' }; const pen: { readonly pet: Animal } & Named = kennel;`,
		"a class constructor's prototype": `class Form { readonly kind = 'Form'; } type ClassType = (new () => object) & { prototype: object }; const resolve: () => typeof Form = () => Form; const wide: () => ClassType = resolve;`,
		"a branded primitive":             `declare const brand: unique symbol; type Slot = string & { readonly [brand]?: () => 'value' }; const text: Slot = 'Hello'; const wide: string & { readonly [brand]?: () => string } = text;`,
		"an intersection with the same array": animals +
			`declare const tagged: Animal[] & { readonly tag: 'kennel' }; const wide: Animal[] & { readonly tag: string } = tagged;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, InvariantMutable, source))
		})
	}
}

// TestInvariantMutableFiresWhereAReadOnlySlotIsMadeWritable: shape 1 of #gvzdft9, six-probes.tgz's s1. A
// read-only property is covariant, so it may hold a Dog behind `Animal`, and a writable view of it lets a Cat in;
// tsc 6.0.3 accepts it, and Node throws `bark is not a function`.
func TestInvariantMutableFiresWhereAReadOnlySlotIsMadeWritable(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		"the same type, read-only then writable": {animals + `
const kennel: { readonly pet: Dog } = { pet: rex };
const view: { readonly pet: Animal } = kennel;
const pen: { pet: Animal } = view;`, "view"},
		"one level down": {animals + `
declare const yard: { readonly kennel: { readonly pet: Animal } };
const open: { readonly kennel: { pet: Animal } } = yard;`, "yard"},
		// six-probes.tgz's s1b: a read-only string may hold a literal, so `sounds[dog.kind]` stops being a function.
		"a primitive, under a slot assignable back": {
			`declare const source: { pet: { readonly name: string } }; const wide: { pet: { name: string } } = source;`,
			"source",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, InvariantMutable, fixture.source)
			rule_testing.ExpectFindings(test, result, "readonlyMadeWritable")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// TestInvariantMutableFiresWhereADestructuringAssignmentWidens: shape 2 of #gvzdft9, six-probes.tgz's s2. Each
// target of an assignment pattern is a slot the value's part is put into, so `[animals] = [dogs]` is
// `animals = dogs`; tsc 6.0.3 accepts it, and Node throws `dogs[1].bark is not a function`.
func TestInvariantMutableFiresWhereADestructuringAssignmentWidens(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		"an array pattern from a literal": {
			animals + `const dogs: Dog[] = [rex]; let all: Animal[] = []; [all] = [dogs];`,
			"dogs",
		},
		"an array pattern from a tuple": {
			animals + `declare const pair: [Dog[], number]; let all: Animal[] = []; [all] = pair;`,
			"pair",
		},
		"an object pattern": {
			animals + `declare const holder: { pets: Dog[] }; let all: Animal[] = []; ({ pets: all } = holder);`,
			"holder",
		},
		"a shorthand in an object pattern": {
			animals + `declare const holder: { pets: Dog[] }; let pets: Animal[] = []; ({ pets } = holder);`,
			"holder",
		},
		"a nested pattern": {
			animals + `const dogs: Dog[] = [rex]; let all: Animal[] = []; [[all]] = [[dogs]];`,
			"dogs",
		},
		"an object pattern from a literal": {
			animals + `const dogs: Dog[] = [rex]; let all: Animal[] = []; ({ pets: all } = { pets: dogs });`,
			"dogs",
		},
		// Contextually typed as the literal's own elements, so reported once, by the literal's finder.
		"after a spread in a literal value": {
			animals +
				`const dogs: Dog[] = [rex]; declare const cats: Animal[][]; let all: Animal[] = []; [all] = [...cats, dogs];`,
			"dogs",
		},
		"a nested pattern from a tuple": {
			animals + `declare const pair: [Dog[]]; let all: Animal[] = []; [[all]] = [pair];`,
			"pair",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, InvariantMutable, fixture.source)
			rule_testing.ExpectFindings(test, result, "mutableWidening")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// TestInvariantMutableStaysCleanWhereADestructuringAssignmentCannotWriteThrough: shape 2's near-misses.
func TestInvariantMutableStaysCleanWhereADestructuringAssignmentCannotWriteThrough(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"the same type":     animals + `const dogs: Dog[] = [rex]; let same: Dog[] = []; [same] = [dogs];`,
		"a readonly target": animals + `const dogs: Dog[] = [rex]; let view: readonly Animal[] = []; [view] = [dogs];`,
		"a fresh element":   animals + `let all: Animal[] = []; [all] = [[rex]];`,
		// A rest element is an array the pattern builds, no one else's.
		"a rest element": animals + `const dogs: Dog[] = [rex]; let rest: Animal[] = []; [...rest] = dogs;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, InvariantMutable, source))
		})
	}
}

// TestInvariantMutableFiresWhereASpreadSharesAMutablePart: shape 3 of #gvzdft9, six-interface.tgz's s3 and s3b. A
// spread copies the top level only, so what the copy's slots hold is the original's, and a wider view writes
// into it; tsc 6.0.3 accepts it, and Node throws `bark is not a function`.
func TestInvariantMutableFiresWhereASpreadSharesAMutablePart(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		"an object spread": {
			animals + `const holder = { pets: [rex] }; const view: { pets: Animal[] } = { ...holder };`,
			"holder",
		},
		"an array spread": {
			animals + `const pens: Dog[][] = [[rex]]; const all: Animal[][] = [...pens];`,
			"pens",
		},
		"beside a property written after": {
			animals +
				`const holder = { pets: [rex], name: 'kennel' }; const view: { pets: Animal[]; name: string } = { ...holder, name: 'yard' };`,
			"holder",
		},
		"a readonly property still shares": {
			animals + `const holder = { pets: [rex] }; const view: { readonly pets: Animal[] } = { ...holder };`,
			"holder",
		},
		// Fresh elements still hold what they were given: dogs is shared.
		"a fresh mapped element holding a shared array": {
			animals +
				`const dogs: Dog[] = [rex]; const names = ['a']; const all: { pets: Animal[] }[] = [...names.map((name) => ({ pets: dogs }))];`,
			"names.map((name) => ({ pets: dogs }))",
		},
		"a map returning what someone holds": {
			animals +
				`const kennels: { pets: Dog[] }[] = [{ pets: [rex] }]; const all: { pets: Animal[] }[] = [...kennels.map((kennel) => kennel)];`,
			"kennels.map((kennel) => kennel)",
		},
		"a map returning what someone holds, at its own slot": {
			`const kennels: { kind: 'dog' }[] = [{ kind: 'dog' }]; const all: { kind: string }[] = [...kennels.map((kennel) => kennel)];`,
			"kennels.map((kennel) => kennel)",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, InvariantMutable, fixture.source)
			rule_testing.ExpectFindings(test, result, "mutableWidening")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// TestInvariantMutableStaysCleanWhereASpreadSharesNothingWritable: shape 3's near-misses.
func TestInvariantMutableStaysCleanWhereASpreadSharesNothingWritable(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		// s3c: written again after the spread, so the copy holds the later value.
		"a property written after": animals +
			`const holder = { pets: [rex] }; const view: { pets: Animal[] } = { ...holder, pets: [] };`,
		"a later spread writing it": animals +
			`const holder = { pets: [rex] }; const fresh: { pets: Animal[] } = { pets: [] }; const view: { pets: Animal[] } = { ...holder, ...fresh };`,
		"a read-only array": animals +
			`const holder = { pets: [rex] }; const view: { pets: readonly Animal[] } = { ...holder };`,
		"the same type": animals +
			`const holder: { pets: Animal[] } = { pets: [rex] }; const view: { pets: Animal[] } = { ...holder };`,
		"a fresh spread":             animals + `const view: { pets: Animal[] } = { ...{ pets: [rex] } };`,
		"an array spread of objects": animals + `const dogs: Dog[] = [rex]; const all: Animal[] = [...dogs];`,
		// A map whose callback returns fresh literals builds its elements too: nobody else holds them.
		"a spread of fresh mapped elements": `interface Row { section: 'doctrine' | 'soul' } const pages = ['a']; const rows: Row[] = [...pages.map((page) => ({ section: 'doctrine' as const }))];`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, InvariantMutable, source))
		})
	}
}

// TestInvariantMutableFiresWhereAMethodTakesANarrowerParameter: shape 5 of #gvzdft9, six-interface.tgz's s5 and
// s5b. tsc compares a method's parameters in both directions, so a method taking only a Dog passes as one taking
// any Animal; tsc 6.0.3 accepts it, and a Cat passed through the wider type is `bark is not a function` in Node.
func TestInvariantMutableFiresWhereAMethodTakesANarrowerParameter(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		"a literal's method": {
			animals +
				`interface Sink { put(animal: Animal): void } const sink: Sink = { put(dog: Dog) { dog.bark(); } };`,
			"put",
		},
		"a held object's method": {
			animals +
				`interface Sink { put(animal: Animal): void } declare const dogSink: { put(dog: Dog): void }; const sink: Sink = dogSink;`,
			"dogSink",
		},
		"a function where a method is": {
			animals +
				`interface Sink { put(animal: Animal): void } declare const dogSink: { put: (dog: Dog) => void }; const sink: Sink = dogSink;`,
			"dogSink",
		},
		// #bbtfx99, generic-probe.tgz: a generic source is instantiated in the target's context, as tsc relates it, and
		// what it takes is then a Dog. g3, g6 and g5; each is accepted by tsc 6.0.3 and a TypeError in Node.
		"a generic method": {
			animals +
				`interface Sink { put(animal: Animal): void } declare const dogSink: { put<T extends Dog>(dog: T): void }; const sink: Sink = dogSink;`,
			"dogSink",
		},
		"a class's generic method": {
			animals +
				`interface Sink { put(animal: Animal): void } class Kennel { put<T extends Dog>(dog: T): void { dog.bark(); } } const sink: Sink = new Kennel();`,
			"new Kennel()",
		},
		"two generic methods, a plain parameter": {
			animals +
				`interface Sink { put<T>(animal: Animal, tag: T): void } declare const dogSink: { put<U>(dog: Dog, tag: U): void }; const sink: Sink = dogSink;`,
			"dogSink",
		},
		// A default takes `undefined` as well, and still not a Cat.
		"a defaulted parameter": {
			animals +
				`interface Sink { put(animal?: Animal): void } class Kennel { put(dog: Dog = rex): void { dog.bark(); } } const sink: Sink = new Kennel();`,
			"new Kennel()",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, InvariantMutable, fixture.source)
			rule_testing.ExpectFindings(test, result, "methodParameterNarrowed")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// TestInvariantMutableFiresWhereAMethodReturnsWhatItHolds: #y0ejf6a, return-probe.tgz's r1 to r4. A method hands back
// a container its object still holds, so a Cat pushed through the wider return fills it; tsc 6.0.3 accepts each, and
// Node throws `bark is not a function`.
func TestInvariantMutableFiresWhereAMethodReturnsWhatItHolds(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		"a class's field": {
			animals +
				`interface Pound { all(): Animal[] } class Kennel { dogs: Dog[] = [rex]; all(): Dog[] { return this.dogs; } } const pound: Pound = new Kennel();`,
			"new Kennel()",
		},
		"a literal's method": {
			animals +
				`interface Pound { all(): Animal[] } const dogs: Dog[] = [rex]; const pound: Pound = { all() { return dogs; } };`,
			"all",
		},
		"a map": {
			animals +
				`interface Registry { byName(): Map<string, Animal> } class Kennel { names = new Map<string, Dog>(); byName(): Map<string, Dog> { return this.names; } } const registry: Registry = new Kennel();`,
			"new Kennel()",
		},
		"an interface's method": {
			animals +
				`interface Pound { all(): Animal[] } declare const dogPound: { all(): Dog[] }; const pound: Pound = dogPound;`,
			"dogPound",
		},
		// One return that builds and one that does not: the method can hand back what it holds.
		"one return of two held": {
			animals +
				`interface Pound { all(fresh: boolean): Animal[] } class Kennel { dogs: Dog[] = [rex]; all(fresh: boolean): Dog[] { if(fresh) { return []; } return this.dogs; } } const pound: Pound = new Kennel();`,
			"new Kennel()",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, InvariantMutable, fixture.source)
			rule_testing.ExpectFindings(test, result, "mutableWidening")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// TestInvariantMutableStaysCleanWhereAMethodTakesWhatItIsGiven: shape 5's near-misses.
func TestInvariantMutableStaysCleanWhereAMethodTakesWhatItIsGiven(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		// s5c: a wider parameter takes whatever the view passes.
		"a wider parameter": animals +
			`interface DogSink { put(dog: Dog): void } const sink: DogSink = { put(animal: Animal) { animal.name; } };`,
		"the same parameter": animals +
			`interface Sink { put(animal: Animal): void } const sink: Sink = { put(animal: Animal) { animal.name; } };`,
		"no parameter": `interface Clock { now(): number } const clock: Clock = { now() { return 1; } };`,
		"a held wider method": animals +
			`interface DogSink { put(dog: Dog): void } declare const anySink: { put(animal: Animal): void }; const sink: DogSink = anySink;`,
		// #bbtfx99: two generic signatures are related by instantiating one in the other's context, so one `T` is never
		// paired with another. Promise's `then` is the same `then` under two promises; g4 and n2 were false findings on
		// main, a literal's generic method paired with its target's as they stood, and both run clean in Node.
		"Promise's then": animals +
			`const dogs: Promise<Dog> = Promise.resolve(rex); const all: Promise<Animal> = dogs;`,
		"a generic identity method": animals +
			`interface Sink { put<T extends Animal>(animal: T): T } const sink: Sink = { put<T extends Animal>(animal: T): T { return animal; } };`,
		"a wider generic method": animals +
			`interface DogSink { put<T extends Dog>(dog: T): void } const sink: DogSink = { put<T extends Animal>(animal: T) { animal.name; } };`,
		"an unconstrained generic one": animals +
			`interface Sink { put(animal: Animal): void } declare const echo: { put<T>(value: T): void }; const sink: Sink = echo;`,
		// Inferred as a Dog from the target, as tsc infers it, so the callback takes a Dog on both sides. Read at its
		// constraint instead, it would take an Animal, and the target's callback taking a Dog would look narrower.
		"an inferred type argument": animals +
			`interface DogSink { put(dog: Dog, then: (dog: Dog) => void): void } declare const sink: { put<T extends Animal>(animal: T, then: (animal: T) => void): void }; const dogSink: DogSink = sink;`,
		// A generic function's two signatures are related the same way, so its Promise<Row[]> is one `Row` on both
		// sides when it reaches `then` (DrizzleAdapterSql's executeRows on api).
		"a generic function property": `interface Adapter { executeRows: <Row>(query: string) => Promise<Row[]> } class Sql { executeRows<Row>(query: string): Promise<Row[]> { return Promise.resolve([]); } } const adapter: Adapter = new Sql();`,
		// The parameter is judged whole: below `then`'s callback is the promise's value, here a literal nobody else
		// holds.
		"a promise's value": `const done: Promise<{ result: string }> = Promise.resolve({ result: 'ok' as const });`,
		// A default takes what the wider type's `?` passes (OrmDatabase's increment on api).
		"a defaulted parameter": `interface Counter { add(value?: number): void } class Tally { add(value = 1): void { value; } } const counter: Counter = new Tally();`,
		// #y0ejf6a's near-misses, return-probe.tgz's n1 to n4: a read-only return, a method building what it returns,
		// and the library's iterator, whose next() hands back a new result each call (276 findings on the consumers
		// when a method's return was first paired).
		"a readonly return": animals +
			`interface Pound { all(): readonly Animal[] } class Kennel { dogs: Dog[] = [rex]; all(): Dog[] { return this.dogs; } } const pound: Pound = new Kennel();`,
		"a copy returned": animals +
			`interface Pound { all(): Animal[] } class Kennel { dogs: Dog[] = [rex]; all(): Dog[] { return this.dogs.slice(); } } const pound: Pound = new Kennel();`,
		"a literal returned": animals +
			`interface Pound { all(): Animal[] } class Kennel { all(): Dog[] { return [rex]; } } const pound: Pound = new Kennel();`,
		"a literal returned, or nothing": animals +
			`interface Pound { all(): Animal[] | undefined } class Kennel { all(): Dog[] | undefined { return [rex]; } } const pound: Pound = new Kennel();`,
		// #jpdf48x, function-probe.tgz's n1 to n3: a function building what it returns, every call, as an arrow, a copy
		// and a declaration's body. Each runs clean in Node and was reported on main.
		"an arrow's literal": animals +
			`interface Pound { all(): Animal[] } const pound: Pound = { all: () => [rex] };`,
		"a function's copy": animals +
			`const dogs: Dog[] = [rex]; const dogsOf = (): Dog[] => dogs.slice(); const animalsOf: () => Animal[] = dogsOf;`,
		// Built all the way down: every level of the literal is written in place (nexus's validators on the consumers).
		"a nested literal": `interface Result { valid: string; errors: { identifier: string }[] } const validate = (): { valid: 'no'; errors: { identifier: 'short' }[] } => ({ valid: 'no', errors: [{ identifier: 'short' }] }); const wide: () => Result = validate;`,
		// Written after the spread, so the literal holds the later value there (MessageService's reconnection data on
		// api).
		"a literal written after a spread": `declare const base: { other: number }; const data = (): { other: number; mode: { id: 'x' } } => ({ ...base, mode: { id: 'x' } }); const wide: () => { other: number; mode: { id: string } } = data;`,
		// #qq4haam, const-probe.tgz's n1: a local value built here and only returned (TableColumnFilterGroup on the
		// consumers, its `filters` a `.map` result), through a shorthand and a plain property.
		"a local new array returned": animals +
			`const kennel: Dog[] = [rex]; const make = (): { pets: Dog[] } => { const pets = kennel.map((dog) => dog); return { pets }; }; const wide: () => { pets: Animal[] } = make;`,
		"a local literal returned": animals +
			`const make = (): { pets: Dog[] } => { const pets = [rex]; return { pets: pets }; }; const wide: () => { pets: Animal[] } = make;`,
		// Another binding of the same name is no reference to this one, which the checker tells apart.
		"a shadowing name elsewhere": animals +
			`const make = (): { pets: Dog[] } => { const pets = [rex]; const count = (pets: Dog[]): number => pets.length; count([]); return { pets }; }; const wide: () => { pets: Animal[] } = make;`,
		// TableColumnFilterGroup's shape whole: the local is a `.map` whose callback builds each element, so an
		// element's own slots are no one else's either.
		"a local map building its elements": `interface Filter { id?: string; name: string } declare const incoming: { filters?: Filter[] }; const make = (): { filters?: { id: string; name: string }[] } => { const filters = incoming.filters?.map(function(filter) { return { ...filter, id: filter.id ?? 'x' }; }); return { filters }; }; const wide: () => { filters?: Filter[] } = make;`,
		"a spread with a local after it": animals +
			`declare const incoming: { name: string; pets?: Dog[] }; const make = (): { name: string; pets?: Dog[] } => { const pets = incoming.pets?.map((dog) => dog); return { ...incoming, pets }; }; const wide: () => { name: string; pets?: Animal[] } = make;`,
		"a declaration's literals": animals +
			`function makeDogs(): Dog[] { if(rex.name === '') { return []; } return [rex]; } const make: () => Animal[] = makeDogs;`,
		"a literal's method building": animals +
			`interface Pound { all(): Animal[] } const pound: Pound = { all() { return [rex]; } };`,
		"an iterator's next()": animals +
			`declare const dogs: Iterator<Dog>; const all: Iterator<Animal> = dogs;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, InvariantMutable, source))
		})
	}
}

// classAnimals is the vocabulary with classes, which nominal-class judges as values and this rule as what a slot
// holds (#5y54eyj).
const classAnimals = `
class Animal { name: string; constructor(name: string) { this.name = name; } }
class Dog extends Animal { bark(): string { return this.name; } }
class Box<Item> { item: Item; constructor(item: Item) { this.item = item; } }
declare const rex: Dog;
`

// TestInvariantMutableFiresWhereASlotHoldsAClassInstance: #5y54eyj, class-probe.tgz. nominal-class accepts a Dog as an
// Animal, rightly for the value, so the slot holding it is this rule's; tsc 6.0.3 accepts each, and Node throws
// `bark is not a function`.
func TestInvariantMutableFiresWhereASlotHoldsAClassInstance(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
		id     string
	}{
		// plain-class-array
		"an array's element": {
			classAnimals + `const dogs: Dog[] = [rex]; const all: Animal[] = dogs;`,
			"dogs",
			"mutableWidening",
		},
		// c2-property
		"a mutable property": {
			classAnimals + `const kennel: { pet: Dog } = { pet: rex }; const pen: { pet: Animal } = kennel;`,
			"kennel",
			"mutableWidening",
		},
		// c3-map
		"a map's value": {
			classAnimals + `const dogs = new Map<string, Dog>(); const all: Map<string, Animal> = dogs;`,
			"dogs",
			"mutableWidening",
		},
		// c5-readonly-made-writable
		"a read-only slot made writable": {
			classAnimals + `declare const view: { readonly pet: Animal }; const pen: { pet: Animal } = view;`,
			"view",
			"readonlyMadeWritable",
		},
		// c4-method-parameter
		"a method's parameter": {
			classAnimals +
				`interface Sink { put(animal: Animal): void } const sink: Sink = { put(dog: Dog) { dog.bark(); } };`,
			"put",
			"methodParameterNarrowed",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, InvariantMutable, fixture.source)
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// TestInvariantMutableStaysCleanWhereAClassInstanceIsOnlyRead: #5y54eyj's near-misses, and the pair nominal-class
// reports itself.
func TestInvariantMutableStaysCleanWhereAClassInstanceIsOnlyRead(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		// n1, n2, n3
		"a readonly array": classAnimals + `const dogs: Dog[] = [rex]; const all: readonly Animal[] = dogs;`,
		"the same class":   classAnimals + `const dogs: Dog[] = [rex]; const same: Dog[] = dogs;`,
		"a fresh array":    classAnimals + `const all: Animal[] = [rex];`,
		"a readonly property": classAnimals +
			`const kennel: { pet: Dog } = { pet: rex }; const pen: { readonly pet: Animal } = kennel;`,
		// n4: Box<Dog> is no Box<Animal>, which is nominal-class's finding on the same pair.
		"another type argument": classAnimals +
			`const boxes: Box<Dog>[] = [new Box(rex)]; const all: Box<Animal>[] = boxes;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, InvariantMutable, source))
		})
	}
}

// TestInvariantMutableStaysCleanWhereAReadOnlySlotStaysReadOnly: the near-misses of shape 1.
func TestInvariantMutableStaysCleanWhereAReadOnlySlotStaysReadOnly(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"read-only both sides": animals +
			`declare const kennel: { readonly pet: Animal }; const view: { readonly pet: Animal } = kennel;`,
		"a literal type": `declare const circle: { readonly kind: 'Circle' }; const shape: { kind: 'Circle' } = circle;`,
		"null":           `declare const empty: { readonly next: null }; const node: { next: null } = empty;`,
		"a writable source": animals +
			`declare const kennel: { pet: Animal }; const pen: { pet: Animal } = kennel;`,
		"a fresh literal of the view": animals + `const pen: { pet: Animal } = { pet: rex };`,
		// s1c: a library getter throws on the write before anything is stored.
		"a library getter": `const pattern = /dog/; const view: { source: string } = pattern;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, InvariantMutable, source))
		})
	}
}

// TestInvariantMutableJudgesAnAsyncReturnAgainstTheAwaitedType: a return in an async function hands the caller the
// returned value through the promise, so the awaited type of the value is judged against the awaited type of the
// annotation as the sync form is (flow.ListenOptions.AwaitedReturns, #12qds7t), in every async form. A generator's
// return is a site only for a rule that asks for it, and this rule doesn't yet.
func TestInvariantMutableJudgesAnAsyncReturnAgainstTheAwaitedType(test *testing.T) {
	test.Parallel()
	const dogs = animals + "const dogs: Dog[] = [rex];\n"
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		"the sync form":     {dogs + `function all(): Animal[] { return dogs; }`, "dogs"},
		"an async function": {dogs + `async function all(): Promise<Animal[]> { return dogs; }`, "dogs"},
		"an async arrow":    {dogs + `const all = async (): Promise<Animal[]> => dogs;`, "dogs"},
		"an async method":   {dogs + `class Kennel { async all(): Promise<Animal[]> { return dogs; } }`, "dogs"},
		"return await":      {dogs + `async function all(): Promise<Animal[]> { return await dogs; }`, "await dogs"},
		"a promise of the array": {
			animals + `declare const pending: Promise<Dog[]>;
async function all(): Promise<Animal[]> { return pending; }`,
			"pending",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, InvariantMutable, fixture.source)
			rule_testing.ExpectFindings(test, result, "mutableWidening")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
	for name, source := range map[string]string{
		"a read-only view":    dogs + `async function all(): Promise<readonly Animal[]> { return dogs; }`,
		"the same type":       dogs + `async function all(): Promise<Dog[]> { return dogs; }`,
		"a fresh array":       dogs + `async function all(): Promise<Animal[]> { return [rex]; }`,
		"no annotated return": dogs + `async function all() { return dogs; }`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, InvariantMutable, source))
		})
	}
	test.Run("a generator, not measured yet", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectClean(test,
			runAdamic(test, InvariantMutable, dogs+`function* all(): Generator<number, Animal[]> { return dogs; }`))
	})
}

// TestInvariantMutableJudgesAnAccessorPairPerDirection: #sjmasfj, Adamic's amendment to
// classes.mutable-location-invariance. An accessor pair is no one storage: its getter says what a read gets and its
// setter what a write may send, so where the source's member is a class's own get and set, or the default library's
// declaration of a host object, the getter is judged covariantly against the target's read type and the setter
// contravariantly against its write type. Any other source, a field or an accessor pair no body or platform stands
// behind, is one type both ways, against the target's read and write types alike. Each row but the wider getter is
// accepted by strict tsc; the class rows' reported shapes throw in Node, and the silent class row runs clean.
func TestInvariantMutableJudgesAnAccessorPairPerDirection(test *testing.T) {
	test.Parallel()
	const label = `class Label {
	#text = '';
	get text(): string { return this.#text; }
	set text(value: string | null) { this.#text = value ?? ''; }
}
`
	for name, fixture := range map[string]struct {
		source string
		// span is the finding's text, empty where the row is silent.
		span string
	}{
		// The repro: Element narrows Node's textContent getter to string, its setter still taking string | null.
		"an element seen as a Node": {`/// <reference lib="dom" />
function walk(root: Node): void { root.textContent = null; }
walk(document.createElement('div'));`, ""},
		"an element a Node is asked about": {`/// <reference lib="dom" />
declare const parent: Node;
parent.contains(document.createElement('div'));`, ""},
		// `window` is Window & typeof globalThis, whose location the checker builds from Window's pair and the global
		// `var location: Location`, no accessor of its own and taking only Location; the one host attribute behind both
		// takes a string, so the wider view's `string | Location` lands in the platform's setter (loom, #sjmasfj).
		"the window seen as an interface extending Window": {`/// <reference lib="dom" />
interface Bridged extends Window { bridge?: { post(message: string): void } }
const bridged = window as Bridged;
bridged.bridge?.post('ready');`, ""},
		// The same property built with a program's field beside the library's pair: no platform contract covers the
		// field, so the property is one type both ways and the wider view's string is no Location.
		"a window joined to a field seen as a Window": {`/// <reference lib="dom" />
declare const shown: Window & { location: Location };
const view: Window = shown;`, "shown"},
		// The probe's shape in program code: the write through the wider view lands in the class's own setter.
		"a class's accessor pair seen through a field": {label + `
function clear(view: { text: string | null }): void { view.text = null; }
const shown = new Label();
clear(shown);
shown.text.toUpperCase();`, ""},
		"a setter narrower than the target's write type": {`class Label {
	#text = '';
	get text(): string { return this.#text; }
	set text(value: string) { this.#text = value; }
}
function clear(view: { text: string | null }): void { view.text = null; }
const shown = new Label();
clear(shown);
shown.text.toUpperCase();`, "shown"},
		// tsc refuses this one too, relating the getter to the read type; the row pins the rule's own covariant check.
		"a getter wider than the target's read type": {`class Label {
	#text: string | null = '';
	get text(): string | null { return this.#text; }
	set text(value: string | null) { this.#text = value; }
}
declare const shown: Label;
const view: { get text(): string; set text(value: string | null) } = shown;`, "shown"},
		// The accessor pair is met first with the field's two read types, so it must not stand in for the field's pair.
		"a field after an accessor pair of the same read types": {`class Note {
	#text = '';
	get text(): string { return this.#text; }
	set text(value: string | null) { this.#text = value ?? ''; }
	note: string = '';
}
declare const shown: Note;
const view: { text: string | null; note: string | null } = shown;`, "shown"},
		"a field a subclass narrows": {`class Base { value: string | null = null; }
class Narrowed extends Base { override value: string = ''; }
declare const narrowed: Narrowed;
const view: { value: string | null } = narrowed;`, "narrowed"},
		// Adamic's row: tsc relates properties by read type alone, so a field taken as a split pair would take null.
		"a field seen as a split accessor pair": {`
interface Labelled { get text(): string; set text(value: string | null); }
class Field { text = 'a'; }
const seen: Labelled = new Field();
seen.text = null;`, "new Field()"},
		// An interface's pair and an ambient class's have no body that keeps them coherent: a plain object may stand
		// behind either, so each is one type both ways.
		"an interface's accessor pair": {`
interface Labelled { get text(): string; set text(value: string | null); }
declare const labelled: Labelled;
const view: { text: string | null } = labelled;`, "labelled"},
		"an ambient class's accessor pair": {`
declare class Labelled { get text(): string; set text(value: string | null); }
declare const labelled: Labelled;
const view: { text: string | null } = labelled;`, "labelled"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{"Case.ts": fixture.source}
			if name == "a getter wider than the target's read type" {
				if diagnostics := ambientSemanticDiagnostics(test, files); len(diagnostics) == 0 {
					test.Error("tsc accepted a getter wider than the target's read type")
				}
			} else {
				ambientCheckTypes(test, files)
			}
			result := rule_testing.RunTypedFilesWithSetup(
				test,
				InvariantMutable,
				files,
				"Case.ts",
				ambientSetup(test, files),
			)
			if fixture.span == "" {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "mutableWidening")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// writeTypedPairs is a rule that walks every site with options and reports each site whose walk offers its judge a
// pair that is mutable or carries a write type, so a test can see which walks WalkOptions.WriteTypes reaches. No
// other rule's judge reads either, so this stands in for one that would.
func writeTypedPairs(options flow.WalkOptions) rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name:             "adamic/write-typed-pairs",
		NeedsTypeChecker: true,
		Run: func(ruleContext rule.Context, given rule.Given[rule.NoOptions]) rule.Listeners {
			if ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil {
				return nil
			}
			walker := flow.WalkerFor(ruleContext)
			judge := func(pair flow.Pair) (bool, bool) {
				return pair.Mutable || pair.SourceWrite != nil || pair.TargetWrite != nil, true
			}
			return walker.Listeners(func(site flow.Site) {
				if _, wrong := walker.WalkWith(site, judge, options); wrong {
					ruleContext.ReportNode(site.Node, rule.Message{Id: "writeTyped", Description: "write-typed"})
				}
			})
		},
	}
}

// TestOnlyAWalkAskingForWriteTypesSeesThem: the option is invariant-mutable's alone. Adamic's field built with `new`
// and seen as a split pair offers no mutable pair and no write type to the plain walk, nor to no-indexed-access-write's
// options; asked for write types, the walk offers the split pair, mutable, since its view reads back what it writes.
func TestOnlyAWalkAskingForWriteTypesSeesThem(test *testing.T) {
	test.Parallel()
	source := `interface Labelled { get text(): string; set text(value: string | null); }
class Field { text = 'a'; }
const seen: Labelled = new Field();`
	for name, fixture := range map[string]struct {
		options flow.WalkOptions
		seen    bool
	}{
		"the plain walk":                    {flow.WalkOptions{}, false},
		"no-indexed-access-write's options": {flow.WalkOptions{Methods: true}, false},
		"invariant-mutable's other options": {flow.WalkOptions{ObjectIntersections: true, Methods: true}, false},
		"a walk asking for write types":     {flow.WalkOptions{WriteTypes: true}, true},
		"invariant-mutable's own options": {
			flow.WalkOptions{ObjectIntersections: true, Methods: true, WriteTypes: true},
			true,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, writeTypedPairs(fixture.options), source)
			if !fixture.seen {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "writeTyped")
			expectSpans(test, source, result, "new Field()")
		})
	}
}

// TestInvariantMutableStaysCleanOnAdamicsPrograms: Adamic 0.1 compiles all ten.
func TestInvariantMutableStaysCleanOnAdamicsPrograms(test *testing.T) {
	test.Parallel()
	expectProgramsClean(test, InvariantMutable)
}

// TestInvariantMutableNamesTheSlot: the message says which part can be written through and both types
// there, since `'Dog[]' is seen as 'Animal[]'` alone does not say where to put the `readonly`.
func TestInvariantMutableNamesTheSlot(test *testing.T) {
	test.Parallel()
	source := animals + `
const kennel: { readonly dogs: Dog[] } = { dogs: [rex] };
const pen: { readonly dogs: Animal[] } = kennel;`
	result := runAdamic(test, InvariantMutable, source)
	rule_testing.ExpectFindings(test, result, "mutableWidening")
	description := result.Diagnostics[0].Message.Description
	for _, want := range []string{"`kennel.dogs[]`", "'Dog'", "'Animal'"} {
		if !strings.Contains(description, want) {
			test.Errorf("the message does not name %s: %s", want, description)
		}
	}
}
