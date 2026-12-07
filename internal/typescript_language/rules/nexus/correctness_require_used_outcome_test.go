package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const correctnessRequireUsedOutcomeFile = "/repository/modules/garden/CorrectnessRequireUsedOutcome.ts"

// correctnessRequireUsedOutcomePrelude declares the producers the cases call. `ResultType` is Nexus's
// file system result in its own shape, an intersection arm beside an interface arm, so the arms the
// rule reads are the ones File's calls answer. `readSettings` is another house spelling with a field
// both arms carry, so a read of that field compiles and is still not a read of the outcome.
// `single`, `maybeSingle`, `sameWord` and `kinded` are the shapes that must stay silent: one object
// with an `outcome` property, alone or beside `undefined`; two arms naming one outcome, so nothing is
// left to tell apart; and a union discriminated on `kind`.
var correctnessRequireUsedOutcomePrelude = strings.Join([]string{
	"interface FailureInterface { readonly outcome: 'Failure'; readonly message: string }",
	"type ResultType<Fields extends object = object> = ({ readonly outcome: 'Success' } & Fields) | FailureInterface;",
	"declare const File: {",
	"    remove(path: string): ResultType<{ readonly removed: boolean }>;",
	"    write(path: string, text: string): ResultType;",
	"};",
	"declare const maybeFile: { remove?: (path: string) => ResultType };",
	"declare function removeLater(path: string): Promise<ResultType<{ readonly removed: boolean }>>;",
	"declare function readSettings(path: string):",
	"    { outcome: 'Read'; path: string; text: string } | { outcome: 'NoCohere'; path: string };",
	"declare function single(): { outcome: 'Success'; text: string };",
	"declare function maybeSingle(): { outcome: 'Success'; value: number } | undefined;",
	"declare function sameWord(): { outcome: 'Done'; a: number } | { outcome: 'Done'; b: string };",
	"declare function kinded(): { kind: 'Circle'; radius: number } | { kind: 'Square'; side: number };",
	"declare function use(value: unknown): void;",
	"declare function warn(message: string): void;",
	"declare function later(callback: () => void): void;",
	"declare function hook(callback: () => unknown): void;",
	"declare function hookAsync(callback: () => void | Promise<void>): void;",
	"declare function produce<Value>(make: () => Value): Value;",
	"declare const paths: string[];",
	"declare const path: string;",
	"declare const flag: boolean;",
	"",
}, "\n")

// correctnessRequireUsedOutcomeCase is one fixture: its source after the prelude, and each finding as
// its message id and the text of the call it points at, in source order.
type correctnessRequireUsedOutcomeCase struct {
	name     string
	source   []string
	findings [][2]string
}

func correctnessRequireUsedOutcomeRunCases(test *testing.T, prelude string, cases []correctnessRequireUsedOutcomeCase) {
	test.Helper()
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				CorrectnessRequireUsedOutcome,
				correctnessRequireUsedOutcomeFile,
				prelude+strings.Join(testCase.source, "\n")+"\n",
			)
			if len(testCase.findings) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			wantIds := make([]string, 0, len(testCase.findings))
			for _, finding := range testCase.findings {
				wantIds = append(wantIds, finding[0])
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
			sourceText := result.SourceFile.Text()
			for index, diagnostic := range result.Diagnostics {
				if len(diagnostic.Fixes) != 0 || len(diagnostic.Suggestions) != 0 {
					test.Fatalf("finding %d: expected no fix and no suggestion", index)
				}
				span := text.TrimWhitespace(sourceText[diagnostic.Range.Pos():diagnostic.Range.End()])
				if span != testCase.findings[index][1] {
					test.Fatalf("finding %d: expected the span %q, got %q", index, testCase.findings[index][1], span)
				}
			}
		})
	}
}

// TestCorrectnessRequireUsedOutcomeUsed is the passing baseline: every way an outcome is read, each
// silent, with the two shapes that are not outcomes.
func TestCorrectnessRequireUsedOutcomeUsed(test *testing.T) {
	test.Parallel()
	correctnessRequireUsedOutcomeRunCases(
		test,
		correctnessRequireUsedOutcomePrelude,
		[]correctnessRequireUsedOutcomeCase{
			{name: "binding read for its outcome", source: []string{
				"const removal = File.remove(path);",
				"if(removal.outcome === 'Failure') warn(removal.message);",
			}},
			{name: "binding read by element access", source: []string{
				"const removal = File.remove(path);",
				"use(removal['outcome']);",
			}},
			{name: "returned", source: []string{
				"function removeNow() { return File.remove(path); }",
				"use(removeNow);",
			}},
			{name: "returned from either branch", source: []string{
				"function save(fresh: boolean) { return fresh ? File.write(path, 'x') : File.remove(path); }",
				"use(save);",
			}},
			{name: "passed to a call", source: []string{"use(File.remove(path));"}},
			{name: "compared on outcome", source: []string{
				"if(File.remove(path).outcome === 'Failure') warn('kept');",
			}},
			{name: "destructure taking outcome", source: []string{
				"const { outcome } = File.remove(path);",
				"use(outcome);",
			}},
			{name: "destructure taking a rest", source: []string{
				"const { ...rest } = File.remove(path);",
				"use(rest);",
			}},
			{name: "binding thrown", source: []string{
				"function removeOrThrow() { const removal = File.remove(path); throw removal; }",
				"use(removeOrThrow);",
			}},
			{name: "binding spread", source: []string{
				"const removal = File.remove(path);",
				"use({ ...removal });",
			}},
			{name: "binding assigned onward", source: []string{
				"const removal = File.remove(path);",
				"const kept = removal;",
				"use(kept);",
			}},
			{name: "binding in a shorthand property", source: []string{
				"const removal = File.remove(path);",
				"use({ removal });",
			}},
			{name: "binding written then read", source: []string{
				"let removal: ResultType;",
				"removal = File.write(path, 'x');",
				"use(removal.outcome);",
			}},
			{name: "exported binding", source: []string{"export const removal = File.remove(path);"}},
			{name: "awaited and returned", source: []string{
				"async function removeNow() { return await removeLater(path); }",
				"use(removeNow);",
			}},
			{name: "awaited and passed", source: []string{
				"async function removeNow() { use(await removeLater(path)); }",
				"use(removeNow);",
			}},
			{name: "promise read through then", source: []string{
				"use(removeLater(path).then(removal => removal.outcome));",
			}},
			{name: "promise binding read through then", source: []string{
				"const pending = removeLater(path);",
				"use(pending.then(removal => removal.outcome));",
			}},
			{name: "arrow returning to a generic caller", source: []string{
				"const made = produce(() => File.remove(path));",
				"use(made.outcome);",
			}},
			{name: "arrow with no contextual type", source: []string{
				"const remover = () => File.remove(path);",
				"use(remover);",
			}},
			{name: "arrow whose caller returns unknown", source: []string{
				"hook(() => File.remove(path));",
			}},
			{name: "a single object with an outcome", source: []string{"single();"}},
			{name: "a single object with an outcome beside undefined", source: []string{"maybeSingle();"}},
			{name: "two arms naming one outcome", source: []string{"sameWord();"}},
			{name: "a union discriminated on kind", source: []string{"kinded();"}},
		},
	)
}

// TestCorrectnessRequireUsedOutcomeStatement is each statement that drops an outcome.
func TestCorrectnessRequireUsedOutcomeStatement(test *testing.T) {
	test.Parallel()
	correctnessRequireUsedOutcomeRunCases(
		test,
		correctnessRequireUsedOutcomePrelude,
		[]correctnessRequireUsedOutcomeCase{
			{name: "a bare call", source: []string{"File.remove(path);"}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "File.remove(path)"},
			}},
			{name: "another spelling", source: []string{"readSettings(path);"}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "readSettings(path)"},
			}},
			{name: "an awaited promise", source: []string{
				"async function removeNow() { await removeLater(path); }",
				"use(removeNow);",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "removeLater(path)"},
			}},
			{name: "an optional call", source: []string{"maybeFile.remove?.(path);"}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "maybeFile.remove?.(path)"},
			}},
			{name: "a void", source: []string{"void File.remove(path);"}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "File.remove(path)"},
			}},
			{name: "the left of a comma", source: []string{"File.remove(path), use(path);"}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "File.remove(path)"},
			}},
			{name: "either side of a logical", source: []string{
				"flag && File.write(path, 'x');",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "File.write(path, 'x')"},
			}},
			{name: "a block body", source: []string{
				"paths.forEach(each => { File.remove(each); });",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "File.remove(each)"},
			}},
		},
	)
}

// TestCorrectnessRequireUsedOutcomeVoidCallback is each concise arrow handing an outcome to a caller
// that drops it.
func TestCorrectnessRequireUsedOutcomeVoidCallback(test *testing.T) {
	test.Parallel()
	correctnessRequireUsedOutcomeRunCases(
		test,
		correctnessRequireUsedOutcomePrelude,
		[]correctnessRequireUsedOutcomeCase{
			{name: "forEach", source: []string{"paths.forEach(each => File.remove(each));"}, findings: [][2]string{
				{correctnessRequireUsedOutcomeVoidCallbackId, "File.remove(each)"},
			}},
			{name: "a callback returning void", source: []string{
				"later(() => File.write(path, 'x'));",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeVoidCallbackId, "File.write(path, 'x')"},
			}},
			{name: "a callback returning void or a promise", source: []string{
				"hookAsync(() => File.remove(path));",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeVoidCallbackId, "File.remove(path)"},
			}},
			{name: "an async arrow awaiting", source: []string{
				"paths.forEach(async each => await removeLater(each));",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeVoidCallbackId, "removeLater(each)"},
			}},
		},
	)
}

// TestCorrectnessRequireUsedOutcomeNeverRead is each outcome kept or read and never asked whether it
// failed.
func TestCorrectnessRequireUsedOutcomeNeverRead(test *testing.T) {
	test.Parallel()
	correctnessRequireUsedOutcomeRunCases(
		test,
		correctnessRequireUsedOutcomePrelude,
		[]correctnessRequireUsedOutcomeCase{
			{name: "a binding never read", source: []string{
				"const removal = File.remove(path);",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeUnreadId, "File.remove(path)"},
			}},
			{name: "a binding read only for another field", source: []string{
				"const settings = readSettings(path);",
				"use(settings.path);",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeUnreadId, "readSettings(path)"},
			}},
			{name: "a binding read only by element access to another field", source: []string{
				"const settings = readSettings(path);",
				"use(settings['path']);",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeUnreadId, "readSettings(path)"},
			}},
			{name: "a binding read only in a void callback", source: []string{
				"const removal = File.remove(path);",
				"later(() => removal);",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeUnreadId, "File.remove(path)"},
			}},
			{name: "a binding written and never read", source: []string{
				"let removal: ResultType;",
				"removal = File.write(path, 'x');",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeUnreadId, "File.write(path, 'x')"},
			}},
			{name: "a direct read of another field", source: []string{
				"use(readSettings(path).path);",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeUnreadId, "readSettings(path)"},
			}},
			{name: "a destructure taking only another field", source: []string{
				"const { path: settingsPath } = readSettings(path);",
				"use(settingsPath);",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeUnreadId, "readSettings(path)"},
			}},
			{name: "an awaited binding never read", source: []string{
				"async function removeNow() { const removal = await removeLater(path); }",
				"use(removeNow);",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeUnreadId, "removeLater(path)"},
			}},
			{name: "a promise binding awaited as a statement", source: []string{
				"async function removeNow() { const pending = removeLater(path); await pending; }",
				"use(removeNow);",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeUnreadId, "removeLater(path)"},
			}},
		},
	)
}

// TestCorrectnessRequireUsedOutcomeMessage pins the message's naming of the call: the callee as written.
func TestCorrectnessRequireUsedOutcomeMessage(test *testing.T) {
	test.Parallel()
	result := rule_testing.RunTyped(
		test,
		CorrectnessRequireUsedOutcome,
		correctnessRequireUsedOutcomeFile,
		correctnessRequireUsedOutcomePrelude+"File.remove(path);\n",
	)
	rule_testing.ExpectFindings(test, result, correctnessRequireUsedOutcomeStatementId)
	if !strings.HasPrefix(result.Diagnostics[0].Message.Description, "`File.remove` returns an outcome") {
		test.Fatalf("expected the message to name `File.remove`, got %q", result.Diagnostics[0].Message.Description)
	}
}

// correctnessRequireUsedOutcomeJsonPrelude declares Nexus's five JSON and package.json outcome types and
// their producers, in the shapes Nexus gives them, with the weather station's names the cases use: the
// first dropped outcomes the house found were these, four state writes. This rule reads an outcome from
// its shape, so the declarations sit in the subject file rather than in a Nexus folder.
var correctnessRequireUsedOutcomeJsonPrelude = strings.Join([]string{
	"type JsonParseOutcomeType<ValueType = unknown> =",
	"    { outcome: 'Parsed'; value: ValueType } | { outcome: 'Invalid'; message: string };",
	"declare function parseJson<ValueType = unknown>(text: string, label: string): JsonParseOutcomeType<ValueType>;",
	"type JsoncParseOutcomeType<ValueType = unknown> =",
	"    { outcome: 'Parsed'; value: ValueType } | { outcome: 'Invalid'; message: string };",
	"declare function parseJsonc<ValueType = unknown>(text: string, label: string): JsoncParseOutcomeType<ValueType>;",
	"type JsonFileReadOutcomeType<ValueType = unknown> =",
	"    | { outcome: 'Parsed'; value: ValueType }",
	"    | { outcome: 'Unreadable'; message: string }",
	"    | { outcome: 'Invalid'; message: string };",
	"declare function readJsonFile<ValueType = unknown>(",
	"    filePath: string,",
	"    label: string,",
	"): JsonFileReadOutcomeType<ValueType>;",
	"type JsonFileWriteOutcomeType =",
	"    | { outcome: 'Written' }",
	"    | { outcome: 'Unwritable'; message: string };",
	"declare function writeJsonFile(",
	"    filePath: string,",
	"    value: unknown,",
	"    label: string,",
	"    options?: { mode?: number },",
	"): JsonFileWriteOutcomeType;",
	"type PackageJsonReadOutcomeType<ValueType = unknown> =",
	"    { outcome: 'Read'; value: ValueType } | { outcome: 'Missing' } | { outcome: 'Invalid'; message: string };",
	"declare function readPackageJson(folderPath: string): PackageJsonReadOutcomeType;",
	"declare const console: { warn(message: string): void };",
	"declare const statePath: string;",
	"declare const state: { lastReadingAt: Record<string, string> };",
	"declare const text: string;",
	"declare const flag: boolean;",
	"declare const items: string[];",
	"declare function use(value: unknown): void;",
	"",
}, "\n")

// TestCorrectnessRequireUsedOutcomeStationSaves are four saves in a weather station's code: each writes a
// state file with a bare `writeJsonFile(...)` in a function returning `void`, written or inferred. Before
// its fix each is reported at the write; after, the outcome is kept and its `Unwritable` arm handled, and
// each is silent.
func TestCorrectnessRequireUsedOutcomeStationSaves(test *testing.T) {
	test.Parallel()
	correctnessRequireUsedOutcomeRunCases(
		test,
		correctnessRequireUsedOutcomeJsonPrelude,
		[]correctnessRequireUsedOutcomeCase{
			{name: "saveCursor before", source: []string{
				"export function saveCursor(cursor: { lastReadingAt: Record<string, string> }): void {",
				"    writeJsonFile(statePath, cursor, 'station cursor');",
				"}",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "writeJsonFile(statePath, cursor, 'station cursor')"},
			}},
			{name: "saveCursor after", source: []string{
				"export function saveCursor(cursor: { lastReadingAt: Record<string, string> }): void {",
				"    const cursorWrite = writeJsonFile(statePath, cursor, 'station cursor');",
				"    if(cursorWrite.outcome === 'Unwritable') {",
				"        console.warn(cursorWrite.message);",
				"    }",
				"}",
			}},
			{name: "saveAlarmLedger before", source: []string{
				"declare const alarmLedgerPath: string;",
				"export function saveAlarmLedger(ledger: Record<string, number[]>): void {",
				"    writeJsonFile(alarmLedgerPath, ledger, 'frost alarm ledger');",
				"}",
			}, findings: [][2]string{
				{
					correctnessRequireUsedOutcomeStatementId,
					"writeJsonFile(alarmLedgerPath, ledger, 'frost alarm ledger')",
				},
			}},
			{name: "saveAlarmLedger after", source: []string{
				"declare const alarmLedgerPath: string;",
				"export function saveAlarmLedger(ledger: Record<string, number[]>): void {",
				"    const ledgerWrite = writeJsonFile(alarmLedgerPath, ledger, 'frost alarm ledger');",
				"    if(ledgerWrite.outcome === 'Unwritable') {",
				"        throw new Error(ledgerWrite.message);",
				"    }",
				"}",
			}},
			{name: "saveCalibrationState before", source: []string{
				"declare const calibrationStatePath: string;",
				"export function saveCalibrationState(calibration: { lastRun: string | null }) {",
				"    calibration.lastRun = 'today';",
				"    writeJsonFile(calibrationStatePath, calibration, 'calibration state');",
				"}",
			}, findings: [][2]string{
				{
					correctnessRequireUsedOutcomeStatementId,
					"writeJsonFile(calibrationStatePath, calibration, 'calibration state')",
				},
			}},
			{name: "saveCalibrationState after", source: []string{
				"declare const calibrationStatePath: string;",
				"export function saveCalibrationState(calibration: { lastRun: string | null }) {",
				"    calibration.lastRun = 'today';",
				"    const calibrationWrite = writeJsonFile(calibrationStatePath, calibration, 'calibration state');",
				"    if(calibrationWrite.outcome === 'Unwritable') console.warn(calibrationWrite.message);",
				"}",
			}},
			{name: "recordSensorSummary before", source: []string{
				"declare function getDailySummaryPath(day: string): string;",
				"export function recordSensorSummary(day: string, summaries: Record<string, string>): void {",
				"    writeJsonFile(getDailySummaryPath(day), summaries, `daily summary ${day}`);",
				"}",
			}, findings: [][2]string{
				{
					correctnessRequireUsedOutcomeStatementId,
					"writeJsonFile(getDailySummaryPath(day), summaries, `daily summary ${day}`)",
				},
			}},
			{name: "recordSensorSummary after", source: []string{
				"declare function getDailySummaryPath(day: string): string;",
				"export function recordSensorSummary(day: string, summaries: Record<string, string>): void {",
				"    const summaryWrite = writeJsonFile(getDailySummaryPath(day), summaries, `daily summary ${day}`);",
				"    if(summaryWrite.outcome === 'Unwritable') console.warn(summaryWrite.message);",
				"}",
			}},
		},
	)
}

// TestCorrectnessRequireUsedOutcomeNexusJsonDropped is each Nexus JSON outcome dropped as a statement,
// through a wrapper, a method, an optional call or a wider union, and dropped by a `void` and by a
// project's own alias of the same shape, each reported at the call.
func TestCorrectnessRequireUsedOutcomeNexusJsonDropped(test *testing.T) {
	test.Parallel()
	correctnessRequireUsedOutcomeRunCases(
		test,
		correctnessRequireUsedOutcomeJsonPrelude,
		[]correctnessRequireUsedOutcomeCase{
			{name: "a JSON parse", source: []string{"parseJson(text, 'anemometer packet');"}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "parseJson(text, 'anemometer packet')"},
			}},
			{name: "a JSONC parse", source: []string{
				"parseJsonc(text, 'StationSettings.jsonc');",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "parseJsonc(text, 'StationSettings.jsonc')"},
			}},
			{name: "a file read with a type argument", source: []string{
				"readJsonFile<{ lastReadingAt: Record<string, string> }>(statePath, 'station cursor');",
			}, findings: [][2]string{
				{
					correctnessRequireUsedOutcomeStatementId,
					"readJsonFile<{ lastReadingAt: Record<string, string> }>(statePath, 'station cursor')",
				},
			}},
			{name: "a package.json read", source: []string{"readPackageJson('package.json');"}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "readPackageJson('package.json')"},
			}},
			{name: "a write with a mode, inside parentheses", source: []string{
				"(writeJsonFile(statePath, state, 'rain gauge totals', { mode: 0o600 }));",
			}, findings: [][2]string{
				{
					correctnessRequireUsedOutcomeStatementId,
					"writeJsonFile(statePath, state, 'rain gauge totals', { mode: 0o600 })",
				},
			}},
			{name: "a wrapper with an inferred return type", source: []string{
				"function saveState() {",
				"    return writeJsonFile(statePath, state, 'station cursor');",
				"}",
				"saveState();",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "saveState()"},
			}},
			{name: "an async wrapper awaited", source: []string{
				"async function saveState(): Promise<JsonFileWriteOutcomeType> {",
				"    return writeJsonFile(statePath, state, 'station cursor');",
				"}",
				"export async function poll() {",
				"    await saveState();",
				"}",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "saveState()"},
			}},
			{name: "a method on a store", source: []string{
				"class StateStore {",
				"    save(): JsonFileWriteOutcomeType {",
				"        return writeJsonFile(statePath, state, 'station cursor');",
				"    }",
				"}",
				"export function poll(store: StateStore) {",
				"    store.save();",
				"}",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "store.save()"},
			}},
			{name: "an optional call on a store that may be missing", source: []string{
				"interface StateStoreInterface { save(): JsonFileWriteOutcomeType }",
				"export function poll(store: StateStoreInterface | undefined) {",
				"    store?.save();",
				"}",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "store?.save()"},
			}},
			{name: "a project union adding an arm", source: []string{
				"type StateSaveOutcomeType = JsonFileWriteOutcomeType | { outcome: 'Skipped' };",
				"declare function saveIfChanged(): StateSaveOutcomeType;",
				"saveIfChanged();",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "saveIfChanged()"},
			}},
			{name: "in a loop and a branch", source: []string{
				"for(const each of items) {",
				"    writeJsonFile(each, state, 'each');",
				"}",
				"if(flag) writeJsonFile(statePath, state, 'flagged');",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "writeJsonFile(each, state, 'each')"},
				{correctnessRequireUsedOutcomeStatementId, "writeJsonFile(statePath, state, 'flagged')"},
			}},
			{name: "a void", source: []string{
				"void writeJsonFile(statePath, state, 'scratch cache');",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "writeJsonFile(statePath, state, 'scratch cache')"},
			}},
			{name: "a project's own outcome of the same shape", source: []string{
				"type LocalParseOutcomeType =",
				"    { outcome: 'Parsed'; value: unknown } | { outcome: 'Invalid'; message: string };",
				"declare function parseLocally(text: string): LocalParseOutcomeType;",
				"parseLocally(text);",
			}, findings: [][2]string{
				{correctnessRequireUsedOutcomeStatementId, "parseLocally(text)"},
			}},
		},
	)
}

// TestCorrectnessRequireUsedOutcomeNexusJsonUsed is each Nexus JSON outcome read, returned, handed on
// or caught, and the values beside them that are not outcomes, each silent.
func TestCorrectnessRequireUsedOutcomeNexusJsonUsed(test *testing.T) {
	test.Parallel()
	correctnessRequireUsedOutcomeRunCases(
		test,
		correctnessRequireUsedOutcomeJsonPrelude,
		[]correctnessRequireUsedOutcomeCase{
			{name: "returned to the caller", source: []string{
				"export function save(): JsonFileWriteOutcomeType {",
				"    return writeJsonFile(statePath, state, 'station cursor');",
				"}",
			}},
			{name: "kept and handed on", source: []string{
				"const stateWrite = writeJsonFile(statePath, state, 'station cursor');",
				"use(stateWrite);",
			}},
			{name: "a read whose failure arms are handled", source: []string{
				"export function load() {",
				"    const outcome = readJsonFile(statePath, 'station cursor');",
				"    if(outcome.outcome === 'Unreadable') return {};",
				"    return outcome.outcome === 'Parsed' ? outcome.value : {};",
				"}",
			}},
			{name: "an arrow returning the outcome to map", source: []string{
				"export const outcomes = items.map((each) => writeJsonFile(each, state, 'each'));",
			}},
			{name: "an unawaited async wrapper caught", source: []string{
				"async function saveState(): Promise<JsonFileWriteOutcomeType> {",
				"    return writeJsonFile(statePath, state, 'station cursor');",
				"}",
				"saveState().catch(use);",
			}},
			{name: "a value narrowed to the success arm", source: []string{
				"declare function markWritten(): Extract<JsonFileWriteOutcomeType, { outcome: 'Written' }>;",
				"markWritten();",
			}},
			{name: "a call returning nothing", source: []string{"console.warn('nothing to save');"}},
			{name: "a read of the outcome field as a statement", source: []string{
				"export function check(outcome: JsonFileReadOutcomeType) {",
				"    outcome.outcome;",
				"}",
			}},
		},
	)
}
