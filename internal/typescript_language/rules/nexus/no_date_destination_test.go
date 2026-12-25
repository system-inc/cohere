package nexus

import (
	"context"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// noDatePlacesLibrary is a package whose places take a Date the ways real ones write them: through an alias, a union
// told apart by its tag, a type parameter it bounds by Date, a column's type an ORM works out, a function that gives
// one, and a list of any values. Its stores hold whatever we give them, by a type parameter of theirs.
const noDatePlacesLibrary = `
declare global {
    namespace JSX {
        interface Element {
            readonly element: true;
        }
        interface ElementChildrenAttribute {
            children: unknown;
        }
    }
}
export type DateInput = Date | string | number;
export interface DateRange { from: Date; to?: Date }
export type PickerProps = { month?: DateInput } & (
    | { mode: 'single'; selected?: Date }
    | { mode: 'range'; selected?: DateRange }
    | { mode: 'multiple'; selected?: Date[] }
);
export declare function Picker(properties: PickerProps): JSX.Element;
export declare function parse(input?: DateInput): string;
export type Trigger = { type: 'date'; value: Date } | { type: 'cron'; value: string };
export declare function schedule(trigger: Trigger): void;
export declare function isAfter<DateType extends Date>(first: DateType | number, second: DateType | number): boolean;
export declare function defaultTo(value: Date | (() => Date)): void;
export interface Schedule { nextRun(): Date }
export declare function register(schedule: Schedule): void;
export declare function onDays(days: Date[]): void;
export declare function query(text: string, values?: any[]): void;
export interface PutInput { Key: string; Expires?: Date }
export interface Item { title: string; date: Date }
export declare function send<Data>(name: string, data: Data): void;
export declare function sendAll<Data>(data: Data[]): void;
export declare function sendEach<Data>(...data: Data[]): void;
export declare function useState<S>(initial: S | (() => S)): [S, (next: S) => void];
export declare function onEach(...days: Date[]): void;
export declare function sql(text: TemplateStringsArray, ...values: any[]): void;
export declare function note<Value>(text: TemplateStringsArray, ...values: Value[]): void;
export declare function Ago(properties: { children: Date }): JSX.Element;
export interface HolderProps<Value> { value: Value }
export declare function Holder<Value>(properties: HolderProps<Value>): JSX.Element;
export declare class Cache<Value> { set(key: string, value: Value): void }
export declare class Subject<Value> { constructor(value: Value); getValue(): Value }
export interface Reference<Value> { current: Value }
export declare function useRef<Value>(value: Value): Reference<Value>;
export interface SliceOptions<State> { name: string; initialState: State }
export declare function createSlice<State>(options: SliceOptions<State>): void;
export declare function wrap<Value>(make: () => Promise<Value>): Promise<Value>;
export declare function each(work: () => void): void;
export interface Writer { row: Record<string, string | Date>; items: Item[] }
export declare function matches<Expected>(expected: Expected): void;
export declare function resolves(expected: unknown): Promise<void>;
export declare function answer(value: any): Schedule;
export declare function store<State>(state: State): { get(): State };
export interface ColumnBuilder<Data> { readonly build: Data }
export declare function text(name: string): ColumnBuilder<string>;
export declare function timestamp(name: string): ColumnBuilder<Date>;
export type Table<C extends Record<string, ColumnBuilder<any>>> = {
    [K in keyof C]: C[K] extends ColumnBuilder<infer D> ? { readonly data: D } : never;
} & { readonly $columns: C };
export declare function table<C extends Record<string, ColumnBuilder<any>>>(columns: C): Table<C>;
export declare function insert<T extends { $columns: Record<string, ColumnBuilder<any>> }>(into: T): {
    values(row: { [K in keyof T['$columns']]?: T['$columns'][K] extends ColumnBuilder<infer D> ? D : never }): void;
};
export declare function gte<T extends { readonly data: unknown }>(column: T, value: T['data'] | { sql: true }): void;
type FindArguments = { where?: { at?: Date | { gte?: Date | string } } };
type Subset<T, U> = { [K in keyof T]: K extends keyof U ? T[K] : never };
export declare function findMany<T extends FindArguments>(given: Subset<T, FindArguments>): void;
`

// noDatePlacesHeader is what each case below may use.
const noDatePlacesHeader = "import { Instant } from '@nexus/source/time/Instant';\n" +
	"import { libraryDateFromInstant } from '@nexus/source/time/NativeDate';\n" +
	"import * as places from 'places';\nimport type { Item, PutInput, Schedule, Writer } from 'places';\n" +
	"declare const at: Instant;\ndeclare const flag: boolean;\ndeclare const maybe: Instant | undefined;\n" +
	"declare const instants: readonly Instant[];\ndeclare const input: PutInput;\ndeclare const writer: Writer;\n" +
	"const orders = places.table({ id: places.text('id'), paidAt: places.timestamp('paid_at') });\n" +
	"export type UsedType = [Item, Schedule];\n" +
	"export const used = [Instant, libraryDateFromInstant, at, flag, maybe, instants, input, writer, orders];\n"

// TestCorrectnessNoDateAsksThePlaceAndNotItsSpelling: a Date made for a library is left alone wherever a library asks
// for one, however it wrote the type, and is kept where a function would take anything, where our own type or
// variable takes it, or where only the language's own function does.
func TestCorrectnessNoDateAsksThePlaceAndNotItsSpelling(test *testing.T) {
	test.Parallel()
	kept := []string{noDateToDateKept}
	for _, placeCase := range []noDateCase{
		{name: "an alias of Date", source: "places.parse(libraryDateFromInstant(at));\n"},
		{name: "an alias in a prop", subject: noDateViewSubject,
			source: "export const view = <places.Picker mode='single' month={libraryDateFromInstant(at)} />;\n"},
		{name: "a prop its tag picks", subject: noDateViewSubject,
			source: "export const view = <places.Picker mode='single' selected={libraryDateFromInstant(at)} />;\n"},
		{name: "an argument its tag picks",
			source: "places.schedule({ type: 'date', value: libraryDateFromInstant(at) });\n"},
		{name: "a type parameter bounded by Date",
			source: "places.isAfter(libraryDateFromInstant(at), libraryDateFromInstant(at));\n"},
		{name: "a column's row", source: "places.insert(orders).values({ paidAt: libraryDateFromInstant(at) });\n"},
		{name: "a column's value", source: "places.gte(orders.paidAt, libraryDateFromInstant(at));\n"},
		{name: "a filter checked against its own type",
			source: "places.findMany({ where: { at: { gte: libraryDateFromInstant(at) } } });\n"},
		{name: "a function that gives one", source: "places.defaultTo(() => libraryDateFromInstant(at));\n"},
		{name: "a function that returns one",
			source: "places.defaultTo(function () {\n    return libraryDateFromInstant(at);\n});\n"},
		{name: "a method that returns one", source: "places.register({ nextRun() {\n" +
			"    return libraryDateFromInstant(at);\n} });\n"},
		{name: "a list written there", source: "places.onDays([libraryDateFromInstant(at)]);\n"},
		{name: "a list made there",
			source: "places.onDays(instants.map((instant) => libraryDateFromInstant(instant)));\n"},
		{name: "a list made there by the function's name",
			source: "places.onDays(instants.map(libraryDateFromInstant));\n"},
		{name: "a list of any values", source: "places.query('insert', [libraryDateFromInstant(at)]);\n"},
		{name: "a library's property set", source: "if (maybe) input.Expires = libraryDateFromInstant(maybe);\n"},
		{name: "the right of an and", source: "export const put: PutInput = { Key: 'a', " +
			"Expires: maybe && libraryDateFromInstant(maybe) };\n"},
		{name: "a spread choice", source: "export const put: PutInput = { Key: 'a', " +
			"...(maybe ? { Expires: libraryDateFromInstant(maybe) } : {}) };\n"},
		{name: "a list of a library's objects", source: "export function items(): Item[] {\n" +
			"    return instants.map((instant) => ({ title: 'a', date: libraryDateFromInstant(instant) }));\n}\n"},
		{name: "a list of them, returned from a block", source: "export function items(): Item[] {\n" +
			"    return instants.map((instant) => {\n" +
			"        return { title: 'a', date: libraryDateFromInstant(instant) };\n    });\n}\n"},
		{name: "a promise of a library's object", source: "export function item(): Promise<Item> {\n" +
			"    return Promise.resolve({ title: 'a', date: libraryDateFromInstant(at) });\n}\n"},
		{name: "a value in a query's text", source: "places.sql`paid_at > ${libraryDateFromInstant(at)}`;\n"},
		{name: "a list spread over arguments",
			source: "places.onEach(...instants.map((instant) => libraryDateFromInstant(instant)));\n"},
		{name: "a list spread over arguments by the function's name",
			source: "places.onEach(...instants.map(libraryDateFromInstant));\n"},
		{name: "a list spread into one written there",
			source: "places.onDays([...instants.map(libraryDateFromInstant), libraryDateFromInstant(at)]);\n"},
		{name: "a library's objects spread onto its own list", source: "writer.items.push(...instants.map(" +
			"(instant) => ({ title: 'a', date: libraryDateFromInstant(instant) })));\n"},
		{name: "a part of a list made there",
			source: "places.onDays(instants.map((instant) => libraryDateFromInstant(instant)).slice(0, 3));\n"},
		{name: "an element's child", subject: noDateViewSubject,
			source: "export const view = <places.Ago>{libraryDateFromInstant(at)}</places.Ago>;\n"},
		{name: "a function written with the library's type",
			source: "export const nextRun: Schedule['nextRun'] = () => libraryDateFromInstant(at);\n"},
		{name: "an element of a library's record set", source: "writer.row['a'] = libraryDateFromInstant(at);\n"},
		{name: "what a test expects of a library", subject: "source/orders/tests/Orders.Test.ts",
			source: "places.matches({ Expires: libraryDateFromInstant(at) });\n"},
		{name: "what a test expects of a library later", subject: "source/orders/tests/Orders.Test.ts",
			source: "void places.resolves({ Expires: libraryDateFromInstant(at) });\n"},
		{name: "what a test's mock answers", subject: "source/orders/tests/Orders.Test.ts",
			source: "places.answer({ Expires: libraryDateFromInstant(at) });\n"},
		{name: "an item left out of a list",
			source: "places.onDays([...(maybe ? [libraryDateFromInstant(maybe)] : []), " +
				"libraryDateFromInstant(at)]);\n"},
		{name: "a library's object left out of a list", source: "export const items: Item[] = " +
			"[...(maybe ? [{ title: 'a', date: libraryDateFromInstant(maybe) }] : [])];\n"},

		{name: "an item left out of our list", source: "export const items: { day: unknown }[] = " +
			"[...(maybe ? [{ day: libraryDateFromInstant(maybe) }] : [])];\n", wantIds: kept},
		{name: "a store a test makes", subject: "source/orders/tests/Orders.Test.ts",
			source: "places.store({ at: libraryDateFromInstant(at) });\n", wantIds: kept},
		{name: "a store we typed as any in a test", subject: "source/orders/tests/Orders.Test.ts",
			source: "places.useRef<any>(libraryDateFromInstant(at));\n", wantIds: kept},
		{name: "what a file that is no test hands the same function",
			source: "places.matches({ Expires: libraryDateFromInstant(at) });\n", wantIds: kept},
		{name: "a value in the text of a tag that takes anything",
			source: "places.note`${libraryDateFromInstant(at)}`;\n", wantIds: kept},
		{name: "a value in plain text",
			source: "export const label = `${libraryDateFromInstant(at)}`;\n", wantIds: kept},
		{name: "a prop of anything", subject: noDateViewSubject,
			source:  "export const view = <places.Holder value={libraryDateFromInstant(at)} />;\n",
			wantIds: kept},
		{name: "a store we typed as any", source: "new places.Cache<any>().set('a', libraryDateFromInstant(at));\n",
			wantIds: kept},
		{name: "a reference we typed as any",
			source: "places.useRef<any>(null).current = libraryDateFromInstant(at);\n", wantIds: kept},
		{name: "an element of our record a library keeps",
			source: "places.useRef<Record<string, PutInput['Expires']>>({}).current['a'] =" +
				" libraryDateFromInstant(at);\n", wantIds: []string{noDateHeld, noDateToDateKept}},
		{name: "our object a library's class holds",
			source: "new places.Subject({ at: libraryDateFromInstant(at) });\n", wantIds: kept},
		{name: "our object a library's options hold",
			source:  "places.createSlice({ name: 'a', initialState: { at: libraryDateFromInstant(at) } });\n",
			wantIds: kept},
		{name: "our object an async function gives",
			source: "places.wrap(async () => ({ at: libraryDateFromInstant(at) }));\n", wantIds: kept},
		{name: "one an async function gives", source: "places.wrap(async () => libraryDateFromInstant(at));\n",
			wantIds: kept},
		{name: "one put in our list by a library's callback", source: "const days: PutInput['Expires'][] = [];\n" +
			"places.each(() => days.push(libraryDateFromInstant(at)));\nexport const count = days.length;\n",
			wantIds: kept},
		{name: "a list read there", source: "places.query('insert', instants.map((instant) => " +
			"libraryDateFromInstant(instant)).map(String));\n", wantIds: kept},
		{name: "a function of our own type",
			source:  "export const make: () => PutInput['Expires'] = () => libraryDateFromInstant(at);\n",
			wantIds: kept},
		{name: "a function that takes anything", source: "places.send('a', libraryDateFromInstant(at));\n",
			wantIds: kept},
		{name: "an object of anything", source: "places.send('a', { at: libraryDateFromInstant(at) });\n",
			wantIds: kept},
		{name: "a list of anything", source: "places.sendAll([libraryDateFromInstant(at)]);\n", wantIds: kept},
		{name: "one of a rest of anything", source: "places.sendEach(libraryDateFromInstant(at));\n", wantIds: kept},
		{name: "a list of anything made there",
			source:  "places.sendAll(instants.map((instant) => libraryDateFromInstant(instant)));\n",
			wantIds: kept},
		{name: "a state of a list made by the function's name",
			source: "places.useState(() => instants.map(libraryDateFromInstant));\n", wantIds: kept},
		{name: "a state", source: "places.useState(libraryDateFromInstant(at));\n", wantIds: kept},
		{name: "a state made later", source: "places.useState(() => libraryDateFromInstant(at));\n", wantIds: kept},
		{name: "a function that takes anything, in a choice",
			source: "places.send('a', flag ? libraryDateFromInstant(at) : undefined);\n", wantIds: kept},
		{name: "text made of it for any value",
			source: "places.query('insert', [JSON.stringify({ at: libraryDateFromInstant(at) })]);\n", wantIds: kept},
		{name: "text it is turned into for any value",
			source: "places.query('insert', [String(libraryDateFromInstant(at))]);\n", wantIds: kept},
		{name: "the left of an and", source: "export const put: PutInput = { Key: 'a', " +
			"Expires: libraryDateFromInstant(at) && undefined };\n", wantIds: kept},
		{name: "a list of ours", source: "export const days = instants.map((instant) => " +
			"libraryDateFromInstant(instant));\n", wantIds: kept},
		{name: "a list of ours by the function's name",
			source: "export const days = instants.map(libraryDateFromInstant);\n", wantIds: kept},
		{name: "a list of our objects", source: "export const rows = instants.map((instant) => " +
			"({ date: libraryDateFromInstant(instant) }));\n", wantIds: kept},
		{name: "a property of ours set",
			source: "const own: { day?: ReturnType<typeof libraryDateFromInstant> } = {};\n" +
				"own.day = libraryDateFromInstant(at);\nexport const isKept = own !== undefined;\n",
			wantIds: []string{noDateHeld, noDateToDateKept}},
		{name: "a library's property compared", source: "export const same = input.Expires === " +
			"libraryDateFromInstant(at);\n", wantIds: []string{noDateHeld, noDateToDateKept}},
		{name: "a function of ours that returns one", source: "export function day() {\n" +
			"    return libraryDateFromInstant(at);\n}\n", wantIds: kept},
		{name: "a method of our class", source: "export class Runner implements Schedule {\n    nextRun() {\n" +
			"        return libraryDateFromInstant(at);\n    }\n}\n", wantIds: kept},
	} {
		test.Run(placeCase.name, func(test *testing.T) {
			test.Parallel()
			subject := placeCase.subject
			if subject == "" {
				subject = noDateSubject
			}
			files := nativeDateFiles(subject, noDatePlacesHeader+placeCase.source)
			files["node_modules/places/index.d.ts"] = noDatePlacesLibrary
			files["node_modules/places/package.json"] = `{ "name": "places", "types": "index.d.ts" }`
			expectTypesClean(test, files, subject)
			result := rule_testing.RunTypedFiles(test, CorrectnessNoDate, files, subject)
			if len(placeCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, placeCase.wantIds...)
		})
	}
}

// expectTypesClean fails where the subject or a package beside it has a type error, since a case whose types broke says
// nothing of what the rule does.
func expectTypesClean(test *testing.T, files map[string]string, subject string) {
	test.Helper()
	const root = "/places"
	contents := make(map[string]string, len(files))
	for name, contentsOfFile := range files {
		contents[root+"/"+name] = contentsOfFile
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: root + "/tsconfig.json",
		CurrentDirectory:      root,
		FileSystem:            program.NewMemoryFileSystem(contents),
		SingleThreaded:        true,
	})
	if buildError != nil {
		test.Fatalf("building the case: %v", buildError)
	}
	judged := 0
	for _, file := range graph.Program.GetSourceFiles() {
		name := file.FileName().AsString()
		if name != root+"/"+subject && name != root+"/node_modules/places/index.d.ts" {
			continue
		}
		judged++
		for _, diagnostic := range graph.Diagnostics(context.Background(), file) {
			test.Errorf("%s doesn't type-check: %s", name, diagnostic.String())
		}
	}
	if judged != 2 {
		test.Fatalf("%d of the case's 2 files were type-checked", judged)
	}
}

// TypeScript rejects a value handed over past a function's last parameter. No place takes it, so it's kept here.
func TestCorrectnessNoDateKeepsAValuePastTheLastParameter(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct{ subject, source string }{
		"a package's function": {noDateSubject, "places.parse('a', libraryDateFromInstant(at));\n"},
		"a package's function, in a test": {"source/orders/tests/Orders.Test.ts",
			"places.parse('a', libraryDateFromInstant(at));\n"},
		"the language's own function": {noDateSubject, "'a'.at(1, libraryDateFromInstant(at));\n"},
		"a list spread over it": {noDateSubject,
			"places.parse('a', ...instants.map((each) => ({ at: libraryDateFromInstant(each) })));\n"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := nativeDateFiles(row.subject, noDatePlacesHeader+row.source)
			files["node_modules/places/index.d.ts"] = noDatePlacesLibrary
			files["node_modules/places/package.json"] = `{ "name": "places", "types": "index.d.ts" }`
			rule_testing.ExpectFindings(test,
				rule_testing.RunTypedFiles(test, CorrectnessNoDate, files, row.subject), noDateToDateKept)
		})
	}
}
