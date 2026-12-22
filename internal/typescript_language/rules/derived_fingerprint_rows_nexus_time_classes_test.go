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
		for _, module := range []string{"time/Instant", "time/value/Instant"} {
			path := "libraries/nexus/source/" + module + ".ts"
			rows = append(rows, fingerprintRow{
				rule:   reach.rule,
				data:   "whether " + module + " exports the class Instant",
				files:  map[string]string{path: "export const version = 1;\n"},
				judged: "source/orders/Orders.ts",
				source: reach.source,
				edit:   writing(path, instantClass),
			})
		}
	}
	for _, class := range []string{
		"Duration", "CalendarDate", "CalendarMonth", "CalendarDateTime", "CalendarTimeOfDay",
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
	return rows
}
