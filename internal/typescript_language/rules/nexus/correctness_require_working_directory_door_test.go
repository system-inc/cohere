package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// workingDirectoryDoorSubject is the file each case judges, a module of the product.
const workingDirectoryDoorSubject = "source/orders/Orders.ts"

// workingDirectoryDoorProcessFile is where the fixture's `paths` map `@nexus/source/system/Process`.
const workingDirectoryDoorProcessFile = "libraries/nexus/source/system/Process.ts"

// workingDirectoryDoorTsconfig is a project that reaches nexus by its alias, as every Structure project does, with no
// DOM, so `process` is declared only where Node's globals declare it.
const workingDirectoryDoorTsconfig = `{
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

// workingDirectoryDoorNodeGlobals declares Node's `process` as `@types/node` does, a global declared from a module.
const workingDirectoryDoorNodeGlobals = `
export {};
declare global {
    var process: {
        cwd(): string;
        chdir(directory: string): void;
        readonly stdout: { write(text: string): boolean };
    };
}
`

// workingDirectoryDoorProcessFixture stands in for nexus's Process: the process in effect, its working directory and
// the move of it, and a name a file can import from the module first.
const workingDirectoryDoorProcessFixture = `
export interface ProcessInterface {
    readonly workingDirectory: () => string;
    readonly changeWorkingDirectory: (directory: string) => void;
}
declare const processInEffect: ProcessInterface;
export function currentProcess(): ProcessInterface {
    return processInEffect;
}
export function processWorkingDirectory(): string {
    return currentProcess().workingDirectory();
}
export function changeProcessWorkingDirectory(directory: string): void {
    currentProcess().changeWorkingDirectory(directory);
}
`

// workingDirectoryDoorWorld is what the product's code calls, in a module of its own: a helper, and a value named as
// the global is.
const workingDirectoryDoorWorld = `
export function helper(value: string): string {
    return value;
}
export const process = { cwd: (): string => '/', chdir: (directory: string): string => directory };
`

// workingDirectoryDoorOtherNexus are two more of nexus's modules, one whose specifier sorts before the process's and
// one after, so a case can place the import between them.
var workingDirectoryDoorOtherNexus = map[string]string{
	"libraries/nexus/source/coordination/Delay.ts": "export function delay(milliseconds: number): number {\n" +
		"    return milliseconds;\n}\n",
	"libraries/nexus/source/values/Values.ts": "export const zero = 0;\n",
}

// workingDirectoryDoorFiles is the fixture's program with source as the subject at subject.
func workingDirectoryDoorFiles(subject string, source string) map[string]string {
	files := map[string]string{
		"tsconfig.json":                 workingDirectoryDoorTsconfig,
		"types/node-globals.d.ts":       workingDirectoryDoorNodeGlobals,
		workingDirectoryDoorProcessFile: workingDirectoryDoorProcessFixture,
		"source/world/World.ts":         workingDirectoryDoorWorld,
	}
	for name, contents := range workingDirectoryDoorOtherNexus {
		files[name] = contents
	}
	files[subject] = source
	return files
}

// workingDirectoryDoorReadImport is the import a file that imported nothing gets for `processWorkingDirectory`, in
// its organized group.
const workingDirectoryDoorReadImport = "// Dependencies - Nexus\n" +
	"import { processWorkingDirectory } from '@nexus/source/system/Process';\n\n"

// workingDirectoryDoorChangeImport is the import a file that imported nothing gets for
// `changeProcessWorkingDirectory`, in its organized group.
const workingDirectoryDoorChangeImport = "// Dependencies - Nexus\n" +
	"import { changeProcessWorkingDirectory } from '@nexus/source/system/Process';\n\n"

// workingDirectoryDoorFixedCase is one reach the rule reports and fixes, in a file at subject.
type workingDirectoryDoorFixedCase struct {
	name    string
	subject string
	source  string
	wantId  string
	fixed   string
}

// workingDirectoryDoorFixedCases are each reach the rule fixes, each spelling of it, and each kind of file it judges:
// a module of the product, a test, and nexus's own source outside its native files.
func workingDirectoryDoorFixedCases() []workingDirectoryDoorFixedCase {
	root := "export function root(): string {\n    return process.cwd();\n}\n"
	rootFixed := workingDirectoryDoorReadImport +
		"export function root(): string {\n    return processWorkingDirectory();\n}\n"
	move := "export function move(directory: string): void {\n    process.chdir(directory);\n}\n"
	moveFixed := workingDirectoryDoorChangeImport +
		"export function move(directory: string): void {\n    changeProcessWorkingDirectory(directory);\n}\n"
	return []workingDirectoryDoorFixedCase{
		{"process.cwd()", workingDirectoryDoorSubject, root, "workingDirectory", rootFixed},
		{"globalThis.process.cwd()", workingDirectoryDoorSubject,
			"export function root(): string {\n    return globalThis.process.cwd();\n}\n", "workingDirectory",
			rootFixed},
		{"process.chdir(directory)", workingDirectoryDoorSubject, move, "changeWorkingDirectory", moveFixed},
		{"globalThis.process.chdir(directory)", workingDirectoryDoorSubject,
			"export function move(directory: string): void {\n    globalThis.process.chdir(directory);\n}\n",
			"changeWorkingDirectory", moveFixed},
		{"process.chdir with its argument written as an expression and a comment", workingDirectoryDoorSubject,
			"export function move(base: string): void {\n    process.chdir(/* the build's */ base + '/build');\n}\n",
			"changeWorkingDirectory",
			workingDirectoryDoorChangeImport + "export function move(base: string): void {\n" +
				"    changeProcessWorkingDirectory(/* the build's */ base + '/build');\n}\n"},
		{"a test", "source/orders/Orders.test.ts", root, "workingDirectory", rootFixed},
		{"nexus's own source", "libraries/nexus/source/files/Paths.ts", root, "workingDirectory", rootFixed},
		{"a file outside nexus named as nexus's native files are", "source/orders/NativeOrders.ts", move,
			"changeWorkingDirectory", moveFixed},
	}
}

// TestCorrectnessRequireWorkingDirectoryDoorFixesEachReach is the positive baseline: every reach into the machine's
// working directory is reported, rewritten to the same reach into the process in effect with the import written above
// it, and the fixed program type-checks.
func TestCorrectnessRequireWorkingDirectoryDoorFixesEachReach(test *testing.T) {
	test.Parallel()
	for _, fixedCase := range workingDirectoryDoorFixedCases() {
		test.Run(fixedCase.name, func(test *testing.T) {
			test.Parallel()
			files := workingDirectoryDoorFiles(fixedCase.subject, fixedCase.source)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireWorkingDirectoryDoor, files, fixedCase.subject)
			rule_testing.ExpectFindings(test, result, fixedCase.wantId)
			rule_testing.ExpectFixedSource(test, result, fixedCase.fixed)
			expectDoorTypeChecks(test, files, fixedCase.subject, fixedCase.fixed)
		})
	}
}

// TestCorrectnessRequireWorkingDirectoryDoorWritesTheImportOnceForTwoFindings: each finding carries the import with
// its call, the fix pass applies the first, and the second, asked again over a file that imports the name, lands with
// no import of its own, so the import is written once.
func TestCorrectnessRequireWorkingDirectoryDoorWritesTheImportOnceForTwoFindings(test *testing.T) {
	test.Parallel()
	source := "export function roots(): [string, string] {\n    const first = process.cwd();\n" +
		"    return [first, process.cwd()];\n}\n"
	files := workingDirectoryDoorFiles(workingDirectoryDoorSubject, source)
	result := rule_testing.RunTypedFiles(
		test,
		CorrectnessRequireWorkingDirectoryDoor,
		files,
		workingDirectoryDoorSubject,
	)
	rule_testing.ExpectFindings(test, result, "workingDirectory", "workingDirectory")
	for index, diagnostic := range result.Diagnostics {
		if len(diagnostic.Fixes) != 1 {
			test.Fatalf("finding %d carries %d fixes, want its call and import as one", index, len(diagnostic.Fixes))
		}
	}
	want := workingDirectoryDoorReadImport + "export function roots(): [string, string] {\n" +
		"    const first = processWorkingDirectory();\n    return [first, processWorkingDirectory()];\n}\n"
	fixed := doorFixedThroughTheFixPass(
		test,
		CorrectnessRequireWorkingDirectoryDoor,
		files,
		workingDirectoryDoorSubject,
	)
	if fixed != want {
		test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, want)
	}
	expectDoorTypeChecks(test, files, workingDirectoryDoorSubject, fixed)
}

// TestCorrectnessRequireWorkingDirectoryDoorImportsBothNamesOnce: a file that reads the working directory and moves
// it ends with one import naming both, in the order the names sort.
func TestCorrectnessRequireWorkingDirectoryDoorImportsBothNamesOnce(test *testing.T) {
	test.Parallel()
	source := "export function moved(directory: string): string {\n    process.chdir(directory);\n" +
		"    return process.cwd();\n}\n"
	files := workingDirectoryDoorFiles(workingDirectoryDoorSubject, source)
	want := "// Dependencies - Nexus\n" +
		"import { changeProcessWorkingDirectory, processWorkingDirectory } from '@nexus/source/system/Process';\n\n" +
		"export function moved(directory: string): string {\n    changeProcessWorkingDirectory(directory);\n" +
		"    return processWorkingDirectory();\n}\n"
	fixed := doorFixedThroughTheFixPass(
		test,
		CorrectnessRequireWorkingDirectoryDoor,
		files,
		workingDirectoryDoorSubject,
	)
	if fixed != want {
		test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, want)
	}
	expectDoorTypeChecks(test, files, workingDirectoryDoorSubject, fixed)
}

// workingDirectoryDoorImportCase is one file whose fix writes its import in a particular place.
type workingDirectoryDoorImportCase struct {
	name   string
	source string
	fixed  string
}

// workingDirectoryDoorImportCases are the places the import goes: joined into the module's import in the order the
// names sort, beside an import of the module it can't join, among nexus's other imports by specifier, and as a new
// group before a later group's header.
func workingDirectoryDoorImportCases() []workingDirectoryDoorImportCase {
	body := "export function root(): string {\n    return currentProcess().workingDirectory() + process.cwd();\n}\n"
	fixedBody := "export function root(): string {\n" +
		"    return currentProcess().workingDirectory() + processWorkingDirectory();\n}\n"
	plain := "export function root(): string {\n    return helper(process.cwd());\n}\n"
	plainFixed := "export function root(): string {\n    return helper(processWorkingDirectory());\n}\n"
	return []workingDirectoryDoorImportCase{
		{"joined into an existing import",
			"// Dependencies - Nexus\nimport { changeProcessWorkingDirectory, currentProcess } from " +
				"'@nexus/source/system/Process';\n\n" +
				"export const move = changeProcessWorkingDirectory;\n" + body,
			"// Dependencies - Nexus\n" +
				"import { changeProcessWorkingDirectory, currentProcess, processWorkingDirectory } " +
				"from '@nexus/source/system/Process';\n\n" +
				"export const move = changeProcessWorkingDirectory;\n" + fixedBody},
		{"beside a type-only import of the module",
			"// Dependencies - Nexus\nimport type { ProcessInterface } from '@nexus/source/system/Process';\n" +
				"import { currentProcess } from '@nexus/source/system/Process';\n\n" +
				"export type Process = ProcessInterface;\n" + body,
			"// Dependencies - Nexus\nimport type { ProcessInterface } from '@nexus/source/system/Process';\n" +
				"import { currentProcess, processWorkingDirectory } from '@nexus/source/system/Process';\n\n" +
				"export type Process = ProcessInterface;\n" + fixedBody},
		{"among nexus's imports by specifier",
			"// Dependencies - Nexus\nimport { delay } from '@nexus/source/coordination/Delay';\n" +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				"export function root(): string {\n    return delay(zero) + process.cwd();\n}\n",
			"// Dependencies - Nexus\nimport { delay } from '@nexus/source/coordination/Delay';\n" +
				"import { processWorkingDirectory } from '@nexus/source/system/Process';\n" +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				"export function root(): string {\n    return delay(zero) + processWorkingDirectory();\n}\n"},
		{"a new group before a later group",
			"// Dependencies - Utilities\nimport { helper } from '../world/World';\n\n" + plain,
			workingDirectoryDoorReadImport +
				"// Dependencies - Utilities\nimport { helper } from '../world/World';\n\n" + plainFixed},
	}
}

// TestCorrectnessRequireWorkingDirectoryDoorWritesTheImportWhereTheHouseOrdersIt: each fix's import lands where the
// house's import rules want it, and the fixed program type-checks.
func TestCorrectnessRequireWorkingDirectoryDoorWritesTheImportWhereTheHouseOrdersIt(test *testing.T) {
	test.Parallel()
	for _, importCase := range workingDirectoryDoorImportCases() {
		test.Run(importCase.name, func(test *testing.T) {
			test.Parallel()
			files := workingDirectoryDoorFiles(workingDirectoryDoorSubject, importCase.source)
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireWorkingDirectoryDoor,
				files,
				workingDirectoryDoorSubject,
			)
			rule_testing.ExpectFindings(test, result, "workingDirectory")
			rule_testing.ExpectFixedSource(test, result, importCase.fixed)
			expectDoorTypeChecks(test, files, workingDirectoryDoorSubject, importCase.fixed)
		})
	}
}

// TestCorrectnessRequireWorkingDirectoryDoorNeedsNoImportWhereTheNameIsInScope: a file that imports the name already
// gets the callee alone.
func TestCorrectnessRequireWorkingDirectoryDoorNeedsNoImportWhereTheNameIsInScope(test *testing.T) {
	test.Parallel()
	source := "// Dependencies - Nexus\n" +
		"import { changeProcessWorkingDirectory } from '@nexus/source/system/Process';\n\n" +
		"export function move(directory: string): void {\n    changeProcessWorkingDirectory(directory);\n" +
		"    process.chdir(directory);\n}\n"
	files := workingDirectoryDoorFiles(workingDirectoryDoorSubject, source)
	result := rule_testing.RunTypedFiles(
		test,
		CorrectnessRequireWorkingDirectoryDoor,
		files,
		workingDirectoryDoorSubject,
	)
	rule_testing.ExpectFindings(test, result, "changeWorkingDirectory")
	want := "// Dependencies - Nexus\n" +
		"import { changeProcessWorkingDirectory } from '@nexus/source/system/Process';\n\n" +
		"export function move(directory: string): void {\n    changeProcessWorkingDirectory(directory);\n" +
		"    changeProcessWorkingDirectory(directory);\n}\n"
	rule_testing.ExpectFixedSource(test, result, want)
	expectDoorTypeChecks(test, files, workingDirectoryDoorSubject, want)
}

// workingDirectoryDoorUnfixedCase is one reach the rule reports with no fix, in a file at subject, under the note
// that says why.
type workingDirectoryDoorUnfixedCase struct {
	name     string
	subject  string
	source   string
	wantId   string
	wantNote string
}

// workingDirectoryDoorUnfixedCases are the reaches where the fix would be wrong.
func workingDirectoryDoorUnfixedCases() []workingDirectoryDoorUnfixedCase {
	return []workingDirectoryDoorUnfixedCase{
		{name: "a name the door uses, declared here", subject: workingDirectoryDoorSubject,
			source: "function processWorkingDirectory(): string {\n    return '/';\n}\n" +
				"export function root(): string {\n    return processWorkingDirectory() + process.cwd();\n}\n",
			wantId: "workingDirectory", wantNote: "no fix: processWorkingDirectory names something else here"},
		{name: "the process's own module", subject: workingDirectoryDoorProcessFile,
			source: workingDirectoryDoorProcessFixture +
				"export function enter(directory: string): void {\n    process.chdir(directory);\n}\n",
			wantId: "changeWorkingDirectory", wantNote: "no fix: the door's own module"},
		{name: "a comment inside the read", subject: workingDirectoryDoorSubject,
			source: "export function root(): string {\n    return process./* the machine's */cwd();\n}\n",
			wantId: "workingDirectory", wantNote: "no fix: a comment inside the read"},
		{name: "a comment inside the callee of a change", subject: workingDirectoryDoorSubject,
			source: "export function move(directory: string): void {\n" +
				"    process./* the machine's */chdir(directory);\n}\n",
			wantId: "changeWorkingDirectory", wantNote: "no fix: a comment inside the read"},
	}
}

// TestCorrectnessRequireWorkingDirectoryDoorReportsWithNoFix: each reach whose fix would be wrong is reported with no
// fix, under the note that says why.
func TestCorrectnessRequireWorkingDirectoryDoorReportsWithNoFix(test *testing.T) {
	test.Parallel()
	for _, unfixedCase := range workingDirectoryDoorUnfixedCases() {
		test.Run(unfixedCase.name, func(test *testing.T) {
			test.Parallel()
			files := workingDirectoryDoorFiles(unfixedCase.subject, unfixedCase.source)
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireWorkingDirectoryDoor,
				files,
				unfixedCase.subject,
			)
			rule_testing.ExpectFindings(test, result, unfixedCase.wantId)
			if len(result.Diagnostics[0].Fixes) != 0 {
				test.Fatalf("the finding carries a fix: %+v", result.Diagnostics[0].Fixes)
			}
			if result.Notes[unfixedCase.wantNote] != 1 {
				test.Fatalf("want the note %q on the finding, got notes %v", unfixedCase.wantNote, result.Notes)
			}
		})
	}
}

// workingDirectoryDoorSilentCase is one file the rule leaves alone.
type workingDirectoryDoorSilentCase struct {
	name    string
	subject string
	source  string
}

// workingDirectoryDoorSilentCases are the calls that reach no machine's working directory, a receiver that is no
// global, a child program's source held in a string, and nexus's files that reach it on purpose.
func workingDirectoryDoorSilentCases() []workingDirectoryDoorSilentCase {
	root := "export function root(): string {\n    return process.cwd();\n}\n"
	return []workingDirectoryDoorSilentCase{
		{"a local process shadowing the global", workingDirectoryDoorSubject,
			"const process = { cwd: (): string => '/' };\nexport function root(): string {\n" +
				"    return process.cwd();\n}\n"},
		{"a parameter named process", workingDirectoryDoorSubject,
			"export function move(process: { chdir(directory: string): void }, directory: string): void {\n" +
				"    process.chdir(directory);\n}\n"},
		{"an import named process", workingDirectoryDoorSubject,
			"// Dependencies - Utilities\nimport { process } from '../world/World';\n\n" +
				"export function root(): string {\n    return process.cwd();\n}\n"},
		{"a method named cwd on another object", workingDirectoryDoorSubject,
			"class Shell {\n    cwd(): string {\n        return '/';\n    }\n}\n" +
				"export function root(shell: Shell): string {\n    return shell.cwd();\n}\n"},
		{"process.cwd read, not called", workingDirectoryDoorSubject, "export const read = process.cwd;\n"},
		{"a child program's source held in a string", workingDirectoryDoorSubject,
			"export const childSource = 'process.stdout.write(process.cwd()); process.chdir(\"/\");';\n"},
		{"a native file in nexus", "libraries/nexus/source/system/process/NativeProcess.ts",
			"export function changeWorkingDirectory(directory: string): string {\n    process.chdir(directory);\n" +
				"    return process.cwd();\n}\n"},
		{"a file in nexus's environment folder", "libraries/nexus/source/environment/BuildEnvironment.ts", root},
	}
}

// TestCorrectnessRequireWorkingDirectoryDoorStaysSilent: none of these reaches the machine's working directory
// through its global, or each is one of nexus's files that reaches it on purpose.
func TestCorrectnessRequireWorkingDirectoryDoorStaysSilent(test *testing.T) {
	test.Parallel()
	for _, silentCase := range workingDirectoryDoorSilentCases() {
		test.Run(silentCase.name, func(test *testing.T) {
			test.Parallel()
			files := workingDirectoryDoorFiles(silentCase.subject, silentCase.source)
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireWorkingDirectoryDoor,
				files,
				silentCase.subject,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestCorrectnessRequireWorkingDirectoryDoorJudgesOnlyAProgramWithTheDoor: a program whose nexus has no Process, or a
// Process that exports neither name or only one, has no door to send a reach through, so none of its files is
// judged.
func TestCorrectnessRequireWorkingDirectoryDoorJudgesOnlyAProgramWithTheDoor(test *testing.T) {
	test.Parallel()
	source := "export function moved(directory: string): string {\n    process.chdir(directory);\n" +
		"    return process.cwd();\n}\n"
	cases := []struct {
		name    string
		process string
	}{
		{"no Process mapped", ""},
		{"a Process that exports neither name", "export const processVersion = 1;\n"},
		{"a Process that exports only processWorkingDirectory",
			"export function processWorkingDirectory(): string {\n    return '/';\n}\n"},
		{"a Process that exports only changeProcessWorkingDirectory",
			"export function changeProcessWorkingDirectory(directory: string): void {\n    void directory;\n}\n"},
	}
	for _, programCase := range cases {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := workingDirectoryDoorFiles(workingDirectoryDoorSubject, source)
			if programCase.process == "" {
				delete(files, workingDirectoryDoorProcessFile)
			} else {
				files[workingDirectoryDoorProcessFile] = programCase.process
			}
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireWorkingDirectoryDoor,
				files,
				workingDirectoryDoorSubject,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}
