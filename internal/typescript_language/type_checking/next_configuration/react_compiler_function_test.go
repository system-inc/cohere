package next_configuration

import (
	"strings"
	"testing"
)

// functionConfiguration is a shared configuration as a function Next calls: a throw before its one return, names of
// its own, and a spread that holds another key only under a condition.
const functionConfiguration = `
declare const developmentOrigins: string[] | undefined;
declare const buildEnvironment: string;

export function nextConfiguration(): Record<string, unknown> {
    const allowedDevOrigins = developmentOrigins?.filter(Boolean);
    const environmentModule = { Node: 'Node.ts' }[buildEnvironment];
    if (environmentModule === undefined) {
        throw new Error('no such environment');
    }

    return {
        ...(allowedDevOrigins?.length ? { allowedDevOrigins } : {}),
        experimental: { agentUpgrade: false },
        reactCompiler: true,
        turbopack: { resolveAlias: { environment: environmentModule } },
    };
}
`

// calledConfiguration is a next.config exporting the shared function, which Next calls.
const calledConfiguration = `
import { nextConfiguration } from './libraries/structure/NextConfiguration';

export default nextConfiguration;
`

// TestReactCompilerReadsAConfigurationAFunctionMakes: a function Next calls, or one next.config calls, reads as what
// it returns when it can return one thing alone. Each Undecided row is one where reading on would answer On, and
// the compiler could be off, or the other way round.
func TestReactCompilerReadsAConfigurationAFunctionMakes(test *testing.T) {
	test.Parallel()
	const on = ReactCompilerOn
	const off = ReactCompilerOff
	const open = ReactCompilerUndecided
	shared := map[string]string{sharedConfigurationFile: functionConfiguration}
	cases := []struct {
		name          string
		configuration string
		edits         map[string]string
		want          ReactCompilerState
		wantReason    string
	}{
		// What Next calls: the default export, however it is written and reached.
		{"an imported function", calledConfiguration, shared, on, "libraries/structure/NextConfiguration.ts:14"},
		{
			"a function re-exported as the default",
			"export { nextConfiguration as default } from './libraries/structure/NextConfiguration';\n",
			shared, on, "libraries/structure/NextConfiguration.ts:14",
		},
		{
			"a function by name",
			"function settings() {\n    return { reactCompiler: true };\n}\nexport default settings;\n",
			nil, on, "next.config.ts:2",
		},
		{
			"a named function exported in place",
			"export default function settings() {\n    return { reactCompiler: true };\n}\n",
			nil, on, "next.config.ts:2",
		},
		{
			"an unnamed function exported in place",
			"export default function () {\n    return { reactCompiler: false };\n}\n",
			nil, off, "next.config.ts:2",
		},
		{"a function expression", "export default (function () { return { reactCompiler: true }; });\n", nil, on, ""},
		{"an arrow of the phase", "export default (phase: string) => ({ reactCompiler: true });\n", nil, on, ""},
		{"an arrow with a body", "export default () => {\n    return { reactCompiler: true };\n};\n", nil, on, ""},
		{
			"an arrow in a const",
			"const settings = () => ({ reactCompiler: true });\nexport default settings;\n",
			nil, on, "",
		},
		{"an async function", "export default async function () { return { reactCompiler: true }; }\n", nil, on, ""},
		{"an async arrow", "export default async () => ({ reactCompiler: true });\n", nil, on, ""},
		{
			"a function that sets no reactCompiler",
			"export default () => ({ images: {} });\n",
			nil, off, "sets no reactCompiler",
		},
		{
			"a function with an overload",
			"export default function settings(): object;\n" +
				"export default function settings(phase?: string): object {\n    return { reactCompiler: true };\n}\n",
			nil, on, "next.config.ts:3",
		},

		// A call, where the reader wants an object.
		{
			"a call as the default export",
			strings.Replace(calledConfiguration, "default nextConfiguration", "default nextConfiguration()", 1),
			shared, on, "libraries/structure/NextConfiguration.ts:14",
		},
		{
			"a call in a spread",
			strings.Replace(calledConfiguration, "default nextConfiguration",
				"default { ...nextConfiguration(), images: {} }", 1),
			shared, on, "libraries/structure/NextConfiguration.ts:14",
		},
		{
			"a key after a call in a spread",
			strings.Replace(calledConfiguration, "default nextConfiguration",
				"default { ...nextConfiguration(), reactCompiler: false }", 1),
			shared, off, "next.config.ts:3",
		},
		{
			"a call as experimental",
			"const experiments = () => ({ reactCompiler: true });\n" +
				"export default { reactCompiler: false, experimental: experiments() };\n",
			nil, on, "next.config.ts:1",
		},
		{"a function called where it is written", "export default (() => ({ reactCompiler: true }))();\n", nil, on, ""},
		{
			"a function that returns another's call",
			"function inner() { return { reactCompiler: true }; }\nexport default () => inner();\n",
			nil, on, "next.config.ts:1",
		},

		// Next awaits the default export, and nothing awaits a spread.
		{
			"an async call as the default export",
			"async function settings() { return { reactCompiler: true }; }\nexport default settings();\n",
			nil, on, "",
		},
		{
			"an async call another function returns to Next",
			"async function settings() { return { reactCompiler: true }; }\nexport default () => settings();\n",
			nil, on, "",
		},
		{
			"an async call an async function returns",
			"async function inner() { return { reactCompiler: true }; }\n" +
				"async function settings() { return inner(); }\nexport default settings();\n",
			nil, on, "",
		},
		{
			"an async call in a spread",
			"async function settings() { return { reactCompiler: true }; }\nexport default { ...settings() };\n",
			nil, open, "is the promise of an async function at next.config.ts:2, which nothing awaits there",
		},
		{
			"an async call in a spread a function returns",
			"async function inner() { return { reactCompiler: true }; }\nexport default () => ({ ...inner() });\n",
			nil, open, "is the promise of an async function at next.config.ts:2",
		},
		{
			"an async call as experimental",
			"async function experiments() { return { reactCompiler: true }; }\n" +
				"export default { experimental: experiments() };\n",
			nil, open, "is the promise of an async function at next.config.ts:2",
		},
		{
			"an async call held by a const and spread",
			"async function settings() { return { reactCompiler: true }; }\nconst held = settings();\n" +
				"export default { ...held };\n",
			nil, open, "is the promise of an async function at next.config.ts:2",
		},

		// A function nothing calls holds none of the keys it would return.
		{
			"a function spread and not called",
			"function settings() { return { reactCompiler: true }; }\nexport default { ...settings };\n",
			nil, open, "is a function at next.config.ts:1, which nothing calls there",
		},
		{
			"a function that returns another",
			"export default () => () => ({ reactCompiler: true });\n",
			nil, open, "is a function at next.config.ts:1, which nothing calls there",
		},

		// One return, the body's last statement, or nothing is settled.
		{
			"a loop before the return",
			"declare const names: string[];\nexport default () => {\n    for (const name of names) {\n" +
				"        if (name === '') { throw new Error('empty'); }\n    }\n" +
				"    return { reactCompiler: true };\n};\n",
			nil, on, "next.config.ts:6",
		},
		{
			"a return of an inner function's before the return",
			"export default () => {\n    const name = [''].map((part) => { return part; });\n" +
				"    return { reactCompiler: true, name };\n};\n",
			nil, on, "next.config.ts:3",
		},
		{
			"a second return",
			"export default (phase: string) => {\n    if (phase === 'export') { return { reactCompiler: false }; }\n" +
				"    return { reactCompiler: true };\n};\n",
			nil, open, "comes from a function that returns in more than one place, the second at next.config.ts:3",
		},
		{
			"a return inside a condition",
			"// @ts-ignore\nexport default (phase: string) => {\n" +
				"    if (phase === 'export') { return { reactCompiler: true }; }\n};\n",
			nil, open, "whose return at next.config.ts:3 is not its last statement",
		},
		{
			"a return inside a loop",
			"declare const phases: string[];\n// @ts-ignore\nexport default () => {\n" +
				"    for (const phase of phases) { return { reactCompiler: true }; }\n};\n",
			nil, open, "whose return at next.config.ts:4 is not its last statement",
		},
		{
			"a return inside a try",
			"// @ts-ignore\nexport default () => {\n    try { return { reactCompiler: true }; } catch {}\n};\n",
			nil, open, "whose return at next.config.ts:3 is not its last statement",
		},
		{
			"a return with a finally's after it",
			"export default () => {\n    try { return { reactCompiler: true }; }\n" +
				"    finally { return { reactCompiler: false }; }\n};\n",
			nil, open, "returns in more than one place, the second at next.config.ts:3",
		},
		{
			"no return", "export default () => {};\n",
			nil, open, "comes from a function that returns nothing at next.config.ts:1",
		},
		{
			"a return of nothing", "export default () => {\n    return;\n};\n",
			nil, open, "comes from a function that returns nothing at next.config.ts:2",
		},
		{
			"a generator", "export default function* () { return { reactCompiler: true }; }\n",
			nil, open, "comes from a generator at next.config.ts:1",
		},
		{
			"a generator expression, called", "export default (function* () { return { reactCompiler: true }; })();\n",
			nil, open, "comes from a generator at next.config.ts:1",
		},
		{
			"a condition returned",
			"export default (phase: string) =>\n" +
				"    (phase === 'export' ? { reactCompiler: false } : { reactCompiler: true });\n",
			nil, open, "is computed at next.config.ts:2",
		},
		{
			"a class", "export default class { reactCompiler = true; }\n",
			nil, open, "is a class",
		},
		{
			"a function given another value",
			"// @ts-nocheck\nfunction settings() { return { reactCompiler: true }; }\nsettings = () => ({});\n" +
				"export default settings;\n",
			nil, open, "is changed or handed to a call at next.config.ts:3",
		},
		{
			"a function declared twice",
			"// @ts-nocheck\nfunction settings() { return { reactCompiler: true }; }\n" +
				"function settings() { return { reactCompiler: false }; }\nexport default settings;\n",
			nil, open, "settings is a function declared twice, the second time at next.config.ts:3",
		},
		{
			"a function whose name a var takes",
			"// @ts-nocheck\nfunction settings() { return { reactCompiler: true }; }\nvar settings = () => ({});\n" +
				"export default settings;\n",
			nil, open, "settings is a let or var at next.config.ts:3",
		},

		// A function that leads back to itself.
		{
			"a function that calls itself",
			"export default function settings(): object {\n    return settings();\n}\n",
			nil, open, "follows too many names and calls to read, as one that leads back to itself does, at next",
		},
		{
			"two functions that call each other",
			"function first(): object { return second(); }\nfunction second(): object { return first(); }\n" +
				"export default first;\n",
			nil, open, "as one that leads back to itself does, at next.config.ts:",
		},
		{
			"a function that spreads its own call",
			"export default function settings(): object {\n    return { ...settings(), reactCompiler: true };\n}\n",
			nil, open, "as one that leads back to itself does, at next.config.ts:2",
		},
		{
			"two consts that call each other",
			"// @ts-nocheck\nconst first = second;\nconst second = first;\nexport default first();\n",
			nil, open, "as one that leads back to itself does, at next.config.ts:",
		},

		// A name inside the function is the function's own where it declares one.
		{
			"a const of the function's",
			"export default () => {\n    const settings = { reactCompiler: true };\n    return settings;\n};\n",
			nil, on, "next.config.ts:2",
		},
		{
			"a const of the function's over the module's",
			"const settings = { reactCompiler: true };\nexport const kept = { ...settings };\n" +
				"export default () => {\n    const settings = { reactCompiler: false };\n    return settings;\n};\n",
			nil, off, "next.config.ts:4",
		},
		{
			"a const setting of the function's over the module's",
			"const on = true;\nexport const kept = on;\nexport default () => {\n    const on = false;\n" +
				"    return { reactCompiler: on };\n};\n",
			nil, off, "next.config.ts:4",
		},
		{
			"the module's const",
			"const settings = { reactCompiler: true };\nexport default () => settings;\n",
			nil, on, "next.config.ts:1",
		},
		{
			"a parameter over the module's const",
			"const settings = { reactCompiler: true };\nexport const kept = { ...settings };\n" +
				"export default (settings: object) => settings;\n",
			nil, open, "settings is declared inside a function at next.config.ts:3",
		},
		{
			"a parameter over the module's const, in shorthand",
			"const reactCompiler = true;\nexport const kept = reactCompiler;\n" +
				"export default (reactCompiler: boolean) => ({ reactCompiler });\n",
			nil, open, "reactCompiler is declared inside a function at next.config.ts:3",
		},
		{
			"a destructured parameter over the module's const",
			"const settings = { reactCompiler: true };\nexport const kept = { ...settings };\n" +
				"export default (phase: string, { settings }: { settings: object }) => settings;\n",
			nil, open, "settings is declared inside a function at next.config.ts:3",
		},
		{
			"a destructured const over the module's",
			"const settings = { reactCompiler: true };\ndeclare const all: { settings: object };\n" +
				"export const kept = { ...settings };\n" +
				"export default () => {\n    const { settings } = all;\n    return settings;\n};\n",
			nil, open, "settings is declared inside a function at next.config.ts:5",
		},
		{
			"a let of the function's over the module's const",
			"const settings = { reactCompiler: true };\nexport const kept = { ...settings };\n" +
				"export default () => {\n    let settings = { reactCompiler: true };\n    return settings;\n};\n",
			nil, open, "settings is declared inside a function at next.config.ts:4",
		},
		{
			"a var inside a block over the module's const",
			"const settings = { reactCompiler: true };\nexport const kept = { ...settings };\n" +
				"export default (phase: string) => {\n    if (phase) { var settings = { reactCompiler: false }; }\n" +
				"    // @ts-ignore\n    return settings;\n};\n",
			nil, open, "settings is declared inside a function at next.config.ts:4",
		},
		{
			"an inner function over the module's",
			"function settings() { return { reactCompiler: true }; }\nexport const kept = { ...settings() };\n" +
				"export default () => {\n    function settings() { return {}; }\n    return settings();\n};\n",
			nil, open, "settings is declared inside a function at next.config.ts:4",
		},
		{
			"an expression's own name over the module's",
			"const settings = { reactCompiler: true };\nexport const kept = { ...settings };\n" +
				"export default (function settings(): object { return { ...settings }; });\n",
			nil, open, "settings is declared inside a function at next.config.ts:3",
		},
		{
			"a type of the function's beside the module's const",
			"const settings = { reactCompiler: true };\nexport default () => {\n" +
				"    type settings = { reactCompiler: boolean };\n    return { ...settings } as settings;\n};\n",
			nil, on, "next.config.ts:1",
		},
		{
			"a const inside a block, beside the module's",
			"const settings = { reactCompiler: true };\nexport default () => {\n" +
				"    { const settings = { reactCompiler: false }; void settings; }\n" +
				"    return { ...settings, on: true };\n};\n",
			nil, open, "settings is handed on at next.config.ts:3",
		},

		// A parameter may hold experimental.reactCompiler, which Next moves over the key.
		{
			"a parameter spread before the key",
			"export default (base: object) => ({ ...base, reactCompiler: true });\n",
			nil, open, "base is declared inside a function at next.config.ts:1",
		},
		{
			"a parameter spread after the key",
			"export default (base: object) => ({ reactCompiler: true, ...base });\n",
			nil, open, "base is declared inside a function at next.config.ts:1",
		},
		{
			"an argument a function hands back",
			"function made(settings: object) { return settings; }\nexport default made({ reactCompiler: true });\n",
			nil, open, "settings is declared inside a function at next.config.ts:1",
		},

		// An object changed, or handed on to where it could be.
		{
			"a module's object changed elsewhere in its file",
			"const settings = { reactCompiler: true };\n" +
				"export function change() { settings.reactCompiler = false; }\nexport default () => settings;\n",
			nil, open, "is changed or handed to a call at next.config.ts:2",
		},
		{
			"a const of the function's, changed",
			"export default () => {\n    const settings = { reactCompiler: true };\n" +
				"    settings.reactCompiler = false;\n    return settings;\n};\n",
			nil, open, "is changed or handed to a call at next.config.ts:3",
		},
		{
			"a const of the function's, handed to a call",
			"export default () => {\n    const settings = { reactCompiler: true };\n" +
				"    Object.assign(settings, {});\n    return settings;\n};\n",
			nil, open, "is changed or handed to a call at next.config.ts:3",
		},
		{
			"a const of the function's, changed under another name",
			"export default () => {\n    const settings = { reactCompiler: true };\n    const other = settings;\n" +
				"    other.reactCompiler = false;\n    return settings;\n};\n",
			nil, open, "settings is handed on at next.config.ts:3",
		},
		{
			"a const of the function's, handed on in shorthand",
			"export default () => {\n    const settings = { reactCompiler: true };\n    const other = { settings };\n" +
				"    other.settings.reactCompiler = false;\n    return settings;\n};\n",
			nil, open, "settings is handed on at next.config.ts:3",
		},
		{
			"a member of a const of the function's, changed under another name",
			"export default () => {\n    const settings = { experimental: { reactCompiler: true } };\n" +
				"    const other = settings.experimental;\n    other.reactCompiler = false;\n" +
				"    return settings;\n};\n",
			nil, open, "settings is handed on at next.config.ts:3",
		},
		{
			"the module's object, changed under a function's name for it",
			"const settings = { reactCompiler: true };\nexport default () => {\n    const other = settings;\n" +
				"    other.reactCompiler = false;\n    return settings;\n};\n",
			nil, open, "settings is handed on at next.config.ts:3",
		},
		{
			"a const changed under another name inside the return",
			"export default () => {\n    const settings = { reactCompiler: true };\n    return {\n" +
				"        name: (() => { const other = settings; other.reactCompiler = false; })(),\n" +
				"        ...settings,\n    };\n};\n",
			nil, open, "settings is handed on at next.config.ts:4",
		},
		{
			"a const read twice in the return",
			"export default () => {\n    const settings = { images: { a: 1 }, reactCompiler: true };\n" +
				"    return { ...settings, images: { ...settings.images, b: 2 } };\n};\n",
			nil, on, "next.config.ts:2",
		},
		{
			"a const spread into the const returned",
			"export default () => {\n    const base = { reactCompiler: true };\n" +
				"    const settings = { ...base, images: {} };\n    return settings;\n};\n",
			nil, on, "next.config.ts:2",
		},
		{
			"another key named as the const is",
			"export default () => {\n    const settings = { reactCompiler: true };\n" +
				"    const other = { settings: 1 };\n    void other.settings;\n    return settings;\n};\n",
			nil, on, "next.config.ts:2",
		},
		{
			"a const setting read elsewhere",
			"export default () => {\n    const on = true;\n    const name = on ? 'on' : 'off';\n" +
				"    return { reactCompiler: on, name };\n};\n",
			nil, on, "next.config.ts:2",
		},
		{
			"a const function handed on",
			"export default () => {\n    const made = () => ({ reactCompiler: true });\n    const other = made;\n" +
				"    void other;\n    return made();\n};\n",
			nil, on, "next.config.ts:2",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			got, _ := compilerProbe(test, compilerFiles(testCase.configuration, testCase.edits), compilerPage)
			if got.State != testCase.want {
				test.Errorf("read %v, want %s", got, testCase.want)
			}
			if !strings.Contains(got.Reason, testCase.wantReason) {
				test.Errorf("the reason %q does not say %q", got.Reason, testCase.wantReason)
			}
		})
	}
}

// A CommonJS next.config.js may assign the function Next calls.
func TestReactCompilerReadsAFunctionAssignedToModuleExports(test *testing.T) {
	test.Parallel()
	got, _ := compilerProbe(test, map[string]string{
		"tsconfig.json":  compilerJavaScriptTsconfig,
		compilerPage:     compilerPageSource,
		"next.config.js": "module.exports = async (phase) => {\n    return { reactCompiler: true };\n};\n",
	}, compilerPage)
	if got.State != ReactCompilerOn || !strings.Contains(got.Reason, "next.config.js:2") {
		test.Errorf("read %v, want On from next.config.js:2", got)
	}
}

// An edit inside the function a next.config only names moves the fingerprint, so every file is judged again.
func TestReactCompilerFingerprintFollowsAFunctionsBody(test *testing.T) {
	test.Parallel()
	read := func(shared string) (ReactCompiler, [32]byte) {
		return compilerProbe(test, compilerFiles(calledConfiguration,
			map[string]string{sharedConfigurationFile: shared}), compilerPage)
	}
	_, before := read(functionConfiguration)
	edited, after := read(strings.Replace(functionConfiguration, "agentUpgrade: false", "agentUpgrade: true", 1))
	if edited.State != ReactCompilerOn {
		test.Fatalf("read %v after an edit that leaves the setting alone", edited)
	}
	if before == after {
		test.Error("an edit inside the function left the fingerprint unchanged, so a file's verdict would replay")
	}
}
