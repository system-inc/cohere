package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// environmentVariableSubject is the file each case judges, a module of the product.
const environmentVariableSubject = "source/orders/Orders.ts"

// environmentVariableProcessFile is where the fixture's `paths` map `@nexus/source/system/Process`.
const environmentVariableProcessFile = "libraries/nexus/source/system/Process.ts"

// environmentVariableTsconfig is a project that reaches nexus by its alias, as every Structure project does, with
// no DOM, so `process` is declared only where Node's globals declare it.
const environmentVariableTsconfig = `{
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

// environmentVariableNodeGlobals declares Node's `process` as `@types/node` does, a global declared from a module,
// whose `env` can be assigned whole.
const environmentVariableNodeGlobals = `
export {};
declare global {
    var process: {
        env: { [name: string]: string | undefined };
        cwd(): string;
    };
}
`

// environmentVariableProcessFixture stands in for nexus's Process: the process in effect behind it, and the `Process`
// object code calls with its variables, one of them, and the setter.
const environmentVariableProcessFixture = `
export interface ProcessInterface {
    readonly environmentVariables: () => Readonly<Record<string, string | undefined>>;
    readonly setEnvironmentVariable: (name: string, value: string | undefined) => void;
}
declare const processInEffect: ProcessInterface;
export interface ProcessCapabilityInterface extends ProcessInterface {
    readonly environmentVariable: (name: string) => string | undefined;
}
export const Process: ProcessCapabilityInterface = {
    environmentVariables: () => processInEffect.environmentVariables(),
    setEnvironmentVariable: (name, value) => processInEffect.setEnvironmentVariable(name, value),
    environmentVariable: (name) => processInEffect.environmentVariables()[name],
};
`

// environmentVariableWorld is what the product's code calls, in a module of its own: a program to start, and a
// value named as the global is.
const environmentVariableWorld = `
export function spawn(command: string, options: { env?: { [name: string]: string | undefined } }): string {
    return command + String(options.env === undefined);
}
export const process = { env: { HOME: '/' } as { [name: string]: string | undefined } };
`

// environmentVariableFiles is the fixture's program with source as the subject at subject.
func environmentVariableFiles(subject string, source string) map[string]string {
	return map[string]string{
		"tsconfig.json":                environmentVariableTsconfig,
		"types/node-globals.d.ts":      environmentVariableNodeGlobals,
		environmentVariableProcessFile: environmentVariableProcessFixture,
		"source/world/World.ts":        environmentVariableWorld,
		subject:                        source,
	}
}

// environmentVariableImport is the import a file that imported nothing gets for `Process`, in its organized group.
const environmentVariableImport = "// Dependencies - Nexus\n" +
	"import { Process } from '@nexus/source/system/Process';\n\n"

// environmentVariableFixedCase is one reach the rule reports and fixes, in a file at subject.
type environmentVariableFixedCase struct {
	name    string
	subject string
	source  string
	wantId  string
	fixed   string
}

// environmentVariableReadCases are each spelling of a read of one variable the rule fixes, and each kind of file
// it judges: a module of the product, a test, and nexus's own source outside its adapters.
func environmentVariableReadCases() []environmentVariableFixedCase {
	home := "export function home(): string | undefined {\n    return process.env.HOME;\n}\n"
	homeFixed := environmentVariableImport +
		"export function home(): string | undefined {\n    return Process.environmentVariable('HOME');\n}\n"
	read := func(name string, expression string, fixedExpression string) environmentVariableFixedCase {
		return environmentVariableFixedCase{name, environmentVariableSubject,
			"export function read(name: string): string | undefined {\n    return " + expression + ";\n}\n",
			"environmentVariable",
			environmentVariableImport +
				"export function read(name: string): string | undefined {\n    return " + fixedExpression +
				";\n}\n"}
	}
	return []environmentVariableFixedCase{
		{"process.env.NAME", environmentVariableSubject, home, "environmentVariable", homeFixed},
		{"globalThis.process.env.NAME", environmentVariableSubject,
			"export function home(): string | undefined {\n    return globalThis.process.env.HOME;\n}\n",
			"environmentVariable", homeFixed},
		read("process.env['NAME']", "process.env['HOME']", "Process.environmentVariable('HOME')"),
		read("a string key keeps its double quotes", `process.env["HOME"]`, `Process.environmentVariable("HOME")`),
		read("process.env[name]", "process.env[name]", "Process.environmentVariable(name)"),
		read("a computed key written as a template", "process.env[`${name}_URL`]",
			"Process.environmentVariable(`${name}_URL`)"),
		read("process.env.NAME inside an optional chain", "process.env.HOME?.trim()",
			"Process.environmentVariable('HOME')?.trim()"),
		{"a dotted name in a file that writes double quotes", environmentVariableSubject,
			"export const label = \"home\";\n" +
				"export function home(): string | undefined {\n    return process.env.HOME;\n}\n",
			"environmentVariable",
			environmentVariableImport + "export const label = \"home\";\n" +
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

// environmentVariableWriteAndWholeCases are each assignment the rule fixes and each read of the whole object.
func environmentVariableWriteAndWholeCases() []environmentVariableFixedCase {
	whole := func(name string, body string, fixedBody string) environmentVariableFixedCase {
		return environmentVariableFixedCase{name, environmentVariableSubject,
			"// Dependencies - Utilities\nimport { spawn } from '../world/World';\n\n" + body,
			"environmentVariables",
			environmentVariableImport + "// Dependencies - Utilities\nimport { spawn } from '../world/World';\n\n" +
				fixedBody}
	}
	return []environmentVariableFixedCase{
		{"an assignment as a statement", environmentVariableSubject,
			"export function quiet(): void {\n    process.env.MODE = 'quiet';\n}\n", "setEnvironmentVariable",
			environmentVariableImport + "export function quiet(): void {\n" +
				"    Process.setEnvironmentVariable('MODE', 'quiet');\n}\n"},
		{"an assignment with a computed key and an expression", environmentVariableSubject,
			"export function set(name: string, value: string): void {\n    process.env[name] = value + '/bin';\n}\n",
			"setEnvironmentVariable",
			environmentVariableImport + "export function set(name: string, value: string): void {\n" +
				"    Process.setEnvironmentVariable(name, value + '/bin');\n}\n"},
		{"an assignment through globalThis", environmentVariableSubject,
			"export function quiet(): void {\n    globalThis.process.env['MODE'] = 'quiet';\n}\n",
			"setEnvironmentVariable",
			environmentVariableImport + "export function quiet(): void {\n" +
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
	cases := append(environmentVariableReadCases(), environmentVariableWriteAndWholeCases()...)
	for _, fixedCase := range cases {
		test.Run(fixedCase.name, func(test *testing.T) {
			test.Parallel()
			files := environmentVariableFiles(fixedCase.subject, fixedCase.source)
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireEnvironmentVariable,
				files,
				fixedCase.subject,
			)
			rule_testing.ExpectFindings(test, result, fixedCase.wantId)
			rule_testing.ExpectFixedSource(test, result, fixedCase.fixed)
			expectFixedProgramTypeChecks(test, files, fixedCase.subject, fixedCase.fixed)
		})
	}
}

// TestCorrectnessRequireEnvironmentVariableWritesTheImportOnceForTwoFindings: an assignment whose value reads another
// variable carries two findings that overlap, each with the import, and the fix pass lands both, the second asked again
// over a file that imports `Process`, so `Process` is imported once.
func TestCorrectnessRequireEnvironmentVariableWritesTheImportOnceForTwoFindings(test *testing.T) {
	test.Parallel()
	source := "export function copy(): string | undefined {\n    process.env.FIRST = process.env.SECOND ?? '';\n" +
		"    return process.env.FIRST;\n}\n"
	files := environmentVariableFiles(environmentVariableSubject, source)
	result := rule_testing.RunTypedFiles(
		test,
		CorrectnessRequireEnvironmentVariable,
		files,
		environmentVariableSubject,
	)
	rule_testing.ExpectFindings(test, result, "setEnvironmentVariable", "environmentVariable", "environmentVariable")
	for index, diagnostic := range result.Diagnostics {
		if len(diagnostic.Fixes) != 1 {
			test.Fatalf("finding %d carries %d fixes, want its call and import as one", index, len(diagnostic.Fixes))
		}
	}
	want := environmentVariableImport +
		"export function copy(): string | undefined {\n" +
		"    Process.setEnvironmentVariable('FIRST', Process.environmentVariable('SECOND') ?? '');\n" +
		"    return Process.environmentVariable('FIRST');\n}\n"
	fixed := fixedThroughTheFixPass(
		test,
		CorrectnessRequireEnvironmentVariable,
		files,
		environmentVariableSubject,
	)
	if fixed != want {
		test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, want)
	}
	expectFixedProgramTypeChecks(test, files, environmentVariableSubject, fixed)
}

// TestCorrectnessRequireEnvironmentVariableNeedsNoImportWhereTheNameIsInScope: a file that imports the name
// already gets the call alone.
func TestCorrectnessRequireEnvironmentVariableNeedsNoImportWhereTheNameIsInScope(test *testing.T) {
	test.Parallel()
	header := environmentVariableImport
	source := header + "export function paths(): string {\n" +
		"    return (Process.environmentVariable('HOME') ?? '') + process.env.PATH;\n}\n"
	files := environmentVariableFiles(environmentVariableSubject, source)
	result := rule_testing.RunTypedFiles(
		test,
		CorrectnessRequireEnvironmentVariable,
		files,
		environmentVariableSubject,
	)
	rule_testing.ExpectFindings(test, result, "environmentVariable")
	want := header + "export function paths(): string {\n" +
		"    return (Process.environmentVariable('HOME') ?? '') + Process.environmentVariable('PATH');\n}\n"
	rule_testing.ExpectFixedSource(test, result, want)
	expectFixedProgramTypeChecks(test, files, environmentVariableSubject, want)
}

// environmentVariableUnfixedCase is one reach the rule reports with no fix, in a file at subject, under the note
// that says why, or none where the reach has no fix at all.
type environmentVariableUnfixedCase struct {
	name     string
	subject  string
	source   string
	wantId   string
	wantNote string
}

// environmentVariableUnfixedCases are the reaches with no call on `Process` to send them through as written, and the
// reaches where the fix would be wrong.
func environmentVariableUnfixedCases() []environmentVariableUnfixedCase {
	inQuiet := func(statement string) string {
		return "export function quiet(mode: string | undefined, values: string[]): void {\n    " + statement +
			"\n}\n"
	}
	return []environmentVariableUnfixedCase{
		{"an assignment used as a value", environmentVariableSubject,
			"export const mode = (process.env.MODE = 'quiet');\n",
			"setEnvironmentVariable", "no fix: an assignment used as a value"},
		{"an assignment returned", environmentVariableSubject,
			"export function quiet(): string {\n    return process.env.MODE = 'quiet';\n}\n",
			"setEnvironmentVariable", "no fix: an assignment used as a value"},
		{"a nullish assignment", environmentVariableSubject, inQuiet("process.env.MODE ??= 'quiet';"),
			"setEnvironmentVariable", "no fix: a compound assignment"},
		{"an appending assignment", environmentVariableSubject, inQuiet("process.env['PATH'] += ':/bin';"),
			"setEnvironmentVariable", "no fix: a compound assignment"},
		{"a destructured write", environmentVariableSubject, inQuiet("[process.env.MODE] = values;"),
			"setEnvironmentVariable", "no fix: a destructured write"},
		{"a value that may be undefined", environmentVariableSubject, inQuiet("process.env.MODE = mode;"),
			"setEnvironmentVariable", "no fix: a value that may be undefined"},
		{"undefined assigned", environmentVariableSubject, inQuiet("process.env.MODE = undefined;"),
			"setEnvironmentVariable", "no fix: a value that may be undefined"},
		{"a delete", environmentVariableSubject, inQuiet("delete process.env.MODE;"),
			"deleteEnvironmentVariable", ""},
		{"process.env assigned whole", environmentVariableSubject, inQuiet("process.env = {};"),
			"writeEnvironmentVariables", ""},
		{"process.env handed to Object.assign", environmentVariableSubject,
			inQuiet("Object.assign(process.env, { MODE: mode });"), "writeEnvironmentVariables", ""},
		{"process.env handed to Reflect.deleteProperty", environmentVariableSubject,
			inQuiet("Reflect.deleteProperty(process.env, values[0] ?? 'MODE');"), "writeEnvironmentVariables", ""},
		{"a name Process uses, declared here", environmentVariableSubject,
			"const Process = { name: 'orders' };\n" +
				"export function home(): string | undefined {\n    return Process.name + process.env.HOME;\n}\n",
			"environmentVariable", "no fix: Process names something else here"},
		{"the process's own module", environmentVariableProcessFile,
			environmentVariableProcessFixture +
				"export function home(): string | undefined {\n    return process.env.HOME;\n}\n",
			"environmentVariable", "no fix: the capability's own module"},
		{"a comment inside the read", environmentVariableSubject,
			"export function home(): string | undefined {\n    return process.env./* the machine's */HOME;\n}\n",
			"environmentVariable", "no fix: a comment inside the read"},
	}
}

// TestCorrectnessRequireEnvironmentVariableReportsWithNoFix: each reach with no call on `Process` as written, or whose
// fix would be wrong, is reported with no fix, under the note that says why where it has one.
func TestCorrectnessRequireEnvironmentVariableReportsWithNoFix(test *testing.T) {
	test.Parallel()
	for _, unfixedCase := range environmentVariableUnfixedCases() {
		test.Run(unfixedCase.name, func(test *testing.T) {
			test.Parallel()
			files := environmentVariableFiles(unfixedCase.subject, unfixedCase.source)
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

// environmentVariableSilentCase is one file the rule leaves alone.
type environmentVariableSilentCase struct {
	name    string
	subject string
	source  string
}

// environmentVariableSilentCases are the uses that reach no machine's variables, a receiver that is no global,
// the names a bundler writes in, a child program's source held in a string, and nexus's files that reach them on
// purpose.
func environmentVariableSilentCases() []environmentVariableSilentCase {
	home := "export function home(): string | undefined {\n    return process.env.HOME;\n}\n"
	return []environmentVariableSilentCase{
		{"a local process shadowing the global", environmentVariableSubject,
			"const process = { env: { HOME: '/' } };\n" + home},
		{"a parameter named process", environmentVariableSubject,
			"export function home(process: { env: { HOME: string } }): string {\n    return process.env.HOME;\n}\n"},
		{"an import named process", environmentVariableSubject,
			"// Dependencies - Utilities\nimport { process } from '../world/World';\n\n" + home},
		{"another object's env", environmentVariableSubject,
			"const settings = { env: { HOME: '/' } };\nexport const home = settings.env.HOME;\n"},
		{"NODE_ENV by its dotted name", environmentVariableSubject,
			"export const production = process.env.NODE_ENV === 'production';\n"},
		{"NEXT_RUNTIME by its string key", environmentVariableSubject,
			"export const edge = process.env['NEXT_RUNTIME'] === 'edge';\n"},
		{"a NEXT_PUBLIC_ name", environmentVariableSubject,
			"export const site = process.env.NEXT_PUBLIC_SITE_URL ?? '/';\n"},
		{"a bundler's name written and deleted", environmentVariableSubject,
			"export function reset(): void {\n    process.env.NODE_ENV = 'test';\n" +
				"    delete process.env.NEXT_PUBLIC_SITE_URL;\n}\n"},
		{"a child program's source held in a string", environmentVariableSubject,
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
	for _, silentCase := range environmentVariableSilentCases() {
		test.Run(silentCase.name, func(test *testing.T) {
			test.Parallel()
			files := environmentVariableFiles(silentCase.subject, silentCase.source)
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

// TestCorrectnessRequireEnvironmentVariableJudgesOnlyAProgramWithTheCapability: a program whose nexus has no Process
// module, a Process module that exports no `Process`, one that exports the reaches as plain functions alone, a
// `Process` missing one member, or a `Process` that is a type alone has no capability to send a reach through, so none
// of its files is judged.
func TestCorrectnessRequireEnvironmentVariableJudgesOnlyAProgramWithTheCapability(test *testing.T) {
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
	capability := func(members string) string {
		return "export const Process = {\n" + members + "};\n"
	}
	cases := []struct {
		name    string
		process string
	}{
		{"no Process mapped", ""},
		{"a Process module that exports no Process", "export const processVersion = 1;\n"},
		{"a Process that exports plain functions alone", plainFunctions},
		{"a Process missing environmentVariable", capability(readAll + set)},
		{"a Process missing environmentVariables", capability(read + set)},
		{"a Process missing setEnvironmentVariable", capability(read + readAll)},
		{"a Process that is a type alone",
			"export interface Process {\n    readonly environmentVariable: (name: string) => string | undefined;\n" +
				"    readonly environmentVariables: () => Record<string, string | undefined>;\n" +
				"    readonly setEnvironmentVariable: (name: string, value: string | undefined) => void;\n}\n"},
	}
	for _, programCase := range cases {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := environmentVariableFiles(environmentVariableSubject, source)
			if programCase.process == "" {
				delete(files, environmentVariableProcessFile)
			} else {
				files[environmentVariableProcessFile] = programCase.process
			}
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireEnvironmentVariable,
				files,
				environmentVariableSubject,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}
