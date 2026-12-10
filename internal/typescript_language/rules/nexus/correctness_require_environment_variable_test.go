package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// environmentVariableDoorSubject is the file each case judges, a module of the product.
const environmentVariableDoorSubject = "source/orders/Orders.ts"

// environmentVariableDoorProcessFile is where the fixture's `paths` map `@nexus/source/system/Process`.
const environmentVariableDoorProcessFile = "libraries/nexus/source/system/Process.ts"

// environmentVariableDoorTsconfig is a project that reaches nexus by its alias, as every Structure project does, with
// no DOM, so `process` is declared only where Node's globals declare it.
const environmentVariableDoorTsconfig = `{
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

// environmentVariableDoorNodeGlobals declares Node's `process` as `@types/node` does, a global declared from a module,
// whose `env` can be assigned whole.
const environmentVariableDoorNodeGlobals = `
export {};
declare global {
    var process: {
        env: { [name: string]: string | undefined };
        cwd(): string;
    };
}
`

// environmentVariableDoorProcessFixture stands in for nexus's Process: the process in effect behind the door, and the
// door itself with its variables, one of them, and the setter.
const environmentVariableDoorProcessFixture = `
export interface ProcessInterface {
    readonly environmentVariables: () => Readonly<Record<string, string | undefined>>;
    readonly setEnvironmentVariable: (name: string, value: string | undefined) => void;
}
declare const processInEffect: ProcessInterface;
export interface ProcessDoorInterface extends ProcessInterface {
    readonly environmentVariable: (name: string) => string | undefined;
}
export const Process: ProcessDoorInterface = {
    environmentVariables: () => processInEffect.environmentVariables(),
    setEnvironmentVariable: (name, value) => processInEffect.setEnvironmentVariable(name, value),
    environmentVariable: (name) => processInEffect.environmentVariables()[name],
};
`

// environmentVariableDoorWorld is what the product's code calls, in a module of its own: a program to start, and a
// value named as the global is.
const environmentVariableDoorWorld = `
export function spawn(command: string, options: { env?: { [name: string]: string | undefined } }): string {
    return command + String(options.env === undefined);
}
export const process = { env: { HOME: '/' } as { [name: string]: string | undefined } };
`

// environmentVariableDoorFiles is the fixture's program with source as the subject at subject.
func environmentVariableDoorFiles(subject string, source string) map[string]string {
	return map[string]string{
		"tsconfig.json":                    environmentVariableDoorTsconfig,
		"types/node-globals.d.ts":          environmentVariableDoorNodeGlobals,
		environmentVariableDoorProcessFile: environmentVariableDoorProcessFixture,
		"source/world/World.ts":            environmentVariableDoorWorld,
		subject:                            source,
	}
}

// environmentVariableDoorImport is the import a file that imported nothing gets for `Process`, in its organized group.
const environmentVariableDoorImport = "// Dependencies - Nexus\n" +
	"import { Process } from '@nexus/source/system/Process';\n\n"

// environmentVariableDoorFixedCase is one reach the rule reports and fixes, in a file at subject.
type environmentVariableDoorFixedCase struct {
	name    string
	subject string
	source  string
	wantId  string
	fixed   string
}

// environmentVariableDoorReadCases are each spelling of a read of one variable the rule fixes, and each kind of file
// it judges: a module of the product, a test, and nexus's own source outside its adapters.
func environmentVariableDoorReadCases() []environmentVariableDoorFixedCase {
	home := "export function home(): string | undefined {\n    return process.env.HOME;\n}\n"
	homeFixed := environmentVariableDoorImport +
		"export function home(): string | undefined {\n    return Process.environmentVariable('HOME');\n}\n"
	read := func(name string, expression string, fixedExpression string) environmentVariableDoorFixedCase {
		return environmentVariableDoorFixedCase{name, environmentVariableDoorSubject,
			"export function read(name: string): string | undefined {\n    return " + expression + ";\n}\n",
			"environmentVariable",
			environmentVariableDoorImport +
				"export function read(name: string): string | undefined {\n    return " + fixedExpression +
				";\n}\n"}
	}
	return []environmentVariableDoorFixedCase{
		{"process.env.NAME", environmentVariableDoorSubject, home, "environmentVariable", homeFixed},
		{"globalThis.process.env.NAME", environmentVariableDoorSubject,
			"export function home(): string | undefined {\n    return globalThis.process.env.HOME;\n}\n",
			"environmentVariable", homeFixed},
		read("process.env['NAME']", "process.env['HOME']", "Process.environmentVariable('HOME')"),
		read("a string key keeps its double quotes", `process.env["HOME"]`, `Process.environmentVariable("HOME")`),
		read("process.env[name]", "process.env[name]", "Process.environmentVariable(name)"),
		read("a computed key written as a template", "process.env[`${name}_URL`]",
			"Process.environmentVariable(`${name}_URL`)"),
		read("process.env.NAME inside an optional chain", "process.env.HOME?.trim()",
			"Process.environmentVariable('HOME')?.trim()"),
		{"a dotted name in a file that writes double quotes", environmentVariableDoorSubject,
			"export const label = \"home\";\n" +
				"export function home(): string | undefined {\n    return process.env.HOME;\n}\n",
			"environmentVariable",
			environmentVariableDoorImport + "export const label = \"home\";\n" +
				"export function home(): string | undefined {\n    return Process.environmentVariable(\"HOME\");\n}\n"},
		{"a test", "source/orders/Orders.test.ts", home, "environmentVariable", homeFixed},
		{"nexus's own source", "libraries/nexus/source/files/Paths.ts", home, "environmentVariable", homeFixed},
		{"a file outside nexus named as nexus's adapters are", "source/orders/OrdersNativeAdapter.ts", home,
			"environmentVariable", homeFixed},
		{"a file in nexus named as its native files were", "libraries/nexus/source/system/process/NativeProcess.ts",
			home, "environmentVariable", homeFixed},
		{"a file in nexus named Adapter alone", "libraries/nexus/source/system/process/Adapter.ts", home,
			"environmentVariable", homeFixed},
	}
}

// environmentVariableDoorWriteAndWholeCases are each assignment the rule fixes and each read of the whole object.
func environmentVariableDoorWriteAndWholeCases() []environmentVariableDoorFixedCase {
	whole := func(name string, body string, fixedBody string) environmentVariableDoorFixedCase {
		return environmentVariableDoorFixedCase{name, environmentVariableDoorSubject,
			"// Dependencies - Utilities\nimport { spawn } from '../world/World';\n\n" + body,
			"environmentVariables",
			environmentVariableDoorImport + "// Dependencies - Utilities\nimport { spawn } from '../world/World';\n\n" +
				fixedBody}
	}
	return []environmentVariableDoorFixedCase{
		{"an assignment as a statement", environmentVariableDoorSubject,
			"export function quiet(): void {\n    process.env.MODE = 'quiet';\n}\n", "setEnvironmentVariable",
			environmentVariableDoorImport + "export function quiet(): void {\n" +
				"    Process.setEnvironmentVariable('MODE', 'quiet');\n}\n"},
		{"an assignment with a computed key and an expression", environmentVariableDoorSubject,
			"export function set(name: string, value: string): void {\n    process.env[name] = value + '/bin';\n}\n",
			"setEnvironmentVariable",
			environmentVariableDoorImport + "export function set(name: string, value: string): void {\n" +
				"    Process.setEnvironmentVariable(name, value + '/bin');\n}\n"},
		{"an assignment through globalThis", environmentVariableDoorSubject,
			"export function quiet(): void {\n    globalThis.process.env['MODE'] = 'quiet';\n}\n",
			"setEnvironmentVariable",
			environmentVariableDoorImport + "export function quiet(): void {\n" +
				"    Process.setEnvironmentVariable('MODE', 'quiet');\n}\n"},
		whole("process.env spread",
			"export const started = spawn('ls', { env: { ...process.env, MODE: 'quiet' } });\n",
			"export const started = spawn('ls', { env: { ...Process.environmentVariables(), MODE: 'quiet' } });\n"),
		whole("process.env handed to a program", "export const started = spawn('ls', { env: process.env });\n",
			"export const started = spawn('ls', { env: Process.environmentVariables() });\n"),
		whole("process.env looked through", "export const names = spawn(Object.keys(process.env).join(), {});\n",
			"export const names = spawn(Object.keys(Process.environmentVariables()).join(), {});\n"),
		whole("a method called on process.env",
			"export const known = spawn(String(process.env.hasOwnProperty('HOME')), {});\n",
			"export const known = spawn(String(Process.environmentVariables().hasOwnProperty('HOME')), {});\n"),
	}
}

// TestCorrectnessRequireEnvironmentVariableFixesEachReach is the positive baseline: every reach into the
// machine's environment variables that has a fix is reported, rewritten to the same reach into the process in effect
// with the import written above it, and the fixed program type-checks.
func TestCorrectnessRequireEnvironmentVariableFixesEachReach(test *testing.T) {
	test.Parallel()
	cases := append(environmentVariableDoorReadCases(), environmentVariableDoorWriteAndWholeCases()...)
	for _, fixedCase := range cases {
		test.Run(fixedCase.name, func(test *testing.T) {
			test.Parallel()
			files := environmentVariableDoorFiles(fixedCase.subject, fixedCase.source)
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireEnvironmentVariable,
				files,
				fixedCase.subject,
			)
			rule_testing.ExpectFindings(test, result, fixedCase.wantId)
			rule_testing.ExpectFixedSource(test, result, fixedCase.fixed)
			expectDoorTypeChecks(test, files, fixedCase.subject, fixedCase.fixed)
		})
	}
}

// TestCorrectnessRequireEnvironmentVariableWritesTheImportOnceForTwoFindings: an assignment whose value reads
// another variable carries two findings that overlap, each with the import, and the fix pass lands both, the second
// asked again over a file that imports the door, so the door is imported once.
func TestCorrectnessRequireEnvironmentVariableWritesTheImportOnceForTwoFindings(test *testing.T) {
	test.Parallel()
	source := "export function copy(): string | undefined {\n    process.env.FIRST = process.env.SECOND ?? '';\n" +
		"    return process.env.FIRST;\n}\n"
	files := environmentVariableDoorFiles(environmentVariableDoorSubject, source)
	result := rule_testing.RunTypedFiles(
		test,
		CorrectnessRequireEnvironmentVariable,
		files,
		environmentVariableDoorSubject,
	)
	rule_testing.ExpectFindings(test, result, "setEnvironmentVariable", "environmentVariable", "environmentVariable")
	for index, diagnostic := range result.Diagnostics {
		if len(diagnostic.Fixes) != 1 {
			test.Fatalf("finding %d carries %d fixes, want its call and import as one", index, len(diagnostic.Fixes))
		}
	}
	want := environmentVariableDoorImport +
		"export function copy(): string | undefined {\n" +
		"    Process.setEnvironmentVariable('FIRST', Process.environmentVariable('SECOND') ?? '');\n" +
		"    return Process.environmentVariable('FIRST');\n}\n"
	fixed := doorFixedThroughTheFixPass(
		test,
		CorrectnessRequireEnvironmentVariable,
		files,
		environmentVariableDoorSubject,
	)
	if fixed != want {
		test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, want)
	}
	expectDoorTypeChecks(test, files, environmentVariableDoorSubject, fixed)
}

// TestCorrectnessRequireEnvironmentVariableNeedsNoImportWhereTheNameIsInScope: a file that imports the name
// already gets the call alone.
func TestCorrectnessRequireEnvironmentVariableNeedsNoImportWhereTheNameIsInScope(test *testing.T) {
	test.Parallel()
	header := environmentVariableDoorImport
	source := header + "export function paths(): string {\n" +
		"    return (Process.environmentVariable('HOME') ?? '') + process.env.PATH;\n}\n"
	files := environmentVariableDoorFiles(environmentVariableDoorSubject, source)
	result := rule_testing.RunTypedFiles(
		test,
		CorrectnessRequireEnvironmentVariable,
		files,
		environmentVariableDoorSubject,
	)
	rule_testing.ExpectFindings(test, result, "environmentVariable")
	want := header + "export function paths(): string {\n" +
		"    return (Process.environmentVariable('HOME') ?? '') + Process.environmentVariable('PATH');\n}\n"
	rule_testing.ExpectFixedSource(test, result, want)
	expectDoorTypeChecks(test, files, environmentVariableDoorSubject, want)
}

// environmentVariableDoorUnfixedCase is one reach the rule reports with no fix, in a file at subject, under the note
// that says why, or none where the reach has no fix at all.
type environmentVariableDoorUnfixedCase struct {
	name     string
	subject  string
	source   string
	wantId   string
	wantNote string
}

// environmentVariableDoorUnfixedCases are the reaches with no door to send them through as written, and the reaches
// where the fix would be wrong.
func environmentVariableDoorUnfixedCases() []environmentVariableDoorUnfixedCase {
	inQuiet := func(statement string) string {
		return "export function quiet(mode: string | undefined, values: string[]): void {\n    " + statement +
			"\n}\n"
	}
	return []environmentVariableDoorUnfixedCase{
		{"an assignment used as a value", environmentVariableDoorSubject,
			"export const mode = (process.env.MODE = 'quiet');\n",
			"setEnvironmentVariable", "no fix: an assignment used as a value"},
		{"an assignment returned", environmentVariableDoorSubject,
			"export function quiet(): string {\n    return process.env.MODE = 'quiet';\n}\n",
			"setEnvironmentVariable", "no fix: an assignment used as a value"},
		{"a nullish assignment", environmentVariableDoorSubject, inQuiet("process.env.MODE ??= 'quiet';"),
			"setEnvironmentVariable", "no fix: a compound assignment"},
		{"an appending assignment", environmentVariableDoorSubject, inQuiet("process.env['PATH'] += ':/bin';"),
			"setEnvironmentVariable", "no fix: a compound assignment"},
		{"a destructured write", environmentVariableDoorSubject, inQuiet("[process.env.MODE] = values;"),
			"setEnvironmentVariable", "no fix: a destructured write"},
		{"a value that may be undefined", environmentVariableDoorSubject, inQuiet("process.env.MODE = mode;"),
			"setEnvironmentVariable", "no fix: a value that may be undefined"},
		{"undefined assigned", environmentVariableDoorSubject, inQuiet("process.env.MODE = undefined;"),
			"setEnvironmentVariable", "no fix: a value that may be undefined"},
		{"a delete", environmentVariableDoorSubject, inQuiet("delete process.env.MODE;"),
			"deleteEnvironmentVariable", ""},
		{"process.env assigned whole", environmentVariableDoorSubject, inQuiet("process.env = {};"),
			"writeEnvironmentVariables", ""},
		{"process.env handed to Object.assign", environmentVariableDoorSubject,
			inQuiet("Object.assign(process.env, { MODE: mode });"), "writeEnvironmentVariables", ""},
		{"process.env handed to Reflect.deleteProperty", environmentVariableDoorSubject,
			inQuiet("Reflect.deleteProperty(process.env, values[0] ?? 'MODE');"), "writeEnvironmentVariables", ""},
		{"a name the door uses, declared here", environmentVariableDoorSubject,
			"const Process = { name: 'orders' };\n" +
				"export function home(): string | undefined {\n    return Process.name + process.env.HOME;\n}\n",
			"environmentVariable", "no fix: Process names something else here"},
		{"the process's own module", environmentVariableDoorProcessFile,
			environmentVariableDoorProcessFixture +
				"export function home(): string | undefined {\n    return process.env.HOME;\n}\n",
			"environmentVariable", "no fix: the door's own module"},
		{"a comment inside the read", environmentVariableDoorSubject,
			"export function home(): string | undefined {\n    return process.env./* the machine's */HOME;\n}\n",
			"environmentVariable", "no fix: a comment inside the read"},
	}
}

// TestCorrectnessRequireEnvironmentVariableReportsWithNoFix: each reach with no door as written, or whose fix
// would be wrong, is reported with no fix, under the note that says why where it has one.
func TestCorrectnessRequireEnvironmentVariableReportsWithNoFix(test *testing.T) {
	test.Parallel()
	for _, unfixedCase := range environmentVariableDoorUnfixedCases() {
		test.Run(unfixedCase.name, func(test *testing.T) {
			test.Parallel()
			files := environmentVariableDoorFiles(unfixedCase.subject, unfixedCase.source)
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireEnvironmentVariable,
				files,
				unfixedCase.subject,
			)
			rule_testing.ExpectFindings(test, result, unfixedCase.wantId)
			if len(result.Diagnostics[0].Fixes) != 0 {
				test.Fatalf("the finding carries a fix: %+v", result.Diagnostics[0].Fixes)
			}
			if unfixedCase.wantNote != "" && result.Notes[unfixedCase.wantNote] != 1 {
				test.Fatalf("want the note %q on the finding, got notes %v", unfixedCase.wantNote, result.Notes)
			}
		})
	}
}

// environmentVariableDoorSilentCase is one file the rule leaves alone.
type environmentVariableDoorSilentCase struct {
	name    string
	subject string
	source  string
}

// environmentVariableDoorSilentCases are the uses that reach no machine's variables, a receiver that is no global,
// the names a bundler writes in, a child program's source held in a string, and nexus's files that reach them on
// purpose.
func environmentVariableDoorSilentCases() []environmentVariableDoorSilentCase {
	home := "export function home(): string | undefined {\n    return process.env.HOME;\n}\n"
	return []environmentVariableDoorSilentCase{
		{"a local process shadowing the global", environmentVariableDoorSubject,
			"const process = { env: { HOME: '/' } };\n" + home},
		{"a parameter named process", environmentVariableDoorSubject,
			"export function home(process: { env: { HOME: string } }): string {\n    return process.env.HOME;\n}\n"},
		{"an import named process", environmentVariableDoorSubject,
			"// Dependencies - Utilities\nimport { process } from '../world/World';\n\n" + home},
		{"another object's env", environmentVariableDoorSubject,
			"const settings = { env: { HOME: '/' } };\nexport const home = settings.env.HOME;\n"},
		{"NODE_ENV by its dotted name", environmentVariableDoorSubject,
			"export const production = process.env.NODE_ENV === 'production';\n"},
		{"NEXT_RUNTIME by its string key", environmentVariableDoorSubject,
			"export const edge = process.env['NEXT_RUNTIME'] === 'edge';\n"},
		{"a NEXT_PUBLIC_ name", environmentVariableDoorSubject,
			"export const site = process.env.NEXT_PUBLIC_SITE_URL ?? '/';\n"},
		{"a bundler's name written and deleted", environmentVariableDoorSubject,
			"export function reset(): void {\n    process.env.NODE_ENV = 'test';\n" +
				"    delete process.env.NEXT_PUBLIC_SITE_URL;\n}\n"},
		{"a child program's source held in a string", environmentVariableDoorSubject,
			"export const childSource = 'process.stdout.write(process.env.HOME);';\n"},
		{"an adapter in nexus", "libraries/nexus/source/system/process/ProcessNativeAdapter.ts",
			"export function environmentVariables(): { [name: string]: string | undefined } {\n" +
				"    process.env.SEEN = '1';\n    return process.env;\n}\n"},
		{"a file in nexus's environment folder", "libraries/nexus/source/environment/BuildEnvironment.ts", home},
	}
}

// TestCorrectnessRequireEnvironmentVariableStaysSilent: none of these reaches the machine's variables through its
// global, or each is a name a bundler writes in, or one of nexus's files that reaches them on purpose.
func TestCorrectnessRequireEnvironmentVariableStaysSilent(test *testing.T) {
	test.Parallel()
	for _, silentCase := range environmentVariableDoorSilentCases() {
		test.Run(silentCase.name, func(test *testing.T) {
			test.Parallel()
			files := environmentVariableDoorFiles(silentCase.subject, silentCase.source)
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireEnvironmentVariable,
				files,
				silentCase.subject,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestCorrectnessRequireEnvironmentVariableJudgesOnlyAProgramWithTheDoor: a program whose nexus has no Process, a
// Process that exports no door, one that exports the reaches as plain functions alone, a door missing one member, or a
// door that is a type alone has no door to send a reach through, so none of its files is judged.
func TestCorrectnessRequireEnvironmentVariableJudgesOnlyAProgramWithTheDoor(test *testing.T) {
	test.Parallel()
	source := "export function swap(): string | undefined {\n    process.env.MODE = 'quiet';\n" +
		"    return process.env.HOME + String(Object.keys(process.env));\n}\n"
	plainFunctions := "export function processEnvironmentVariable(name: string): string | undefined {\n" +
		"    return name;\n}\n" +
		"export function processEnvironmentVariables(): Record<string, string | undefined> {\n" +
		"    return {};\n}\n" +
		"export function setProcessEnvironmentVariable(name: string, value: string | undefined): void {\n" +
		"    void name;\n    void value;\n}\n"
	read := "    environmentVariable: (name: string): string | undefined => name,\n"
	readAll := "    environmentVariables: (): Record<string, string | undefined> => ({}),\n"
	set := "    setEnvironmentVariable: (name: string, value: string | undefined): void => void [name, value],\n"
	door := func(members string) string {
		return "export const Process = {\n" + members + "};\n"
	}
	cases := []struct {
		name    string
		process string
	}{
		{"no Process mapped", ""},
		{"a Process that exports no door", "export const processVersion = 1;\n"},
		{"a Process that exports plain functions alone", plainFunctions},
		{"a door missing environmentVariable", door(readAll + set)},
		{"a door missing environmentVariables", door(read + set)},
		{"a door missing setEnvironmentVariable", door(read + readAll)},
		{"a door that is a type alone",
			"export interface Process {\n    readonly environmentVariable: (name: string) => string | undefined;\n" +
				"    readonly environmentVariables: () => Record<string, string | undefined>;\n" +
				"    readonly setEnvironmentVariable: (name: string, value: string | undefined) => void;\n}\n"},
	}
	for _, programCase := range cases {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := environmentVariableDoorFiles(environmentVariableDoorSubject, source)
			if programCase.process == "" {
				delete(files, environmentVariableDoorProcessFile)
			} else {
				files[environmentVariableDoorProcessFile] = programCase.process
			}
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireEnvironmentVariable,
				files,
				environmentVariableDoorSubject,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}
