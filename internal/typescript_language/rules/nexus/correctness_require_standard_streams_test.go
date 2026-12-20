package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// standardStreamsSubject is the file each case judges, a module of the product.
const standardStreamsSubject = "source/orders/Orders.ts"

// standardStreamsLogFile is where the fixture's `paths` map `@nexus/source/log/Log`.
const standardStreamsLogFile = "libraries/nexus/source/log/Log.ts"

// standardStreamsTsconfig is a project that reaches nexus by its alias, as every Structure project does, with the
// DOM's globals, which declare `console` as a browser has it.
const standardStreamsTsconfig = `{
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

// standardStreamsLogFixture stands in for nexus's Log: the log in effect, and the `Log` object code calls, which writes
// to it at each level, each taking any values as the console does, a name a file can import from the module first.
const standardStreamsLogFixture = `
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

// standardStreamsWorld is what the product's code calls, in a module of its own: a helper, and a value named as
// the global is.
const standardStreamsWorld = `
export function helper(value: string): string {
    return value;
}
export const console = { log: (text: string): string => text };
`

// standardStreamsOtherNexus are two more of nexus's modules, one whose specifier sorts before the log's and one
// after, so a case can place the import between them.
var standardStreamsOtherNexus = map[string]string{
	"libraries/nexus/source/coordination/Delay.ts": "export function delay(milliseconds: number): number {\n" +
		"    return milliseconds;\n}\n",
	"libraries/nexus/source/values/Values.ts": "export const zero = 0;\n",
}

// standardStreamsFiles is the fixture's program with source as the subject at subject.
func standardStreamsFiles(subject string, source string) map[string]string {
	files := map[string]string{
		"tsconfig.json":         standardStreamsTsconfig,
		standardStreamsLogFile:  standardStreamsLogFixture,
		"source/world/World.ts": standardStreamsWorld,
	}
	for name, contents := range standardStreamsOtherNexus {
		files[name] = contents
	}
	files[subject] = source
	return files
}

// standardStreamsLogImport is the import a file that imported nothing gets for `Log`, in its organized group.
const standardStreamsLogImport = "// Dependencies - Nexus\nimport { Log } from '@nexus/source/log/Log';\n\n"

// standardStreamsFixedCase is one write the rule reports and fixes, in a file at subject: body is the function's
// body with the call, and fixedBody the same with the log's callee, under the log's import.
type standardStreamsFixedCase struct {
	name       string
	subject    string
	parameters string
	body       string
	fixedBody  string
}

// standardStreamsFixedCases are each method the rule maps, arguments of every shape, each kept byte for byte,
// each spelling of the receiver, and each kind of file it judges: a module of the product, a test, and nexus's own
// source outside its adapters.
func standardStreamsFixedCases() []standardStreamsFixedCase {
	subject := standardStreamsSubject
	return []standardStreamsFixedCase{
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
		{"a test", "source/orders/Orders.Test.ts", "", "console.log('ready');", "Log.information('ready');"},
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

// standardStreamsFunction is a function that runs body, given parameters.
func standardStreamsFunction(parameters string, body string) string {
	return "export function announce(" + parameters + "): void {\n    " + body + "\n}\n"
}

// TestCorrectnessRequireStandardStreamsFixesEachWrite is the positive baseline: every write to the machine's console
// the rule maps is reported, its callee rewritten to the log's level with the import written above it and every
// argument as written, and the fixed program type-checks.
func TestCorrectnessRequireStandardStreamsFixesEachWrite(test *testing.T) {
	test.Parallel()
	for _, fixedCase := range standardStreamsFixedCases() {
		test.Run(fixedCase.name, func(test *testing.T) {
			test.Parallel()
			source := standardStreamsFunction(fixedCase.parameters, fixedCase.body)
			fixed := standardStreamsLogImport +
				standardStreamsFunction(fixedCase.parameters, fixedCase.fixedBody)
			files := standardStreamsFiles(fixedCase.subject, source)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, fixedCase.subject)
			rule_testing.ExpectFindings(test, result, "log")
			rule_testing.ExpectFixedSource(test, result, fixed)
			expectFixedProgramTypeChecks(test, files, fixedCase.subject, fixed)
		})
	}
}

// TestCorrectnessRequireStandardStreamsNamesTheLevel: the message names the console's method it read, the log's
// member the fix calls with the log's module, and the level.
func TestCorrectnessRequireStandardStreamsNamesTheLevel(test *testing.T) {
	test.Parallel()
	source := standardStreamsFunction(
		"count: number",
		"console.warn('slow:', count);\n    console.log('done');",
	)
	files := standardStreamsFiles(standardStreamsSubject, source)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, standardStreamsSubject)
	rule_testing.ExpectFindings(test, result, "log", "log")
	wants := [][]string{
		{"`console.warn`", "`Log.warning`", standardStreamsLogModule, "the warning level"},
		{"`console.log`", "`Log.information`", standardStreamsLogModule, "the information level"},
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
	source := standardStreamsFunction(
		"count: number",
		"console.log('start');\n    console.error('refused', count);\n    console.debug(count);\n"+
			"    console.warn('slow');",
	)
	files := standardStreamsFiles(standardStreamsSubject, source)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, standardStreamsSubject)
	rule_testing.ExpectFindings(test, result, "log", "log", "log", "log")
	for index, diagnostic := range result.Diagnostics {
		if len(diagnostic.Fixes) != 1 {
			test.Fatalf("finding %d carries %d fixes, want its callee and import as one", index, len(diagnostic.Fixes))
		}
	}
	want := standardStreamsLogImport + standardStreamsFunction(
		"count: number",
		"Log.information('start');\n    Log.error('refused', count);\n    Log.debug(count);\n    Log.warning('slow');",
	)
	fixed := fixedThroughTheFixPass(test, CorrectnessRequireStandardStreams, files, standardStreamsSubject)
	if fixed != want {
		test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, want)
	}
	expectFixedProgramTypeChecks(test, files, standardStreamsSubject, fixed)
}

// standardStreamsImportCase is one file whose fix writes its import in a particular place.
type standardStreamsImportCase struct {
	name   string
	source string
	fixed  string
}

// standardStreamsImportCases are the places the import goes: joined into the module's import in the order the
// names sort, among nexus's other imports by specifier, and as a new group before a later group's header.
func standardStreamsImportCases() []standardStreamsImportCase {
	logModule := "'@nexus/source/log/Log';\n"
	return []standardStreamsImportCase{
		{"joined into an existing import",
			"// Dependencies - Nexus\nimport { currentLog } from " + logModule + "\n" +
				"export const log = currentLog;\n" +
				standardStreamsFunction("", "console.log('ready');"),
			"// Dependencies - Nexus\nimport { currentLog, Log } from " + logModule + "\n" +
				"export const log = currentLog;\n" +
				standardStreamsFunction("", "Log.information('ready');")},
		{"among nexus's imports by specifier",
			"// Dependencies - Nexus\nimport { delay } from '@nexus/source/coordination/Delay';\n" +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				standardStreamsFunction("", "console.log(delay(zero));"),
			"// Dependencies - Nexus\nimport { delay } from '@nexus/source/coordination/Delay';\n" +
				"import { Log } from " + logModule +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				standardStreamsFunction("", "Log.information(delay(zero));")},
		{"a new group before a later group",
			"// Dependencies - Local\nimport { helper } from '../world/World';\n\n" +
				standardStreamsFunction("", "console.log(helper('ready'));"),
			standardStreamsLogImport +
				"// Dependencies - Local\nimport { helper } from '../world/World';\n\n" +
				standardStreamsFunction("", "Log.information(helper('ready'));")},
	}
}

// TestCorrectnessRequireStandardStreamsWritesTheImportWhereTheImportRulesOrderIt: each fix's import lands where the
// house's import rules want it, and the fixed program type-checks.
func TestCorrectnessRequireStandardStreamsWritesTheImportWhereTheImportRulesOrderIt(test *testing.T) {
	test.Parallel()
	for _, importCase := range standardStreamsImportCases() {
		test.Run(importCase.name, func(test *testing.T) {
			test.Parallel()
			files := standardStreamsFiles(standardStreamsSubject, importCase.source)
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireStandardStreams,
				files,
				standardStreamsSubject,
			)
			rule_testing.ExpectFindings(test, result, "log")
			rule_testing.ExpectFixedSource(test, result, importCase.fixed)
			expectFixedProgramTypeChecks(test, files, standardStreamsSubject, importCase.fixed)
		})
	}
}

// TestCorrectnessRequireStandardStreamsNeedsNoImportWhereTheNameIsInScope: a file that imports the log already gets
// the callee alone.
func TestCorrectnessRequireStandardStreamsNeedsNoImportWhereTheNameIsInScope(test *testing.T) {
	test.Parallel()
	header := standardStreamsLogImport
	source := header + standardStreamsFunction("", "Log.error('one');\n    console.warn('two');")
	files := standardStreamsFiles(standardStreamsSubject, source)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, standardStreamsSubject)
	rule_testing.ExpectFindings(test, result, "log")
	want := header + standardStreamsFunction("", "Log.error('one');\n    Log.warning('two');")
	rule_testing.ExpectFixedSource(test, result, want)
	expectFixedProgramTypeChecks(test, files, standardStreamsSubject, want)
}

// standardStreamsUnfixedCase is one write the rule reports with no fix, in a file at subject, under the note that
// says why.
type standardStreamsUnfixedCase struct {
	name     string
	subject  string
	source   string
	wantNote string
}

// standardStreamsUnfixedCases are the writes where the fix would be wrong.
func standardStreamsUnfixedCases() []standardStreamsUnfixedCase {
	return []standardStreamsUnfixedCase{
		{name: "a name the log uses, declared here", subject: standardStreamsSubject,
			source: "const Log = { warning: (text: string): string => text };\n" +
				standardStreamsFunction("", "Log.warning('one');\n    console.warn('two');"),
			wantNote: "no fix: Log names something else here"},
		{name: "the log's own module", subject: standardStreamsLogFile,
			source:   standardStreamsLogFixture + standardStreamsFunction("", "console.error('refused');"),
			wantNote: "no fix: the capability's own module"},
		{name: "a comment inside the callee", subject: standardStreamsSubject,
			source:   standardStreamsFunction("", "console./* the machine's */log('ready');"),
			wantNote: "no fix: a comment inside the read"},
	}
}

// TestCorrectnessRequireStandardStreamsReportsWithNoFix: each write whose fix would be wrong is reported with no fix,
// under the note that says why.
func TestCorrectnessRequireStandardStreamsReportsWithNoFix(test *testing.T) {
	test.Parallel()
	for _, unfixedCase := range standardStreamsUnfixedCases() {
		test.Run(unfixedCase.name, func(test *testing.T) {
			test.Parallel()
			files := standardStreamsFiles(unfixedCase.subject, unfixedCase.source)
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

// standardStreamsSilentCase is one file the rule leaves alone.
type standardStreamsSilentCase struct {
	name    string
	subject string
	source  string
}

// standardStreamsSilentCases are the console's methods the log has no counterpart for, a receiver that is no
// global, a method passed along uncalled, and nexus's files that reach the console on purpose.
func standardStreamsSilentCases() []standardStreamsSilentCase {
	subject := standardStreamsSubject
	log := standardStreamsFunction("", "console.log('ready');\n    console.warn('slow');")
	return []standardStreamsSilentCase{
		{"console.table", subject, standardStreamsFunction("rows: string[]", "console.table(rows);")},
		{"console.dir", subject, standardStreamsFunction("value: object", "console.dir(value);")},
		{"console.time and timeEnd", subject,
			standardStreamsFunction("", "console.time('load');\n    console.timeEnd('load');")},
		{"console.group and groupEnd", subject,
			standardStreamsFunction("", "console.group('load');\n    console.groupEnd();")},
		{"console.trace, assert and count", subject, standardStreamsFunction(
			"ready: boolean",
			"console.trace('here');\n    console.assert(ready, 'not ready');\n    console.count('load');",
		)},
		{"a local console shadowing the global", subject,
			"const console = { log: (text: string): string => text, warn: (text: string): string => text };\n" +
				log},
		{"a parameter named console", subject, standardStreamsFunction(
			"console: { log(text: string): void; warn(text: string): void }",
			"console.log('ready');\n    console.warn('slow');",
		)},
		{"an import named console", subject,
			"// Dependencies - Utilities\nimport { console } from '../world/World';\n\n" +
				standardStreamsFunction("", "console.log('ready');")},
		{"a method named log on another object", subject,
			"class Journal {\n    log(text: string): string {\n        return text;\n    }\n}\n" +
				"export function write(journal: Journal): string {\n    return journal.log('ready');\n}\n"},
		{"console.error passed along, not called", subject,
			"export function watch(work: Promise<void>): Promise<void> {\n    return work.catch(console.error);\n}\n"},
		{"an adapter in nexus", "libraries/nexus/source/log/LogNodeAdapter.ts", asNexusAdapter("Log", log)},
		{"a file in nexus's environment folder", "libraries/nexus/source/environment/BuildEnvironment.ts", log},
	}
}

// TestCorrectnessRequireStandardStreamsStaysSilent: none of these writes through the global console with a method
// the log has, or each is one of nexus's files that reaches the console on purpose.
func TestCorrectnessRequireStandardStreamsStaysSilent(test *testing.T) {
	test.Parallel()
	for _, silentCase := range standardStreamsSilentCases() {
		test.Run(silentCase.name, func(test *testing.T) {
			test.Parallel()
			files := standardStreamsFiles(silentCase.subject, silentCase.source)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, silentCase.subject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// standardStreamsLogWithout is a Log with every level but missing.
func standardStreamsLogWithout(missing string) string {
	members := []string{}
	for _, level := range standardStreamsLogMembers {
		if level != missing {
			members = append(members, "    "+level+": (...values: unknown[]): number => values.length,\n")
		}
	}
	return "export const Log = {\n" + strings.Join(members, "") + "};\n"
}

// standardStreamsStandardOutputFile and standardStreamsStandardOutputFixture are nexus's StandardOutput, the capability
// with both its methods, which a program may have with no Log.
const (
	standardStreamsStandardOutputFile    = "libraries/nexus/source/system/standard-streams/StandardOutput.ts"
	standardStreamsStandardOutputFixture = "export const StandardOutput = {\n" +
		"    writeLine: (text?: string): string | undefined => text,\n" +
		"    writeValues: (...values: unknown[]): number => values.length,\n};\n"
)

// standardStreamsEveryWrite calls each of the console's methods the rule maps, in order.
var standardStreamsEveryWrite = standardStreamsFunction("", "console.log('ready');\n"+
	"    console.error('refused');\n    console.warn('slow');\n    console.info('note');\n    console.debug('trace');")

// standardStreamsProgramCase is one program: the log's fixture, empty where its module maps to no file, any other
// file it holds, and whether it wants standardStreamsEveryWrite reported.
type standardStreamsProgramCase struct {
	name       string
	logFixture string
	extra      map[string]string
	judged     bool
}

// standardStreamsProgramCases are a program with the log, with none, with a module that exports no `Log`, with nexus's
// StandardOutput and no log, and with a log that lacks a level, once for each.
func standardStreamsProgramCases() []standardStreamsProgramCase {
	cases := []standardStreamsProgramCase{
		{"the log", standardStreamsLogFixture, nil, true},
		{"no Log mapped", "", nil, false},
		{"a Log module that exports no Log", "export const logVersion = 1;\n", nil, false},
		{"a StandardOutput and no Log", "",
			map[string]string{standardStreamsStandardOutputFile: standardStreamsStandardOutputFixture}, false},
	}
	for _, missing := range standardStreamsLogMembers {
		cases = append(cases, standardStreamsProgramCase{
			"a Log with no " + missing, standardStreamsLogWithout(missing), nil, false,
		})
	}
	return cases
}

// TestCorrectnessRequireStandardStreamsJudgesOnlyAProgramWithTheLog: a program whose nexus lacks the log, or has one
// that lacks a level a fix calls, has nowhere to send a write, so none of its files is judged, and nexus's
// StandardOutput is no stand-in for it.
func TestCorrectnessRequireStandardStreamsJudgesOnlyAProgramWithTheLog(test *testing.T) {
	test.Parallel()
	for _, programCase := range standardStreamsProgramCases() {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := standardStreamsFiles(standardStreamsSubject, standardStreamsEveryWrite)
			delete(files, standardStreamsLogFile)
			if programCase.logFixture != "" {
				files[standardStreamsLogFile] = programCase.logFixture
			}
			for name, contents := range programCase.extra {
				files[name] = contents
			}
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireStandardStreams,
				files,
				standardStreamsSubject,
			)
			if !programCase.judged {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "log", "log", "log", "log", "log")
		})
	}
}

// standardStreamsNodeGlobals declares Node's `console` as `@types/node` does, a global declared from a module.
const standardStreamsNodeGlobals = `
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
	source := standardStreamsFunction("rows: string[]", "console.table(rows);\n    console.log('ready');")
	files := standardStreamsFiles(standardStreamsSubject, source)
	files["types/node-globals.d.ts"] = standardStreamsNodeGlobals
	// Node's project has no DOM, so `console` is declared only where `@types/node` declares it.
	files["tsconfig.json"] = strings.Replace(standardStreamsTsconfig, `["ES2022", "DOM"]`, `["ES2022"]`, 1)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, standardStreamsSubject)
	rule_testing.ExpectFindings(test, result, "log")
	want := standardStreamsLogImport +
		standardStreamsFunction("rows: string[]", "console.table(rows);\n    Log.information('ready');")
	rule_testing.ExpectFixedSource(test, result, want)
	expectFixedProgramTypeChecks(test, files, standardStreamsSubject, want)
}

// standardStreamsDirectiveCase is a console call beside a disable directive, as lines of the function's body: whether
// the directive covers the call for another rule that judges the console, which leaves the finding with no fix.
type standardStreamsDirectiveCase struct {
	name     string
	body     string
	declined bool
}

// standardStreamsDirectiveCases are a next-line and a line directive naming each of StandardStreamsConsoleRules, in
// cohere's spelling and ESLint's, and one naming it among others, each declined. Beside them are the directives that
// cover nothing of the console's: one naming an unrelated rule, one on the line above a line directive's reach, one
// two lines above the call, one trailing the call's own line, and a blanket one, which silences every rule and so
// says nothing about the console; each keeps its fix.
func standardStreamsDirectiveCases() []standardStreamsDirectiveCase {
	cases := []standardStreamsDirectiveCase{}
	for _, consoleRule := range StandardStreamsConsoleRules {
		for _, spelling := range []string{"cohere", "eslint"} {
			cases = append(cases,
				standardStreamsDirectiveCase{
					spelling + "-disable-next-line " + consoleRule,
					"// " + spelling + "-disable-next-line " + consoleRule + " -- this is the logger\n" +
						"    console.error(envelope);",
					true},
				standardStreamsDirectiveCase{
					spelling + "-disable-line " + consoleRule,
					"console.error(envelope); // " + spelling + "-disable-line " + consoleRule + " -- the capture path",
					true},
			)
		}
	}
	return append(cases,
		standardStreamsDirectiveCase{"a next-line directive naming a console rule among others",
			"// cohere-disable-next-line no-debugger, base/consistency-no-console -- this is the logger\n" +
				"    console.error(envelope);", true},
		standardStreamsDirectiveCase{"a next-line directive naming an unrelated rule",
			"// eslint-disable-next-line no-debugger -- unrelated\n    console.error(envelope);", false},
		standardStreamsDirectiveCase{"a line directive naming an unrelated rule",
			"console.error(envelope); // cohere-disable-line no-debugger -- unrelated", false},
		standardStreamsDirectiveCase{"a line directive on the line above",
			"void envelope; // cohere-disable-line no-console -- the line above\n    console.error(envelope);", false},
		standardStreamsDirectiveCase{"a next-line directive two lines above",
			"// cohere-disable-next-line no-console -- the line between\n    void envelope;\n" +
				"    console.error(envelope);", false},
		standardStreamsDirectiveCase{"a next-line directive trailing the call's own line",
			"console.error(envelope); // cohere-disable-next-line no-console -- the line after", false},
		standardStreamsDirectiveCase{"a blanket next-line directive",
			"// cohere-disable-next-line -- everything\n    console.error(envelope);", false},
		standardStreamsDirectiveCase{"a next-line directive below the call",
			"console.error(envelope);\n    // cohere-disable-next-line no-console -- the line after\n" +
				"    void envelope;", false},
	)
}

// TestCorrectnessRequireStandardStreamsDeclinesUnderAnotherConsoleRulesDirective: a call a directive covers for
// another rule that judges the console is reported with no fix, under the note, since the directive says the call is
// meant to reach the console and speaks to that rule, not this one. A directive that covers nothing of the console's
// leaves the fix, which lands and type-checks: the positive baseline beside each.
func TestCorrectnessRequireStandardStreamsDeclinesUnderAnotherConsoleRulesDirective(test *testing.T) {
	test.Parallel()
	for _, directiveCase := range standardStreamsDirectiveCases() {
		test.Run(directiveCase.name, func(test *testing.T) {
			test.Parallel()
			source := standardStreamsFunction("envelope: string", directiveCase.body)
			files := standardStreamsFiles(standardStreamsSubject, source)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireStandardStreams, files, standardStreamsSubject)
			rule_testing.ExpectFindings(test, result, "log")
			note := result.Notes["no fix: a directive for another console rule covers the call"]
			if !directiveCase.declined {
				if note != 0 {
					test.Errorf("want no note where the fix is offered, got notes %v", result.Notes)
				}
				fixed := standardStreamsLogImport + standardStreamsFunction(
					"envelope: string",
					strings.Replace(directiveCase.body, "console.error(", "Log.error(", 1),
				)
				rule_testing.ExpectFixedSource(test, result, fixed)
				expectFixedProgramTypeChecks(test, files, standardStreamsSubject, fixed)
				return
			}
			if len(result.Diagnostics[0].Fixes) != 0 {
				test.Errorf("the finding carries a fix: %+v", result.Diagnostics[0].Fixes)
			}
			if note != 1 {
				test.Errorf("want the note on the finding, got notes %v", result.Notes)
			}
		})
	}
}
