package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// currentCapabilitySubject is the file each case judges, a module of the product.
const currentCapabilitySubject = "source/orders/Orders.ts"

// Where the fixture's `paths` map nexus's clock, random and file system modules.
const (
	currentClockFile      = "libraries/nexus/source/time/Clock.ts"
	currentRandomFile     = "libraries/nexus/source/security/Random.ts"
	currentFileSystemFile = "libraries/nexus/source/file-system/FileSystem.ts"
)

// currentCapabilityTsconfig is a project that reaches nexus by its alias, as every Structure project does.
const currentCapabilityTsconfig = `{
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

// currentClockFixture stands in for nexus's Clock module: the adapter in effect behind `currentClock()` and
// `currentClockForWait(holdsProcess)`, and the `Clock` capability built on them, whose `schedule` takes the options
// that carry `holdsProcess`. The module calls through its own functions, as nexus's does.
const currentClockFixture = `
export interface ClockTimerInterface {
    readonly cancel: () => void;
}
export interface ClockAdapterInterface {
    readonly nowInMilliseconds: () => number;
    readonly elapsedInMilliseconds: () => number;
    readonly schedule: (work: () => void, delayInMilliseconds: number) => ClockTimerInterface;
}
declare const clockInEffect: ClockAdapterInterface;
export function currentClock(): ClockAdapterInterface {
    return clockInEffect;
}
export function currentClockForWait(holdsProcess: boolean): ClockAdapterInterface {
    void holdsProcess;
    return currentClock();
}
export function runWithClock<Result>(clock: ClockAdapterInterface, work: () => Result): Result {
    void clock;
    return work();
}
export interface ClockScheduleOptionsInterface {
    readonly holdsProcess?: boolean;
}
export interface ClockInterface extends ClockAdapterInterface {
    readonly schedule: (
        work: () => void,
        delayInMilliseconds: number,
        options?: ClockScheduleOptionsInterface,
    ) => ClockTimerInterface;
}
export const Clock: ClockInterface = {
    nowInMilliseconds: () => currentClock().nowInMilliseconds(),
    elapsedInMilliseconds: () => currentClock().elapsedInMilliseconds(),
    schedule: (work, delayInMilliseconds, options = {}) =>
        currentClockForWait(options.holdsProcess !== false).schedule(work, delayInMilliseconds),
};
`

// currentRandomFixture stands in for nexus's Random module: an adapter with a member the `Random` capability lacks,
// `fillWords`, and one holding members of its own, `words`.
const currentRandomFixture = `
export interface RandomWordsInterface {
    readonly fill: (words: Uint32Array) => void;
}
export interface RandomAdapterInterface {
    readonly fillBytes: (bytes: Uint8Array) => void;
    readonly fillWords: (words: Uint32Array) => void;
    readonly words: RandomWordsInterface;
}
declare const randomInEffect: RandomAdapterInterface;
export function currentRandom(): RandomAdapterInterface {
    return randomInEffect;
}
export interface RandomInterface {
    readonly fillBytes: (bytes: Uint8Array) => void;
    readonly words: RandomWordsInterface;
}
export const Random: RandomInterface = {
    fillBytes: (bytes) => currentRandom().fillBytes(bytes),
    words: { fill: (words) => currentRandom().words.fill(words) },
};
`

// currentFileSystemFixture stands in for nexus's FileSystem module, which exports `currentFileSystem` and no
// capability named for it.
const currentFileSystemFixture = `
export interface FileSystemFileInterface {
    readonly readText: (path: string) => string;
}
export interface FileSystemAdapterInterface {
    readonly file: FileSystemFileInterface;
}
declare const fileSystemInEffect: FileSystemAdapterInterface;
export function currentFileSystem(): FileSystemAdapterInterface {
    return fileSystemInEffect;
}
`

// currentCapabilityFiles is the fixture's program with source as the subject at subject, and any other files a case
// adds or, by an empty text, removes.
func currentCapabilityFiles(subject string, source string, others map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":       currentCapabilityTsconfig,
		currentClockFile:      currentClockFixture,
		currentRandomFile:     currentRandomFixture,
		currentFileSystemFile: currentFileSystemFixture,
	}
	for name, contents := range others {
		if contents == "" {
			delete(files, name)
			continue
		}
		files[name] = contents
	}
	files[subject] = source
	return files
}

// The imports a subject writes for the functions it calls through.
const (
	importCurrentClock = "// Dependencies - Nexus\nimport { currentClock } from '@nexus/source/time/Clock';\n\n"
	importClockForWait = "// Dependencies - Nexus\nimport { currentClockForWait } from '@nexus/source/time/Clock';\n\n"
	importRandom       = "// Dependencies - Nexus\nimport { currentRandom } from '@nexus/source/security/Random';\n\n"
	importFileSystem   = "// Dependencies - Nexus\n" +
		"import { currentFileSystem } from '@nexus/source/file-system/FileSystem';\n\n"
)

// The imports a fix leaves, the capability joined beside the function.
const (
	importedClockCurrentClock = "// Dependencies - Nexus\n" +
		"import { Clock, currentClock } from '@nexus/source/time/Clock';\n\n"
	importedClockForWait = "// Dependencies - Nexus\n" +
		"import { Clock, currentClockForWait } from '@nexus/source/time/Clock';\n\n"
)

// scheduleBody is a function that schedules work on what the expression gives it, written for each spelling.
func scheduleBody(through string) string {
	return "export function later(work: () => void): void {\n    " + through + ";\n}\n"
}

// currentCapabilityFixedCase is one call through a function the rule reports and fixes, in a file at subject.
type currentCapabilityFixedCase struct {
	name    string
	subject string
	source  string
	wantId  string
	fixed   string
}

// currentCapabilityFixedCases are each call the rule fixes, each spelling of the function, and each kind of file it
// judges: a module of the product, a test, nexus's own source outside the function's module, and a module in the
// same folder as the function's.
func currentCapabilityFixedCases() []currentCapabilityFixedCase {
	scheduled := importCurrentClock + scheduleBody("currentClock().schedule(work, 10)")
	scheduledFixed := importedClockCurrentClock + scheduleBody("Clock.schedule(work, 10)")
	return []currentCapabilityFixedCase{
		{"currentClock().schedule", currentCapabilitySubject, scheduled, "callThrough", scheduledFixed},
		{"currentClock().nowInMilliseconds", currentCapabilitySubject,
			importCurrentClock + "export const placedAt = currentClock().nowInMilliseconds();\n", "callThrough",
			importedClockCurrentClock + "export const placedAt = Clock.nowInMilliseconds();\n"},
		{"currentClockForWait(false).schedule", currentCapabilitySubject,
			importClockForWait + scheduleBody("currentClockForWait(false).schedule(work, 10)"), "clockForWait",
			importedClockForWait + scheduleBody("Clock.schedule(work, 10, { holdsProcess: false })")},
		{"currentClockForWait given an expression", currentCapabilitySubject,
			importClockForWait + "export function later(work: () => void, quiet: boolean): void {\n" +
				"    currentClockForWait(!quiet).schedule(work, 10);\n}\n", "clockForWait",
			importedClockForWait + "export function later(work: () => void, quiet: boolean): void {\n" +
				"    Clock.schedule(work, 10, { holdsProcess: !quiet });\n}\n"},
		{"currentClockForWait's schedule with a trailing comma", currentCapabilitySubject,
			importClockForWait + scheduleBody("currentClockForWait(true).schedule(\n        work,\n        10,\n    )"),
			"clockForWait",
			importedClockForWait + scheduleBody(
				"Clock.schedule(\n        work,\n        10, { holdsProcess: true },\n    )")},
		{"an alias import", currentCapabilitySubject,
			"// Dependencies - Nexus\nimport { currentClock as clockInEffect } from '@nexus/source/time/Clock';\n\n" +
				scheduleBody("clockInEffect().schedule(work, 10)"), "callThrough",
			"// Dependencies - Nexus\n" +
				"import { Clock, currentClock as clockInEffect } from '@nexus/source/time/Clock';\n\n" +
				scheduleBody("Clock.schedule(work, 10)")},
		{"a namespace import", currentCapabilitySubject,
			"// Dependencies - Nexus\nimport * as ClockModule from '@nexus/source/time/Clock';\n\n" +
				scheduleBody("ClockModule.currentClock().schedule(work, 10)"), "callThrough",
			"// Dependencies - Nexus\nimport * as ClockModule from '@nexus/source/time/Clock';\n" +
				"import { Clock } from '@nexus/source/time/Clock';\n\n" + scheduleBody("Clock.schedule(work, 10)")},
		{"the call in parentheses", currentCapabilitySubject,
			importCurrentClock + scheduleBody("(currentClock()).schedule(work, 10)"), "callThrough", scheduledFixed},
		{"an optional chain", currentCapabilitySubject,
			importCurrentClock + scheduleBody("currentClock()?.schedule(work, 10)"), "callThrough", scheduledFixed},
		{"currentRandom().fillBytes", currentCapabilitySubject,
			importRandom + "export function fill(bytes: Uint8Array): void {\n" +
				"    currentRandom().fillBytes(bytes);\n}\n",
			"callThrough",
			"// Dependencies - Nexus\nimport { currentRandom, Random } from '@nexus/source/security/Random';\n\n" +
				"export function fill(bytes: Uint8Array): void {\n    Random.fillBytes(bytes);\n}\n"},
		{"a test", "source/orders/Orders.Test.ts", scheduled, "callThrough", scheduledFixed},
		{"nexus's own source", "libraries/nexus/source/coordination/Delay.ts", scheduled, "callThrough",
			scheduledFixed},
		{"a module beside the function's own", "libraries/nexus/source/time/StopWatch.ts", scheduled, "callThrough",
			scheduledFixed},
	}
}

// TestCorrectnessNoCallThroughCurrentCapabilityFixesEachCall is the positive baseline: every call through a function
// the rule fixes is reported, rewritten as a call of the capability with its import, and the fixed program
// type-checks.
func TestCorrectnessNoCallThroughCurrentCapabilityFixesEachCall(test *testing.T) {
	test.Parallel()
	for _, fixedCase := range currentCapabilityFixedCases() {
		test.Run(fixedCase.name, func(test *testing.T) {
			test.Parallel()
			files := currentCapabilityFiles(fixedCase.subject, fixedCase.source, nil)
			result := rule_testing.RunTypedFiles(
				test, CorrectnessNoCallThroughCurrentCapability, files, fixedCase.subject)
			rule_testing.ExpectFindings(test, result, fixedCase.wantId)
			rule_testing.ExpectFixedSource(test, result, fixedCase.fixed)
			expectFixedProgramTypeChecks(test, files, fixedCase.subject, fixedCase.fixed)
		})
	}
}

// A current<Capability> function is nexus's by the program's `paths` (mapped_module.NameOf), never by a folder named
// libraries/nexus (#cqzwpnc): nexus vendored under another folder and mapped there is read, and a call through it
// reports, under a root planted in a folder named libraries/nexus as under a plain one.
func TestCorrectnessNoCallThroughCurrentCapabilityJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()

	files := currentCapabilityFiles(currentCapabilitySubject,
		importCurrentClock+"export const placedAt = currentClock().nowInMilliseconds();\n",
		map[string]string{
			"tsconfig.json": strings.Replace(currentCapabilityTsconfig, `"./libraries/nexus/*"`,
				`"./vendor/kernel/*"`, 1),
			currentClockFile:                     "",
			currentRandomFile:                    "",
			currentFileSystemFile:                "",
			"vendor/kernel/source/time/Clock.ts": currentClockFixture,
		})
	rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, CorrectnessNoCallThroughCurrentCapability,
		[]string{"work/libraries/nexus/project"}, files, currentCapabilitySubject, rule.Given[rule.NoOptions]{}, true)
}

// TestCorrectnessNoCallThroughCurrentCapabilityNeedsNoImportWhereTheNameIsInScope: a file that imports the capability
// already gets the call alone, and two calls in one file end with one import.
func TestCorrectnessNoCallThroughCurrentCapabilityNeedsNoImportWhereTheNameIsInScope(test *testing.T) {
	test.Parallel()
	source := importedClockCurrentClock + "export function later(work: () => void): number {\n" +
		"    currentClock().schedule(work, 10);\n    return Clock.nowInMilliseconds();\n}\n"
	files := currentCapabilityFiles(currentCapabilitySubject, source, nil)
	result := rule_testing.RunTypedFiles(
		test, CorrectnessNoCallThroughCurrentCapability, files, currentCapabilitySubject)
	rule_testing.ExpectFindings(test, result, "callThrough")
	want := importedClockCurrentClock + "export function later(work: () => void): number {\n" +
		"    Clock.schedule(work, 10);\n    return Clock.nowInMilliseconds();\n}\n"
	rule_testing.ExpectFixedSource(test, result, want)

	twice := importCurrentClock + "export function later(work: () => void): number {\n" +
		"    currentClock().schedule(work, 10);\n    return currentClock().nowInMilliseconds();\n}\n"
	twiceFiles := currentCapabilityFiles(currentCapabilitySubject, twice, nil)
	twiceWant := importedClockCurrentClock + "export function later(work: () => void): number {\n" +
		"    Clock.schedule(work, 10);\n    return Clock.nowInMilliseconds();\n}\n"
	fixed := fixedThroughTheFixPass(
		test, CorrectnessNoCallThroughCurrentCapability, twiceFiles, currentCapabilitySubject)
	if fixed != twiceWant {
		test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, twiceWant)
	}
	expectFixedProgramTypeChecks(test, twiceFiles, currentCapabilitySubject, fixed)
}

// currentCapabilityUnfixedCase is one call the rule reports with no fix, under the note that says why where there is
// one.
type currentCapabilityUnfixedCase struct {
	name     string
	subject  string
	source   string
	others   map[string]string
	wantId   string
	wantNote string
}

// currentClockWithoutScheduleOptions is the fixture's Clock whose `schedule` takes no options, so a wait's
// `holdsProcess` has nowhere to go.
var currentClockWithoutScheduleOptions = strings.NewReplacer(
	"        options?: ClockScheduleOptionsInterface,\n", "",
	"(work, delayInMilliseconds, options = {}) =>\n        currentClockForWait(options.holdsProcess !== false)",
	"(work, delayInMilliseconds) =>\n        currentClockForWait(true)",
).Replace(currentClockFixture)

// currentCapabilityUnfixedCases are the calls the rule reports with no fix: the file system's, a member the
// capability lacks, a call through a member's member, each call through `currentClockForWait` but a two-argument
// schedule, and each call where the fix would be wrong.
func currentCapabilityUnfixedCases() []currentCapabilityUnfixedCase {
	readText := importFileSystem + "export function read(path: string): string {\n" +
		"    return currentFileSystem().file.readText(path);\n}\n"
	return []currentCapabilityUnfixedCase{
		{name: "currentFileSystem outside its folder", subject: currentCapabilitySubject, source: readText,
			wantId: "fileSystem"},
		{name: "currentFileSystem elsewhere in nexus", subject: "libraries/nexus/source/testing/Test.ts",
			source: readText, wantId: "fileSystem"},
		{name: "a member the capability lacks", subject: currentCapabilitySubject,
			source: importRandom + "export function fill(words: Uint32Array): void {\n" +
				"    currentRandom().fillWords(words);\n}\n",
			wantId: "noMember"},
		{name: "a member's member", subject: currentCapabilitySubject,
			source: importRandom + "export function fill(words: Uint32Array): void {\n" +
				"    currentRandom().words.fill(words);\n}\n",
			wantId: "callThrough", wantNote: "no fix: a call through a member's member"},
		{name: "currentClockForWait read other than by schedule", subject: currentCapabilitySubject,
			source: importClockForWait + "export const placedAt = currentClockForWait(false).nowInMilliseconds();\n",
			wantId: "clockForWait", wantNote: "no fix: a clock for a wait read other than by schedule"},
		{name: "currentClockForWait's schedule given a spread", subject: currentCapabilitySubject,
			source: importClockForWait + "export function later(timing: [() => void, number]): void {\n" +
				"    currentClockForWait(false).schedule(...timing);\n}\n",
			wantId: "clockForWait", wantNote: "no fix: a schedule not given its work and delay alone"},
		{name: "a Clock whose schedule takes no options", subject: currentCapabilitySubject,
			source: importClockForWait + scheduleBody("currentClockForWait(false).schedule(work, 10)"),
			others: map[string]string{currentClockFile: currentClockWithoutScheduleOptions},
			wantId: "clockForWait", wantNote: "no fix: Clock.schedule takes no options"},
		{name: "a name Clock uses, declared here", subject: currentCapabilitySubject,
			source: importCurrentClock + "const Clock = { offsetInMilliseconds: 0 };\n" +
				"export function later(work: () => void): number {\n    currentClock().schedule(work, 10);\n" +
				"    return Clock.offsetInMilliseconds;\n}\n",
			wantId: "callThrough", wantNote: "no fix: Clock names something else here"},
		{name: "a comment inside the callee", subject: currentCapabilitySubject,
			source: importCurrentClock + scheduleBody("currentClock()./* the clock in effect */schedule(work, 10)"),
			wantId: "callThrough", wantNote: "no fix: a comment inside the read"},
	}
}

// TestCorrectnessNoCallThroughCurrentCapabilityReportsWithNoFix: each call whose fix is the caller's judgment, or
// would be wrong, is reported with no fix.
func TestCorrectnessNoCallThroughCurrentCapabilityReportsWithNoFix(test *testing.T) {
	test.Parallel()
	for _, unfixedCase := range currentCapabilityUnfixedCases() {
		test.Run(unfixedCase.name, func(test *testing.T) {
			test.Parallel()
			files := currentCapabilityFiles(unfixedCase.subject, unfixedCase.source, unfixedCase.others)
			result := rule_testing.RunTypedFiles(
				test, CorrectnessNoCallThroughCurrentCapability, files, unfixedCase.subject)
			rule_testing.ExpectFindings(test, result, unfixedCase.wantId)
			for index, diagnostic := range result.Diagnostics {
				if len(diagnostic.Fixes) != 0 {
					test.Fatalf("finding %d carries a fix: %+v", index, diagnostic.Fixes)
				}
			}
			if unfixedCase.wantNote != "" && result.Notes[unfixedCase.wantNote] != 1 {
				test.Fatalf("want the note %q, got notes %v", unfixedCase.wantNote, result.Notes)
			}
		})
	}
}

// TestCorrectnessNoCallThroughCurrentCapabilityNamesTheCapability: each message names the function, the member, and
// the capability to call in its place with its module, or the file system's capabilities.
func TestCorrectnessNoCallThroughCurrentCapabilityNamesTheCapability(test *testing.T) {
	test.Parallel()
	cases := []struct {
		source string
		wantId string
		parts  []string
	}{
		{importCurrentClock + scheduleBody("currentClock().schedule(work, 10)"), "callThrough",
			[]string{"`currentClock()`", "`schedule`", "`Clock.schedule(...)`", "'@nexus/source/time/Clock'"}},
		{importClockForWait + scheduleBody("currentClockForWait(false).schedule(work, 10)"), "clockForWait",
			[]string{"`currentClockForWait(holdsProcess)`", "{ holdsProcess }", "'@nexus/source/time/Clock'"}},
		{importRandom + "export function fill(words: Uint32Array): void {\n" +
			"    currentRandom().fillWords(words);\n}\n", "noMember",
			[]string{"`currentRandom()`", "`Random`", "has no `fillWords`", "'@nexus/source/security/Random'"}},
		{importFileSystem + "export function read(path: string): string {\n" +
			"    return currentFileSystem().file.readText(path);\n}\n", "fileSystem",
			[]string{"`currentFileSystem()`", "`file`", "`File` for `file`"}},
	}
	for _, messageCase := range cases {
		files := currentCapabilityFiles(currentCapabilitySubject, messageCase.source, nil)
		result := rule_testing.RunTypedFiles(
			test, CorrectnessNoCallThroughCurrentCapability, files, currentCapabilitySubject)
		rule_testing.ExpectFindings(test, result, messageCase.wantId)
		description := result.Diagnostics[0].Message.Description
		for _, part := range messageCase.parts {
			if !strings.Contains(description, part) {
				test.Fatalf("the message %q doesn't name %q", description, part)
			}
		}
	}
}

// currentCapabilitySilentCase is one file the rule leaves alone, with any files it adds to the program or removes.
type currentCapabilitySilentCase struct {
	name    string
	subject string
	source  string
	others  map[string]string
}

// currentCapabilityOlderClock is a Clock module from before nexus's Clock capability: `currentClock` and plain
// functions alone.
const currentCapabilityOlderClock = `
export interface ClockAdapterInterface {
    readonly nowInMilliseconds: () => number;
    readonly schedule: (work: () => void, delayInMilliseconds: number) => { readonly cancel: () => void };
}
declare const clockInEffect: ClockAdapterInterface;
export function currentClock(): ClockAdapterInterface {
    return clockInEffect;
}
export function currentDate(): Date {
    return new Date(currentClock().nowInMilliseconds());
}
`

// currentCapabilitySilentCases are the ways a file holds what a function answers without calling through it, a call
// in the function's own module or folder, and a function that is no current function of the program's nexus.
func currentCapabilitySilentCases() []currentCapabilitySilentCase {
	scheduled := importCurrentClock + scheduleBody("currentClock().schedule(work, 10)")
	readText := importFileSystem + "export function read(path: string): string {\n" +
		"    return currentFileSystem().file.readText(path);\n}\n"
	return []currentCapabilitySilentCase{
		{name: "a binding", subject: currentCapabilitySubject,
			source: importCurrentClock + "export function held(): number {\n    const clock = currentClock();\n" +
				"    return clock.nowInMilliseconds();\n}\n"},
		{name: "a default parameter", subject: currentCapabilitySubject,
			source: "// Dependencies - Nexus\n" +
				"import { type ClockAdapterInterface, currentClock } from '@nexus/source/time/Clock';\n\n" +
				"export function stamp(clock: ClockAdapterInterface = currentClock()): number {\n" +
				"    return clock.nowInMilliseconds();\n}\n"},
		{name: "handed on", subject: currentCapabilitySubject,
			source: "// Dependencies - Nexus\n" +
				"import { currentClock, runWithClock } from '@nexus/source/time/Clock';\n\n" +
				"export function again(work: () => number): number {\n" +
				"    return runWithClock(currentClock(), work);\n}\n"},
		{name: "a spread into a stand-in", subject: currentCapabilitySubject,
			source: importCurrentClock + "export const standIn = { ...currentClock(), nowInMilliseconds: () => 0 };\n"},
		{name: "an identity check", subject: currentCapabilitySubject,
			source: "// Dependencies - Nexus\n" +
				"import { type ClockAdapterInterface, currentClock } from '@nexus/source/time/Clock';\n\n" +
				"export function isInEffect(clock: ClockAdapterInterface): boolean {\n" +
				"    return currentClock() === clock;\n}\n"},
		{name: "a member read no call follows", subject: currentCapabilitySubject,
			source: importCurrentClock + "export const schedule = currentClock().schedule;\n"},
		{name: "a member reached through an element access", subject: currentCapabilitySubject,
			source: importCurrentClock + scheduleBody("currentClock()['schedule'](work, 10)")},
		{name: "the function's own module", subject: currentClockFile,
			source: currentClockFixture + "export const placedAt = currentClock().nowInMilliseconds();\n"},
		{name: "a module in the file system's folder", subject: "libraries/nexus/source/file-system/File.ts",
			source: readText},
		{name: "a module beneath the file system's folder",
			subject: "libraries/nexus/source/file-system/native/NativeFile.ts", source: readText},
		{name: "a function of the program's own named currentClock", subject: currentCapabilitySubject,
			source: "// Dependencies - Project\nimport { currentClock } from '../time/Clock';\n\n" +
				scheduleBody("currentClock().schedule(work, 10)"),
			others: map[string]string{"source/time/Clock.ts": currentClockFixture}},
		{name: "a local currentClock", subject: currentCapabilitySubject,
			source: "function currentClock(): { schedule(work: () => void, delay: number): void } {\n" +
				"    return { schedule: (work) => work() };\n}\n" + scheduleBody("currentClock().schedule(work, 10)")},
		{name: "a copy of nexus the program doesn't reach by its alias", subject: currentCapabilitySubject,
			source: "// Dependencies - Project\n" +
				"import { currentClock } from '../../vendor/libraries/nexus/source/time/Clock';\n\n" +
				scheduleBody("currentClock().schedule(work, 10)"),
			others: map[string]string{"vendor/libraries/nexus/source/time/Clock.ts": currentClockFixture}},
		{name: "an older nexus without the Clock capability", subject: currentCapabilitySubject, source: scheduled,
			others: map[string]string{currentClockFile: currentCapabilityOlderClock}},
		{name: "a nexus with no currentClock", subject: currentCapabilitySubject, source: scheduled,
			others: map[string]string{currentClockFile: "export const Clock = { nowInMilliseconds: () => 0 };\n"}},
	}
}

// TestCorrectnessNoCallThroughCurrentCapabilityStaysSilent: none of these calls through one of the program's nexus's
// current functions outside its own module.
func TestCorrectnessNoCallThroughCurrentCapabilityStaysSilent(test *testing.T) {
	test.Parallel()
	for _, silentCase := range currentCapabilitySilentCases() {
		test.Run(silentCase.name, func(test *testing.T) {
			test.Parallel()
			files := currentCapabilityFiles(silentCase.subject, silentCase.source, silentCase.others)
			result := rule_testing.RunTypedFiles(
				test, CorrectnessNoCallThroughCurrentCapability, files, silentCase.subject)
			rule_testing.ExpectClean(test, result)
		})
	}
}
