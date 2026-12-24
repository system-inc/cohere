package nexus

import (
	"context"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// noDatePlacesLibrary is a package whose places take a Date the ways real ones write them: through an alias, a union
// told apart by its tag, a type parameter it bounds by Date, a column's type an ORM works out, a function that gives
// one, and a list of any values.
const noDatePlacesLibrary = `
declare global {
    namespace JSX {
        interface Element {
            readonly element: true;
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
	"import * as places from 'places';\nimport type { Item, PutInput, Schedule } from 'places';\n" +
	"declare const at: Instant;\ndeclare const flag: boolean;\ndeclare const maybe: Instant | undefined;\n" +
	"declare const instants: readonly Instant[];\ndeclare const input: PutInput;\n" +
	"const orders = places.table({ id: places.text('id'), paidAt: places.timestamp('paid_at') });\n" +
	"export type UsedType = [Item, Schedule];\n" +
	"export const used = [Instant, libraryDateFromInstant, at, flag, maybe, instants, input, orders];\n"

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
