package next_configuration

import "testing"

// commonJavaScript is a project whose next.config.js holds text, in place of a next.config.ts.
func commonJavaScript(text string) map[string]string {
	return map[string]string{"tsconfig.json": compilerJavaScriptTsconfig, "next.config.js": text}
}

// TestReactCompilerIsUndecidedWhereModuleExportsIsSetAgain: Node keeps the last value `module.exports` is given, with
// every change made to it, so a second assignment or a way to change it is Undecided and named. Read past any of
// these, each configuration answers On, and Next may run with the compiler off.
func TestReactCompilerIsUndecidedWhereModuleExportsIsSetAgain(test *testing.T) {
	test.Parallel()
	const open = ReactCompilerUndecided
	const first = "module.exports = { reactCompiler: true };\n"
	again := "`module.exports` is set or reached again at next.config.js:2"
	expectCompilerRows(test, []compilerRow{
		{"assigned twice", "", commonJavaScript(first + "module.exports = { reactCompiler: false };\n"), open, again},
		{"a member assigned", "", commonJavaScript(first + "module.exports.reactCompiler = false;\n"), open, again},
		{"a member deleted", "", commonJavaScript(first + "delete module.exports.reactCompiler;\n"), open, again},
		{
			"assigned in a condition", "",
			commonJavaScript(first + "if (process.env.CI) { module.exports = { reactCompiler: false }; }\n"),
			open, again,
		},
		{
			"a member assigned in a function", "",
			commonJavaScript(first + "setImmediate(() => { module.exports.reactCompiler = false; });\n"), open, again,
		},
		{
			"another name, by a string's key", "",
			commonJavaScript(first + "const settings = module['exports'];\nsettings.reactCompiler = false;\n"),
			open, again,
		},
		{"a name's key", "", commonJavaScript(first + "module[process.env.KEY] = {};\n"), open, again},
		{
			"another name, past parentheses", "",
			commonJavaScript(first + "const settings = (module).exports;\nsettings.reactCompiler = false;\n"),
			open, again,
		},
		{
			"handed to a call", "",
			commonJavaScript(first + "Object.assign(module.exports, { reactCompiler: false });\n"), open, again,
		},
		{
			"another name", "",
			commonJavaScript(first + "const settings = module.exports;\nsettings.reactCompiler = false;\n"),
			open, again,
		},
		{
			"another name for the module", "",
			commonJavaScript(first + "const self = module;\nself.exports.reactCompiler = false;\n"), open, again,
		},
		{
			"a copy of the module", "",
			commonJavaScript(first + "const copy = { ...module };\ncopy.exports.reactCompiler = false;\n"),
			open, again,
		},
		{
			"`exports` holding the same object", "",
			commonJavaScript("module.exports = exports;\nexports.reactCompiler = true;\n"), open,
			"`module.exports` is set or reached again at next.config.js:1",
		},
		{
			"`exports` set after an `export default`",
			"export default { reactCompiler: true };\n// @ts-ignore\nexports.default = {};\n", nil, open,
			"`module.exports` is set or reached again at next.config.ts:3",
		},
		{
			"a shared configuration that sets it again", "", map[string]string{
				"tsconfig.json": compilerJavaScriptTsconfig,
				"next.config.js": "import settings from './Shared.js';\n" +
					"export default { ...settings };\n",
				"Shared.js": first + "module.exports.reactCompiler = false;\n",
			}, open, "`module.exports` is set or reached again at Shared.js:2",
		},
	})
}

// TestReactCompilerReadsOneModuleExports: one assignment reads as it stands, whatever its value, and so does a file
// that reads `module.exports` and keeps nothing of it, or has another use for `module`.
func TestReactCompilerReadsOneModuleExports(test *testing.T) {
	test.Parallel()
	const on = ReactCompilerOn
	const first = "module.exports = { reactCompiler: true };\n"
	expectCompilerRows(test, []compilerRow{
		{"one assignment", "", commonJavaScript(first), on, "next.config.js:1"},
		{
			"one assignment of a const", "",
			commonJavaScript("const settings = { reactCompiler: true };\nmodule.exports = settings;\n"), on, "",
		},
		{
			"one assignment that says off", "", commonJavaScript("module.exports = { reactCompiler: false };\n"),
			ReactCompilerOff, "next.config.js:1",
		},
		{
			"reads that keep nothing", "",
			commonJavaScript(first + "const on = module.exports.reactCompiler;\nif (!module.exports) { throw on; }\n" +
				"const copy = { ...module.exports };\n"), on, "",
		},
		{
			"another member of `module`", "",
			commonJavaScript(first + "module.paths = [];\nconst name = module['id'];\n" +
				"if (require.main === module) { throw name; }\n"), on, "",
		},
		{
			"names a function declares", "",
			commonJavaScript("const names = ['a'].map((module) => [module]);\n" +
				"function read(exports) { exports.names = names; }\n" + first), on, "next.config.js:3",
		},
		{
			"a member and a key of the name", "",
			commonJavaScript("const rules = { module: 1, exports: [] };\n" +
				"const kept = [rules.module, rules.exports];\n" + first), on, "next.config.js:3",
		},
	})
}
