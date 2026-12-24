package nexus

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const consistencyNoIsoStringDateCutFile = "/repository/source/ConsistencyNoIsoStringDateCut.ts"

const consistencyNoIsoStringDateCutCalendarDayFile = "/repository/source/calendar/CalendarDay.ts"

const consistencyNoIsoStringDateCutLocalZoneFile = "/repository/source/calendar/LocalZone.ts"

// consistencyNoIsoStringDateCutCalendarDay is a small calendar-day helper that takes the zone, as a
// project may keep one of its own, written for this test. Its no-zone branch cuts the ISO string itself,
// the shape the rule was built to report wherever it sits, the helper included. `fixed` gives that branch
// the zone too.
func consistencyNoIsoStringDateCutCalendarDay(fixed bool) string {
	zoneless := "        return date.toISOString().split('T')[0] ?? '';"
	if fixed {
		zoneless = "        return dateIso8601(date, 'UTC');"
	}
	return strings.Join([]string{
		"export function dateIso8601(date: Date, timeZone?: string): string {",
		"    if(timeZone === undefined) {",
		zoneless,
		"    }",
		"    const dayFormat = new Intl.DateTimeFormat('sv-SE', { timeZone: timeZone, year: 'numeric', month: '2-digit', day: '2-digit' });",
		"    return dayFormat.format(date);",
		"}",
	}, "\n")
}

// consistencyNoIsoStringDateCutLocalZone is a small helper that answers the local zone, written for this
// test.
var consistencyNoIsoStringDateCutLocalZone = strings.Join([]string{
	"export function userTimeZone(): string {",
	"    const resolved = new Intl.DateTimeFormat().resolvedOptions();",
	"    return resolved.timeZone;",
	"}",
}, "\n")

// consistencyNoIsoStringDateCutInstant declares as much of nexus's `Instant` as the message's fix calls.
var consistencyNoIsoStringDateCutInstant = strings.Join([]string{
	"interface CalendarDateInterface { toIso8601Date(): string }",
	"interface InstantInterface { toCalendarDate(options: { timeZone: string }): CalendarDateInterface }",
	"declare const Instant: { fromDate(date: Date): InstantInterface };",
}, "\n")

// consistencyNoIsoStringDateCutPrelude imports the helpers and declares every name the cases use, so the
// checker resolves each one and no verdict rests on an unresolved identifier.
var consistencyNoIsoStringDateCutPrelude = strings.Join([]string{
	"import { dateIso8601 } from './calendar/CalendarDay';",
	"import { userTimeZone } from './calendar/LocalZone';",
	"declare const days: number;",
	"declare const isoDate: string;",
	"declare function use(...values: unknown[]): void;",
	"interface NoticeInterface { postedAt: Date; text: string }",
	"",
}, "\n")

func consistencyNoIsoStringDateCutSource(lines ...string) string {
	return consistencyNoIsoStringDateCutPrelude + strings.Join(lines, "\n") + "\n"
}

func consistencyNoIsoStringDateCutRun(test *testing.T, sourceText string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFiles(test, ConsistencyNoIsoStringDateCut, map[string]string{
		consistencyNoIsoStringDateCutFile:            sourceText,
		consistencyNoIsoStringDateCutCalendarDayFile: consistencyNoIsoStringDateCutCalendarDay(true),
		consistencyNoIsoStringDateCutLocalZoneFile:   consistencyNoIsoStringDateCutLocalZone,
	}, consistencyNoIsoStringDateCutFile)
}

// consistencyNoIsoStringDateCutExpect asserts the findings' spans in source order. The harness trims
// the subject file before writing it, so spans are read from the program's own text.
func consistencyNoIsoStringDateCutExpect(test *testing.T, result rule_testing.Result, want []string) {
	test.Helper()
	diagnostics := append(result.Diagnostics[:0:0], result.Diagnostics...)
	sort.SliceStable(diagnostics, func(left int, right int) bool {
		return diagnostics[left].Range.Pos() < diagnostics[right].Range.Pos()
	})
	wantIds := make([]string, 0, len(want))
	for range want {
		wantIds = append(wantIds, consistencyNoIsoStringDateCutId)
	}
	sorted := result
	sorted.Diagnostics = diagnostics
	rule_testing.ExpectFindings(test, sorted, wantIds...)
	text := result.SourceFile.Text()
	var got []string
	for _, diagnostic := range diagnostics {
		got = append(got, text[diagnostic.Range.Pos():diagnostic.Range.End()])
		if len(diagnostic.Fixes) != 0 || len(diagnostic.Suggestions) != 0 {
			test.Fatalf(
				"expected no fix and no suggestion, got %d and %d",
				len(diagnostic.Fixes),
				len(diagnostic.Suggestions),
			)
		}
	}
	if len(got) != len(want) {
		test.Fatalf("expected %d findings %v, got %d %v", len(want), want, len(got), got)
	}
	for index := range want {
		if got[index] != want[index] {
			test.Fatalf("finding %d is %q, want %q (all: %q)", index, got[index], want[index], got)
		}
	}
}

// One case per form, before the fix (`broken`) and after (`fixed`), each set in a situation the sweep
// found the form in: a local day meant, local-day arithmetic, a UTC day on purpose, a zone never stated,
// a UTC-noon anchor, and a `const`-held string.
var consistencyNoIsoStringDateCutForms = []struct {
	name   string
	broken []string
	want   []string
	fixed  []string
}{
	{
		// The default day a greenhouse log stamps on a watering entry: the local day is meant, and an
		// evening entry gets tomorrow.
		name:   "slice: the watering log's default day",
		broken: []string{"export const loggedDay = (): string => new Date().toISOString().slice(0, 10);"},
		want:   []string{"new Date().toISOString().slice(0, 10)"},
		fixed:  []string{"export const loggedDay = (): string => dateIso8601(new Date(), userTimeZone());"},
	},
	{
		// Local-day arithmetic read as a UTC day.
		name: "slice: a rainfall window, stepped back in local days",
		broken: []string{
			"export function rainfallWindowStart(days: number): string {",
			"    const start = new Date();",
			"    start.setDate(start.getDate() - days);",
			"    return start.toISOString().slice(0, 10);",
			"}",
		},
		want: []string{"start.toISOString().slice(0, 10)"},
		fixed: []string{
			"export function rainfallWindowStart(days: number): string {",
			"    const start = new Date();",
			"    start.setDate(start.getDate() - days);",
			"    return dateIso8601(start, userTimeZone());",
			"}",
		},
	},
	{
		// The UTC day on purpose, said in the function's name.
		name: "substring: a UTC calendar day",
		broken: []string{
			"export function utcCalendarDay(date: Date): string {",
			"    return date.toISOString().substring(0, 10);",
			"}",
		},
		want: []string{"date.toISOString().substring(0, 10)"},
		fixed: []string{
			"export function utcCalendarDay(date: Date): string {",
			"    return dateIso8601(date, 'UTC');",
			"}",
		},
	},
	{
		// A notice board line's day, the zone never stated.
		name: "split index: a notice board line",
		broken: []string{
			"export function noticeLine(notice: NoticeInterface): string {",
			"    const day = notice.postedAt.toISOString().split('T')[0];",
			"    return `[${day}] ${notice.text}`;",
			"}",
		},
		want: []string{"notice.postedAt.toISOString().split('T')[0]"},
		fixed: []string{
			"export function noticeLine(notice: NoticeInterface): string {",
			"    const day = dateIso8601(notice.postedAt, userTimeZone());",
			"    return `[${day}] ${notice.text}`;",
			"}",
		},
	},
	{
		// The UTC day on purpose, anchored at UTC noon and stepped with `setUTCDate`.
		name: "destructured split: the first of a month",
		broken: []string{
			"export function monthStart(dayString: string): string {",
			"    const noon = new Date(dayString + 'T12:00:00Z');",
			"    const first = new Date(noon);",
			"    first.setUTCDate(1);",
			"    const [firstDay = ''] = first.toISOString().split('T');",
			"    return firstDay;",
			"}",
		},
		want: []string{"first.toISOString().split('T')"},
		fixed: []string{
			"export function monthStart(dayString: string): string {",
			"    const noon = new Date(dayString + 'T12:00:00Z');",
			"    const first = new Date(noon);",
			"    first.setUTCDate(1);",
			"    return dateIso8601(first, 'UTC');",
			"}",
		},
	},
	{
		// A snapshot file's name, the UTC date beside the UTC time. The fix keeps the time-only slice,
		// which is not the date part.
		name: "const-held ISO string: a snapshot name",
		broken: []string{
			"export function snapshotName(): string {",
			"    const iso = new Date().toISOString();",
			"    const dayPart = iso.slice(0, 10);",
			"    const clockPart = iso.slice(11, 19).replace(/:/g, '-');",
			"    return `snapshot-${dayPart}-${clockPart}`;",
			"}",
		},
		want: []string{"iso.slice(0, 10)"},
		fixed: []string{
			"export function snapshotName(): string {",
			"    const now = new Date();",
			"    const iso = now.toISOString();",
			"    const dayPart = dateIso8601(now, 'UTC');",
			"    const clockPart = iso.slice(11, 19).replace(/:/g, '-');",
			"    return `snapshot-${dayPart}-${clockPart}`;",
			"}",
		},
	},
}

func TestConsistencyNoIsoStringDateCutFiresOnEachForm(test *testing.T) {
	test.Parallel()

	for _, form := range consistencyNoIsoStringDateCutForms {
		test.Run(form.name, func(test *testing.T) {
			test.Parallel()

			consistencyNoIsoStringDateCutExpect(
				test,
				consistencyNoIsoStringDateCutRun(test, consistencyNoIsoStringDateCutSource(form.broken...)),
				form.want,
			)
		})
	}
}

// The message says how to write each day with what the project has for it. With nexus's Instant and TimeZone, imported
// yet or not, that is the UTC day whole, then what the local day changes in it, each name with its module. Without
// either one it is what the language promises, and how to keep a UTC day that is meant.
func TestConsistencyNoIsoStringDateCutNamesTheWayToEachDay(test *testing.T) {
	test.Parallel()
	const cut = "export const loggedDay = (): string => new Date().toISOString().slice(0, 10);\n"
	library := []string{
		"`Instant.fromDate(date).toCalendarDate({ timeZone: 'UTC' }).toIso8601Date()`",
		"`@nexus/source/time/Instant`",
		"`timeZone: TimeZone.current()`",
		"`@nexus/source/time/TimeZone`",
	}
	plain := []string{
		"`Intl.DateTimeFormat` takes a `timeZone`",
		"`formatToParts`",
		"cohere-disable-next-line nexus/consistency-no-iso-string-date-cut -- ",
	}
	for name, row := range map[string]struct {
		files  map[string]string
		says   []string
		leaves []string
	}{
		"nexus with both":       {unimportedNexus(cut, "time/Instant", "time/TimeZone"), library, plain},
		"nexus with one":        {unimportedNexus(cut, "time/Instant"), plain, library},
		"nexus with neither":    {unimportedNexus(cut), plain, library},
		"a project of no nexus": {map[string]string{unimportedNexusSubject: cut}, plain, library},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, ConsistencyNoIsoStringDateCut, row.files, unimportedNexusSubject)
			rule_testing.ExpectFindings(test, result, consistencyNoIsoStringDateCutId)
			said := result.Diagnostics[0].Message.Description
			for _, words := range row.says {
				if !strings.Contains(said, words) {
					test.Errorf("the message doesn't say %s: %q", words, said)
				}
			}
			for _, words := range row.leaves {
				if strings.Contains(said, words) {
					test.Errorf("the message says %s: %q", words, said)
				}
			}
		})
	}
}

func TestConsistencyNoIsoStringDateCutStaysSilentOnEachFixedForm(test *testing.T) {
	test.Parallel()

	for _, form := range consistencyNoIsoStringDateCutForms {
		test.Run(form.name, func(test *testing.T) {
			test.Parallel()

			rule_testing.ExpectClean(
				test,
				consistencyNoIsoStringDateCutRun(test, consistencyNoIsoStringDateCutSource(form.fixed...)),
			)
		})
	}
}

// The helper itself cuts the ISO string on its no-zone branch, and the rule reports it like any other
// site; given the zone, the definition is clean.
func TestConsistencyNoIsoStringDateCutReportsTheHelperDefinitionUntilItIsFixed(test *testing.T) {
	test.Parallel()

	run := func(fixed bool) rule_testing.Result {
		return rule_testing.RunTypedFiles(test, ConsistencyNoIsoStringDateCut, map[string]string{
			consistencyNoIsoStringDateCutCalendarDayFile: consistencyNoIsoStringDateCutCalendarDay(fixed),
		}, consistencyNoIsoStringDateCutCalendarDayFile)
	}
	consistencyNoIsoStringDateCutExpect(test, run(false), []string{"date.toISOString().split('T')[0]"})
	rule_testing.ExpectClean(test, run(true))
}

func TestConsistencyNoIsoStringDateCutFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
		want  []string
	}{
		{"substr, which no site the sweep found used", []string{
			"export const day = new Date().toISOString().substr(0, 10);",
		}, []string{"new Date().toISOString().substr(0, 10)"}},
		{"substr from inside the date part", []string{
			"export const monthAndDay = new Date().toISOString().substr(5, 5);",
		}, []string{"new Date().toISOString().substr(5, 5)"}},
		{"substring with its bounds swapped", []string{
			"export const day = new Date().toISOString().substring(10, 0);",
		}, []string{"new Date().toISOString().substring(10, 0)"}},
		{"the month alone", []string{
			"export const month = new Date().toISOString().slice(0, 7);",
		}, []string{"new Date().toISOString().slice(0, 7)"}},
		{"through parentheses", []string{
			"export const day = (new Date().toISOString()).slice(0, 10);",
		}, []string{"(new Date().toISOString()).slice(0, 10)"}},
		{"split on a template T", []string{
			"export const day = new Date().toISOString().split(`T`)[0];",
		}, []string{"new Date().toISOString().split(`T`)[0]"}},
		{"two cuts on one line", []string{
			"export function seasonKey(opensAt: Date, closesAt: Date): string {",
			"    return `${opensAt.toISOString().slice(0, 10)}..${closesAt.toISOString().slice(0, 10)}`;",
			"}",
		}, []string{"opensAt.toISOString().slice(0, 10)", "closesAt.toISOString().slice(0, 10)"}},
		{"a Date from a unix timestamp", []string{
			"export function epochSecondsToDay(epochSeconds: number): string {",
			"    return new Date(epochSeconds * 1000).toISOString().slice(0, 10);",
			"}",
		}, []string{"new Date(epochSeconds * 1000).toISOString().slice(0, 10)"}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			consistencyNoIsoStringDateCutExpect(
				test,
				consistencyNoIsoStringDateCutRun(test, consistencyNoIsoStringDateCutSource(testCase.lines...)),
				testCase.want,
			)
		})
	}
}

func TestConsistencyNoIsoStringDateCutStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
	}{
		// Cuts that are not the date part.
		{"the time part only", []string{
			"export function isReadAtUtcMidnight(reading: Date): boolean {",
			"    const readAtIso = reading.toISOString();",
			"    return readAtIso.slice(11, 23) === '00:00:00.000';",
			"}",
		}},
		{"date and time to the minute", []string{
			"export function readingLabel(epochInMilliseconds: number): string {",
			"    return new Date(epochInMilliseconds).toISOString().slice(0, 16).replace('T', ' ');",
			"}",
		}},
		{"a cut after a replace", []string{
			"export const loggedAt = new Date().toISOString().replace('T', ' ').slice(0, 19);",
		}},
		{"the whole ISO string", []string{
			"export const stampedAt = new Date().toISOString();",
		}},
		{"the time half of the split", []string{
			"export const time = new Date().toISOString().split('T')[1];",
		}},
		{"a split on anything but T", []string{
			"export const day = new Date().toISOString().split('.')[0];",
		}},
		{"a split with a limit", []string{
			"export const day = new Date().toISOString().split('T', 1)[0];",
		}},
		{"a rest element", []string{
			"export const [...halves] = new Date().toISOString().split('T');",
		}},
		{"the second element destructured, the first skipped", []string{
			"export const [, time] = new Date().toISOString().split('T');",
		}},
		{"a cut from the end", []string{
			"export const day = new Date().toISOString().slice(-24, -14);",
		}},
		{"a one-argument slice, the whole tail", []string{
			"export const tail = new Date().toISOString().slice(0);",
		}},
		{"an empty range", []string{
			"export const nothing = new Date().toISOString().slice(10, 10);",
		}},
		{"a computed bound", []string{
			"export const day = new Date().toISOString().slice(0, days);",
		}},

		// Strings that are not the default library's ISO string.
		{"a date string that is not from toISOString", []string{
			"export const month = isoDate.slice(0, 7);",
		}},
		{"a let holding the ISO string", []string{
			"export function stamp(): string {",
			"    let iso = new Date().toISOString();",
			"    use(iso);",
			"    return iso.slice(0, 10);",
			"}",
		}},
		{"another Date method's string (toString is local time)", []string{
			"export const day = new Date().toString().slice(0, 10);",
		}},
		{"a local class named Date", []string{
			"class Date {",
			"    toISOString(): string { return '2026-10-03T00:00:00.000Z'; }",
			"}",
			"export const day = new Date().toISOString().slice(0, 10);",
		}},
		{"a date library object with its own toISOString", []string{
			"interface MomentInterface { toISOString(): string }",
			"declare function moment(): MomentInterface;",
			"export const day = moment().toISOString().slice(0, 10);",
		}},

		// The fix the message names.
		{"an instant's calendar date in UTC", []string{
			consistencyNoIsoStringDateCutInstant,
			"declare const date: Date;",
			"export const day = Instant.fromDate(date).toCalendarDate({ timeZone: 'UTC' }).toIso8601Date();",
		}},
		{"an instant's calendar date in the local zone", []string{
			consistencyNoIsoStringDateCutInstant,
			"declare const TimeZone: { current(): string };",
			"declare const date: Date;",
			"const timeZone = TimeZone.current();",
			"export const day = Instant.fromDate(date).toCalendarDate({ timeZone }).toIso8601Date();",
		}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			rule_testing.ExpectClean(
				test,
				consistencyNoIsoStringDateCutRun(test, consistencyNoIsoStringDateCutSource(testCase.lines...)),
			)
		})
	}
}

// Two global scripts share one scope, so a `const` ISO string can be declared in one file and cut in
// another. The other file is never followed; the same cut with the `const` declared here reports, so
// the silence is the file boundary and not a scope that failed to resolve.
func TestConsistencyNoIsoStringDateCutFollowsOnlyThisFile(test *testing.T) {
	test.Parallel()

	// The harness forces every file to be a module; these two must be scripts to share a scope.
	scripts := func(directory string) {
		configuration := `{"compilerOptions": {"strict": true, "target": "ES2022", "lib": ["ES2022"], "types": []}, "include": ["**/*.ts"]}`
		if writeError := os.WriteFile(
			filepath.Join(directory, "tsconfig.json"),
			[]byte(configuration),
			0o644,
		); writeError != nil {
			test.Fatalf("writing the tsconfig: %v", writeError)
		}
	}
	files := map[string]string{
		"/repository/source/Declaring.ts": "const startedIso = new Date().toISOString();",
		"/repository/source/Reading.ts":   "const startedOn = startedIso.slice(0, 10);",
	}
	rule_testing.ExpectClean(test, rule_testing.RunTypedFilesWithSetup(
		test,
		ConsistencyNoIsoStringDateCut,
		files,
		"/repository/source/Reading.ts",
		scripts,
	))

	files["/repository/source/Reading.ts"] = "const startedIsoHere = new Date().toISOString();\n" +
		"const startedOnHere = startedIsoHere.slice(0, 10);"
	consistencyNoIsoStringDateCutExpect(test, rule_testing.RunTypedFilesWithSetup(
		test,
		ConsistencyNoIsoStringDateCut,
		files,
		"/repository/source/Reading.ts",
		scripts,
	),
		[]string{"startedIsoHere.slice(0, 10)"})
}
