package rules

// timeClassFingerprintRows are the rows of the rules that know a time value by the class nexus's module exports, where
// the edit is that module coming to export its class. The module exports something else before, so its file and its
// place in the program stay as they were, and the judged file imports none of it, directly or through others.
func timeClassFingerprintRows() []fingerprintRow {
	rows := []fingerprintRow{}
	instantClass := "export declare class Instant {\n    private readonly at: bigint;\n" +
		"    static fromMillisecondsSinceUnixEpoch(milliseconds: number): Instant;\n}\n"
	for _, reach := range []struct {
		rule   string
		source string
	}{
		{"nexus/correctness-no-date", fingerprintRowMakesDate},
		{"nexus/correctness-no-instant-operator", fingerprintRowOrdersDates},
		{"nexus/correctness-no-unitless-instant-number", fingerprintRowNumbersDate},
		{"nexus/correctness-require-instant", fingerprintRowBuildsDate},
	} {
		rows = append(rows, fingerprintRow{
			rule:   reach.rule,
			data:   "whether time/Instant exports the class Instant",
			files:  map[string]string{fingerprintRowInstant: "export const version = 1;\n"},
			judged: "source/orders/Orders.ts",
			source: reach.source,
			edit:   writing(fingerprintRowInstant, instantClass),
		})
	}
	for _, class := range []string{
		"Duration", "CalendarDate", "CalendarMonth", "CalendarDateTime", "TimeOfDay", "CalendarTimeOfDay",
	} {
		// The judged file holds values of the class from the file that declares it, and the module exports it from
		// there, so the class is in the judged file's types on both sides of the edit and the module is in neither.
		path := "libraries/nexus/source/time/" + class + ".ts"
		rows = append(rows, fingerprintRow{
			rule: "nexus/correctness-no-instant-operator",
			data: "whether time/" + class + " exports the class " + class,
			files: map[string]string{
				path:             "export const version = 1;\n",
				"source/Kept.ts": "export declare class " + class + " {\n    private readonly held: number;\n}\n",
			},
			judged: "source/orders/Orders.ts",
			source: "import type { " + class + " } from '../Kept';\n" +
				"export const same = (left: " + class + ", right: " + class + "): boolean => left === right;\n",
			edit: writing(path, "export { "+class+" } from '../../../../source/Kept';\n"),
		})
	}
	rows = append(rows, timeRoundTripFingerprintRows()...)
	return append(rows, durationAtNameFingerprintRows(instantClass)...)
}

// timeRoundTripFingerprintRows are nexus/correctness-no-time-round-trip's rows: whether the program has each class it
// judges. The judged file holds the class from the file that declares it, as the rows above do, so none of the modules
// is in its types.
func timeRoundTripFingerprintRows() []fingerprintRow {
	rows := []fingerprintRow{}
	for _, reach := range []struct {
		module string
		class  string
		maker  string
		reader string
	}{
		{"time/Instant", "Instant", "fromSecondsSinceUnixEpoch", "toSecondsSinceUnixEpoch"},
		{"time/CalendarDate", "CalendarDate", "fromDaysSinceUnixEpoch", "toDaysSinceUnixEpoch"},
	} {
		path := "libraries/nexus/source/" + reach.module + ".ts"
		rows = append(rows, fingerprintRow{
			rule: "nexus/correctness-no-time-round-trip",
			data: "whether " + reach.module + " exports the class " + reach.class,
			files: map[string]string{
				path: "export const version = 1;\n",
				"source/Kept.ts": "export declare class " + reach.class + " {\n    private readonly held: number;\n" +
					"    static " + reach.maker + "(count: number): " + reach.class + ";\n    " + reach.reader +
					"(): number;\n}\n",
			},
			judged: "source/orders/Orders.ts",
			source: "import { " + reach.class + " } from '../Kept';\n" +
				"export const same = (held: " + reach.class + "): " + reach.class + " =>\n    " + reach.class + "." +
				reach.maker + "(held." + reach.reader + "());\n",
			edit: writing(path, "export { "+reach.class+" } from '../../../../source/Kept';\n"),
		})
	}
	return rows
}

// durationAtNameFingerprintRows are nexus/consistency-no-duration-at-name's rows: whether the program has the Duration
// it judges, and each class its message names only where the program has it. The judged file holds a Duration from the
// file that declares it, as the rows above do, so none of the modules is in its types. instantClass is the text of a
// module that exports Instant.
func durationAtNameFingerprintRows(instantClass string) []fingerprintRow {
	nothing := "export const version = 1;\n"
	durationPath := "libraries/nexus/source/time/Duration.ts"
	durationExported := "export { Duration } from '../../../../source/Kept';\n"
	rows := []fingerprintRow{}
	for _, reach := range []struct {
		module string
		class  string
		text   string
	}{
		{"time/Duration", "Duration", durationExported},
		{"time/Instant", "Instant", instantClass},
		{"time/StopWatch", "StopWatch", "export class StopWatch {}\n"},
		{"time/Deadline", "Deadline", "export class Deadline {}\n"},
	} {
		path := "libraries/nexus/source/" + reach.module + ".ts"
		files := map[string]string{
			"source/Kept.ts": "export declare class Duration {\n    private readonly held: number;\n}\n",
			durationPath:     durationExported,
		}
		files[path] = nothing
		rows = append(rows, fingerprintRow{
			rule:   "nexus/consistency-no-duration-at-name",
			data:   "whether " + reach.module + " exports the class " + reach.class,
			files:  files,
			judged: "source/orders/Orders.ts",
			source: "import type { Duration } from '../Kept';\n" +
				"export interface OrderInterface {\n    startedAt: Duration;\n}\n",
			edit: writing(path, reach.text),
		})
	}
	return rows
}
