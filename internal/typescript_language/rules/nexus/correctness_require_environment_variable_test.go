package nexus

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// environmentVariableSubject is the file each case judges, a module of the product.
const environmentVariableSubject = "source/orders/Orders.ts"

// environmentVariableCapabilityFile is where the fixture's `paths` map
// `@nexus/source/environment/EnvironmentVariables`, in nexus's environment folder as nexus keeps it.
const environmentVariableCapabilityFile = "libraries/nexus/source/environment/EnvironmentVariables.ts"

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
// whose `env` can be assigned whole, with the required `NODE_ENV` a Next program's declarations add to it, so a fixed
// program that assigns it something without that name fails to type-check as it would there.
const environmentVariableNodeGlobals = `
export {};
declare global {
    var process: {
        env: { [name: string]: string | undefined; readonly NODE_ENV: 'development' | 'production' | 'test' };
        cwd(): string;
    };
}
`

// environmentVariableNodeGlobalsOutsideNext are the same globals with no `NODE_ENV` required, as they are in a program
// with no Next, where `process.env` whole and nexus's read-only view of the variables are each assignable to the other.
var environmentVariableNodeGlobalsOutsideNext = strings.Replace(environmentVariableNodeGlobals,
	"; readonly NODE_ENV: 'development' | 'production' | 'test'", "", 1)

// environmentVariableCapabilityFixture stands in for nexus's EnvironmentVariables: the variables in effect behind it,
// and the `EnvironmentVariables` object code calls for one of them, all of them, and the setter.
const environmentVariableCapabilityFixture = `
export type EnvironmentVariablesType = Readonly<Record<string, string | undefined>>;
export interface EnvironmentVariablesAdapterInterface {
    readonly get: (name: string) => string | undefined;
    readonly all: () => EnvironmentVariablesType;
    readonly set: (name: string, value: string | undefined) => void;
}
declare const variablesInEffect: EnvironmentVariablesAdapterInterface;
export const EnvironmentVariables: EnvironmentVariablesAdapterInterface = {
    get: (name) => variablesInEffect.get(name),
    all: () => variablesInEffect.all(),
    set: (name, value) => variablesInEffect.set(name, value),
};
`

// environmentVariableProcessFile and environmentVariableProcessFixture are an older nexus's Process, whose variables
// were members of the process: what a program still on that nexus holds in place of EnvironmentVariables.
const environmentVariableProcessFile = "libraries/nexus/source/system/Process.ts"

const environmentVariableProcessFixture = `
export const Process = {
    environmentVariable: (name: string): string | undefined => name,
    environmentVariables: (): Record<string, string | undefined> => ({}),
    setEnvironmentVariable: (name: string, value: string | undefined): void => void [name, value],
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
		"tsconfig.json":                   environmentVariableTsconfig,
		"types/node-globals.d.ts":         environmentVariableNodeGlobals,
		environmentVariableCapabilityFile: environmentVariableCapabilityFixture,
		"source/world/World.ts":           environmentVariableWorld,
		subject:                           source,
	}
}

// environmentVariableImport is the import a file that imported nothing gets for `EnvironmentVariables`, in its
// organized group.
const environmentVariableImport = "// Dependencies - Nexus\n" +
	"import { EnvironmentVariables } from '@nexus/source/environment/EnvironmentVariables';\n\n"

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
		"export function home(): string | undefined {\n    return EnvironmentVariables.get('HOME');\n}\n"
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
		read("process.env['NAME']", "process.env['HOME']", "EnvironmentVariables.get('HOME')"),
		read("a string key keeps its double quotes", `process.env["HOME"]`, `EnvironmentVariables.get("HOME")`),
		read("process.env[name]", "process.env[name]", "EnvironmentVariables.get(name)"),
		read("a computed key written as a template", "process.env[`${name}_URL`]",
			"EnvironmentVariables.get(`${name}_URL`)"),
		read("process.env.NAME inside an optional chain", "process.env.HOME?.trim()",
			"EnvironmentVariables.get('HOME')?.trim()"),
		{"a dotted name in a file that writes double quotes", environmentVariableSubject,
			"export const label = \"home\";\n" +
				"export function home(): string | undefined {\n    return process.env.HOME;\n}\n",
			"environmentVariable",
			environmentVariableImport + "export const label = \"home\";\n" +
				"export function home(): string | undefined {\n    return EnvironmentVariables.get(\"HOME\");\n}\n"},
		{"a test", "source/orders/Orders.Test.ts", home, "environmentVariable", homeFixed},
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
			"// Dependencies - Local\nimport { spawn } from '../world/World';\n\n" + body,
			"environmentVariables",
			environmentVariableImport + "// Dependencies - Local\nimport { spawn } from '../world/World';\n\n" +
				fixedBody}
	}
	return []environmentVariableFixedCase{
		{"an assignment as a statement", environmentVariableSubject,
			"export function quiet(): void {\n    process.env.MODE = 'quiet';\n}\n", "setEnvironmentVariable",
			environmentVariableImport + "export function quiet(): void {\n" +
				"    EnvironmentVariables.set('MODE', 'quiet');\n}\n"},
		{"an assignment with a computed key and an expression", environmentVariableSubject,
			"export function set(name: string, value: string): void {\n    process.env[name] = value + '/bin';\n}\n",
			"setEnvironmentVariable",
			environmentVariableImport + "export function set(name: string, value: string): void {\n" +
				"    EnvironmentVariables.set(name, value + '/bin');\n}\n"},
		{"an assignment through globalThis", environmentVariableSubject,
			"export function quiet(): void {\n    globalThis.process.env['MODE'] = 'quiet';\n}\n",
			"setEnvironmentVariable",
			environmentVariableImport + "export function quiet(): void {\n" +
				"    EnvironmentVariables.set('MODE', 'quiet');\n}\n"},
		whole("process.env spread",
			"export const started = spawn('ls', { env: { ...process.env, MODE: 'quiet' } });\n",
			"export const started = spawn('ls', { env: { ...EnvironmentVariables.all(), MODE: 'quiet' } });\n"),
		whole("process.env handed to a program", "export const started = spawn('ls', { env: process.env });\n",
			"export const started = spawn('ls', { env: EnvironmentVariables.all() });\n"),
		whole("process.env looked through", "export const names = spawn(Object.keys(process.env).join(), {});\n",
			"export const names = spawn(Object.keys(EnvironmentVariables.all()).join(), {});\n"),
		whole("a method called on process.env",
			"export const known = spawn(String(process.env.hasOwnProperty('HOME')), {});\n",
			"export const known = spawn(String(EnvironmentVariables.all().hasOwnProperty('HOME')), {});\n"),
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
			files["types/node-globals.d.ts"] = environmentVariableNodeGlobalsOutsideNext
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

// TestCorrectnessRequireEnvironmentVariableCountsNoWriteThroughACastAsARead: a variable written through a cast and read
// once is read once, so its read keeps the fix it has beside a plain write, and what the fix writes type-checks.
func TestCorrectnessRequireEnvironmentVariableCountsNoWriteThroughACastAsARead(test *testing.T) {
	test.Parallel()
	write := "    (process.env.MODE as unknown) = 'quiet';\n"
	files := environmentVariableFiles(environmentVariableSubject, "export function mode(): string | undefined {\n"+
		write+"    return process.env.MODE;\n}\n")
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireEnvironmentVariable, files,
		environmentVariableSubject)
	rule_testing.ExpectFindings(test, result, "setEnvironmentVariable", "environmentVariable")
	want := environmentVariableImport + "export function mode(): string | undefined {\n" + write +
		"    return EnvironmentVariables.get('MODE');\n}\n"
	rule_testing.ExpectFixedSource(test, result, want)
	expectFixedProgramTypeChecks(test, files, environmentVariableSubject, want)
}

// TestCorrectnessRequireEnvironmentVariableWritesTheImportOnceForTwoFindings: an assignment whose value reads another
// variable carries two findings that overlap, each with the import, and the fix pass lands both, the second asked again
// over a file that imports `EnvironmentVariables`, so `EnvironmentVariables` is imported once.
func TestCorrectnessRequireEnvironmentVariableWritesTheImportOnceForTwoFindings(test *testing.T) {
	test.Parallel()
	source := "export function copy(): string | undefined {\n    process.env.FIRST = process.env.SECOND ?? '';\n" +
		"    return process.env.THIRD;\n}\n"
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
		"    EnvironmentVariables.set('FIRST', EnvironmentVariables.get('SECOND') ?? '');\n" +
		"    return EnvironmentVariables.get('THIRD');\n}\n"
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
		"    return (EnvironmentVariables.get('HOME') ?? '') + process.env.PATH;\n}\n"
	files := environmentVariableFiles(environmentVariableSubject, source)
	result := rule_testing.RunTypedFiles(
		test,
		CorrectnessRequireEnvironmentVariable,
		files,
		environmentVariableSubject,
	)
	rule_testing.ExpectFindings(test, result, "environmentVariable")
	want := header + "export function paths(): string {\n" +
		"    return (EnvironmentVariables.get('HOME') ?? '') + EnvironmentVariables.get('PATH');\n}\n"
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

// environmentVariableUnfixedCases are the reaches with no call on `EnvironmentVariables` to send them through as
// written, and the reaches where the fix would be wrong.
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
		{"a write through a cast", environmentVariableSubject, inQuiet("(process.env.MODE as unknown) = 5;"),
			"setEnvironmentVariable", "no fix: a write through a cast"},
		{"a compound assignment through a cast", environmentVariableSubject,
			inQuiet("(process.env.MODE as string) += 'er';"), "setEnvironmentVariable",
			"no fix: a write through a cast"},
		{"a destructured write through a cast", environmentVariableSubject,
			inQuiet("[(process.env.MODE as unknown)] = values;"), "setEnvironmentVariable",
			"no fix: a destructured write"},
		{"process.env assigned whole through a cast", environmentVariableSubject,
			inQuiet("(process.env as unknown) = {};"), "writeEnvironmentVariables", ""},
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
		{"a name EnvironmentVariables uses, declared here", environmentVariableSubject,
			"const EnvironmentVariables = { name: 'orders' };\n" +
				"export function home(): string | undefined {\n" +
				"    return EnvironmentVariables.name + process.env.HOME;\n}\n",
			"environmentVariable", "no fix: EnvironmentVariables names something else here"},
		{"a comment inside the read", environmentVariableSubject,
			"export function home(): string | undefined {\n    return process.env./* the machine's */HOME;\n}\n",
			"environmentVariable", "no fix: a comment inside the read"},
	}
}

// TestCorrectnessRequireEnvironmentVariableReportsWithNoFix: each reach with no call on `EnvironmentVariables` as
// written, or whose fix would be wrong, is reported with no fix, under the note that says why where it has one.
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
			rule_testing.ExpectNoRewrite(test, result.Diagnostics)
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
// `NODE_ENV`, which every bundler writes in, a child program's source held in a string, and nexus's files that reach
// them on purpose. The other names a build writes in are environmentVariableBuildInlinedContrasts.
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
		{"a child program's source held in a string", environmentVariableSubject,
			"export const childSource = 'process.stdout.write(process.env.HOME);';\n"},
		{"an adapter in nexus", "libraries/nexus/source/system/process/ProcessNativeAdapter.ts",
			asNexusAdapter("Process", "export function environmentVariables(): "+
				"{ [name: string]: string | undefined } {\n    process.env.SEEN = '1';\n    return process.env;\n}\n")},
		{"a file in nexus's environment folder", "libraries/nexus/source/environment/BuildEnvironment.ts", home},
		{"an adapter in nexus's environment-variables folder",
			"libraries/nexus/source/environment/environment-variables/EnvironmentVariablesNativeAdapter.ts",
			"export function get(name: string): string | undefined {\n    process.env.SEEN = '1';\n" +
				"    return process.env[name] ?? String(Object.keys(process.env));\n}\n"},
		{"the capability's own module, in nexus's environment folder", environmentVariableCapabilityFile,
			environmentVariableCapabilityFixture + home},
	}
}

// TestCorrectnessRequireEnvironmentVariableStaysSilent: none of these reaches the machine's variables through its
// global, or each is `NODE_ENV`, which every bundler writes in, or one of nexus's files that reaches them on purpose.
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

// TestCorrectnessRequireEnvironmentVariableJudgesOnlyAProgramWithTheCapability: the program with the capability is
// judged, as the baseline. A program whose nexus has no EnvironmentVariables module, an older nexus whose variables
// are still members of Process, a module that exports no `EnvironmentVariables`, one that exports plain functions
// alone, or one that is a type alone has no capability to send a reach through, so none of its files is judged.
func TestCorrectnessRequireEnvironmentVariableJudgesOnlyAProgramWithTheCapability(test *testing.T) {
	test.Parallel()
	source := "export function swap(): string | undefined {\n    process.env.MODE = 'quiet';\n" +
		"    return process.env.HOME + String(Object.keys(process.env));\n}\n"
	baseline := rule_testing.RunTypedFiles(
		test,
		CorrectnessRequireEnvironmentVariable,
		environmentVariableFiles(environmentVariableSubject, source),
		environmentVariableSubject,
	)
	rule_testing.ExpectFindings(test, baseline, "setEnvironmentVariable", "environmentVariable", "environmentVariables")
	plainFunctions := "export function get(name: string): string | undefined {\n    return name;\n}\n" +
		"export function all(): Record<string, string | undefined> {\n    return {};\n}\n" +
		"export function set(name: string, value: string | undefined): void {\n    void name;\n    void value;\n}\n"
	cases := []struct {
		name       string
		capability string
		process    string
	}{
		{"no EnvironmentVariables mapped", "", ""},
		{"an older nexus whose variables are members of Process", "", environmentVariableProcessFixture},
		{"a module that exports no EnvironmentVariables", "export const variablesVersion = 1;\n", ""},
		{"a module that exports plain functions alone", plainFunctions, ""},
		{"an EnvironmentVariables that is a type alone",
			"export interface EnvironmentVariables {\n    readonly get: (name: string) => string | undefined;\n" +
				"    readonly all: () => Record<string, string | undefined>;\n" +
				"    readonly set: (name: string, value: string | undefined) => void;\n}\n", ""},
	}
	for _, programCase := range cases {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := environmentVariableFiles(environmentVariableSubject, source)
			if programCase.capability == "" {
				delete(files, environmentVariableCapabilityFile)
			} else {
				files[environmentVariableCapabilityFile] = programCase.capability
			}
			if programCase.process != "" {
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

// environmentVariableNextDeclarations declare Next's package as its own declarations would, so a file can import it,
// and a declaration alone imports nothing.
const environmentVariableNextDeclarations = "declare module 'next' {\n" +
	"    export type Metadata = { title: string };\n}\n"

// environmentVariableBuild is the program a contrast's source is judged in: whether one of its own files imports
// `next`, whether only an installed package's declarations do, and the rule's options, unconfigured where nil.
type environmentVariableBuild struct {
	next         bool
	packageNext  bool
	buildInlined []string
}

// environmentVariableBuildFiles is the fixture's program with source as the subject, built as build says.
func environmentVariableBuildFiles(build environmentVariableBuild, source string) map[string]string {
	files := environmentVariableFiles(environmentVariableSubject, source)
	files["types/next.d.ts"] = environmentVariableNextDeclarations
	page := "export const metadata = { title: 'Orders' };\n"
	if build.next {
		page = "import type { Metadata } from 'next';\n\nexport const metadata: Metadata = { title: 'Orders' };\n"
	}
	if build.packageNext {
		files["node_modules/charts/package.json"] = `{ "name": "charts", "version": "1.0.0", "types": "index.d.ts" }`
		files["node_modules/charts/index.d.ts"] = "import type { Metadata } from 'next';\n\n" +
			"export declare const chartMetadata: Metadata;\n"
		page = "import { chartMetadata } from 'charts';\n\nexport const metadata = chartMetadata;\n"
	}
	files["source/app/Page.ts"] = page
	return files
}

// runEnvironmentVariableBuild runs the rule over source in the program build says, with its options as a config
// that wrote them would hand them, or none.
func runEnvironmentVariableBuild(
	test *testing.T,
	build environmentVariableBuild,
	source string,
) rule_testing.Result {
	test.Helper()
	files := environmentVariableBuildFiles(build, source)
	if build.buildInlined == nil {
		return rule_testing.RunTypedFiles(
			test,
			CorrectnessRequireEnvironmentVariable,
			files,
			environmentVariableSubject,
		)
	}
	return rule_testing.RunTypedFilesWithOptions(
		test,
		CorrectnessRequireEnvironmentVariable,
		files,
		environmentVariableSubject,
		CorrectnessRequireEnvironmentVariableOptions{BuildInlinedEnvironmentVariables: build.buildInlined},
	)
}

// A Next program is told by its own files, none the compiler found by searching node_modules, by the program's
// answer (#cqzwpnc): under a root planted in a folder named node_modules, a page importing `next` still makes a Next
// program, whose NEXT_PUBLIC_ name is left alone, and an installed package's import of `next` still makes none, so
// the name reports, each as under a plain root.
func TestCorrectnessRequireEnvironmentVariableTellsANextProgramWhereverItSits(test *testing.T) {
	test.Parallel()

	read := "export const mode = process.env.NEXT_PUBLIC_SITE_URL ?? '/';\n"
	planted := []string{"work/node_modules/project"}
	given := rule.Given[CorrectnessRequireEnvironmentVariableOptions]{}
	rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, CorrectnessRequireEnvironmentVariable, planted,
		environmentVariableBuildFiles(environmentVariableBuild{next: true}, read), environmentVariableSubject, given,
		false)
	rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, CorrectnessRequireEnvironmentVariable, planted,
		environmentVariableBuildFiles(environmentVariableBuild{packageNext: true}, read), environmentVariableSubject,
		given, true)
}

// environmentVariableBuildInlinedContrast is a reach the rule reports beside one it leaves alone, each in its own
// program: the reported one first, as the baseline that shows the rule judges that program, then the one left alone.
type environmentVariableBuildInlinedContrast struct {
	name         string
	reported     environmentVariableBuild
	reportedCode string
	wantId       string
	alone        environmentVariableBuild
	aloneCode    string
}

// environmentVariableBuildInlinedContrasts are each read a build writes in, left alone, beside the nearest reach that
// stays reported: another name, the same name in a program that doesn't build it in, or the same name written,
// deleted, destructured or computed, in a program that does.
func environmentVariableBuildInlinedContrasts() []environmentVariableBuildInlinedContrast {
	unconfigured := environmentVariableBuild{}
	nextProgram := environmentVariableBuild{next: true}
	structure := environmentVariableBuild{next: true, buildInlined: []string{"STRUCTURE_ENV", "NEXT_PHASE"}}
	read := func(expression string) string {
		return "export const mode = " + expression + ";\n"
	}
	inReset := func(statement string) string {
		return "export function reset(): void {\n    " + statement + "\n}\n"
	}
	return []environmentVariableBuildInlinedContrast{
		{"NODE_ENV read by its dotted name", unconfigured, read("process.env.MODE === 'production'"),
			"environmentVariable", unconfigured, read("process.env.NODE_ENV === 'production'")},
		{"NODE_ENV read by its string key", unconfigured, read("process.env['MODE']"),
			"environmentVariable", unconfigured, read("process.env['NODE_ENV']")},
		{"NODE_ENV tested with in", unconfigured, read("'MODE' in process.env"),
			"environmentVariables", unconfigured, read("'NODE_ENV' in process.env")},
		{"a NEXT_PUBLIC_ name outside a Next program and in one", unconfigured,
			read("process.env.NEXT_PUBLIC_SITE_URL ?? '/'"), "environmentVariable",
			nextProgram, read("process.env.NEXT_PUBLIC_SITE_URL ?? '/'")},
		{"NEXT_RUNTIME outside a Next program and in one", unconfigured,
			read("process.env['NEXT_RUNTIME'] === 'edge'"), "environmentVariable",
			nextProgram, read("process.env['NEXT_RUNTIME'] === 'edge'")},
		{"a NEXT_PUBLIC_ name tested with in, outside a Next program and in one", unconfigured,
			read("'NEXT_PUBLIC_SITE_URL' in process.env"), "environmentVariables",
			nextProgram, read("'NEXT_PUBLIC_SITE_URL' in process.env")},
		{"a package's declarations importing next make no Next program",
			environmentVariableBuild{packageNext: true}, read("process.env.NEXT_PUBLIC_SITE_URL ?? '/'"),
			"environmentVariable", nextProgram, read("process.env.NEXT_PUBLIC_SITE_URL ?? '/'")},
		{"a name the option lists, unlisted and listed",
			environmentVariableBuild{buildInlined: []string{"NEXT_PHASE"}}, read("process.env.STRUCTURE_ENV"),
			"environmentVariable", environmentVariableBuild{buildInlined: []string{"STRUCTURE_ENV"}},
			read("process.env.STRUCTURE_ENV")},
		{"a name the option lists tested with in, unlisted and listed", unconfigured,
			read("'STRUCTURE_ENV' in process.env"), "environmentVariables", structure,
			read("'STRUCTURE_ENV' in process.env")},
		{"a name the option doesn't list", structure, read("process.env.SERVICE_URL"),
			"environmentVariable", structure, read("process.env.STRUCTURE_ENV")},
		{"a computed read of a build's name", structure,
			"const name = 'NODE_ENV';\n" + read("process.env[name]"), "environmentVariable",
			structure, read("process.env.NODE_ENV")},
		{"NODE_ENV written", structure, inReset("process.env.NODE_ENV = 'test';"), "setEnvironmentVariable",
			structure, read("process.env.NODE_ENV")},
		{"NODE_ENV deleted", structure, inReset("delete process.env.NODE_ENV;"), "deleteEnvironmentVariable",
			structure, read("process.env.NODE_ENV")},
		{"a NEXT_PUBLIC_ name written in a Next program", structure,
			inReset("process.env.NEXT_PUBLIC_SITE_URL = '/';"), "setEnvironmentVariable",
			structure, read("process.env.NEXT_PUBLIC_SITE_URL")},
		{"a name the option lists written", structure, inReset("process.env['STRUCTURE_ENV'] = 'development';"),
			"setEnvironmentVariable", structure, read("process.env['STRUCTURE_ENV']")},
		{"NODE_ENV destructured", structure, "export const { NODE_ENV } = process.env;\n", "environmentVariables",
			structure, read("process.env.NODE_ENV")},
		{"the object used whole", structure, read("Object.keys(process.env).length"), "environmentVariables",
			structure, read("process.env.NODE_ENV")},
	}
}

// TestCorrectnessRequireEnvironmentVariableLeavesBuildInlinedNamesAlone: a read of a name the build writes in, by its
// written-out name or tested with `in`, is left alone, and the reach beside it is reported: the same read where the
// build doesn't write that name in, or a write, a delete, a destructured or computed read, or the whole object, which
// no build writes in.
func TestCorrectnessRequireEnvironmentVariableLeavesBuildInlinedNamesAlone(test *testing.T) {
	test.Parallel()
	for _, contrast := range environmentVariableBuildInlinedContrasts() {
		test.Run(contrast.name, func(test *testing.T) {
			test.Parallel()
			reported := runEnvironmentVariableBuild(test, contrast.reported, contrast.reportedCode)
			rule_testing.ExpectFindings(test, reported, contrast.wantId)
			alone := runEnvironmentVariableBuild(test, contrast.alone, contrast.aloneCode)
			rule_testing.ExpectClean(test, alone)
		})
	}
}

// TestCorrectnessRequireEnvironmentVariableFixesAWriteOfABuildsName: `NODE_ENV` written is the machine's process
// changed like any other variable, so it gets the same fix.
func TestCorrectnessRequireEnvironmentVariableFixesAWriteOfABuildsName(test *testing.T) {
	test.Parallel()
	source := "export function reset(): void {\n    process.env.NODE_ENV = 'test';\n}\n"
	files := environmentVariableFiles(environmentVariableSubject, source)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireEnvironmentVariable, files, environmentVariableSubject)
	rule_testing.ExpectFindings(test, result, "setEnvironmentVariable")
	want := environmentVariableImport +
		"export function reset(): void {\n    EnvironmentVariables.set('NODE_ENV', 'test');\n}\n"
	rule_testing.ExpectFixedSource(test, result, want)
	expectFixedProgramTypeChecks(test, files, environmentVariableSubject, want)
}

// environmentVariableFingerprintOf is the rule's program fingerprint over a program of files, read through the Program
// the walk hands the rule, viewed under its own reads.
func environmentVariableFingerprintOf(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := CorrectnessRequireEnvironmentVariable
	probe.Run = func(
		ruleContext rule.Context,
		options rule.Given[CorrectnessRequireEnvironmentVariableOptions],
	) rule.Listeners {
		fingerprint = CorrectnessRequireEnvironmentVariable.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFiles(test, probe, files, environmentVariableSubject)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// TestCorrectnessRequireEnvironmentVariableFingerprintsWhetherTheProgramIsNext: whether another file imports `next`
// decides a NEXT_PUBLIC_ read in a file that never changed, so a file starting or stopping that import moves the
// fingerprint, and a stale finding never replays. An installed package's declarations starting to import it decides
// nothing, and moves nothing.
func TestCorrectnessRequireEnvironmentVariableFingerprintsWhetherTheProgramIsNext(test *testing.T) {
	test.Parallel()
	filesOf := func(build environmentVariableBuild) map[string]string {
		return environmentVariableBuildFiles(build, "export const mode = process.env.NEXT_PUBLIC_SITE_URL;\n")
	}
	if environmentVariableFingerprintOf(test, filesOf(environmentVariableBuild{next: true})) ==
		environmentVariableFingerprintOf(test, filesOf(environmentVariableBuild{})) {
		test.Error("a file importing next left the fingerprint unchanged, so a stale finding would replay")
	}
	installed := filesOf(environmentVariableBuild{packageNext: true})
	importing := environmentVariableFingerprintOf(test, installed)
	installed["node_modules/charts/index.d.ts"] = "export declare const chartMetadata: { title: string };\n"
	if environmentVariableFingerprintOf(test, installed) != importing {
		test.Error("a package's declarations importing next moved the fingerprint, which judges nothing differently")
	}
}

// TestCorrectnessRequireEnvironmentVariableDeclinesAllWhereTheFileSwapsTheObject: a file that saves `process.env`,
// assigns another object in its place and puts the saved one back reads the object whole where it saves it, and that
// read has no fix, under its note, since `EnvironmentVariables.all()` can't be assigned back to `process.env`. The
// fix pass leaves the file as written, and it type-checks; a fix written there would not. The object is swapped through
// a cast as much as by its name.
func TestCorrectnessRequireEnvironmentVariableDeclinesAllWhereTheFileSwapsTheObject(test *testing.T) {
	test.Parallel()
	for _, written := range []string{"process.env", "(process.env as unknown)"} {
		test.Run(written, func(test *testing.T) {
			test.Parallel()
			expectEnvironmentVariableSwapUnfixed(test, "export function withSwapped(work: () => string): string {\n"+
				"    const saved = process.env;\n"+
				"    "+written+" = new Proxy(saved, {});\n"+
				"    try {\n        return work();\n    }\n"+
				"    finally {\n        "+written+" = saved;\n    }\n}\n")
		})
	}
}

// expectEnvironmentVariableSwapUnfixed holds a file that saves `process.env`, swaps it and puts it back to its three
// findings, none with a fix, and to type-checking as the fix pass leaves it.
func expectEnvironmentVariableSwapUnfixed(test *testing.T, source string) {
	test.Helper()
	files := environmentVariableFiles(environmentVariableSubject, source)
	fixed := fixedThroughTheFixPass(test, CorrectnessRequireEnvironmentVariable, files, environmentVariableSubject)
	expectFixedProgramTypeChecks(test, files, environmentVariableSubject, fixed)
	result := rule_testing.RunTypedFiles(
		test,
		CorrectnessRequireEnvironmentVariable,
		files,
		environmentVariableSubject,
	)
	rule_testing.ExpectFindings(
		test,
		result,
		"environmentVariables",
		"writeEnvironmentVariables",
		"writeEnvironmentVariables",
	)
	rule_testing.ExpectNoRewrite(test, result.Diagnostics)
	if result.Notes["no fix: the file assigns process.env whole"] != 1 {
		test.Errorf("want the note on the read once, got notes %v", result.Notes)
	}
}

// TestCorrectnessRequireEnvironmentVariableRecordsNothingInAFileNextConfigurationLoads: a file next.config loads is
// declined before any reach in it is judged, so a reach with no fix records no note there either. The baseline first:
// the same file in a project with no next.config reports each reach, the compound assignment under its note.
func TestCorrectnessRequireEnvironmentVariableRecordsNothingInAFileNextConfigurationLoads(test *testing.T) {
	test.Parallel()
	source := "process.env.STRUCTURE_BUILD_ENVIRONMENT ??= 'Node';\n" +
		"export const NextConfiguration = { distribution: process.env.NEXT_DIST_DIR, all: { ...process.env } };\n"
	reported := rule_testing.RunTypedFiles(
		test,
		CorrectnessRequireEnvironmentVariable,
		nextClosureFiles(source, nil),
		nextClosureSubject,
	)
	rule_testing.ExpectFindings(test, reported, "setEnvironmentVariable", "environmentVariable", "environmentVariables")
	if reported.Notes["no fix: a compound assignment"] != 1 {
		test.Fatalf("want the compound assignment's note in the baseline, got notes %v", reported.Notes)
	}
	declined := rule_testing.RunTypedFiles(
		test,
		CorrectnessRequireEnvironmentVariable,
		nextClosureFiles(source, map[string]string{"next.config.ts": nextClosureImport}),
		nextClosureSubject,
	)
	rule_testing.ExpectClean(test, declined)
	if len(declined.Notes) != 0 {
		test.Errorf("want no note in a file next.config loads, got notes %v", declined.Notes)
	}
}

// environmentVariableRepeatedCase is a variable read more than once in one scope, beside the same work with the
// variable read once into a local, which the message asks for: once is fixed to fixedOnce, and again is reported at
// each of its reads, wantReads of them, with no fix.
type environmentVariableRepeatedCase struct {
	name      string
	once      string
	fixedOnce string
	again     string
	wantReads int
}

// environmentVariableRepeatedCases are each shape where code tests a variable and uses it, relying on TypeScript
// narrowing the use by the test: an if guard, a ternary, an `&&` chain, the same name dotted and as a string key, a
// computed key written twice, and the module's top level.
func environmentVariableRepeatedCases() []environmentVariableRepeatedCase {
	inPort := func(body string) string {
		return "export function port(): number {\n    let port = 80;\n" + body + "    return port;\n}\n"
	}
	guardedOnce := "    const portText = process.env.PORT;\n" +
		"    if (portText) {\n        port = parseInt(portText, 10);\n    }\n"
	guardedOnceFixed := environmentVariableImport + inPort("    const portText = EnvironmentVariables.get('PORT');\n"+
		"    if (portText) {\n        port = parseInt(portText, 10);\n    }\n")
	return []environmentVariableRepeatedCase{
		{"an if guard and the use it guards", inPort(guardedOnce), guardedOnceFixed,
			inPort("    if (process.env.PORT) {\n        port = parseInt(process.env.PORT, 10);\n    }\n"), 2},
		{"a ternary",
			"export function directory(fallback: string): string {\n" +
				"    const initialDirectory = process.env.INIT_CWD;\n" +
				"    return initialDirectory ? initialDirectory : fallback;\n}\n",
			environmentVariableImport + "export function directory(fallback: string): string {\n" +
				"    const initialDirectory = EnvironmentVariables.get('INIT_CWD');\n" +
				"    return initialDirectory ? initialDirectory : fallback;\n}\n",
			"export function directory(fallback: string): string {\n" +
				"    return process.env.INIT_CWD ? process.env.INIT_CWD : fallback;\n}\n", 2},
		{"an && chain",
			"export function verbose(): boolean {\n    const logs = process.env.VERBOSE_LOGS;\n" +
				"    return logs !== undefined && logs.length > 0;\n}\n",
			environmentVariableImport + "export function verbose(): boolean {\n" +
				"    const logs = EnvironmentVariables.get('VERBOSE_LOGS');\n" +
				"    return logs !== undefined && logs.length > 0;\n}\n",
			"export function verbose(): boolean {\n" +
				"    return process.env.VERBOSE_LOGS !== undefined && process.env.VERBOSE_LOGS.length > 0;\n}\n", 2},
		{"the same name dotted and as a string key", inPort(guardedOnce), guardedOnceFixed,
			inPort("    if (process.env['PORT']) {\n        port = parseInt(process.env.PORT, 10);\n    }\n"), 2},
		{"a computed key written twice",
			"export function size(name: string): number {\n    const value = process.env[name];\n" +
				"    return value ? value.length : 0;\n}\n",
			environmentVariableImport + "export function size(name: string): number {\n" +
				"    const value = EnvironmentVariables.get(name);\n    return value ? value.length : 0;\n}\n",
			"export function size(name: string): number {\n" +
				"    return process.env[name] ? process.env[name].length : 0;\n}\n", 2},
		{"the module's top level",
			"const portText = process.env.PORT;\nexport const port = portText ? parseInt(portText, 10) : 80;\n",
			environmentVariableImport + "const portText = EnvironmentVariables.get('PORT');\n" +
				"export const port = portText ? parseInt(portText, 10) : 80;\n",
			"export const port = process.env.PORT ? parseInt(process.env.PORT, 10) : 80;\n" +
				"export const portLabel = 'port ' + process.env.PORT;\n", 3},
	}
}

// TestCorrectnessRequireEnvironmentVariableDeclinesAVariableReadAgain: a variable read more than once in one scope is
// reported at each read with no fix, under the note, since TypeScript narrows the use by the guard's read and never by
// a call's result, so no rewrite of the reads type-checks. The fix pass leaves the file as written, which type-checks.
// The baseline first: the same work read once into a local, as the message asks, is fixed and type-checks.
func TestCorrectnessRequireEnvironmentVariableDeclinesAVariableReadAgain(test *testing.T) {
	test.Parallel()
	for _, repeatedCase := range environmentVariableRepeatedCases() {
		test.Run(repeatedCase.name, func(test *testing.T) {
			test.Parallel()
			onceFiles := environmentVariableFiles(environmentVariableSubject, repeatedCase.once)
			once := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireEnvironmentVariable,
				onceFiles,
				environmentVariableSubject,
			)
			rule_testing.ExpectFindings(test, once, "environmentVariable")
			rule_testing.ExpectFixedSource(test, once, repeatedCase.fixedOnce)
			expectFixedProgramTypeChecks(test, onceFiles, environmentVariableSubject, repeatedCase.fixedOnce)

			files := environmentVariableFiles(environmentVariableSubject, repeatedCase.again)
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireEnvironmentVariable,
				files,
				environmentVariableSubject,
			)
			wantIds := make([]string, repeatedCase.wantReads)
			for index := range wantIds {
				wantIds[index] = "repeatedEnvironmentVariable"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
			rule_testing.ExpectNoRewrite(test, result.Diagnostics)
			if result.Notes["no fix: a variable read more than once in its scope"] != repeatedCase.wantReads {
				test.Errorf("want the note on each of %d reads, got notes %v", repeatedCase.wantReads, result.Notes)
			}
			fixed := fixedThroughTheFixPass(
				test,
				CorrectnessRequireEnvironmentVariable,
				files,
				environmentVariableSubject,
			)
			if fixed != rule_testing.FixtureText(repeatedCase.again) {
				test.Errorf("the fix pass changed the file:\n%s", fixed)
			}
			expectFixedProgramTypeChecks(test, files, environmentVariableSubject, fixed)
		})
	}
}

// TestCorrectnessRequireEnvironmentVariableFixesEachVariableReadOnceInItsScope: reads that are each one variable read
// once in its scope keep their fixes, and the fixed program type-checks: two different variables in one function,
// one variable read once in each of two functions, and one read in a function and once more in a function nested in
// it, which TypeScript narrows apart.
func TestCorrectnessRequireEnvironmentVariableFixesEachVariableReadOnceInItsScope(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name   string
		source string
		fixed  string
		reads  int
	}{
		{"two different variables",
			"export function address(): string {\n" +
				"    return (process.env.HOST ?? 'localhost') + ':' + (process.env.PORT ?? '80');\n}\n",
			environmentVariableImport + "export function address(): string {\n" +
				"    return (EnvironmentVariables.get('HOST') ?? 'localhost') + ':' + " +
				"(EnvironmentVariables.get('PORT') ?? '80');\n}\n", 2},
		{"one variable in each of two functions",
			"export function port(): string {\n    return process.env.PORT ?? '80';\n}\n" +
				"export function portLabel(): string {\n    return 'port ' + process.env.PORT;\n}\n",
			environmentVariableImport + "export function port(): string {\n" +
				"    return EnvironmentVariables.get('PORT') ?? '80';\n}\n" +
				"export function portLabel(): string {\n" +
				"    return 'port ' + EnvironmentVariables.get('PORT');\n}\n", 2},
		{"one variable in a function and in a function nested in it",
			"export function ports(values: string[]): string[] {\n    const port = process.env.PORT ?? '80';\n" +
				"    return values.map((value) => value + (process.env.PORT ?? port));\n}\n",
			environmentVariableImport + "export function ports(values: string[]): string[] {\n" +
				"    const port = EnvironmentVariables.get('PORT') ?? '80';\n" +
				"    return values.map((value) => value + (EnvironmentVariables.get('PORT') ?? port));\n}\n", 2},
	}
	for _, onceCase := range cases {
		test.Run(onceCase.name, func(test *testing.T) {
			test.Parallel()
			files := environmentVariableFiles(environmentVariableSubject, onceCase.source)
			result := rule_testing.RunTypedFiles(
				test,
				CorrectnessRequireEnvironmentVariable,
				files,
				environmentVariableSubject,
			)
			wantIds := make([]string, onceCase.reads)
			for index := range wantIds {
				wantIds[index] = "environmentVariable"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
			fixed := fixedThroughTheFixPass(
				test,
				CorrectnessRequireEnvironmentVariable,
				files,
				environmentVariableSubject,
			)
			if fixed != onceCase.fixed {
				test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, onceCase.fixed)
			}
			expectFixedProgramTypeChecks(test, files, environmentVariableSubject, fixed)
		})
	}
}
