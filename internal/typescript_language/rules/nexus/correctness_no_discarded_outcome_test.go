package nexus

import (
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const correctnessNoDiscardedOutcomeFile = "/repository/modules/station/CorrectnessNoDiscardedOutcome.ts"

// correctnessNoDiscardedOutcomeNexus is where the fixture keeps Nexus. The rule matches a declaring
// file by its path from Nexus's own `nexus/source/` folder, so any prefix serves.
const correctnessNoDiscardedOutcomeNexus = "/repository/vendor/nexus/source/"

// correctnessNoDiscardedOutcomeNexusFiles stand in for the four Nexus files that declare its outcome
// types, with one producer each. The rule reads three things here and nothing else: each alias's
// name, the path of the file that declares it, and that the alias is a top-level union whose arms are
// type literals. Those match the rule's list. The arms carry the `outcome` names and the `message`
// field the rule's doc comment uses, and the producers are the ones it names; their parameters and
// the folder Nexus sits in are this fixture's own. `JsonFileReadOutcomeType` has a leading `|` and
// three arms, and the read and parse aliases take a type parameter, so an instantiated arm is still
// traced to its alias.
var correctnessNoDiscardedOutcomeNexusFiles = map[string]string{
	correctnessNoDiscardedOutcomeNexus + "structured-text/json/Json.ts": strings.Join([]string{
		"export type JsonParseOutcomeType<ValueType = unknown> =",
		"    { outcome: 'Parsed'; value: ValueType } | { outcome: 'Invalid'; message: string };",
		"export declare function parseJson<ValueType = unknown>(text: string, label: string): JsonParseOutcomeType<ValueType>;",
	}, "\n"),
	correctnessNoDiscardedOutcomeNexus + "structured-text/json/Jsonc.ts": strings.Join([]string{
		"export type JsoncParseOutcomeType<ValueType = unknown> =",
		"    { outcome: 'Parsed'; value: ValueType } | { outcome: 'Invalid'; message: string };",
		"export declare function parseJsonc<ValueType = unknown>(text: string, label: string): JsoncParseOutcomeType<ValueType>;",
	}, "\n"),
	correctnessNoDiscardedOutcomeNexus + "structured-text/json/JsonFile.ts": strings.Join([]string{
		"export type JsonFileReadOutcomeType<ValueType = unknown> =",
		"    | { outcome: 'Parsed'; value: ValueType }",
		"    | { outcome: 'Unreadable'; message: string }",
		"    | { outcome: 'Invalid'; message: string };",
		"export declare function readJsonFile<ValueType = unknown>(filePath: string, label: string): JsonFileReadOutcomeType<ValueType>;",
		"export type JsonFileWriteOutcomeType =",
		"    | { outcome: 'Written' }",
		"    | { outcome: 'Unwritable'; message: string };",
		"export declare function writeJsonFile(",
		"    filePath: string,",
		"    value: unknown,",
		"    label: string,",
		"    options?: { mode?: number },",
		"): JsonFileWriteOutcomeType;",
	}, "\n"),
	correctnessNoDiscardedOutcomeNexus + "system/PackageJson.ts": strings.Join([]string{
		"export type PackageJsonReadOutcomeType<ValueType = unknown> =",
		"    { outcome: 'Read'; value: ValueType } | { outcome: 'Missing' } | { outcome: 'Invalid'; message: string };",
		"export declare function readPackageJson(folderPath: string): PackageJsonReadOutcomeType;",
	}, "\n"),
}

// correctnessNoDiscardedOutcomePrelude imports every producer the cases use and declares the rest,
// so the checker resolves each name and no verdict rests on an unresolved identifier. lib ES2022 has
// no `console`, so it is declared here.
var correctnessNoDiscardedOutcomePrelude = strings.Join([]string{
	"import { parseJson } from '../../vendor/nexus/source/structured-text/json/Json';",
	"import { parseJsonc } from '../../vendor/nexus/source/structured-text/json/Jsonc';",
	"import {",
	"    readJsonFile,",
	"    writeJsonFile,",
	"    type JsonFileReadOutcomeType,",
	"    type JsonFileWriteOutcomeType,",
	"} from '../../vendor/nexus/source/structured-text/json/JsonFile';",
	"import { readPackageJson } from '../../vendor/nexus/source/system/PackageJson';",
	"declare const console: { warn(message: string): void };",
	"declare const statePath: string;",
	"declare const state: { lastReadingAt: Record<string, string> };",
	"declare const text: string;",
	"declare const flag: boolean;",
	"declare const items: string[];",
	"declare function use(value: unknown): void;",
	"",
}, "\n")

func correctnessNoDiscardedOutcomeSource(lines ...string) string {
	return correctnessNoDiscardedOutcomePrelude + strings.Join(lines, "\n") + "\n"
}

func correctnessNoDiscardedOutcomeRun(test *testing.T, sourceText string) rule_testing.Result {
	test.Helper()
	files := map[string]string{correctnessNoDiscardedOutcomeFile: sourceText}
	for fileName, fileText := range correctnessNoDiscardedOutcomeNexusFiles {
		files[fileName] = fileText
	}
	return rule_testing.RunTypedFiles(test, CorrectnessNoDiscardedOutcome, files, correctnessNoDiscardedOutcomeFile)
}

// correctnessNoDiscardedOutcomeFinding is one finding as the outcome type its message names and the
// text it points at.
type correctnessNoDiscardedOutcomeFinding struct {
	typeName string
	span     string
}

// correctnessNoDiscardedOutcomeExpect asserts the findings in source order. The harness trims the
// subject file before writing it, so spans are read from the program's own text.
func correctnessNoDiscardedOutcomeExpect(
	test *testing.T,
	result rule_testing.Result,
	want []correctnessNoDiscardedOutcomeFinding,
) {
	test.Helper()
	diagnostics := append(result.Diagnostics[:0:0], result.Diagnostics...)
	sort.SliceStable(diagnostics, func(left int, right int) bool {
		return diagnostics[left].Range.Pos() < diagnostics[right].Range.Pos()
	})
	sorted := result
	sorted.Diagnostics = diagnostics
	wantIds := make([]string, 0, len(want))
	for range want {
		wantIds = append(wantIds, correctnessNoDiscardedOutcomeId)
	}
	rule_testing.ExpectFindings(test, sorted, wantIds...)
	text := result.SourceFile.Text()
	var got []correctnessNoDiscardedOutcomeFinding
	for _, diagnostic := range diagnostics {
		if len(diagnostic.Fixes) != 0 || len(diagnostic.Suggestions) != 0 {
			test.Fatalf(
				"expected no fix and no suggestion, got %d and %d",
				len(diagnostic.Fixes),
				len(diagnostic.Suggestions),
			)
		}
		typeName := ""
		for _, known := range correctnessNoDiscardedOutcomeDeclarations {
			if diagnostic.Message.Description == correctnessNoDiscardedOutcomeMessage(known.typeName).Description {
				typeName = known.typeName
			}
		}
		got = append(got, correctnessNoDiscardedOutcomeFinding{
			typeName,
			strings.TrimSpace(text[diagnostic.Range.Pos():diagnostic.Range.End()]),
		})
	}
	for index := range want {
		if got[index] != want[index] {
			test.Fatalf("finding %d is %v, want %v (all: %v)", index, got[index], want[index], got)
		}
	}
}

func correctnessNoDiscardedOutcomeWrite(span string) correctnessNoDiscardedOutcomeFinding {
	return correctnessNoDiscardedOutcomeFinding{"JsonFileWriteOutcomeType", span}
}

// correctnessNoDiscardedOutcomeStationSaves are four saves in a weather station's code, each before
// and after its fix, the shape the rule was built from in `#1vf0qwd`: every one writes a state file
// with a bare `writeJsonFile(...)` in a function returning `void`, written or inferred.
var correctnessNoDiscardedOutcomeStationSaves = []struct {
	name    string
	before  []string
	after   []string
	finding string
}{
	{
		// The last reading taken from each sensor: a lost write leaves the old cursor, and the next
		// pass records every reading again.
		name: "saveCursor",
		before: []string{
			"interface StationCursorInterface {",
			"    lastReadingAt: Record<string, string>;",
			"}",
			"export function saveCursor(cursor: StationCursorInterface): void {",
			"    writeJsonFile(statePath, cursor, 'station cursor');",
			"}",
		},
		after: []string{
			"interface StationCursorInterface {",
			"    lastReadingAt: Record<string, string>;",
			"}",
			"export function saveCursor(cursor: StationCursorInterface): void {",
			"    const cursorWrite = writeJsonFile(statePath, cursor, 'station cursor');",
			"    if(cursorWrite.outcome === 'Unwritable') {",
			"        console.warn(cursorWrite.message);",
			"    }",
			"}",
		},
		finding: "writeJsonFile(statePath, cursor, 'station cursor');",
	},
	{
		// The ledger that keeps a frost alarm from sounding twice in an hour, so a failed write is a
		// limit that stopped counting. The fix stops rather than warns.
		name: "saveAlarmLedger",
		before: []string{
			"interface AlarmEntryInterface { sensor: string; at: number }",
			"type AlarmLedgerInterface = Record<string, AlarmEntryInterface[]>;",
			"declare const alarmLedgerPath: string;",
			"export function saveAlarmLedger(ledger: AlarmLedgerInterface): void {",
			"    writeJsonFile(alarmLedgerPath, ledger, 'frost alarm ledger');",
			"}",
		},
		after: []string{
			"interface AlarmEntryInterface { sensor: string; at: number }",
			"type AlarmLedgerInterface = Record<string, AlarmEntryInterface[]>;",
			"declare const alarmLedgerPath: string;",
			"export function saveAlarmLedger(ledger: AlarmLedgerInterface): void {",
			"    const ledgerWrite = writeJsonFile(alarmLedgerPath, ledger, 'frost alarm ledger');",
			"    if(ledgerWrite.outcome === 'Unwritable') {",
			"        throw new Error(ledgerWrite.message);",
			"    }",
			"}",
		},
		finding: "writeJsonFile(alarmLedgerPath, ledger, 'frost alarm ledger');",
	},
	{
		// The return type is inferred, `void` because the body returns nothing.
		name: "saveCalibrationState",
		before: []string{
			"interface CalibrationStateInterface { calibratedSensors: Record<string, string>; lastRun: string | null }",
			"declare const CalibrationStatePath: string;",
			"export function saveCalibrationState(state: CalibrationStateInterface) {",
			"    state.lastRun = new Date().toISOString();",
			"    writeJsonFile(CalibrationStatePath, state, 'calibration state');",
			"}",
		},
		after: []string{
			"interface CalibrationStateInterface { calibratedSensors: Record<string, string>; lastRun: string | null }",
			"declare const CalibrationStatePath: string;",
			"export function saveCalibrationState(state: CalibrationStateInterface) {",
			"    state.lastRun = new Date().toISOString();",
			"    const calibrationWrite = writeJsonFile(CalibrationStatePath, state, 'calibration state');",
			"    if(calibrationWrite.outcome === 'Unwritable') console.warn(calibrationWrite.message);",
			"}",
		},
		finding: "writeJsonFile(CalibrationStatePath, state, 'calibration state');",
	},
	{
		// A path computed by a call and a label written as a template literal.
		name: "recordSensorSummary",
		before: []string{
			"declare function getDailySummaryPath(day: string): string;",
			"declare function loadDailySummary(day: string): Record<string, string>;",
			"export function recordSensorSummary(day: string, sensorName: string, summary: string): void {",
			"    const summaries = loadDailySummary(day);",
			"    summaries[sensorName] = summary;",
			"    writeJsonFile(getDailySummaryPath(day), summaries, `daily summary ${day}`);",
			"}",
		},
		after: []string{
			"declare function getDailySummaryPath(day: string): string;",
			"declare function loadDailySummary(day: string): Record<string, string>;",
			"export function recordSensorSummary(day: string, sensorName: string, summary: string): void {",
			"    const summaries = loadDailySummary(day);",
			"    summaries[sensorName] = summary;",
			"    const summaryWrite = writeJsonFile(getDailySummaryPath(day), summaries, `daily summary ${day}`);",
			"    if(summaryWrite.outcome === 'Unwritable') console.warn(summaryWrite.message);",
			"}",
		},
		finding: "writeJsonFile(getDailySummaryPath(day), summaries, `daily summary ${day}`);",
	},
}

// The four saves before their fix: each bare write is reported, and nothing else is.
func TestCorrectnessNoDiscardedOutcomeFiresOnTheStationSaves(test *testing.T) {
	test.Parallel()

	for _, site := range correctnessNoDiscardedOutcomeStationSaves {
		test.Run(site.name, func(test *testing.T) {
			test.Parallel()

			result := correctnessNoDiscardedOutcomeRun(test, correctnessNoDiscardedOutcomeSource(site.before...))
			correctnessNoDiscardedOutcomeExpect(test, result, []correctnessNoDiscardedOutcomeFinding{
				correctnessNoDiscardedOutcomeWrite(site.finding),
			})
		})
	}
}

// The same four after their fix: the outcome is kept and its failure arm handled.
func TestCorrectnessNoDiscardedOutcomeStaysSilentOnTheFixedStationSaves(test *testing.T) {
	test.Parallel()

	for _, site := range correctnessNoDiscardedOutcomeStationSaves {
		test.Run(site.name, func(test *testing.T) {
			test.Parallel()

			rule_testing.ExpectClean(
				test,
				correctnessNoDiscardedOutcomeRun(test, correctnessNoDiscardedOutcomeSource(site.after...)),
			)
		})
	}
}

func TestCorrectnessNoDiscardedOutcomeFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
		want  []correctnessNoDiscardedOutcomeFinding
	}{
		{"a JSON parse dropped", []string{
			"export function check() {",
			"    parseJson(text, 'anemometer packet');",
			"}",
		}, []correctnessNoDiscardedOutcomeFinding{{"JsonParseOutcomeType", "parseJson(text, 'anemometer packet');"}}},
		{
			"a JSONC parse dropped",
			[]string{
				"export function check() {",
				"    parseJsonc(text, 'StationSettings.jsonc');",
				"}",
			},
			[]correctnessNoDiscardedOutcomeFinding{
				{"JsoncParseOutcomeType", "parseJsonc(text, 'StationSettings.jsonc');"},
			},
		},
		{"a file read dropped, instantiated with a type argument", []string{
			"export function check() {",
			"    readJsonFile<{ lastReadingAt: Record<string, string> }>(statePath, 'station cursor');",
			"}",
		}, []correctnessNoDiscardedOutcomeFinding{{
			"JsonFileReadOutcomeType",
			"readJsonFile<{ lastReadingAt: Record<string, string> }>(statePath, 'station cursor');",
		}}},
		{"a package.json read dropped", []string{
			"export function check() {",
			"    readPackageJson('package.json');",
			"}",
		}, []correctnessNoDiscardedOutcomeFinding{{"PackageJsonReadOutcomeType", "readPackageJson('package.json');"}}},
		{"a write with a mode, inside parentheses", []string{
			"export function save() {",
			"    (writeJsonFile(statePath, state, 'rain gauge totals', { mode: 0o600 }));",
			"}",
		}, []correctnessNoDiscardedOutcomeFinding{correctnessNoDiscardedOutcomeWrite(
			"(writeJsonFile(statePath, state, 'rain gauge totals', { mode: 0o600 }));",
		)}},
		{"a project wrapper with an inferred return type", []string{
			"function saveState() {",
			"    return writeJsonFile(statePath, state, 'station cursor');",
			"}",
			"export function poll() {",
			"    saveState();",
			"}",
		}, []correctnessNoDiscardedOutcomeFinding{correctnessNoDiscardedOutcomeWrite("saveState();")}},
		{"an async wrapper awaited and dropped", []string{
			"async function saveState(): Promise<JsonFileWriteOutcomeType> {",
			"    return writeJsonFile(statePath, state, 'station cursor');",
			"}",
			"export async function poll() {",
			"    await saveState();",
			"}",
		}, []correctnessNoDiscardedOutcomeFinding{correctnessNoDiscardedOutcomeWrite("await saveState();")}},
		{"a method on a store", []string{
			"class StateStore {",
			"    save(): JsonFileWriteOutcomeType {",
			"        return writeJsonFile(statePath, state, 'station cursor');",
			"    }",
			"}",
			"export function poll(store: StateStore) {",
			"    store.save();",
			"}",
		}, []correctnessNoDiscardedOutcomeFinding{correctnessNoDiscardedOutcomeWrite("store.save();")}},
		{"an optional call, whose type loses the alias to `| undefined`", []string{
			"interface StateStoreInterface { save(): JsonFileWriteOutcomeType }",
			"export function poll(store: StateStoreInterface | undefined) {",
			"    store?.save();",
			"}",
		}, []correctnessNoDiscardedOutcomeFinding{correctnessNoDiscardedOutcomeWrite("store?.save();")}},
		{"a project union that adds an arm beside Nexus's", []string{
			"type StateSaveOutcomeType = JsonFileWriteOutcomeType | { outcome: 'Skipped' };",
			"declare function saveIfChanged(): StateSaveOutcomeType;",
			"export function poll() {",
			"    saveIfChanged();",
			"}",
		}, []correctnessNoDiscardedOutcomeFinding{correctnessNoDiscardedOutcomeWrite("saveIfChanged();")}},
		{"one of each, in a loop and a branch", []string{
			"export function saveAll() {",
			"    for(const each of items) {",
			"        writeJsonFile(each, state, 'each');",
			"    }",
			"    if(flag) writeJsonFile(statePath, state, 'flagged');",
			"}",
		}, []correctnessNoDiscardedOutcomeFinding{
			correctnessNoDiscardedOutcomeWrite("writeJsonFile(each, state, 'each');"),
			correctnessNoDiscardedOutcomeWrite("writeJsonFile(statePath, state, 'flagged');"),
		}},
		{"a write at module level", []string{
			"writeJsonFile(statePath, state, 'station cursor');",
		}, []correctnessNoDiscardedOutcomeFinding{
			correctnessNoDiscardedOutcomeWrite("writeJsonFile(statePath, state, 'station cursor');"),
		}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			result := correctnessNoDiscardedOutcomeRun(test, correctnessNoDiscardedOutcomeSource(testCase.lines...))
			correctnessNoDiscardedOutcomeExpect(test, result, testCase.want)
		})
	}
}

func TestCorrectnessNoDiscardedOutcomeStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
	}{
		{"ignored on purpose, with void", []string{
			"export function save() {",
			"    void writeJsonFile(statePath, state, 'scratch cache');",
			"}",
		}},
		{"returned to the caller", []string{
			"export function save(): JsonFileWriteOutcomeType {",
			"    return writeJsonFile(statePath, state, 'station cursor');",
			"}",
		}},
		{"kept and handed on", []string{
			"export function save() {",
			"    const stateWrite = writeJsonFile(statePath, state, 'station cursor');",
			"    use(stateWrite);",
			"}",
		}},
		{"a read whose failure arms are handled", []string{
			"export function load() {",
			"    const outcome = readJsonFile(statePath, 'station cursor');",
			"    if(outcome.outcome === 'Unreadable') return {};",
			"    return outcome.outcome === 'Parsed' ? outcome.value : {};",
			"}",
		}},
		{"an arrow returning the outcome", []string{
			"export const outcomes = items.map((each) => writeJsonFile(each, state, 'each'));",
		}},
		{"an unawaited async wrapper, a floating promise and not this rule's", []string{
			"async function saveState(): Promise<JsonFileWriteOutcomeType> {",
			"    return writeJsonFile(statePath, state, 'station cursor');",
			"}",
			"export function poll() {",
			"    saveState().catch(use);",
			"}",
		}},
		{"a value narrowed to the success arm", []string{
			"declare function markWritten(): Extract<JsonFileWriteOutcomeType, { outcome: 'Written' }>;",
			"export function poll() {",
			"    markWritten();",
			"}",
		}},
		{"a project outcome of the same name and shape, declared here", []string{
			"type JsonParseOutcomeType = { outcome: 'Parsed'; value: unknown } | { outcome: 'Invalid'; message: string };",
			"declare function parseLocally(text: string): JsonParseOutcomeType;",
			"export function check() {",
			"    parseLocally(text);",
			"}",
		}},
		{"a call returning nothing", []string{
			"export function warn() {",
			"    console.warn('nothing to save');",
			"}",
		}},
		{"a read of the outcome field as a statement", []string{
			"export function check(outcome: JsonFileReadOutcomeType) {",
			"    outcome.outcome;",
			"}",
		}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			rule_testing.ExpectClean(
				test,
				correctnessNoDiscardedOutcomeRun(test, correctnessNoDiscardedOutcomeSource(testCase.lines...)),
			)
		})
	}
}

// The same alias, name and arms, declared by a file that is not Nexus's. The declaring file is half
// of what makes a type ours, so the call stays silent; the Nexus write beside it is the control.
func TestCorrectnessNoDiscardedOutcomeIgnoresTheSameAliasOutsideNexus(test *testing.T) {
	test.Parallel()

	lookalike := strings.Join([]string{
		"export type JsonFileWriteOutcomeType =",
		"    | { outcome: 'Written' }",
		"    | { outcome: 'Unwritable'; message: string };",
		"export declare function writeJsonFile(path: string, value: unknown, context: string): JsonFileWriteOutcomeType;",
	}, "\n")
	subject := strings.Join([]string{
		"import { writeJsonFile } from '../structured-text/json/JsonFile';",
		"import { writeJsonFile as writeNexusJsonFile } from '../../vendor/nexus/source/structured-text/json/JsonFile';",
		"export function save(path: string) {",
		"    writeJsonFile(path, {}, 'lookalike');",
		"    writeNexusJsonFile(path, {}, 'nexus');",
		"}",
	}, "\n")
	files := map[string]string{
		"/repository/source/structured-text/json/JsonFile.ts": lookalike,
		"/repository/source/save/Save.ts":                     subject,
	}
	for fileName, fileText := range correctnessNoDiscardedOutcomeNexusFiles {
		files[fileName] = fileText
	}
	result := rule_testing.RunTypedFiles(test, CorrectnessNoDiscardedOutcome, files, "/repository/source/save/Save.ts")
	correctnessNoDiscardedOutcomeExpect(test, result, []correctnessNoDiscardedOutcomeFinding{
		correctnessNoDiscardedOutcomeWrite("writeNexusJsonFile(path, {}, 'nexus');"),
	})
}
