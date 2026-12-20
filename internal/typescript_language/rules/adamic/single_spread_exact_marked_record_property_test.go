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
		"a holder seen as a type naming no such property": {source: `
interface Labeled extends Holder { readonly label: string }
declare const labeled: Labeled;
const seen: { readonly label: string } = labeled;`},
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
// property is unmarked where it is put (recordSeenAsUnmarked). A marker the form doesn't admit declares nothing.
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
			[]string{"recordSeenAsUnmarked"}, []string{"holder"}},
		"a holder passed as an unmarked view": {`
declare function writesThrough(value: { readonly byKey: Readonly<Record<string, { a: number }>> }): void;
writesThrough(holder);`, []string{"recordSeenAsUnmarked"}, []string{"holder"}},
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
