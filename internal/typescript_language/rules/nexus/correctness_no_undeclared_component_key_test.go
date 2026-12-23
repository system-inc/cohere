package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// componentKeyKit declares the components every row gives its objects to, each with the type its name says, beside the
// few things a row makes an object with.
const componentKeyKit = `declare global { namespace JSX {
    interface Element { kind: 'element' }
    interface IntrinsicAttributes { key?: string }
    interface IntrinsicElements { div: { id?: string; className?: string } }
} }
export interface ItemInterface { id: string; isSelected?: boolean }
export declare function Menu(properties: { items: readonly ItemInterface[]; isOpen?: boolean }): JSX.Element;
export interface LookInterface { size?: number; color?: string }
export declare function Label(properties: { look?: LookInterface; text?: string }): JSX.Element;
export declare function Scale(properties: { look: { size: number; weight: number } }): JSX.Element;
export declare function Shape(properties: { value: { size: number } | { color: string } | boolean }): JSX.Element;
export type KindType = { kind: 'Dot'; size: number } | { kind: 'Line'; color?: string };
export declare function Drawing(properties: { value: KindType }): JSX.Element;
export declare function Record(properties: { value: { id: string; [key: string]: unknown } }): JSX.Element;
export declare function Loose(properties: { value: {} }): JSX.Element;
export declare function Bag(properties: { value: object }): JSX.Element;
export declare function Anything(properties: { value: any }): JSX.Element;
export declare function Free(properties: any): JSX.Element;
export interface PaintInterface { color: string }
export declare const paint: PaintInterface;
export declare function Table<Row>(properties: { rows: readonly Row[] }): JSX.Element;
export declare function Held<Row extends { id: string }>(properties: { row: Row }): JSX.Element;
export interface ChainInterface { id: string; next: ChainInterface | null }
export declare function Chain(properties: { first: ChainInterface }): JSX.Element;
export interface SessionInterface { name: string; isReady?: boolean }
export declare const Session: { Provider: (properties: { value: SessionInterface }) => JSX.Element };
export declare function useMemo<Value>(make: () => Value, list: unknown[]): Value;
export declare function track(value: { id: string; selected: boolean }[]): void;
export declare function log(value: unknown): void;
export declare function keep<Value>(value: Value): Value;
export declare function takeLook(value: LookInterface): void;
export interface RowInterface { id: string; badge?: string }
export declare const rows: RowInterface[];
export declare const other: { selected: boolean; weight: number };
export declare const flag: boolean;
export interface SchemaInterface<Value> { parse: (value: unknown) => Value }
export type OutputType<Fields> = {
    [Key in keyof Fields]: Fields[Key] extends SchemaInterface<infer Value> ? Value : never;
};
export declare function schema<Fields>(fields: Fields): SchemaInterface<OutputType<Fields>>;
export declare const text: SchemaInterface<string>;
export declare const opaque: SchemaInterface<unknown>;
export const importedLook = { size: 1, weight: 1 };
export function makeImportedLook() {
    return { size: 1, weight: 1 };
}
`

const componentKeyConfiguration = `{ "compilerOptions": { "strict": true, "target": "ES2022", "jsx": "preserve", ` +
	`"lib": ["ES2022"], "types": [] }, "include": ["**/*.ts", "**/*.tsx"] }`

// runComponentKeyRow runs the rule on one row, whose source reads the kit's names as `Kit.Menu`.
func runComponentKeyRow(test *testing.T, source string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFiles(test, CorrectnessNoUndeclaredComponentKey, map[string]string{
		"subject.tsx":   "import * as Kit from './Kit';\n" + source + "\n",
		"Kit.ts":        componentKeyKit,
		"tsconfig.json": componentKeyConfiguration,
	}, "subject.tsx")
}

// componentKeyCase is one row: its source and the keys it reports, a spread's marked `...`.
type componentKeyCase struct {
	name   string
	source string
	want   []string
}

func runComponentKeyCases(test *testing.T, cases []componentKeyCase) {
	test.Helper()
	for _, row := range cases {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := runComponentKeyRow(test, row.source)
			reported, reportedIds := []string{}, []string{}
			for _, diagnostic := range result.Diagnostics {
				key := strings.TrimSpace(result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
				if diagnostic.Message.Id == "undeclaredSpreadKey" {
					key = "..." + key
				}
				reported = append(reported, key)
				reportedIds = append(reportedIds, diagnostic.Message.Id)
			}
			if !slices.Equal(reported, row.want) {
				test.Fatalf("got %q, want %q", reported, row.want)
			}
			if len(row.want) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, reportedIds...)
		})
	}
}

// The four shapes the rule is for: a menu's items built by a callback, written `selected` where the item declares
// `isSelected`, and so never shown as selected.
func TestCorrectnessNoUndeclaredComponentKeyFindsACallbacksObject(test *testing.T) {
	test.Parallel()
	runComponentKeyCases(test, []componentKeyCase{
		{"a map stored and then given", `const items = Kit.rows.map(function (row) {
    const selected = row.id === 'a';
    return { ...row, highlighted: selected, selected };
});
export const menu = <Kit.Menu items={items} />;`, []string{"highlighted", "selected"}},
		{"a map written in the tag", `export const menu = <Kit.Menu items={Kit.rows.map(function (row) {
    const item = { ...row };
    delete item.badge;
    return { ...item, highlighted: undefined, selected: true };
})} />;`, []string{"highlighted", "selected"}},
		{"a map through a filter and another call", `const items = Kit.keep(
    Kit.rows.filter(Boolean).map(function (row) { return { id: row.id, selected: true }; }),
);
export const menu = <Kit.Menu items={items} />;`, []string{"selected"}},
		{"a memo", `export const label = <Kit.Label look={Kit.useMemo(() => ({ size: 1, weight: 2 }), [])} />;`,
			[]string{"weight"}},
		{"one return of two", `export const menu = <Kit.Menu items={Kit.rows.map(function (row) {
    if (Kit.flag) { return { id: row.id }; }
    return { id: row.id, selected: true };
})} />;`, []string{"selected"}},
		{"a function of the file", `function makeItem() { return { id: 'a', selected: true }; }
export const menu = <Kit.Menu items={[makeItem()]} />;`, []string{"selected"}},
		{"the return's type written", `export const menu = <Kit.Menu items={Kit.rows.map(
    function (row): Kit.ItemInterface { return { id: row.id, isSelected: true }; },
)} />;`, nil},
		{"every key declared", `const items = Kit.rows.map((row) => ({ id: row.id, isSelected: true }));
export const menu = <Kit.Menu items={items} />;`, nil},
	})
}

func TestCorrectnessNoUndeclaredComponentKeyFindsAStoredObject(test *testing.T) {
	test.Parallel()
	runComponentKeyCases(test, []componentKeyCase{
		{"a constant", `const look = { size: 1, weight: 2 };
export const label = <Kit.Label look={look} />;`, []string{"weight"}},
		{"a variable written twice is reported where it is declared", `let look = { size: 1, weight: 1 };
look = { size: 2, weight: 2 };
export const label = <Kit.Label look={look} />;`, []string{"weight"}},
		{"a constant in an in-place list", `const item = { id: 'a', selected: true };
export const menu = <Kit.Menu items={[item]} />;`, []string{"selected"}},
		{"a constant list", `const list = [{ id: 'a', selected: true }] as const;
export const menu = <Kit.Menu items={list} />;`, []string{"selected"}},
		{"one side of a conditional", `const look = { size: 1, weight: 1 };
export const label = <Kit.Label look={Kit.flag ? look : undefined} />;`, []string{"weight"}},
		{"the second type of a union", `const look = { size: 1, weight: 1 };
export const label = <Kit.Label look={Kit.flag ? Kit.paint : look} />;`, []string{"weight"}},
		{"a frozen object", `const look = Object.freeze({ size: 1, weight: 1 });
export const label = <Kit.Label look={look} />;`, []string{"weight"}},
		{"what a rest leaves", `const { text, ...look } = { text: 'a', size: 1, weight: 1 };
export const label = <Kit.Label text={text} look={look} />;`, []string{"weight"}},
		{"a key no member of a union has", `const value = { size: 1, weight: 1 };
export const shape = <Kit.Shape value={value} />;`, []string{"weight"}},
		{"a context's value", `const session = { name: 'a', ready: true };
export const provider = <Kit.Session.Provider value={session} />;`, []string{"ready"}},
		{"a data name inside an object", `const look = { size: 1, 'data-name': 'a' };
export const label = <Kit.Label look={look} />;`, []string{"'data-name'"}},
		{"a symbol's key", `const look = { size: 1, [Symbol.iterator]: 1 };
export const label = <Kit.Label look={look} />;`, []string{"[Symbol.iterator]"}},
		{"one object two components lack the key of is reported once", `const look = { size: 1, weight: 1 };
export const first = <Kit.Label look={look} />;
export const second = <Kit.Label look={look} />;`, []string{"weight"}},
		{"an object whose getter gives its own kind", `function makeLink() {
    return { id: 'a', get next(): ReturnType<typeof makeLink> | null { return null; }, selected: true };
}
export const chain = <Kit.Chain first={makeLink()} />;`, []string{"selected"}},
		{"a written type", `const look: Kit.LookInterface = { size: 1 };
export const label = <Kit.Label look={look} />;`, nil},
		{"a wider written type", `export const menu = <Kit.Menu items={Kit.rows} />;`, nil},
		{"a written type made from a literal's shape",
			`const look: Partial<{ size: number; weight: number }> = { weight: 1 };
export const label = <Kit.Label look={look} />;`, nil},
		{"a satisfied type", `const look = { size: 1, color: 'red' } satisfies Kit.LookInterface;
export const label = <Kit.Label look={look} />;`, nil},
	})
}

func TestCorrectnessNoUndeclaredComponentKeyFindsASpreadKey(test *testing.T) {
	test.Parallel()
	runComponentKeyCases(test, []componentKeyCase{
		{"a stored object", `const properties = { items: [], open: true };
export const menu = <Kit.Menu {...properties} />;`, []string{"...open"}},
		{"an object written in the spread, which the compiler lets pass",
			`export const menu = <Kit.Menu {...{ items: [], open: true }} />;`, []string{"...open"}},
		{"a key inside a list", `const properties = { items: [{ id: 'a', open: true }] };
export const menu = <Kit.Menu {...properties} />;`, []string{"...open"}},
		{"an element of the page", `const properties = { id: 'a', label: 'b' };
export const box = <div {...properties} />;`, []string{"...label"}},
		{"a written type", `const properties: { items: []; open: boolean } = { items: [], open: true };
export const menu = <Kit.Menu {...properties} />;`, nil},
		{"a component that takes anything", `const properties = { open: true };
export const free = <Kit.Free {...properties} />;`, nil},
		{"declared keys and React's own", `const properties = { items: [], isOpen: true, key: 'a' };
export const menu = <Kit.Menu {...properties} />;`, nil},
		{"a data property", `const properties = { 'data-name': 'a' };
export const menu = <Kit.Menu items={[]} {...properties} />;`, nil},
	})
}

// A literal written where the component takes it is the compiler's to refuse, and a directive that accepts its error
// is that judgment made. A key that reached the same literal by a spread was never judged.
func TestCorrectnessNoUndeclaredComponentKeyLeavesWhatTheCompilerJudged(test *testing.T) {
	test.Parallel()
	runComponentKeyCases(test, []componentKeyCase{
		{"in place under a directive", `// @ts-expect-error the component is newer than its type
export const label = <Kit.Label look={{ size: 1, weight: 1 }} />;`, nil},
		{"in place in a list under a directive", `// @ts-expect-error the component is newer than its type
export const menu = <Kit.Menu items={[{ id: 'a', selected: true }]} />;`, nil},
		{"spread into the object in place", `const base = { size: 1, weight: 1 };
export const label = <Kit.Label look={{ ...base }} />;`, []string{"weight"}},
	})
}

// A schema's output type points at the schema's own keys, which hold a schema rather than the value.
func TestCorrectnessNoUndeclaredComponentKeyReadsASchemasOutputAsWritten(test *testing.T) {
	test.Parallel()
	runComponentKeyCases(test, []componentKeyCase{
		{"a schema's output", `const itemSchema = Kit.schema({ id: Kit.text, selected: Kit.text });
export const menu = <Kit.Menu items={[itemSchema.parse(null)]} />;`, nil},
		{"a schema's output of an unknown value",
			`const itemSchema = Kit.schema({ id: Kit.text, selected: Kit.opaque });
export const menu = <Kit.Menu items={[itemSchema.parse(null)]} />;`, nil},
		{"a schema's output copied", `const itemSchema = Kit.schema({ id: Kit.text, selected: Kit.text });
const output = itemSchema.parse(null);
export const menu = <Kit.Menu items={[{ id: output.id, ...{ selected: output.selected } }]} />;`, []string{"selected"}},
	})
}

func TestCorrectnessNoUndeclaredComponentKeyLeavesATypeThatTakesIt(test *testing.T) {
	test.Parallel()
	runComponentKeyCases(test, []componentKeyCase{
		{"an index signature", `const value = { id: 'a', extra: 1 };
export const record = <Kit.Record value={value} />;`, nil},
		{"an empty object type", `const value = { id: 'a', extra: 1 };
export const loose = <Kit.Loose value={value} />;`, nil},
		{"object", `const value = { id: 'a', extra: 1 };
export const bag = <Kit.Bag value={value} />;`, nil},
		{"any", `const value = { id: 'a', extra: 1 };
export const anything = <Kit.Anything value={value} />;`, nil},
		{"another member of a union", `const value = { size: 1, color: 'red' };
export const shape = <Kit.Shape value={value} />;`, nil},
		{"another kind's key, which the compiler lets pass",
			`const value = { kind: 'Dot' as const, size: 1, color: 'red' };
export const drawing = <Kit.Drawing value={value} />;`, nil},
		{"a type inferred from the object", `const rows = [{ id: 'a', extra: 1 }];
export const table = <Kit.Table rows={rows} />;`, nil},
		{"a type inferred under a constraint", `const row = { id: 'a', extra: 1 };
export const held = <Kit.Held row={row} />;`, nil},
		{"a type argument written", `const rows = [{ id: 'a', extra: 1 }];
export const table = <Kit.Table<Kit.ItemInterface> rows={rows} />;`, []string{"extra"}},
	})
}

// A read counts only when it leads to the same key, so each row here has a twin that reads the name elsewhere.
func TestCorrectnessNoUndeclaredComponentKeyFollowsAReadToItsKey(test *testing.T) {
	test.Parallel()
	look := "const look = { size: 1, weight: 1 };\nexport const label = <Kit.Label look={look} />;\n"
	list := "const list = [{ id: 'a', selected: true }];\nexport const menu = <Kit.Menu items={list} />;\n"
	runComponentKeyCases(test, []componentKeyCase{
		{"a property", look + `export const weight = look.weight;`, nil},
		{"a property of another object", look + `export const weight = Kit.other.weight;`, []string{"weight"}},
		{"another property of the object", look + `export const size = look.size;`, []string{"weight"}},
		{"a string between brackets", look + `export const weight = look['weight'];`, nil},
		{"a string between another object's brackets", look + `export const weight = Kit.other['weight'];`,
			[]string{"weight"}},
		{"a constant between brackets", look + `const name = 'weight';
export const weight = look[name];`, nil},
		{"a pattern", look + `export const { weight } = look;`, nil},
		{"a renaming pattern", look + `export const { weight: heavy } = look;`, nil},
		{"a pattern of another object", look + `export const { weight } = Kit.other;`, []string{"weight"}},
		{"a rest names no key", look + `export const { size, ...weight } = look;`, []string{"weight"}},
		{"a callback's parameter", list + `export const chosen = list.map(({ selected }) => selected);`, nil},
		{"an assignment pattern", look + `export let weight = 0;
({ weight } = look);`, nil},
		{"an assignment pattern of another object", look + `export let weight = 0;
({ weight } = Kit.other);`, []string{"weight"}},
		{"in", look + `export const isHeavy = 'weight' in look;`, nil},
		{"in another object", look + `export const isHeavy = 'weight' in Kit.other;`, []string{"weight"}},
	})
}

func TestCorrectnessNoUndeclaredComponentKeyFollowsTheWholeObject(test *testing.T) {
	test.Parallel()
	look := "const look = { size: 1, weight: 1 };\nexport const label = <Kit.Label look={look} />;\n"
	list := "const list = [{ id: 'a', selected: true }];\nexport const menu = <Kit.Menu items={list} />;\n"
	runComponentKeyCases(test, []componentKeyCase{
		{"a component that declares the key", look + `export const scale = <Kit.Scale look={look} />;`, nil},
		{"a component whose type is inferred from it", list + `export const table = <Kit.Table rows={list} />;`, nil},
		{"an argument whose written type declares the key", list + `Kit.track(list);`, nil},
		{"an argument whose written type lacks the key", look + `Kit.takeLook(look);`, []string{"weight"}},
		{"an argument that takes anything", list + `Kit.log(list);`, []string{"selected"}},
		{"an argument whose type is inferred from it", list + `export const kept = Kit.keep(list);`,
			[]string{"selected"}},
		{"a copy", look + `export const copy: object = { ...look, more: 1 };`, []string{"weight"}},
	})
	runComponentKeyCases(test, []componentKeyCase{
		{"an export", `export const look = { size: 1, weight: 1 };
export const label = <Kit.Label look={look} />;`, []string{"weight"}},
		{"an object from another file", `export const label = <Kit.Label look={Kit.importedLook} />;
export const made = <Kit.Label look={Kit.makeImportedLook()} />;`, nil},
	})
}

// The message names the key, the component and the property, and both ways out. A symbol's key is named as it is
// written: the checker's own name for it differs between two runs, and a cached finding has to read as a fresh one.
func TestCorrectnessNoUndeclaredComponentKeySaysWhatToDo(test *testing.T) {
	test.Parallel()
	list := "const list = [{ id: 'a', selected: true }];\nexport const menu = <Kit.Menu items={list} />;"
	quoted := "const look = { 'data-name': 1 };\nexport const label = <Kit.Label look={look} />;"
	symbol := "const look = { [Symbol.iterator]: 1 };\nexport const label = <Kit.Label look={look} />;"
	spread := "const all = { open: true };\nexport const menu = <Kit.Menu items={[]} {...all} />;"
	for source, want := range map[string]string{
		list:   `"selected" is given to Kit.Menu through "items", and`,
		quoted: `"data-name" is given to Kit.Label through "look", and`,
		symbol: `"[Symbol.iterator]" is given to Kit.Label through "look", and`,
		spread: `"open" is given to Kit.Menu through a spread, and`,
	} {
		result := runComponentKeyRow(test, source)
		if len(result.Diagnostics) != 1 {
			test.Fatalf("%s: got %d findings, want 1", source, len(result.Diagnostics))
		}
		text := result.Diagnostics[0].Message.Description
		if !strings.HasPrefix(text, want) || !strings.HasSuffix(text, "add it to the component's type.") {
			test.Errorf("%s: got %q, want it to open with %q", source, text, want)
		}
	}
}
