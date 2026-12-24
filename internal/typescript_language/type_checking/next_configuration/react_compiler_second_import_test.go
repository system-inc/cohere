package next_configuration

import (
	"strings"
	"testing"
)

// twoNames is a shared module that exports one object under three names, beside another object.
const twoNames = `
const settings = { reactCompiler: true };
export { settings, settings as again };
export const other = { reactCompiler: true };
export default settings;
`

// handingBack is a shared module whose function hands every caller the same object, beside one that makes its own.
const handingBack = `
const settings = { reactCompiler: true };
export function made() { return settings; }
export function fresh() { return { reactCompiler: true }; }
`

// aliasedTsconfig is compilerTsconfig with a path of its own for the shared folder.
var aliasedTsconfig = strings.Replace(compilerTsconfig, `"jsx": "preserve"`,
	`"jsx": "preserve", "paths": { "@shared/*": ["./libraries/structure/*"] }`, 1)

// secondImportFiles is a project whose shared configuration is shared, with more beside it.
func secondImportFiles(shared string, more map[string]string) map[string]string {
	files := map[string]string{sharedConfigurationFile: shared}
	for name, text := range more {
		files[name] = text
	}
	return files
}

const (
	fromShared  = " from './libraries/structure/NextConfiguration';\n"
	takesShared = "import { settings }" + fromShared
	givesShared = "export default settings;\n"
)

// changingFile is a file that gives the configuration a value of its own and changes the shared object as it loads.
const changingFile = takesShared + "settings.reactCompiler = false;\nexport const extra = { images: {} };\n"

// TestReactCompilerIsUndecidedWhereASecondImportCouldChangeIt: every import of one value holds the same one, so a
// change through any of them changes what Next reads. Each is Undecided and named, however the module is spelled and
// whichever of the files the configuration is read from holds it. Read past any of these, each configuration answers
// On, and Next may run with the compiler off.
func TestReactCompilerIsUndecidedWhereASecondImportCouldChangeIt(test *testing.T) {
	test.Parallel()
	const open = ReactCompilerUndecided
	shared := secondImportFiles(twoNames, nil)
	changed := " is a second import of what next.config is read from, and is changed or handed on at "
	loaded := "a file next.config is read from is loaded again at next.config.ts:"
	expectCompilerRows(test, []compilerRow{
		{
			"another name", "import { settings, again }" + fromShared + "again.reactCompiler = false;\n" + givesShared,
			shared, open, "again" + changed + "next.config.ts:2",
		},
		{
			"another name, handed on", "import { settings, again }" + fromShared +
				"const other = again;\nother.reactCompiler = false;\n" + givesShared,
			shared, open, "again" + changed + "next.config.ts:2",
		},
		{
			"another name, deleted from", "import { settings, again }" + fromShared +
				"// @ts-ignore\ndelete again.reactCompiler;\n" + givesShared,
			shared, open, "again" + changed + "next.config.ts:3",
		},
		{
			"the default", "import other, { settings }" + fromShared + "other.reactCompiler = false;\n" + givesShared,
			shared, open, "other" + changed + "next.config.ts:2",
		},
		{
			"another statement", takesShared + "import { settings as other }" + fromShared +
				"other.reactCompiler = false;\n" + givesShared,
			shared, open, "other" + changed + "next.config.ts:3",
		},
		{
			"another spelling", takesShared + "// @ts-ignore\n" +
				"import { settings as other } from './libraries/structure/NextConfiguration.ts';\n" +
				"other.reactCompiler = false;\n" + givesShared,
			shared, open, "other" + changed + "next.config.ts:4",
		},
		{
			"a path of the project's", takesShared +
				"import { settings as other } from '@shared/NextConfiguration';\n" +
				"other.reactCompiler = false;\n" + givesShared,
			secondImportFiles(twoNames, map[string]string{"tsconfig.json": aliasedTsconfig}), open,
			"other" + changed + "next.config.ts:3",
		},
		{
			"a file that exports it again", takesShared + "import { passed } from './Passing';\n" +
				"passed.reactCompiler = false;\n" + givesShared,
			secondImportFiles(twoNames, map[string]string{
				"Passing.ts": "export { settings as passed }" + fromShared,
			}), open, "passed" + changed + "next.config.ts:3",
		},
		{
			"the object a const names", "import { settings, base }" + fromShared + "base.reactCompiler = false;\n" +
				givesShared,
			secondImportFiles("export const base = { reactCompiler: true };\nexport const settings = base;\n", nil),
			open, "base" + changed + "next.config.ts:2",
		},
		{
			"an import beside a re-export", "import { again }" + fromShared + "again.reactCompiler = false;\n" +
				"export { settings as default }" + fromShared,
			shared, open, "again" + changed + "next.config.ts:2",
		},
		{
			"a namespace", takesShared + "import * as Shared" + fromShared +
				"Shared.settings.reactCompiler = false;\n" + givesShared,
			shared, open, "Shared.settings" + changed + "next.config.ts:3",
		},
		{
			"a namespace's member, handed on", takesShared + "import * as Shared" + fromShared +
				"const other = Shared.settings;\nother.reactCompiler = false;\n" + givesShared,
			shared, open, "Shared.settings" + changed + "next.config.ts:3",
		},
		{
			"a namespace's member, deleted from", takesShared + "import * as Shared" + fromShared +
				"// @ts-ignore\ndelete Shared.settings.reactCompiler;\n" + givesShared,
			shared, open, "Shared.settings" + changed + "next.config.ts:4",
		},
		{
			"a namespace, handed on", takesShared + "import * as Shared" + fromShared +
				"const all = Shared;\nall.settings.reactCompiler = false;\n" + givesShared,
			shared, open, "Shared" + changed + "next.config.ts:3",
		},
		{
			"a namespace read by a name", takesShared + "import * as Shared" + fromShared +
				"const key = 'settings';\nShared[key].reactCompiler = false;\n" + givesShared,
			shared, open, "Shared" + changed + "next.config.ts:4",
		},
		{
			"another file the configuration is read from", takesShared + "import { extra } from './Extra';\n" +
				"export default { ...settings, ...extra };\n",
			secondImportFiles(twoNames, map[string]string{"Extra.ts": changingFile}), open,
			"settings" + changed + "Extra.ts:2",
		},
		{
			"next.config itself, in another file", "import { extra } from './Extra';\n" +
				"export default { ...extra, reactCompiler: true };\n",
			map[string]string{"Extra.ts": "import settings from './next.config';\n" +
				"export const change = () => { settings.reactCompiler = false; };\n" +
				"export const extra = { images: {} };\n"},
			open, "settings" + changed + "Extra.ts:2",
		},
		{
			"an `import()`", takesShared +
				"void import('./libraries/structure/NextConfiguration').then((all) => {\n" +
				"    all.settings.reactCompiler = false;\n});\n" + givesShared,
			shared, open, loaded + "2",
		},
		{
			"a `require()`", takesShared + "// @ts-ignore\n" +
				"require('./libraries/structure/NextConfiguration').settings.reactCompiler = false;\n" + givesShared,
			shared, open, loaded + "3",
		},
		{
			"a `require()` with an extension", takesShared + "// @ts-ignore\n" +
				"require('./libraries/structure/NextConfiguration.js').settings.reactCompiler = false;\n" + givesShared,
			shared, open, loaded + "3",
		},
		{
			"a `require()` of a file with a dot in its name", "import { settings } from './Shared.settings';\n" +
				"// @ts-ignore\nrequire('./Shared.settings').settings.reactCompiler = false;\n" + givesShared,
			map[string]string{"Shared.settings.ts": twoNames}, open, loaded + "3",
		},
		{
			"a `require()` of a folder", "import { settings } from './shared';\n" +
				"// @ts-ignore\nrequire('./shared').settings.reactCompiler = false;\n" + givesShared,
			map[string]string{"shared/index.ts": twoNames}, open, loaded + "3",
		},
		{
			"an `import()` by a path of the project's", takesShared +
				"void import('@shared/NextConfiguration').then((all) => { all.settings.reactCompiler = false; });\n" +
				givesShared,
			secondImportFiles(twoNames, map[string]string{"tsconfig.json": aliasedTsconfig}), open, loaded + "2",
		},
		{
			"an `import ... = require()`", takesShared + "// @ts-ignore\n" +
				"import Shared = require('./libraries/structure/NextConfiguration');\n" +
				"Shared.settings.reactCompiler = false;\n" + givesShared,
			shared, open, loaded + "3",
		},
		{
			"a function", "import { made, made as other }" + fromShared + "other().reactCompiler = false;\n" +
				"export default made;\n",
			secondImportFiles(handingBack, nil), open, "settings comes from a function also used at next.config.ts:2",
		},
		{
			"a function a const holds, handed the module's object by a const",
			"import { made, made as other }" + fromShared + "other().reactCompiler = false;\nexport default made;\n",
			secondImportFiles("const base = { reactCompiler: true };\nconst settings = base;\n"+
				"export const made = () => settings;\n", nil), open,
			"settings comes from a function also used at next.config.ts:2",
		},
	})
}

// TestReactCompilerReadsOnPastAnImportThatChangesNothing: an import of another value, or one that keeps nothing of the
// one the reader followed, leaves the answer as it is.
func TestReactCompilerReadsOnPastAnImportThatChangesNothing(test *testing.T) {
	test.Parallel()
	const on = ReactCompilerOn
	shared := secondImportFiles(twoNames, nil)
	expectCompilerRows(test, []compilerRow{
		{
			"another object of the module's", "import { settings, other }" + fromShared +
				"other.reactCompiler = false;\n" + givesShared,
			shared, on, "NextConfiguration.ts:1",
		},
		{
			"another member of a namespace", takesShared + "import * as Shared" + fromShared +
				"Shared.other.reactCompiler = false;\n" + givesShared,
			shared, on, "",
		},
		{
			"a second import only read", "import { settings, again }" + fromShared +
				"export const on = again.reactCompiler;\n" + givesShared,
			shared, on, "",
		},
		{
			"a namespace only read", takesShared + "import * as Shared" + fromShared +
				"export const on = Shared.settings.reactCompiler;\nexport type Shape = typeof Shared;\n" + givesShared,
			shared, on, "",
		},
		{
			"a namespace of another module, handed on", takesShared + "import * as Other from './Other';\n" +
				"export const all = [Other];\n" + givesShared,
			secondImportFiles(twoNames, map[string]string{"Other.ts": "export const other = 1;\n"}), on, "",
		},
		{
			"two files that spread one object", takesShared + "import { extra } from './Extra';\n" +
				"export default { ...settings, ...extra };\n",
			secondImportFiles(twoNames, map[string]string{
				"Extra.ts": takesShared + "export const extra = { ...settings, images: {} };\n",
			}), on, "",
		},
		{
			"another module, loaded", takesShared + "void import('./Other');\n// @ts-ignore\nrequire('./Other');\n" +
				"void String('./libraries/structure/NextConfiguration');\n" +
				givesShared,
			secondImportFiles(twoNames, map[string]string{"Other.ts": "export const other = 1;\n"}), on, "",
		},
		{
			"a function that makes a new object, called twice", "import { fresh, fresh as other }" + fromShared +
				"other().reactCompiler = false;\nexport default fresh;\n",
			secondImportFiles(handingBack, nil), on, "",
		},
	})
}

// TestReactCompilerReadsPastAValueAnotherFileMadeOfTheSettings: a file the configuration isn't read from can hold the
// settings in a value of its own, a namespace it exports again or an object, and a change through that value isn't
// seen. The reader answers On for each, a limit ReactCompilerOf's file names among what it can't see.
func TestReactCompilerReadsPastAValueAnotherFileMadeOfTheSettings(test *testing.T) {
	test.Parallel()
	const on = ReactCompilerOn
	beside := func(text string) map[string]string {
		return secondImportFiles(twoNames, map[string]string{"Other.ts": text})
	}
	expectCompilerRows(test, []compilerRow{
		{
			"a namespace it exports again", takesShared + "import { shared } from './Other';\n" +
				"shared.settings.reactCompiler = false;\n" + givesShared,
			beside("export * as shared" + fromShared), on, "",
		},
		{
			"its own namespace, of all it exports again", takesShared + "import * as all from './Other';\n" +
				"declare function change(all: object): void;\nchange(all);\n" + givesShared,
			beside("export *" + fromShared), on, "",
		},
		{
			"an object of its own", takesShared + "import { all } from './Other';\n" +
				"all.settings.reactCompiler = false;\n" + givesShared,
			beside(takesShared + "export const all = { settings };\n"), on, "",
		},
	})
}

// An edit to a file next.config imports beside its settings moves the fingerprint, since the answer rests on which
// value that import names.
func TestReactCompilerFingerprintFollowsAnImportItCompared(test *testing.T) {
	test.Parallel()
	configuration := takesShared + "import { passed } from './Passing';\npassed.reactCompiler = false;\n" + givesShared
	read := func(passing string) (ReactCompiler, [32]byte) {
		return compilerProbe(test, compilerFiles(configuration,
			secondImportFiles(twoNames, map[string]string{"Passing.ts": passing})), compilerPage)
	}
	other, before := read("export const passed = { reactCompiler: true };\n")
	same, after := read("export { settings as passed }" + fromShared)
	if other.State != ReactCompilerOn || same.State != ReactCompilerUndecided {
		test.Fatalf("read %v, then %v, want On, then Undecided", other, same)
	}
	if before == after {
		test.Error("an edit that turns an import into the settings left the fingerprint unchanged")
	}
}
