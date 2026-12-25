package adamic

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// propertyPrelude declares Facts, whose shape is marked ExactType, a value of it, a look-alike whose shape isn't, and
// spread, a function whose parameter is marked, to read a value as exact through.
const propertyPrelude = `import type { ExactType } from './Markers.ts';
declare const base: { z: number };
declare const flag: boolean;
type Check = (value: unknown) => boolean;
declare const isString: Check;
type NameShape = { readonly name: Check };
export interface Facts {
	readonly shape: ExactType<NameShape>;
	readonly exact: boolean;
}
declare const facts: Facts;
declare const loose: { readonly shape: NameShape; readonly exact: boolean };
export function spread(shape: ExactType<NameShape>): object {
	return { ...base, ...shape };
}
`

// keeper is a generic function whose type parameter's constraint carries the marker.
const keeper = `function keep<Kept extends Facts>(value: Kept): Kept { return value; }
`

// runPropertyRows runs each row as Case.ts after propertyPrelude, beside the marker's home, with every guard of the
// held trust on.
func runPropertyRows(test *testing.T, rows map[string]exactRow) {
	test.Helper()
	runPropertyRowsAfter(test, propertyPrelude, exactMarkerFiles, rows)
}

// runPropertyRowsAfter runs each row as Case.ts after prelude, beside files, with every guard of the held trust on.
func runPropertyRowsAfter(test *testing.T, prelude string, files map[string]string, rows map[string]exactRow) {
	test.Helper()
	for name, row := range rows {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := prelude + row.source
			program := map[string]string{"Case.ts": source}
			for file, contents := range files {
				program[file] = contents
			}
			result := runGuarded(test, program, heldGuardsOn)
			if len(row.ids) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, row.ids...)
			expectSpans(test, source, result, row.spans...)
		})
	}
}

// TestExactPropertyAcceptsEveryExactAcquisition: each way a value acquires Facts with an exact shape passes, and a
// read of shape through Facts is exact wherever the type carries the marker.
func TestExactPropertyAcceptsEveryExactAcquisition(test *testing.T) {
	test.Parallel()
	runPropertyRows(test, exactPropertyAcceptedRows())
}

// exactPropertyAcceptedRows are the ways a value acquires Facts with an exact shape, each of which passes.
func exactPropertyAcceptedRows() map[string]exactRow {
	return map[string]exactRow{
		"a literal typed by it": {source: `const made: Facts = { shape: { name: isString }, exact: false };`},
		"a literal holding a const": {source: `const Shape = { name: isString };
const made: Facts = { shape: Shape, exact: false };`},
		"a spread of a value of it": {source: `const copy: Facts = { ...facts, exact: true };`},
		"a source of a type extending it": {source: `interface Wider extends Facts { readonly label: string }
declare const wider: Wider;
const seen: Facts = wider;`},
		"a return": {source: `function make(): Facts { return { shape: { name: isString }, exact: true }; }`},
		"an argument": {source: `declare function use(value: Facts): void;
use({ shape: { name: isString }, exact: true });`},
		"an assignment": {source: `let held: Facts = facts;
held = { ...facts };`},
		"a field initializer": {source: `class Box {
	readonly held: Facts = { shape: { name: isString }, exact: false };
}`},
		"a conditional of exact shapes": {source: `const Shape = { name: isString };
const made: Facts = { shape: flag ? Shape : { name: isString }, exact: false };`},
		"a read through it": {source: `spread(facts.shape);
const merged = { ...base, ...facts.shape };`},
		"a read through an intersection": {source: `declare const both: { readonly label: string } & Facts;
spread(both.shape);
const seen: Facts & { readonly label: string } = { ...facts, label: 'x' };`},
		"a read through a union whose every member marks it": {source: `interface Other {
	readonly shape: ExactType<NameShape>;
}
declare const either: Facts | Other;
spread(either.shape);`},
		"a union's member the value is": {source: `const either: Facts | { readonly kind: 'a' } = {
	shape: { name: isString }, exact: true,
};`},
		"a read in a generic body": {source: `function inner<Inner extends Facts>(value: Inner): object {
	return spread(value.shape);
}`},
		"a binding inferred from an exact value": {source: keeper + `keep({ shape: { name: isString }, exact: true });
keep(facts);`},
		"an explicit binding with an exact value": {source: keeper +
			`keep<{ readonly shape: NameShape; readonly exact: boolean }>({
	shape: { name: isString }, exact: true,
});`},
		"a class implementing it, its field held exact": {source: `class Held implements Facts {
	readonly shape: NameShape;
	readonly exact = false;
	constructor(shape: ExactType<NameShape>) { this.shape = shape; }
}
declare const held: Held;
const seen: Facts = held;`},
		"a read through readonly and picked views": {source: `declare const frozen: Readonly<Facts>;
declare const picked: Pick<Facts, 'shape'>;
spread(frozen.shape);
spread(picked.shape);`},
		"an assertion from a value of it": {source: `declare const wider: Facts | undefined;
const seen = wider as Facts;`},
	}
}

// TestExactPropertyReportsEveryInexactAcquisition: a value acquiring Facts by any road with a shape it can't show is
// exact, a shape naming a key the slot hides, `any`, an assertion, and the refusals of the declaration itself.
func TestExactPropertyReportsEveryInexactAcquisition(test *testing.T) {
	test.Parallel()
	runPropertyRows(test, exactPropertyReportedRows())
}

// exactPropertyReportedRows are the inexact acquisitions of Facts and the refusals of the declaration, each reported.
func exactPropertyReportedRows() map[string]exactRow {
	return map[string]exactRow{
		"a widening": {`const seen: Facts = loose;`, []string{"inexactProperty"}, []string{"loose"}},
		"a return":   {`function make(): Facts { return loose; }`, []string{"inexactProperty"}, []string{"loose"}},
		"an argument": {`declare function use(value: Facts): void; use(loose);`, []string{"inexactProperty"},
			[]string{"loose"}},
		"an assignment": {`let held: Facts = facts; held = loose;`, []string{"inexactProperty"},
			[]string{"loose"}},
		"a field initializer": {`class Box { readonly held: Facts = loose; }`, []string{"inexactProperty"},
			[]string{"loose"}},
		"a literal with an inexact shape": {`declare const wide: NameShape;
const made: Facts = { shape: wide, exact: false };`, []string{"inexactProperty"},
			[]string{"{ shape: wide, exact: false }"}},
		"a spread of a look-alike": {`const made: Facts = { ...loose };`, []string{"inexactProperty"},
			[]string{"{ ...loose }"}},
		"a literal's property": {`const holder: { readonly facts: Facts } = { facts: loose };`,
			[]string{"inexactProperty"}, []string{"loose"}},
		"a nested widening": {`declare const looseHolder: { readonly facts: typeof loose };
const holder: { readonly facts: Facts } = looseHolder;`, []string{"inexactProperty"}, []string{"looseHolder"}},
		"a union's member the value is": {`const either: Facts | { readonly kind: 'a' } = loose;`,
			[]string{"inexactProperty"}, []string{"loose"}},
		"a literal into a union's member": {`declare const wide: NameShape;
const either: Facts | { readonly kind: 'a' } = { shape: wide, exact: true };`, []string{"inexactProperty"},
			[]string{"{ shape: wide, exact: true }"}},
		"an exact shape naming a key the slot hides": {`const Wide = { name: isString, age: isString };
const made: Facts = { shape: Wide, exact: false };`, []string{"hiddenKeyProperty"},
			[]string{"{ shape: Wide, exact: false }"}},
		"a marked source whose shape names a key the slot hides": {`interface WideFacts {
	readonly shape: ExactType<{ readonly name: Check; readonly age: Check }>;
	readonly exact: boolean;
}
declare const wideFacts: WideFacts;
const narrow: Facts = wideFacts;`, []string{"hiddenKeyProperty"}, []string{"wideFacts"}},
		"any": {`declare const parsed: any; const made: Facts = parsed;`, []string{"anyIntoExactProperty"},
			[]string{"parsed"}},
		"any below": {`declare const parsed: any;
const holder: { readonly facts: Facts } = parsed;`, []string{"anyIntoExactProperty"}, []string{"parsed"}},
		"an assertion": {`const made = loose as Facts;`, []string{"castIntoExactProperty"},
			[]string{"loose as Facts"}},
		"an assertion of a literal": {`const made = { shape: { name: isString }, exact: true } as Facts;`,
			[]string{"castIntoExactProperty"}, []string{"{ shape: { name: isString }, exact: true } as Facts"}},
		"a writable marked property, whose read is no exact value": {`interface Writable {
	shape: ExactType<NameShape>;
}
declare const writable: Writable;
declare const frozen: Readonly<Writable>;
spread(writable.shape);
spread(frozen.shape);`, []string{"writableExactProperty", "inexactArgument", "inexactArgument"},
			[]string{"ExactType<NameShape>", "writable.shape", "frozen.shape"}},
		"a class implementing it, its field not held": {`class Loose implements Facts {
	readonly shape = loose.shape;
	readonly exact = false;
}`, []string{"inexactImplementation"}, []string{"shape"}},
		"a class implementing it, its field written through a cast": {`class Loose implements Facts {
	readonly shape: NameShape = { name: isString };
	readonly exact = false;
	constructor() { (this.shape as unknown) = loose.shape; }
}`, []string{"inexactImplementation"}, []string{"shape"}},
		"a class implementing it, its field written by its key through a cast": {`class Loose implements Facts {
	readonly shape: NameShape = { name: isString };
	readonly exact = false;
	constructor() { (this['shape'] as unknown) = loose.shape; }
}`, []string{"inexactImplementation"}, []string{"shape"}},
		"a class implementing it, its field writable": {`class Loose implements Facts {
	shape: NameShape = { name: isString };
	readonly exact = false;
}`, []string{"inexactImplementation"}, []string{"shape"}},
		"a read through a writable mapped view": {`type WritableFacts = { -readonly [Key in keyof Facts]: Facts[Key] };
declare const writableView: WritableFacts;
spread(writableView.shape);`, []string{"inexactArgument"}, []string{"writableView.shape"}},
		"a read through a union with an unmarked member": {`declare const either: Facts | typeof loose;
spread(either.shape);`, []string{"inexactArgument"}, []string{"either.shape"}},
		"a read through an intersection another member supplies": {`declare const mixed: Facts & typeof loose;
spread(mixed.shape);`, []string{"inexactArgument"}, []string{"mixed.shape"}},
		"a binding inferred from a look-alike": {keeper + `keep(loose);`, []string{"inexactProperty"},
			[]string{"loose"}},
		"an explicit binding with a look-alike": {keeper + `keep<typeof loose>(loose);`, []string{"inexactProperty"},
			[]string{"loose"}},
		"an explicit binding with no value": {`declare function made<Made extends Facts>(): Made;
made<typeof loose>();`, []string{"unmarkedTypeArgument"}, []string{"typeof loose"}},
		"a binding inferred from a part": {`declare function boxed<Boxed extends Facts>(
	box: { readonly value: Boxed },
): Boxed;
boxed({ value: loose });`, []string{"unmarkedTypeArgument"}, []string{"boxed"}},
	}
}

// TestSingleSpreadTrustsAnExactPropertyOnlyWithInvariantMutableOnEverywhere: invariant-mutable refuses a writable view
// of a marked property, through which any value could be written after the contract checked it, so with it off for
// another linted file a spread of a read through the type is reported, naming it, as each other guard's off is.
func TestSingleSpreadTrustsAnExactPropertyOnlyWithInvariantMutableOnEverywhere(test *testing.T) {
	test.Parallel()
	const source = `import type { ExactType } from './Markers.ts';
declare const base: { z: number };
interface Facts {
	readonly shape: ExactType<{ readonly name: string }>;
}
declare const facts: Facts;
export const merged = { ...base, ...facts.shape };
`
	guards := rule_testing.Guards{}
	for name := range heldGuardsOn {
		guards[name] = rule_testing.GuardOnEverywhere
	}
	guards[InvariantMutable.Name] = rule_testing.GuardOnHereOffElsewhere
	result := runGuarded(test, map[string]string{"Case.ts": source, "Markers.ts": exactMarkerHome}, guards)
	rule_testing.ExpectFindings(test, result, "laterSpread")
	expectSpans(test, source, result, "...facts.shape")
	want := strings.Replace(withdrawnSentence(InvariantMutable.Name), "exact consts", "`ExactType` contracts", 1)
	if len(result.Diagnostics) == 1 && !strings.HasSuffix(result.Diagnostics[0].Message.Description, want) {
		test.Errorf("the finding doesn't say invariant-mutable withdrew the trust:\n got %q\nwant suffix %q",
			result.Diagnostics[0].Message.Description, want)
	}
}

// TestExactPropertyReportsTheWideningHole: the program that shows the marker would open a hole without the
// acquisition checks. tsc accepts loose as the interface though its shape holds an `age` that is no check, a variable
// gets no excess-property check, and the merged checks then hold a string where a function belongs (`check is not a
// function` on Node). The widening is the one finding.
func TestExactPropertyReportsTheWideningHole(test *testing.T) {
	test.Parallel()
	const source = `import type { ExactType } from './Markers.ts';
type CheckType = (value: unknown) => boolean;
interface ObjectSchemaFactsInterface {
	readonly shape: ExactType<{ readonly name: CheckType }>;
}
const isString: CheckType = function (value) {
	return typeof value === 'string';
};
const defaults = { name: isString, age: (value: unknown) => typeof value === 'number' };
const loose = { shape: { name: isString, age: 'not a check' } };
const facts: ObjectSchemaFactsInterface = loose;
export const merged = { ...defaults, ...facts.shape };
`
	result := runGuarded(test, map[string]string{"Case.ts": source, "Markers.ts": exactMarkerHome}, heldGuardsOn)
	rule_testing.ExpectFindings(test, result, "inexactProperty")
	expectSpans(test, source, result, "loose")
}

// A field whose name is computed is none the rule can follow every write of, so its value isn't seen as exact.
func TestExactPropertyDoesNotFollowAFieldWithAComputedName(test *testing.T) {
	test.Parallel()
	runPropertyRows(test, map[string]exactRow{
		"read by its name": {`const key = 'shape';
class Holder {
	readonly [key]: NameShape = { name: isString };
	read(): object { return spread(this.shape); }
}
new Holder();`, []string{"inexactArgument"}, []string{"this.shape"}},
	})
}
