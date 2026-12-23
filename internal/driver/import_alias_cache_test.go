//go:build cohere_rules

package driver

import "testing"

// nexus/import-require-path-alias writes an alias only where the tsconfig's `paths` lead it to the file the import
// names, and no other file of the project declares a module by that name. Neither is in the file judged, so a warm run
// after a change to either has to find it out and say what a cold one says.
func TestAnAliasMovesTheFixThatWritesIt(test *testing.T) {
	test.Parallel()
	const ruleName = "nexus/import-require-path-alias"
	const elsewhere = "so map it there before"
	const rootDirs = "`rootDirs` can lead a relative import to another folder"
	const declared = "answers before any file does"
	configurationWith := func(options string) string {
		return settingsKeyTypeScript(options, `"library","other","source"`)
	}
	const mapped = `"paths":{"@library/*":["./library/*"]},`

	fixture := newRunCacheFixture(test)
	// The alias is written out, so the import is reported whatever the tsconfig says.
	fixture.write("Cohere.ts",
		settingsKeyRule(ruleName, `{"aliases":[{"directory":"library","alias":"@library"}]}`, ""))
	fixture.write("tsconfig.json", configurationWith(mapped))
	fixture.write("library/Thing.ts", settingsKeyThing)
	fixture.write("other/Thing.ts", settingsKeyThing)
	fixture.write("source/names.d.ts", "declare const nothing: string;\n")
	fixture.write("source/deep/Use.ts", settingsKeyUses)
	fixture.commit()
	ruleSettingsCacheRecord(fixture)

	writing := func(name string, contents string) func(fixture *runCacheFixture) {
		return func(fixture *runCacheFixture) { fixture.write(name, contents) }
	}
	requireImportNameVerdicts(fixture, ruleName, []string{elsewhere, rootDirs, declared}, []importNameCacheStep{
		{"recording with the alias mapped", func(*runCacheFixture) {
			// Nothing has changed yet.
		}, ""},
		{"a pattern that sends the name elsewhere", writing("tsconfig.json", configurationWith(
			`"paths":{"@library/*":["./library/*"],"@library/Thing":["./other/Thing"]},`)), elsewhere},
		{"mapping the alias no more", writing("tsconfig.json", configurationWith("")), elsewhere},
		{"mapping it again", writing("tsconfig.json", configurationWith(mapped)), ""},
		{"declaring a module of the name", writing("source/names.d.ts",
			"declare module '@library/Thing' {\n    export const Thing: 1;\n}\n"), declared},
		{"declaring it no more", writing("source/names.d.ts", "declare const nothing: string;\n"), ""},
		{"adding rootDirs", writing("tsconfig.json",
			configurationWith(mapped+`"rootDirs":[".","./other"],`)), rootDirs},
	})
}
