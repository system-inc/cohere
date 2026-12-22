package adamic

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// recordBuildPrelude declares the values a key-by-key build writes, beside exactPrelude's marked merged.
const recordBuildPrelude = `declare const questions: { readonly id: string; readonly value: number }[];
declare function use(value: unknown): void;
`

// TestExactRecordBuiltKeyByKeyIsExactByOrigin (#3b0v08n, form 1): a const initialized with a fresh `{}`, written only
// by indexed assignment under a string or number key before the read, is exact at the read, passed to the marker and
// spread. A record typed the same but made any other way, or touched any other way before the read, is not: the pin is
// a `Record<string, number>` assigned from an object holding a symbol key, which a spread copies.
func TestExactRecordBuiltKeyByKeyIsExactByOrigin(test *testing.T) {
	test.Parallel()
	runExactRowsAfter(test, exactPrelude+recordBuildPrelude, exactMarkerFiles, map[string]exactRow{
		"built in a loop, passed to the marker": {source: `const fields: Record<string, number> = {};
for (const question of questions) fields[question.id] = question.value;
merged(fields);`},
		"built, then spread": {source: `const fields: Record<string, number> = {};
fields['a'] = 1;
const copy = { ...base, ...fields };`},
		"a key of literals": {source: `declare const key: 'a' | 'b';
const fields: Record<string, number> = {};
fields[key] = 1;
merged(fields);`},
		"a number key": {source: `const fields: Record<number, string> = {};
fields[0] = 'first';
merged(fields);`},
		"passed after the read": {source: `const fields: Record<string, number> = {};
fields['a'] = 1;
merged(fields);
use(fields);`},
		"the pin: assigned from an object holding a symbol key": {`declare const hidden: unique symbol;
const wide = { [hidden]: 1, a: 2 };
const fields: Record<string, number> = wide;
const copy = { ...base, ...fields };`, []string{"laterSpread"}, []string{"...fields"}},
		"a literal with members": {`const fields: Record<string, number> = { a: 1 };
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"a let": {`let fields: Record<string, number> = {};
fields['a'] = 1;
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"Object.assign into it": {`const fields: Record<string, number> = {};
Object.assign(fields, { a: 1 });
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"an alias": {`const fields: Record<string, number> = {};
const other = fields;
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"put in an object by shorthand": {`const fields: Record<string, number> = {};
const holder = { fields };
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"passed to a call before the read": {`const fields: Record<string, number> = {};
use(fields);
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"written in a closure": {`const fields: Record<string, number> = {};
questions.forEach((question) => { fields[question.id] = question.value; });
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"read in a closure": {`const fields: Record<string, number> = {};
fields['a'] = 1;
const later = (): object => merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"a compound write": {`const fields: Record<string, number> = {};
fields['a'] = 1;
fields['a'] += 1;
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"a key typed any": {`declare const key: any;
const fields: Record<string, number> = {};
fields[key] = 1;
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"passed after the read in a loop around it": {`const fields: Record<string, number> = {};
for (const question of questions) {
	merged(fields);
	use(fields);
}`, []string{"inexactArgument"}, []string{"fields"}},
		"written by a hoisted function called before the read": {`declare const hidden: unique symbol;
const fields: Record<string, number> = {};
fields['a'] = 1;
writeHidden();
merged(fields);
function writeHidden() { Object.assign(fields, { [hidden]: 1 }); }`, []string{"inexactArgument"}, []string{"fields"}},
		"written by a hoisted generator run before the read": {`declare const hidden: unique symbol;
const fields: Record<string, number> = {};
fields['a'] = 1;
writeHidden().next();
merged(fields);
function* writeHidden() { Object.assign(fields, { [hidden]: 1 }); yield 1; }`,
			[]string{"inexactArgument"}, []string{"fields"}},
		"captured after the read and never written": {`const fields: Record<string, number> = {};
fields['a'] = 1;
merged(fields);
const later = (): object => fields;`, []string{"inexactArgument"}, []string{"fields"}},
		"a type with a property": {`const fields: { a?: number; [key: string]: number | undefined } = {};
fields['b'] = 1;
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
	})
}

// TestExactRecordBuiltKeyByKeyIsJudgedWithNoContract (#3b0v08n, form 1): a key-by-key build is exact by its origin
// alone, proved where it is read and trusting no tag or marker, so a program holding neither, whose gate is closed,
// judges its spread the same way: the build is accepted and the pin reported. The gate spares the contract's checks
// and never changes a verdict.
func TestExactRecordBuiltKeyByKeyIsJudgedWithNoContract(test *testing.T) {
	test.Parallel()
	runExactRowsAfter(test, "declare const base: { z: number };\n", nil, map[string]exactRow{
		"built, then spread": {source: `const fields: Record<string, number> = {};
fields['a'] = 1;
const copy = { ...base, ...fields };`},
		"the pin: assigned from an object holding a symbol key": {`declare const hidden: unique symbol;
const wide = { [hidden]: 1, a: 2 };
const fields: Record<string, number> = wide;
const copy = { ...base, ...fields };`, []string{"laterSpread"}, []string{"...fields"}},
	})
}

// scriptGlobalsConfiguration is adamicConfiguration but for a file with no import or export being a script, whose
// top-level names every other file reads.
const scriptGlobalsConfiguration = `{ "compilerOptions": { "strict": true, "noEmit": true, "module": "esnext", ` +
	`"moduleResolution": "bundler", "moduleDetection": "auto", "allowImportingTsExtensions": true, ` +
	`"target": "es2024", "lib": ["es2024"], "types": [] }, "include": ["**/*.ts"] }`

// TestExactRecordReadInAnotherFileIsNotExact (#cq33ht4): a script's top-level const is a global another file reads by
// name, and nothing says which file's code runs first. So a record built key by key is refused there wherever the two
// files' places fall: with a comment above the script's own code, which puts its uses past the read's place, and with
// one above the read, which puts them before it. A record literal, whose other uses a third file could hold, is
// refused there too.
func TestExactRecordReadInAnotherFileIsNotExact(test *testing.T) {
	test.Parallel()
	const built = `const fields: Record<string, number> = {};
fields['a'] = 1;
Object.assign(fields, { b: 2 });
`
	const spread = "export {};\n" + spreadBase + "const copy = { ...base, ...fields };\n"
	const passed = `import type { ExactType } from './Markers.ts';
export function firstOf(byKey: Readonly<Record<string, ExactType<{ a: number }>>>): unknown {
	return byKey['k'];
}
firstOf(literal);
`
	comment := "/* " + strings.Repeat("A plain comment. ", 40) + "*/\n"
	for name, row := range map[string]struct {
		script string
		reader string
		id     string
		span   string
	}{
		"a build, a comment above the script": {comment + built, spread, "laterSpread", "...fields"},
		"a build, a comment above the read":   {built, comment + spread, "laterSpread", "...fields"},
		"a record literal":                    {"const literal = { k: { a: 1 } };\n", passed, "inexactRecordArgument", "literal"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runGuarded(test, map[string]string{
				"tsconfig.json": scriptGlobalsConfiguration,
				"Markers.ts":    exactMarkerHome,
				"Globals.ts":    row.script,
				"Case.ts":       row.reader,
			}, heldGuardsOn)
			rule_testing.ExpectFindings(test, result, row.id)
			expectSpans(test, row.reader, result, row.span)
		})
	}
}

// TestExactResultDeclaredIsHeldAndTrusted (#3b0v08n, form 2): a function, method or getter whose declared return type
// is the marker holds every return to the contract, and a call to it, or a read of the getter, is an exact origin.
// Overloads, the implementation and overrides agree. The pin is a body returning a const annotated narrower than the
// value it was given, which still carries the wider key.
func TestExactResultDeclaredIsHeldAndTrusted(test *testing.T) {
	test.Parallel()
	runExactRowsAfter(test, exactPrelude+recordBuildPrelude, exactMarkerFiles, map[string]exactRow{
		"a fresh literal returned, the call passed and spread": {source: `function make(): ExactType<{ a: number }> {
	return { a: 1 };
}
merged(make());
const copy = { ...base, ...make() };`},
		"a spread of exact values returned": {source: `function both(
	first: ExactType<{ a: number }>,
	second: ExactType<{ b: number }>,
): ExactType<{ a: number; b: number }> {
	return { ...first, ...second };
}
merged(both({ a: 1 }, { b: 2 }));`},
		"the function's own type parameters": {source: `
function mergedShapeOf<Shape extends object, Added extends object>(
	shape: ExactType<Shape>,
	added: ExactType<Added>,
): ExactType<Shape & Added> {
	return { ...shape, ...added };
}
merged(mergedShapeOf({ a: 1 }, { b: 2 }));`},
		"a method and a getter": {source: `class Box {
	make(): ExactType<{ a: number }> { return { a: 1 }; }
	get shape(): ExactType<{ a: number }> { return { a: 2 }; }
}
declare const box: Box;
merged(box.make());
merged(box.shape);`},
		"every overload marked": {source: `function over(): ExactType<{ a: number }>;
function over(flag: boolean): ExactType<{ a: number }>;
function over(flag?: boolean): ExactType<{ a: number }> { return { a: flag ? 1 : 0 }; }
merged(over());`},
		"an override marked": {source: `class Base { make(): ExactType<{ a: number }> { return { a: 1 }; } }
class Child extends Base { override make(): ExactType<{ a: number }> { return { a: 2 }; } }`},
		"undefined returned where the result admits it": {source: `
function maybe(flag: boolean): ExactType<{ a: number }> | undefined {
	if (flag) { return undefined; }
	return { a: 1 };
}`},
		"the pin: a narrower annotation on the way": {`const x = { a: 1, b: 2 };
function make(): ExactType<{ a: number }> {
	const v: { a: number } = x;
	return v;
}`, []string{"inexactReturn"}, []string{"v"}},
		"an exact value naming a key the result leaves out": {`const Wide = { a: 1, b: 2 };
function make(): ExactType<{ a: number }> { return Wide; }`, []string{"hiddenKeyReturn"}, []string{"Wide"}},
		"an unmarked result": {`function plain(): { a: number } { return { a: 1 }; }
merged(plain());`, []string{"inexactArgument"}, []string{"plain()"}},
		"an overload without the marker": {`function over(): { a: number };
function over(flag: boolean): ExactType<{ a: number }>;
function over(flag?: boolean): ExactType<{ a: number }> { return { a: flag ? 1 : 0 }; }`,
			[]string{"unmarkedResultHere"}, []string{"over"}},
		"an override without the marker": {`class Base { make(): ExactType<{ a: number }> { return { a: 1 }; } }
class Child extends Base { override make(): { a: number } { return x; } }
declare const x: { a: number };`, []string{"unmarkedResultOverride"}, []string{"make"}},
		"a function type literal": {`type MakeType = () => ExactType<{ a: number }>;`,
			[]string{"misplacedExactMarker"}, []string{"ExactType<{ a: number }>"}},
		"an interface's method signature": {`interface Maker { make(): ExactType<{ a: number }>; }`,
			[]string{"misplacedExactMarker"}, []string{"ExactType<{ a: number }>"}},
		"an abstract method": {`abstract class Maker { abstract make(): ExactType<{ a: number }>; }`,
			[]string{"misplacedExactMarker"}, []string{"ExactType<{ a: number }>"}},
		"an object literal's method": {`const maker = { make(): ExactType<{ a: number }> { return { a: 1 }; } };`,
			[]string{"misplacedExactMarker"}, []string{"ExactType<{ a: number }>"}},
		"a function expression": {`const make = function (): ExactType<{ a: number }> { return { a: 1 }; };`,
			[]string{"misplacedExactMarker"}, []string{"ExactType<{ a: number }>"}},
		"a generator": {`function* make(): ExactType<Generator<number>> { yield 1; }`,
			[]string{"misplacedExactMarker"}, []string{"ExactType<Generator<number>>"}},
		"a promise of the marker": {`async function make(): Promise<ExactType<{ a: number }>> { return { a: 1 }; }`,
			[]string{"misplacedExactMarker"}, []string{"ExactType<{ a: number }>"}},
	})
}

// mergeOf is a function returning spread, of two exact parameters, Shape's and then Added's, and a third whose shape
// is known, with its result declared `ExactType<result>`.
func mergeOf(result string, spread string) string {
	return `function mergedShapeOf<Shape extends object, Added extends object>(
	shape: ExactType<Shape>,
	added: ExactType<Added>,
	other: ExactType<{ c: number }>,
): ExactType<` + result + `> {
	return ` + spread + `;
}
`
}

// TestExactResultMergeFitsOmitOfTheSecondAndTheSecond (#3b0v08n, Adamic's merge fit): a return of `{ ...a, ...b }`,
// both exact, fits a result declared `ExactType<Omit<A, keyof B> & B>` with lib's Omit, A a's type and B b's, beside
// the plain `A & B`. Nothing more general fits: each other form names a key set the spread may not hold, or is one the
// ruling didn't name, and is reported as the return it is.
func TestExactResultMergeFitsOmitOfTheSecondAndTheSecond(test *testing.T) {
	test.Parallel()
	const merge = "{ ...shape, ...added }"
	runExactRowsAfter(test, exactPrelude, exactMarkerFiles, map[string]exactRow{
		"type parameters": {source: mergeOf("Omit<Shape, keyof Added> & Added", merge) +
			`merged(mergedShapeOf({ a: 1, k: 'text' }, { k: 2 }, { c: 3 }));`},
		"known shapes": {source: `type First = { a: number; k: string };
type Second = { k: number };
function mergedOf(
	first: ExactType<First>,
	second: ExactType<Second>,
): ExactType<Omit<First, keyof Second> & Second> {
	return { ...first, ...second };
}
merged(mergedOf({ a: 1, k: 'text' }, { k: 2 }));`},
		"parenthesized": {source: mergeOf("(Omit<Shape, (keyof Added)>) & (Added)", "({ ...shape, ...added })")},
		"the omit keyed by the first": {mergeOf("Omit<Shape, keyof Shape> & Added", merge),
			[]string{"hiddenKeyReturn"}, []string{merge}},
		"the omit of another type": {mergeOf("Omit<Shape & { c: number }, keyof Added> & Added", merge),
			[]string{"hiddenKeyReturn"}, []string{merge}},
		"the second member not the second spread": {mergeOf("Omit<Shape, keyof Added> & Shape", merge),
			[]string{"hiddenKeyReturn"}, []string{merge}},
		"a key named in place of keyof": {mergeOf("Omit<Shape, 'a'> & Added", merge),
			[]string{"hiddenKeyReturn"}, []string{merge}},
		"another operator in place of keyof": {mergeOf("Omit<Shape, readonly Added> & Added", merge),
			[]string{"hiddenKeyReturn"}, []string{merge}},
		"the second named first": {mergeOf("Added & Omit<Shape, keyof Added>", merge),
			[]string{"hiddenKeyReturn"}, []string{merge}},
		"a third spread": {mergeOf("Omit<Shape, keyof Added> & Added", "{ ...shape, ...added, ...other }"),
			[]string{"hiddenKeyReturn"}, []string{"{ ...shape, ...added, ...other }"}},
		"a project's own Omit": {`type Omit<Kept, Left extends PropertyKey> = Pick<Kept, never>;
` + mergeOf("Omit<Shape, keyof Added> & Added", merge), []string{"hiddenKeyReturn"}, []string{merge}},
		"a spread not exact": {`declare const loose: { k: number };
function mergedOf<Shape extends object>(
	shape: ExactType<Shape>,
): ExactType<Omit<Shape, keyof typeof loose> & typeof loose> {
	return { ...shape, ...loose };
}`, []string{"inexactReturn", "laterSpread"}, []string{"{ ...shape, ...loose }", "...loose"}},
	})
}

// receiverPrelude declares the marker, a value holding a symbol key its type hides, and a function whose parameter is
// declared exact and returned rather than spread, so a row with a guard off reports only what the call carries.
const receiverPrelude = `import type { ExactType } from './Markers.ts';
declare const hidden: unique symbol;
const loose = { [hidden]: 1, a: 1 };
export function strict(shape: ExactType<{ a: number }>): object { return shape; }
`

// TestExactResultTrustsAReceiverThatIsAnInstance (#3b0v08n, Adamic's ruling on form 2's receiver): a class type is
// structural, so an object literal can stand where it is wanted and run any function as the marked method. With
// adamic/nominal-class off somewhere, a call through a class-typed receiver is an exact origin only for a class tsc
// holds nominal, one with a `private`, `protected` or `#private` member, inherited ones included, or through `this`,
// `super` or a fresh `new`. A static member and a function called through a binding typed like it are never trusted.
func TestExactResultTrustsAReceiverThatIsAnInstance(test *testing.T) {
	test.Parallel()
	nominalClassOff := rule_testing.Guards{}
	for name := range heldGuardsOn {
		nominalClassOff[name] = rule_testing.GuardOnEverywhere
	}
	nominalClassOff[NominalClass.Name] = rule_testing.GuardOnHereOffElsewhere
	const plain = "class Maker { make(): ExactType<{ a: number }> { return { a: 1 }; } }\n"
	runExactRowsUnder(test, receiverPrelude, exactMarkerFiles, nominalClassOff, map[string]exactRow{
		"the probe: an object literal typed as the class": {plain + `const fake: Maker = { make: () => loose };
strict(fake.make());`, []string{"inexactArgument"}, []string{"fake.make()"}},
		"an object literal typed as the class, read through a getter": {
			`class Maker { get shape(): ExactType<{ a: number }> { return { a: 1 }; } }
const fake: Maker = { shape: loose };
strict(fake.shape);`, []string{"inexactArgument"}, []string{"fake.shape"}},
		"a function called through a binding typed like it": {`function make(): ExactType<{ a: number }> {
	return { a: 1 };
}
const other: typeof make = () => loose;
strict(other());`, []string{"inexactArgument"}, []string{"other()"}},
		"a #private class through an instance": {source: `class Maker {
	#seal = 0;
	make(): ExactType<{ a: number }> { return { a: 1 }; }
}
const maker = new Maker();
strict(maker.make());`},
		"a private member inherited": {source: `class Sealed { private seal = 0; }
class Maker extends Sealed { make(): ExactType<{ a: number }> { return { a: 1 }; } }
declare const maker: Maker;
strict(maker.make());`},
		"a protected member": {source: `class Maker {
	protected seal = 0;
	get shape(): ExactType<{ a: number }> { return { a: 1 }; }
}
declare const maker: Maker;
strict(maker.shape);`},
		"this inside the class": {source: `class Maker {
	make(): ExactType<{ a: number }> { return { a: 1 }; }
	again(): object { return strict(this.make()); }
}`},
		"super in a subclass": {source: plain + `class Child extends Maker {
	again(): object { return strict(super.make()); }
}`},
		"a fresh new": {source: plain + `strict(new Maker().make());`},
		"a function called by its name": {source: `function make(): ExactType<{ a: number }> {
	return { a: 1 };
}
strict(make());`},
	})
	runExactRowsAfter(test, receiverPrelude, exactMarkerFiles, map[string]exactRow{
		"a plain class with nominal-class on": {source: plain + `declare const maker: Maker;
strict(maker.make());`},
		"an interface-typed receiver": {plain + `interface Made extends Maker {}
declare const made: Made;
strict(made.make());`, []string{"inexactArgument"}, []string{"made.make()"}},
		"a static method, with nominal-class on": {`class Maker {
	static make(): ExactType<{ a: number }> { return { a: 1 }; }
}
strict(Maker.make());`, []string{"inexactArgument"}, []string{"Maker.make()"}},
	})
}
