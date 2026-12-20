package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// recordPropertyPrelude declares the marker, Holder, whose readonly byKey is a marked record, written inline, and
// AliasHolder, written through one alias, a value of each, strict, whose parameter is declared exact with `undefined`
// admitted, as an element read reads, a marked record function that only reads, and values to put in a record.
const recordPropertyPrelude = `import type { ExactType } from './Markers.ts';
declare const base: { z: number };
type Shapes = Readonly<Record<string, ExactType<{ a: number }>>>;
export interface Holder {
	readonly byKey: Readonly<Record<string, ExactType<{ a: number }>>>;
}
export interface AliasHolder {
	readonly byKey: Shapes;
}
declare const holder: Holder;
declare const aliased: AliasHolder;
function strict(shape: ExactType<{ a: number }> | undefined): object {
	return { ...base, ...shape };
}
export function byKeyOf(byKey: Readonly<Record<string, ExactType<{ a: number }>>>, key: string): object {
	return { ...base, ...byKey[key] };
}
const Exact = { a: 1 };
const Wide = { a: 1, b: 2 };
declare const loose: { a: number };
declare const plain: { readonly byKey: Readonly<Record<string, { a: number }>> };
declare const questions: { readonly id: string }[];
declare function use(value: unknown): void;
`

// TestExactRecordPropertyAcceptsItsAcquisitionsAndReads (#3b0v08n, form 3, 2b): a readonly property signature whose
// type is a marked record, inline or through one alias, holds each value read from it exact, so an element read off
// the property passes where the marker wants an exact value. Every value acquiring a type carrying it holds an
// acquisition there: a fresh literal of exact values, another holder's record, a spread of a holder, a record built
// key by key, a literal binding only read after, or a marked parameter's record. A read of the property that only
// reads, a member read or a pass to a sealed marked record parameter, is no use the only-read rule reports.
func TestExactRecordPropertyAcceptsItsAcquisitionsAndReads(test *testing.T) {
	test.Parallel()
	runExactRowsAfter(test, recordPropertyPrelude, exactMarkerFiles, map[string]exactRow{
		"an element read off the property":       {source: `strict(holder.byKey['k']);`},
		"an element read off a property's alias": {source: `strict(aliased.byKey['k']);`},
		"an element read through parentheses":    {source: `strict((holder.byKey)['k']);`},
		"a member read by name off the property": {source: `const value = holder.byKey.k;`},
		"the property compared, tested and typed": {source: `if (holder.byKey) {
	use(1);
}
const missing = holder.byKey === undefined;
const kind = typeof holder.byKey;
const none = !holder.byKey;
const picked = holder.byKey ? 1 : 2;`},
		"a fresh literal of exact values":   {source: `const made: Holder = { byKey: { k: Exact, j: { a: 2 } } };`},
		"an empty record":                   {source: `const made: Holder = { byKey: {} };`},
		"another holder's record":           {source: `const copy: Holder = { byKey: holder.byKey };`},
		"an alias holder's record":          {source: `const copy: Holder = { byKey: aliased.byKey };`},
		"a spread of a holder":              {source: `const copy: Holder = { ...holder };`},
		"a holder where a holder is wanted": {source: `const seen: Holder = aliased;`},
		"a union of holders": {source: `declare const either: Holder | AliasHolder;
const seen: Holder = either;`},
		"a holder asserted as a holder":  {source: `const seen = aliased as Holder;`},
		"holders in an array of holders": {source: `const list: Holder[] = [holder, aliased];`},
		"a conditional of two fresh holders": {source: `declare const flag: boolean;
const made: Holder = flag ? { byKey: { k: Exact } } : { byKey: {} };`},
		"a conditional of a fresh holder or nothing": {source: `declare const flag: boolean;
const maybe: Holder | undefined = flag ? { byKey: { k: Exact } } : undefined;
const none: Holder | null = flag ? { byKey: {} } : null;`},
		"a holder nested in a wider value": {source: `
declare const wrapped: { readonly inner: AliasHolder; readonly extra: number };
const seen: { readonly inner: Holder } = wrapped;`},
		"a holder's record passed to a sealed reader": {source: `byKeyOf(holder.byKey, 'k');`},
		"a record built key by key from exact values": {source: `const fields: Record<string, { a: number }> = {};
for (const question of questions) fields[question.id] = { a: 1 };
const made: Holder = { byKey: fields };`},
		"a literal binding only read after": {source: `const lit = { k: Exact };
const made: Holder = { byKey: lit };
const read = lit.k;`},
		"a marked parameter's record put under the property": {source: `
function wrap(byKey: Readonly<Record<string, ExactType<{ a: number }>>>): Holder {
	return { byKey };
}
wrap({ k: Exact });`},
		"a returned holder": {source: `function make(): Holder { return { byKey: { k: Exact } }; }`},
		"a holder literal argument carrying another's record": {source: `declare function take(value: Holder): void;
take({ byKey: holder.byKey });`},
		"an interface extending the holder": {source: `interface Wider extends Holder { readonly label: string }
declare const wider: Wider;
const seen: Holder = wider;
strict(wider.byKey['k']);`},
		"an optional record read through optional chaining": {source: `
interface Maybe { readonly byKey?: Readonly<Record<string, ExactType<{ a: number }>>> }
declare const maybe: Maybe;
const empty: Maybe = {};
const unset: Maybe = { byKey: undefined };
const set: Maybe = { byKey: { k: Exact } };
strict(maybe.byKey?.['k']);
interface MaybeLooser { readonly byKey?: Readonly<Record<string, ExactType<{ a: number; b?: number }>>> }
const looser: MaybeLooser = maybe;`},
		"a literal union key": {source: `
interface Named { readonly byName: Readonly<Record<'x' | 'y', ExactType<{ a: number }>>> }
const named: Named = { byName: { x: Exact, y: { a: 2 } } };
strict(named.byName['x']);`},
		"a generic alias, its key filled": {source: `
type ShapesOf<Status extends string> = Readonly<Record<Status, ExactType<{ a: number }>>>;
interface ByStatus { readonly byStatus: ShapesOf<'Open' | 'Done'> }
declare const statuses: ByStatus;
strict(statuses.byStatus['Open']);`},
	})
}

// TestExactRecordPropertyReportsWhatItCantHold: a value acquiring a type carrying a marked record property whose
// record is no acquisition is reported there (inexactRecordProperty), Adamic's pin among them, as are `any`, an
// assertion, a class implementing the type and a type argument binding an unmarked holder. A read of the property
// that does more than read is reported where it is (exactRecordPropertyUse), and a holder seen as a type whose
// property is unmarked where it is put (holderSeenAsUnmarked). A marker the form doesn't admit declares nothing.
func TestExactRecordPropertyReportsWhatItCantHold(test *testing.T) {
	test.Parallel()
	property := []string{"inexactRecordProperty"}
	use := []string{"exactRecordPropertyUse"}
	runExactRowsAfter(test, recordPropertyPrelude, exactMarkerFiles, map[string]exactRow{
		"a literal with an inexact value": {`const made: Holder = { byKey: { k: loose } };`, property,
			[]string{"{ byKey: { k: loose } }"}},
		"a literal whose value names a key the value type leaves out": {`const made: Holder = { byKey: { k: Wide } };`,
			property, []string{"{ byKey: { k: Wide } }"}},
		"a value merely typed as the record": {`declare const typed: Readonly<Record<string, { a: number }>>;
const made: Holder = { byKey: typed };`, property, []string{"{ byKey: typed }"}},
		"the pin: a literal binding written after the acquisition": {`const lit = { k: Exact };
const made: Holder = { byKey: lit };
lit.k = loose;`, property, []string{"{ byKey: lit }"}},
		"a shorthand of an inexact literal binding": {`const byKey = { k: loose };
const made: Holder = { byKey };`, property, []string{"{ byKey }"}},
		"a source whose type doesn't carry the record": {`const made: Holder = plain;`, property,
			[]string{"plain"}},
		"a holder of a wider value type": {`
interface WideHolder { readonly byKey: Readonly<Record<string, ExactType<{ a: number; b: number }>>> }
declare const wide: WideHolder;
const made: Holder = wide;`, property, []string{"wide"}},
		"a wider holder's record put under the property": {`
interface WideHolder { readonly byKey: Readonly<Record<string, ExactType<{ a: number; b: number }>>> }
declare const wide: WideHolder;
const made: Holder = { byKey: wide.byKey };`, property, []string{"{ byKey: wide.byKey }"}},
		"a spread of an unmarked holder": {`const made: Holder = { ...plain };`, property, []string{"{ ...plain }"}},
		"a conditional of two literals, one inexact": {`declare const flag: boolean;
const made: Holder = flag ? { byKey: { k: loose } } : { byKey: {} };`, property,
			[]string{"flag ? { byKey: { k: loose } } : { byKey: {} }"}},
		"an unmarked holder nested in a wider value": {`
declare const wrapped: { readonly inner: typeof plain; readonly extra: number };
const seen: { readonly inner: Holder } = wrapped;`, property, []string{"wrapped"}},
		"a computed key that may be the property": {`declare const name: string;
const made: Holder = { byKey: {}, [name]: { k: Exact } };`, property,
			[]string{"{ byKey: {}, [name]: { k: Exact } }"}},
		"a marked parameter's record that its function writes": {`
function wrap(byKey: Readonly<Record<string, ExactType<{ a: number }>>>): Holder {
	Object.assign(byKey, { x: loose });
	return { byKey };
}`, property, []string{"{ byKey }"}},
		"any": {`declare const anything: any;
const made: Holder = anything;`, []string{"anyIntoExactProperty"}, []string{"anything"}},
		"an assertion": {`const made = { byKey: {} } as Holder;`, []string{"castIntoExactProperty"},
			[]string{"{ byKey: {} } as Holder"}},
		"a class implementing the holder": {`class Made implements Holder { readonly byKey = { k: Exact }; }`,
			[]string{"inexactImplementation"}, []string{"byKey"}},
		"a type argument binding an unmarked holder": {`
function keep<Kept extends Holder>(value: Kept): Kept { return value; }
keep<{ readonly byKey: Readonly<Record<string, { a: number }>> }>(plain);`, property, []string{"plain"}},
		"Object.assign into the property's record": {`Object.assign(holder.byKey, { x: loose });`, use,
			[]string{"holder.byKey"}},
		"an alias of the property's record": {`const alias = holder.byKey;`, use, []string{"holder.byKey"}},
		"the property's record passed to an unmarked function": {`use(holder.byKey);`, use,
			[]string{"holder.byKey"}},
		"the property's record passed to a marked function that writes it": {`
function writes(records: Readonly<Record<string, ExactType<{ a: number }>>>): void {
	Object.assign(records, { x: loose });
}
writes(holder.byKey);`, use, []string{"holder.byKey"}},
		"the property's record by a literal key": {`use(holder['byKey']);`, use, []string{"holder['byKey']"}},
		"a spread of the property's record":      {`const copy = { ...holder.byKey };`, use, []string{"holder.byKey"}},
		"the property's record carried off by `??`": {`const either = holder.byKey ?? {};`, use,
			[]string{"holder.byKey"}},
		"a destructured binding": {`const { byKey } = holder;`, use, []string{"byKey"}},
		"a destructuring assignment": {`let target: unknown;
({ byKey: target } = holder);`, use, []string{"byKey: target"}},
		"the property written as a destructuring target": {`
declare const replacement: { readonly byKey: Readonly<Record<string, { a: number }>> };
// @ts-expect-error: the property is readonly, which a cast or a JavaScript caller gets past.
({ byKey: holder.byKey } = replacement);`, use, []string{"holder.byKey"}},
		"a nested destructuring assignment": {`let target: unknown;
declare const outer: { readonly inner: Holder };
({ inner: { byKey: target } } = outer);`, use, []string{"byKey: target"}},
		"the record put under an unmarked property": {`const other = { byKey: holder.byKey };`, use,
			[]string{"holder.byKey"}},
		"the record put under an unmarked property a type names": {`
const other: { readonly byKey: Readonly<Record<string, { a: number }>> } = { byKey: holder.byKey };`, use,
			[]string{"holder.byKey"}},
		"a holder seen as an unmarked view": {`
const view: { readonly byKey: Readonly<Record<string, { a: number }>> } = holder;`,
			[]string{"holderSeenAsUnmarked"}, []string{"holder"}},
		"a holder passed as an unmarked view": {`
declare function writesThrough(value: { readonly byKey: Readonly<Record<string, { a: number }>> }): void;
writesThrough(holder);`, []string{"holderSeenAsUnmarked"}, []string{"holder"}},
		"a read off an unmarked property": {`strict(plain.byKey['k']);`, []string{"inexactArgument"},
			[]string{"plain.byKey['k']"}},
		"a writable property": {`
interface Writable { byKey: Readonly<Record<string, ExactType<{ a: number }>>> }`,
			[]string{"misplacedExactMarker"}, []string{"ExactType<{ a: number }>"}},
		"a writable property through an alias": {`interface WritableAlias { byKey: Shapes }`,
			[]string{"misplacedExactMarker"}, []string{"Shapes"}},
		"a writable Record on a readonly property": {`
interface WritableRecord { readonly byKey: Record<string, ExactType<{ a: number }>> }`,
			[]string{"misplacedExactMarker"}, []string{"ExactType<{ a: number }>"}},
		"a class field": {`class Field { readonly byKey: Readonly<Record<string, ExactType<{ a: number }>>> = {}; }`,
			[]string{"misplacedExactMarker"}, []string{"ExactType<{ a: number }>"}},
		"a symbol-capable key": {`
interface Symbolic { readonly byKey: Readonly<Record<PropertyKey, ExactType<{ a: number }>>> }
declare const symbolic: Symbolic;
strict(symbolic.byKey['k']);`, []string{"exactRecordKey", "inexactArgument"},
			[]string{"ExactType<{ a: number }>", "symbolic.byKey['k']"}},
		"V naming the interface's type parameter": {`
interface Generic<Value> { readonly byKey: Readonly<Record<string, ExactType<Value>>> }
declare const generic: Generic<{ a: number }>;
strict(generic.byKey['k']);`, []string{"genericExactMarker", "inexactArgument"},
			[]string{"ExactType<Value>", "generic.byKey['k']"}},
		"a read off a writable property": {`
interface Writable { byKey: Readonly<Record<string, ExactType<{ a: number }>>> }
declare const writable: Writable;
strict(writable.byKey['k']);
use(writable.byKey);`, []string{"misplacedExactMarker", "inexactArgument"},
			[]string{"ExactType<{ a: number }>", "writable.byKey['k']"}},
	})
}

// holderBasePrelude declares LabelBase, a named supertype of LabeledHolder, which holds a marked record, and Schema,
// whose facts is typed by the supertype alone: a value of either is one a holder is reachable from.
const holderBasePrelude = `interface LabelBase { readonly label: string }
interface LabeledHolder extends LabelBase { readonly byKey: Readonly<Record<string, ExactType<{ a: number }>>> }
interface Schema { readonly facts: LabelBase }
declare const labelBase: LabelBase;
declare const schema: Schema;
`

// TestExactRecordHolderKeepsItsMarker (Adamic's ruling (c) with (b)'s top types on #3b0v08n): a value from which a
// holder of a property the contract trusts is reachable, the holder, a type a holder is assignable to, or one holding
// either at any depth, is reported where it reaches the property unchecked: lib's reflection on it and a `for...in`
// (reflectedHolder), a widening into a type that names nothing, an `any` assertion, an `unknown` parameter, an index
// signature, `object` or an unconstrained type parameter (holderSeenAsUnmarked), and an `in` test for a key its type
// doesn't name (holderKeyTested). A widening into a named type that merely lacks the property, a read of a known
// member, a test, an alias of its own type, a place that keeps the marker, and `Object.values` whose values come back
// typed stay quiet.
func TestExactRecordHolderKeepsItsMarker(test *testing.T) {
	test.Parallel()
	runExactRowsAfter(test, recordPropertyPrelude+holderBasePrelude, exactMarkerFiles, map[string]exactRow{
		"members read by name, tested and aliased": {source: `const alias = holder;
strict(alias.byKey['k']);
const has = 'byKey' in holder;
const labeled = 'label' in labelBase;
const same = holder === aliased;
const keyed = holder['byKey']['k'];
holder;`},
		"a shorthand under a property that keeps the marker": {source: `
const made: { readonly holder: Holder } = { holder };`},
		"a widening into a named type that lacks the property": {source: `declare const labeled: LabeledHolder;
const seen: LabelBase = labeled;
declare function takeBase(value: LabelBase): void;
takeBase(labeled);`},
		"Object.values whose values come back typed": {source: `declare const shelf: Readonly<Record<string, Holder>>;
for (const held of Object.values(shelf)) strict(held.byKey['k']);`},
		"a holder kept in a record of typed values": {source: `declare const pair: { readonly first: Holder };
const shelf: Readonly<Record<string, Holder>> = pair;`},
		"a type parameter constrained to the holder": {source: `
function kept<Kept extends Holder>(value: Kept): Kept { return value; }
kept(holder);`},
		"a readonly field written in its constructor": {source: `class Kept {
	readonly kept: Holder;
	constructor(given: Holder) {
		this.kept = given;
	}
}`},
		"a place that keeps the marker": {source: `declare function take(value: Holder): void;
take(holder);
const list: readonly Holder[] = [holder];
const copy: Holder = { ...holder };`},
		"an exact property's holder where its type keeps it": {source: `
interface Facts { readonly shape: ExactType<{ a: number }> }
declare const facts: Facts;
declare function takeFacts(value: Facts): void;
takeFacts(facts);`},
	})
	widened := []string{"holderSeenAsUnmarked"}
	reflected := []string{"reflectedHolder"}
	at := []string{"holder"}
	runExactRowsAfter(test, recordPropertyPrelude+holderBasePrelude, exactMarkerFiles, map[string]exactRow{
		"the probe: Object.values, then a value written": {`
for (const value of Object.values(holder)) Object.assign(value, { x: loose });
strict(holder.byKey['x']);`, reflected, []string{"Object.values(holder)"}},
		"one level up: Object.values of a schema whose facts is a holder's supertype": {`
for (const value of Object.values(schema)) Object.assign(value, { x: loose });`, reflected,
			[]string{"Object.values(schema)"}},
		"the cast to any":                       {`Object.assign((holder as any).byKey, { x: loose });`, widened, at},
		"a pass into a function taking unknown": {`use(holder);`, widened, at},
		"the in narrowing": {`if ('byKey' in labelBase) use(labelBase.byKey);`, []string{"holderKeyTested"},
			[]string{"'byKey' in labelBase"}},
		"a for...in":     {`for (const key in holder) use(key);`, reflected, at},
		"Object.entries": {`const entries = Object.entries(holder);`, reflected, []string{"Object.entries(holder)"}},
		"Object.keys":    {`const names = Object.keys(holder);`, reflected, []string{"Object.keys(holder)"}},
		"Object.keys of a record of holders": {`declare const shelf: Readonly<Record<string, Holder>>;
const names = Object.keys(shelf);`, reflected, []string{"Object.keys(shelf)"}},
		"Reflect.ownKeys and Object.defineProperty": {`const keys = Reflect.ownKeys(schema);
Object.defineProperty(labelBase, 'byKey', { value: {} });`, []string{"reflectedHolder", "reflectedHolder"},
			[]string{"Object.defineProperty(labelBase, 'byKey', { value: {} })", "Reflect.ownKeys(schema)"}},
		"an index signature, object and an unconstrained type parameter": {`
const bag: Readonly<Record<string, unknown>> = holder;
const thing: object = schema;
function anyOf<Value>(value: Value): Value { return value; }
anyOf(holder);`, []string{"holderSeenAsUnmarked", "holderSeenAsUnmarked", "holderSeenAsUnmarked"},
			[]string{"holder", "holder", "schema"}},
		"an element read by a key it can't name": {`declare const name: keyof Holder;
use(holder[name]);`, widened, at},
		"a shorthand under a property typed unknown": {`
const made: { readonly holder: unknown } = { holder };`, widened, at},
		"nested in a value seen as unknown": {`
declare const wrapped: { readonly inner: Holder };
const seen: { readonly inner: unknown } = wrapped;`, widened, []string{"wrapped"}},
		"Adamic's row: a holder of a readonly ExactType property, as Nexus's facts.shape": {`
interface Facts { readonly shape: ExactType<{ a: number }> }
declare const facts: Facts;
for (const value of Object.values(facts)) Object.assign(value, { x: loose });`, reflected,
			[]string{"Object.values(facts)"}},
		"a holder of an @exact property passed to an unknown": {`
interface Tagged {
	/** @exact */
	readonly shape: { a: number };
}
declare const tagged: Tagged;
use(tagged);`, widened, []string{"tagged"}},
		"a module's own Object is no reflection, but its unknown parameter is a widening": {`
const Object = { values: (value: unknown): unknown[] => [value] };
const values = Object.values(holder);`, widened, at},
	})
}

// holdingPrelude declares holders as type literals, which an index signature's type accepts as Nexus's facts are
// accepted, and the views of them TestExactHolderSeenThroughAnIndex reads.
const holdingPrelude = `type Holding = { readonly byKey: Readonly<Record<string, ExactType<{ a: number }>>> };
type ShapeHolding = { readonly shape: ExactType<{ a: number }> };
declare const holding: Holding;
declare const shapeHolding: ShapeHolding;
type Plain = Readonly<Record<string, { a: number }>>;
interface SchemaInterface { readonly label: string }
`

// TestExactHolderSeenThroughAnIndex (Adamic's rulings on #3b0v08n): an index signature is a write path, so a value
// seen through one that applies to the name of a property on a path to a marker, the marked property itself or one a
// holder is reachable from, is writable and takes the property's own type as its values is reported
// (holderSeenAsUnmarked), whatever the values name: `seen[key] = v` replaces the property with no reflection, and
// after `seen.inner = v` a read through the value meets a record nobody checked. One whose values the property's type
// doesn't fit, `Record<string, SchemaInterface>` over a holder, a readonly one, one that doesn't apply to the name,
// and one only a member off every path to a marker fits stay quiet.
func TestExactHolderSeenThroughAnIndex(test *testing.T) {
	test.Parallel()
	prelude := recordPropertyPrelude + holdingPrelude
	runExactRowsAfter(test, prelude, exactMarkerFiles, map[string]exactRow{
		"an index whose values the marked record doesn't fit, beside a member that keeps it": {source: `
const seen: Record<string, SchemaInterface> | Holding = holding;`},
		"a readonly index": {source: `const seen: Readonly<Record<string, Plain>> = holding;`},
		"an index that doesn't apply to the name": {source: `
const seen: { readonly byKey: Readonly<Record<string, ExactType<{ a: number }>>>; [index: number]: Plain } = holding;`},
		"Adamic's row, quiet: an index the holder doesn't fit, beside a member that keeps it": {source: `
declare const outer: { readonly inner: Holding };
const seen: Record<string, SchemaInterface> | { readonly inner: Holding } = outer;`},
		"Adamic's row, quiet: a readonly index the holder fits": {source: `
declare const outer: { readonly inner: Holding };
const seen: Readonly<Record<string, { readonly byKey: Plain }>> = outer;`},
		"an index only a member off every path to a marker fits": {source: `
declare const outer: { readonly inner: Holding; readonly note: { readonly a: number } };
const seen: Record<string, { readonly a: number }> | { readonly inner: Holding; readonly note: { readonly a: number } } =
	outer;`},
	})
	widened := []string{"holderSeenAsUnmarked"}
	runExactRowsAfter(test, prelude, exactMarkerFiles, map[string]exactRow{
		"a V that fits the marked record": {`const seen: Record<string, Plain> = holding;`, widened,
			[]string{"holding"}},
		"a V that fits an ExactType property": {`const seen: Record<string, { a: number }> = shapeHolding;`, widened,
			[]string{"shapeHolding"}},
		"a parameter whose index fits": {`declare function keepAll(value: { [key: string]: Plain }): void;
keepAll(holding);`, widened, []string{"holding"}},
		"a type parameter constrained to an index that fits": {`
function keepEach<Kept extends Record<string, Plain>>(value: Kept): Kept { return value; }
keepEach(holding);`, widened, []string{"holding"}},
		"nested in a value whose member is seen through an index that fits": {`
declare const wrapped: { readonly inner: Holding };
const seen: { readonly inner: Record<string, Plain> } = wrapped;`, widened, []string{"wrapped"}},
		"Adamic's row: the nested swap, a holder reachable as seen.inner": {`
declare const outer: { readonly inner: Holding };
const seen: Record<string, { readonly byKey: Plain }> = outer;`, widened, []string{"outer"}},
		"Record<string, SchemaInterface> over values whose marked record is deeper": {`
declare const schemas: { readonly users: { readonly label: string; readonly facts: Holding } };
const seen: Record<string, SchemaInterface> = schemas;`, widened, []string{"schemas"}},
		"Record<string, ExactType<Shape>>, a marker on a writable index's values, misplaced": {`
const seen: Record<string, ExactType<{ a: number }>> = shapeHolding;`,
			[]string{"misplacedExactMarker", "holderSeenAsUnmarked"},
			[]string{"ExactType<{ a: number }>", "shapeHolding"}},
	})
}

// linkPrelude chains types to a holder: Link0 reaches it at depth 7, past exactPropertyDepth, and Link1 at depth 6.
const linkPrelude = `interface Link6 { readonly next: Holder }
interface Link5 { readonly next: Link6 }
interface Link4 { readonly next: Link5 }
interface Link3 { readonly next: Link4 }
interface Link2 { readonly next: Link3 }
interface Link1 { readonly next: Link2 }
interface Link0 { readonly next: Link1 }
declare const near: Link1;
declare const far: Link0;
`

// TestExactHolderSetAnswersAlikeInAnyOrder: whether a type is in the set is its own answer, the same whichever types
// the checker was asked of first. A holder past exactPropertyDepth is out of reach from Link0 alone, and stays out of
// reach after Link1, which reaches it within the depth, was asked first.
func TestExactHolderSetAnswersAlikeInAnyOrder(test *testing.T) {
	test.Parallel()
	runExactRowsAfter(test, recordPropertyPrelude+linkPrelude, exactMarkerFiles, map[string]exactRow{
		"the far type alone": {source: `use(far);`},
		"the far type after the near one": {`use(near);
use(far);`, []string{"holderSeenAsUnmarked"}, []string{"near"}},
	})
}

// TestExactRecordPropertyInADeclarationFileIsNotRead: a declaration file's marker is never read, so a holder declared
// there holds no marked record, and a read off it is no exact value, where the same holder in a source file holds one.
func TestExactRecordPropertyInADeclarationFileIsNotRead(test *testing.T) {
	test.Parallel()
	const declarations = `import type { ExactType } from './Markers.ts';
export interface DeclaredHolder { readonly byKey: Readonly<Record<string, ExactType<{ a: number }>>> }
`
	const source = `import type { ExactType } from './Markers.ts';
import type { DeclaredHolder } from './Declared.js';
declare const base: { z: number };
declare const holder: DeclaredHolder;
function strict(shape: ExactType<{ a: number }> | undefined): object {
	return { ...base, ...shape };
}
strict(holder.byKey['k']);
`
	declaredResult := runGuarded(test, map[string]string{"Case.ts": source, "Markers.ts": exactMarkerHome,
		"Declared.d.ts": declarations}, heldGuardsOn)
	rule_testing.ExpectFindings(test, declaredResult, "inexactArgument")
	expectSpans(test, source, declaredResult, "holder.byKey['k']")
	rule_testing.ExpectClean(test, runGuarded(test, map[string]string{"Case.ts": source, "Markers.ts": exactMarkerHome,
		"Declared.ts": declarations}, heldGuardsOn))
}

// shapesOfPrelude declares a generic alias whose body is the marked record, its key the use's type argument, as
// Nexus's EntityStatusShapesType is.
const shapesOfPrelude = "type ShapesOf<Status extends string> = Readonly<Record<Status, ExactType<{ a: number }>>>;\n"

// TestExactRecordPropertyThroughATypeParameter (Adamic's ruling on 2b): a readonly property whose whole type is a type
// parameter of its own interface or type alias, or of a function around it, holds a marked record when the parameter's
// constraint, as written, is one through the one alias hop. Every acquisition of the holder, at any instantiation, is
// judged by origin, and another holder is an exact origin. A class's type parameter, an unmarked constraint and a
// second alias declare nothing.
func TestExactRecordPropertyThroughATypeParameter(test *testing.T) {
	test.Parallel()
	runExactRowsAfter(test, recordPropertyPrelude+shapesOfPrelude, exactMarkerFiles, map[string]exactRow{
		"an interface's type parameter, as Nexus's facts are": {source: `
interface Facts<Status extends string, ByStatus extends ShapesOf<Status>> { readonly byStatus: ByStatus }
function factsOf<Status extends string, ByStatus extends ShapesOf<Status>>(
	byStatus: ByStatus,
): Facts<Status, ByStatus> {
	return { byStatus };
}
function valueOf<Status extends string, ByStatus extends ShapesOf<Status>>(
	facts: Facts<Status, ByStatus>,
	status: Status,
): object {
	return { ...base, ...facts.byStatus[status] };
}
const facts = factsOf({ Open: Exact, Done: { a: 2 } });
strict(facts.byStatus['Open']);
valueOf(facts, 'Open');`},
		"a type alias's type parameter": {source: `type Holding<Held extends Shapes> = { readonly byKey: Held };
const holding: Holding<Shapes> = { byKey: { k: Exact } };
strict(holding.byKey['k']);`},
		"a function's type parameter in its parameter's type literal": {source: `
function viaOptions<Held extends Shapes>(options: { readonly byKey?: Held }, key: string): object {
	return strict(options.byKey?.[key]);
}
viaOptions({ byKey: { k: Exact } }, 'k');
viaOptions({}, 'k');`},
		"an interface's constraint written inline": {source: `
interface Inline<Held extends Readonly<Record<string, ExactType<{ a: number }>>>> { readonly byKey: Held }
declare const inline: Inline<Shapes>;
strict(inline.byKey['k']);`},
		"a type alias's constraint written inline": {source: `
type HoldingInline<Held extends Readonly<Record<string, ExactType<{ a: number }>>>> = { readonly byKey: Held };
declare const holdingInline: HoldingInline<Shapes>;
strict(holdingInline.byKey['k']);`},
		"another holder at another instantiation": {source: `
interface Facts<Status extends string, ByStatus extends ShapesOf<Status>> { readonly byStatus: ByStatus }
declare const open: Facts<'Open', ShapesOf<'Open'>>;
const seen: { readonly byStatus: ShapesOf<'Open'> } = open;
const copy: Facts<'Open', ShapesOf<'Open'>> = { byStatus: open.byStatus };`},
	})
	property := []string{"inexactRecordProperty"}
	runExactRowsAfter(test, recordPropertyPrelude+shapesOfPrelude, exactMarkerFiles, map[string]exactRow{
		"an inexact record at an instantiation": {`type Holding<Held extends Shapes> = { readonly byKey: Held };
const holding: Holding<Shapes> = { byKey: { k: loose } };`, property, []string{"{ byKey: { k: loose } }"}},
		"an inexact record bound through a function's type parameter": {`
function viaOptions<Held extends Shapes>(options: { readonly byKey: Held }): void {}
viaOptions({ byKey: { k: loose } });`, property, []string{"{ byKey: { k: loose } }"}},
		"a class's type parameter": {`
class Kept<Held extends Shapes> {
	read(options: { readonly byKey: Held }, key: string): object { return strict(options.byKey[key]); }
}`, []string{"inexactArgument"}, []string{"options.byKey[key]"}},
		"an unmarked constraint": {`
interface Plain<Held extends Readonly<Record<string, { a: number }>>> { readonly byKey: Held }
declare const plainHeld: Plain<Readonly<Record<string, { a: number }>>>;
strict(plainHeld.byKey['k']);`, []string{"inexactArgument"}, []string{"plainHeld.byKey['k']"}},
		"a constraint through a second alias": {`type Outer = Shapes;
interface Deep<Held extends Outer> { readonly byKey: Held }
declare const deep: Deep<Shapes>;
strict(deep.byKey['k']);`, []string{"inexactArgument"}, []string{"deep.byKey['k']"}},
	})
}

// TestExactRecordReadThroughObjectReaders (Adamic's ruling on 2b): lib's `Object.keys`, `Object.values` and
// `Object.entries` of a marked record read it, a parameter's or a property's, and a value they yield is exact read
// straight off the call: an index on it, a `for...of` over it, a destructuring of it, an entry's second slot the same
// way, or a const binding nothing touches before the read. Adamic's pin, the bound array written before the read, and
// every other use of the array read inexact.
func TestExactRecordReadThroughObjectReaders(test *testing.T) {
	test.Parallel()
	const marked = "function reads(marked: Readonly<Record<string, ExactType<{ a: number }>>>): void {\n"
	runExactRowsAfter(test, recordPropertyPrelude, exactMarkerFiles, map[string]exactRow{
		"the property's record read by each reader, as Nexus's declaration does": {source: `
const shapes = Object.entries(holder.byKey);
const names = Object.keys(holder.byKey);
const values = Object.values(holder.byKey);`},
		"an index on the call": {source: marked + `	strict(Object.values(marked)[0]);
	strict(Object.entries(marked)[0][1]);
	strict(Object.values(holder.byKey)[0]);
}`},
		"a for...of over the call": {source: marked + `	for (const value of Object.values(marked)) strict(value);
	for (const [, value] of Object.entries(marked)) strict(value);
	for (const entry of Object.entries(holder.byKey)) strict(entry[1]);
}`},
		"a destructuring of the call": {source: marked + `	const [first, second] = Object.values(marked);
	strict(first);
	strict(second);
}`},
		"a destructuring of an entry off the call": {
			source: marked + `	const [[, firstValue]] = Object.entries(marked);
	const spread = { ...base, ...firstValue };
}`,
		},
		"a const binding read before anything touches it": {source: marked + `	const values = Object.values(marked);
	const entries = Object.entries(marked);
	strict(values[0]);
	strict(values[1]);
	strict(entries[0][1]);
}`},
		"a values binding read by element before the read": {source: marked + `	const values = Object.values(marked);
	use(values[0]);
	strict(values[1]);
}`},
	})
	argument := []string{"inexactArgument"}
	runExactRowsAfter(test, recordPropertyPrelude, exactMarkerFiles, map[string]exactRow{
		"the pin: the bound array written before the read": {marked + `	const values = Object.values(marked);
	values[0] = loose;
	strict(values[0]);
}`, argument, []string{"values[0]"}},
		"the bound array passed before the read": {marked + `	const values = Object.values(marked);
	use(values);
	strict(values[0]);
}`, argument, []string{"values[0]"}},
		"the bound array's method called before the read": {marked + `	const values = Object.values(marked);
	values.fill(loose);
	strict(values[0]);
}`, argument, []string{"values[0]"}},
		"the bound array captured": {marked + `	const values = Object.values(marked);
	const later = (): unknown => values[0];
	strict(values[0]);
}`, argument, []string{"values[0]"}},
		"an entry written before its second slot is read": {marked + `	for (const entry of Object.entries(marked)) {
		entry[1] = loose;
		strict(entry[1]);
	}
}`, argument, []string{"entry[1]"}},
		"an entry's first slot": {marked + `	const spread = { ...base, ...Object.entries(marked)[0][0] };
}`, []string{"laterSpread"}, []string{"...Object.entries(marked)[0][0]"}},
		"an annotated binding of the array": {
			marked + `	const values: readonly { a: number }[] = Object.values(marked);
	strict(values[0]);
}`,
			argument,
			[]string{"values[0]"},
		},
		"a let binding in a for...of": {marked + `	for (let value of Object.values(marked)) strict(value);
}`, argument, []string{"value"}},
		"a destructured element with a default": {marked + `	const [first = loose] = Object.values(marked);
	strict(first);
}`, argument, []string{"first"}},
		"an entries binding read before the read": {marked + `	const entries = Object.entries(marked);
	use(entries[0]);
	strict(entries[1][1]);
}`, argument, []string{"entries[1][1]"}},
		"a read in a closure": {marked + `	const values = Object.values(marked);
	const later = (): object => strict(values[0]);
}`, argument, []string{"values[0]"}},
		"a for await over the call": {`
async function awaited(marked: Readonly<Record<string, ExactType<{ a: number }>>>): Promise<void> {
	for await (const value of Object.values(marked)) strict(value);
}`, argument, []string{"value"}},
		"a rest element of the values": {marked + `	const [...rest] = Object.values(marked);
	const spread = { ...base, ...rest };
}`, []string{"laterSpread"}, []string{"...rest"}},
		"an entry's first slot in a for...of": {marked + `	for (const [first, second] of Object.entries(marked)) {
		const spread = { ...base, ...first, ...second };
	}
}`, []string{"laterSpread"}, []string{"...first"}},
		"the property's record passed to another of Object's functions": {`Object.freeze(holder.byKey);`,
			[]string{"exactRecordPropertyUse"}, []string{"holder.byKey"}},
		"a reader of an unmarked record": {`declare const typed: Readonly<Record<string, { a: number }>>;
strict(Object.values(typed)[0]);`, argument, []string{"Object.values(typed)[0]"}},
		"a module's own Object": {
			marked + `	const Object = { values: (record: unknown): { a: number }[] => [loose] };
	strict(Object.values(marked)[0]);
}`,
			argument,
			[]string{"Object.values(marked)[0]"},
		},
	})
}
