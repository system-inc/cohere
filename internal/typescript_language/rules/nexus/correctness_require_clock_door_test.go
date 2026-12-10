package nexus

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// clockDoorSubject is the file each case judges, a module of the product.
const clockDoorSubject = "source/orders/Orders.ts"

// clockDoorClockFile is where the fixture's `paths` map `@nexus/source/time/Clock`.
const clockDoorClockFile = "libraries/nexus/source/time/Clock.ts"

// clockDoorTsconfig is a project that reaches nexus by its alias, as every Structure project does, with the DOM's
// globals, which declare `performance`, `setTimeout` and `setInterval` as a browser has them.
const clockDoorTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022", "DOM"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts"]
}`

// clockDoorClockFixture stands in for nexus's Clock: the clock in effect, the time now on it as a Date, and a name a
// file can import from the module first.
const clockDoorClockFixture = `
export interface ClockTimerInterface {
    readonly cancel: () => void;
}
export interface ClockInterface {
    readonly nowInMilliseconds: () => number;
    readonly elapsedInMilliseconds: () => number;
    readonly schedule: (work: () => void, delayInMilliseconds: number) => ClockTimerInterface;
}
declare const clockInEffect: ClockInterface;
export function currentClock(): ClockInterface {
    return clockInEffect;
}
export function runWithClock<Result>(clock: ClockInterface, work: () => Result): Result {
    void clock;
    return work();
}
export function currentDate(): Date {
    return new Date(currentClock().nowInMilliseconds());
}
`

// clockDoorWorld is what the product's code calls, in a module of its own: a helper, and a value named as a global is.
const clockDoorWorld = `
export function helper(value: number): number {
    return value;
}
export const performance = { now: (): number => 1 };
`

// clockDoorOtherNexus are two more of nexus's modules, one whose specifier sorts before the clock's and one after, so
// a case can place the import between them.
var clockDoorOtherNexus = map[string]string{
	"libraries/nexus/source/coordination/Delay.ts": "export function delay(milliseconds: number): number {\n" +
		"    return milliseconds;\n}\n",
	"libraries/nexus/source/values/Values.ts": "export const zero = 0;\n",
}

// clockDoorFiles is the fixture's program with source as the subject at subject, and any other files a case adds.
func clockDoorFiles(subject string, source string, others map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":         clockDoorTsconfig,
		clockDoorClockFile:      clockDoorClockFixture,
		"source/world/World.ts": clockDoorWorld,
	}
	for name, contents := range clockDoorOtherNexus {
		files[name] = contents
	}
	for name, contents := range others {
		files[name] = contents
	}
	files[subject] = source
	return files
}

// clockDoorFixedThroughTheFixPass is the subject after the rule's fixes are driven through the fix pass to its
// fixpoint, the rule asked again over each pass's text, as a run does. Where two findings each carry the import,
// this is what shows it is written once.
func clockDoorFixedThroughTheFixPass(test *testing.T, files map[string]string, subject string) string {
	test.Helper()
	result, fixTextError := edit.FixText(
		"/"+subject,
		rule_testing.FixtureText(files[subject]),
		func(_ string, text string) ([]edit.Proposal, error) {
			next := map[string]string{}
			for name, contents := range files {
				next[name] = contents
			}
			next[subject] = text
			ran := rule_testing.RunTypedFiles(test, CorrectnessRequireClockDoor, next, subject)
			return edit.ProposalsFrom(ran.Diagnostics), nil
		},
		edit.DefaultMaxPasses,
	)
	if fixTextError != nil {
		test.Fatalf("the fix pass failed: %v", fixTextError)
	}
	if !result.Converged {
		test.Fatalf("the fix pass did not converge in %d passes", result.Passes)
	}
	return result.Text
}

// expectClockDoorTypeChecks builds the fixture with the subject's fixed text and fails the test on any type error,
// so a fix is shown to write code the compiler accepts: the call, and the import that brings its name in.
func expectClockDoorTypeChecks(test *testing.T, files map[string]string, subject string, fixed string) {
	test.Helper()
	directory := test.TempDir()
	for name, contents := range files {
		if name == subject {
			contents = fixed
		}
		filePath := filepath.Join(directory, name)
		if createError := os.MkdirAll(filepath.Dir(filePath), 0o755); createError != nil {
			test.Fatalf("creating the folder for %s: %v", name, createError)
		}
		if writeError := os.WriteFile(filePath, []byte(rule_testing.FixtureText(contents)), 0o644); writeError != nil {
			test.Fatalf("writing %s: %v", name, writeError)
		}
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
		CurrentDirectory:      directory,
		SingleThreaded:        true,
	})
	if buildError != nil {
		test.Fatalf("building the fixed program: %v", buildError)
	}
	diagnostics := graph.Program.GetSemanticDiagnostics(context.Background(), nil)
	for _, diagnostic := range diagnostics {
		test.Errorf("the fixed program has a type error: %s", diagnostic.String())
	}
	if len(diagnostics) > 0 {
		test.Fatalf("the fixed source:\n%s", fixed)
	}
}

// clockDoorFixedCase is one read the rule reports and fixes, in a file at subject.
type clockDoorFixedCase struct {
	name    string
	subject string
	source  string
	wantId  string
	fixed   string
}

// clockDoorStampImport is the import a file that imported nothing gets for `currentClock`, in its organized group.
const clockDoorStampImport = "// Dependencies - Nexus\nimport { currentClock } from '@nexus/source/time/Clock';\n\n"

// clockDoorDateImport is the import a file that imported nothing gets for `currentDate`, in its organized group.
const clockDoorDateImport = "// Dependencies - Nexus\nimport { currentDate } from '@nexus/source/time/Clock';\n\n"

// clockDoorFixedCases are each read the rule fixes, each spelling of it, and each kind of file it judges: a module of
// the product, a test, a file in a `tests` folder, and nexus's own source outside its native files.
func clockDoorFixedCases() []clockDoorFixedCase {
	stamp := "export function stamp(): number {\n    return Date.now();\n}\n"
	stampFixed := clockDoorStampImport + "export function stamp(): number {\n" +
		"    return currentClock().nowInMilliseconds();\n}\n"
	return []clockDoorFixedCase{
		{"Date.now()", clockDoorSubject, stamp, "dateNow", stampFixed},
		{"new Date()", clockDoorSubject,
			"export function today(): Date {\n    return new Date();\n}\n", "newDate",
			clockDoorDateImport + "export function today(): Date {\n    return currentDate();\n}\n"},
		{"new Date with no parentheses", clockDoorSubject,
			"export function today(): number {\n    return (new Date).getTime();\n}\n", "newDate",
			clockDoorDateImport + "export function today(): number {\n    return (currentDate()).getTime();\n}\n"},
		{"performance.now()", clockDoorSubject,
			"export function begin(): number {\n    return performance.now();\n}\n", "performanceNow",
			clockDoorStampImport + "export function begin(): number {\n" +
				"    return currentClock().elapsedInMilliseconds();\n}\n"},
		{"globalThis.Date.now()", clockDoorSubject,
			"export function stamp(): number {\n    return globalThis.Date.now();\n}\n", "dateNow", stampFixed},
		{"globalThis.performance.now()", clockDoorSubject,
			"export function begin(): number {\n    return globalThis.performance.now();\n}\n", "performanceNow",
			clockDoorStampImport + "export function begin(): number {\n" +
				"    return currentClock().elapsedInMilliseconds();\n}\n"},
		{"a test", "source/orders/Orders.test.ts", stamp, "dateNow", stampFixed},
		{"a file in a tests folder", "tests/orders/OrderFixtures.ts", stamp, "dateNow", stampFixed},
		{"nexus's own source", "libraries/nexus/source/time/StopWatch.ts", stamp, "dateNow", stampFixed},
		{"a file outside nexus named as nexus's native files are", "source/orders/NativeOrders.ts", stamp, "dateNow",
			stampFixed},
	}
}

// TestCorrectnessRequireClockDoorFixesEachRead is the positive baseline: every read of the machine's clock the rule
// fixes is reported, rewritten to its reading on the clock in effect with the import written above it, and the fixed
// program type-checks.
func TestCorrectnessRequireClockDoorFixesEachRead(test *testing.T) {
	test.Parallel()
	for _, fixedCase := range clockDoorFixedCases() {
		test.Run(fixedCase.name, func(test *testing.T) {
			test.Parallel()
			files := clockDoorFiles(fixedCase.subject, fixedCase.source, nil)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireClockDoor, files, fixedCase.subject)
			rule_testing.ExpectFindings(test, result, fixedCase.wantId)
			rule_testing.ExpectFixedSource(test, result, fixedCase.fixed)
			expectClockDoorTypeChecks(test, files, fixedCase.subject, fixedCase.fixed)
		})
	}
}

// TestCorrectnessRequireClockDoorWritesTheImportOnceForTwoFindings: each finding carries the import with its call, the
// fix pass applies the first, and the second, asked again over a file that imports the name, lands with no import of
// its own, so the import is written once.
func TestCorrectnessRequireClockDoorWritesTheImportOnceForTwoFindings(test *testing.T) {
	test.Parallel()
	source := "export function elapsed(): number {\n    const startedAt = Date.now();\n" +
		"    return Date.now() - startedAt;\n}\n"
	files := clockDoorFiles(clockDoorSubject, source, nil)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireClockDoor, files, clockDoorSubject)
	rule_testing.ExpectFindings(test, result, "dateNow", "dateNow")
	for index, diagnostic := range result.Diagnostics {
		if len(diagnostic.Fixes) != 1 {
			test.Fatalf("finding %d carries %d fixes, want its call and import as one", index, len(diagnostic.Fixes))
		}
	}
	want := clockDoorStampImport + "export function elapsed(): number {\n" +
		"    const startedAt = currentClock().nowInMilliseconds();\n" +
		"    return currentClock().nowInMilliseconds() - startedAt;\n}\n"
	fixed := clockDoorFixedThroughTheFixPass(test, files, clockDoorSubject)
	if fixed != want {
		test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, want)
	}
	expectClockDoorTypeChecks(test, files, clockDoorSubject, fixed)
}

// TestCorrectnessRequireClockDoorImportsBothNamesOnce: a file reading the time both ways ends with one import naming
// both, in the order the names sort.
func TestCorrectnessRequireClockDoorImportsBothNamesOnce(test *testing.T) {
	test.Parallel()
	source := "export function stamps(): [number, Date] {\n    return [Date.now(), new Date()];\n}\n"
	files := clockDoorFiles(clockDoorSubject, source, nil)
	want := "// Dependencies - Nexus\nimport { currentClock, currentDate } from '@nexus/source/time/Clock';\n\n" +
		"export function stamps(): [number, Date] {\n" +
		"    return [currentClock().nowInMilliseconds(), currentDate()];\n}\n"
	fixed := clockDoorFixedThroughTheFixPass(test, files, clockDoorSubject)
	if fixed != want {
		test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, want)
	}
	expectClockDoorTypeChecks(test, files, clockDoorSubject, fixed)
}

// clockDoorImportCase is one file whose fix writes its import in a particular place.
type clockDoorImportCase struct {
	name   string
	source string
	fixed  string
}

// clockDoorImportCases are each place the import goes: joined into the module's import in the order the names sort,
// on one line and a name a line, beside an import of the module it can't join, among nexus's other imports by
// specifier, as a new group before a later group's header and after an earlier one's, after the section of a file
// that writes no headers, and below a file's description.
func clockDoorImportCases() []clockDoorImportCase {
	body := "export function stamp(): number {\n    return runWithClock(currentClockOf(), () => Date.now());\n}\n"
	fixedBody := "export function stamp(): number {\n" +
		"    return runWithClock(currentClockOf(), () => currentClock().nowInMilliseconds());\n}\n"
	local := "function currentClockOf(): ClockInterface {\n    throw new Error('no clock');\n}\n"
	plain := "export function stamp(): number {\n    return helper(Date.now());\n}\n"
	plainFixed := "export function stamp(): number {\n    return helper(currentClock().nowInMilliseconds());\n}\n"
	return []clockDoorImportCase{
		{"joined on one line",
			"// Dependencies - Nexus\n" +
				"import { type ClockInterface, runWithClock } from '@nexus/source/time/Clock';\n\n" +
				local + body,
			"// Dependencies - Nexus\n" +
				"import { type ClockInterface, currentClock, runWithClock } from '@nexus/source/time/Clock';\n\n" +
				local + fixedBody},
		{"joined a name a line",
			"// Dependencies - Nexus\nimport {\n    type ClockInterface,\n    runWithClock,\n" +
				"} from '@nexus/source/time/Clock';\n\n" +
				local + body,
			"// Dependencies - Nexus\nimport {\n    type ClockInterface,\n    currentClock,\n    runWithClock,\n" +
				"} from '@nexus/source/time/Clock';\n\n" + local + fixedBody},
		{"joined at the end",
			"// Dependencies - Nexus\nimport { type ClockInterface } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(clock: ClockInterface): number {\n" +
				"    return clock.nowInMilliseconds() + Date.now();\n}\n",
			"// Dependencies - Nexus\n" +
				"import { type ClockInterface, currentClock } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(clock: ClockInterface): number {\n" +
				"    return clock.nowInMilliseconds() + currentClock().nowInMilliseconds();\n}\n"},
		{"beside a type-only import of the module",
			"// Dependencies - Nexus\nimport type { ClockInterface } from '@nexus/source/time/Clock';\n" +
				"import { runWithClock } from '@nexus/source/time/Clock';\n\n" + local + body,
			"// Dependencies - Nexus\nimport type { ClockInterface } from '@nexus/source/time/Clock';\n" +
				"import { currentClock, runWithClock } from '@nexus/source/time/Clock';\n\n" + local + fixedBody},
		{"after a type-only import it can't join",
			"// Dependencies - Nexus\nimport type { ClockInterface } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(clock: ClockInterface): number {\n" +
				"    return clock.nowInMilliseconds() + Date.now();\n}\n",
			"// Dependencies - Nexus\nimport type { ClockInterface } from '@nexus/source/time/Clock';\n" +
				"import { currentClock } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(clock: ClockInterface): number {\n" +
				"    return clock.nowInMilliseconds() + currentClock().nowInMilliseconds();\n}\n"},
		{"among nexus's imports by specifier",
			"// Dependencies - Nexus\nimport { delay } from '@nexus/source/coordination/Delay';\n" +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				"export function stamp(): number {\n    return delay(zero) + Date.now();\n}\n",
			"// Dependencies - Nexus\nimport { delay } from '@nexus/source/coordination/Delay';\n" +
				"import { currentClock } from '@nexus/source/time/Clock';\n" +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				"export function stamp(): number {\n    return delay(zero) + currentClock().nowInMilliseconds();\n}\n"},
		{"first among nexus's imports, below the group's header",
			"// Dependencies - Nexus\n" +
				"// cohere-disable-next-line nexus/import-require-module-alias -- the fixture's own reason\n" +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				"export function stamp(): number {\n    return zero + Date.now();\n}\n",
			"// Dependencies - Nexus\nimport { currentClock } from '@nexus/source/time/Clock';\n" +
				"// cohere-disable-next-line nexus/import-require-module-alias -- the fixture's own reason\n" +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				"export function stamp(): number {\n    return zero + currentClock().nowInMilliseconds();\n}\n"},
		{"a new group before a later group",
			"// Dependencies - Utilities\nimport { helper } from '../world/World';\n\n" + plain,
			"// Dependencies - Nexus\nimport { currentClock } from '@nexus/source/time/Clock';\n\n" +
				"// Dependencies - Utilities\nimport { helper } from '../world/World';\n\n" + plainFixed},
		{"a new group after an earlier group",
			"// Dependencies - Project\nimport { helper } from '../world/World';\n\n" + plain,
			"// Dependencies - Project\nimport { helper } from '../world/World';\n\n" +
				"// Dependencies - Nexus\nimport { currentClock } from '@nexus/source/time/Clock';\n\n" + plainFixed},
		{"after the section of a file that writes no headers",
			"import { helper } from '../world/World';\n\n" + plain,
			"import { helper } from '../world/World';\nimport { currentClock } from '@nexus/source/time/Clock';\n\n" +
				plainFixed},
		{"below a file's description",
			"// Where an order is stamped.\n\n// The time an order was placed.\nexport const placedAt = Date.now();\n",
			"// Where an order is stamped.\n\n" + clockDoorStampImport +
				"// The time an order was placed.\nexport const placedAt = currentClock().nowInMilliseconds();\n"},
	}
}

// TestCorrectnessRequireClockDoorWritesTheImportWhereTheHouseOrdersIt: each fix's import lands where the house's
// import rules want it, and the fixed program type-checks.
func TestCorrectnessRequireClockDoorWritesTheImportWhereTheHouseOrdersIt(test *testing.T) {
	test.Parallel()
	for _, importCase := range clockDoorImportCases() {
		test.Run(importCase.name, func(test *testing.T) {
			test.Parallel()
			files := clockDoorFiles(clockDoorSubject, importCase.source, nil)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireClockDoor, files, clockDoorSubject)
			rule_testing.ExpectFindings(test, result, "dateNow")
			rule_testing.ExpectFixedSource(test, result, importCase.fixed)
			expectClockDoorTypeChecks(test, files, clockDoorSubject, importCase.fixed)
		})
	}
}

// TestCorrectnessRequireClockDoorNeedsNoImportWhereTheNameIsInScope: a file that imports the name already gets the
// call alone.
func TestCorrectnessRequireClockDoorNeedsNoImportWhereTheNameIsInScope(test *testing.T) {
	test.Parallel()
	source := "// Dependencies - Nexus\nimport { currentClock as clockInEffect } from '@nexus/source/time/Clock';\n\n" +
		"export function stamp(): number {\n    return clockInEffect().elapsedInMilliseconds() + Date.now();\n}\n"
	files := clockDoorFiles(clockDoorSubject, source, nil)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireClockDoor, files, clockDoorSubject)
	rule_testing.ExpectFindings(test, result, "dateNow")
	// The local name is the alias, so `currentClock` isn't in scope and is imported beside it, after it, since two
	// specifiers of one exported name sort by their local names.
	want := "// Dependencies - Nexus\n" +
		"import { currentClock as clockInEffect, currentClock } from '@nexus/source/time/Clock';\n\n" +
		"export function stamp(): number {\n" +
		"    return clockInEffect().elapsedInMilliseconds() + currentClock().nowInMilliseconds();\n}\n"
	rule_testing.ExpectFixedSource(test, result, want)
	expectClockDoorTypeChecks(test, files, clockDoorSubject, want)

	inScope := "// Dependencies - Nexus\nimport { currentClock } from '@nexus/source/time/Clock';\n\n" +
		"export function stamp(): number {\n    return currentClock().elapsedInMilliseconds() + Date.now();\n}\n"
	inScopeFiles := clockDoorFiles(clockDoorSubject, inScope, nil)
	inScopeResult := rule_testing.RunTypedFiles(test, CorrectnessRequireClockDoor, inScopeFiles, clockDoorSubject)
	rule_testing.ExpectFindings(test, inScopeResult, "dateNow")
	inScopeWant := "// Dependencies - Nexus\nimport { currentClock } from '@nexus/source/time/Clock';\n\n" +
		"export function stamp(): number {\n" +
		"    return currentClock().elapsedInMilliseconds() + currentClock().nowInMilliseconds();\n}\n"
	rule_testing.ExpectFixedSource(test, inScopeResult, inScopeWant)
	expectClockDoorTypeChecks(test, inScopeFiles, clockDoorSubject, inScopeWant)
}

// clockDoorUnfixedCase is one read the rule reports with no fix, in a file at subject, under the note that says why
// where there is one.
type clockDoorUnfixedCase struct {
	name     string
	subject  string
	source   string
	others   map[string]string
	tsconfig string
	wantIds  []string
	wantNote string
}

// clockDoorNodeTsconfig is a project with no DOM, whose timers and `performance` come from a declaration in the
// shape `@types/node` writes them, inside `declare global`.
const clockDoorNodeTsconfig = `{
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

// clockDoorNodeGlobals declares Node's timers and `performance` as `@types/node` does, globals declared from a module.
const clockDoorNodeGlobals = `
export {};
declare global {
    var performance: { now(): number };
    function setTimeout(work: () => void, delayInMilliseconds?: number): { unref(): void };
    function setInterval(work: () => void, delayInMilliseconds?: number): { unref(): void };
}
`

// clockDoorUnfixedCases are the reads the rule reports with no fix: a timer, which is the caller's judgment, and each
// read where the fix would be wrong.
func clockDoorUnfixedCases() []clockDoorUnfixedCase {
	return []clockDoorUnfixedCase{
		{name: "setTimeout", subject: clockDoorSubject,
			source:  "export function later(work: () => void): void {\n    setTimeout(work, 1000);\n}\n",
			wantIds: []string{"timeout"}},
		{name: "setInterval", subject: clockDoorSubject,
			source:  "export function every(work: () => void): number {\n    return setInterval(work, 1000);\n}\n",
			wantIds: []string{"interval"}},
		{name: "globalThis.setTimeout", subject: clockDoorSubject,
			source:  "export function later(work: () => void): void {\n    globalThis.setTimeout(work, 1000);\n}\n",
			wantIds: []string{"timeout"}},
		{name: "a name the door uses, declared here", subject: clockDoorSubject,
			source: "function currentClock(): number {\n    return 0;\n}\n" +
				"export function stamp(): number {\n    return currentClock() + Date.now();\n}\n",
			wantIds: []string{"dateNow"}, wantNote: "no fix: currentClock names something else here"},
		{name: "the clock's own module", subject: clockDoorClockFile,
			source: clockDoorClockFixture + "export const NativeClock = {\n" +
				"    nowInMilliseconds: function(): number {\n" +
				"        return Date.now();\n    },\n};\n",
			wantIds: []string{"dateNow"}, wantNote: "no fix: the clock's own module"},
		{name: "a comment inside the read", subject: clockDoorSubject,
			source:  "export function stamp(): number {\n    return Date./* the wall clock */now();\n}\n",
			wantIds: []string{"dateNow"}, wantNote: "no fix: a comment inside the read"},
	}
}

// TestCorrectnessRequireClockDoorReportsWithNoFix: each read whose fix is the caller's judgment, or would be wrong, is
// reported with no fix.
func TestCorrectnessRequireClockDoorReportsWithNoFix(test *testing.T) {
	test.Parallel()
	for _, unfixedCase := range clockDoorUnfixedCases() {
		test.Run(unfixedCase.name, func(test *testing.T) {
			test.Parallel()
			files := clockDoorFiles(unfixedCase.subject, unfixedCase.source, unfixedCase.others)
			if unfixedCase.tsconfig != "" {
				files["tsconfig.json"] = unfixedCase.tsconfig
			}
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireClockDoor, files, unfixedCase.subject)
			rule_testing.ExpectFindings(test, result, unfixedCase.wantIds...)
			for index, diagnostic := range result.Diagnostics {
				if len(diagnostic.Fixes) != 0 {
					test.Fatalf("finding %d carries a fix: %+v", index, diagnostic.Fixes)
				}
			}
			if unfixedCase.wantNote != "" && result.Notes[unfixedCase.wantNote] != len(unfixedCase.wantIds) {
				test.Fatalf("want the note %q on every finding, got notes %v", unfixedCase.wantNote, result.Notes)
			}
		})
	}
}

// TestCorrectnessRequireClockDoorNamesTheClocksScheduling: each timer's message names the clock's own way to run that
// wait, once or every interval.
func TestCorrectnessRequireClockDoorNamesTheClocksScheduling(test *testing.T) {
	test.Parallel()
	source := "export function wait(work: () => void): number {\n    setTimeout(work, 1);\n" +
		"    return setInterval(work, 1000);\n}\n"
	files := clockDoorFiles(clockDoorSubject, source, nil)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireClockDoor, files, clockDoorSubject)
	rule_testing.ExpectFindings(test, result, "timeout", "interval")
	wants := [][]string{
		{"`setTimeout`", "currentClock().schedule(", "currentClockForWait(", clockDoorModule},
		{"`setInterval`", "scheduleRepeating(", "holdsProcess: false", clockDoorModule},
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

// clockDoorSilentCase is one file the rule leaves alone.
type clockDoorSilentCase struct {
	name    string
	subject string
	source  string
}

// clockDoorSilentCases are the reads that are no read of the machine's clock, a name that is no global, and nexus's
// files that reach the real world on purpose.
func clockDoorSilentCases() []clockDoorSilentCase {
	stamp := "export function stamp(): number {\n    return Date.now();\n}\n"
	return []clockDoorSilentCase{
		{"new Date(0)", clockDoorSubject, "export const epoch = new Date(0);\n"},
		{"new Date(text)", clockDoorSubject,
			"export function parsed(text: string): Date {\n    return new Date(text);\n}\n"},
		{"a local Date shadowing the global", clockDoorSubject,
			"const Date = { now: (): number => 1 };\nexport function stamp(): number {\n    return Date.now();\n}\n"},
		{"a parameter named performance", clockDoorSubject,
			"export function begin(performance: { now(): number }): number {\n    return performance.now();\n}\n"},
		{"an import named performance", clockDoorSubject,
			"// Dependencies - Utilities\nimport { performance } from '../world/World';\n\n" +
				"export function begin(): number {\n    return performance.now();\n}\n"},
		{"a local setTimeout", clockDoorSubject,
			"function setTimeout(work: () => void): void {\n    work();\n}\nexport function later(): void {\n" +
				"    setTimeout(() => {});\n}\n"},
		{"a class's own now", clockDoorSubject,
			"class Ticker {\n    now(): number {\n        return 1;\n    }\n}\n" +
				"export function tick(ticker: Ticker): number {\n    return ticker.now();\n}\n"},
		{"a timer's type", clockDoorSubject, "export type Timer = ReturnType<typeof setTimeout>;\n"},
		{"a native file in nexus", "libraries/nexus/source/time/NativeClock.ts", stamp},
		{"a file in nexus's environment folder", "libraries/nexus/source/environment/BuildEnvironment.ts", stamp},
	}
}

// TestCorrectnessRequireClockDoorStaysSilent: none of these reads the machine's clock through its global, or each is
// one of nexus's files that reaches it on purpose.
func TestCorrectnessRequireClockDoorStaysSilent(test *testing.T) {
	test.Parallel()
	for _, silentCase := range clockDoorSilentCases() {
		test.Run(silentCase.name, func(test *testing.T) {
			test.Parallel()
			files := clockDoorFiles(silentCase.subject, silentCase.source, nil)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireClockDoor, files, silentCase.subject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestCorrectnessRequireClockDoorJudgesOnlyAProgramWithTheDoor: a program whose nexus has no Clock, or a Clock that
// exports neither name or only one, has no door to send a read through, so none of its files is judged.
func TestCorrectnessRequireClockDoorJudgesOnlyAProgramWithTheDoor(test *testing.T) {
	test.Parallel()
	source := "export function stamp(): number {\n    return Date.now() + new Date().getTime();\n}\n"
	cases := []struct {
		name  string
		clock string
	}{
		{"no Clock mapped", ""},
		{"a Clock that exports neither name", "export const clockVersion = 1;\n"},
		{"a Clock that exports only currentClock",
			"export function currentClock(): { nowInMilliseconds(): number } {\n" +
				"    return { nowInMilliseconds: () => 0 };\n}\n"},
	}
	for _, programCase := range cases {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := clockDoorFiles(clockDoorSubject, source, nil)
			if programCase.clock == "" {
				delete(files, clockDoorClockFile)
			} else {
				files[clockDoorClockFile] = programCase.clock
			}
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireClockDoor, files, clockDoorSubject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestCorrectnessRequireClockDoorReadsNodesGlobals: Node's timers and `performance`, which `@types/node` declares from
// a module inside `declare global`, are the globals too, a timer reported with no fix and `performance.now()` fixed.
func TestCorrectnessRequireClockDoorReadsNodesGlobals(test *testing.T) {
	test.Parallel()
	source := "export function begin(work: () => void): number {\n" +
		"    setTimeout(work, 1).unref();\n    setInterval(work, 1).unref();\n    return performance.now();\n}\n"
	nodeGlobals := map[string]string{"types/node-globals.d.ts": clockDoorNodeGlobals}
	files := clockDoorFiles(clockDoorSubject, source, nodeGlobals)
	files["tsconfig.json"] = clockDoorNodeTsconfig
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireClockDoor, files, clockDoorSubject)
	rule_testing.ExpectFindings(test, result, "timeout", "interval", "performanceNow")
	for index, diagnostic := range result.Diagnostics[:2] {
		if len(diagnostic.Fixes) != 0 {
			test.Fatalf("timer %d carries a fix: %+v", index, diagnostic.Fixes)
		}
	}
	want := clockDoorStampImport + "export function begin(work: () => void): number {\n" +
		"    setTimeout(work, 1).unref();\n    setInterval(work, 1).unref();\n" +
		"    return currentClock().elapsedInMilliseconds();\n}\n"
	rule_testing.ExpectFixedSource(test, result, want)
	expectClockDoorTypeChecks(test, files, clockDoorSubject, want)
}
