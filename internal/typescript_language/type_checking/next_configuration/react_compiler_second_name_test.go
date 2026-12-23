package next_configuration

import (
	"strings"
	"testing"
)

// compilerRow is a next.config, the files beside it, and what the reader answers.
type compilerRow struct {
	name          string
	configuration string
	edits         map[string]string
	want          ReactCompilerState
	wantReason    string
}

// expectCompilerRows reads each row's project and compares the answer and the reason it gives.
func expectCompilerRows(test *testing.T, rows []compilerRow) {
	test.Helper()
	for _, row := range rows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			got, _ := compilerProbe(test, compilerFiles(row.configuration, row.edits), compilerPage)
			if got.State != row.want {
				test.Errorf("read %v, want %s", got, row.want)
			}
			if !strings.Contains(got.Reason, row.wantReason) {
				test.Errorf("the reason %q does not say %q", got.Reason, row.wantReason)
			}
		})
	}
}

// plainSettings and nestedSettings are a module's configuration, whose `reactCompiler` can't be changed through a copy
// of the object in the first, and could be in the second.
const (
	plainSettings  = "const settings = { reactCompiler: true, folder: 'out', images: { sizes: [1] } };\n"
	nestedSettings = "const settings = { experimental: { reactCompiler: true } };\n"
)

// twoNames is a shared module that exports one object under two names, beside another object.
const twoNames = `
const settings = { reactCompiler: true };
export { settings, settings as again };
export const other = { reactCompiler: true };
export default settings;
`

// handingBack is a shared module whose function hands every caller the same object.
const handingBack = `
const settings = { reactCompiler: true };
export function made() { return settings; }
`

// serverConfiguration is a shared configuration with names of its own around it, read by key and listed in an error.
const serverConfiguration = `
declare const buildEnvironment: string | undefined;
declare const developmentOrigins: string | undefined;
const allowedDevOrigins = developmentOrigins?.split(',').filter(Boolean);
const serverModules: Readonly<Record<string, string>> = { Node: 'Node.ts', Worker: 'Worker.ts' };
const serverModule = serverModules[buildEnvironment ?? 'Node'];
if (serverModule === undefined) {
    throw new Error('one of ' + Object.keys(serverModules).join(', '));
}

export const NextConfiguration: Record<string, unknown> = {
    ...(allowedDevOrigins?.length ? { allowedDevOrigins } : {}),
    experimental: {
        agentUpgrade: false,
    },
    reactCompiler: true,
    turbopack: { resolveAlias: { environment: { default: serverModule } } },
};
`

// TestReactCompilerIsUndecidedWhereASecondNameCouldChangeIt: an object reached by another name could be changed through
// it, so the answer is Undecided and names the place. Read past any of these, each configuration answers On, and Next
// may run with the compiler off.
func TestReactCompilerIsUndecidedWhereASecondNameCouldChangeIt(test *testing.T) {
	test.Parallel()
	const open = ReactCompilerUndecided
	shared := map[string]string{sharedConfigurationFile: twoNames}
	from := " from './libraries/structure/NextConfiguration';\n"
	expectCompilerRows(test, []compilerRow{
		{
			"another const", plainSettings + "const other = settings;\nother.reactCompiler = false;\n" +
				"export default settings;\n",
			nil, open, "settings is handed on at next.config.ts:2",
		},
		{
			"another const for a member", nestedSettings + "const other = settings.experimental;\n" +
				"other.reactCompiler = false;\nexport default settings;\n",
			nil, open, "settings is handed on at next.config.ts:2",
		},
		{
			"another const for a member read by a string", nestedSettings +
				"const other = settings['experimental'];\nother.reactCompiler = false;\nexport default settings;\n",
			nil, open, "settings is handed on at next.config.ts:2",
		},
		{
			"another const for a member read by a name", nestedSettings + "const key = 'experimental';\n" +
				"const other = settings[key];\nother.reactCompiler = false;\nexport default settings;\n",
			nil, open, "settings is handed on at next.config.ts:3",
		},
		{
			"another const for the options", "const settings = { reactCompiler: { compilationMode: 'infer' } };\n" +
				"const other = settings.reactCompiler;\nother.compilationMode = 'annotation';\n" +
				"export default settings;\n",
			nil, open, "settings is handed on at next.config.ts:2",
		},
		{
			"another const for the sources", "const options = { sources: ['app/'] };\n" +
				"const other = options.sources;\nother.pop();\nexport default { reactCompiler: options };\n",
			nil, open, "options is handed on at next.config.ts:2",
		},
		{
			"another const for the environment",
			"const options = { environment: { enablePreserveExistingMemoizationGuarantees: true } };\n" +
				"const other = options.environment;\nother.enablePreserveExistingMemoizationGuarantees = false;\n" +
				"export default { reactCompiler: options };\n",
			nil, open, "options is handed on at next.config.ts:2",
		},
		{
			"another const for a member a spread holds", nestedSettings + "const all = { ...settings };\n" +
				"const other = all.experimental;\nother.reactCompiler = false;\nexport default all;\n",
			nil, open, "all is handed on at next.config.ts:3",
		},
		{
			"a copy of a spread", nestedSettings + "const all = { ...settings };\nconst other = { ...all };\n" +
				"other.experimental.reactCompiler = false;\nexport default all;\n",
			nil, open, "all is handed on at next.config.ts:3",
		},
		{
			"another const for a member that is a name", "const experimental = { reactCompiler: true };\n" +
				"const settings = { experimental };\nconst other = settings.experimental;\n" +
				"other.reactCompiler = false;\nexport default settings;\n",
			nil, open, "settings is handed on at next.config.ts:3",
		},
		{
			"another const for a member of a name for a name", nestedSettings + "const all = settings;\n" +
				"const other = all.experimental;\nother.reactCompiler = false;\nexport default all;\n",
			nil, open, "all is handed on at next.config.ts:3",
		},
		{
			"a fallback", plainSettings + "const other = settings ?? { reactCompiler: true };\n" +
				"other.reactCompiler = false;\nexport default settings;\n",
			nil, open, "settings is handed on at next.config.ts:2",
		},
		{
			"a default for a destructured name", plainSettings +
				"const { other = settings } = {} as { other?: typeof settings };\n" +
				"other.reactCompiler = false;\nexport default settings;\n",
			nil, open, "settings is handed on at next.config.ts:2",
		},
		{
			"a destructured member", nestedSettings + "const { experimental } = settings;\n" +
				"experimental.reactCompiler = false;\nexport default settings;\n",
			nil, open, "settings is handed on at next.config.ts:2",
		},
		{
			"another object's member", plainSettings + "const other = { settings };\n" +
				"other.settings.reactCompiler = false;\nexport default settings;\n",
			nil, open, "settings is handed on at next.config.ts:2",
		},
		{
			"a copy that shares a nested object", nestedSettings + "const other = { ...settings };\n" +
				"other.experimental.reactCompiler = false;\nexport default settings;\n",
			nil, open, "settings is handed on at next.config.ts:2",
		},
		{
			"a function's answer", plainSettings + "const other = () => settings;\nother().reactCompiler = false;\n" +
				"export default settings;\n",
			nil, open, "settings is handed on at next.config.ts:2",
		},
		{
			"a condition's answer", plainSettings + "const other = 1 > 0 ? settings : settings;\n" +
				"other.reactCompiler = false;\nexport default settings;\n",
			nil, open, "settings is handed on at next.config.ts:2",
		},
		{
			"a method's `this`", "const settings = {\n    reactCompiler: true,\n" +
				"    stop() { (this as { reactCompiler: boolean }).reactCompiler = false; },\n};\n" +
				"settings.stop();\nexport default settings;\n",
			nil, open, "settings is handed on at next.config.ts:5",
		},
		{
			"a tag's `this`", "const settings = {\n    reactCompiler: true,\n" +
				"    stop(text: object) { (this as { reactCompiler: boolean }).reactCompiler = false; },\n};\n" +
				"settings.stop``;\nexport default settings;\n",
			nil, open, "settings is handed on at next.config.ts:5",
		},
		{
			"a list of sources a method adds to", "const folders = ['app/'];\nfolders.pop();\n" +
				"export default { reactCompiler: { sources: folders } };\n",
			nil, open, "folders is handed on at next.config.ts:2",
		},
		{
			"a function that hands the module's object to two callers", plainSettings +
				"function made() { return settings; }\nconst other = made();\nother.reactCompiler = false;\n" +
				"export default made();\n",
			nil, open, "settings comes from a function also used at next.config.ts:3",
		},
		{
			"another const for a function that hands the module's object back", plainSettings +
				"function made() { return settings; }\nconst other = made;\nother().reactCompiler = false;\n" +
				"export default made();\n",
			nil, open, "settings comes from a function also used at next.config.ts:3",
		},
		{
			"the default export's function, called in its own file", plainSettings +
				"const other = made();\nother.reactCompiler = false;\n" +
				"export default function made() { return settings; }\n",
			nil, open, "settings comes from a function also used at next.config.ts:2",
		},
		{
			"a second import of the object", "import { settings, again }" + from + "again.reactCompiler = false;\n" +
				"export default settings;\n",
			shared, open, "settings is handed on at next.config.ts:1",
		},
		{
			"a default import of the object", "import other, { settings }" + from + "other.reactCompiler = false;\n" +
				"export default settings;\n",
			shared, open, "settings is handed on at next.config.ts:1",
		},
		{
			"a second import in a second statement", "import { settings }" + from +
				"import { settings as other }" + from + "other.reactCompiler = false;\nexport default settings;\n",
			shared, open, "settings is handed on at next.config.ts:2",
		},
		{
			"a namespace beside the import", "import { settings }" + from + "import * as Shared" + from +
				"Shared.settings.reactCompiler = false;\nexport default settings;\n",
			shared, open, "settings is handed on at next.config.ts:2",
		},
		{
			"an import beside a re-export", "import { again }" + from + "again.reactCompiler = false;\n" +
				"export { settings as default }" + from,
			shared, open, "settings is handed on at next.config.ts:1",
		},
		{
			"a function imported twice", "import { made, made as other }" + from +
				"other().reactCompiler = false;\nexport default made;\n",
			map[string]string{sharedConfigurationFile: handingBack}, open,
			"settings comes from a function also used at next.config.ts:1",
		},
	})
}

// TestReactCompilerReadsOnPastWhatChangesNothing: an export, a spread that shares no object the reader reads, and a
// read that keeps none leave the answer as it is, and so do the shapes a project and its shared configuration take.
func TestReactCompilerReadsOnPastWhatChangesNothing(test *testing.T) {
	test.Parallel()
	const on = ReactCompilerOn
	shared := map[string]string{sharedConfigurationFile: twoNames}
	from := " from './libraries/structure/NextConfiguration';\n"
	rest := "export default settings;\n"
	expectCompilerRows(test, []compilerRow{
		{
			"an export by name", plainSettings + "export { settings, settings as other };\n" + rest,
			nil, on, "next.config.ts:1",
		},
		{"an export as the default", plainSettings + "export { settings as default };\n", nil, on, ""},
		{
			"an export by name and as the default, imported by name", "import { NextConfiguration }" + from +
				"export default NextConfiguration;\n",
			map[string]string{sharedConfigurationFile: "export const NextConfiguration = { reactCompiler: true };\n" +
				"export default NextConfiguration;\n"}, on, "NextConfiguration.ts:1",
		},
		{"a spread", plainSettings + "export const other = { ...settings };\n" + rest, nil, on, ""},
		{
			"a spread of a member", nestedSettings + "export const other = { ...settings.experimental };\n" + rest,
			nil, on, "",
		},
		{"a read of the setting", plainSettings + "export const other = settings.reactCompiler;\n" + rest, nil, on, ""},
		{
			"a read of another key", plainSettings + "export const other = settings.images;\n" + rest,
			nil, on, "",
		},
		{
			"a read of a key it holds none of", plainSettings +
				"// @ts-ignore\nexport const other = settings.experimental;\n" + rest,
			nil, on, "",
		},
		{
			"a method of another key", plainSettings + "export const other = settings.images.sizes.concat(2);\n" + rest,
			nil, on, "",
		},
		{
			"a test of it", nestedSettings + "if (settings.experimental) { void 0; }\n" +
				"export const other = settings.experimental ? 1 : !settings.experimental;\n" +
				"export const kind = typeof settings.experimental;\n" +
				"export const same = settings.experimental === undefined || settings.experimental !== null;\n" + rest,
			nil, on, "",
		},
		{"its type", plainSettings + "export type Settings = typeof settings;\n" + rest, nil, on, ""},
		{
			"another binding's key of its name", plainSettings + "declare const all: { settings: number };\n" +
				"const { settings: other } = all;\nexport { other };\n" + rest,
			nil, on, "",
		},
		{
			"another import's export of its name", "import { settings as other }" + from +
				"const settings = { reactCompiler: true };\nother.reactCompiler = false;\n" + rest,
			shared, on, "next.config.ts:2",
		},
		{
			"a second import of another object", "import { settings, other }" + from +
				"other.reactCompiler = false;\n" + rest,
			shared, on, "NextConfiguration.ts:1",
		},
		{
			"a function that makes a new object for each caller",
			"function made() { return { reactCompiler: true }; }\nconst other = made();\n" +
				"other.reactCompiler = false;\nexport default made();\n",
			nil, on, "next.config.ts:1",
		},
		{
			"a const of a function called twice", "function made() {\n    const settings = { reactCompiler: true };\n" +
				"    return settings;\n}\nconst other = made();\nother.reactCompiler = false;\n" +
				"export default made();\n",
			nil, on, "next.config.ts:2",
		},
		{
			"a module's object of the function's name for its own", plainSettings +
				"export const other = () => settings;\nexport default () => {\n" +
				"    const settings = { reactCompiler: true };\n    return settings;\n};\n",
			nil, on, "next.config.ts:4",
		},
		{
			"a project that spreads its shared configuration", "import type { Shape } from './Shape';\n" +
				"import { NextConfiguration as SharedConfiguration }" + from +
				"export default {\n    ...SharedConfiguration,\n    serverExternalPackages: ['native-addon'],\n" +
				"} satisfies Shape;\n",
			map[string]string{sharedConfigurationFile: serverConfiguration,
				"Shape.ts": "export type Shape = Record<string, unknown>;\n"},
			on, "libraries/structure/NextConfiguration.ts:15",
		},
		{
			"a project that exports a shared function after a call", "import { nextConfiguration }" + from +
				"import { startServer } from './libraries/structure/Server';\nstartServer();\n" +
				"export default nextConfiguration;\n",
			map[string]string{sharedConfigurationFile: functionConfiguration,
				"libraries/structure/Server.ts": "export function startServer(): void {}\n"},
			on, "libraries/structure/NextConfiguration.ts:14",
		},
	})
}
