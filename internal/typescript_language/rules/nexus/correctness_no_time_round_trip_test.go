package nexus

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// timeRoundTripId is the rule's one finding.
const timeRoundTripId = "timeRoundTrip"

// The files the fixtures' `paths` map nexus's Assert and its deep comparison to.
const (
	timeRoundTripAssertFile    = "libraries/nexus/source/errors/Assert.ts"
	timeRoundTripDeepEqualFile = "libraries/nexus/source/types/DeepStrictEqual.ts"
)

// timeRoundTripInstantFixture is nexus's Instant with each of its makers, their readers, its comparisons and `round`.
const timeRoundTripInstantFixture = `
export declare class Instant {
    private readonly nanosecondsSinceUnixEpoch: bigint;
    private constructor(nanosecondsSinceUnixEpoch: bigint);
    static fromNanosecondsSinceUnixEpoch(nanoseconds: bigint): Instant;
    static fromMillisecondsSinceUnixEpoch(milliseconds: number): Instant;
    static fromSecondsSinceUnixEpoch(seconds: number): Instant;
    static fromRfc3339DateTime<const Text extends string>(text: Text): Instant;
    static toMillisecondsSinceUnixEpoch(): number;
    round(options: { smallestUnit: 'Millisecond' | 'Second'; roundingMode: 'Floor' }): Instant;
    compare(other: Instant): number;
    isBefore(other: Instant): boolean;
    isAfter(other: Instant): boolean;
    equals(other: unknown): boolean;
    plus(other: Instant): Instant;
    toNanosecondsSinceUnixEpoch(): bigint;
    toMillisecondsSinceUnixEpoch(): number;
    toSecondsSinceUnixEpoch(): number;
    toRfc3339DateTime(): string;
    toJSON(): string;
}
`

// timeRoundTripCalendarDateFixture is nexus's CalendarDate with both its makers and their readers.
const timeRoundTripCalendarDateFixture = `
export declare class CalendarDate {
    private readonly days: number;
    private constructor(days: number);
    static fromDaysSinceUnixEpoch(days: number): CalendarDate;
    static fromIso8601Date(text: string): CalendarDate;
    equals(other: unknown): boolean;
    compare(other: CalendarDate): number;
    toDaysSinceUnixEpoch(): number;
    toIso8601Date(): string;
    toJSON(): string;
}
`

// timeRoundTripAssertFixture is nexus's Assert, and the Check beside it that returns a failure as a value.
const timeRoundTripAssertFixture = `
export interface AssertInterface {
    true(value: boolean, reason?: string): void;
    equal(actual: unknown, expected: unknown, reason?: string): void;
}
export declare const Assert: AssertInterface;
export declare const Check: AssertInterface;
`

// The headers a row's source opens with: an Instant held as `at`, and a CalendarDate held as `date`.
const (
	timeRoundTripInstant = "import { Instant } from '@nexus/source/time/Instant';\n" +
		"declare const at: Instant;\n"
	timeRoundTripCalendarDate = "import { CalendarDate } from '@nexus/source/time/CalendarDate';\n" +
		"declare const date: CalendarDate;\n"
	timeRoundTripAssert = "import { Assert } from '@nexus/source/errors/Assert';\n"
)

// The trip most rows make, and the call its maker is handed.
const (
	timeRoundTripRead = "at.toMillisecondsSinceUnixEpoch()"
	timeRoundTripTrip = "Instant.fromMillisecondsSinceUnixEpoch(" + timeRoundTripRead + ")"
)

// timeRoundTripFiles is a program of nexus as it is today, with source at subject.
func timeRoundTripFiles(subject string, source string) map[string]string {
	files := otherTimeClassFiles()
	maps.Copy(files, map[string]string{
		"tsconfig.json":         instantTsconfig,
		instantCapabilityFile:   timeRoundTripInstantFixture,
		calendarDateFile:        timeRoundTripCalendarDateFixture,
		timeRoundTripAssertFile: timeRoundTripAssertFixture,
		timeRoundTripDeepEqualFile: "export declare function deepStrictEqual(actual: unknown, expected: unknown): " +
			"boolean;\n",
		subject: source,
	})
	return files
}

// timeRoundTripCase is one source, and the trips it is reported at, none where it is silent.
type timeRoundTripCase struct {
	name   string
	source string
	want   []string
}

// expectTimeRoundTrips runs the rule over files and holds it to the trips reported, in order, none with a fix.
func expectTimeRoundTrips(
	test *testing.T,
	files map[string]string,
	subject string,
	want []string,
) rule_testing.Result {
	test.Helper()
	result := rule_testing.RunTypedFiles(test, CorrectnessNoTimeRoundTrip, files, subject)
	reported := []string{}
	for _, finding := range result.Diagnostics {
		reported = append(reported, result.SourceFile.Text()[finding.Range.Pos():finding.Range.End()])
		if len(finding.Fixes) != 0 {
			test.Errorf("a trip is fixed with nobody choosing which way out was meant: %+v", finding.Fixes)
		}
	}
	if !slices.Equal(reported, want) {
		test.Fatalf("reported %q, want %q", reported, want)
	}
	if len(want) == 0 {
		rule_testing.ExpectClean(test, result)
		return result
	}
	rule_testing.ExpectFindings(test, result, slices.Repeat([]string{timeRoundTripId}, len(want))...)
	return result
}

// runTimeRoundTripCases runs each row below header as its own parallel subtest.
func runTimeRoundTripCases(test *testing.T, header string, cases []timeRoundTripCase) {
	test.Helper()
	for _, row := range cases {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			expectTimeRoundTrips(test, timeRoundTripFiles(instantSubject, header+row.source), instantSubject, row.want)
		})
	}
}

// A maker handed its own class's reader of the same form is reported, for every form of each class.
func TestCorrectnessNoTimeRoundTripReportsEachForm(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name   string
		header string
		trip   string
	}{
		{"nanoseconds", timeRoundTripInstant,
			"Instant.fromNanosecondsSinceUnixEpoch(at.toNanosecondsSinceUnixEpoch())"},
		{"milliseconds", timeRoundTripInstant, timeRoundTripTrip},
		{"seconds", timeRoundTripInstant, "Instant.fromSecondsSinceUnixEpoch(at.toSecondsSinceUnixEpoch())"},
		{"RFC 3339 text", timeRoundTripInstant, "Instant.fromRfc3339DateTime(at.toRfc3339DateTime())"},
		{"an Instant's toJSON", timeRoundTripInstant, "Instant.fromRfc3339DateTime(at.toJSON())"},
		{"days", timeRoundTripCalendarDate, "CalendarDate.fromDaysSinceUnixEpoch(date.toDaysSinceUnixEpoch())"},
		{"ISO 8601 text", timeRoundTripCalendarDate, "CalendarDate.fromIso8601Date(date.toIso8601Date())"},
		{"a CalendarDate's toJSON", timeRoundTripCalendarDate, "CalendarDate.fromIso8601Date(date.toJSON())"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			source := row.header + "export const same = " + row.trip + ";\n"
			expectTimeRoundTrips(test, timeRoundTripFiles(instantSubject, source), instantSubject, []string{row.trip})
		})
	}
}

// Two forms that don't match, work between the halves, and a maker or reader alone give nothing.
func TestCorrectnessNoTimeRoundTripLeavesWhatChangesTheValue(test *testing.T) {
	test.Parallel()
	runTimeRoundTripCases(test, timeRoundTripInstant, []timeRoundTripCase{
		{"seconds handed to the maker of milliseconds",
			"export const early = Instant.fromMillisecondsSinceUnixEpoch(at.toSecondsSinceUnixEpoch());\n", nil},
		{"arithmetic between", "export const next = Instant.fromMillisecondsSinceUnixEpoch(" + timeRoundTripRead +
			" + 1);\n", nil},
		{"a call between", "export const same = Instant.fromNanosecondsSinceUnixEpoch(BigInt(" + timeRoundTripRead +
			"));\n", nil},
		{"two instants made into one", "declare const other: Instant;\nexport const later = " +
			"Instant.fromMillisecondsSinceUnixEpoch(Math.max(" + timeRoundTripRead +
			", other.toMillisecondsSinceUnixEpoch()));\n", nil},
		{"a number, a reader and a maker alone", "export const parts = [Instant.fromMillisecondsSinceUnixEpoch(0), " +
			timeRoundTripRead + "];\n", nil},
		{"the reader named and never called", "export const odd = Instant.fromMillisecondsSinceUnixEpoch(" +
			"at.toMillisecondsSinceUnixEpoch.length);\n", nil},
		{"a maker handed nothing", "export const odd = Instant.fromMillisecondsSinceUnixEpoch();\n", nil},
		{"the class's own reader of that name", "export const now = Instant.fromMillisecondsSinceUnixEpoch(" +
			"Instant.toMillisecondsSinceUnixEpoch());\n", nil},
	})
	// The documentation shows a rule's shortest clean case, so the first of these is kept the shortest.
	runTimeRoundTripCases(test, "import { Instant } from '@nexus/source/time/Instant';\n", []timeRoundTripCase{
		{"the instant held", "export const same = (at: Instant): Instant => at;\n", nil},
		{"the cut said", "export const whole = (at: Instant): Instant =>\n" +
			"    at.round({ smallestUnit: 'Millisecond', roundingMode: 'Floor' });\n", nil},
	})
	runTimeRoundTripCases(test, timeRoundTripInstant+timeRoundTripCalendarDate, []timeRoundTripCase{
		{"one class's text handed to the other's maker",
			"export const read = [CalendarDate.fromIso8601Date(at.toJSON()), " +
				"Instant.fromRfc3339DateTime(date.toJSON())];\n", nil},
	})
	runTimeRoundTripCases(test, timeRoundTripInstant, []timeRoundTripCase{
		{"two instants, each turned back into itself", "declare const other: Instant;\nexport const pair = [" +
			timeRoundTripTrip + ", " + strings.ReplaceAll(timeRoundTripTrip, "at.", "other.") + "];\n",
			[]string{timeRoundTripTrip, strings.ReplaceAll(timeRoundTripTrip, "at.", "other.")}},
	})
}

// What hands on the value it is given is looked through, around the reader, around a const's value and around the maker
// and the reader as they are called.
func TestCorrectnessNoTimeRoundTripLooksThroughWhatKeepsTheValue(test *testing.T) {
	test.Parallel()
	maker := "Instant.fromMillisecondsSinceUnixEpoch("
	rows := []timeRoundTripCase{}
	for name, read := range map[string]string{
		"parentheses":                 "((" + timeRoundTripRead + "))",
		"a non-null assertion":        timeRoundTripRead + "!",
		"an as":                       timeRoundTripRead + " as number",
		"a satisfies":                 timeRoundTripRead + " satisfies number",
		"an assertion in brackets":    "<number>" + timeRoundTripRead,
		"a reader in parentheses":     "(at.toMillisecondsSinceUnixEpoch)()",
		"several of them, one inside": "(" + timeRoundTripRead + " as unknown as number)!",
	} {
		rows = append(rows, timeRoundTripCase{name, "export const same = " + maker + read + ");\n",
			[]string{maker + read + ")"}})
	}
	runTimeRoundTripCases(test, timeRoundTripInstant, append(rows,
		timeRoundTripCase{"around a const's value", "const now = (" + timeRoundTripRead + " as number);\n" +
			"export const same = " + maker + "now!);\n", []string{maker + "now!)"}},
		timeRoundTripCase{"a maker in parentheses", "export const same = (Instant.fromMillisecondsSinceUnixEpoch)(" +
			timeRoundTripRead + ");\n",
			[]string{"(Instant.fromMillisecondsSinceUnixEpoch)(" + timeRoundTripRead + ")"}},
	))
}

// The value read is known by its type, however it is written, and a value that may be something else is none.
func TestCorrectnessNoTimeRoundTripKnowsTheValueByItsType(test *testing.T) {
	test.Parallel()
	maker := "Instant.fromMillisecondsSinceUnixEpoch("
	runTimeRoundTripCases(test, timeRoundTripInstant+timeRoundTripCalendarDate, []timeRoundTripCase{
		{"an Instant that may be undefined, narrowed, asserted and through an optional chain",
			"export const same = (held: Instant | undefined): Instant[] => [\n" +
				"    ...(held === undefined ? [] : [" + maker + "held.toMillisecondsSinceUnixEpoch())]),\n" +
				"    " + maker + "held!.toMillisecondsSinceUnixEpoch()),\n" +
				"    " + maker + "held?.toMillisecondsSinceUnixEpoch()!),\n];\n",
			[]string{maker + "held.toMillisecondsSinceUnixEpoch())", maker + "held!.toMillisecondsSinceUnixEpoch())",
				maker + "held?.toMillisecondsSinceUnixEpoch()!)"}},
		{"an alias, a type parameter and an intersection", "type MomentType = Instant;\n" +
			"export const alias = (held: MomentType): Instant => " + maker + "held.toMillisecondsSinceUnixEpoch());\n" +
			"export const bound = <Held extends Instant>(kept: Held): Instant => " + maker +
			"kept.toMillisecondsSinceUnixEpoch());\n" +
			"export const both = (made: Instant & { readonly lap: number }): Instant => " + maker +
			"made.toMillisecondsSinceUnixEpoch());\n",
			[]string{maker + "held.toMillisecondsSinceUnixEpoch())", maker + "kept.toMillisecondsSinceUnixEpoch())",
				maker + "made.toMillisecondsSinceUnixEpoch())"}},
		{"another name for the class", "const Moment = Instant;\nexport const same = " +
			"Moment.fromMillisecondsSinceUnixEpoch(" + timeRoundTripRead + ");\n",
			[]string{"Moment.fromMillisecondsSinceUnixEpoch(" + timeRoundTripRead + ")"}},
		{"either class", "export const read = (held: Instant | CalendarDate): Instant => " +
			"Instant.fromRfc3339DateTime(held.toJSON());\n", nil},
		{"a part of an Instant", "type PartType = Pick<Instant, 'toMillisecondsSinceUnixEpoch'>;\n" +
			"export const read = (held: PartType): Instant => " + maker +
			"held.toMillisecondsSinceUnixEpoch());\n", nil},
		{"nothing known", "export const read = (held: any): Instant => " + maker +
			"held.toMillisecondsSinceUnixEpoch());\n", nil},
		{"a maker of the project's own", "declare const Makers: { " +
			"fromMillisecondsSinceUnixEpoch(milliseconds: number): number };\n" +
			"export const read = Makers.fromMillisecondsSinceUnixEpoch(" + timeRoundTripRead + ");\n", nil},
		{"a maker's name alone", "const fromMillisecondsSinceUnixEpoch = (held: number): number => held;\n" +
			"export const read = fromMillisecondsSinceUnixEpoch(" + timeRoundTripRead + ");\n", nil},
	})
}

// A const between the two counts where its one read in the file is the maker's argument.
func TestCorrectnessNoTimeRoundTripFollowsAConstReadOnce(test *testing.T) {
	test.Parallel()
	held := "const now = " + timeRoundTripRead + ";\n"
	made := "Instant.fromMillisecondsSinceUnixEpoch(now)"
	export := "export const same = " + made + ";\n"
	runTimeRoundTripCases(test, timeRoundTripInstant, []timeRoundTripCase{
		{"read once", held + export, []string{made}},
		{"read once inside a function", "export function same(): Instant {\n    " + held + "    return " + made +
			";\n}\n", []string{made}},
		{"another name spelled the same", held + export + "export const row = { now: 1 }.now;\n" +
			"export const read = (now: number): number => now;\n", []string{made}},
		{"read twice", held + export + "export const twice = now * 2;\n", nil},
		{"read as a shorthand", held + export + "export const row = { now };\n", nil},
		{"exported in a list", held + export + "export { now };\n", nil},
		{"exported where it is declared", "export " + held + export, nil},
		{"a let", strings.Replace(held, "const", "let", 1) + export, nil},
		{"a parameter with a default", "export const same = (now = " + timeRoundTripRead + "): Instant => " + made +
			";\n", nil},
		{"destructured", "const { now } = { now: " + timeRoundTripRead + " };\n" + export, nil},
		{"a default where one is destructured", "declare const row: { readonly now?: number };\nconst { now = " +
			timeRoundTripRead + " } = row;\n" + export, nil},
		{"declared with no value", "declare const now: number;\n" + export, nil},
		{"work in the const", "const now = " + timeRoundTripRead + " + 1;\n" + export, nil},
		{"two consts", "const first = " + timeRoundTripRead + ";\nconst now = first;\n" + export, nil},
		{"a name nothing declares", export, nil},
		{"a name another file exports", "import { now } from '../world/World';\n" + export, nil},
	})
	test.Run("a const of another file", func(test *testing.T) {
		test.Parallel()
		// With no import or export and no moduleDetection, a file is a script, and its const is every file's.
		files := timeRoundTripFiles(instantSubject, timeRoundTripInstant+export)
		files["tsconfig.json"] = strings.Replace(instantTsconfig, "\"moduleDetection\": \"force\",", "", 1)
		files["source/world/World.ts"] = "declare const at: import('@nexus/source/time/Instant').Instant;\n" + held
		expectTimeRoundTrips(test, files, instantSubject, nil)
	})
}

// A trip an assertion judges is a test of the trip, so it is left alone wherever the file is. Any other trip in a test
// is reported.
func TestCorrectnessNoTimeRoundTripLeavesATripAnAssertionJudges(test *testing.T) {
	test.Parallel()
	deepEqual := "import { deepStrictEqual } from '@nexus/source/types/DeepStrictEqual';\n"
	nanoseconds := "Instant.fromNanosecondsSinceUnixEpoch(at.toNanosecondsSinceUnixEpoch())"
	text := "Instant.fromRfc3339DateTime(at.toRfc3339DateTime())"
	for _, subject := range []string{instantTestSubject, instantSubject} {
		test.Run(subject, func(test *testing.T) {
			test.Parallel()
			for _, row := range []timeRoundTripCase{
				{"an argument of Assert.equal", "Assert.equal(Instant.fromSecondsSinceUnixEpoch(" +
					"at.toSecondsSinceUnixEpoch()), at);\n", nil},
				{"an argument of equals inside Assert.true",
					"Assert.true(at.equals(" + timeRoundTripTrip + "));\n", nil},
				{"an argument of deepStrictEqual inside Assert.true",
					deepEqual + "Assert.true(deepStrictEqual(at, " + nanoseconds + "));\n", nil},
				{"an argument of each other comparison", "Assert.equal(at.compare(" + timeRoundTripTrip +
					"), 0);\nAssert.true(at.isBefore(" + timeRoundTripTrip + "));\nAssert.true(at.isAfter(" +
					timeRoundTripTrip + "));\n", nil},
				{"through what keeps its value", "Assert.true((at.equals((" + timeRoundTripTrip + " as Instant)))!);\n",
					nil},
				{"a const's trip", "const now = " + timeRoundTripRead +
					";\nAssert.equal(Instant.fromMillisecondsSinceUnixEpoch(now), at);\n", nil},
				{"Assert by another name", "import { Assert as Claim } from '@nexus/source/errors/Assert';\n" +
					"Claim.equal(" + timeRoundTripTrip + ", at);\n", nil},
				{"the milliseconds of the trip", "Assert.equal(\n    " + text +
					".toMillisecondsSinceUnixEpoch(),\n    " + timeRoundTripRead + ",\n);\n", []string{text}},
				{"outside any assertion", "const back = " + timeRoundTripTrip + ";\nAssert.equal(back, at);\n",
					[]string{timeRoundTripTrip}},
				{"what a comparison is asked of", "Assert.true(" + timeRoundTripTrip + ".equals(at));\n",
					[]string{timeRoundTripTrip}},
				{"a comparison no assertion judges", "export const same = at.equals(" + timeRoundTripTrip + ");\n",
					[]string{timeRoundTripTrip}},
				{"a comparison another call is handed", "export const same = Boolean(at.equals(" + timeRoundTripTrip +
					"));\n", []string{timeRoundTripTrip}},
				{"a member that compares nothing", "Assert.equal(at.plus(" + timeRoundTripTrip + "), at);\n",
					[]string{timeRoundTripTrip}},
				{"inside a list Assert is handed", "Assert.equal([" + timeRoundTripTrip + "], [at]);\n",
					[]string{timeRoundTripTrip}},
				{"Check, which only answers", "import { Check } from '@nexus/source/errors/Assert';\nCheck.equal(" +
					timeRoundTripTrip + ", at);\n", []string{timeRoundTripTrip}},
				{"an Assert of the project's own", "interface OwnInterface { equal(...values: unknown[]): void }\n" +
					"export const judge = (Assert: OwnInterface): void => {\n    Assert.equal(" + timeRoundTripTrip +
					", at);\n};\n", []string{timeRoundTripTrip}},
				{"an equals and a deepStrictEqual of the project's own", "declare function deepStrictEqual(" +
					"left: unknown, right: unknown): boolean;\n" +
					"declare const own: { equals(held: Instant): boolean };\n" +
					"Assert.true(own.equals(" + timeRoundTripTrip + "));\nAssert.true(deepStrictEqual(at, " +
					nanoseconds + "));\n", []string{timeRoundTripTrip, nanoseconds}},
				{"a member Assert doesn't have", "Assert.missing(" + timeRoundTripTrip + ");\n",
					[]string{timeRoundTripTrip}},
			} {
				test.Run(row.name, func(test *testing.T) {
					test.Parallel()
					files := timeRoundTripFiles(subject, timeRoundTripInstant+timeRoundTripAssert+row.source)
					expectTimeRoundTrips(test, files, subject, row.want)
				})
			}
		})
	}
	test.Run("an Assert whose module is missing", func(test *testing.T) {
		test.Parallel()
		files := timeRoundTripFiles(instantTestSubject, timeRoundTripInstant+timeRoundTripAssert+"Assert.equal("+
			timeRoundTripTrip+", at);\n")
		maps.DeleteFunc(files, func(name string, _ string) bool { return name == timeRoundTripAssertFile })
		expectTimeRoundTrips(test, files, instantTestSubject, []string{timeRoundTripTrip})
	})
}

// Each class is the one the program's nexus exports, by its symbol: in the module that declares it too, and never one
// of the project's own under the same name. An Instant of functions has no class, so nothing is judged there and
// nothing is skipped.
func TestCorrectnessNoTimeRoundTripKnowsTheClassByItsModule(test *testing.T) {
	test.Parallel()
	same := "export const same = " + timeRoundTripTrip + ";\n"
	ownClass := "import { Instant } from '../world/Instant';\ndeclare const at: Instant;\n"
	functions := "Instant.fromMillisecondsSinceUnixEpoch(Instant.toMillisecondsSinceUnixEpoch(at))"
	olderHeader := "import { Instant, type InstantType } from '@nexus/source/time/Instant';\n" +
		"declare const at: InstantType;\n"
	for _, row := range []struct {
		name string
		// others are the program's files beside the subject, by name, an empty one being taken away.
		others  map[string]string
		subject string
		source  string
		want    []string
	}{
		{"Instant's own module", nil, instantCapabilityFile,
			timeRoundTripInstantFixture + "declare const at: Instant;\n" + same, []string{timeRoundTripTrip}},
		{"CalendarDate's own module", nil, calendarDateFile, timeRoundTripCalendarDateFixture +
			"declare const date: CalendarDate;\nexport const same = CalendarDate.fromIso8601Date(date.toJSON());\n",
			[]string{"CalendarDate.fromIso8601Date(date.toJSON())"}},
		{"a class of the project's own", map[string]string{"source/world/Instant.ts": timeRoundTripInstantFixture},
			instantSubject, ownClass + same, nil},
		{"a class of the project's own and no nexus one", map[string]string{instantCapabilityFile: "",
			calendarDateFile: "", "source/world/Instant.ts": timeRoundTripInstantFixture}, instantSubject,
			ownClass + same, nil},
		{"a CalendarDate of the project's own beside nexus's Instant", map[string]string{calendarDateFile: "",
			"source/world/CalendarDate.ts": timeRoundTripCalendarDateFixture}, instantSubject,
			"import { CalendarDate } from '../world/CalendarDate';\ndeclare const date: CalendarDate;\n" +
				"export const same = CalendarDate.fromIso8601Date(date.toJSON());\n", nil},
		{"a project's own value and nexus's maker", map[string]string{
			"source/world/Instant.ts": timeRoundTripInstantFixture}, instantSubject,
			"import { Instant } from '@nexus/source/time/Instant';\nimport type { Instant as Own } from " +
				"'../world/Instant';\ndeclare const at: Own;\n" + same, nil},
		{"an older nexus of functions", map[string]string{instantCapabilityFile: instantMembersFixture,
			calendarDateFile: ""}, instantSubject, olderHeader + "export const same = " + functions + ";\n", nil},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := timeRoundTripFiles(row.subject, row.source)
			maps.Copy(files, row.others)
			maps.DeleteFunc(files, func(_ string, contents string) bool { return contents == "" })
			result := expectTimeRoundTrips(test, files, row.subject, row.want)
			if len(result.Notes) != 0 {
				test.Fatalf("a program the rule reads, or isn't about, says %v", result.Notes)
			}
		})
	}
}

// A module that is there and exports no class the rule can read is said: the file counted as skipped where neither
// class is left to judge, and a note where one is.
func TestCorrectnessNoTimeRoundTripSaysWhatItCannotRead(test *testing.T) {
	test.Parallel()
	unread := "export const version = 1;\n"
	older := instantMembersFixture
	for _, row := range []struct {
		name         string
		instant      string
		calendarDate string
		wantSkipped  string
		wantNote     string
	}{
		{"neither read", unread, unread, "nexus's Instant module exports no class Instant", ""},
		{"an unread Instant alone", unread, "", "nexus's Instant module exports no class Instant", ""},
		{"an unread CalendarDate alone", "", unread, "nexus's CalendarDate module exports no class CalendarDate", ""},
		{"an unread CalendarDate beside an Instant of functions", older, unread,
			"nexus's CalendarDate module exports no class CalendarDate", ""},
		{"an unread Instant beside CalendarDate", unread, timeRoundTripCalendarDateFixture, "",
			"Instant not judged: its module exports no class Instant"},
		{"an unread CalendarDate beside Instant", timeRoundTripInstantFixture, unread, "",
			"CalendarDate not judged: its module exports no class CalendarDate"},
		{"both read", timeRoundTripInstantFixture, timeRoundTripCalendarDateFixture, "", ""},
		{"an Instant alone", timeRoundTripInstantFixture, "", "", ""},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			// The file imports neither class, since a row may have neither, and is longer than the shortest clean case,
			// which the documentation shows.
			source := "export const describe = (parts: readonly string[]): string =>\n" +
				"    parts.map((part) => part.trim()).filter((part) => part !== '').join(', ');\n"
			files := timeRoundTripFiles(instantSubject, source)
			files[instantCapabilityFile], files[calendarDateFile] = row.instant, row.calendarDate
			maps.DeleteFunc(files, func(_ string, contents string) bool { return contents == "" })
			want := map[string]int{}
			if row.wantSkipped != "" {
				want[rule.SkippedNotePrefix+row.wantSkipped] = 1
			}
			if row.wantNote != "" {
				want[row.wantNote] = 1
			}
			if result := expectTimeRoundTrips(test, files, instantSubject, nil); !maps.Equal(result.Notes, want) {
				test.Fatalf("the notes are %v, want %v", result.Notes, want)
			}
		})
	}
}

// The message gives both ways out, the cut only where the form cuts and the program's Instant has `round`, and a
// const's name where the form is held in one.
func TestCorrectnessNoTimeRoundTripSaysBothWaysOut(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name      string
		instant   string
		source    string
		says      []string
		neverSays []string
	}{
		{"milliseconds", timeRoundTripInstantFixture, timeRoundTripInstant + "export const same = " + timeRoundTripTrip,
			[]string{"This turns an `Instant` into a number of milliseconds and straight back", "past the millisecond",
				"Use the `Instant` you hold, or say the cut with " +
					"`instant.round({ smallestUnit: 'Millisecond', roundingMode: 'Floor' })`."}, nil},
		{"seconds", timeRoundTripInstantFixture, timeRoundTripInstant +
			"export const same = Instant.fromSecondsSinceUnixEpoch(at.toSecondsSinceUnixEpoch())",
			[]string{"a number of seconds", "past the second",
				"`instant.round({ smallestUnit: 'Second', roundingMode: 'Floor' })`"}, []string{"illisecond"}},
		{"no round", withoutMember(timeRoundTripInstantFixture, timeMemberRound),
			timeRoundTripInstant + "export const same = " + timeRoundTripTrip,
			[]string{"past the millisecond", "Use the `Instant` you hold."}, []string{"round("}},
		{"nanoseconds", timeRoundTripInstantFixture, timeRoundTripInstant +
			"export const same = Instant.fromNanosecondsSinceUnixEpoch(at.toNanosecondsSinceUnixEpoch())",
			[]string{"a number of nanoseconds", "which changes nothing", "Use the `Instant` you hold."},
			[]string{"round(", "drops"}},
		{"RFC 3339 text", timeRoundTripInstantFixture, timeRoundTripInstant +
			"export const same = Instant.fromRfc3339DateTime(at.toJSON())",
			[]string{"RFC 3339 text", "which changes nothing"}, []string{"round(", "drops"}},
		{"days", timeRoundTripInstantFixture, timeRoundTripCalendarDate +
			"export const same = CalendarDate.fromDaysSinceUnixEpoch(date.toDaysSinceUnixEpoch())",
			[]string{"This turns a `CalendarDate` into a number of days", "which changes nothing",
				"Use the `CalendarDate` you hold."}, []string{"round(", "Instant"}},
		{"ISO 8601 text", timeRoundTripInstantFixture, timeRoundTripCalendarDate +
			"export const same = CalendarDate.fromIso8601Date(date.toIso8601Date())",
			[]string{"ISO 8601 text", "which changes nothing"}, []string{"round(", "Instant"}},
		{"through a const", timeRoundTripInstantFixture, timeRoundTripInstant + "const now = " + timeRoundTripRead +
			";\nexport const same = Instant.fromMillisecondsSinceUnixEpoch(now)",
			[]string{"Keep the `Instant` itself in place of `now`, or say the cut with `instant.round({"},
			[]string{"you hold"}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := timeRoundTripFiles(instantSubject, row.source+";\n")
			files[instantCapabilityFile] = row.instant
			result := rule_testing.RunTypedFiles(test, CorrectnessNoTimeRoundTrip, files, instantSubject)
			rule_testing.ExpectFindings(test, result, timeRoundTripId)
			expectMessage(test, result.Diagnostics[0].Message.Description, row.says, row.neverSays)
		})
	}
}

// Both ways out are suggested where the maker is handed the reader's call itself, each written over the whole trip with
// the value as it was written, evaluated once as it was. None is suggested through a const, through an optional chain,
// or where one would delete a comment.
func TestCorrectnessNoTimeRoundTripSuggestsBothWaysOut(test *testing.T) {
	test.Parallel()
	maker, reader := "Instant.fromMillisecondsSinceUnixEpoch(", ".toMillisecondsSinceUnixEpoch()"
	milliseconds := ".round({ smallestUnit: 'Millisecond', roundingMode: 'Floor' })"
	header := timeRoundTripInstant + timeRoundTripCalendarDate +
		"declare const row: { readonly at: Instant; read(): Instant };\n" +
		"declare const kept: { readonly at: Instant } | undefined;\n"
	for _, row := range []struct {
		name    string
		instant string
		trip    string
		want    []string
	}{
		{"a name", timeRoundTripInstantFixture, maker + "at" + reader + ")", []string{"at", "at" + milliseconds}},
		{"a property path", timeRoundTripInstantFixture, maker + "row.at" + reader + ")",
			[]string{"row.at", "row.at" + milliseconds}},
		{"a call", timeRoundTripInstantFixture, maker + "row.read()" + reader + ")",
			[]string{"row.read()", "row.read()" + milliseconds}},
		{"parentheses, which it keeps", timeRoundTripInstantFixture, maker + "(kept?.at ?? at)" + reader + ")",
			[]string{"(kept?.at ?? at)", "(kept?.at ?? at)" + milliseconds}},
		{"a comment inside the value", timeRoundTripInstantFixture, maker + "(at /* kept */)" + reader + ")",
			[]string{"(at /* kept */)", "(at /* kept */)" + milliseconds}},
		{"seconds", timeRoundTripInstantFixture, "Instant.fromSecondsSinceUnixEpoch(at.toSecondsSinceUnixEpoch())",
			[]string{"at", "at.round({ smallestUnit: 'Second', roundingMode: 'Floor' })"}},
		{"nanoseconds", timeRoundTripInstantFixture,
			"Instant.fromNanosecondsSinceUnixEpoch(at.toNanosecondsSinceUnixEpoch())", []string{"at"}},
		{"RFC 3339 text", timeRoundTripInstantFixture, "Instant.fromRfc3339DateTime(at.toJSON())", []string{"at"}},
		{"days", timeRoundTripInstantFixture, "CalendarDate.fromDaysSinceUnixEpoch(date.toDaysSinceUnixEpoch())",
			[]string{"date"}},
		{"no round", withoutMember(timeRoundTripInstantFixture, timeMemberRound), maker + "at" + reader + ")",
			[]string{"at"}},
		{"an optional chain", timeRoundTripInstantFixture, maker + "kept?.at" + reader + "!)", nil},
		{"a comment before the value", timeRoundTripInstantFixture, maker + "/* cut */ at" + reader + ")", nil},
		{"a comment after the value", timeRoundTripInstantFixture, maker + "at" + reader + " /* cut */)", nil},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			source := header + "// The trip\nexport const same = " + row.trip + "; // Kept\n"
			files := timeRoundTripFiles(instantSubject, source)
			files[instantCapabilityFile] = row.instant
			result := expectTimeRoundTrips(test, files, instantSubject, []string{row.trip})
			written, ids := []string{}, []string{}
			for _, suggestion := range result.Diagnostics[0].Suggestions {
				chosen := result.Diagnostics[0]
				chosen.Fixes = suggestion.Fixes
				changed, plan := edit.Apply(result.SourceFile.Text(), edit.ProposalsFrom([]rule.Diagnostic{chosen}))
				if len(plan.Rejected) != 0 {
					test.Fatalf("the suggestion's edit doesn't apply: %+v", plan.Rejected)
				}
				written, ids = append(written, changed), append(ids, suggestion.Message.Id)
			}
			want := []string{}
			for _, value := range row.want {
				want = append(want, strings.Replace(result.SourceFile.Text(), row.trip, value, 1))
			}
			if !slices.Equal(written, want) || !slices.Equal(ids, []string{"useHeld", "sayCut"}[:len(want)]) {
				test.Fatalf("suggested %q as %q, want %q", written, ids, want)
			}
		})
	}
	test.Run("a const", func(test *testing.T) {
		test.Parallel()
		source := timeRoundTripInstant + "const now = " + timeRoundTripRead + ";\nexport const same = " + maker +
			"now);\n"
		result := expectTimeRoundTrips(test, timeRoundTripFiles(instantSubject, source), instantSubject,
			[]string{maker + "now)"})
		rule_testing.ExpectNoRewrite(test, result.Diagnostics)
	})
}
