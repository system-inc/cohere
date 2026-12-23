//go:build cohere_rules

package driver

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// settingsKeyRow is a rule with a program fingerprint, a project, and an edit to what its verdict reads through the
// run's own findings key rather than through that fingerprint: a settings file, the tsconfig chain, or which files Next
// serves.
type settingsKeyRow struct {
	rule string
	data string
	// settings is the project's settings object, and files the rest of it beside the fixture's own.
	settings string
	files    map[string]string
	// judged is the file whose findings the edit moves, by path from the root, and reported whether the rule reports it
	// once the edit is made: it does on exactly one side.
	judged   string
	reported bool
	// edited names what the edit writes, with its text.
	edited map[string]string
}

// settingsKeyTypeScript is a tsconfig over include, with whatever options says beside the fixture's own.
func settingsKeyTypeScript(options string, include string) string {
	return `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` + options +
		`"moduleResolution":"bundler","jsx":"preserve","types":[],"moduleDetection":"force","incremental":true,` +
		`"tsBuildInfoFile":".cache/ts/tsconfig.tsbuildinfo"},"include":[` + include + `]}`
}

// settingsKeyRule is a settings object turning ruleName on with option, its JSON, or none, and more settings beside it.
func settingsKeyRule(ruleName string, option string, more string) string {
	setting := `"error"`
	if option != "" {
		setting = `["error",` + option + `]`
	}
	return settingsKeyRules(map[string]string{ruleName: setting}, more)
}

// settingsKeyRules is a settings object with the rules in on as it writes them and every other rule with a program
// fingerprint off, and more settings beside them. A file's derived rules share one key, so another of them left on
// could move it and hide a miss. The object names a set, since one naming none takes the sets a run detects.
func settingsKeyRules(on map[string]string, more string) string {
	rules := maps.Clone(on)
	for _, entry := range registry.All() {
		if _, isOn := on[entry.Name]; entry.HasProgramFingerprint && !isOn {
			rules[entry.Name] = `"off"`
		}
	}
	written := make([]string, 0, len(rules))
	for _, name := range slices.Sorted(maps.Keys(rules)) {
		written = append(written, `"`+name+`":`+rules[name])
	}
	return settings_fixture.CohereTypeScript(`{"extends":["cohere:typescript"],"plugins":["@next"],` + more +
		`"rules":{` + strings.Join(written, ",") + `}}`)
}

const (
	settingsKeySource  = `"source"`
	settingsKeyServed  = `"app","libraries","source"`
	settingsKeyNexus   = `"paths":{"@nexus/*":["./libraries/nexus/*"],"@structure/*":["./libraries/structure/*"]},`
	settingsKeyJsx     = "declare namespace JSX {\n    interface IntrinsicElements {\n        [elementName: string]: unknown;\n    }\n}\n"
	settingsKeyPage    = "export default function Page() {\n    return null;\n}\n"
	settingsKeyThing   = "export const Thing = 1;\n"
	settingsKeyUses    = "import { Thing } from '../../library/Thing';\nexport const Use = Thing;\n"
	settingsKeySchemas = "libraries/nexus/source/schema/"
	settingsKeyExtends = `{"extends":"./configuration/tsconfig.base.json","include":["library","source"]}`
)

// settingsKeyRows are the rows whose data no program fingerprint holds.
var settingsKeyRows = []settingsKeyRow{
	{
		rule:     "nexus/consistency-require-schema-field-by-reference",
		data:     "a page that makes a tests folder one Next serves",
		settings: settingsKeyRule("nexus/consistency-require-schema-field-by-reference", "", ""),
		files: map[string]string{
			"tsconfig.json": settingsKeyTypeScript(settingsKeyNexus, settingsKeyServed),
			settingsKeySchemas + "SchemaInterface.ts": "export interface SchemaInterface<Output> {\n" +
				"    readonly kind: string;\n    of?: Output;\n}\n",
			settingsKeySchemas + "Schema.ts": "export class StringSchema {\n    readonly kind = 'String';\n}\n" +
				"export function string(): StringSchema {\n    return new StringSchema();\n}\n" +
				"export function input<Fields>(fields: Fields): Fields {\n    return fields;\n}\n",
			"app/tests/Post.ts": "import { input, string } from '@nexus/source/schema/Schema';\n" +
				"export const CreatePost = input({ title: string() });\n",
		},
		judged:   "app/tests/Post.ts",
		reported: true,
		edited:   map[string]string{"app/tests/page.tsx": settingsKeyPage},
	},
	{
		rule:     "structure/localization-no-literal-text",
		data:     "a page that makes a tests folder one Next serves",
		settings: settingsKeyRule("structure/localization-no-literal-text", "", ""),
		files: map[string]string{
			"tsconfig.json":     settingsKeyTypeScript(settingsKeyNexus, settingsKeyServed),
			"source/jsx.d.ts":   settingsKeyJsx,
			"app/tests/Row.tsx": "export const Row = <h1>Welcome</h1>;\n",
			"libraries/structure/source/localization/hooks/useTranslations.ts": "export " +
				"function useTranslations(): unknown {\n    return {};\n}\n",
		},
		judged:   "app/tests/Row.tsx",
		reported: true,
		edited:   map[string]string{"app/tests/page.tsx": settingsKeyPage},
	},
	{
		rule:     "nexus/import-require-path-alias",
		data:     "the paths of a tsconfig the project's extends",
		settings: settingsKeyRule("nexus/import-require-path-alias", `{"aliasesFromTsconfigPaths":true}`, ""),
		files: map[string]string{
			"tsconfig.json":                    settingsKeyExtends,
			"configuration/tsconfig.base.json": strings.Replace(settingsKeyTypeScript("", ""), `,"include":[]`, "", 1),
			"library/Thing.ts":                 settingsKeyThing,
			"source/deep/Use.ts":               settingsKeyUses,
		},
		judged:   "source/deep/Use.ts",
		reported: true,
		edited: map[string]string{
			"configuration/tsconfig.base.json": strings.Replace(
				settingsKeyTypeScript(`"paths":{"@library/*":["../library/*"]},`, ""), `,"include":[]`, "", 1),
		},
	},
	{
		rule:     "nexus/import-require-path-alias",
		data:     "the aliases the option names",
		settings: settingsKeyRule("nexus/import-require-path-alias", `{"aliases":[]}`, ""),
		files: map[string]string{
			"tsconfig.json": settingsKeyTypeScript(`"paths":{"@library/*":["./library/*"]},`,
				`"library","source"`),
			"library/Thing.ts":   settingsKeyThing,
			"source/deep/Use.ts": settingsKeyUses,
		},
		judged:   "source/deep/Use.ts",
		reported: true,
		edited: map[string]string{"Cohere.ts": settingsKeyRule("nexus/import-require-path-alias",
			`{"aliases":[{"directory":"library","alias":"@library"}]}`, "")},
	},
	{
		rule:     "@next/next/no-html-link-for-pages",
		data:     "the pages folder the option names",
		settings: settingsKeyRule("@next/next/no-html-link-for-pages", `"other-pages"`, ""),
		files: map[string]string{
			"tsconfig.json":         settingsKeyTypeScript("", settingsKeySource),
			"source/jsx.d.ts":       settingsKeyJsx,
			"source/Navigation.tsx": "export const Navigation = () => <a href=\"/about\">About</a>;\n",
			"site-pages/about.tsx":  settingsKeyPage,
			"other-pages/home.tsx":  settingsKeyPage,
		},
		judged:   "source/Navigation.tsx",
		reported: true,
		edited: map[string]string{
			"Cohere.ts": settingsKeyRule("@next/next/no-html-link-for-pages", `"site-pages"`, ""),
		},
	},
	{
		rule:     "nexus/consistency-require-test-material-in-tests-folder",
		data:     "the kind of project the settings say it is",
		settings: settingsKeyRule("nexus/consistency-require-test-material-in-tests-folder", "", ""),
		files: map[string]string{
			"tsconfig.json":    settingsKeyTypeScript("", settingsKeySource),
			"source/Helper.ts": "export const Helper = 1;\n",
			"source/Run.ts":    "export const Run = 1;\n",
			"source/tests/Run.Test.ts": "import { Run } from '../Run';\nimport { Helper } from '../Helper';\n" +
				"export const Read = [Run, Helper];\n",
		},
		judged: "source/Helper.ts",
		edited: map[string]string{
			"Cohere.ts": settingsKeyRule("nexus/consistency-require-test-material-in-tests-folder", "",
				`"project":"Library",`),
		},
	},
	{
		rule:     "adamic/no-optional-widening",
		data:     "a rule it trusts turned off for another file",
		settings: settingsKeyGuards(""),
		files: map[string]string{
			"tsconfig.json":   settingsKeyTypeScript("", settingsKeySource),
			"source/Other.ts": settingsKeyThing,
			"source/Wide.ts": "const First = { inner: { a: 1 } } as const;\n" +
				"export const wide: { readonly a: number; readonly y?: number } = First.inner;\n",
		},
		judged:   "source/Wide.ts",
		reported: true,
		edited: map[string]string{"Cohere.ts": settingsKeyGuards(
			`"overrides":[{"files":["source/Other.ts"],"rules":{"adamic/invariant-mutable":"off"}}],`)},
	},
	{
		rule:     "adamic/no-optional-widening",
		data:     "a rule it trusts turned down to a warning for another file",
		settings: settingsKeyGuards(""),
		files: map[string]string{
			"tsconfig.json":   settingsKeyTypeScript("", settingsKeySource),
			"source/Other.ts": settingsKeyThing,
			"source/Wide.ts": "const First = { inner: { a: 1 } } as const;\n" +
				"export const wide: { readonly a: number; readonly y?: number } = First.inner;\n",
		},
		judged:   "source/Wide.ts",
		reported: true,
		edited: map[string]string{"Cohere.ts": settingsKeyGuards(
			`"overrides":[{"files":["source/Other.ts"],"rules":{"adamic/invariant-mutable":"warn"}}],`)},
	},
}

// settingsKeyGuards is a settings object with adamic/no-optional-widening and the rules it trusts an exact const under
// on, and more settings beside them.
func settingsKeyGuards(more string) string {
	return settingsKeyRules(map[string]string{
		"adamic/no-optional-widening": `"error"`,
		"adamic/no-hidden-key-write":  `"error"`,
		"adamic/invariant-mutable":    `"error"`,
	}, more)
}

// A rule with a program fingerprint can read what that fingerprint leaves to the run's findings key: its options, the
// tsconfig chain, the project's kind, the tests folders Next serves, and whether a rule it trusts is on for every file.
// An edit to each, with the judged file's bytes unchanged, moves its findings, and a warm run gives what a cold one
// does (#d7vh72f). The rows over a program fingerprint are fingerprintRows in the rules package, which walk under one
// key throughout and so can't hold these.
func TestAFingerprintedRuleRunsAgainWhenTheRunsKeyMoves(test *testing.T) {
	test.Parallel()
	for _, row := range settingsKeyRows {
		test.Run(row.rule+": "+row.data, func(test *testing.T) {
			test.Parallel()
			fixture := newRunCacheFixture(test)
			fixture.remove("source")
			files := maps.Clone(row.files)
			files["Cohere.ts"] = row.settings
			for name, text := range files {
				fixture.write(name, text)
			}
			fixture.commit()
			ruleSettingsCacheRecord(fixture)
			before, _ := fixture.run(true, "--no-fix", "--json")
			for name, text := range row.edited {
				fixture.write(name, text)
			}
			fixture.commit()
			warm, warmExit := fixture.run(true, "--no-fix", "--json")
			cold, coldExit := fixture.run(false, "--no-fix", "--json")

			reports := func(output string) bool {
				for finding := range strings.Lines(ruleSettingsCacheFindings(output)) {
					if strings.Contains(finding, "/"+row.judged+`"`) && strings.Contains(finding, `"`+row.rule+`"`) {
						return true
					}
				}
				return false
			}
			if reports(before) == row.reported || reports(cold) != row.reported {
				test.Fatalf("the rule reports %s before the edit: %t, and after it with no cache: %t; want %t then "+
					"%t, or the edit moves nothing\n--- before\n%s\n--- cold\n%s", row.judged, reports(before),
					reports(cold),
					!row.reported, row.reported, before, cold)
			}
			if ruleSettingsCacheFindings(warm) != ruleSettingsCacheFindings(cold) || warmExit != coldExit {
				test.Errorf("the warm run differs from a cold one (exit %d against %d):\n--- warm\n%s\n--- cold\n%s",
					warmExit, coldExit, warm, cold)
			}
		})
	}
}
