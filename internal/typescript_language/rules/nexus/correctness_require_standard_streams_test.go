package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// standardStreamsDoorSubject is the file each case judges, a module of the product.
const standardStreamsDoorSubject = "source/orders/Orders.ts"

// standardStreamsDoorOutputFile and standardStreamsDoorErrorFile are where the fixture's `paths` map
// `@nexus/source/system/standard-streams/StandardOutput` and `.../StandardError`.
const (
	standardStreamsDoorOutputFile = "libraries/nexus/source/system/standard-streams/StandardOutput.ts"
	standardStreamsDoorErrorFile  = "libraries/nexus/source/system/standard-streams/StandardError.ts"
)

// standardStreamsDoorTsconfig is a project that reaches nexus by its alias, as every Structure project does, with the
// DOM's globals, which declare `console` as a browser has it.
const standardStreamsDoorTsconfig = `{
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

// standardStreamsDoorOutputFixture stands in for nexus's StandardOutput: the standard output in effect, and the door
// that writes to it, a name a file can import from the module first.
const standardStreamsDoorOutputFixture = `
export interface StandardOutputInterface {
    readonly write: (content: string) => void;
    readonly writeLine: (text?: string) => void;
    readonly writeValues: (...values: unknown[]) => void;
}
declare const standardOutputInEffect: StandardOutputInterface;
export function currentStandardOutput(): StandardOutputInterface {
    return standardOutputInEffect;
}
export const StandardOutput: StandardOutputInterface = {
    write: (content) => currentStandardOutput().write(content),
    writeLine: (text) => currentStandardOutput().writeLine(text),
    writeValues: (...values) => currentStandardOutput().writeValues(...values),
};
`

// standardStreamsDoorErrorFixture stands in for nexus's StandardError, as the output's fixture stands in for its own.
const standardStreamsDoorErrorFixture = `
export interface StandardErrorInterface {
    readonly write: (content: string) => void;
    readonly writeLine: (text?: string) => void;
    readonly writeValues: (...values: unknown[]) => void;
}
declare const standardErrorInEffect: StandardErrorInterface;
export function currentStandardError(): StandardErrorInterface {
    return standardErrorInEffect;
}
export const StandardError: StandardErrorInterface = {
    write: (content) => currentStandardError().write(content),
    writeLine: (text) => currentStandardError().writeLine(text),
    writeValues: (...values) => currentStandardError().writeValues(...values),
};
`

// standardStreamsDoorWorld is what the product's code calls, in a module of its own: a helper, and a value named as
// the global is.
const standardStreamsDoorWorld = `
export function helper(value: string): string {
    return value;
}
export const console = { log: (text: string): string => text };
`

// standardStreamsDoorOtherNexus are two more of nexus's modules, one whose specifier sorts before the streams' and one
// after, so a case can place the import between them.
var standardStreamsDoorOtherNexus = map[string]string{
	"libraries/nexus/source/coordination/Delay.ts": "export function delay(milliseconds: number): number {\n" +
		"    return milliseconds;\n}\n",
	"libraries/nexus/source/values/Values.ts": "export const zero = 0;\n",
}

// standardStreamsDoorFiles is the fixture's program with source as the subject at subject.
func standardStreamsDoorFiles(subject string, source string) map[string]string {
	files := map[string]string{
		"tsconfig.json":               standardStreamsDoorTsconfig,
		standardStreamsDoorOutputFile: standardStreamsDoorOutputFixture,
		standardStreamsDoorErrorFile:  standardStreamsDoorErrorFixture,
		"source/world/World.ts":       standardStreamsDoorWorld,
	}
	for name, contents := range standardStreamsDoorOtherNexus {
		files[name] = contents
	}
	files[subject] = source
	return files
}

// standardStreamsDoorOutputImport is the import a file that imported nothing gets for `StandardOutput`, in its
// organized group.
const standardStreamsDoorOutputImport = "// Dependencies - Nexus\n" +
	"import { StandardOutput } from '@nexus/source/system/standard-streams/StandardOutput';\n\n"

// standardStreamsDoorErrorImport is the import a file that imported nothing gets for `StandardError`, in its
// organized group.
const standardStreamsDoorErrorImport = "// Dependencies - Nexus\n" +
	"import { StandardError } from '@nexus/source/system/standard-streams/StandardError';\n\n"

// standardStreamsDoorFixedCase is one write the rule reports and fixes, in a file at subject: body is the function's
// body with the call, and fixedBody the same with the door's callee, under the import the case wants.
type standardStreamsDoorFixedCase struct {
	name       string
	subject    string
	parameters string
	body       string
	wantId     string
	fixedBody  string
}

// standardStreamsDoorFixedCases are each method the rule maps, each argument that makes the call a line or values,
// each spelling of the receiver, and each kind of file it judges: a module of the product, a test, and nexus's own
// source outside its adapters.
func standardStreamsDoorFixedCases() []standardStreamsDoorFixedCase {
	subject := standardStreamsDoorSubject
	return []standardStreamsDoorFixedCase{
		{"log given nothing", subject, "", "console.log();", "standardOutput", "StandardOutput.writeLine();"},
		{"log given a string literal", subject, "", "console.log('ready');", "standardOutput",
			"StandardOutput.writeLine('ready');"},
		{"log given a template literal", subject, "count: number", "console.log(`Wrote ${count} files`);",
			"standardOutput", "StandardOutput.writeLine(`Wrote ${count} files`);"},
		{"log given a string-typed variable", subject, "name: string", "console.log(name);", "standardOutput",
			"StandardOutput.writeLine(name);"},
		{"log given a union of string literals", subject, "mode: 'Fast' | 'Slow'", "console.log(mode);",
			"standardOutput", "StandardOutput.writeLine(mode);"},
		{"log given a number", subject, "", "console.log(42);", "standardOutput", "StandardOutput.writeValues(42);"},
		{"log given any", subject, "value: any", "console.log(value);", "standardOutput",
			"StandardOutput.writeValues(value);"},
		{"log given unknown", subject, "value: unknown", "console.log(value);", "standardOutput",
			"StandardOutput.writeValues(value);"},
		{"log given two arguments", subject, "total: string", "console.log('Total:', total);", "standardOutput",
			"StandardOutput.writeValues('Total:', total);"},
		{"log given a string or a number", subject, "value: string | number", "console.log(value);",
			"standardOutput", "StandardOutput.writeValues(value);"},
		{"log given a string that may be missing", subject, "value: string | undefined", "console.log(value);",
			"standardOutput", "StandardOutput.writeValues(value);"},
		{"log given a spread of strings", subject, "parts: string[]", "console.log(...parts);", "standardOutput",
			"StandardOutput.writeValues(...parts);"},
		{"log with a comment among its arguments", subject, "", "console.log(/* the greeting */ 'ready');",
			"standardOutput", "StandardOutput.writeLine(/* the greeting */ 'ready');"},
		{"info", subject, "", "console.info('ready');", "standardOutput", "StandardOutput.writeLine('ready');"},
		{"debug", subject, "value: number", "console.debug(value);", "standardOutput",
			"StandardOutput.writeValues(value);"},
		{"globalThis.console.log", subject, "", "globalThis.console.log('ready');", "standardOutput",
			"StandardOutput.writeLine('ready');"},
		{"error given a string", subject, "", "console.error('refused');", "standardError",
			"StandardError.writeLine('refused');"},
		{"error given a caught value", subject, "caught: unknown", "console.error(caught);", "standardError",
			"StandardError.writeValues(caught);"},
		{"warn", subject, "", "console.warn('slow');", "standardError", "StandardError.writeLine('slow');"},
		{"warn given two arguments", subject, "count: number", "console.warn('slow:', count);", "standardError",
			"StandardError.writeValues('slow:', count);"},
		{"a test", "source/orders/Orders.test.ts", "", "console.log('ready');", "standardOutput",
			"StandardOutput.writeLine('ready');"},
		{"nexus's own source", "libraries/nexus/source/files/Paths.ts", "", "console.error('refused');",
			"standardError", "StandardError.writeLine('refused');"},
		{"a file outside nexus named as nexus's adapters are", "source/orders/OrdersConsoleAdapter.ts", "",
			"console.log('ready');", "standardOutput", "StandardOutput.writeLine('ready');"},
		{"a file in nexus named as its native files were",
			"libraries/nexus/source/system/standard-streams/NativeConsoleStandardStreams.ts", "",
			"console.log('ready');", "standardOutput", "StandardOutput.writeLine('ready');"},
		{"a file in nexus named Adapter alone", "libraries/nexus/source/system/standard-streams/Adapter.ts", "",
			"console.log('ready');", "standardOutput", "StandardOutput.writeLine('ready');"},
	}
}

// standardStreamsDoorFunction is a function that runs body, given parameters.
func standardStreamsDoorFunction(parameters string, body string) string {
	return "export function announce(" + parameters + "): void {\n    " + body + "\n}\n"
}

// TestCorrectnessRequireStandardStreamsFixesEachWrite is the positive baseline: every write to the machine's
// console the rule maps is reported, its callee rewritten to the door's line or values with the import written above
// it and every argument as written, and the fixed program type-checks.
func TestCorrectnessRequireStandardStreamsFixesEachWrite(test *testing.T) {
	test.Parallel()
	for _, fixedCase := range standardStreamsDoorFixedCases() {
		test.Run(fixedCase.name, func(test *testing.T) {
			test.Parallel()
			source := standardStreamsDoorFunction(fixedCase.parameters, fixedCase.body)
			importText := standardStreamsDoorOutputImport
			if fixedCase.wantId == "standardError" {
				importText = standardStreamsDoorErrorImport
			}
			fixed := importText + standardStreamsDoorFunction(fixedCase.parameters, fixedCase.fixedBody)
			files := standardStreamsDoorFiles(fixedCase.subject, source)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, fixedCase.subject)
			rule_testing.ExpectFindings(test, result, fixedCase.wantId)
			rule_testing.ExpectFixedSource(test, result, fixed)
			expectDoorTypeChecks(test, files, fixedCase.subject, fixed)
		})
	}
}

// TestCorrectnessRequireStandardStreamsNamesTheDoorsMethod: the message names the console's method it read and
// the door's method the fix calls, with the door's module.
func TestCorrectnessRequireStandardStreamsNamesTheDoorsMethod(test *testing.T) {
	test.Parallel()
	source := standardStreamsDoorFunction("count: number", "console.warn('slow:', count);\n    console.info('ready');")
	files := standardStreamsDoorFiles(standardStreamsDoorSubject, source)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, standardStreamsDoorSubject)
	rule_testing.ExpectFindings(test, result, "standardError", "standardOutput")
	wants := [][]string{
		{"`console.warn`", "`StandardError.writeValues`", standardStreamsDoorErrorModule},
		{"`console.info`", "`StandardOutput.writeLine`", standardStreamsDoorOutputModule},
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

// TestCorrectnessRequireStandardStreamsWritesEachImportOnce: each finding carries its door's import with its
// callee, the fix pass applies the first, and the rest, asked again over a file that imports the name, land with no
// import of their own, so each door's import is written once, the two in the order of their specifiers.
func TestCorrectnessRequireStandardStreamsWritesEachImportOnce(test *testing.T) {
	test.Parallel()
	source := standardStreamsDoorFunction(
		"count: number",
		"console.log('start');\n    console.error('refused', count);\n    console.log(count);",
	)
	files := standardStreamsDoorFiles(standardStreamsDoorSubject, source)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, standardStreamsDoorSubject)
	rule_testing.ExpectFindings(test, result, "standardOutput", "standardError", "standardOutput")
	for index, diagnostic := range result.Diagnostics {
		if len(diagnostic.Fixes) != 1 {
			test.Fatalf("finding %d carries %d fixes, want its callee and import as one", index, len(diagnostic.Fixes))
		}
	}
	want := "// Dependencies - Nexus\n" +
		"import { StandardError } from '@nexus/source/system/standard-streams/StandardError';\n" +
		"import { StandardOutput } from '@nexus/source/system/standard-streams/StandardOutput';\n\n" +
		standardStreamsDoorFunction(
			"count: number",
			"StandardOutput.writeLine('start');\n    StandardError.writeValues('refused', count);\n"+
				"    StandardOutput.writeValues(count);",
		)
	fixed := doorFixedThroughTheFixPass(test, CorrectnessRequireStandardStreams, files, standardStreamsDoorSubject)
	if fixed != want {
		test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, want)
	}
	expectDoorTypeChecks(test, files, standardStreamsDoorSubject, fixed)
}

// standardStreamsDoorImportCase is one file whose fix writes its import in a particular place.
type standardStreamsDoorImportCase struct {
	name   string
	source string
	fixed  string
}

// standardStreamsDoorImportCases are the places the import goes: joined into the module's import in the order the
// names sort, among nexus's other imports by specifier, and as a new group before a later group's header.
func standardStreamsDoorImportCases() []standardStreamsDoorImportCase {
	outputModule := "'@nexus/source/system/standard-streams/StandardOutput';\n"
	return []standardStreamsDoorImportCase{
		{"joined into an existing import",
			"// Dependencies - Nexus\nimport { currentStandardOutput } from " + outputModule + "\n" +
				"export const output = currentStandardOutput;\n" +
				standardStreamsDoorFunction("", "console.log('ready');"),
			"// Dependencies - Nexus\nimport { currentStandardOutput, StandardOutput } from " + outputModule + "\n" +
				"export const output = currentStandardOutput;\n" +
				standardStreamsDoorFunction("", "StandardOutput.writeLine('ready');")},
		{"among nexus's imports by specifier",
			"// Dependencies - Nexus\nimport { delay } from '@nexus/source/coordination/Delay';\n" +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				standardStreamsDoorFunction("", "console.log(delay(zero));"),
			"// Dependencies - Nexus\nimport { delay } from '@nexus/source/coordination/Delay';\n" +
				"import { StandardOutput } from " + outputModule +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				standardStreamsDoorFunction("", "StandardOutput.writeValues(delay(zero));")},
		{"a new group before a later group",
			"// Dependencies - Utilities\nimport { helper } from '../world/World';\n\n" +
				standardStreamsDoorFunction("", "console.log(helper('ready'));"),
			standardStreamsDoorOutputImport +
				"// Dependencies - Utilities\nimport { helper } from '../world/World';\n\n" +
				standardStreamsDoorFunction("", "StandardOutput.writeLine(helper('ready'));")},
	}
}

// TestCorrectnessRequireStandardStreamsWritesTheImportWhereTheHouseOrdersIt: each fix's import lands where the
// house's import rules want it, and the fixed program type-checks.
func TestCorrectnessRequireStandardStreamsWritesTheImportWhereTheHouseOrdersIt(test *testing.T) {
	test.Parallel()
	for _, importCase := range standardStreamsDoorImportCases() {
		test.Run(importCase.name, func(test *testing.T) {
			test.Parallel()
			files := standardStreamsDoorFiles(standardStreamsDoorSubject, importCase.source)
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireStandardStreams,
				files,
				standardStreamsDoorSubject,
			)
			rule_testing.ExpectFindings(test, result, "standardOutput")
			rule_testing.ExpectFixedSource(test, result, importCase.fixed)
			expectDoorTypeChecks(test, files, standardStreamsDoorSubject, importCase.fixed)
		})
	}
}

// TestCorrectnessRequireStandardStreamsNeedsNoImportWhereTheNameIsInScope: a file that imports the door already
// gets the callee alone.
func TestCorrectnessRequireStandardStreamsNeedsNoImportWhereTheNameIsInScope(test *testing.T) {
	test.Parallel()
	header := "// Dependencies - Nexus\n" +
		"import { StandardError } from '@nexus/source/system/standard-streams/StandardError';\n\n"
	source := header + standardStreamsDoorFunction("", "StandardError.writeLine('one');\n    console.warn('two');")
	files := standardStreamsDoorFiles(standardStreamsDoorSubject, source)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, standardStreamsDoorSubject)
	rule_testing.ExpectFindings(test, result, "standardError")
	want := header + standardStreamsDoorFunction(
		"",
		"StandardError.writeLine('one');\n    StandardError.writeLine('two');",
	)
	rule_testing.ExpectFixedSource(test, result, want)
	expectDoorTypeChecks(test, files, standardStreamsDoorSubject, want)
}

// standardStreamsDoorUnfixedCase is one write the rule reports with no fix, in a file at subject, under the note that
// says why.
type standardStreamsDoorUnfixedCase struct {
	name     string
	subject  string
	source   string
	wantId   string
	wantNote string
}

// standardStreamsDoorUnfixedCases are the writes where the fix would be wrong.
func standardStreamsDoorUnfixedCases() []standardStreamsDoorUnfixedCase {
	return []standardStreamsDoorUnfixedCase{
		{name: "a name the door uses, declared here", subject: standardStreamsDoorSubject,
			source: "const StandardOutput = { writeLine: (text: string): string => text };\n" +
				standardStreamsDoorFunction("", "StandardOutput.writeLine('one');\n    console.log('two');"),
			wantId: "standardOutput", wantNote: "no fix: StandardOutput names something else here"},
		{name: "the door's own module", subject: standardStreamsDoorErrorFile,
			source: standardStreamsDoorErrorFixture + standardStreamsDoorFunction("", "console.error('refused');"),
			wantId: "standardError", wantNote: "no fix: the door's own module"},
		{name: "a comment inside the callee", subject: standardStreamsDoorSubject,
			source: standardStreamsDoorFunction("", "console./* the machine's */log('ready');"),
			wantId: "standardOutput", wantNote: "no fix: a comment inside the read"},
	}
}

// TestCorrectnessRequireStandardStreamsReportsWithNoFix: each write whose fix would be wrong is reported with no
// fix, under the note that says why.
func TestCorrectnessRequireStandardStreamsReportsWithNoFix(test *testing.T) {
	test.Parallel()
	for _, unfixedCase := range standardStreamsDoorUnfixedCases() {
		test.Run(unfixedCase.name, func(test *testing.T) {
			test.Parallel()
			files := standardStreamsDoorFiles(unfixedCase.subject, unfixedCase.source)
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireStandardStreams,
				files,
				unfixedCase.subject,
			)
			rule_testing.ExpectFindings(test, result, unfixedCase.wantId)
			if len(result.Diagnostics[0].Fixes) != 0 {
				test.Fatalf("the finding carries a fix: %+v", result.Diagnostics[0].Fixes)
			}
			if result.Notes[unfixedCase.wantNote] != 1 {
				test.Fatalf("want the note %q, got notes %v", unfixedCase.wantNote, result.Notes)
			}
		})
	}
}

// standardStreamsDoorSilentCase is one file the rule leaves alone.
type standardStreamsDoorSilentCase struct {
	name    string
	subject string
	source  string
}

// standardStreamsDoorSilentCases are the console's methods neither door has a counterpart for, a receiver that is no
// global, a method passed along uncalled, and nexus's files that reach the console on purpose.
func standardStreamsDoorSilentCases() []standardStreamsDoorSilentCase {
	subject := standardStreamsDoorSubject
	log := standardStreamsDoorFunction("", "console.log('ready');")
	return []standardStreamsDoorSilentCase{
		{"console.table", subject, standardStreamsDoorFunction("rows: string[]", "console.table(rows);")},
		{"console.dir", subject, standardStreamsDoorFunction("value: object", "console.dir(value);")},
		{"console.time and timeEnd", subject,
			standardStreamsDoorFunction("", "console.time('load');\n    console.timeEnd('load');")},
		{"console.group and groupEnd", subject,
			standardStreamsDoorFunction("", "console.group('load');\n    console.groupEnd();")},
		{"console.trace, assert and count", subject, standardStreamsDoorFunction(
			"ready: boolean",
			"console.trace('here');\n    console.assert(ready, 'not ready');\n    console.count('load');",
		)},
		{"a local console shadowing the global", subject,
			"const console = { log: (text: string): string => text };\n" + log},
		{"a parameter named console", subject,
			standardStreamsDoorFunction("console: { log(text: string): void }", "console.log('ready');")},
		{"an import named console", subject,
			"// Dependencies - Utilities\nimport { console } from '../world/World';\n\n" + log},
		{"a method named log on another object", subject,
			"class Journal {\n    log(text: string): string {\n        return text;\n    }\n}\n" +
				"export function write(journal: Journal): string {\n    return journal.log('ready');\n}\n"},
		{"console.error passed along, not called", subject,
			"export function watch(work: Promise<void>): Promise<void> {\n    return work.catch(console.error);\n}\n"},
		{"an adapter in nexus",
			"libraries/nexus/source/system/standard-streams/StandardOutputConsoleAdapter.ts", log},
		{"a file in nexus's environment folder", "libraries/nexus/source/environment/BuildEnvironment.ts", log},
	}
}

// TestCorrectnessRequireStandardStreamsStaysSilent: none of these writes through the global console with a method
// a door has, or each is one of nexus's files that reaches the console on purpose.
func TestCorrectnessRequireStandardStreamsStaysSilent(test *testing.T) {
	test.Parallel()
	for _, silentCase := range standardStreamsDoorSilentCases() {
		test.Run(silentCase.name, func(test *testing.T) {
			test.Parallel()
			files := standardStreamsDoorFiles(silentCase.subject, silentCase.source)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, silentCase.subject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// standardStreamsDoorNoWriteValues is a StandardOutput whose door writes lines and nothing else.
const standardStreamsDoorNoWriteValues = `
export const StandardOutput = { writeLine: (text?: string): string | undefined => text };
`

// standardStreamsDoorNoWriteLine is a StandardError whose door writes values and nothing else.
const standardStreamsDoorNoWriteLine = `
export const StandardError = { writeValues: (...values: unknown[]): number => values.length };
`

// TestCorrectnessRequireStandardStreamsJudgesOnlyAProgramWithTheDoors: a program whose nexus lacks either door,
// or has one that lacks a method a fix calls, has nowhere to send a write, so none of its files is judged.
func TestCorrectnessRequireStandardStreamsJudgesOnlyAProgramWithTheDoors(test *testing.T) {
	test.Parallel()
	source := standardStreamsDoorFunction("", "console.log('ready');\n    console.error('refused');")
	cases := []struct {
		name          string
		outputFixture string
		errorFixture  string
	}{
		{"neither door mapped", "", ""},
		{"no StandardError mapped", standardStreamsDoorOutputFixture, ""},
		{"no StandardOutput mapped", "", standardStreamsDoorErrorFixture},
		{"a StandardOutput module that exports no door", "export const standardOutputVersion = 1;\n",
			standardStreamsDoorErrorFixture},
		{"a StandardError module that exports no door", standardStreamsDoorOutputFixture,
			"export const standardErrorVersion = 1;\n"},
		{"a StandardOutput with no writeValues", standardStreamsDoorNoWriteValues, standardStreamsDoorErrorFixture},
		{"a StandardError with no writeLine", standardStreamsDoorOutputFixture, standardStreamsDoorNoWriteLine},
	}
	for _, programCase := range cases {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := standardStreamsDoorFiles(standardStreamsDoorSubject, source)
			for file, contents := range map[string]string{
				standardStreamsDoorOutputFile: programCase.outputFixture,
				standardStreamsDoorErrorFile:  programCase.errorFixture,
			} {
				if contents == "" {
					delete(files, file)
				} else {
					files[file] = contents
				}
			}
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireStandardStreams,
				files,
				standardStreamsDoorSubject,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// standardStreamsDoorNodeGlobals declares Node's `console` as `@types/node` does, a global declared from a module.
const standardStreamsDoorNodeGlobals = `
export {};
declare global {
    var console: {
        log(...data: any[]): void;
        error(...data: any[]): void;
        table(data: unknown): void;
    };
}
`

// TestCorrectnessRequireStandardStreamsReadsNodesGlobals: Node's `console`, which `@types/node` declares from a
// module inside `declare global`, is the global too.
func TestCorrectnessRequireStandardStreamsReadsNodesGlobals(test *testing.T) {
	test.Parallel()
	source := standardStreamsDoorFunction("rows: string[]", "console.table(rows);\n    console.log('ready');")
	files := standardStreamsDoorFiles(standardStreamsDoorSubject, source)
	files["types/node-globals.d.ts"] = standardStreamsDoorNodeGlobals
	// Node's project has no DOM, so `console` is declared only where `@types/node` declares it.
	files["tsconfig.json"] = strings.Replace(standardStreamsDoorTsconfig, `["ES2022", "DOM"]`, `["ES2022"]`, 1)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, standardStreamsDoorSubject)
	rule_testing.ExpectFindings(test, result, "standardOutput")
	want := standardStreamsDoorOutputImport +
		standardStreamsDoorFunction("rows: string[]", "console.table(rows);\n    StandardOutput.writeLine('ready');")
	rule_testing.ExpectFixedSource(test, result, want)
	expectDoorTypeChecks(test, files, standardStreamsDoorSubject, want)
}
