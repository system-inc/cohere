package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// noDateSubject is the file each case judges, a module of the product.
const noDateSubject = "source/orders/Orders.ts"

// noDateViewSubject is the file a case judges when it writes JSX.
const noDateViewSubject = "source/orders/OrdersView.tsx"

// noDateTsconfig is a project that reaches nexus by its alias, as every Structure project does, and resolves an
// installed package from node_modules, so a library's declaration file is one the compiler found there.
const noDateTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"module": "ESNext",
		"moduleResolution": "bundler",
		"moduleDetection": "force",
		"jsx": "preserve",
		"types": [],
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`

// noDateInstantFixture stands in for nexus's Instant once it has the members: the type an instant is held as, and the
// two members a Date crosses by.
const noDateInstantFixture = `
declare const instantBrand: unique symbol;
export type InstantType = bigint & { readonly [instantBrand]: true };
export interface InstantInterface {
    readonly fromDate: (date: Date) => InstantType;
    readonly toDate: (instant: InstantType) => Date;
}
export declare const Instant: InstantInterface;
`

// noDateLibraryFile is an installed package's declarations, which hand over Dates, demand them, and type slots by
// their own type parameters.
const noDateLibraryFile = "node_modules/calendarish/index.d.ts"

// noDateLibrary is the package's declarations.
const noDateLibrary = `
declare global {
    namespace JSX {
        interface Element {
            readonly element: true;
        }
        interface IntrinsicElements {
            readonly div: { readonly title?: string };
        }
    }
}
export interface Upload {
    readonly uploaded: Date;
    readonly removed: Date | null;
    readonly name: string;
}
export interface CookieOptions {
    readonly expires?: Date;
    readonly path?: string;
}
export declare class Moment extends Date {}
export declare class Picker {
    constructor(start: Date);
}
export declare function readUpload(): Upload;
export declare function readDays(): readonly Date[];
export declare function readMoment(): Moment;
export declare function fetchDay(): Promise<Date>;
export declare function dayOf(strings: TemplateStringsArray): Date;
export declare function formatDay(day: Date | number): string;
export declare function scheduleAll(...days: Date[]): void;
export declare function setCookie(name: string, options: CookieOptions): void;
export declare function onPick(callback: (day: Date) => void): void;
export declare function keep<Value>(value: Value): Value;
export declare function keepIn<Value>(box: { readonly value: Value }): Value;
export declare function log(value: unknown): void;
export declare const Converter: {
    fromDate(date: Date): number;
    toDate(milliseconds: number): Date;
};
export declare function DayPicker(properties: { readonly selected: Date; readonly label?: string }): JSX.Element;
export declare function Labeled<Value>(properties: { readonly value: Value }): JSX.Element;
`

// noDateOwnDeclarationsFile is a declaration file of the product's own, typed Date by the product, so a Date handed
// to it is no library's.
const noDateOwnDeclarationsFile = "source/orders/calendar.d.ts"

// noDateOwnDeclarations is the product's declaration file.
const noDateOwnDeclarations = "export declare function formatOurDay(day: Date): string;\n"

// noDateHeader is the imports and instant every case's source may use.
const noDateHeader = "import { Instant, type InstantType } from '@nexus/source/time/Instant';\n" +
	"import { Converter, DayPicker, Labeled, Picker, dayOf, fetchDay, formatDay, keep, keepIn, log, onPick, " +
	"readDays, readMoment, readUpload, scheduleAll, setCookie } from 'calendarish';\n" +
	"import { formatOurDay } from './calendar';\n" +
	"declare const at: InstantType;\ndeclare const later: InstantType;\ndeclare const flag: boolean;\n" +
	"export const used = [Instant, Converter, DayPicker, Labeled, Picker, dayOf, fetchDay, formatDay, keep, " +
	"keepIn, log, onPick, readDays, readMoment, readUpload, scheduleAll, setCookie, formatOurDay, at, later, flag];\n"

// noDateFiles is the fixture's program with source as the subject at subject, and any other files a case adds.
func noDateFiles(subject string, source string, others map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":                         noDateTsconfig,
		instantCapabilityFile:                   noDateInstantFixture,
		noDateLibraryFile:                       noDateLibrary,
		"node_modules/calendarish/package.json": `{ "name": "calendarish", "type": "module", "types": "index.d.ts" }`,
		noDateOwnDeclarationsFile:               noDateOwnDeclarations,
	}
	for name, contents := range others {
		files[name] = contents
	}
	files[subject] = source
	return files
}

// noDateCase is one source, at subject or else noDateSubject, below noDateHeader, and the findings it gives in order,
// none where it is silent.
type noDateCase struct {
	name    string
	subject string
	source  string
	wantIds []string
}

// runNoDateCases runs each case and expects its findings, or none.
func runNoDateCases(test *testing.T, cases []noDateCase) {
	test.Helper()
	for _, noDate := range cases {
		test.Run(noDate.name, func(test *testing.T) {
			test.Parallel()
			subject := noDate.subject
			if subject == "" {
				subject = noDateSubject
			}
			files := noDateFiles(subject, noDateHeader+noDate.source, nil)
			result := rule_testing.RunTypedFiles(test, CorrectnessNoDate, files, subject)
			if len(noDate.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, noDate.wantIds...)
		})
	}
}

// TestCorrectnessNoDateReportsTheNameDate: the name Date where it resolves to the global, as a type in every type
// position and as a value in every other, `new Date` of any arity once, and the same name resolving to a class, a type
// or a property of the file's own never.
func TestCorrectnessNoDateReportsTheNameDate(test *testing.T) {
	test.Parallel()
	runNoDateCases(test, []noDateCase{
		{name: "an annotation", source: "export type Stamp = Date;\n", wantIds: []string{noDateType}},
		{name: "a type argument", source: "export type Stamps = ReadonlyArray<Date>;\n",
			wantIds: []string{noDateType}},
		{name: "an array type", source: "export type Stamps = Date[];\n", wantIds: []string{noDateType}},
		{name: "typeof Date", source: "export type Maker = typeof Date;\n", wantIds: []string{noDateType}},
		{name: "a parameter's type and its read", source: "export function stamp(day: Date): number {\n" +
			"    return day.getTime();\n}\n", wantIds: []string{noDateType, noDateHeld}},
		{name: "typeof a Date-typed name, read nowhere", source: "export function same(day: Date): typeof day {\n" +
			"    return day;\n}\n", wantIds: []string{noDateType, noDateHeld}},
		{name: "new Date with no argument", source: "export const made = new Date();\n",
			wantIds: []string{noDateValue}},
		{name: "new Date with an argument", source: "export const made = new Date(0);\n",
			wantIds: []string{noDateValue}},
		{name: "new Date through globalThis", source: "export const made = new globalThis.Date(0);\n",
			wantIds: []string{noDateValue}},
		{name: "Date.now", source: "export const now = Date.now();\n", wantIds: []string{noDateValue}},
		{name: "Date.parse", source: "export const read = Date.parse('2026-01-16T09:00:00Z');\n",
			wantIds: []string{noDateValue}},
		{name: "Date.UTC", source: "export const read = Date.UTC(2026, 0, 16);\n", wantIds: []string{noDateValue}},
		{name: "instanceof Date", source: "export function isDate(value: unknown): boolean {\n" +
			"    return value instanceof Date;\n}\n", wantIds: []string{noDateValue}},
		{name: "extends Date", source: "export class Stamp extends Date {}\n", wantIds: []string{noDateValue}},
		{name: "Date handed on as a value", source: "export const makers = [Date];\n",
			wantIds: []string{noDateValue}},
		{name: "Date as a shorthand property", source: "export const makers = { Date };\n",
			wantIds: []string{noDateValue}},
		{name: "a local class named Date", source: "class Date {\n    readonly at = 0;\n}\n" +
			"export const made = new Date();\nexport type Made = Date;\n"},
		{name: "a local type named Date", source: "type Date = string;\nexport const day: Date = '2026-01-16';\n"},
		{name: "a property named Date", source: "export const kinds = { Date: 'Date' };\n" +
			"export const kind = kinds.Date;\n"},
	})
}

// TestCorrectnessNoDateReportsEveryDateHeld: every expression that makes a Date-typed value is a use, whether the Date
// came from a library's member, element, callback, promise, tagged template or a class extending Date, or through a
// generic function of ours, and a choice between values is reported at each value it chooses.
func TestCorrectnessNoDateReportsEveryDateHeld(test *testing.T) {
	test.Parallel()
	runNoDateCases(test, []noDateCase{
		{name: "a library's member", source: "export const uploadedAt = readUpload().uploaded;\n",
			wantIds: []string{noDateHeld}},
		{name: "a library's member that may be null", source: "export const removedAt = readUpload().removed;\n",
			wantIds: []string{noDateHeld}},
		{name: "a library's Date read on", source: "export const year = readUpload().uploaded.getUTCFullYear();\n",
			wantIds: []string{noDateHeld}},
		{name: "a library's element", source: "export const first = readDays()[0];\n",
			wantIds: []string{noDateHeld}},
		{name: "a library's callback argument", source: "onPick((day) => {\n    void day;\n});\n",
			wantIds: []string{noDateHeld}},
		{name: "a library's promise awaited", source: "export async function day(): Promise<number> {\n" +
			"    return (await fetchDay()).getTime();\n}\n", wantIds: []string{noDateHeld}},
		{name: "a library's tagged template", source: "export const day = dayOf`today`;\n",
			wantIds: []string{noDateHeld}},
		{name: "a library's class extending Date", source: "export const moment = readMoment();\n",
			wantIds: []string{noDateHeld}},
		{name: "a library's Date through a generic function of ours",
			source: "function first<Value>(values: readonly Value[]): Value | undefined {\n" +
				"    return values[0];\n}\nexport const day = first(readDays());\n",
			wantIds: []string{noDateHeld}},
		{name: "a choice between Dates", source: "export const day = flag ? readUpload().uploaded : " +
			"readUpload().uploaded;\n", wantIds: []string{noDateHeld, noDateHeld}},
		{name: "a Date or another", source: "export const day = readUpload().removed ?? readUpload().uploaded;\n",
			wantIds: []string{noDateHeld, noDateHeld}},
		{name: "a destructured Date given as a shorthand property",
			source: "export function wrap(): object {\n    const { uploaded } = readUpload();\n" +
				"    return { uploaded };\n}\n", wantIds: []string{noDateHeld}},
		{name: "a library's Date handed to another library",
			source:  "export const label = formatDay(readUpload().uploaded);\n",
			wantIds: []string{noDateHeld}},
		{name: "a value that is no Date", source: "export const name = readUpload().name;\n" +
			"export const upload = readUpload();\nexport const days = readDays();\n"},
	})
}

// TestCorrectnessNoDateLeavesTheEdgeIn: a Date is left alone as the direct argument of Instant.fromDate, inside
// parentheses or a non-null assertion at most, and anywhere else, inside a choice, given to a member taken out under
// another name, or given to a look-alike of another module, it is held.
func TestCorrectnessNoDateLeavesTheEdgeIn(test *testing.T) {
	test.Parallel()
	runNoDateCases(test, []noDateCase{
		{name: "a library's member", source: "export const uploadedAt = Instant.fromDate(readUpload().uploaded);\n"},
		{name: "in parentheses and asserted", source: "export const removedAt = " +
			"Instant.fromDate((readUpload().removed!));\n"},
		{name: "a library's callback argument", source: "onPick((day) => {\n    void Instant.fromDate(day);\n});\n"},
		{name: "a library's promise awaited", source: "export async function day(): Promise<InstantType> {\n" +
			"    return Instant.fromDate(await fetchDay());\n}\n"},
		{name: "a choice given to fromDate", source: "export const day = Instant.fromDate(flag ? " +
			"readUpload().uploaded : readUpload().uploaded);\n", wantIds: []string{noDateHeld, noDateHeld}},
		{name: "fromDate taken out under its name", source: "const { fromDate } = Instant;\n" +
			"export const day = fromDate(readUpload().uploaded);\n", wantIds: []string{noDateHeld}},
		{name: "a look-alike fromDate", source: "export const day = Converter.fromDate(readUpload().uploaded);\n",
			wantIds: []string{noDateHeld}},
	})
}

// TestCorrectnessNoDateLeavesTheEdgeOut: Instant.toDate's Date is left alone given straight to a library's slot typed
// Date: a parameter of the default library's or an installed package's, a rest one, a class's constructor's, an object
// literal's property, a JSX prop. Anywhere else it is kept: bound, returned, read on, given to a slot the library
// types by its own type parameter or as unknown, to a declaration file of the product's own, or to Date itself.
func TestCorrectnessNoDateLeavesTheEdgeOut(test *testing.T) {
	test.Parallel()
	runNoDateCases(test, []noDateCase{
		{name: "the default library's parameter", source: "export const label = " +
			"new Intl.DateTimeFormat('en').format(Instant.toDate(at));\n"},
		{name: "a package's parameter", source: "export const label = formatDay(Instant.toDate(at));\n"},
		{name: "in parentheses", source: "export const label = formatDay((Instant.toDate(at)));\n"},
		{name: "a package's rest parameter", source: "scheduleAll(Instant.toDate(at), Instant.toDate(later));\n"},
		{name: "a package's constructor", source: "export const picker = new Picker(Instant.toDate(at));\n"},
		{name: "a package's property", source: "setCookie('session', { expires: Instant.toDate(at) });\n"},
		{name: "a package's JSX prop", subject: noDateViewSubject,
			source: "export const picker = <DayPicker selected={Instant.toDate(at)} />;\n"},
		{name: "bound to our variable", source: "export const day = Instant.toDate(at);\n",
			wantIds: []string{noDateToDateKept}},
		{name: "returned from our function", source: "export function day(): Date {\n" +
			"    return Instant.toDate(at);\n}\n", wantIds: []string{noDateType, noDateToDateKept}},
		{name: "read on", source: "export const milliseconds = Instant.toDate(at).getTime();\n",
			wantIds: []string{noDateToDateKept}},
		{name: "a package's generic parameter", source: "export const day = keep(Instant.toDate(at));\n",
			wantIds: []string{noDateHeld, noDateToDateKept}},
		{name: "a package's generic property", source: "export const day = keepIn({ value: Instant.toDate(at) });\n",
			wantIds: []string{noDateHeld, noDateToDateKept}},
		{name: "a package's generic JSX prop", subject: noDateViewSubject,
			source:  "export const labeled = <Labeled value={Instant.toDate(at)} />;\n",
			wantIds: []string{noDateToDateKept}},
		{name: "a package's parameter typed unknown", source: "log(Instant.toDate(at));\n",
			wantIds: []string{noDateToDateKept}},
		{name: "our own declaration file", source: "export const label = formatOurDay(Instant.toDate(at));\n",
			wantIds: []string{noDateToDateKept}},
		{name: "Date itself", source: "export const copy = new Date(Instant.toDate(at));\n",
			wantIds: []string{noDateValue, noDateToDateKept}},
		{name: "a look-alike toDate", source: "export const label = formatDay(Converter.toDate(0));\n",
			wantIds: []string{noDateHeld}},
	})
}

// TestCorrectnessNoDateNamesTheMembers: each message names what to hold or call instead, and Instant's module.
func TestCorrectnessNoDateNamesTheMembers(test *testing.T) {
	test.Parallel()
	source := noDateHeader + "export function day(stamp: Date): unknown {\n" +
		"    return [new Date(), stamp, Instant.toDate(at)];\n}\n"
	result := rule_testing.RunTypedFiles(test, CorrectnessNoDate, noDateFiles(noDateSubject, source, nil),
		noDateSubject)
	rule_testing.ExpectFindings(test, result, noDateType, noDateValue, noDateHeld, noDateToDateKept)
	wants := [][]string{
		{"`InstantType`", "`Instant.fromDate(...)`", "`Instant.toDate(...)`", instantCapabilityModule},
		{"`Instant.fromDate(...)`", "`Instant.toDate(...)`", instantCapabilityModule},
		{"`Instant.fromDate(...)`", "`InstantType`", instantCapabilityModule},
		{"`Instant.toDate(...)`", "`InstantType`", instantCapabilityModule},
	}
	for index, parts := range wants {
		description := result.Diagnostics[index].Message.Description
		for _, part := range parts {
			if !strings.Contains(description, part) {
				test.Fatalf("the message %q doesn't name %q", description, part)
			}
		}
	}
}

// TestCorrectnessNoDateLeavesItsTwoHomes: Instant's module and Instant's own test are left alone, each found by the
// exact name the program's `paths` give its file, so a sibling of Instant's, another test of the time folder, the
// time folder's other modules and a folder named like nexus's that the alias doesn't reach are judged.
func TestCorrectnessNoDateLeavesItsTwoHomes(test *testing.T) {
	test.Parallel()
	made := "export const invalid = new Date(Number.NaN);\n"
	cases := []struct {
		name     string
		subject  string
		source   string
		reported bool
	}{
		{"Instant's module", instantCapabilityFile, noDateInstantFixture + made, false},
		{"Instant's own test", "libraries/nexus/source/time/tests/Instant.Test.ts", made, false},
		{"a sibling of Instant's", "libraries/nexus/source/time/InstantHelpers.ts", made, true},
		{"another test of the time folder", "libraries/nexus/source/time/tests/InstantOther.Test.ts", made, true},
		{"a test of Instant beside it", "libraries/nexus/source/time/Instant.Test.ts", made, true},
		{"another module of the time folder", "libraries/nexus/source/time/Cron.ts", made, true},
		{"a folder named like nexus's the alias doesn't reach", "vendor/libraries/nexus/source/time/Instant.ts",
			made, true},
	}
	for _, homeCase := range cases {
		test.Run(homeCase.name, func(test *testing.T) {
			test.Parallel()
			files := noDateFiles(homeCase.subject, homeCase.source, nil)
			result := rule_testing.RunTypedFiles(test, CorrectnessNoDate, files, homeCase.subject)
			if homeCase.reported {
				rule_testing.ExpectFindings(test, result, noDateValue)
				return
			}
			rule_testing.ExpectClean(test, result)
		})
	}

	selfMapped := strings.Replace(noDateTsconfig, `"./libraries/nexus/*"`, `"./*"`, 1)
	selfFiles := func(subject string) map[string]string {
		return map[string]string{
			"tsconfig.json":          selfMapped,
			"source/time/Instant.ts": noDateInstantFixture,
			subject:                  made,
		}
	}
	home := rule_testing.RunTypedFiles(test, CorrectnessNoDate, selfFiles("source/time/tests/Instant.Test.ts"),
		"source/time/tests/Instant.Test.ts")
	rule_testing.ExpectClean(test, home)
	outside := rule_testing.RunTypedFiles(test, CorrectnessNoDate, selfFiles("source/time/Cron.ts"),
		"source/time/Cron.ts")
	rule_testing.ExpectFindings(test, outside, noDateValue)
}

// noDateRandomCapability is a second capability of nexus's, defined with its adapter interface as Clock's is.
const noDateRandomCapability = `
import { defineCapability } from '../capabilities/Capability';
export interface RandomAdapterInterface {
    readonly next: () => number;
}
const randoms = defineCapability<RandomAdapterInterface>('Random', () => ({ next: () => 0 }));
export function currentRandomAdapter(): RandomAdapterInterface {
    return randoms.currentAdapter();
}
`

// TestCorrectnessNoDateLeavesTheClocksWallClockRead: in the clock's adapter, a nexus file exporting what fills Clock's
// capability adapter interface, the platform's wall-clock read is the clock's own edge, `Date.now()` and `new Date()`
// given no argument, bare, through `globalThis` or in parentheses. Every other Date there is judged: a field typed
// Date in a manual adapter, a `new Date(value)`, `Date.parse` or Date handed on in the native one. A file only named
// like an adapter, one filling another capability's interface, one filling an interface named like Clock's that no
// capability defines, and the adapter's own test have no edge at all.
func TestCorrectnessNoDateLeavesTheClocksWallClockRead(test *testing.T) {
	test.Parallel()
	nexusImport := "import type { ClockAdapterInterface } from '@nexus/source/time/Clock';\n"
	nativeWith := func(read string) string {
		return nexusImport + "export const ClockNativeAdapter: ClockAdapterInterface = {\n" +
			"    nowInMilliseconds: () => " + read + ",\n};\n"
	}
	cases := []struct {
		name    string
		subject string
		source  string
		wantIds []string
	}{
		{name: "nexus's ClockNativeAdapter reading Date.now()", subject: clockNativeAdapterFile,
			source: clockNativeAdapter},
		{name: "the native adapter reading new Date()", subject: clockNativeAdapterFile,
			source: nativeWith("new Date().getTime()")},
		{name: "the native adapter reading through globalThis and parentheses", subject: clockNativeAdapterFile,
			source: nativeWith("globalThis.Date.now() + (Date).now() + new (globalThis.Date)().getTime()")},
		{name: "a class implementing Clock's interface reading new Date()",
			subject: "libraries/nexus/source/time/clock/ClockWall.ts",
			source: nexusImport + "export class ClockWallAdapter implements ClockAdapterInterface {\n" +
				"    readonly nowInMilliseconds = (): number => new Date().getTime();\n}\n"},
		{name: "a manual adapter's Date field", subject: "libraries/nexus/source/time/clock/ClockManualAdapter.ts",
			source: nexusImport + "export class ClockManualAdapter implements ClockAdapterInterface {\n" +
				"    private current: Date | undefined;\n" +
				"    readonly nowInMilliseconds = (): number => 0;\n}\n",
			wantIds: []string{noDateType}},
		{name: "the native adapter making a Date from a value", subject: clockNativeAdapterFile,
			source: nativeWith("new Date(0).getTime()"), wantIds: []string{noDateValue}},
		{name: "the native adapter parsing text", subject: clockNativeAdapterFile,
			source: nativeWith("Date.parse('2026-01-16T09:00:00Z')"), wantIds: []string{noDateValue}},
		{name: "the native adapter handing Date on", subject: clockNativeAdapterFile,
			source: nativeWith("[Date].length"), wantIds: []string{noDateValue}},
		{name: "a nexus file named FooAdapter that implements nothing",
			subject: "libraries/nexus/source/time/FooAdapter.ts",
			source:  "export function stamp(): number {\n    return Date.now();\n}\n", wantIds: []string{noDateValue}},
		{name: "another capability's adapter", subject: "libraries/nexus/source/random/RandomNativeAdapter.ts",
			source: "import type { RandomAdapterInterface } from '@nexus/source/random/Random';\n" +
				"export const RandomNativeAdapter: RandomAdapterInterface = {\n    next: () => Date.now(),\n};\n",
			wantIds: []string{noDateValue}},
		{name: "an interface named like Clock's that no capability defines",
			subject: "libraries/nexus/source/time/clock/ClockDriftAdapter.ts",
			source: "import type { ClockDriftAdapterInterface } from '@nexus/source/time/Clock';\n" +
				"export const ClockDriftAdapter: ClockDriftAdapterInterface = {\n" +
				"    driftInMilliseconds: () => Date.now(),\n};\n", wantIds: []string{noDateValue}},
		{name: "the adapter's own test", subject: "libraries/nexus/source/time/clock/ClockNativeAdapter.Test.ts",
			source: "import { ClockNativeAdapter } from './ClockNativeAdapter';\n" +
				"export function drift(): number {\n    return ClockNativeAdapter.nowInMilliseconds() - Date.now();\n}\n",
			wantIds: []string{noDateValue}},
	}
	for _, adapterCase := range cases {
		test.Run(adapterCase.name, func(test *testing.T) {
			test.Parallel()
			files := noDateFiles(adapterCase.subject, adapterCase.source, map[string]string{
				"libraries/nexus/source/capabilities/Capability.ts": clockCapability,
				clockCapabilityFile:                       clockAdapterInterface,
				"libraries/nexus/source/random/Random.ts": noDateRandomCapability,
				clockNativeAdapterFile:                    clockNativeAdapter,
			})
			result := rule_testing.RunTypedFiles(test, CorrectnessNoDate, files, adapterCase.subject)
			if len(adapterCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, adapterCase.wantIds...)
		})
	}
}

// TestCorrectnessNoDateJudgesAnyProgramWithInstant: a program whose Instant module exports `Instant` as a value and
// `InstantType` as a type is judged whatever Instant's members are named, an Instant without fromDate, without toDate
// or with only a member named somethingElse among them. One with no Instant module, a module that exports no
// InstantType or exports it as a value alone, an Instant that is a type alone, or an Instant from before the redo,
// which exports no InstantType, reads nothing.
func TestCorrectnessNoDateJudgesAnyProgramWithInstant(test *testing.T) {
	test.Parallel()
	source := "export const made = new Date(0);\nexport type Stamp = Date;\n"
	cases := []struct {
		name    string
		instant string
		wantIds []string
	}{
		{"today's Instant", noDateInstantFixture, []string{noDateValue, noDateType}},
		{"an Instant without fromDate", strings.Replace(noDateInstantFixture,
			"readonly fromDate: (date: Date) => InstantType;", "", 1), []string{noDateValue, noDateType}},
		{"an Instant without toDate", strings.Replace(noDateInstantFixture,
			"readonly toDate: (instant: InstantType) => Date;", "", 1), []string{noDateValue, noDateType}},
		{"an Instant whose one member is somethingElse", instantElsewhereFixture, []string{noDateValue, noDateType}},
		{"no Instant mapped", "", nil},
		{"no InstantType", strings.ReplaceAll(strings.Replace(noDateInstantFixture,
			"export type InstantType", "type InstantType", 1), "InstantType", "HeldType"), nil},
		{"InstantType as a value alone", strings.ReplaceAll(strings.Replace(noDateInstantFixture,
			"export type InstantType", "type HeldType", 1), "InstantType", "HeldType") +
			"export const InstantType = 1;\n", nil},
		{"an Instant that is a type alone", strings.Replace(noDateInstantFixture,
			"export declare const Instant: InstantInterface;", "export type Instant = InstantInterface;", 1), nil},
		{"an Instant from before the redo", instantCapabilityFixture, nil},
	}
	for _, programCase := range cases {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := noDateFiles(noDateSubject, source, nil)
			if programCase.instant == "" {
				delete(files, instantCapabilityFile)
			} else {
				files[instantCapabilityFile] = programCase.instant
			}
			result := rule_testing.RunTypedFiles(test, CorrectnessNoDate, files, noDateSubject)
			if len(programCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, programCase.wantIds...)
		})
	}
}

// noDateMembersElsewhereFixture is an Instant module whose `InstantDates` carries both members, with Instant's type
// written in as instantType, so a call of InstantDates' member resolves into Instant's module whether Instant has that
// member or not.
func noDateMembersElsewhereFixture(instantType string) string {
	return "declare const instantBrand: unique symbol;\n" +
		"export type InstantType = bigint & { readonly [instantBrand]: true };\n" +
		"export interface InstantDatesInterface {\n    readonly fromDate: (date: Date) => InstantType;\n" +
		"    readonly toDate: (instant: InstantType) => Date;\n}\n" +
		"export declare const InstantDates: InstantDatesInterface;\n" +
		"export declare const Instant: " + instantType + ";\n"
}

// TestCorrectnessNoDateHasNoEdgeWhereInstantLacksItsMember: an edge is Instant's member, so where the program's Instant
// has no fromDate, a library's Date given to a fromDate declared elsewhere in Instant's module is held, and where it
// has no toDate, a toDate's Date given to a library is held, each counted under a note naming the missing member. The
// same calls in a program whose Instant has the member are edges, and read nothing.
func TestCorrectnessNoDateHasNoEdgeWhereInstantLacksItsMember(test *testing.T) {
	test.Parallel()
	importDates := "import { InstantDates } from '@nexus/source/time/Instant';\n"
	cases := []struct {
		name     string
		source   string
		instant  string
		wantNote string
	}{
		{"a library's Date into a fromDate Instant lacks",
			importDates + "export const uploadedAt = InstantDates.fromDate(readUpload().uploaded);\n",
			"{ readonly toDate: (instant: InstantType) => Date }", "no edge: Instant has no fromDate"},
		{"a library's Date into a fromDate Instant has",
			importDates + "export const uploadedAt = InstantDates.fromDate(readUpload().uploaded);\n",
			"InstantDatesInterface", ""},
		{"a toDate Instant lacks given to a library",
			importDates + "export const label = formatDay(InstantDates.toDate(at));\n",
			"{ readonly fromDate: (date: Date) => InstantType }", "no edge: Instant has no toDate"},
		{"a toDate Instant has given to a library",
			importDates + "export const label = formatDay(InstantDates.toDate(at));\n",
			"InstantDatesInterface", ""},
	}
	for _, edgeCase := range cases {
		test.Run(edgeCase.name, func(test *testing.T) {
			test.Parallel()
			files := noDateFiles(noDateSubject, noDateHeader+edgeCase.source, map[string]string{
				instantCapabilityFile: noDateMembersElsewhereFixture(edgeCase.instant),
			})
			result := rule_testing.RunTypedFiles(test, CorrectnessNoDate, files, noDateSubject)
			if edgeCase.wantNote == "" {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, noDateHeld)
			if result.Notes[edgeCase.wantNote] != 1 {
				test.Fatalf("want the note %q once, got notes %v", edgeCase.wantNote, result.Notes)
			}
		})
	}
}

// noDateClassFiles is noDateFiles with a shape's nexus in place of the bigint one.
func noDateClassFiles(shape timeClassShape, subject string, source string) map[string]string {
	files := noDateFiles(subject, source, nil)
	delete(files, instantCapabilityFile)
	for name, contents := range shape.files {
		files[name] = contents
	}
	files[subject] = source
	return files
}

// noDateClassHeader is noDateHeader's imports and values with Instant the class, from the module the shape has it in.
func noDateClassHeader(shape timeClassShape) string {
	return "import { Instant } from '" + shape.module + "';\n" +
		"import { formatDay, readUpload } from 'calendarish';\n" +
		"declare const at: Instant;\nexport const used = [Instant, formatDay, readUpload, at];\n"
}

// TestCorrectnessNoDateJudgesTheInstantClass: on every shape of nexus with the class, each use of Date is reported, a
// library's Date given to `Instant.fromDate` and an `instant.toDate()` given to a library are edges, one kept is
// reported, and the class's own member is looked for on the instant. Where the class has no `toDate`, no message names
// one, and each that said how a Date leaves says Instant makes none.
func TestCorrectnessNoDateJudgesTheInstantClass(test *testing.T) {
	test.Parallel()
	saysNone := map[string]string{noDateType: "where one arrives, and nowhere else.",
		noDateValue: ", and Instant makes no Date.", noDateHeld: "; Instant makes no Date from it."}
	for _, shape := range timeClassShapes() {
		for _, classCase := range []noDateCase{
			{name: "Date as a type and a value",
				source:  "export type Stamp = Date;\nexport const made = new Date(0);\n",
				wantIds: []string{noDateType, noDateValue}},
			{name: "a library's Date held", source: "export const day = readUpload().uploaded;\n",
				wantIds: []string{noDateHeld}},
			{name: "a library's Date taken in",
				source: "export const uploadedAt = Instant.fromDate(readUpload().uploaded);\n"},
			{name: "an instant's Date given to a library", source: "export const label = formatDay(at.toDate());\n"},
			{name: "an instant's Date kept", source: "export const day = at.toDate();\n",
				wantIds: []string{noDateToDateKept}},
			{name: "a look-alike toDate given to a library",
				source: "class Own {\n    toDate(): ReturnType<typeof at.toDate> {\n" +
					"        throw new Error('none');\n    }\n}\nexport const label = formatDay(new Own().toDate());\n",
				wantIds: []string{noDateHeld}},
		} {
			if shape.makesNoDate && strings.Contains(classCase.source, "toDate") {
				continue
			}
			test.Run(shape.name+"/"+classCase.name, func(test *testing.T) {
				test.Parallel()
				files := noDateClassFiles(shape, noDateSubject, noDateClassHeader(shape)+classCase.source)
				result := rule_testing.RunTypedFiles(test, CorrectnessNoDate, files, noDateSubject)
				if len(classCase.wantIds) == 0 {
					rule_testing.ExpectClean(test, result)
					return
				}
				rule_testing.ExpectFindings(test, result, classCase.wantIds...)
				for _, diagnostic := range result.Diagnostics {
					wayOut, neverSays := "`instant.toDate()`", "Instant.toDate"
					if shape.makesNoDate {
						wayOut, neverSays = saysNone[diagnostic.Message.Id], "toDate"
					}
					expectMessage(test, diagnostic.Message.Description,
						[]string{"`Instant`", wayOut, "'" + shape.module + "'"}, []string{"InstantType", neverSays})
				}
			})
		}
	}
}

// TestCorrectnessNoDateKeepsTheFunctionsEdges: beside the class, nexus's functions at `@nexus/source/time/Instant` are
// still the way in and out for a file that calls them.
func TestCorrectnessNoDateKeepsTheFunctionsEdges(test *testing.T) {
	test.Parallel()
	shape := timeClassShapes()[0]
	shape.module = instantCapabilityModule
	source := "import { Instant, type InstantType } from '@nexus/source/time/Instant';\n" +
		"import { formatDay, readUpload } from 'calendarish';\n" +
		"export const uploadedAt: InstantType = Instant.fromDate(readUpload().uploaded);\n" +
		"export const label = formatDay(Instant.toDate(uploadedAt));\n"
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, CorrectnessNoDate,
		noDateClassFiles(shape, noDateSubject, source), noDateSubject))
}

// TestCorrectnessNoDateLeavesTheClassesHomes: each module the class may live in and each one's own test are left alone
// on every shape of nexus, and a file beside them is judged.
func TestCorrectnessNoDateLeavesTheClassesHomes(test *testing.T) {
	test.Parallel()
	made := "export const invalid = new Date(Number.NaN);\n"
	for _, shape := range timeClassShapes() {
		home := instantClassFile
		if shape.module == instantCapabilityModule {
			home = instantCapabilityFile
		}
		for _, homeCase := range []struct {
			subject  string
			source   string
			reported bool
		}{
			{home, instantClassFixture + made, false},
			{"libraries/nexus/source/time/value/tests/Instant.Test.ts", made, false},
			{"libraries/nexus/source/time/tests/Instant.Test.ts", made, false},
			{"libraries/nexus/source/time/value/InstantHelpers.ts", made, true},
			{"libraries/nexus/source/time/value/tests/InstantOther.Test.ts", made, true},
			{durationClassFile, durationClassFixture + made, true},
		} {
			test.Run(shape.name+"/"+homeCase.subject, func(test *testing.T) {
				test.Parallel()
				files := noDateClassFiles(shape, homeCase.subject, homeCase.source)
				result := rule_testing.RunTypedFiles(test, CorrectnessNoDate, files, homeCase.subject)
				if homeCase.reported {
					rule_testing.ExpectFindings(test, result, noDateValue)
					return
				}
				rule_testing.ExpectClean(test, result)
			})
		}
	}
}

// TestCorrectnessNoDateReadsNothingWithoutNexusTime: a program with no nexus time module holds no instant to put in a
// Date's place, whatever class of its own it calls Instant.
func TestCorrectnessNoDateReadsNothingWithoutNexusTime(test *testing.T) {
	test.Parallel()
	files := noDateFiles(noDateSubject, "import { Instant } from '../world/Instant';\n"+
		"export const made = [new Date(0), Instant.fromDate(new Date(0))];\nexport type Stamp = Date;\n",
		map[string]string{"source/world/Instant.ts": instantClassFixture})
	delete(files, instantCapabilityFile)
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, CorrectnessNoDate, files, noDateSubject))
}
