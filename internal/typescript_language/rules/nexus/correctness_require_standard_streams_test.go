package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// standardStreamsDoorSubject is the file each case judges, a module of the product.
const standardStreamsDoorSubject = "source/orders/Orders.ts"

// standardStreamsDoorLogFile is where the fixture's `paths` map `@nexus/source/log/Log`.
const standardStreamsDoorLogFile = "libraries/nexus/source/log/Log.ts"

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

// standardStreamsDoorLogFixture stands in for nexus's Log: the log in effect, and the door that writes to it at each
// level, each taking any values as the console does, a name a file can import from the module first.
const standardStreamsDoorLogFixture = `
export interface LogInterface {
    readonly error: (...values: unknown[]) => void;
    readonly warning: (...values: unknown[]) => void;
    readonly information: (...values: unknown[]) => void;
    readonly debug: (...values: unknown[]) => void;
}
declare const logInEffect: LogInterface;
export function currentLog(): LogInterface {
    return logInEffect;
}
export const Log: LogInterface = {
    error: (...values) => currentLog().error(...values),
    warning: (...values) => currentLog().warning(...values),
    information: (...values) => currentLog().information(...values),
    debug: (...values) => currentLog().debug(...values),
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

// standardStreamsDoorOtherNexus are two more of nexus's modules, one whose specifier sorts before the log's and one
// after, so a case can place the import between them.
var standardStreamsDoorOtherNexus = map[string]string{
	"libraries/nexus/source/coordination/Delay.ts": "export function delay(milliseconds: number): number {\n" +
		"    return milliseconds;\n}\n",
	"libraries/nexus/source/values/Values.ts": "export const zero = 0;\n",
}

// standardStreamsDoorFiles is the fixture's program with source as the subject at subject.
func standardStreamsDoorFiles(subject string, source string) map[string]string {
	files := map[string]string{
		"tsconfig.json":            standardStreamsDoorTsconfig,
		standardStreamsDoorLogFile: standardStreamsDoorLogFixture,
		"source/world/World.ts":    standardStreamsDoorWorld,
	}
	for name, contents := range standardStreamsDoorOtherNexus {
		files[name] = contents
	}
	files[subject] = source
	return files
}

// standardStreamsDoorLogImport is the import a file that imported nothing gets for `Log`, in its organized group.
const standardStreamsDoorLogImport = "// Dependencies - Nexus\nimport { Log } from '@nexus/source/log/Log';\n\n"

// standardStreamsDoorFixedCase is one write the rule reports and fixes, in a file at subject: body is the function's
// body with the call, and fixedBody the same with the log's callee, under the log's import.
type standardStreamsDoorFixedCase struct {
	name       string
	subject    string
	parameters string
	body       string
	fixedBody  string
}

// standardStreamsDoorFixedCases are each method the rule maps, arguments of every shape, each kept byte for byte,
// each spelling of the receiver, and each kind of file it judges: a module of the product, a test, and nexus's own
// source outside its adapters.
func standardStreamsDoorFixedCases() []standardStreamsDoorFixedCase {
	subject := standardStreamsDoorSubject
	return []standardStreamsDoorFixedCase{
		{"log given nothing", subject, "", "console.log();", "Log.information();"},
		{"log given a string literal", subject, "", "console.log('ready');", "Log.information('ready');"},
		{"log given a template literal", subject, "count: number", "console.log(`Wrote ${count} files`);",
			"Log.information(`Wrote ${count} files`);"},
		{"log given a number", subject, "", "console.log(42);", "Log.information(42);"},
		{"log given unknown", subject, "value: unknown", "console.log(value);", "Log.information(value);"},
		{"log given two arguments", subject, "total: string", "console.log('Total:', total);",
			"Log.information('Total:', total);"},
		{"log given a format string and values", subject, "count: number", "console.log('%d files', count);",
			"Log.information('%d files', count);"},
		{"log given a spread", subject, "parts: string[]", "console.log(...parts);", "Log.information(...parts);"},
		{"log with a comment among its arguments", subject, "", "console.log(/* the greeting */ 'ready');",
			"Log.information(/* the greeting */ 'ready');"},
		{"info", subject, "", "console.info('ready');", "Log.information('ready');"},
		{"debug", subject, "value: number", "console.debug(value);", "Log.debug(value);"},
		{"debug given nothing", subject, "", "console.debug();", "Log.debug();"},
		{"warn", subject, "", "console.warn('slow');", "Log.warning('slow');"},
		{"warn given two arguments", subject, "count: number", "console.warn('slow:', count);",
			"Log.warning('slow:', count);"},
		{"error given a string", subject, "", "console.error('refused');", "Log.error('refused');"},
		{"error given a caught value", subject, "caught: unknown", "console.error(caught);", "Log.error(caught);"},
		{"globalThis.console.log", subject, "", "globalThis.console.log('ready');", "Log.information('ready');"},
		{"globalThis.console.error", subject, "", "globalThis.console.error('refused');", "Log.error('refused');"},
		{"a test", "source/orders/Orders.test.ts", "", "console.log('ready');", "Log.information('ready');"},
		{"nexus's own source", "libraries/nexus/source/files/Paths.ts", "", "console.error('refused');",
			"Log.error('refused');"},
		{"a file outside nexus named as nexus's adapters are", "source/orders/OrdersConsoleAdapter.ts", "",
			"console.log('ready');", "Log.information('ready');"},
		{"a file in nexus named as its native files were",
			"libraries/nexus/source/system/standard-streams/NativeConsoleStandardStreams.ts", "",
			"console.log('ready');", "Log.information('ready');"},
		{"a file in nexus named Adapter alone", "libraries/nexus/source/log/Adapter.ts", "", "console.log('ready');",
			"Log.information('ready');"},
	}
}

// standardStreamsDoorFunction is a function that runs body, given parameters.
func standardStreamsDoorFunction(parameters string, body string) string {
	return "export function announce(" + parameters + "): void {\n    " + body + "\n}\n"
}

// TestCorrectnessRequireStandardStreamsFixesEachWrite is the positive baseline: every write to the machine's console
// the rule maps is reported, its callee rewritten to the log's level with the import written above it and every
// argument as written, and the fixed program type-checks.
func TestCorrectnessRequireStandardStreamsFixesEachWrite(test *testing.T) {
	test.Parallel()
	for _, fixedCase := range standardStreamsDoorFixedCases() {
		test.Run(fixedCase.name, func(test *testing.T) {
			test.Parallel()
			source := standardStreamsDoorFunction(fixedCase.parameters, fixedCase.body)
			fixed := standardStreamsDoorLogImport +
				standardStreamsDoorFunction(fixedCase.parameters, fixedCase.fixedBody)
			files := standardStreamsDoorFiles(fixedCase.subject, source)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, fixedCase.subject)
			rule_testing.ExpectFindings(test, result, "log")
			rule_testing.ExpectFixedSource(test, result, fixed)
			expectDoorTypeChecks(test, files, fixedCase.subject, fixed)
		})
	}
}

// TestCorrectnessRequireStandardStreamsNamesTheLevel: the message names the console's method it read, the log's
// member the fix calls with the log's module, and the level.
func TestCorrectnessRequireStandardStreamsNamesTheLevel(test *testing.T) {
	test.Parallel()
	source := standardStreamsDoorFunction(
		"count: number",
		"console.warn('slow:', count);\n    console.log('done');",
	)
	files := standardStreamsDoorFiles(standardStreamsDoorSubject, source)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, standardStreamsDoorSubject)
	rule_testing.ExpectFindings(test, result, "log", "log")
	wants := [][]string{
		{"`console.warn`", "`Log.warning`", standardStreamsDoorLogModule, "the warning level"},
		{"`console.log`", "`Log.information`", standardStreamsDoorLogModule, "the information level"},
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

// TestCorrectnessRequireStandardStreamsWritesTheImportOnce: each finding carries the log's import with its callee,
// the fix pass applies the first, and the rest, asked again over a file that imports the name, land with no import of
// their own, so the import is written once.
func TestCorrectnessRequireStandardStreamsWritesTheImportOnce(test *testing.T) {
	test.Parallel()
	source := standardStreamsDoorFunction(
		"count: number",
		"console.log('start');\n    console.error('refused', count);\n    console.debug(count);\n"+
			"    console.warn('slow');",
	)
	files := standardStreamsDoorFiles(standardStreamsDoorSubject, source)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, standardStreamsDoorSubject)
	rule_testing.ExpectFindings(test, result, "log", "log", "log", "log")
	for index, diagnostic := range result.Diagnostics {
		if len(diagnostic.Fixes) != 1 {
			test.Fatalf("finding %d carries %d fixes, want its callee and import as one", index, len(diagnostic.Fixes))
		}
	}
	want := standardStreamsDoorLogImport + standardStreamsDoorFunction(
		"count: number",
		"Log.information('start');\n    Log.error('refused', count);\n    Log.debug(count);\n    Log.warning('slow');",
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
	logModule := "'@nexus/source/log/Log';\n"
	return []standardStreamsDoorImportCase{
		{"joined into an existing import",
			"// Dependencies - Nexus\nimport { currentLog } from " + logModule + "\n" +
				"export const log = currentLog;\n" +
				standardStreamsDoorFunction("", "console.log('ready');"),
			"// Dependencies - Nexus\nimport { currentLog, Log } from " + logModule + "\n" +
				"export const log = currentLog;\n" +
				standardStreamsDoorFunction("", "Log.information('ready');")},
		{"among nexus's imports by specifier",
			"// Dependencies - Nexus\nimport { delay } from '@nexus/source/coordination/Delay';\n" +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				standardStreamsDoorFunction("", "console.log(delay(zero));"),
			"// Dependencies - Nexus\nimport { delay } from '@nexus/source/coordination/Delay';\n" +
				"import { Log } from " + logModule +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				standardStreamsDoorFunction("", "Log.information(delay(zero));")},
		{"a new group before a later group",
			"// Dependencies - Utilities\nimport { helper } from '../world/World';\n\n" +
				standardStreamsDoorFunction("", "console.log(helper('ready'));"),
			standardStreamsDoorLogImport +
				"// Dependencies - Utilities\nimport { helper } from '../world/World';\n\n" +
				standardStreamsDoorFunction("", "Log.information(helper('ready'));")},
	}
}

// TestCorrectnessRequireStandardStreamsWritesTheImportWhereTheHouseOrdersIt: each fix's import lands where the house's
// import rules want it, and the fixed program type-checks.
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
			rule_testing.ExpectFindings(test, result, "log")
			rule_testing.ExpectFixedSource(test, result, importCase.fixed)
			expectDoorTypeChecks(test, files, standardStreamsDoorSubject, importCase.fixed)
		})
	}
}

// TestCorrectnessRequireStandardStreamsNeedsNoImportWhereTheNameIsInScope: a file that imports the log already gets
// the callee alone.
func TestCorrectnessRequireStandardStreamsNeedsNoImportWhereTheNameIsInScope(test *testing.T) {
	test.Parallel()
	header := standardStreamsDoorLogImport
	source := header + standardStreamsDoorFunction("", "Log.error('one');\n    console.warn('two');")
	files := standardStreamsDoorFiles(standardStreamsDoorSubject, source)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, standardStreamsDoorSubject)
	rule_testing.ExpectFindings(test, result, "log")
	want := header + standardStreamsDoorFunction("", "Log.error('one');\n    Log.warning('two');")
	rule_testing.ExpectFixedSource(test, result, want)
	expectDoorTypeChecks(test, files, standardStreamsDoorSubject, want)
}

// standardStreamsDoorUnfixedCase is one write the rule reports with no fix, in a file at subject, under the note that
// says why.
type standardStreamsDoorUnfixedCase struct {
	name     string
	subject  string
	source   string
	wantNote string
}

// standardStreamsDoorUnfixedCases are the writes where the fix would be wrong.
func standardStreamsDoorUnfixedCases() []standardStreamsDoorUnfixedCase {
	return []standardStreamsDoorUnfixedCase{
		{name: "a name the log uses, declared here", subject: standardStreamsDoorSubject,
			source: "const Log = { warning: (text: string): string => text };\n" +
				standardStreamsDoorFunction("", "Log.warning('one');\n    console.warn('two');"),
			wantNote: "no fix: Log names something else here"},
		{name: "the log's own module", subject: standardStreamsDoorLogFile,
			source:   standardStreamsDoorLogFixture + standardStreamsDoorFunction("", "console.error('refused');"),
			wantNote: "no fix: the door's own module"},
		{name: "a comment inside the callee", subject: standardStreamsDoorSubject,
			source:   standardStreamsDoorFunction("", "console./* the machine's */log('ready');"),
			wantNote: "no fix: a comment inside the read"},
	}
}

// TestCorrectnessRequireStandardStreamsReportsWithNoFix: each write whose fix would be wrong is reported with no fix,
// under the note that says why.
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
			rule_testing.ExpectFindings(test, result, "log")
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

// standardStreamsDoorSilentCases are the console's methods the log has no counterpart for, a receiver that is no
// global, a method passed along uncalled, and nexus's files that reach the console on purpose.
func standardStreamsDoorSilentCases() []standardStreamsDoorSilentCase {
	subject := standardStreamsDoorSubject
	log := standardStreamsDoorFunction("", "console.log('ready');\n    console.warn('slow');")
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
			"const console = { log: (text: string): string => text, warn: (text: string): string => text };\n" +
				log},
		{"a parameter named console", subject, standardStreamsDoorFunction(
			"console: { log(text: string): void; warn(text: string): void }",
			"console.log('ready');\n    console.warn('slow');",
		)},
		{"an import named console", subject,
			"// Dependencies - Utilities\nimport { console } from '../world/World';\n\n" +
				standardStreamsDoorFunction("", "console.log('ready');")},
		{"a method named log on another object", subject,
			"class Journal {\n    log(text: string): string {\n        return text;\n    }\n}\n" +
				"export function write(journal: Journal): string {\n    return journal.log('ready');\n}\n"},
		{"console.error passed along, not called", subject,
			"export function watch(work: Promise<void>): Promise<void> {\n    return work.catch(console.error);\n}\n"},
		{"an adapter in nexus", "libraries/nexus/source/log/LogNodeAdapter.ts", log},
		{"a file in nexus's environment folder", "libraries/nexus/source/environment/BuildEnvironment.ts", log},
	}
}

// TestCorrectnessRequireStandardStreamsStaysSilent: none of these writes through the global console with a method
// the log has, or each is one of nexus's files that reaches the console on purpose.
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

// standardStreamsDoorLogWithout is a Log with every level but missing.
func standardStreamsDoorLogWithout(missing string) string {
	members := []string{}
	for _, level := range standardStreamsDoorLogMembers {
		if level != missing {
			members = append(members, "    "+level+": (...values: unknown[]): number => values.length,\n")
		}
	}
	return "export const Log = {\n" + strings.Join(members, "") + "};\n"
}

// standardStreamsDoorStandardOutputFile and standardStreamsDoorStandardOutputFixture are nexus's StandardOutput, its
// door with both its methods, which a program may have with no Log.
const (
	standardStreamsDoorStandardOutputFile    = "libraries/nexus/source/system/standard-streams/StandardOutput.ts"
	standardStreamsDoorStandardOutputFixture = "export const StandardOutput = {\n" +
		"    writeLine: (text?: string): string | undefined => text,\n" +
		"    writeValues: (...values: unknown[]): number => values.length,\n};\n"
)

// standardStreamsDoorEveryWrite calls each of the console's methods the rule maps, in order.
var standardStreamsDoorEveryWrite = standardStreamsDoorFunction("", "console.log('ready');\n"+
	"    console.error('refused');\n    console.warn('slow');\n    console.info('note');\n    console.debug('trace');")

// standardStreamsDoorProgramCase is one program: the log's fixture, empty where its module maps to no file, any other
// file it holds, and whether it wants standardStreamsDoorEveryWrite reported.
type standardStreamsDoorProgramCase struct {
	name       string
	logFixture string
	extra      map[string]string
	judged     bool
}

// standardStreamsDoorProgramCases are a program with the log, with none, with a module that exports no door, with
// nexus's StandardOutput and no log, and with a log that lacks a level, once for each.
func standardStreamsDoorProgramCases() []standardStreamsDoorProgramCase {
	cases := []standardStreamsDoorProgramCase{
		{"the log", standardStreamsDoorLogFixture, nil, true},
		{"no Log mapped", "", nil, false},
		{"a Log module that exports no door", "export const logVersion = 1;\n", nil, false},
		{"a StandardOutput and no Log", "",
			map[string]string{standardStreamsDoorStandardOutputFile: standardStreamsDoorStandardOutputFixture}, false},
	}
	for _, missing := range standardStreamsDoorLogMembers {
		cases = append(cases, standardStreamsDoorProgramCase{
			"a Log with no " + missing, standardStreamsDoorLogWithout(missing), nil, false,
		})
	}
	return cases
}

// TestCorrectnessRequireStandardStreamsJudgesOnlyAProgramWithTheLog: a program whose nexus lacks the log, or has one
// that lacks a level a fix calls, has nowhere to send a write, so none of its files is judged, and nexus's
// StandardOutput is no stand-in for it.
func TestCorrectnessRequireStandardStreamsJudgesOnlyAProgramWithTheLog(test *testing.T) {
	test.Parallel()
	for _, programCase := range standardStreamsDoorProgramCases() {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := standardStreamsDoorFiles(standardStreamsDoorSubject, standardStreamsDoorEveryWrite)
			delete(files, standardStreamsDoorLogFile)
			if programCase.logFixture != "" {
				files[standardStreamsDoorLogFile] = programCase.logFixture
			}
			for name, contents := range programCase.extra {
				files[name] = contents
			}
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireStandardStreams,
				files,
				standardStreamsDoorSubject,
			)
			if !programCase.judged {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "log", "log", "log", "log", "log")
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

// TestCorrectnessRequireStandardStreamsReadsNodesGlobals: Node's `console`, which `@types/node` declares from a module
// inside `declare global`, is the global too.
func TestCorrectnessRequireStandardStreamsReadsNodesGlobals(test *testing.T) {
	test.Parallel()
	source := standardStreamsDoorFunction("rows: string[]", "console.table(rows);\n    console.log('ready');")
	files := standardStreamsDoorFiles(standardStreamsDoorSubject, source)
	files["types/node-globals.d.ts"] = standardStreamsDoorNodeGlobals
	// Node's project has no DOM, so `console` is declared only where `@types/node` declares it.
	files["tsconfig.json"] = strings.Replace(standardStreamsDoorTsconfig, `["ES2022", "DOM"]`, `["ES2022"]`, 1)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, standardStreamsDoorSubject)
	rule_testing.ExpectFindings(test, result, "log")
	want := standardStreamsDoorLogImport +
		standardStreamsDoorFunction("rows: string[]", "console.table(rows);\n    Log.information('ready');")
	rule_testing.ExpectFixedSource(test, result, want)
	expectDoorTypeChecks(test, files, standardStreamsDoorSubject, want)
}
