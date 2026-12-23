//go:build cohere_rules

package driver

import (
	"strings"
	"testing"
)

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

// nexus/import-require-path-alias reads which modules the project's files declare, and nothing else of them. So an edit
// to another file that declares no module by an alias's name runs the rule again on no file that replays, and one that
// does runs it again, which shows the count can move.
func TestAnEditThatDeclaresNoAliasRerunsTheAliasRuleNowhere(test *testing.T) {
	test.Parallel()
	const ruleName = "nexus/import-require-path-alias"
	const nothing = "declare const nothing: string;\n"
	const elsewhere = "declare module 'elsewhere' {\n    export const elsewhere: 1;\n}\n"

	fixture := newRunCacheFixture(test)
	fixture.write("Cohere.ts",
		settingsKeyRule(ruleName, `{"aliases":[{"directory":"library","alias":"@library"}]}`, ""))
	fixture.write("tsconfig.json",
		settingsKeyTypeScript(`"paths":{"@library/*":["./library/*"]},`, `"library","source"`))
	fixture.write("library/Thing.ts", settingsKeyThing)
	fixture.write("source/names.d.ts", nothing)
	fixture.write("source/deep/Use.ts", settingsKeyUses)
	fixture.commit()
	ruleSettingsCacheRecord(fixture)

	// Every other rule with a program fingerprint is off (settingsKeyRule), so these count this rule alone, over the
	// four files the edit leaves replaying.
	const nowhere = `"projectWideRules":{"replayed":4,"ranAgain":0}`
	const everywhere = `"projectWideRules":{"replayed":0,"ranAgain":4}`
	for _, step := range []struct {
		change string
		name   string
		text   string
		want   string
	}{
		{"a comment beside the declarations", "source/names.d.ts", "// A comment.\n" + nothing, nowhere},
		{"another declaration", "source/names.d.ts", nothing + "declare const more: string;\n", nowhere},
		{"a module declared by a name the paths don't match", "source/names.d.ts", nothing + elsewhere, nowhere},
		{"a comment in the file the import names", "library/Thing.ts",
			"// A comment.\n" + settingsKeyThing, nowhere},
		{"another export of the file the import names", "library/Thing.ts",
			settingsKeyThing + "export const More = 2;\n", nowhere},
		{"a module declared by the alias's name", "source/names.d.ts",
			"declare module '@library/Thing' {\n    export const Thing: 1;\n}\n", everywhere},
	} {
		fixture.write(step.name, step.text)
		if warm, _ := fixture.run(true, "--no-fix", "--json"); !strings.Contains(warm, step.want) {
			test.Errorf("after %s the summary doesn't say %s:\n%s", step.change, step.want, warm)
		}
		ruleSettingsCacheRecord(fixture)
	}
}
