package adamic

import (
	"testing"
)

// markedRecordPrelude declares the marker, a marked record function spreading a value it reads, exact and inexact
// values to pass, and the questions a key-by-key build reads.
const markedRecordPrelude = `import type { ExactType } from './Markers.ts';
declare const base: { z: number };
type ShapesOf<Status extends string> = Readonly<Record<Status, ExactType<{ a: number }>>>;
export function byKeyOf(byKey: Readonly<Record<string, ExactType<{ a: number }>>>, key: string): object {
	return { ...base, ...byKey[key] };
}
export function merged<Shape extends object>(shape: ExactType<Shape>): Shape {
	return { ...base, ...shape };
}
const Exact = { a: 1 };
const Wide = { a: 1, b: 2 };
declare const loose: { a: number };
declare const questions: { readonly id: string }[];
declare function use(value: unknown): void;
`

// strictPrelude declares a function whose parameter is declared exact, `undefined` admitted, as an element read reads.
const strictPrelude = "function strict(shape: ExactType<{ a: number }> | undefined): object {\n" +
	"\treturn { ...base, ...shape };\n}\n"

// TestExactMarkedRecordAcceptsItsAcquisitions (#3b0v08n, form 3, 2a): a readonly Record whose value type is the
// marker, on a parameter written inline, through the function's own type parameter's constraint, or through one alias,
// holds each value read from it exact, so the body's spread of an element read passes. Each call's argument is an
// acquisition: a fresh literal of exact values, another marked record, a record built key by key from exact values,
// or a const bound to such a literal that only member reads touch. An annotated const whose annotation adds nothing
// keeps the read's exactness.
func TestExactMarkedRecordAcceptsItsAcquisitions(test *testing.T) {
	test.Parallel()
	runExactRowsAfter(test, markedRecordPrelude, exactMarkerFiles, map[string]exactRow{
		"a fresh literal of exact values": {source: `byKeyOf({ k: Exact, j: { a: 2 }, 3: Exact }, 'k');`},
		"an empty literal":                {source: `byKeyOf({}, 'k');`},
		"undefined to an optional record": {source: `
function maybe(byKey?: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	return { ...base, ...byKey?.['k'] };
}
maybe(undefined);
maybe();`},
		"a record read in a closure by element reads only": {source: `
function strict(shape: ExactType<{ a: number }> | undefined): object { return { ...base, ...shape }; }
function closed(records: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	const read = (key: string): object => strict(records[key]);
	return read('x');
}`},
		"a record passed on to another marked record and read": {source: `
function strict(shape: ExactType<{ a: number }> | undefined): object { return { ...base, ...shape }; }
function both(records: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	byKeyOf(records, 'k');
	return strict(records['k']);
}`},
		"another marked record": {source: `
function forward(byKey: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	return byKeyOf(byKey, 'k');
}`},
		"a record built key by key from exact values": {source: `const fields: Record<string, { a: number }> = {};
for (const question of questions) fields[question.id] = { a: 1 };
byKeyOf(fields, 'k');`},
		"a literal binding only read after": {source: `const lit = { k: Exact };
byKeyOf(lit, 'k');
const read = lit.k;`},
		"an element read passed where the marker wants it": {source: `
function maybe(shape: ExactType<{ a: number }> | undefined): object { return { ...base, ...shape }; }
function pass(byKey: Readonly<Record<string, ExactType<{ a: number }>>>): object { return maybe(byKey['k']); }`},
		"a number key": {source: `
function byIndex(byKey: Readonly<Record<number, ExactType<{ a: number }>>>, index: number): object {
	return { ...base, ...byKey[index] };
}
byIndex({ 0: Exact }, 0);`},
		"a literal union key": {source: `
function byName(byKey: Readonly<Record<'x' | 'y', ExactType<{ a: number }>>>): object {
	return { ...base, ...byKey['x'] };
}
byName({ x: Exact, y: { a: 2 } });`},
		"a type parameter key": {source: `
function byStatus<Status extends string>(
	byKey: Readonly<Record<Status, ExactType<{ a: number }>>>,
	key: Status,
): object {
	return { ...base, ...byKey[key] };
}
byStatus({ s: Exact }, 's');`},
		"through a type parameter's constraint": {source: `
function viaConstraint<ByKey extends Readonly<Record<string, ExactType<{ a: number }>>>>(
	byKey: ByKey,
	key: string,
): object {
	return { ...base, ...byKey[key] };
}
viaConstraint({ k: Exact }, 'k');`},
		"through a non-generic alias": {source: `type Shapes = Readonly<Record<string, ExactType<{ a: number }>>>;
function viaAlias(byKey: Shapes, key: string): object { return { ...base, ...byKey[key] }; }
viaAlias({ k: Exact }, 'k');`},
		"through a generic alias in a constraint, its key filled": {source: `
function viaGeneric<Status extends string, ByStatus extends ShapesOf<Status>>(
	byStatus: ByStatus,
	status: Status,
): object {
	return { ...base, ...byStatus[status] };
}
viaGeneric({ s: Exact }, 's');`},
		"an annotated const of the indexed-access type": {source: `
function own<Status extends string, ByStatus extends ShapesOf<Status>, Each extends Status>(
	byStatus: ByStatus,
	status: Each,
): object {
	const ownFields: ByStatus[Each] = byStatus[status];
	return merged(ownFields);
}`},
		"a generic alias, its symbol-capable key filled with string": {source: `
type Keyed<Key extends PropertyKey> = Readonly<Record<Key, ExactType<{ a: number }>>>;
function viaKeyed(byKey: Keyed<string>, key: string): object { return { ...base, ...byKey[key] }; }
viaKeyed({ k: Exact }, 'k');`},
		"an annotated const identical to the read's type": {source: `
function same(byKey: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	const value: { a: number } | undefined = byKey['k'];
	return { ...base, ...value };
}`},
		"a record passed on through a chain of readers and read": {source: strictPrelude + `
function middle(records: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	return byKeyOf(records, 'k');
}
function chained(records: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	middle(records);
	return strict(records['x']);
}`},
		"a record compared and tested before the read": {source: strictPrelude + `
function inspected(records: Readonly<Record<string, ExactType<{ a: number }>>> | undefined): object {
	if (records === undefined || !records) {
		return {};
	}
	return strict(records['x']);
}`},
		"a record passed back to its own function": {source: strictPrelude + `
function recurse(records: Readonly<Record<string, ExactType<{ a: number }>>>, depth: number): object {
	if (depth > 0) {
		return recurse(records, depth - 1);
	}
	return strict(records['x']);
}`},
	})
}

// TestExactMarkedRecordPassesOnlyToSealedCallees: a record passed on is the caller's object, so a callee writing it
// reaches the caller's later reads even where the callee's own reads are refused. A pass keeps the trust only to a
// function declaration called by its name whose parameter writes nothing, through every pass on of its own. Any other
// pass refuses it: the read is reported, and so is the pass, an argument no longer held.
func TestExactMarkedRecordPassesOnlyToSealedCallees(test *testing.T) {
	test.Parallel()
	argument := []string{"inexactRecordArgument", "inexactArgument"}
	read := []string{"records", "records['x']"}
	runExactRowsAfter(test, markedRecordPrelude, exactMarkerFiles, map[string]exactRow{
		"a pass to a marked function that writes the record": {strictPrelude + `
function writes(records: Readonly<Record<string, ExactType<{ a: number }>>>): void {
	Object.assign(records, { x: loose });
}
function passes(records: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	writes(records);
	return strict(records['x']);
}`, argument, read},
		"a pass through a chain whose last callee writes": {strictPrelude + `
function writes(records: Readonly<Record<string, ExactType<{ a: number }>>>): void {
	Object.assign(records, { x: loose });
}
function middle(records: Readonly<Record<string, ExactType<{ a: number }>>>): void {
	writes(records);
}
function passes(records: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	middle(records);
	return strict(records['x']);
}`, []string{"inexactRecordArgument", "inexactRecordArgument", "inexactArgument"},
			[]string{"records", "records", "records['x']"}},
		"a pass to a marked method, which an override can replace": {strictPrelude + `
class Reader {
	read(records: Readonly<Record<string, ExactType<{ a: number }>>>): object {
		return strict(records['k']);
	}
}
declare const reader: Reader;
function passes(records: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	reader.read(records);
	return strict(records['x']);
}`, argument, read},
		"a pass to a marked function declared without a body": {strictPrelude + `
declare function bodiless(records: Readonly<Record<string, ExactType<{ a: number }>>>): void;
function passes(records: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	bodiless(records);
	return strict(records['x']);
}`, argument, read},
		"a pass to an unmarked function that only reads": {strictPrelude + `
function unmarked(records: Readonly<Record<string, { a: number }>>): object {
	return records['k'] ?? {};
}
function passes(records: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	unmarked(records);
	return strict(records['x']);
}`, []string{"inexactArgument"}, []string{"records['x']"}},
		"a pass to a function through a binding typed like it": {strictPrelude + `
const other: typeof byKeyOf = byKeyOf;
function passes(records: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	other(records, 'k');
	return strict(records['x']);
}`, argument, read},
	})
}

// TestExactMarkedRecordReportsWhatItCantHold: an argument that is no acquisition is reported at the argument
// (inexactRecordArgument), Adamic's pin among them: a literal binding written after the acquisition. A marker the
// form doesn't admit declares nothing, and its record's reads are no exact values: a symbol-capable key, a writable
// Record, a second alias, a module's own Readonly, and V naming a type parameter. A readonly property's record is
// 2b's (single_spread_exact_marked_record_property_test.go).
// The record as a whole is no exact value, and neither is a read of an unmarked record or of one its function writes.
func TestExactMarkedRecordReportsWhatItCantHold(test *testing.T) {
	test.Parallel()
	record := []string{"inexactRecordArgument"}
	runExactRowsAfter(test, markedRecordPrelude, exactMarkerFiles, map[string]exactRow{
		"a value merely typed as the record": {`declare const typed: Readonly<Record<string, { a: number }>>;
byKeyOf(typed, 'k');`, record, []string{"typed"}},
		"a literal with an inexact value": {`byKeyOf({ k: loose }, 'k');`, record, []string{"{ k: loose }"}},
		"a literal whose value names a key the value type leaves out": {`byKeyOf({ k: Wide }, 'k');`, record,
			[]string{"{ k: Wide }"}},
		"a literal with a spread": {`byKeyOf({ ...{ k: Exact } }, 'k');`, record, []string{"{ ...{ k: Exact } }"}},
		"a shorthand member": {`const k = Exact;
byKeyOf({ k }, 'k');`, record, []string{"{ k }"}},
		"a record built from inexact values": {`const fields: Record<string, { a: number }> = {};
for (const question of questions) fields[question.id] = loose;
byKeyOf(fields, 'k');`, record, []string{"fields"}},
		"a record built and written after the acquisition": {`const fields: Record<string, { a: number }> = {};
fields['k'] = { a: 1 };
byKeyOf(fields, 'k');
fields['k'] = loose;`, record, []string{"fields"}},
		"the pin: a literal binding written after the acquisition": {`const lit = { k: Exact };
byKeyOf(lit, 'k');
lit.k = loose;`, record, []string{"lit"}},
		"a literal binding written before the acquisition": {`const lit = { k: Exact };
lit.k = loose;
byKeyOf(lit, 'k');`, record, []string{"lit"}},
		"a literal binding passed after the acquisition": {`const lit = { k: Exact };
byKeyOf(lit, 'k');
use(lit);`, record, []string{"lit"}},
		"a literal binding captured after the acquisition, if only to read": {`const lit = { k: Exact };
byKeyOf(lit, 'k');
const later = (): unknown => lit.k;`, record, []string{"lit"}},
		"an annotated literal binding": {`const lit: Record<string, { a: number }> = { k: Exact };
byKeyOf(lit, 'k');`, record, []string{"lit"}},
		"a symbol-capable key": {`
function symbolKeyed(byKey: Readonly<Record<PropertyKey, ExactType<{ a: number }>>>): void {}`,
			[]string{"exactRecordKey"}, []string{"ExactType<{ a: number }>"}},
		"a writable Record": {`function writable(byKey: Record<string, ExactType<{ a: number }>>): void {}`,
			[]string{"misplacedExactMarker"}, []string{"ExactType<{ a: number }>"}},
		"a second alias": {`type Inner = Readonly<Record<string, ExactType<{ a: number }>>>;
type Outer = Inner;
function twice(byKey: Outer, key: string): object { return { ...base, ...byKey[key] }; }`,
			[]string{"laterSpread"}, []string{"...byKey[key]"}},
		"a generic alias with another body": {`
type Mapped<Key extends string> = { readonly [P in Key]: ExactType<{ a: number }> };`,
			[]string{"misplacedExactMarker"}, []string{"ExactType<{ a: number }>"}},
		"a namespace's own Readonly": {`namespace Own {
	type Readonly<T> = T;
	export function own(byKey: Readonly<Record<string, ExactType<{ a: number }>>>, key: string): object {
		return { ...base, ...byKey[key] };
	}
}`, []string{"misplacedExactMarker", "laterSpread"}, []string{"ExactType<{ a: number }>", "...byKey[key]"}},
		"V naming a type parameter": {`function generic<V>(byKey: Readonly<Record<string, ExactType<V>>>): void {}`,
			[]string{"genericExactMarker"}, []string{"ExactType<V>"}},
		"the record as a whole": {`
function whole(byKey: Readonly<Record<string, ExactType<{ a: number }>>>): object { return { ...base, ...byKey }; }`,
			[]string{"laterSpread"}, []string{"...byKey"}},
		"a read of an unmarked record": {`
function plain(byKey: Readonly<Record<string, { a: number }>>, key: string): object {
	return { ...base, ...byKey[key] };
}`, []string{"laterSpread"}, []string{"...byKey[key]"}},
		"the callee's probe: Object.assign into the record before the read": {strictPrelude + `
function take(records: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	Object.assign(records, { x: loose });
	return strict(records['x']);
}`, []string{"inexactArgument"}, []string{"records['x']"}},
		"a record passed to an unmarked function before the read": {strictPrelude + `
function handed(records: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	use(records);
	return strict(records['x']);
}`, []string{"inexactArgument"}, []string{"records['x']"}},
		"a record aliased before the read": {strictPrelude + `
function aliased(records: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	const other = records;
	return strict(records['x']);
}`, []string{"inexactArgument"}, []string{"records['x']"}},
		"a record written by a closure called before the read": {strictPrelude + `
function closedOver(records: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	const write = (): void => { Object.assign(records, { x: loose }); };
	write();
	return strict(records['x']);
}`, []string{"inexactArgument"}, []string{"records['x']"}},
		"a read of a record its function writes": {`
function rewritten(byKey: Readonly<Record<string, ExactType<{ a: number }>>>, key: string): object {
	byKey = {};
	return { ...base, ...byKey[key] };
}`, []string{"laterSpread"}, []string{"...byKey[key]"}},
		"a read of a record its function writes through a cast": {`
function recast(byKey: Readonly<Record<string, ExactType<{ a: number }>>>, key: string): object {
	(byKey as unknown) = { [key]: loose };
	return { ...base, ...byKey[key] };
}`, []string{"laterSpread"}, []string{"...byKey[key]"}},
		"a read of a record whose member its function writes through a cast": {strictPrelude + `
function recastMember(records: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	(records['x'] as unknown) = loose;
	return strict(records['x']);
}`, []string{"inexactArgument"}, []string{"records['x']"}},
		"a wider annotation on a read": {`
function wider(byKey: Readonly<Record<string, ExactType<{ a: number }>>>): object {
	const value: {} = byKey['k'];
	return { ...base, ...value };
}`, []string{"laterSpread"}, []string{"...value"}},
		"an annotated literal stays the exact-const contract's": {`const value: { a: number } = { a: 1 };
merged(value);`, []string{"inexactArgument"}, []string{"value"}},
		"a __proto__ key": {`byKeyOf({ __proto__: Exact }, 'k');`, record, []string{"{ __proto__: Exact }"}},
		"another marked record of a wider value": {`
function forwardWide(byKey: Readonly<Record<string, ExactType<{ a: number; b: number }>>>): object {
	return byKeyOf(byKey, 'k');
}`, record, []string{"byKey"}},
		"a literal binding deleted from after the acquisition": {`const held = { k: Exact };
byKeyOf(held, 'k');
delete held['k' as never];`, record, []string{"held"}},
		"a type parameter key that can be a symbol": {`
function anyKey<Key extends PropertyKey>(byKey: Readonly<Record<Key, ExactType<{ a: number }>>>): void {}`,
			[]string{"exactRecordKey"}, []string{"ExactType<{ a: number }>"}},
		"a readonly wrapper around another type": {`type Pair<Key, Value> = { readonly [key: string]: Value };
function paired(byKey: Readonly<Pair<string, ExactType<{ a: number }>>>, key: string): object {
	return { ...base, ...byKey[key] };
}`, []string{"misplacedExactMarker", "laterSpread"}, []string{"ExactType<{ a: number }>", "...byKey[key]"}},
		"a generic alias whose key mixes its own type parameter": {`
type Mixed<Key extends string> = Readonly<Record<Key | 'x', ExactType<{ a: number }>>>;
function mixed(byKey: Mixed<'y'>, key: 'x' | 'y'): object { return { ...base, ...byKey[key] }; }`,
			[]string{"laterSpread"}, []string{"...byKey[key]"}},
		"a generic alias's key left to its default": {`
type Defaulted<Key extends string = string> = Readonly<Record<Key, ExactType<{ a: number }>>>;
function defaulted(byKey: Defaulted, key: string): object { return { ...base, ...byKey[key] }; }`,
			[]string{"laterSpread"}, []string{"...byKey[key]"}},
		"an alias whose V is its own type parameter": {`
type ShapesOfValue<Value> = Readonly<Record<string, ExactType<Value>>>;
function viaValue(byKey: ShapesOfValue<{ a: number }>, key: string): object { return { ...base, ...byKey[key] }; }`,
			[]string{"genericExactMarker", "laterSpread"}, []string{"ExactType<Value>", "...byKey[key]"}},
		"a class's type parameter's constraint": {`
class Holder<ByKey extends Readonly<Record<string, ExactType<{ a: number }>>>> {
	read(byKey: ByKey, key: string): object { return { ...base, ...byKey[key] }; }
}`, []string{"misplacedExactMarker", "laterSpread"}, []string{"ExactType<{ a: number }>", "...byKey[key]"}},
		"a view dropping the marker": {`
type PlainType = (byKey: Readonly<Record<string, { a: number }>>, key: string) => object;
const view: PlainType = byKeyOf;`, []string{"takenAsValue"}, []string{"byKeyOf"}},
		"lib's call": {`declare const typed: Readonly<Record<string, { a: number }>>;
byKeyOf.call(undefined, typed, 'k');`, []string{"takenAsValue"}, []string{"byKeyOf"}},
	})
}
