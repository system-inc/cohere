package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// instantSubject is the file each case judges, a module of the product.
const instantSubject = "source/orders/Orders.ts"

// instantCapabilityFile is where the fixture's `paths` map `@nexus/source/time/Instant`.
const instantCapabilityFile = "libraries/nexus/source/time/Instant.ts"

// instantTsconfig is a project that reaches nexus by its alias, as every Structure project does.
const instantTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts"]
}`

// instantCapabilityFixture stands in for nexus's Instant: the `Instant` object code calls, with each of its members,
// text as RFC 3339 date-time text the compiler can see, so a fixed program type-checks against the shapes it would in
// nexus. Its makers return a Date, so every rewrite keeps the type it had and is a fix; the shapes of nexus whose
// makers return an instant are instantFunctionsReturning and instantStaticMakersFixture. Each member is one line of the
// interface and one of the object, so instantFixtureWithout can take one away.
const instantCapabilityFixture = "type Rfc3339TimeOffsetType =\n" +
	"    'Z' | 'z' | `+${number}:${number}` | `-${number}:${number}`;\n" +
	"type Rfc3339DateTimeType =\n" +
	"    `${number}-${number}-${number}${'T' | 't'}${number}:${number}:${number}${Rfc3339TimeOffsetType}`;\n" + `
export interface ZonedDateTimeInterface {
    readonly year: number;
    readonly month: number;
    readonly day: number;
    readonly hour?: number;
    readonly timeZone: string;
}
export interface InstantInterface {
    readonly fromRfc3339DateTime: (rfc3339DateTime: Rfc3339DateTimeType) => Date;
    readonly fromMillisecondsSinceUnixEpoch: (milliseconds: number) => Date;
    readonly fromSecondsSinceUnixEpoch: (seconds: number | null | undefined) => Date | null;
    readonly toRfc3339DateTime: (date: Date) => Rfc3339DateTimeType;
    readonly toMillisecondsSinceUnixEpoch: (date: Date) => number;
    readonly toSecondsSinceUnixEpoch: (date: Date) => number;
    readonly fromZonedDateTime: (fields: ZonedDateTimeInterface) => Date;
    readonly parse: (value: string | number | null | undefined) => Date | null;
    readonly isRfc3339DateTime: (text: string) => boolean;
    readonly rfc3339DateTimeFrom: (text: string) => Rfc3339DateTimeType | undefined;
    readonly requireRfc3339DateTime: (text: string) => Rfc3339DateTimeType;
    readonly isIso8601DateText: (text: string) => boolean;
}
export const Instant: InstantInterface = {
    fromRfc3339DateTime: (rfc3339DateTime) => new Date(rfc3339DateTime),
    fromMillisecondsSinceUnixEpoch: (milliseconds) => new Date(milliseconds),
    fromSecondsSinceUnixEpoch: (seconds) => (seconds === null || seconds === undefined ? null : new Date(seconds)),
    toRfc3339DateTime: (date) => date.toISOString() as Rfc3339DateTimeType,
    toMillisecondsSinceUnixEpoch: (date) => date.getTime(),
    toSecondsSinceUnixEpoch: (date) => Math.floor(date.getTime() / 1000),
    fromZonedDateTime: (fields) => new Date(Date.UTC(fields.year, fields.month - 1, fields.day)),
    parse: (value) => (value === null || value === undefined ? null : new Date(value)),
    isRfc3339DateTime: (text) => text.length > 0,
    rfc3339DateTimeFrom: (text) => (text.length > 0 ? (text as Rfc3339DateTimeType) : undefined),
    requireRfc3339DateTime: (text) => text as Rfc3339DateTimeType,
    isIso8601DateText: (text) => text.length > 0,
};
`

// instantFixtureWithout is the fixture's Instant with member taken away, from its interface and its object alike.
func instantFixtureWithout(member string) string {
	kept := []string{}
	for _, line := range strings.Split(instantCapabilityFixture, "\n") {
		if !strings.Contains(line, " "+member+":") {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// instantFiles is the fixture's program with source as the subject at subject, and any other files a case adds.
func instantFiles(subject string, source string, others map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":       instantTsconfig,
		instantCapabilityFile: instantCapabilityFixture,
	}
	for name, contents := range others {
		files[name] = contents
	}
	files[subject] = source
	return files
}

// instantImport is the import a file that imported nothing gets for `Instant`, in its organized group.
const instantImport = "// Dependencies - Nexus\nimport { Instant } from '@nexus/source/time/Instant';\n\n"

// instantFixedCase is one Date made outside Instant that the rule reports and fixes, the expression before and after,
// in a file at subject.
type instantFixedCase struct {
	name    string
	subject string
	made    string
	fixed   string
}

// instantFixedCases are each making the rule fixes, each spelling of it, and each kind of file it judges: a module of
// the product, a test, a project's own `time` folder, and nexus's source outside its time folder.
func instantFixedCases() []instantFixedCase {
	return []instantFixedCase{
		{"text naming Z", instantSubject, "new Date('2026-01-16T09:00:00Z')",
			"Instant.fromRfc3339DateTime('2026-01-16T09:00:00Z')"},
		{"text naming an offset with a fraction", instantSubject, "new Date(\"2026-01-16T09:00:00.250-07:00\")",
			"Instant.fromRfc3339DateTime(\"2026-01-16T09:00:00.250-07:00\")"},
		{"a leap day", instantSubject, "new Date('2024-02-29T12:00:00Z')",
			"Instant.fromRfc3339DateTime('2024-02-29T12:00:00Z')"},
		{"milliseconds", instantSubject, "new Date(1736985600000)",
			"Instant.fromMillisecondsSinceUnixEpoch(1736985600000)"},
		{"milliseconds written with separators", instantSubject, "new Date(1_736_985_600_000)",
			"Instant.fromMillisecondsSinceUnixEpoch(1_736_985_600_000)"},
		{"zero", instantSubject, "new Date(0)", "Instant.fromMillisecondsSinceUnixEpoch(0)"},
		{"Date.UTC of four parts", instantSubject, "new Date(Date.UTC(2026, 0, 16, 9))",
			"Instant.fromRfc3339DateTime('2026-01-16T09:00:00.000Z')"},
		{"Date.UTC of two parts", instantSubject, "new Date(Date.UTC(2026, 11))",
			"Instant.fromRfc3339DateTime('2026-12-01T00:00:00.000Z')"},
		{"Date.UTC of seven parts on a leap day", instantSubject, "new Date(Date.UTC(2024, 1, 29, 23, 59, 59, 999))",
			"Instant.fromRfc3339DateTime('2024-02-29T23:59:59.999Z')"},
		{"Date.UTC in the year 100", instantSubject, "new Date(Date.UTC(100, 0, 1))",
			"Instant.fromRfc3339DateTime('0100-01-01T00:00:00.000Z')"},
		{"Date.UTC in parentheses", instantSubject, "new Date((Date.UTC(2026, 6, 4, 12, 30)))",
			"Instant.fromRfc3339DateTime('2026-07-04T12:30:00.000Z')"},
		{"Date.parse", instantSubject, "Date.parse('2026-01-16T09:00:00Z')",
			"Instant.toMillisecondsSinceUnixEpoch(Instant.fromRfc3339DateTime('2026-01-16T09:00:00Z'))"},
		{"Date.parse of text in parentheses", instantSubject, "Date.parse(('2026-01-16T09:00:00Z'))",
			"Instant.toMillisecondsSinceUnixEpoch(Instant.fromRfc3339DateTime(('2026-01-16T09:00:00Z')))"},
		{"globalThis.Date", instantSubject, "new globalThis.Date('2026-01-16T09:00:00Z')",
			"Instant.fromRfc3339DateTime('2026-01-16T09:00:00Z')"},
		{"globalThis.Date.parse", instantSubject, "globalThis.Date.parse('2026-01-16T09:00:00+05:30')",
			"Instant.toMillisecondsSinceUnixEpoch(Instant.fromRfc3339DateTime('2026-01-16T09:00:00+05:30'))"},
		{"a test", "source/orders/Orders.Test.ts", "new Date(0)", "Instant.fromMillisecondsSinceUnixEpoch(0)"},
		{"a project's own time folder", "source/time/Times.ts", "new Date(0)",
			"Instant.fromMillisecondsSinceUnixEpoch(0)"},
		{"nexus's source outside its time folder", "libraries/nexus/source/schema/DateSchema.ts", "new Date(0)",
			"Instant.fromMillisecondsSinceUnixEpoch(0)"},
		{"a nexus folder whose name begins with time", "libraries/nexus/source/timer/Stopwatch.ts", "new Date(1)",
			"Instant.fromMillisecondsSinceUnixEpoch(1)"},
		{"a nexus folder named time and more", "libraries/nexus/source/time-zone/Zones.ts", "new Date(1)",
			"Instant.fromMillisecondsSinceUnixEpoch(1)"},
	}
}

// TestCorrectnessRequireInstantFixesEachExactMaking is the positive baseline: on an Instant whose makers return a Date,
// every making the rule rewrites is reported, fixed to the same instant through Instant with the import written above
// it, and the fixed program type-checks. The fix is read through the fix pass rather than ExpectFixedSource, which
// would offer the case as the rule's published example, though nexus's own makers return an Instant.
func TestCorrectnessRequireInstantFixesEachExactMaking(test *testing.T) {
	test.Parallel()
	for _, fixedCase := range instantFixedCases() {
		test.Run(fixedCase.name, func(test *testing.T) {
			test.Parallel()
			source := "export const madeAt = " + fixedCase.made + ";\n"
			files := instantFiles(fixedCase.subject, source, nil)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireInstant, files, fixedCase.subject)
			rule_testing.ExpectFindings(test, result, "instant")
			want := instantImport + "export const madeAt = " + fixedCase.fixed + ";\n"
			fixed := fixedThroughTheFixPass(test, CorrectnessRequireInstant, files, fixedCase.subject)
			if fixed != want {
				test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, want)
			}
			expectFixedProgramTypeChecks(test, files, fixedCase.subject, want)
		})
	}
}

// TestCorrectnessRequireInstantWritesTheImportOnce: each finding carries the import with its rewrite, the fix pass
// applies the first, and the rest land with none of their own, so the import is written once, and a file that
// imports `Instant` already gets the rewrite alone.
func TestCorrectnessRequireInstantWritesTheImportOnce(test *testing.T) {
	test.Parallel()
	source := "export const made = [new Date(0), Date.parse('2026-01-16T09:00:00Z'), " +
		"new Date(Date.UTC(2026, 0, 16))];\n"
	files := instantFiles(instantSubject, source, nil)
	want := instantImport + "export const made = [Instant.fromMillisecondsSinceUnixEpoch(0), " +
		"Instant.toMillisecondsSinceUnixEpoch(Instant.fromRfc3339DateTime('2026-01-16T09:00:00Z')), " +
		"Instant.fromRfc3339DateTime('2026-01-16T00:00:00.000Z')];\n"
	fixed := fixedThroughTheFixPass(test, CorrectnessRequireInstant, files, instantSubject)
	if fixed != want {
		test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, want)
	}
	expectFixedProgramTypeChecks(test, files, instantSubject, want)

	inScope := instantImport + "export const made = [Instant.fromMillisecondsSinceUnixEpoch(0), new Date(1)];\n"
	inScopeFiles := instantFiles(instantSubject, inScope, nil)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireInstant, inScopeFiles, instantSubject)
	rule_testing.ExpectFindings(test, result, "instant")
	rule_testing.ExpectFixedSource(test, result, instantImport+"export const made = "+
		"[Instant.fromMillisecondsSinceUnixEpoch(0), Instant.fromMillisecondsSinceUnixEpoch(1)];\n")
}

// instantOwnGlobalsTsconfig is a project with no default library, whose globals are its own declaration file's.
var instantOwnGlobalsTsconfig = strings.Replace(instantTsconfig, `"lib": ["ES2022"],`, `"noLib": true,`, 1)

// instantOwnGlobals declares, in the project's own declaration file, the globals the compiler needs and a `Date`, a
// `NaN`, an `Infinity` and a `Number` of the default library's shape, none of them the default library's.
const instantOwnGlobals = `interface Array<T> { length: number; [index: number]: T; }
interface Boolean {}
interface CallableFunction {}
interface Function {}
interface IArguments {}
interface NewableFunction {}
interface Object {}
interface RegExp {}
interface String {}
interface Number {}
interface NumberConstructor { readonly NaN: number; }
declare var Number: NumberConstructor;
interface Date { getTime(): number; }
interface DateConstructor { new (value: number): Date; }
declare var Date: DateConstructor;
declare var NaN: number;
declare var Infinity: number;
`

// instantOwnGlobalsFiles are the files that make a program's globals its own instead of the default library's.
var instantOwnGlobalsFiles = map[string]string{
	"tsconfig.json":       instantOwnGlobalsTsconfig,
	"source/globals.d.ts": instantOwnGlobals,
}

// instantUnfixedCase is one making the rule reports with no fix, in a file at subject, under the note that says why
// where there is one.
type instantUnfixedCase struct {
	name     string
	source   string
	others   map[string]string
	wantIds  []string
	wantNote string
}

// instantUnfixedCases are the makings the rule reports with no fix: a value computed at run time or the parts of a
// wall-clock time, which are the caller's choice, and each literal whose rewrite would not be the same instant.
func instantUnfixedCases() []instantUnfixedCase {
	return []instantUnfixedCase{
		{name: "a value computed at run time",
			source:  "export function expiry(milliseconds: number): Date {\n    return new Date(milliseconds);\n}\n",
			wantIds: []string{"instant"}},
		{name: "the parts of a wall-clock time in the host's zone",
			source: "export const local = new Date(2026, 0, 16);\n", wantIds: []string{"instant"}},
		{name: "a local named NaN", source: "const NaN = 0;\nexport const made = new Date(NaN);\n",
			wantIds: []string{"instant"}},
		{name: "a parameter named NaN",
			source:  "export function made(NaN: number): Date {\n    return new Date(NaN);\n}\n",
			wantIds: []string{"instant"}},
		{name: "a local named Infinity", source: "const Infinity = 0;\nexport const made = new Date(-Infinity);\n",
			wantIds: []string{"instant"}},
		{name: "a NaN imported from a declaration file",
			source:  "import { NaN } from './Numbers';\nexport const made = new Date(NaN);\n",
			others:  map[string]string{"source/orders/Numbers.d.ts": "export declare const NaN: number;\n"},
			wantIds: []string{"instant"}},
		{name: "an Infinity imported from a declaration file",
			source:  "import { Infinity } from './Numbers';\nexport const made = new Date(Infinity);\n",
			others:  map[string]string{"source/orders/Numbers.d.ts": "export declare const Infinity: number;\n"},
			wantIds: []string{"instant"}},
		{name: "a global NaN no default library declares", source: "export const made = new Date(NaN);\n",
			others: instantOwnGlobalsFiles, wantIds: []string{"instant"}},
		{name: "a global Infinity no default library declares", source: "export const made = new Date(Infinity);\n",
			others: instantOwnGlobalsFiles, wantIds: []string{"instant"}},
		{name: "a Number.NaN no default library declares", source: "export const made = new Date(Number.NaN);\n",
			others: instantOwnGlobalsFiles, wantIds: []string{"instant"}},
		{name: "NaN off a Number declared here",
			source:  "const Number = { NaN: 0 };\nexport const made = new Date(Number.NaN);\n",
			wantIds: []string{"instant"}},
		{name: "NaN given with a second argument", source: "export const made = new Date(Number.NaN, 1);\n",
			wantIds: []string{"instant"}},
		{name: "a Date copied", source: "export function copy(date: Date): Date {\n    return new Date(date);\n}\n",
			wantIds: []string{"instant"}},
		{name: "text with no zone", source: "export const local = new Date('2026-01-16T09:00:00');\n",
			wantIds: []string{"instant"}, wantNote: "no fix: text that isn't RFC 3339 naming its zone"},
		{name: "a date alone", source: "export const day = new Date('2026-01-16');\n",
			wantIds: []string{"instant"}, wantNote: "no fix: text that isn't RFC 3339 naming its zone"},
		{name: "a lowercase zone", source: "export const day = new Date('2026-01-16t09:00:00z');\n",
			wantIds: []string{"instant"}, wantNote: "no fix: text that isn't RFC 3339 naming its zone"},
		{name: "a day its month doesn't have", source: "export const day = new Date('2026-02-29T09:00:00Z');\n",
			wantIds: []string{"instant"}, wantNote: "no fix: text that isn't RFC 3339 naming its zone"},
		{name: "a leap second", source: "export const day = new Date('2026-06-30T23:59:60Z');\n",
			wantIds: []string{"instant"}, wantNote: "no fix: text that isn't RFC 3339 naming its zone"},
		{name: "text that is no date", source: "export const invalid = new Date('not a date');\n",
			wantIds: []string{"instant"}, wantNote: "no fix: text that isn't RFC 3339 naming its zone"},
		{name: "a number past the largest", source: "export const never = new Date(1e400);\n",
			wantIds: []string{"instant"}, wantNote: "no fix: a number that names no instant"},
		{name: "Date.parse of a value", source: "export function read(text: string): number {\n" +
			"    return Date.parse(text);\n}\n", wantIds: []string{"instant"}},
		{name: "Date.parse of text with no zone", source: "export const read = Date.parse('2026-01-16');\n",
			wantIds: []string{"instant"}, wantNote: "no fix: text that isn't RFC 3339 naming its zone"},
		{name: "text where Instant has no fromRfc3339DateTime",
			source:  "export const made = new Date('2026-01-16T09:00:00Z');\n",
			others:  map[string]string{instantCapabilityFile: instantFixtureWithout("fromRfc3339DateTime")},
			wantIds: []string{"instant"}, wantNote: "no fix: Instant has no fromRfc3339DateTime"},
		{name: "milliseconds where Instant has no fromMillisecondsSinceUnixEpoch",
			source: "export const made = new Date(0);\n",
			others: map[string]string{
				instantCapabilityFile: instantFixtureWithout("fromMillisecondsSinceUnixEpoch"),
			},
			wantIds: []string{"instant"}, wantNote: "no fix: Instant has no fromMillisecondsSinceUnixEpoch"},
		{name: "Date.UTC where Instant has no fromRfc3339DateTime",
			source:  "export const made = new Date(Date.UTC(2026, 0, 16));\n",
			others:  map[string]string{instantCapabilityFile: instantFixtureWithout("fromRfc3339DateTime")},
			wantIds: []string{"instant"}, wantNote: "no fix: Instant has no fromRfc3339DateTime"},
		{name: "Date.parse where Instant has no toMillisecondsSinceUnixEpoch",
			source: "export const read = Date.parse('2026-01-16T09:00:00Z');\n",
			others: map[string]string{
				instantCapabilityFile: instantFixtureWithout("toMillisecondsSinceUnixEpoch"),
			},
			wantIds: []string{"instant"}, wantNote: "no fix: Instant has no toMillisecondsSinceUnixEpoch"},
		{name: "Date.parse where Instant has no fromRfc3339DateTime",
			source:  "export const read = Date.parse('2026-01-16T09:00:00Z');\n",
			others:  map[string]string{instantCapabilityFile: instantFixtureWithout("fromRfc3339DateTime")},
			wantIds: []string{"instant"}, wantNote: "no fix: Instant has no fromRfc3339DateTime"},
		{name: "Date.parse where Instant has fromRfc3339DateTime alone",
			source: "export const read = Date.parse('2026-01-16T09:00:00Z');\n",
			others: map[string]string{instantCapabilityFile: "export const Instant = {\n" +
				"    fromRfc3339DateTime: (text: string): Date => new Date(text),\n};\n"},
			wantIds: []string{"instant"}, wantNote: "no fix: Instant has no toMillisecondsSinceUnixEpoch"},
		{name: "Date.parse where Instant has toMillisecondsSinceUnixEpoch alone",
			source: "export const read = Date.parse('2026-01-16T09:00:00Z');\n",
			others: map[string]string{instantCapabilityFile: "export const Instant = {\n" +
				"    toMillisecondsSinceUnixEpoch: (date: Date): number => date.getTime(),\n};\n"},
			wantIds: []string{"instant"}, wantNote: "no fix: Instant has no fromRfc3339DateTime"},
		{name: "Date.UTC of computed parts", source: "export function start(year: number): Date {\n" +
			"    return new Date(Date.UTC(year, 0, 1));\n}\n", wantIds: []string{"wallClock"}},
		{name: "Date.UTC alone", source: "export const start = Date.UTC(2026, 0, 1);\n",
			wantIds: []string{"wallClock"}},
		{name: "Date.UTC of a year of 50", source: "export const start = new Date(Date.UTC(50, 0, 1));\n",
			wantIds: []string{"wallClock"}, wantNote: "no fix: a year Date.UTC reads in the 1900s"},
		{name: "Date.UTC of a year of 0", source: "export const start = new Date(Date.UTC(0, 0, 1));\n",
			wantIds: []string{"wallClock"}, wantNote: "no fix: a year Date.UTC reads in the 1900s"},
		{name: "Date.UTC of a year past 9999", source: "export const start = new Date(Date.UTC(10000, 0, 1));\n",
			wantIds: []string{"wallClock"}, wantNote: "no fix: a year RFC 3339 can't write"},
		{name: "Date.UTC of a month of 12", source: "export const start = new Date(Date.UTC(2026, 12, 1));\n",
			wantIds: []string{"wallClock"}, wantNote: "no fix: a part out of its range, which Date.UTC rolls over"},
		{name: "Date.UTC of a day its month doesn't have",
			source:  "export const start = new Date(Date.UTC(2026, 1, 29));\n",
			wantIds: []string{"wallClock"}, wantNote: "no fix: a part out of its range, which Date.UTC rolls over"},
		{name: "Date.UTC of a day of 0", source: "export const start = new Date(Date.UTC(2026, 0, 0));\n",
			wantIds: []string{"wallClock"}, wantNote: "no fix: a part out of its range, which Date.UTC rolls over"},
		{name: "Date.UTC of an hour of 24", source: "export const start = new Date(Date.UTC(2026, 0, 1, 24));\n",
			wantIds: []string{"wallClock"}, wantNote: "no fix: a part out of its range, which Date.UTC rolls over"},
		{name: "Date.UTC of a millisecond of 1000",
			source:  "export const start = new Date(Date.UTC(2026, 0, 1, 0, 0, 0, 1000));\n",
			wantIds: []string{"wallClock"}, wantNote: "no fix: a part out of its range, which Date.UTC rolls over"},
		{name: "Date.UTC of a fraction", source: "export const start = new Date(Date.UTC(2026, 0.5));\n",
			wantIds: []string{"wallClock"}, wantNote: "no fix: a part that isn't an integer"},
		{name: "Date.UTC of the year alone", source: "export const start = new Date(Date.UTC(2026));\n",
			wantIds: []string{"wallClock"}, wantNote: "no fix: Date.UTC given other than two to seven parts"},
		{name: "a name Instant uses, declared here",
			source: "const Instant = { offset: 0 };\nexport const made = new Date(Instant.offset + 0);\n" +
				"export const fixed = new Date(0);\n",
			wantIds: []string{"instant", "instant"}, wantNote: "no fix: Instant names something else here"},
		{name: "a comment inside the making",
			source:  "export const made = new Date(/* the epoch */ 0);\n",
			wantIds: []string{"instant"}, wantNote: "no fix: a comment inside the read"},
	}
}

// TestCorrectnessRequireInstantReportsWithNoFix: each making whose fix is the caller's choice, or would make another
// instant, is reported with no fix, and a literal refused is counted under the note that says why.
func TestCorrectnessRequireInstantReportsWithNoFix(test *testing.T) {
	test.Parallel()
	for _, unfixedCase := range instantUnfixedCases() {
		test.Run(unfixedCase.name, func(test *testing.T) {
			test.Parallel()
			files := instantFiles(instantSubject, unfixedCase.source, unfixedCase.others)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireInstant, files, instantSubject)
			rule_testing.ExpectFindings(test, result, unfixedCase.wantIds...)
			for index, diagnostic := range result.Diagnostics {
				if len(diagnostic.Fixes) != 0 {
					test.Fatalf("finding %d carries a fix: %+v", index, diagnostic.Fixes)
				}
			}
			if unfixedCase.wantNote != "" && result.Notes[unfixedCase.wantNote] == 0 {
				test.Fatalf("want the note %q, got notes %v", unfixedCase.wantNote, result.Notes)
			}
			if unfixedCase.wantNote == "" && len(result.Notes) != 0 {
				test.Fatalf("want no note, got %v", result.Notes)
			}
		})
	}
}

// TestCorrectnessRequireInstantNamesInstantsWays: the general message names Instant's members for making a Date and its
// module, and the wall-clock message names fromZonedDateTime with its zone.
func TestCorrectnessRequireInstantNamesInstantsWays(test *testing.T) {
	test.Parallel()
	source := "export function made(text: string, year: number): [Date, number] {\n" +
		"    return [new Date(text), Date.UTC(year, 0)];\n}\n"
	files := instantFiles(instantSubject, source, nil)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireInstant, files, instantSubject)
	rule_testing.ExpectFindings(test, result, "instant", "wallClock")
	wants := [][]string{
		{"`Instant.fromRfc3339DateTime(...)`", "`Instant.fromMillisecondsSinceUnixEpoch(...)`",
			"`Instant.parse(...)`", "`Instant.fromZonedDateTime({ ..., timeZone })`", instantCapabilityModule},
		{"`Instant.fromZonedDateTime({ year, month, day, ..., timeZone: 'UTC' })`", instantCapabilityModule},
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

// instantSilentCase is one file the rule leaves alone, at subject.
type instantSilentCase struct {
	name    string
	subject string
	source  string
}

// instantSilentCases are the uses of Date that make none from a value, a Date that is no global, an invalid Date made
// of a value the default library declares as no instant, and nexus's time folder, where Dates are made.
func instantSilentCases() []instantSilentCase {
	return []instantSilentCase{
		{"new Date()", instantSubject, "export const today = new Date();\n"},
		{"Date.now()", instantSubject, "export const now = Date.now();\n"},
		{"Date as a type", instantSubject, "export function stamp(date: Date): Date {\n    return date;\n}\n"},
		{"instanceof Date", instantSubject,
			"export function isDate(value: unknown): boolean {\n    return value instanceof Date;\n}\n"},
		{"a Date's own methods", instantSubject,
			"export function stamp(date: Date): string {\n    date.setUTCHours(0);\n" +
				"    return date.toISOString() + String(date.getTime());\n}\n"},
		{"Instant itself", instantSubject, instantImport +
			"export const made = [Instant.fromMillisecondsSinceUnixEpoch(0), " +
			"Instant.fromRfc3339DateTime('2026-01-16T09:00:00Z'), Instant.parse('2026-01-16'), " +
			"Instant.fromZonedDateTime({ year: 2026, month: 1, day: 16, timeZone: 'UTC' })];\n"},
		{"a local class named Date", instantSubject,
			"class Date {\n    constructor(readonly text: string) {}\n" +
				"    static parse(text: string): number {\n        return text.length;\n    }\n" +
				"    static UTC(year: number, month: number): number {\n        return year + month;\n    }\n}\n" +
				"export const made = [new Date('2026-01-16T09:00:00Z'), Date.parse('2026-01-16T09:00:00Z'), " +
				"Date.UTC(2026, 0)];\n"},
		{"Number.NaN, an invalid Date on purpose", instantSubject, "export const invalid = new Date(Number.NaN);\n"},
		{"NaN", instantSubject, "export const invalid = new Date(NaN);\n"},
		{"Number.NaN in parentheses", instantSubject, "export const invalid = new Date((Number.NaN));\n"},
		{"NaN negated", instantSubject, "export const invalid = new Date(-NaN);\n"},
		{"Infinity", instantSubject, "export const invalid = new Date(Infinity);\n"},
		{"Infinity negated", instantSubject, "export const invalid = new Date(-Infinity);\n"},
		{"Number.POSITIVE_INFINITY", instantSubject,
			"export const invalid = new Date(Number.POSITIVE_INFINITY);\n"},
		{"Number.NEGATIVE_INFINITY", instantSubject,
			"export const invalid = new Date(Number.NEGATIVE_INFINITY);\n"},
		{"a module of nexus's time folder", "libraries/nexus/source/time/FormatTime.ts",
			"export const invalid = new Date('invalid-date');\nexport const parsed = Date.parse('2026-01-16');\n"},
		{"a test in nexus's time folder", "libraries/nexus/source/time/tests/FormatTime.Test.ts",
			"export const invalid = new Date('invalid-date');\n"},
		{"a module deeper in nexus's time folder", "libraries/nexus/source/time/time-zone/Zones.ts",
			"export const start = new Date(Date.UTC(2026, 0, 1));\n"},
	}
}

// TestCorrectnessRequireInstantStaysSilent: none of these makes a Date from a value through the global, or each makes
// an invalid Date, which names no instant, or each is in nexus's time folder, where Dates are made.
func TestCorrectnessRequireInstantStaysSilent(test *testing.T) {
	test.Parallel()
	for _, silentCase := range instantSilentCases() {
		test.Run(silentCase.name, func(test *testing.T) {
			test.Parallel()
			files := instantFiles(silentCase.subject, silentCase.source, nil)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireInstant, files, silentCase.subject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// instantSelfMappedTsconfig is nexus's own checkout, whose `paths` map its alias to its own root.
var instantSelfMappedTsconfig = strings.Replace(instantTsconfig, `"./libraries/nexus/*"`, `"./*"`, 1)

// TestCorrectnessRequireInstantFindsTheTimeFolderByItsModuleName: the time folder is told by the name the program's
// `paths` give a file, never by its folder. In nexus's own checkout, whose alias maps its root, `source/time` is the
// time folder and left alone, and a folder named `libraries/nexus/source/time` that the alias doesn't reach is judged.
func TestCorrectnessRequireInstantFindsTheTimeFolderByItsModuleName(test *testing.T) {
	test.Parallel()
	source := "export const epoch = new Date(0);\n"
	selfMapped := func(subject string) map[string]string {
		return map[string]string{
			"tsconfig.json":          instantSelfMappedTsconfig,
			"source/time/Instant.ts": instantCapabilityFixture,
			subject:                  source,
		}
	}
	home := rule_testing.RunTypedFiles(test, CorrectnessRequireInstant, selfMapped("source/time/Cron.ts"),
		"source/time/Cron.ts")
	rule_testing.ExpectClean(test, home)
	outside := rule_testing.RunTypedFiles(test, CorrectnessRequireInstant, selfMapped("source/schema/DateSchema.ts"),
		"source/schema/DateSchema.ts")
	rule_testing.ExpectFindings(test, outside, "instant")

	unreached := "vendor/libraries/nexus/source/time/Cron.ts"
	files := instantFiles(unreached, source, nil)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireInstant, files, unreached)
	rule_testing.ExpectFindings(test, result, "instant")
}

// TestCorrectnessRequireInstantJudgesOnlyAProgramWithInstant: a program whose nexus has no Instant module, an Instant
// module that exports no `Instant`, or an `Instant` that is a type alone has no Instant to send a making through, so
// none of its files is judged.
func TestCorrectnessRequireInstantJudgesOnlyAProgramWithInstant(test *testing.T) {
	test.Parallel()
	source := "export const made = [new Date(0), Date.parse('2026-01-16T09:00:00Z'), Date.UTC(2026, 0)];\n"
	cases := []struct {
		name    string
		instant string
	}{
		{"no Instant mapped", ""},
		{"an Instant module that exports no Instant", "export const instantVersion = 1;\n"},
		{"an Instant that is a type alone",
			"export interface Instant {\n    readonly fromMillisecondsSinceUnixEpoch: (value: number) => Date;\n" +
				"    readonly parse: (value: string) => Date | null;\n}\n"},
	}
	for _, programCase := range cases {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := instantFiles(instantSubject, source, nil)
			if programCase.instant == "" {
				delete(files, instantCapabilityFile)
			} else {
				files[instantCapabilityFile] = programCase.instant
			}
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireInstant, files, instantSubject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestCorrectnessRequireInstantJudgesWhateverInstantsMembersAreNamed: the module and its `Instant` export are the whole
// gate, so an `Instant` whose members share no name with nexus's members still has every making reported, each with no
// fix, counted under the note naming the member it lacks. A nexus that renames its members keeps the rule judging.
func TestCorrectnessRequireInstantJudgesWhateverInstantsMembersAreNamed(test *testing.T) {
	test.Parallel()
	source := "export const made = [new Date('2026-01-16T09:00:00Z'), new Date(0), " +
		"Date.parse('2026-01-16T09:00:00Z'), new Date(Date.UTC(2026, 0, 16)), Date.UTC(2026, 0)];\n"
	files := instantFiles(instantSubject, source, map[string]string{
		instantCapabilityFile: "export const Instant = {\n    somethingElse: (): number => 0,\n};\n",
	})
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireInstant, files, instantSubject)
	rule_testing.ExpectFindings(test, result, "instant", "instant", "instant", "instant", "wallClock")
	for index, diagnostic := range result.Diagnostics {
		if len(diagnostic.Fixes) != 0 {
			test.Fatalf("finding %d carries a fix: %+v", index, diagnostic.Fixes)
		}
	}
	for _, note := range []string{
		"no fix: Instant has no fromRfc3339DateTime",
		"no fix: Instant has no fromMillisecondsSinceUnixEpoch",
		"no fix: Instant has no toMillisecondsSinceUnixEpoch",
	} {
		if result.Notes[note] == 0 {
			test.Fatalf("want the note %q, got notes %v", note, result.Notes)
		}
	}
}

// TestCorrectnessRequireInstantRewritesToTheInstantClass: on every shape of nexus with the class, each exact making is
// rewritten as a call the class has, with the import of the module this program has it in, and the rewritten program
// type-checks. A `new Date` becomes an instant, so its rewrite is a suggestion, and a `Date.parse` reads its
// milliseconds off the instant, a number for a number, so its rewrite is a fix.
func TestCorrectnessRequireInstantRewritesToTheInstantClass(test *testing.T) {
	test.Parallel()
	for _, shape := range timeClassShapes() {
		for _, fixedCase := range []struct {
			name  string
			made  string
			fixed string
		}{
			{"text naming Z", "new Date('2026-01-16T09:00:00Z')",
				"Instant.fromRfc3339DateTime('2026-01-16T09:00:00Z')"},
			{"milliseconds", "new Date(0)", "Instant.fromMillisecondsSinceUnixEpoch(0)"},
			{"Date.UTC", "new Date(Date.UTC(2026, 0, 16))", "Instant.fromRfc3339DateTime('2026-01-16T00:00:00.000Z')"},
			{"Date.parse", "Date.parse('2026-01-16T09:00:00Z')",
				"Instant.fromRfc3339DateTime('2026-01-16T09:00:00Z').toMillisecondsSinceUnixEpoch()"},
		} {
			test.Run(shape.name+"/"+fixedCase.name, func(test *testing.T) {
				test.Parallel()
				files := shape.program(instantSubject, "export const made = "+fixedCase.made+";\n")
				fixed := "// Dependencies - Nexus\nimport { Instant } from '" + shape.module + "';\n\n" +
					"export const made = " + fixedCase.fixed + ";\n"
				result := rule_testing.RunTypedFiles(test, CorrectnessRequireInstant, files, instantSubject)
				rule_testing.ExpectFindings(test, result, "instant")
				if strings.HasPrefix(fixedCase.made, "new Date") {
					suggestion, written := expectSuggestedAlone(test, files, instantSubject)
					if written != fixed {
						test.Fatalf("the suggestion writes:\n%s\nwant:\n%s", written, fixed)
					}
					expectMessage(test, suggestion.Message.Description,
						[]string{"The value becomes `Instant` where it was `Date`"}, nil)
				} else {
					rule_testing.ExpectFixedSource(test, result, fixed)
				}
				expectFixedProgramTypeChecks(test, files, instantSubject, fixed)
				expectMessage(test, result.Diagnostics[0].Message.Description,
					[]string{"'" + shape.module + "'", "`Instant.fromZonedDateTime({ ..., timeZone })`"},
					[]string{"Instant.parse"})
			})
		}
	}
}

// TestCorrectnessRequireInstantCallsTheInstantAFileImports: beside the class, a file that imports nexus's functions
// from `@nexus/source/time/Instant` keeps that import, and the fix calls what the name already means there.
func TestCorrectnessRequireInstantCallsTheInstantAFileImports(test *testing.T) {
	test.Parallel()
	shape := timeClassShapes()[0]
	header := "import { Instant } from '@nexus/source/time/Instant';\nexport const read = Instant.parse('');\n"
	files := shape.program(instantSubject, header+"export const made = Date.parse('2026-01-16T09:00:00Z');\n")
	fixed := header +
		"export const made = Instant.fromRfc3339DateTime('2026-01-16T09:00:00Z').toMillisecondsSinceUnixEpoch();\n"
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireInstant, files, instantSubject)
	rule_testing.ExpectFindings(test, result, "instant")
	rule_testing.ExpectFixedSource(test, result, fixed)
	expectFixedProgramTypeChecks(test, files, instantSubject, fixed)

	files = shape.program(instantSubject, header+"export const made = new Date(0);\n")
	files[instantCapabilityFile] = withoutMember(instantFunctionsFixture, "fromMillisecondsSinceUnixEpoch")
	result = rule_testing.RunTypedFiles(test, CorrectnessRequireInstant, files, instantSubject)
	rule_testing.ExpectFindings(test, result, "instant")
	if len(result.Diagnostics[0].Fixes) != 0 {
		test.Fatalf("the fix calls a member the imported Instant lacks: %+v", result.Diagnostics[0].Fixes)
	}
}

// TestCorrectnessRequireInstantWritesNoCallTheClassLacks: a class without a member a fix writes keeps the finding and
// loses the fix, under the note naming it, and a program whose own class is named Instant is not judged.
func TestCorrectnessRequireInstantWritesNoCallTheClassLacks(test *testing.T) {
	test.Parallel()
	source := "export const made = [new Date('2026-01-16T09:00:00Z'), Date.parse('2026-01-16T09:00:00Z')];\n"
	for _, shape := range timeClassShapes()[1:] {
		for name := range shape.files {
			if name != instantClassFile && name != instantCapabilityFile {
				continue
			}
			files := shape.program(instantSubject, source)
			files[name] = withoutMember(instantClassFixture, "fromRfc3339DateTime")
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireInstant, files, instantSubject)
			rule_testing.ExpectFindings(test, result, "instant", "instant")
			for index, diagnostic := range result.Diagnostics {
				if len(diagnostic.Fixes) != 0 {
					test.Errorf("finding %d writes a call the class lacks: %+v", index, diagnostic.Fixes)
				}
			}
		}
	}
	own := map[string]string{"tsconfig.json": instantTsconfig, "source/world/Instant.ts": instantClassFixture,
		instantSubject: source}
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, CorrectnessRequireInstant, own, instantSubject))
}

// TestUtcInstantTextWritesWhatJavaScriptWrites: the text the fix writes for literal parts is the one
// `new Date(Date.UTC(...)).toISOString()` gives, read off Node for each row.
func TestUtcInstantTextWritesWhatJavaScriptWrites(test *testing.T) {
	test.Parallel()
	rows := []struct {
		parts []float64
		want  string
	}{
		{[]float64{2026, 0}, "2026-01-01T00:00:00.000Z"},
		{[]float64{2026, 0, 16, 9}, "2026-01-16T09:00:00.000Z"},
		{[]float64{2024, 1, 29, 23, 59, 59, 999}, "2024-02-29T23:59:59.999Z"},
		{[]float64{1900, 1, 28}, "1900-02-28T00:00:00.000Z"},
		{[]float64{2000, 1, 29, 0, 0, 0, 7}, "2000-02-29T00:00:00.007Z"},
		{[]float64{100, 11, 31, 1, 2, 3, 40}, "0100-12-31T01:02:03.040Z"},
		{[]float64{9999, 11, 31, 23, 59, 59, 999}, "9999-12-31T23:59:59.999Z"},
	}
	for _, row := range rows {
		got, refusal := utcInstantText(row.parts)
		if refusal != "" || got != row.want {
			test.Errorf("utcInstantText(%v) = %q, %q, want %q", row.parts, got, refusal, row.want)
		}
	}
	for _, refused := range [][]float64{{1900, 1, 29}, {2026, -1}, {2026, 0, 1, 0, 60}, {2026, 0, 1, 0, 0, 60}} {
		if got, refusal := utcInstantText(refused); refusal == "" {
			test.Errorf("utcInstantText(%v) = %q, want a refusal", refused, got)
		}
	}
}
