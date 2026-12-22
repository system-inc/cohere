package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// clockSubject is the file each case judges, a module of the product.
const clockSubject = "source/orders/Orders.ts"

// clockCapabilityFile is where the fixture's `paths` map `@nexus/source/time/Clock`.
const clockCapabilityFile = "libraries/nexus/source/time/Clock.ts"

// clockTsconfig is a project that reaches nexus by its alias, as every Structure project does, with the DOM's
// globals, which declare `performance`, `setTimeout` and `setInterval` as a browser has them.
const clockTsconfig = `{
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

// clockCapabilityFixture stands in for nexus's Clock: the clock in effect behind it, the `Clock` object code calls with
// every member the rule names, also its default, and names a file can import from the module beside it.
const clockCapabilityFixture = `
export type ActionType = () => void;
export interface ClockTimerInterface {
    readonly cancel: () => void;
}
export interface ClockInterface {
    readonly nowInMilliseconds: () => number;
    readonly elapsedInMilliseconds: () => number;
    readonly schedule: (work: ActionType, delayInMilliseconds: number) => ClockTimerInterface;
}
declare const clockInEffect: ClockInterface;
export function runWithClock<Result>(clock: ClockInterface, work: () => Result): Result {
    void clock;
    return work();
}
export interface ClockCapabilityInterface extends ClockInterface {
    readonly scheduleRepeating: (work: ActionType, intervalInMilliseconds: number) => ClockTimerInterface;
    readonly nowAsDate: () => Date;
}
export const Clock: ClockCapabilityInterface = {
    nowInMilliseconds: () => clockInEffect.nowInMilliseconds(),
    elapsedInMilliseconds: () => clockInEffect.elapsedInMilliseconds(),
    schedule: (work, delayInMilliseconds) => clockInEffect.schedule(work, delayInMilliseconds),
    scheduleRepeating: (work, intervalInMilliseconds) => clockInEffect.schedule(work, intervalInMilliseconds),
    nowAsDate: () => new Date(clockInEffect.nowInMilliseconds()),
};
export default Clock;
`

// clockWorld is what the product's code calls, in a module of its own: a helper, and a value named as a global is.
const clockWorld = `
export function helper(value: number): number {
    return value;
}
export const performance = { now: (): number => 1 };
`

// clockPackageFile and clockPackage stand in for a package from outside the project, which an import writes under
// Third-party, a heading that comes before Nexus. Declared as an ambient module so it type-checks with no
// node_modules.
const clockPackageFile = "source/types/HelperPackage.d.ts"

const clockPackage = "declare module 'helper-package' {\n    export function helper(value: number): number;\n}\n"

// clockOtherNexus are more of nexus's modules: one whose specifier sorts before the clock's and one after, so a case
// can place the import between them, and one, `Timing`, that sorts before `time` by bytes and after it with case
// folded, the order the organized rendering sorts a heading by.
var clockOtherNexus = map[string]string{
	"libraries/nexus/source/coordination/Delay.ts": "export function delay(milliseconds: number): number {\n" +
		"    return milliseconds;\n}\n",
	"libraries/nexus/source/Timing/Stopwatch.ts": "export const lap = 0;\n",
	"libraries/nexus/source/values/Values.ts":    "export const zero = 0;\n",
}

// clockFiles is the fixture's program with source as the subject at subject, and any other files a case adds.
func clockFiles(subject string, source string, others map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":         clockTsconfig,
		clockCapabilityFile:     clockCapabilityFixture,
		"source/world/World.ts": clockWorld,
		clockPackageFile:        clockPackage,
	}
	for name, contents := range clockOtherNexus {
		files[name] = contents
	}
	for name, contents := range others {
		files[name] = contents
	}
	files[subject] = source
	return files
}

// clockFixedCase is one read the rule reports and fixes, in a file at subject.
type clockFixedCase struct {
	name    string
	subject string
	source  string
	wantId  string
	fixed   string
}

// clockImport is the import a file that imported nothing gets for `Clock`, in its organized group.
const clockImport = "// Dependencies - Nexus\nimport { Clock } from '@nexus/source/time/Clock';\n\n"

// clockFixedCases are each read the rule fixes, each spelling of it, and each kind of file it judges: a module of
// the product, a test, a file in a `tests` folder, and nexus's own source outside its adapters.
func clockFixedCases() []clockFixedCase {
	stamp := "export function stamp(): number {\n    return Date.now();\n}\n"
	stampFixed := clockImport + "export function stamp(): number {\n" +
		"    return Clock.nowInMilliseconds();\n}\n"
	return []clockFixedCase{
		{"Date.now()", clockSubject, stamp, "dateNow", stampFixed},
		{"new Date()", clockSubject,
			"export function today(): Date {\n    return new Date();\n}\n", "newDate",
			clockImport + "export function today(): Date {\n    return Clock.nowAsDate();\n}\n"},
		{"new Date with no parentheses", clockSubject,
			"export function today(): number {\n    return (new Date).getTime();\n}\n", "newDate",
			clockImport + "export function today(): number {\n    return (Clock.nowAsDate()).getTime();\n}\n"},
		{"performance.now()", clockSubject,
			"export function begin(): number {\n    return performance.now();\n}\n", "performanceNow",
			clockImport + "export function begin(): number {\n" +
				"    return Clock.elapsedInMilliseconds();\n}\n"},
		{"globalThis.Date.now()", clockSubject,
			"export function stamp(): number {\n    return globalThis.Date.now();\n}\n", "dateNow", stampFixed},
		{"globalThis.performance.now()", clockSubject,
			"export function begin(): number {\n    return globalThis.performance.now();\n}\n", "performanceNow",
			clockImport + "export function begin(): number {\n" +
				"    return Clock.elapsedInMilliseconds();\n}\n"},
		{"a test", "source/orders/Orders.Test.ts", stamp, "dateNow", stampFixed},
		{"a file in a tests folder", "tests/orders/OrderFixtures.ts", stamp, "dateNow", stampFixed},
		{"nexus's own source", "libraries/nexus/source/time/StopWatch.ts", stamp, "dateNow", stampFixed},
		{"a file outside nexus named as nexus's adapters are", "source/orders/OrdersNativeAdapter.ts", stamp,
			"dateNow", stampFixed},
		{"a file in nexus named as its native files were", "libraries/nexus/source/time/NativeClock.ts", stamp,
			"dateNow", stampFixed},
		{"a file in nexus named Adapter alone", "libraries/nexus/source/time/Adapter.ts", stamp, "dateNow",
			stampFixed},
		{"a file in nexus whose name holds Adapter but doesn't end in it",
			"libraries/nexus/source/time/ClockAdapterRegistry.ts", stamp, "dateNow", stampFixed},
	}
}

// TestCorrectnessRequireClockFixesEachRead is the positive baseline: every read of the machine's clock the rule
// fixes is reported, rewritten to its reading on the clock in effect with the import written above it, and the fixed
// program type-checks.
func TestCorrectnessRequireClockFixesEachRead(test *testing.T) {
	test.Parallel()
	for _, fixedCase := range clockFixedCases() {
		test.Run(fixedCase.name, func(test *testing.T) {
			test.Parallel()
			files := clockFiles(fixedCase.subject, fixedCase.source, nil)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireClock, files, fixedCase.subject)
			rule_testing.ExpectFindings(test, result, fixedCase.wantId)
			rule_testing.ExpectFixedSource(test, result, fixedCase.fixed)
			expectFixedProgramTypeChecks(test, files, fixedCase.subject, fixedCase.fixed)
		})
	}
}

// TestCorrectnessRequireClockWritesTheImportOnceForTwoFindings: each finding carries the import with its call, the
// fix pass applies the first, and the second, asked again over a file that imports the name, lands with no import of
// its own, so the import is written once.
func TestCorrectnessRequireClockWritesTheImportOnceForTwoFindings(test *testing.T) {
	test.Parallel()
	source := "export function elapsed(): number {\n    const startedAt = Date.now();\n" +
		"    return Date.now() - startedAt;\n}\n"
	files := clockFiles(clockSubject, source, nil)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireClock, files, clockSubject)
	rule_testing.ExpectFindings(test, result, "dateNow", "dateNow")
	for index, diagnostic := range result.Diagnostics {
		if len(diagnostic.Fixes) != 1 {
			test.Fatalf("finding %d carries %d fixes, want its call and import as one", index, len(diagnostic.Fixes))
		}
	}
	want := clockImport + "export function elapsed(): number {\n" +
		"    const startedAt = Clock.nowInMilliseconds();\n" +
		"    return Clock.nowInMilliseconds() - startedAt;\n}\n"
	fixed := fixedThroughTheFixPass(test, CorrectnessRequireClock, files, clockSubject)
	if fixed != want {
		test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, want)
	}
	expectFixedProgramTypeChecks(test, files, clockSubject, fixed)
}

// TestCorrectnessRequireClockImportsClockOnceForEveryRead: a file reading the time both ways ends with one import of
// `Clock`, which every read calls through.
func TestCorrectnessRequireClockImportsClockOnceForEveryRead(test *testing.T) {
	test.Parallel()
	source := "export function stamps(): [number, Date] {\n    return [Date.now(), new Date()];\n}\n"
	files := clockFiles(clockSubject, source, nil)
	want := clockImport + "export function stamps(): [number, Date] {\n" +
		"    return [Clock.nowInMilliseconds(), Clock.nowAsDate()];\n}\n"
	fixed := fixedThroughTheFixPass(test, CorrectnessRequireClock, files, clockSubject)
	if fixed != want {
		test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, want)
	}
	expectFixedProgramTypeChecks(test, files, clockSubject, fixed)
}

// clockImportCase is one file whose fix writes its import in a particular place, and whether the fixed file is
// organized as it stands (expectImportRulesAccept).
type clockImportCase struct {
	name      string
	source    string
	fixed     string
	organized bool
}

// clockImportCases are each place the import goes: joined into the module's import in the order the names sort,
// among its names on one line, first of a name a line, and last, into a value import beside a type-only one, into a
// type-only import that then loads the module, a type-only import of `Clock` itself made a value import, alone,
// among other names, or marked inline, after a default, beside a namespace import it can't join, below a
// side-effect import, among nexus's imports by module path with case folded, as a new group before a later group's
// header and after an earlier one's, after the section of a file that writes no headers or the old role headers, and
// below a file's description.
func clockImportCases() []clockImportCase {
	body := "export function stamp(): number {\n    return runWithClock(currentClockOf(), () => Date.now());\n}\n"
	fixedBody := "export function stamp(): number {\n" +
		"    return runWithClock(currentClockOf(), () => Clock.nowInMilliseconds());\n}\n"
	local := "function currentClockOf(): ClockInterface {\n    throw new Error('no clock');\n}\n"
	plain := "export function stamp(): number {\n    return helper(Date.now());\n}\n"
	plainFixed := "export function stamp(): number {\n    return helper(Clock.nowInMilliseconds());\n}\n"
	return []clockImportCase{
		{"joined on one line",
			"// Dependencies - Nexus\n" +
				"import { type ActionType, type ClockInterface, runWithClock } from '@nexus/source/time/Clock';\n\n" +
				local + body,
			"// Dependencies - Nexus\nimport { type ActionType, Clock, type ClockInterface, runWithClock } " +
				"from '@nexus/source/time/Clock';\n\n" + local + fixedBody, true},
		{"joined a name a line",
			"// Dependencies - Nexus\nimport {\n    type ClockInterface,\n    runWithClock,\n" +
				"} from '@nexus/source/time/Clock';\n\n" +
				local + body,
			"// Dependencies - Nexus\nimport {\n    Clock,\n    type ClockInterface,\n    runWithClock,\n" +
				"} from '@nexus/source/time/Clock';\n\n" + local + fixedBody, true},
		{"joined at the end",
			"// Dependencies - Nexus\nimport { type ActionType } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(work: ActionType): number {\n" +
				"    work();\n    return Date.now();\n}\n",
			"// Dependencies - Nexus\n" +
				"import { type ActionType, Clock } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(work: ActionType): number {\n" +
				"    work();\n    return Clock.nowInMilliseconds();\n}\n", true},
		{"joined into the value import beside a type-only one",
			"// Dependencies - Nexus\nimport type { ClockInterface } from '@nexus/source/time/Clock';\n" +
				"import { runWithClock } from '@nexus/source/time/Clock';\n\n" + local + body,
			"// Dependencies - Nexus\nimport type { ClockInterface } from '@nexus/source/time/Clock';\n" +
				"import { Clock, runWithClock } from '@nexus/source/time/Clock';\n\n" + local + fixedBody, false},
		{"joined into a type-only import",
			"// Dependencies - Nexus\nimport type { ClockInterface } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(clock: ClockInterface): number {\n" +
				"    return clock.nowInMilliseconds() + Date.now();\n}\n",
			"// Dependencies - Nexus\nimport { Clock, type ClockInterface } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(clock: ClockInterface): number {\n" +
				"    return clock.nowInMilliseconds() + Clock.nowInMilliseconds();\n}\n", true},
		{"joined into a type-only import written a name a line",
			"// Dependencies - Nexus\nimport type {\n    ActionType,\n    ClockInterface as Ticking,\n" +
				"} from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(clock: Ticking, work: ActionType): number {\n" +
				"    work();\n    return clock.nowInMilliseconds() + Date.now();\n}\n",
			"// Dependencies - Nexus\nimport {\n    type ActionType,\n    Clock,\n" +
				"    type ClockInterface as Ticking,\n} from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(clock: Ticking, work: ActionType): number {\n" +
				"    work();\n    return clock.nowInMilliseconds() + Clock.nowInMilliseconds();\n}\n", true},
		{"a type-only import of Clock made a value import",
			"// Dependencies - Nexus\nimport type { Clock } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(wall: typeof Clock): number {\n" +
				"    return wall.elapsedInMilliseconds() + Date.now();\n}\n",
			"// Dependencies - Nexus\nimport { Clock } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(wall: typeof Clock): number {\n" +
				"    return wall.elapsedInMilliseconds() + Clock.nowInMilliseconds();\n}\n", true},
		{"Clock made the value of a type-only import of several names",
			"// Dependencies - Nexus\nimport type { Clock, ClockInterface } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(clock: ClockInterface, wall: typeof Clock): number {\n" +
				"    return clock.nowInMilliseconds() + wall.elapsedInMilliseconds() + Date.now();\n}\n",
			"// Dependencies - Nexus\nimport { Clock, type ClockInterface } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(clock: ClockInterface, wall: typeof Clock): number {\n" +
				"    return clock.nowInMilliseconds() + wall.elapsedInMilliseconds() + Clock.nowInMilliseconds();\n}\n",
			true},
		{"Clock marked type-only inline made a value",
			"// Dependencies - Nexus\n" +
				"import { type Clock, type ClockInterface, runWithClock } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(clock: ClockInterface, wall: typeof Clock): number {\n" +
				"    return runWithClock(clock, () => wall.elapsedInMilliseconds() + Date.now());\n}\n",
			"// Dependencies - Nexus\n" +
				"import { Clock, type ClockInterface, runWithClock } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(clock: ClockInterface, wall: typeof Clock): number {\n" +
				"    return runWithClock(clock, () => wall.elapsedInMilliseconds() + Clock.nowInMilliseconds());\n}\n",
			true},
		{"joined after a default",
			"// Dependencies - Nexus\nimport WallClock from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(): number {\n    return WallClock.elapsedInMilliseconds() + Date.now();\n}\n",
			"// Dependencies - Nexus\nimport WallClock, { Clock } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(): number {\n" +
				"    return WallClock.elapsedInMilliseconds() + Clock.nowInMilliseconds();\n}\n", true},
		{"a module imported twice, a namespace beside a type-only import",
			"// Dependencies - Nexus\nimport * as ClockModule from '@nexus/source/time/Clock';\n" +
				"import type { ClockInterface } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(clock: ClockInterface): number {\n" +
				"    return ClockModule.Clock.elapsedInMilliseconds() + clock.nowInMilliseconds() + Date.now();\n}\n",
			"// Dependencies - Nexus\nimport * as ClockModule from '@nexus/source/time/Clock';\n" +
				"import { Clock, type ClockInterface } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(clock: ClockInterface): number {\n" +
				"    return ClockModule.Clock.elapsedInMilliseconds() + clock.nowInMilliseconds() + " +
				"Clock.nowInMilliseconds();\n}\n", true},
		{"below a side-effect import, not beside nexus's imports above it",
			"// Dependencies - Nexus\nimport { delay } from '@nexus/source/coordination/Delay';\n\n" +
				"// Dependencies - Local\nimport '../world/World';\n\n" +
				"export function stamp(): number {\n    return delay(1) + Date.now();\n}\n",
			"// Dependencies - Nexus\nimport { delay } from '@nexus/source/coordination/Delay';\n\n" +
				"// Dependencies - Local\nimport '../world/World';\n\n" +
				"// Dependencies - Nexus\nimport { Clock } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(): number {\n    return delay(1) + Clock.nowInMilliseconds();\n}\n", true},
		{"below a side-effect import, not into a type-only import above it",
			"// Dependencies - Nexus\nimport type { ClockInterface } from '@nexus/source/time/Clock';\n\n" +
				"// Dependencies - Local\nimport '../world/World';\n\n" +
				"export function stamp(clock: ClockInterface): number {\n" +
				"    return clock.nowInMilliseconds() + Date.now();\n}\n",
			"// Dependencies - Nexus\nimport type { ClockInterface } from '@nexus/source/time/Clock';\n\n" +
				"// Dependencies - Local\nimport '../world/World';\n\n" +
				"// Dependencies - Nexus\nimport { Clock } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(clock: ClockInterface): number {\n" +
				"    return clock.nowInMilliseconds() + Clock.nowInMilliseconds();\n}\n", false},
		{"among nexus's imports by specifier",
			"// Dependencies - Nexus\nimport { delay } from '@nexus/source/coordination/Delay';\n" +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				"export function stamp(): number {\n    return delay(zero) + Date.now();\n}\n",
			"// Dependencies - Nexus\nimport { delay } from '@nexus/source/coordination/Delay';\n" +
				"import { Clock } from '@nexus/source/time/Clock';\n" +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				"export function stamp(): number {\n    return delay(zero) + Clock.nowInMilliseconds();\n}\n", true},
		{"among nexus's imports with case folded",
			"// Dependencies - Nexus\nimport { lap } from '@nexus/source/Timing/Stopwatch';\n\n" +
				"export function stamp(): number {\n    return lap + Date.now();\n}\n",
			"// Dependencies - Nexus\nimport { Clock } from '@nexus/source/time/Clock';\n" +
				"import { lap } from '@nexus/source/Timing/Stopwatch';\n\n" +
				"export function stamp(): number {\n    return lap + Clock.nowInMilliseconds();\n}\n", true},
		{"first among nexus's imports, below the group's header",
			"// Dependencies - Nexus\n" +
				"// cohere-disable-next-line nexus/import-require-module-alias -- the fixture's own reason\n" +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				"export function stamp(): number {\n    return zero + Date.now();\n}\n",
			"// Dependencies - Nexus\nimport { Clock } from '@nexus/source/time/Clock';\n" +
				"// cohere-disable-next-line nexus/import-require-module-alias -- the fixture's own reason\n" +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				"export function stamp(): number {\n    return zero + Clock.nowInMilliseconds();\n}\n", true},
		{"a new group before a later group",
			"// Dependencies - Local\nimport { helper } from '../world/World';\n\n" + plain,
			"// Dependencies - Nexus\nimport { Clock } from '@nexus/source/time/Clock';\n\n" +
				"// Dependencies - Local\nimport { helper } from '../world/World';\n\n" + plainFixed, true},
		{"a new group after an earlier group",
			"// Dependencies - Third-party\nimport { helper } from 'helper-package';\n\n" + plain,
			"// Dependencies - Third-party\nimport { helper } from 'helper-package';\n\n" +
				"// Dependencies - Nexus\nimport { Clock } from '@nexus/source/time/Clock';\n\n" + plainFixed, true},
		{"after the section of a file that writes no headers",
			"import { helper } from '../world/World';\n\n" + plain,
			"import { helper } from '../world/World';\nimport { Clock } from '@nexus/source/time/Clock';\n\n" +
				plainFixed, false},
		{"among nexus's imports under the old role headers",
			"// Dependencies - Utilities\nimport { delay } from '@nexus/source/coordination/Delay';\n\n" +
				"// Dependencies - Local Components\nimport { helper } from '../world/World';\n\n" +
				"export function stamp(): number {\n    return helper(delay(1)) + Date.now();\n}\n",
			"// Dependencies - Utilities\nimport { delay } from '@nexus/source/coordination/Delay';\n" +
				"import { Clock } from '@nexus/source/time/Clock';\n\n" +
				"// Dependencies - Local Components\nimport { helper } from '../world/World';\n\n" +
				"export function stamp(): number {\n    return helper(delay(1)) + Clock.nowInMilliseconds();\n}\n",
			false},
		{"a new group under the old role headers, the old Project header first",
			"// Dependencies - Project\nimport { helper } from '../world/World';\n\n" + plain,
			"// Dependencies - Nexus\nimport { Clock } from '@nexus/source/time/Clock';\n\n" +
				"// Dependencies - Project\nimport { helper } from '../world/World';\n\n" + plainFixed, false},
		{"below a file's description",
			"// Where an order is stamped.\n\n// The time an order was placed.\nexport const placedAt = Date.now();\n",
			"// Where an order is stamped.\n\n" + clockImport +
				"// The time an order was placed.\nexport const placedAt = Clock.nowInMilliseconds();\n", true},
	}
}

// TestCorrectnessRequireClockWritesTheImportWhereTheImportRulesOrderIt: each fix's import lands where our import
// rules want it, the organized rendering and the order of named imports accept the fixed file, and the fixed
// program type-checks.
func TestCorrectnessRequireClockWritesTheImportWhereTheImportRulesOrderIt(test *testing.T) {
	test.Parallel()
	for _, importCase := range clockImportCases() {
		test.Run(importCase.name, func(test *testing.T) {
			test.Parallel()
			files := clockFiles(clockSubject, importCase.source, nil)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireClock, files, clockSubject)
			rule_testing.ExpectFindings(test, result, "dateNow")
			rule_testing.ExpectFixedSource(test, result, importCase.fixed)
			expectImportRulesAccept(test, files, clockSubject, importCase.fixed, importCase.organized)
			expectFixedProgramTypeChecks(test, files, clockSubject, importCase.fixed)
		})
	}
}

// TestCorrectnessRequireClockLeavesACommentedTypeOnlyImport: a type-only import with a comment inside it isn't
// joined, since the added name could come between the comment and the name it describes, so the import is written as
// a statement of its own below it. The organized rendering then reports the file with no fix, as it reports any merge
// that would move a comment inside a statement, and a reader joins the two by hand.
func TestCorrectnessRequireClockLeavesACommentedTypeOnlyImport(test *testing.T) {
	test.Parallel()
	source := "// Dependencies - Nexus\n" +
		"import type { /* what a stamp reads */ ClockInterface } from '@nexus/source/time/Clock';\n\n" +
		"export function stamp(clock: ClockInterface): number {\n" +
		"    return clock.nowInMilliseconds() + Date.now();\n}\n"
	files := clockFiles(clockSubject, source, nil)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireClock, files, clockSubject)
	rule_testing.ExpectFindings(test, result, "dateNow")
	want := "// Dependencies - Nexus\n" +
		"import type { /* what a stamp reads */ ClockInterface } from '@nexus/source/time/Clock';\n" +
		"import { Clock } from '@nexus/source/time/Clock';\n\n" +
		"export function stamp(clock: ClockInterface): number {\n" +
		"    return clock.nowInMilliseconds() + Clock.nowInMilliseconds();\n}\n"
	rule_testing.ExpectFixedSource(test, result, want)
	expectFixedProgramTypeChecks(test, files, clockSubject, want)
}

// clockConnectedTsconfig is the fixture's project with an alias beyond our five, `@connected/`, whose
// heading, Connected, renders after Project and so after Nexus.
var clockConnectedTsconfig = strings.Replace(clockTsconfig,
	`"paths": { "@nexus/*": ["./libraries/nexus/*"] }`,
	`"paths": { "@nexus/*": ["./libraries/nexus/*"], "@connected/*": ["./source/*"] }`, 1)

// TestCorrectnessRequireClockPlacesTheGroupAmongTheProgramsHeadings: the new Nexus group goes before the heading of an
// alias the program declares beyond our five, read from its paths as the organized rendering reads them.
func TestCorrectnessRequireClockPlacesTheGroupAmongTheProgramsHeadings(test *testing.T) {
	test.Parallel()
	source := "// Dependencies - Connected\nimport { helper } from '@connected/world/World';\n\n" +
		"export function stamp(): number {\n    return helper(Date.now());\n}\n"
	files := clockFiles(clockSubject, source, nil)
	files["tsconfig.json"] = clockConnectedTsconfig
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireClock, files, clockSubject)
	rule_testing.ExpectFindings(test, result, "dateNow")
	want := "// Dependencies - Nexus\nimport { Clock } from '@nexus/source/time/Clock';\n\n" +
		"// Dependencies - Connected\nimport { helper } from '@connected/world/World';\n\n" +
		"export function stamp(): number {\n    return helper(Clock.nowInMilliseconds());\n}\n"
	rule_testing.ExpectFixedSource(test, result, want)
	expectImportRulesAccept(test, files, clockSubject, want, true)
	expectFixedProgramTypeChecks(test, files, clockSubject, want)
}

// TestCorrectnessRequireClockNeedsNoImportWhereTheNameIsInScope: a file that imports the name already gets the
// call alone.
func TestCorrectnessRequireClockNeedsNoImportWhereTheNameIsInScope(test *testing.T) {
	test.Parallel()
	source := "// Dependencies - Nexus\nimport { Clock as WallClock } from '@nexus/source/time/Clock';\n\n" +
		"export function stamp(): number {\n    return WallClock.elapsedInMilliseconds() + Date.now();\n}\n"
	files := clockFiles(clockSubject, source, nil)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireClock, files, clockSubject)
	rule_testing.ExpectFindings(test, result, "dateNow")
	// The local name is the alias, so `Clock` isn't in scope and is imported beside it, before it, since two
	// specifiers of one exported name sort by their local names.
	want := "// Dependencies - Nexus\n" +
		"import { Clock, Clock as WallClock } from '@nexus/source/time/Clock';\n\n" +
		"export function stamp(): number {\n" +
		"    return WallClock.elapsedInMilliseconds() + Clock.nowInMilliseconds();\n}\n"
	rule_testing.ExpectFixedSource(test, result, want)
	expectFixedProgramTypeChecks(test, files, clockSubject, want)

	inScope := "// Dependencies - Nexus\nimport { Clock } from '@nexus/source/time/Clock';\n\n" +
		"export function stamp(): number {\n    return Clock.elapsedInMilliseconds() + Date.now();\n}\n"
	inScopeFiles := clockFiles(clockSubject, inScope, nil)
	inScopeResult := rule_testing.RunTypedFiles(test, CorrectnessRequireClock, inScopeFiles, clockSubject)
	rule_testing.ExpectFindings(test, inScopeResult, "dateNow")
	inScopeWant := "// Dependencies - Nexus\nimport { Clock } from '@nexus/source/time/Clock';\n\n" +
		"export function stamp(): number {\n" +
		"    return Clock.elapsedInMilliseconds() + Clock.nowInMilliseconds();\n}\n"
	rule_testing.ExpectFixedSource(test, inScopeResult, inScopeWant)
	expectFixedProgramTypeChecks(test, inScopeFiles, clockSubject, inScopeWant)
}

// clockUnfixedCase is one read the rule reports with no fix, in a file at subject, under the note that says why
// where there is one.
type clockUnfixedCase struct {
	name     string
	subject  string
	source   string
	others   map[string]string
	tsconfig string
	wantIds  []string
	wantNote string
}

// clockNodeTsconfig is a project with no DOM, whose timers and `performance` come from a declaration in the
// shape `@types/node` writes them, inside `declare global`.
const clockNodeTsconfig = `{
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

// clockNodeGlobals declares Node's timers and `performance` as `@types/node` does, globals declared from a module.
const clockNodeGlobals = `
export {};
declare global {
    var performance: { now(): number };
    function setTimeout(work: () => void, delayInMilliseconds?: number): { unref(): void };
    function setInterval(work: () => void, delayInMilliseconds?: number): { unref(): void };
}
`

// clockUnfixedCases are the reads the rule reports with no fix: a timer, which is the caller's judgment, and each
// read where the fix would be wrong.
func clockUnfixedCases() []clockUnfixedCase {
	return []clockUnfixedCase{
		{name: "setTimeout", subject: clockSubject,
			source:  "export function later(work: () => void): void {\n    setTimeout(work, 1000);\n}\n",
			wantIds: []string{"timeout"}},
		{name: "setInterval", subject: clockSubject,
			source:  "export function every(work: () => void): number {\n    return setInterval(work, 1000);\n}\n",
			wantIds: []string{"interval"}},
		{name: "globalThis.setTimeout", subject: clockSubject,
			source:  "export function later(work: () => void): void {\n    globalThis.setTimeout(work, 1000);\n}\n",
			wantIds: []string{"timeout"}},
		{name: "a name Clock uses, declared here", subject: clockSubject,
			source: "const Clock = { offsetInMilliseconds: 0 };\n" +
				"export function stamp(): number {\n    return Clock.offsetInMilliseconds + Date.now();\n}\n",
			wantIds: []string{"dateNow"}, wantNote: "no fix: Clock names something else here"},
		{name: "a type named Clock, declared here", subject: clockSubject,
			source: "interface Clock {\n    readonly offsetInMilliseconds: number;\n}\n" +
				"export function stamp(offset: Clock): number {\n" +
				"    return offset.offsetInMilliseconds + Date.now();\n}\n",
			wantIds: []string{"dateNow"}, wantNote: "no fix: Clock names something else here"},
		{name: "a type named Clock, imported type-only from another module", subject: clockSubject,
			source: "// Dependencies - Local\nimport type { Clock } from '../world/Offsets';\n\n" +
				"export function stamp(offset: Clock): number {\n" +
				"    return offset.offsetInMilliseconds + Date.now();\n}\n",
			others: map[string]string{"source/world/Offsets.ts": "export interface Clock {\n" +
				"    readonly offsetInMilliseconds: number;\n}\n"},
			wantIds: []string{"dateNow"}, wantNote: "no fix: Clock names something else here"},
		{name: "Clock imported type-only above a side-effect import", subject: clockSubject,
			source: "// Dependencies - Nexus\nimport type { Clock } from '@nexus/source/time/Clock';\n\n" +
				"// Dependencies - Local\nimport '../world/World';\n\n" +
				"export function stamp(wall: typeof Clock): number {\n" +
				"    return wall.elapsedInMilliseconds() + Date.now();\n}\n",
			wantIds:  []string{"dateNow"},
			wantNote: "no fix: Clock is imported type-only where the fix can't make it a value"},
		{name: "Clock imported through a re-export written export type", subject: clockSubject,
			source: "// Dependencies - Local\nimport { Clock } from '../world/Times';\n\n" +
				"export function stamp(wall: typeof Clock): number {\n" +
				"    return wall.elapsedInMilliseconds() + Date.now();\n}\n",
			others: map[string]string{
				"source/world/Times.ts": "export type { Clock } from '@nexus/source/time/Clock';\n",
			},
			wantIds:  []string{"dateNow"},
			wantNote: "no fix: Clock is imported type-only where the fix can't make it a value"},
		{name: "the clock's own module", subject: clockCapabilityFile,
			source: clockCapabilityFixture + "export const NativeClock = {\n" +
				"    nowInMilliseconds: function(): number {\n" +
				"        return Date.now();\n    },\n};\n",
			wantIds: []string{"dateNow"}, wantNote: "no fix: the capability's own module"},
		{name: "a comment inside the read", subject: clockSubject,
			source:  "export function stamp(): number {\n    return Date./* the wall clock */now();\n}\n",
			wantIds: []string{"dateNow"}, wantNote: "no fix: a comment inside the read"},
	}
}

// TestCorrectnessRequireClockReportsWithNoFix: each read whose fix is the caller's judgment, or would be wrong, is
// reported with no fix.
func TestCorrectnessRequireClockReportsWithNoFix(test *testing.T) {
	test.Parallel()
	for _, unfixedCase := range clockUnfixedCases() {
		test.Run(unfixedCase.name, func(test *testing.T) {
			test.Parallel()
			files := clockFiles(unfixedCase.subject, unfixedCase.source, unfixedCase.others)
			if unfixedCase.tsconfig != "" {
				files["tsconfig.json"] = unfixedCase.tsconfig
			}
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireClock, files, unfixedCase.subject)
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

// TestCorrectnessRequireClockNamesTheClocksScheduling: each timer's message names the clock's own way to run that
// wait, once or every interval.
func TestCorrectnessRequireClockNamesTheClocksScheduling(test *testing.T) {
	test.Parallel()
	source := "export function wait(work: () => void): number {\n    setTimeout(work, 1);\n" +
		"    return setInterval(work, 1000);\n}\n"
	files := clockFiles(clockSubject, source, nil)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireClock, files, clockSubject)
	rule_testing.ExpectFindings(test, result, "timeout", "interval")
	wants := [][]string{
		{"`setTimeout`", "`Clock.schedule(", "{ holdsProcess: false }", clockCapabilityModule},
		{"`setInterval`", "`Clock.scheduleRepeating(", "holdsProcess: false", clockCapabilityModule},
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

// clockSilentCase is one file the rule leaves alone.
type clockSilentCase struct {
	name    string
	subject string
	source  string
}

// clockSilentCases are the reads that are no read of the machine's clock, a name that is no global, and nexus's
// files that reach the real world on purpose.
func clockSilentCases() []clockSilentCase {
	stamp := "export function stamp(): number {\n    return Date.now();\n}\n"
	return []clockSilentCase{
		{"new Date(0)", clockSubject, "export const epoch = new Date(0);\n"},
		{"new Date(text)", clockSubject,
			"export function parsed(text: string): Date {\n    return new Date(text);\n}\n"},
		{"a local Date shadowing the global", clockSubject,
			"const Date = { now: (): number => 1 };\nexport function stamp(): number {\n    return Date.now();\n}\n"},
		{"a parameter named performance", clockSubject,
			"export function begin(performance: { now(): number }): number {\n    return performance.now();\n}\n"},
		{"an import named performance", clockSubject,
			"// Dependencies - Utilities\nimport { performance } from '../world/World';\n\n" +
				"export function begin(): number {\n    return performance.now();\n}\n"},
		{"a local setTimeout", clockSubject,
			"function setTimeout(work: () => void): void {\n    work();\n}\nexport function later(): void {\n" +
				"    setTimeout(() => {});\n}\n"},
		{"a class's own now", clockSubject,
			"class Ticker {\n    now(): number {\n        return 1;\n    }\n}\n" +
				"export function tick(ticker: Ticker): number {\n    return ticker.now();\n}\n"},
		{"a timer's type", clockSubject, "export type Timer = ReturnType<typeof setTimeout>;\n"},
		{"an adapter in nexus", "libraries/nexus/source/time/ClockNativeAdapter.ts", asNexusAdapter("Clock", stamp)},
		{"a file in nexus's environment folder", "libraries/nexus/source/environment/BuildEnvironment.ts", stamp},
	}
}

// TestCorrectnessRequireClockStaysSilent: none of these reads the machine's clock through its global, or each is
// one of nexus's files that reaches it on purpose.
func TestCorrectnessRequireClockStaysSilent(test *testing.T) {
	test.Parallel()
	for _, silentCase := range clockSilentCases() {
		test.Run(silentCase.name, func(test *testing.T) {
			test.Parallel()
			files := clockFiles(silentCase.subject, silentCase.source, nil)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireClock, files, silentCase.subject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// clockCapability stands in for nexus's capabilities/Capability.ts: the definition type `defineCapability` answers,
// whose argument says which interface is a capability's adapter interface.
const clockCapability = `
export interface CapabilityDefinitionInterface<AdapterInterface> {
    readonly currentAdapter: () => AdapterInterface;
}
export function defineCapability<AdapterInterface>(
    name: string,
    select: () => AdapterInterface,
): CapabilityDefinitionInterface<AdapterInterface> {
    void name;
    return { currentAdapter: select };
}
`

// clockAdapterInterface is nexus's adapter interface for the clock, declared in the Clock module and defined there as
// the Clock capability's, as nexus does, beside ClockDriftAdapterInterface, named like one and defined by no
// capability.
const clockAdapterInterface = `
import { defineCapability } from '../capabilities/Capability';
export interface ClockAdapterInterface {
    readonly nowInMilliseconds: () => number;
}
export interface ClockDriftAdapterInterface {
    readonly driftInMilliseconds: () => number;
}
const clocks = defineCapability<ClockAdapterInterface>('Clock', () => ({ nowInMilliseconds: () => 0 }));
export function currentClockAdapter(): ClockAdapterInterface {
    return clocks.currentAdapter();
}
`

// clockElsewhere declares an interface named like an adapter interface outside nexus, so it is no capability of
// nexus's.
const clockElsewhere = `
export interface SomethingAdapterInterface {
    readonly nowInMilliseconds: () => number;
}
`

// clockAdapterCase is one nexus file, any files beside the program's it needs, and whether its one read of the
// machine's clock is reported.
type clockAdapterCase struct {
	name     string
	subject  string
	source   string
	others   map[string]string
	reported bool
}

// clockNativeAdapter is nexus's real ClockNativeAdapter's shape, a value typed as ClockAdapterInterface.
const clockNativeAdapter = "import type { ClockAdapterInterface } from '@nexus/source/time/Clock';\n" +
	"export const ClockNativeAdapter: ClockAdapterInterface = {\n    nowInMilliseconds: () => Date.now(),\n};\n"

// clockNativeAdapterFile is where the fixture keeps ClockNativeAdapter, beside its test.
const clockNativeAdapterFile = "libraries/nexus/source/time/clock/ClockNativeAdapter.ts"

// TestCorrectnessRequireClockTellsAnAdapterByWhatItExports: a nexus adapter is told by what the file exports, never by
// its name. nexus's real ClockNativeAdapter shape, a value typed as ClockAdapterInterface, is left alone, and so are
// a class implementing it in a file its name doesn't announce and a value that satisfies it. A nexus file named
// `FooAdapter.ts` that exports nothing filling an adapter interface is judged, and so is one filling an interface
// named like an adapter interface but declared outside nexus, and so is one filling a nexus interface named like an
// adapter interface that no capability defines with `defineCapability`.
//
// An adapter's own test, named for it and importing it, is left alone too, since it holds the adapter against the
// primitive it wraps. A test importing an adapter as a stand-in while it tests something else is judged, and so are a
// test named for an adapter that doesn't import it, the test of a `FooAdapter.ts` that fills no interface, and a
// test's support file, `ClockNativeAdapter.test.helpers.ts`, whose `.test` marker isn't right before its extension,
// and a `ClockNativeAdapter.spec.ts`, which test_material.IsTestFile reads as no test.
//
// A factory, an exported function declared as returning an adapter interface declared in another file, is an adapter,
// read by what it declares and never by its body. An exported function returning another type is judged, and so is a
// capability module's accessor, which returns the interface declared beside it, and a factory returning an interface
// its own file declares, which by the program makes that file the interface's own module.
func TestCorrectnessRequireClockTellsAnAdapterByWhatItExports(test *testing.T) {
	test.Parallel()
	nexusImport := "import type { ClockAdapterInterface } from '@nexus/source/time/Clock';\n"
	cases := []clockAdapterCase{
		{"nexus's ClockNativeAdapter", clockNativeAdapterFile,
			clockNativeAdapter, nil, false},
		{"a class in a file its name doesn't announce", "libraries/nexus/source/time/clock/ClockNative.ts",
			nexusImport + "export class ClockNativeAdapter implements ClockAdapterInterface {\n" +
				"    readonly nowInMilliseconds = (): number => Date.now();\n}\n", nil, false},
		{"a value that satisfies the interface", "libraries/nexus/source/time/clock/ClockWallAdapter.ts",
			nexusImport + "export const ClockWallAdapter = {\n    nowInMilliseconds: () => Date.now(),\n" +
				"} satisfies ClockAdapterInterface;\n", nil, false},
		{"a nexus file named FooAdapter that implements nothing", "libraries/nexus/source/time/FooAdapter.ts",
			"export function stamp(): number {\n    return Date.now();\n}\n", nil, true},
		{"an interface named like an adapter interface outside nexus",
			"libraries/nexus/source/time/clock/SomethingNativeAdapter.ts",
			"import type { SomethingAdapterInterface } from '../../../../../source/elsewhere/Elsewhere';\n" +
				"export const SomethingNativeAdapter: SomethingAdapterInterface = {\n" +
				"    nowInMilliseconds: () => Date.now(),\n};\n", nil, true},
		{"an adapter's own test", "libraries/nexus/source/time/clock/ClockNativeAdapter.Test.ts",
			"import { ClockNativeAdapter } from './ClockNativeAdapter';\n" +
				"export function drift(): number {\n    return ClockNativeAdapter.nowInMilliseconds() - Date.now();\n}\n",
			map[string]string{clockNativeAdapterFile: clockNativeAdapter}, false},
		{"a test using an adapter as a stand-in", "libraries/nexus/source/time/Stopwatch.Test.ts",
			"import { ClockManualAdapter } from './clock/ClockManualAdapter';\n" +
				"export function lap(clock: ClockManualAdapter): number {\n" +
				"    return clock.nowInMilliseconds() - Date.now();\n}\n",
			map[string]string{"libraries/nexus/source/time/clock/ClockManualAdapter.ts": nexusImport +
				"export class ClockManualAdapter implements ClockAdapterInterface {\n" +
				"    readonly nowInMilliseconds = (): number => 0;\n}\n"}, true},
		{"a test's support file named for an adapter",
			"libraries/nexus/source/time/clock/ClockNativeAdapter.test.helpers.ts",
			"import { ClockNativeAdapter } from './ClockNativeAdapter';\n" +
				"export function drift(): number {\n    return ClockNativeAdapter.nowInMilliseconds() - Date.now();\n}\n",
			map[string]string{clockNativeAdapterFile: clockNativeAdapter}, true},
		{"a spec named for an adapter",
			"libraries/nexus/source/time/clock/ClockNativeAdapter.spec.ts",
			"import { ClockNativeAdapter } from './ClockNativeAdapter';\n" +
				"export function drift(): number {\n    return ClockNativeAdapter.nowInMilliseconds() - Date.now();\n}\n",
			map[string]string{clockNativeAdapterFile: clockNativeAdapter}, true},
		{"a test named for an adapter that doesn't import it",
			"libraries/nexus/source/time/clock/ClockNativeAdapter.Test.ts",
			"export function stamp(): number {\n    return Date.now();\n}\n",
			map[string]string{clockNativeAdapterFile: clockNativeAdapter}, true},
		{"the test of a FooAdapter that fills no interface", "libraries/nexus/source/time/FooAdapter.Test.ts",
			"import { FooAdapter } from './FooAdapter';\n" +
				"export function drift(): number {\n    return FooAdapter.now() - Date.now();\n}\n",
			map[string]string{
				"libraries/nexus/source/time/FooAdapter.ts": "export const FooAdapter = { now: () => 0 };\n",
			},
			true},
		{"an interface named like an adapter interface that no capability defines",
			"libraries/nexus/source/time/clock/ClockDriftAdapter.ts",
			"import type { ClockDriftAdapterInterface } from '@nexus/source/time/Clock';\n" +
				"export const ClockDriftAdapter: ClockDriftAdapterInterface = {\n" +
				"    driftInMilliseconds: () => Date.now(),\n};\n", nil, true},
		{"a factory", "libraries/nexus/source/time/clock/ClockWallAdapter.ts",
			nexusImport + "export function clockWallAdapter(): ClockAdapterInterface {\n" +
				"    return { nowInMilliseconds: () => Date.now() };\n}\n", nil, false},
		{"an exported function returning another type", "libraries/nexus/source/time/clock/ClockWallAdapter.ts",
			"export function wallTime(): number {\n    return Date.now();\n}\n", nil, true},
		{"a capability module's accessor", "libraries/nexus/source/time/Stopwatch.ts",
			"export interface StopwatchAdapterInterface {\n    readonly lap: () => number;\n}\n" +
				"export function currentStopwatch(): StopwatchAdapterInterface {\n" +
				"    return { lap: () => Date.now() };\n}\n", nil, true},
		{"a factory returning an interface its own file declares",
			"libraries/nexus/source/time/clock/ClockFaultyAdapter.ts",
			nexusImport + "export interface ClockFaultyAdapterInterface extends ClockAdapterInterface {\n" +
				"    readonly fail: () => void;\n}\n" +
				"export function clockFaultyAdapter(): ClockFaultyAdapterInterface {\n" +
				"    return { nowInMilliseconds: () => Date.now(), fail: () => undefined };\n}\n", nil, true},
	}
	for _, adapterCase := range cases {
		test.Run(adapterCase.name, func(test *testing.T) {
			test.Parallel()
			files := clockAdapterFiles(adapterCase.subject, adapterCase.source, adapterCase.others)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireClock, files, adapterCase.subject)
			if adapterCase.reported {
				rule_testing.ExpectFindings(test, result, "dateNow")
				return
			}
			rule_testing.ExpectClean(test, result)
		})
	}
}

// clockAdapterFiles is the program an adapter case runs in: the fixture's, with nexus's Capability, the Clock module's
// adapter interfaces, an interface named like one outside nexus, and others.
func clockAdapterFiles(subject string, source string, others map[string]string) map[string]string {
	withAdapters := map[string]string{
		"source/elsewhere/Elsewhere.ts":                     clockElsewhere,
		"libraries/nexus/source/capabilities/Capability.ts": clockCapability,
	}
	for name, contents := range others {
		withAdapters[name] = contents
	}
	files := clockFiles(subject, source, withAdapters)
	files[clockCapabilityFile] = clockCapabilityFixture + clockAdapterInterface
	return files
}

// An adapter and an adapter's test are nexus's by their path from the project root (#cqzwpnc): under a root planted
// in a folder named libraries/nexus, the product's own adapter-shaped file and its test of nexus's adapter report as
// under a plain root, and nexus's adapter inside the root is still left alone.
func TestCorrectnessRequireClockTellsAnAdapterWhereverTheProjectSits(test *testing.T) {
	test.Parallel()
	planted := []string{"work/libraries/nexus/project"}
	productAdapter := "source/time/ClockNativeAdapter.ts"
	rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, CorrectnessRequireClock, planted,
		clockAdapterFiles(productAdapter, clockNativeAdapter, nil), productAdapter, rule.Given[rule.NoOptions]{}, true)
	productTest := "source/time/ClockNativeAdapter.Test.ts"
	productTestSource := "import { ClockNativeAdapter } from '@nexus/source/time/clock/ClockNativeAdapter';\n" +
		"export function drift(): number {\n    return ClockNativeAdapter.nowInMilliseconds() - Date.now();\n}\n"
	rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, CorrectnessRequireClock, planted,
		clockAdapterFiles(productTest, productTestSource,
			map[string]string{clockNativeAdapterFile: clockNativeAdapter}),
		productTest, rule.Given[rule.NoOptions]{}, true)
	rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, CorrectnessRequireClock, planted,
		clockAdapterFiles(clockNativeAdapterFile, clockNativeAdapter, nil), clockNativeAdapterFile,
		rule.Given[rule.NoOptions]{}, false)
}

// TestCorrectnessRequireClockJudgesOnlyAProgramWithTheCapability: a program whose nexus has no Clock module, a Clock
// module that exports no `Clock`, one that exports the clock's reads as plain functions alone, or a `Clock` that is a
// type alone has no capability to send a read through, so none of its files is judged.
func TestCorrectnessRequireClockJudgesOnlyAProgramWithTheCapability(test *testing.T) {
	test.Parallel()
	source := "export function stamp(): number {\n    return Date.now() + new Date().getTime();\n}\n"
	cases := []struct {
		name  string
		clock string
	}{
		{"no Clock mapped", ""},
		{"a Clock module that exports no Clock", "export const clockVersion = 1;\n"},
		{"a Clock that exports plain functions alone",
			"export function currentClock(): { nowInMilliseconds(): number } {\n" +
				"    return { nowInMilliseconds: () => 0 };\n}\n" +
				"export function currentDate(): Date {\n    return new Date(0);\n}\n"},
		{"a Clock that is a type alone",
			"export interface Clock {\n    readonly nowInMilliseconds: () => number;\n" +
				"    readonly elapsedInMilliseconds: () => number;\n    readonly nowAsDate: () => Date;\n" +
				"    readonly schedule: (work: () => void, delayInMilliseconds: number) => void;\n" +
				"    readonly scheduleRepeating: (work: () => void, intervalInMilliseconds: number) => void;\n}\n"},
	}
	for _, programCase := range cases {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := clockFiles(clockSubject, source, nil)
			if programCase.clock == "" {
				delete(files, clockCapabilityFile)
			} else {
				files[clockCapabilityFile] = programCase.clock
			}
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireClock, files, clockSubject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// clockAnsweringFixture is a nexus's Clock whose readings answer an instant and a Duration: the lines of its members
// that read the time, which name the two types as HeldInstant and HeldDuration, and the members of each of those. Its
// waits are a Duration's fields, and its option is `holdProcess`.
func clockAnsweringFixture(readings string, instantMembers string, durationMembers string) string {
	return "export interface HeldInstant {\n" + instantMembers + "}\n" +
		"export interface HeldDuration {\n" + durationMembers + "}\n" +
		"export interface DurationFieldsInterface {\n    readonly seconds?: number;\n" +
		"    readonly milliseconds?: number;\n}\nexport interface ClockOptionsInterface {\n" +
		"    readonly holdProcess?: boolean;\n}\nexport declare const Clock: {\n" + readings +
		"    readonly schedule: (work: () => void, delay: DurationFieldsInterface, options?: ClockOptionsInterface) " +
		"=> void;\n    readonly scheduleRepeating: (\n        work: () => void,\n" +
		"        interval: DurationFieldsInterface,\n        options?: ClockOptionsInterface,\n    ) => void;\n};\n"
}

// The members of the two types a Clock answers, and the readings that answer them, each by the name one nexus gives it.
const (
	clockReadsNow               = "    readonly now: () => HeldInstant;\n"
	clockReadsInstant           = "    readonly instant: () => HeldInstant;\n"
	clockReadsElapsed           = "    readonly elapsed: () => HeldDuration;\n"
	clockReadsMonotonicDuration = "    readonly monotonicDuration: () => HeldDuration;\n"
	clockReadsMilliseconds      = "    readonly nowInMilliseconds: () => number;\n" +
		"    readonly elapsedInMilliseconds: () => number;\n"
	clockInstantMilliseconds  = "    readonly toMillisecondsSinceUnixEpoch: () => number;\n"
	clockInstantDate          = "    readonly toDate: () => Date;\n"
	clockDurationMilliseconds = "    readonly toMilliseconds: () => number;\n"
	clockDurationUnits        = "    readonly total: (unit: 'Millisecond' | 'Second') => number;\n"
)

// clockSpelling is one nexus's Clock, and the call that answers each of the three reads there, empty where none does.
type clockSpelling struct {
	name           string
	clock          string
	dateNow        string
	newDate        string
	performanceNow string
	// becomes is what a read's type turns into by the finding's id, written `before` to `after`, for each read whose
	// rewrite is a suggestion since the answer has another type.
	becomes map[string][2]string
	// isReserved is whether performanceNow is a reading nexus keeps for its own timing, so its rewrite is a suggestion
	// though the type stays.
	isReserved bool
}

// clockStopWatchFile is where the fixture's `paths` map `@nexus/source/time/StopWatch`.
const clockStopWatchFile = "libraries/nexus/source/time/StopWatch.ts"

// clockSpellings are each Clock a nexus has had or may have: with only `now`, with only `instant`, with both, with
// neither beside the millisecond readings, and with no member the rule knows for a read.
func clockSpellings() []clockSpelling {
	return []clockSpelling{
		{name: "only now, and total",
			clock: clockAnsweringFixture(clockReadsNow+clockReadsElapsed+clockReadsMilliseconds,
				clockInstantMilliseconds+clockInstantDate, clockDurationUnits),
			dateNow: "Clock.now().toMillisecondsSinceUnixEpoch()", newDate: "Clock.now().toDate()",
			performanceNow: "Clock.elapsed().total('Millisecond')"},
		{name: "only instant, and toMilliseconds",
			clock: clockAnsweringFixture(clockReadsInstant+clockReadsElapsed,
				clockInstantMilliseconds+clockInstantDate, clockDurationMilliseconds),
			dateNow: "Clock.instant().toMillisecondsSinceUnixEpoch()", newDate: "Clock.instant().toDate()",
			performanceNow: "Clock.elapsed().toMilliseconds()"},
		{name: "instant, monotonicDuration, and no Date",
			clock: clockAnsweringFixture(clockReadsInstant+clockReadsMonotonicDuration, clockInstantMilliseconds,
				clockDurationMilliseconds),
			dateNow: "Clock.instant().toMillisecondsSinceUnixEpoch()", newDate: "Clock.instant()",
			performanceNow: "Clock.monotonicDuration().toMilliseconds()",
			becomes:        map[string][2]string{"newDate": {"Date", "HeldInstant"}}, isReserved: true},
		{name: "readings of other types",
			clock: clockAnsweringFixture(clockReadsInstant+"    readonly nowAsDate: () => any;\n"+
				"    readonly elapsedInMilliseconds: () => bigint;\n",
				"    readonly toMillisecondsSinceUnixEpoch: () => number | undefined;\n", ""),
			dateNow: "Clock.instant().toMillisecondsSinceUnixEpoch()", newDate: "Clock.nowAsDate()",
			performanceNow: "Clock.elapsedInMilliseconds()",
			becomes: map[string][2]string{"dateNow": {"number", "number | undefined"}, "newDate": {"Date", "any"},
				"performanceNow": {"number", "bigint"}}},
		{name: "every name at once",
			clock: clockAnsweringFixture(clockReadsNow+clockReadsInstant+clockReadsElapsed+
				clockReadsMonotonicDuration+clockReadsMilliseconds+"    readonly nowAsDate: () => Date;\n",
				clockInstantMilliseconds+clockInstantDate, clockDurationMilliseconds+clockDurationUnits),
			dateNow: "Clock.instant().toMillisecondsSinceUnixEpoch()", newDate: "Clock.instant().toDate()",
			performanceNow: "Clock.monotonicDuration().toMilliseconds()", isReserved: true},
		{name: "a now that answers a number, beside the millisecond readings",
			clock: clockAnsweringFixture("    readonly now: () => number;\n    readonly nowAsDate: () => Date;\n"+
				clockReadsMilliseconds, "", ""),
			dateNow: "Clock.nowInMilliseconds()", newDate: "Clock.nowAsDate()",
			performanceNow: "Clock.elapsedInMilliseconds()"},
		{name: "none of the readings", clock: clockAnsweringFixture("", "", "")},
		{name: "readings held as values, with nothing to call",
			clock: clockAnsweringFixture(clockReadsInstant+"    readonly nowInMilliseconds: number;\n"+
				"    readonly nowAsDate: Date;\n    readonly elapsedInMilliseconds: number;\n",
				"    readonly toMillisecondsSinceUnixEpoch: number;\n    readonly toDate: Date;\n", "")},
		{name: "readings whose answers lack what a read needs",
			clock: clockAnsweringFixture(clockReadsNow+clockReadsInstant+clockReadsElapsed, "", "")},
	}
}

// TestCorrectnessRequireClockAsksTheClockAProgramHas: on each Clock, every read is reported, and is fixed to the
// reading that Clock has, named in the message, with a program that type-checks. A read nothing answers names no member
// and has no fix, and one answered by a value of another type, an instant for a Date among them, has a suggestion in
// place of a fix, which names the type before and after.
func TestCorrectnessRequireClockAsksTheClockAProgramHas(test *testing.T) {
	test.Parallel()
	for _, spelling := range clockSpellings() {
		for _, readCase := range []struct {
			wantId string
			read   string
			answer string
		}{
			{"dateNow", "Date.now()", spelling.dateNow},
			{"newDate", "new Date()", spelling.newDate},
			{"performanceNow", "performance.now()", spelling.performanceNow},
		} {
			test.Run(spelling.name+"/"+readCase.wantId, func(test *testing.T) {
				test.Parallel()
				source := "export const read = " + readCase.read + ";\n"
				files := clockFiles(clockSubject, source, map[string]string{clockCapabilityFile: spelling.clock})
				result := rule_testing.RunTypedFiles(test, CorrectnessRequireClock, files, clockSubject)
				rule_testing.ExpectFindings(test, result, readCase.wantId)
				finding := result.Diagnostics[0]
				if readCase.answer == "" {
					expectNoMemberNamed(test, finding, clockCapabilityName)
					return
				}
				if !strings.Contains(finding.Message.Description, "`"+readCase.answer+"`") {
					test.Fatalf("the message %q doesn't name %q", finding.Message.Description, readCase.answer)
				}
				fixed := clockImport + "export const read = " + readCase.answer + ";\n"
				types, isRetyped := spelling.becomes[readCase.wantId]
				isReserved := spelling.isReserved && readCase.wantId == "performanceNow"
				if isRetyped || isReserved {
					if len(finding.Fixes) != 0 || len(finding.Suggestions) != 1 {
						test.Fatalf("want one suggestion and no fix, got %d and %d", len(finding.Suggestions),
							len(finding.Fixes))
					}
					wantMessage := "Write `" + readCase.answer + "` here. The value becomes `" + types[1] +
						"` where it was `" + types[0] + "`, so what reads it must change too."
					if isReserved {
						wantMessage = "Write `" + readCase.answer + "` here, where a single reading is what the " +
							"code needs. One reading means nothing alone: how long work took is the difference of two."
					}
					if finding.Suggestions[0].Message.Description != wantMessage {
						test.Fatalf("the suggestion says %q, want %q", finding.Suggestions[0].Message.Description,
							wantMessage)
					}
					suggested := result.SourceFile.Text()
					edit := finding.Suggestions[0].Fixes[0]
					suggested = suggested[:edit.Range.Pos()] + edit.Text + suggested[edit.Range.End():]
					if suggested != fixed {
						test.Fatalf("the suggestion writes:\n%s\nwant:\n%s", suggested, fixed)
					}
				} else {
					rule_testing.ExpectFixedSource(test, result, fixed)
				}
				expectFixedProgramTypeChecks(test, files, clockSubject, fixed)
			})
		}
	}
}

// TestCorrectnessRequireClockSendsAMeasureToStopWatch: where the clock answers `performance.now()` with a reading
// nexus keeps for its own timing, the fix pass leaves the file alone, and the message names StopWatch and its module
// only where the program's StopWatch module exports it. An older Clock, whose reading any caller may take, is still
// fixed, with StopWatch beside it or not, and its message names no StopWatch.
func TestCorrectnessRequireClockSendsAMeasureToStopWatch(test *testing.T) {
	test.Parallel()
	source := "export const begun = performance.now();\n"
	reserved := clockAnsweringFixture(clockReadsMonotonicDuration, "", clockDurationMilliseconds)
	exported := "export class StopWatch {}\n"
	for _, row := range []struct {
		name             string
		clock            string
		stopWatch        string
		isStopWatchNamed bool
		fixed            string
	}{
		{"with StopWatch", reserved, exported, true, ""},
		{"with no StopWatch module", reserved, "", false, ""},
		{"with a StopWatch module that exports none", reserved, "export const lap = 0;\n", false, ""},
		{"with StopWatch as a type alone", reserved, "export interface StopWatch {}\n", false, ""},
		{"an older Clock with StopWatch", clockCapabilityFixture, exported, false, "Clock.elapsedInMilliseconds()"},
		{"an older Clock with none", clockCapabilityFixture, "", false, "Clock.elapsedInMilliseconds()"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			others := map[string]string{clockCapabilityFile: row.clock}
			if row.stopWatch != "" {
				others[clockStopWatchFile] = row.stopWatch
			}
			files := clockFiles(clockSubject, source, others)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireClock, files, clockSubject)
			rule_testing.ExpectFindings(test, result, "performanceNow")
			description := result.Diagnostics[0].Message.Description
			if named := strings.Contains(description, "`StopWatch` from '@nexus/source/time/StopWatch'"); named !=
				row.isStopWatchNamed || strings.Contains(description, "StopWatch") != row.isStopWatchNamed {
				test.Fatalf("want StopWatch named %t, got %q", row.isStopWatchNamed, description)
			}
			// The finding names the reading either way, so a Clock the rule can't read never passes for a reserved one.
			call := row.fixed
			if call == "" {
				call = "Clock.monotonicDuration().toMilliseconds()"
				expectMessage(test, description, []string{"since one", "alone means nothing", "is a suggestion."}, nil)
			}
			expectMessage(test, description, []string{"`" + call + "`"}, nil)
			want := source
			if row.fixed != "" {
				want = clockImport + "export const begun = " + row.fixed + ";\n"
			}
			if fixed := fixedThroughTheFixPass(test, CorrectnessRequireClock, files, clockSubject); fixed != want {
				test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, want)
			}
		})
	}
}

// TestCorrectnessRequireClockWritesAWaitAsTheClockTakesIt: where Clock's waits are a Duration's fields, each timer's
// message writes one, with the process option by the name this Clock gives it.
func TestCorrectnessRequireClockWritesAWaitAsTheClockTakesIt(test *testing.T) {
	test.Parallel()
	source := "setTimeout(() => undefined, 1);\nsetInterval(() => undefined, 1);\nexport {};\n"
	files := clockFiles(clockSubject, source, map[string]string{clockCapabilityFile: clockAnsweringFixture("", "", "")})
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireClock, files, clockSubject)
	rule_testing.ExpectFindings(test, result, "timeout", "interval")
	wants := [][]string{
		{"`Clock.schedule(work, { milliseconds: delayInMilliseconds })`",
			"`Clock.schedule(work, { milliseconds: delayInMilliseconds }, { holdProcess: false })`"},
		{"`Clock.scheduleRepeating(work, { milliseconds: intervalInMilliseconds })`", "`holdProcess: false`"},
	}
	for index, parts := range wants {
		description := result.Diagnostics[index].Message.Description
		for _, part := range parts {
			if !strings.Contains(description, part) {
				test.Fatalf("the message %q doesn't say %q", description, part)
			}
		}
	}
}

// TestCorrectnessRequireClockReadsNodesGlobals: Node's timers and `performance`, which `@types/node` declares from
// a module inside `declare global`, are the globals too, a timer reported with no fix and `performance.now()` fixed.
func TestCorrectnessRequireClockReadsNodesGlobals(test *testing.T) {
	test.Parallel()
	source := "export function begin(work: () => void): number {\n" +
		"    setTimeout(work, 1).unref();\n    setInterval(work, 1).unref();\n    return performance.now();\n}\n"
	nodeGlobals := map[string]string{"types/node-globals.d.ts": clockNodeGlobals}
	files := clockFiles(clockSubject, source, nodeGlobals)
	files["tsconfig.json"] = clockNodeTsconfig
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireClock, files, clockSubject)
	rule_testing.ExpectFindings(test, result, "timeout", "interval", "performanceNow")
	for index, diagnostic := range result.Diagnostics[:2] {
		if len(diagnostic.Fixes) != 0 {
			test.Fatalf("timer %d carries a fix: %+v", index, diagnostic.Fixes)
		}
	}
	want := clockImport + "export function begin(work: () => void): number {\n" +
		"    setTimeout(work, 1).unref();\n    setInterval(work, 1).unref();\n" +
		"    return Clock.elapsedInMilliseconds();\n}\n"
	rule_testing.ExpectFixedSource(test, result, want)
	expectFixedProgramTypeChecks(test, files, clockSubject, want)
}
