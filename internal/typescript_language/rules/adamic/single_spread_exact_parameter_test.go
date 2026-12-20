package adamic

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// heldGuardsOn is the configuration that trusts a value an `@exact` contract holds: every exactHeldGuards rule on
// for every file the program lints.
var heldGuardsOn = rule_testing.Guards{
	NoOptionalWidening.Name: rule_testing.GuardOnEverywhere,
	NoHiddenKeyWrite.Name:   rule_testing.GuardOnEverywhere,
	NominalClass.Name:       rule_testing.GuardOnEverywhere,
	InvariantMutable.Name:   rule_testing.GuardOnEverywhere,
	SingleSpread.Name:       rule_testing.GuardOnEverywhere,
}

// TestSingleSpreadNameIsOneName: the name exactHeldGuards and the messages use is the rule's own.
func TestSingleSpreadNameIsOneName(test *testing.T) {
	test.Parallel()
	if singleSpreadName != SingleSpread.Name {
		test.Errorf("singleSpreadName is %q and SingleSpread.Name %q", singleSpreadName, SingleSpread.Name)
	}
}

// exactPrelude declares the values the rows pass, and two tagged functions that spread their parameter after base:
// merged, generic, and strict, whose parameter's type names only `a`.
const exactPrelude = `declare const base: { z: number };
declare const wide: { a: number };
declare const flag: boolean;
/** @exact shape */
export function merged<Shape extends object>(shape: Shape): object {
	return { ...base, ...shape };
}
/** @exact shape */
export function strict(shape: { a: number }): object {
	return { ...base, ...shape };
}
`

// holder is a class whose constructor tags its parameter property.
const holder = `class Holder {
	/** @exact shape */
	constructor(readonly shape: { a: number }) {}
}
`

// unionSlot is a tagged function whose parameter is a union, and two consts no subtype reduction merges.
const unionSlot = `/** @exact value */
function either(value: { a: number } | { b: string }): object { return { ...base, ...value }; }
const OnlyA = { a: 1 };
const BAndC = { b: 'x', c: 1 };
`

// taggedSlot is an interface whose property-style merge tags its parameter, a slot that keeps the contract.
const taggedSlot = `interface Merger {
	/** @exact shape */
	merge: (shape: { a: number }) => object;
}
`

// exactRow is a fixture's source after exactPrelude, and the findings it makes: their ids and the text each covers.
type exactRow struct {
	source string
	ids    []string
	spans  []string
}

// runExactRows runs each row as Case.ts after exactPrelude, with every guard of the held trust on.
func runExactRows(test *testing.T, rows map[string]exactRow) {
	test.Helper()
	runExactRowsAfter(test, exactPrelude, nil, rows)
}

// runExactRowsAfter runs each row as Case.ts after prelude, beside files, with every guard of the held trust on.
func runExactRowsAfter(test *testing.T, prelude string, files map[string]string, rows map[string]exactRow) {
	test.Helper()
	runExactRowsUnder(test, prelude, files, heldGuardsOn, rows)
}

// runExactRowsUnder is runExactRowsAfter with the guards each program is linted under.
func runExactRowsUnder(test *testing.T, prelude string, files map[string]string, guards rule_testing.Guards,
	rows map[string]exactRow) {
	test.Helper()
	for name, row := range rows {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := prelude + row.source
			program := map[string]string{"Case.ts": source}
			for file, contents := range files {
				program[file] = contents
			}
			result := runGuarded(test, program, guards)
			if len(row.ids) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, row.ids...)
			expectSpans(test, source, result, row.spans...)
		})
	}
}

// TestExactParameterAcceptsEveryExactArgument: each argument form the contract admits passes, and the spread of the
// parameter in the body passes with it.
func TestExactParameterAcceptsEveryExactArgument(test *testing.T) {
	test.Parallel()
	runExactRows(test, exactArgumentAcceptedRows())
}

// exactArgumentAcceptedRows are the argument forms the contract admits, each of which passes.
func exactArgumentAcceptedRows() map[string]exactRow {
	return map[string]exactRow{
		"a fresh literal":                    {source: `merged({ a: 1 });`},
		"a literal spreading an exact const": {source: `const First = { a: 1 }; merged({ ...First, b: 2 });`},
		"an exact const":                     {source: `const First = { a: 1 }; merged(First);`},
		"a readonly member path": {source: `const Nested = { inner: { a: 1 } } as const;
merged(Nested.inner);`},
		"another exact parameter": {source: `/** @exact outer */
function relay(outer: { a: number }): object { return merged(outer); }`},
		"a readonly field assigned an exact parameter": {source: `class Holder {
	readonly shape: { a: number };
	/** @exact shape */
	constructor(shape: { a: number }) { this.shape = shape; }
}
declare const holder: Holder;
merged(holder.shape);`},
		"a parameter property": {source: `class Holder {
	/** @exact shape */
	constructor(readonly shape: { a: number }) {}
}
declare const holder: Holder;
merged(holder.shape);`},
		"a readonly field with a literal initializer": {source: `class Holder { readonly shape = { a: 1 }; }
declare const holder: Holder;
merged(holder.shape);`},
		"a const holding an exact parameter": {source: `/** @exact outer */
function relay(outer: { a: number }): object { const alias = outer; return merged(alias); }`},
		"a conditional of exact values": {source: `const First = { a: 1 }; merged(flag ? First : { b: 2 });`},
		"exactly the parameter's keys":  {source: `const Only = { a: 1 }; strict(Only);`},
		"a union each member of which fits the slot": {source: unionSlot +
			`const OnlyB = { b: 'x' }; either(flag ? OnlyA : OnlyB);`},
		"a type parameter passed to a slot of itself": {source: `/** @exact value */
function forward<Value extends { a: number }>(value: Value): object { return merged(value); }`},
		"a default that is exact": {source: `/** @exact shape */
function defaulted(shape: { a: number } = { a: 1 }): object { return { ...base, ...shape }; }`},
	}
}

// TestExactParameterReportsAnArgumentItCantSeeIsExact: every other value, and an exact one whose type names a key
// the parameter's doesn't.
func TestExactParameterReportsAnArgumentItCantSeeIsExact(test *testing.T) {
	test.Parallel()
	runExactRows(test, exactArgumentReportedRows())
}

// exactArgumentReportedRows are the arguments the contract can't see are exact, each reported.
func exactArgumentReportedRows() map[string]exactRow {
	return map[string]exactRow{
		"a declared value": {`merged(wide);`, []string{"inexactArgument"}, []string{"wide"}},
		"an annotated const": {`const Annotated: { a: number } = { a: 1 }; merged(Annotated);`,
			[]string{"inexactArgument"}, []string{"Annotated"}},
		"a call's result": {`declare function make(): { a: number }; merged(make());`,
			[]string{"inexactArgument"}, []string{"make()"}},
		"an untagged parameter": {`function relay(outer: { a: number }): object { return merged(outer); }`,
			[]string{"inexactArgument"}, []string{"outer"}},
		"an exact parameter written in its body": {`/** @exact outer */
function relay(outer: { a: number }): object { outer = wide; return merged(outer); }`,
			[]string{"inexactArgument"}, []string{"outer"}},
		"a writable field": {`class Holder { shape = { a: 1 }; }
declare const holder: Holder;
merged(holder.shape);`, []string{"inexactArgument"}, []string{"holder.shape"}},
		"a readonly field assigned an untagged parameter": {`class Holder {
	readonly shape: { a: number };
	constructor(shape: { a: number }) { this.shape = shape; }
}
declare const holder: Holder;
merged(holder.shape);`, []string{"inexactArgument"}, []string{"holder.shape"}},
		"a literal spreading a declared value": {`merged({ ...wide });`, []string{"inexactArgument"},
			[]string{"{ ...wide }"}},
		"a conditional with one inexact branch": {`merged(flag ? { a: 1 } : wide);`, []string{"inexactArgument"},
			[]string{"flag ? { a: 1 } : wide"}},
		"an exact const naming a key the parameter doesn't": {`const Both = { a: 1, b: 'x' }; strict(Both);`,
			[]string{"hiddenKeyArgument"}, []string{"Both"}},
		"a literal spreading one": {`const Both = { a: 1, b: 'x' }; strict({ ...Both });`,
			[]string{"hiddenKeyArgument"}, []string{"{ ...Both }"}},
		"a spread argument": {`declare const parts: [{ a: number }]; merged(...parts);`,
			[]string{"spreadArgument"}, []string{"...parts"}},
		"a default that isn't exact": {`/** @exact shape */
function defaulted(shape: { a: number } = wide): object { return { ...base, ...shape }; }`,
			[]string{"inexactArgument"}, []string{"wide"}},
		"a subclass constructed with its base's constructor": {holder + `class Child extends Holder {}
new Child(wide);`, []string{"inexactArgument"}, []string{"wide"}},
		"a subclass's super call": {holder + `class Child extends Holder {
	constructor() { super(wide); }
}`, []string{"inexactArgument"}, []string{"wide"}},
		// An untagged override is fine only because its call into the tagged base is checked like any other.
		"an untagged override's super call": {`class Tagged {
	/** @exact shape */
	merge(shape: { a: number }): object { return { ...base, ...shape }; }
}
class Loose extends Tagged {
	override merge(shape: { a: number }): object { return super.merge(shape); }
}`, []string{"inexactArgument"}, []string{"shape"}},
		"a callee of a union type": {`declare function loose(shape: { a: number }): object;
declare const either: typeof strict | typeof loose;
either(wide);`, []string{"inexactArgument"}, []string{"wide"}},
		// Every member of the argument's union fits, never only one: the value may be either.
		"a union whose second member names a key the parameter doesn't": {
			`const shaped = flag ? { a: 1 } : { a: 1, b: 'x' }; strict(shaped);`,
			[]string{"hiddenKeyArgument"}, []string{"shaped"}},
		"a union whose first member names a key the parameter doesn't": {
			`const shaped = flag ? { a: 1, b: 'x' } : { a: 1 }; strict(shaped);`,
			[]string{"hiddenKeyArgument"}, []string{"shaped"}},
		// tsc normalizes a union of literals, so `{ a: 1 }` above reads `{ a: number; b?: undefined }` and fits no
		// better than its sibling. Between consts it reduces by subtype instead: `flag ? Fits : Wider` is typed as
		// Fits alone, which hides Wider's `b`, so such a conditional is no exact value at all.
		"a conditional whose type hides a branch's key": {
			`const Fits = { a: 1 }; const Wider = { a: 1, b: 'x' }; const shaped = flag ? Fits : Wider; strict(shaped);`,
			[]string{"inexactArgument"}, []string{"shaped"}},
		"a conditional whose type hides its first branch's key": {
			`const Fits = { a: 1 }; const Wider = { a: 1, b: 'x' }; const shaped = flag ? Wider : Fits; strict(shaped);`,
			[]string{"inexactArgument"}, []string{"shaped"}},
		// Members no subtype reduces away, into a union slot: one fits, the other names `c`, which neither of the
		// slot's members declares.
		"a union whose second member fits no member of the slot": {unionSlot +
			`const shaped = flag ? OnlyA : BAndC; either(shaped);`, []string{"hiddenKeyArgument"}, []string{"shaped"}},
		"a union whose first member fits no member of the slot": {unionSlot +
			`const shaped = flag ? BAndC : OnlyA; either(shaped);`, []string{"hiddenKeyArgument"}, []string{"shaped"}},
		"a type parameter passed to its constraint": {`/** @exact value */
function forward<Value extends { a: number }>(value: Value): object { return strict(value); }`,
			[]string{"hiddenKeyArgument"}, []string{"value"}},
	}
}

// TestExactParameterReportsEveryUncheckedWayToTheBody: the function taken as a value, a declaration in its chain
// without the tag, an instance seen as a type whose method isn't tagged, a decorator, an overriding field, and a tag
// naming nothing.
func TestExactParameterReportsEveryUncheckedWayToTheBody(test *testing.T) {
	test.Parallel()
	runExactRows(test, exactUncheckedWayRows())
}

// exactUncheckedWayRows are the ways to the body no call checks, each reported.
func exactUncheckedWayRows() map[string]exactRow {
	const tagged = `class Tagged {
	/** @exact shape */
	merge(shape: { a: number }): object { return { ...base, ...shape }; }
}
declare const schema: Tagged;
`
	return map[string]exactRow{
		"assigned":       {`const run = merged;`, []string{"takenAsValue"}, []string{"merged"}},
		"in an array":    {`const all = [merged];`, []string{"takenAsValue"}, []string{"merged"}},
		"called by call": {`merged.call(undefined, wide);`, []string{"takenAsValue"}, []string{"merged"}},
		"bound":          {`const run = strict.bind(undefined);`, []string{"takenAsValue"}, []string{"strict"}},
		"a method read": {tagged + `const run = schema.merge;`, []string{"takenAsValue"},
			[]string{"schema.merge"}},
		"a method destructured": {tagged + `const { merge } = schema;`, []string{"takenAsValue"}, []string{"merge"}},
		"a shorthand":           {`const holder = { merged };`, []string{"takenAsValue"}, []string{"merged"}},
		"a class assigned": {holder + `const Make: new (shape: { a: number }) => Holder = Holder;`,
			[]string{"takenAsValue"}, []string{"Holder"}},
		"a method read by a literal key": {tagged + `const run = schema['merge'];`, []string{"takenAsValue"},
			[]string{"schema['merge']"}},
		// Road 1: a type the class or interface is seen as, whose member lacks the tag, reported at the clause.
		"an implemented interface without the tag": {`interface Merger { merge(shape: { a: number }): object; }
class Tagged implements Merger {
	/** @exact shape */
	merge(shape: { a: number }): object { return { ...base, ...shape }; }
}`, []string{"untaggedHeritage"}, []string{"Merger"}},
		"a property-style interface without the tag": {`interface Merger { merge: (shape: { a: number }) => object; }
class Tagged implements Merger {
	/** @exact shape */
	merge(shape: { a: number }): object { return { ...base, ...shape }; }
}`, []string{"untaggedHeritage"}, []string{"Merger"}},
		"an implemented type without the tag": {`type Merger = { merge(shape: { a: number }): object };
class Tagged implements Merger {
	/** @exact shape */
	merge(shape: { a: number }): object { return { ...base, ...shape }; }
}`, []string{"untaggedHeritage"}, []string{"Merger"}},
		"an extended interface without the tag": {`interface Loose { merge(shape: { a: number }): object; }
interface Merger extends Loose {
	/** @exact shape */
	merge(shape: { a: number }): object;
}`, []string{"untaggedHeritage"}, []string{"Loose"}},
		// Road 4: an override adding the tag where the base class's member lacks it.
		"a base method without the tag": {`class Base { merge(shape: { a: number }): object { return shape; } }
class Tagged extends Base {
	/** @exact shape */
	override merge(shape: { a: number }): object { return { ...base, ...shape }; }
}`, []string{"untaggedBase"}, []string{"merge"}},
		// Road 2: a name in a slot that keeps no tag, and a function so held seen as a type that sheds it.
		"a method passed as an untagged callback": {tagged +
			`declare function run(callback: (shape: { a: number }) => object): void;
run(schema.merge);`, []string{"takenAsValue"}, []string{"schema.merge"}},
		"a method returned as an untagged function": {tagged +
			`function give(): (shape: { a: number }) => object { return schema.merge; }`,
			[]string{"takenAsValue"}, []string{"schema.merge"}},
		"a function held in a tagged slot, seen as an untagged one": {tagged + taggedSlot +
			`const kept: Merger['merge'] = schema.merge;
const loose: (shape: { a: number }) => object = kept;`, []string{"functionSeenAsUntagged"}, []string{"kept"}},
		// Every signature of the view keeps the tag, never only one: a call may resolve to either.
		"a function seen as overloads whose second sheds the tag": {tagged + taggedSlot + `type Mixed = {
	/** @exact shape */
	(shape: { a: number }): object;
	(shape: { a: number }, label: string): object;
};
const kept: Merger['merge'] = schema.merge;
const mixed: Mixed = kept;`, []string{"untaggedHere", "functionSeenAsUntagged"},
			[]string{"(shape: { a: number }, label: string): object;", "kept"}},
		"a function seen as overloads whose first sheds the tag": {tagged + taggedSlot + `type Mixed = {
	(shape: { a: number }, label: string): object;
	/** @exact shape */
	(shape: { a: number }): object;
};
const kept: Merger['merge'] = schema.merge;
const mixed: Mixed = kept;`, []string{"untaggedHere", "functionSeenAsUntagged"},
			[]string{"(shape: { a: number }, label: string): object;", "kept"}},
		// Road 3: lib's applying functions and Reflect.apply pass arguments no contract checks.
		"applied": {`merged.apply(undefined, [wide]);`, []string{"takenAsValue"}, []string{"merged"}},
		"Reflect.apply": {tagged + `Reflect.apply(schema.merge, schema, [wide]);`, []string{"takenAsValue"},
			[]string{"schema.merge"}},
		"an overload without the tag": {`function over(shape: { a: number }): object;
/** @exact shape */
function over(shape: { a: number }): object { return { ...base, ...shape }; }`,
			[]string{"untaggedHere"}, []string{"over"}},
		"an instance seen as an untagged type": {tagged + `interface Loose { merge(shape: { a: number }): object; }
const loose: Loose = schema;`, []string{"seenAsUntagged"}, []string{"schema"}},
		"an instance inferred against an untagged constraint": {tagged + `interface Loose {
	merge(shape: { a: number }): object;
}
function use<Value extends Loose>(value: Value): Value { return value; }
use(schema);`, []string{"seenAsUntagged"}, []string{"schema"}},
		"a decorated method": {`function logged(value: Function, context: ClassMethodDecoratorContext): void {}
class Tagged {
	/** @exact shape */
	@logged
	merge(shape: { a: number }): object { return { ...base, ...shape }; }
}`, []string{"decoratedExact"}, []string{"merge"}},
		"a field overriding one held exact": {`class Holder {
	/** @exact shape */
	constructor(readonly shape: { a: number }) {}
}
class Loose extends Holder { override readonly shape: { a: number } = wide; }`,
			[]string{"inexactFieldOverride"}, []string{"shape"}},
		"a tag naming no parameter": {`/** @exact nothing */
function named(shape: { a: number }): object { return shape; }`,
			[]string{"unknownExactParameter"}, []string{"@exact nothing "}},
		"a tag naming a rest parameter": {`/** @exact rest */
function named(...rest: object[]): object { return rest; }`,
			[]string{"unknownExactParameter"}, []string{"@exact rest "}},
	}
}

// TestExactParameterAcceptsEveryCheckedWayToTheBody: the controls for the paths. Calls, constructions, a tag on every
// declaration of the chain, statics and `instanceof`, and an instance seen as its own type or a tagged one.
func TestExactParameterAcceptsEveryCheckedWayToTheBody(test *testing.T) {
	test.Parallel()
	runExactRows(test, exactCheckedWayRows())
}

// exactCheckedWayRows are the checked ways to the body, each of which passes.
func exactCheckedWayRows() map[string]exactRow {
	const tagged = `class Tagged {
	/** @exact shape */
	merge(shape: { a: number }): object { return { ...base, ...shape }; }
}
declare const schema: Tagged;
`
	return map[string]exactRow{
		"a method called":          {source: tagged + `schema.merge({ a: 1 }); schema?.merge({ a: 2 });`},
		"a name read for a member": {source: `const length = merged.length;`},
		"typeof":                   {source: `const kind = typeof merged;`},
		"exported by name":         {source: `export { merged as renamed };`},
		"a tagged interface": {source: `interface Merger {
	/** @exact shape */
	merge(shape: { a: number }): object;
}
class Tagged implements Merger {
	/** @exact shape */
	merge(shape: { a: number }): object { return { ...base, ...shape }; }
}
declare const merger: Merger;
merger.merge({ a: 1 });`},
		"a tagged property-style interface": {source: `interface Merger {
	/** @exact shape */
	merge: (shape: { a: number }) => object;
}
class Tagged implements Merger {
	/** @exact shape */
	merge(shape: { a: number }): object { return { ...base, ...shape }; }
}
declare const merger: Merger;
merger.merge({ a: 1 });`},
		"a tagged override": {source: tagged + `class Again extends Tagged {
	/** @exact shape */
	override merge(shape: { a: number }): object { return super.merge(shape); }
}`},
		// Road 4: an untagged override of a tagged member keeps its spread out of the trust, so it is fine.
		"an override without the tag": {source: tagged + `class Loose extends Tagged {
	override merge(shape: { a: number }): object { return shape; }
}`},
		"an implementation without the tag": {source: taggedSlot + `class Loose implements Merger {
	merge = (shape: { a: number }): object => shape;
}`},
		// Road 2: a slot whose own declaration tags the parameter keeps the contract, and so does a view of it.
		"a method put in a tagged slot": {source: tagged + taggedSlot +
			`const holder: Merger = { merge: schema.merge };
const kept: Merger['merge'] = schema.merge;
const again: Merger['merge'] = kept;
kept({ a: 1 });`},
		"a function seen as overloads that each keep the tag": {source: tagged + taggedSlot + `type Mixed = {
	/** @exact shape */
	(shape: { a: number }): object;
	/** @exact shape */
	(shape: { a: number }, label: string): object;
};
const kept: Merger['merge'] = schema.merge;
const mixed: Mixed = kept;
mixed({ a: 1 });`},
		"an extended interface with the tag": {source: taggedSlot + `interface Again extends Merger {
	/** @exact shape */
	merge: (shape: { a: number }) => object;
}`},
		"a class constructed, extended and asked instanceof": {source: `class Holder {
	/** @exact shape */
	constructor(readonly shape: { a: number }) {}
	static make(): Holder { return new Holder({ a: 1 }); }
}
class Child extends Holder {}
declare const value: unknown;
const made = new Child({ a: 1 });
const isOne = value instanceof Holder;
const another = Holder.make();`},
		"an instance seen as its own type": {source: tagged + `const same: Tagged = schema;`},
		"an instance seen as a tagged interface": {source: tagged + `interface Merger {
	/** @exact shape */
	merge(shape: { a: number }): object;
}
const merger: Merger = schema;`},
	}
}

// TestExactParameterHoldsMergesShape: Nexus's ObjectSchema.merge, written with its tags, passes as single-spread
// without a directive. The constructor holds `shape` exact, merge takes a schema or a shape, and the merged shape
// is the spread of the two, written both ways Nexus can: in a helper whose parameters are tagged, as
// mergedShapeOf is, and straight into the constructor.
func TestExactParameterHoldsMergesShape(test *testing.T) {
	test.Parallel()
	const source = `type ShapeType = { readonly [key: string]: unknown };
/** @exact shape @exact additional */
export function mergedShapeOf<Shape extends ShapeType, Additional extends ShapeType>(
	shape: Shape,
	additional: Additional,
): Shape & Additional {
	return { ...shape, ...additional };
}
export class ObjectSchema<T extends ShapeType> {
	readonly shape: T;
	/** @exact shape */
	constructor(shape: T) {
		this.shape = shape;
	}
	/** @exact schemaOrShape */
	merge<U extends ShapeType>(schemaOrShape: ObjectSchema<U> | U) {
		const additionalShape = schemaOrShape instanceof ObjectSchema ? schemaOrShape.shape : schemaOrShape;
		return new ObjectSchema({ ...this.shape, ...additionalShape });
	}
	/** @exact additional */
	mergedShape<U extends ShapeType>(additional: U): T & U {
		return mergedShapeOf(this.shape, additional);
	}
}
const Named = new ObjectSchema({ name: 'a' });
const Aged = { age: 1 };
const both = Named.merge({ age: 1 }).merge(Named.shape).merge(Aged);
const shape = Named.mergedShape(Aged);
`
	rule_testing.ExpectClean(test, runGuarded(test, map[string]string{"Case.ts": source}, heldGuardsOn))
}

// TestSingleSpreadStillReportsASpreadOfAnUntaggedParameter: the tag is what the trust reads, never the parameter's
// name or type.
func TestSingleSpreadStillReportsASpreadOfAnUntaggedParameter(test *testing.T) {
	test.Parallel()
	const source = `declare const base: { z: number };
export function merged<Shape extends object>(shape: Shape): object {
	return { ...base, ...shape };
}
`
	result := runGuarded(test, map[string]string{"Case.ts": source}, heldGuardsOn)
	rule_testing.ExpectFindings(test, result, "laterSpread")
	expectSpans(test, source, result, "...shape")
}

// TestSingleSpreadTrustsAnExactParameterOnlyWithEveryGuardOnEverywhere: any of the five off anywhere and the spread
// of the parameter is reported, naming the first guard off; the exact-const trust's two are named by either trust.
func TestSingleSpreadTrustsAnExactParameterOnlyWithEveryGuardOnEverywhere(test *testing.T) {
	test.Parallel()
	const source = `declare const base: { z: number };
/** @exact shape */
export function merged<Shape extends object>(shape: Shape): object {
	return { ...base, ...shape };
}
`
	// Written out rather than read from exactHeldGuards, so a guard dropped from the list fails its row.
	guardsInOrder := []string{
		NoOptionalWidening.Name, NoHiddenKeyWrite.Name, NominalClass.Name, InvariantMutable.Name, SingleSpread.Name,
	}
	for _, guard := range guardsInOrder {
		test.Run(guard, func(test *testing.T) {
			test.Parallel()
			guards := rule_testing.Guards{}
			for name := range heldGuardsOn {
				guards[name] = rule_testing.GuardOnEverywhere
			}
			guards[guard] = rule_testing.GuardOnHereOffElsewhere
			result := runGuarded(test, map[string]string{"Case.ts": source}, guards)
			rule_testing.ExpectFindings(test, result, "laterSpread")
			expectSpans(test, source, result, "...shape")
			want := strings.Replace(withdrawnSentence(guard), "exact consts", "`@exact` contracts", 1)
			if len(result.Diagnostics) == 1 && !strings.HasSuffix(result.Diagnostics[0].Message.Description, want) {
				test.Errorf("the finding doesn't say which guard withdrew the trust:\n got %q\nwant suffix %q",
					result.Diagnostics[0].Message.Description, want)
			}
		})
	}
}

// TestExactParameterReadsACallInAnotherFile: a call in Case.ts of a function Exact.ts tags is held to the contract,
// a class in Case.ts implementing Exact.ts's untagged interface with a tagged method reports the clause, and an
// untagged override of Exact.ts's tagged method is fine.
func TestExactParameterReadsACallInAnotherFile(test *testing.T) {
	test.Parallel()
	const exact = `/** @exact shape */
export function merged<Shape extends object>(shape: Shape): object { return { a: 1, ...shape }; }
export class Tagged {
	/** @exact shape */
	merge(shape: { a: number }): object { return { z: 1, ...shape }; }
}
export interface Merger { merge(shape: { a: number }): object; }
`
	source := "import { merged, Tagged, type Merger } from './Exact.ts';\n" + `declare const wide: { a: number };
merged(wide);
merged({ a: 1 });
class Loose extends Tagged {
	override merge(shape: { a: number }): object { return shape; }
}
class Mine implements Merger {
	/** @exact shape */
	merge(shape: { a: number }): object { return { z: 1, ...shape }; }
}
`
	result := runGuarded(test, map[string]string{"Exact.ts": exact, "Case.ts": source}, heldGuardsOn)
	rule_testing.ExpectFindings(test, result, "inexactArgument", "untaggedHeritage")
	expectSpans(test, source, result, "wide", "Merger")
}
