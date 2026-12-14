package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// processEndSubject is the file each case judges, a module of the product.
const processEndSubject = "source/orders/Orders.ts"

// processEndProcessFile is where the fixture's `paths` map `@nexus/source/system/Process`.
const processEndProcessFile = "libraries/nexus/source/system/Process.ts"

// processEndTsconfig is a project that reaches nexus by its alias, as every Structure project does, with no DOM, so
// `process` is declared only where Node's globals declare it.
const processEndTsconfig = `{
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

// processEndNodeGlobals declares Node's `process` as `@types/node` does, a global declared from a module.
const processEndNodeGlobals = `
export {};
declare global {
    var process: {
        exit(code?: number): never;
        exitCode: number | undefined;
        cwd(): string;
    };
}
`

// processEndProcessFixture stands in for nexus's Process: the process in effect behind it, and the `Process` object
// code calls with its two endings.
const processEndProcessFixture = `
export interface ProcessInterface {
    readonly end: (exitCode: number) => Promise<void>;
    readonly exitWithError: (message: string, exitCode?: number) => never;
}
declare const processInEffect: ProcessInterface;
export const Process: ProcessInterface = {
    end: (exitCode) => processInEffect.end(exitCode),
    exitWithError: (message, exitCode) => processInEffect.exitWithError(message, exitCode),
};
`

// processEndWorld is what the product's code calls, in a module of its own: a value named as the global is.
const processEndWorld = `
export const process = { exit: (code: number): number => code };
`

// processEndFiles is the fixture's program with source as the subject at subject.
func processEndFiles(subject string, source string) map[string]string {
	return map[string]string{
		"tsconfig.json":           processEndTsconfig,
		"types/node-globals.d.ts": processEndNodeGlobals,
		processEndProcessFile:     processEndProcessFixture,
		"source/world/World.ts":   processEndWorld,
		subject:                   source,
	}
}

// processEndFail is a function that ends the machine's process, the shape every reported case writes.
const processEndFail = "export function fail(): void {\n    process.exit(1);\n}\n"

// processEndReportedCase is one exit the rule reports, in a file at subject.
type processEndReportedCase struct {
	name    string
	subject string
	source  string
}

// processEndReportedCases are each spelling of an exit and each kind of file the rule judges: a module of the
// product, a test, and nexus's own source outside its adapters, its environments and Process's own module.
func processEndReportedCases() []processEndReportedCase {
	return []processEndReportedCase{
		{"process.exit(1)", processEndSubject, processEndFail},
		{"process.exit() with no exit code", processEndSubject,
			"export function done(): void {\n    process.exit();\n}\n"},
		{"globalThis.process.exit(0)", processEndSubject,
			"export function done(): void {\n    globalThis.process.exit(0);\n}\n"},
		{"a parenthesized receiver and callee", processEndSubject,
			"export function fail(): void {\n    ((process).exit)(1);\n}\n"},
		{"an optional call", processEndSubject, "export function fail(): void {\n    process.exit?.(1);\n}\n"},
		{"an exit inside a callback", processEndSubject,
			"export function onFailure(work: Promise<void>): void {\n" +
				"    work.catch(function() {\n        process.exit(1);\n    });\n}\n"},
		{"a test", "source/orders/Orders.test.ts", processEndFail},
		{"nexus's own source", "libraries/nexus/source/command-line/CommandLineInterface.ts", processEndFail},
		{"a file beside Process's module", "libraries/nexus/source/system/process/ProcessEnding.ts", processEndFail},
		{"a file outside nexus named as nexus's adapters are", "source/orders/OrdersNativeAdapter.ts",
			processEndFail},
		{"a file in nexus named as its native files were", "libraries/nexus/source/system/process/NativeProcess.ts",
			processEndFail},
		{"a file in nexus named Adapter alone", "libraries/nexus/source/system/process/Adapter.ts", processEndFail},
	}
}

// TestCorrectnessRequireProcessEndReportsEachExit is the positive baseline: every call that ends the machine's
// process is reported, with no fix.
func TestCorrectnessRequireProcessEndReportsEachExit(test *testing.T) {
	test.Parallel()
	for _, reportedCase := range processEndReportedCases() {
		test.Run(reportedCase.name, func(test *testing.T) {
			test.Parallel()
			files := processEndFiles(reportedCase.subject, reportedCase.source)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireProcessEnd, files, reportedCase.subject)
			rule_testing.ExpectFindings(test, result, "exit")
			if len(result.Diagnostics[0].Fixes) != 0 {
				test.Fatalf("the finding carries a fix: %+v", result.Diagnostics[0].Fixes)
			}
		})
	}
}

// TestCorrectnessRequireProcessEndReportsTheCallWhole: the finding spans the whole call, its exit code among it, so
// the place a reader is sent to is the exit as written.
func TestCorrectnessRequireProcessEndReportsTheCallWhole(test *testing.T) {
	test.Parallel()
	files := processEndFiles(processEndSubject, processEndFail)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireProcessEnd, files, processEndSubject)
	rule_testing.ExpectFindings(test, result, "exit")
	diagnostic := result.Diagnostics[0]
	if got := processEndFail[diagnostic.Range.Pos():diagnostic.Range.End()]; got != "process.exit(1)" {
		test.Fatalf("the finding spans %q, want the call", got)
	}
}

// TestCorrectnessRequireProcessEndNamesBothEndings: the message names the module and both of Process's endings, so
// the reader is sent to the capability their nexus has.
func TestCorrectnessRequireProcessEndNamesBothEndings(test *testing.T) {
	test.Parallel()
	files := processEndFiles(processEndSubject, processEndFail)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireProcessEnd, files, processEndSubject)
	rule_testing.ExpectFindings(test, result, "exit")
	description := result.Diagnostics[0].Message.Description
	for _, want := range []string{
		"'" + processEndCapabilityModule + "'",
		"`await Process.end(exitCode)`",
		"`Process.exitWithError(message)`",
	} {
		if !strings.Contains(description, want) {
			test.Fatalf("the message %q does not name %s", description, want)
		}
	}
	if strings.Contains(description, "{{") {
		test.Fatalf("the message %q leaves a placeholder unfilled", description)
	}
}

// TestCorrectnessRequireProcessEndReportsEveryExitInAFile: each exit is its own finding, so a file with two reads two.
func TestCorrectnessRequireProcessEndReportsEveryExitInAFile(test *testing.T) {
	test.Parallel()
	source := "export function end(failed: boolean): void {\n    if(failed) {\n        process.exit(1);\n    }\n" +
		"    process.exit(0);\n}\n"
	files := processEndFiles(processEndSubject, source)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireProcessEnd, files, processEndSubject)
	rule_testing.ExpectFindings(test, result, "exit", "exit")
}

// processEndSilentCase is one file the rule leaves alone.
type processEndSilentCase struct {
	name    string
	subject string
	source  string
}

// processEndSilentCases are the calls that end no machine's process through its global, the reads of `process` that
// end nothing, and nexus's files that end it on purpose.
func processEndSilentCases() []processEndSilentCase {
	return []processEndSilentCase{
		{"a local process shadowing the global", processEndSubject,
			"const process = { exit: (code: number): number => code };\nexport function fail(): number {\n" +
				"    return process.exit(1);\n}\n"},
		{"a parameter named process", processEndSubject,
			"export function fail(process: { exit(code: number): void }): void {\n    process.exit(1);\n}\n"},
		{"an import named process", processEndSubject,
			"// Dependencies - Utilities\nimport { process } from '../world/World';\n\n" +
				"export function fail(): number {\n    return process.exit(1);\n}\n"},
		{"a method named exit on another object", processEndSubject,
			"class Shell {\n    exit(code: number): number {\n        return code;\n    }\n}\n" +
				"export function fail(shell: Shell): number {\n    return shell.exit(1);\n}\n"},
		{"a bare exit called", processEndSubject,
			"function exit(code: number): number {\n    return code;\n}\nexport const code = exit(1);\n"},
		{"another member of process called", processEndSubject,
			"export function root(): string {\n    return process.cwd();\n}\n"},
		{"process.exit read, not called", processEndSubject, "export const ending = process.exit;\n"},
		{"an exit code set", processEndSubject, "export function fail(): void {\n    process.exitCode = 1;\n}\n"},
		{"a child program's source held in a string", processEndSubject,
			"export const childSource = 'process.stdout.write(\"done\"); process.exit(3);';\n"},
		{"an adapter in nexus", "libraries/nexus/source/system/process/ProcessNativeAdapter.ts",
			asNexusAdapter("Process", "export function exit(exitCode: number): never {\n"+
				"    return process.exit(exitCode);\n}\n")},
		{"a file in nexus's environment folder", "libraries/nexus/source/environment/BuildEnvironment.ts",
			processEndFail},
	}
}

// TestCorrectnessRequireProcessEndStaysSilent: none of these ends the machine's process through its global, or each is
// one of nexus's files that ends it on purpose.
func TestCorrectnessRequireProcessEndStaysSilent(test *testing.T) {
	test.Parallel()
	for _, silentCase := range processEndSilentCases() {
		test.Run(silentCase.name, func(test *testing.T) {
			test.Parallel()
			files := processEndFiles(silentCase.subject, silentCase.source)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireProcessEnd, files, silentCase.subject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestCorrectnessRequireProcessEndLeavesProcessOwnModuleAlone: Process's own module defines the ending, so an exit
// written there is left alone, while the same exit in the module beside it is reported.
func TestCorrectnessRequireProcessEndLeavesProcessOwnModuleAlone(test *testing.T) {
	test.Parallel()
	beside := "libraries/nexus/source/system/ProcessArguments.ts"
	baseline := rule_testing.RunTypedFiles(
		test,
		CorrectnessRequireProcessEnd,
		processEndFiles(beside, processEndFail),
		beside,
	)
	rule_testing.ExpectFindings(test, baseline, "exit")

	files := processEndFiles(processEndSubject, processEndFail)
	files[processEndProcessFile] = processEndProcessFixture + processEndFail
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireProcessEnd, files, processEndProcessFile)
	rule_testing.ExpectClean(test, result)
}

// processEndPlainFunctions is a Process as nexus wrote it before its `Process` object: refusing as a plain function,
// and no `Process`.
const processEndPlainFunctions = "export function exitProcessWithError(message: string): never {\n" +
	"    throw new Error(message);\n}\n"

// TestCorrectnessRequireProcessEndJudgesOnlyAProgramWithTheCapability: a program whose nexus has Process with both
// endings is judged; one with no Process module, a Process module that exports no `Process`, one that refuses through
// a plain function alone, a `Process` missing either ending, or a `Process` that is a type alone has no ending to send
// an exit to, so none of its files is judged.
func TestCorrectnessRequireProcessEndJudgesOnlyAProgramWithTheCapability(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name     string
		process  string
		reported bool
	}{
		{"a Process with both endings", processEndProcessFixture, true},
		{"no Process mapped", "", false},
		{"a Process module that exports no Process", "export const processVersion = 1;\n", false},
		{"a Process that refuses through a plain function alone", processEndPlainFunctions, false},
		{"a Process without end",
			"export const Process = {\n    exitWithError: (message: string): never => {\n" +
				"        throw new Error(message);\n    },\n};\n", false},
		{"a Process without exitWithError",
			"export const Process = {\n    end: (exitCode: number): Promise<void> => Promise.resolve(void exitCode),\n};\n",
			false},
		{"a Process that is a type alone",
			"export interface Process {\n    readonly end: (exitCode: number) => Promise<void>;\n" +
				"    readonly exitWithError: (message: string) => never;\n}\n", false},
	}
	for _, programCase := range cases {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := processEndFiles(processEndSubject, processEndFail)
			if programCase.process == "" {
				delete(files, processEndProcessFile)
			} else {
				files[processEndProcessFile] = programCase.process
			}
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireProcessEnd, files, processEndSubject)
			if programCase.reported {
				rule_testing.ExpectFindings(test, result, "exit")
				return
			}
			rule_testing.ExpectClean(test, result)
		})
	}
}
