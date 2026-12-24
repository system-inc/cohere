package driver

import (
	"path/filepath"
	"strings"
	"testing"
)

// The settings files of these fixtures. retiredSettings names two rules cohere has retired in every place a file can,
// beside rules it has, and retiredTakenOut is it as a run that writes leaves it, formatted as a project that
// says nothing of formatting is.
const (
	retiredSettings = settingsHead +
		"    departures: {\n        'base/correctness-require-orm-column-declare': 'Not in this project.',\n    },\n" +
		"    overrides: [\n" +
		"        // The container's own files.\n" +
		"        { files: ['Tidy.ts'], rules: { 'base/boundary-no-global-container': 'off' } },\n" +
		"        { files: ['Tidy.ts'], rules: { 'no-var': 'error', 'base/boundary-no-global-container': 'off' } },\n" +
		"    ],\n" +
		"    reasons: {\n        'base/boundary-no-global-container': 'This project has its own.',\n    },\n" +
		"    rules: {\n        'base/boundary-no-global-container': 'off',\n" +
		"        'base/correctness-require-orm-column-declare': 'error',\n" +
		"        'no-var': 'error',\n    },\n" + settingsTail
	retiredTakenOut = "import type { CohereConfigurationInterface } " +
		"from \"@system-inc/cohere/CohereConfiguration\";\n\n" +
		"export default {\n  extends: \"./NexusCohere.jsonc\",\n" +
		"  overrides: [{ files: [\"Tidy.ts\"], rules: { \"no-var\": \"error\" } }],\n" +
		"  rules: {\n    \"no-var\": \"error\",\n  },\n" + settingsTail
	containerWords = "cohere no longer has base/boundary-no-global-container, so this says nothing: remove it. " +
		"It went because it judged tsyringe's global container, which Base no longer uses"
	columnWords = "cohere no longer has base/correctness-require-orm-column-declare, so this says nothing: remove " +
		"it. It went because TypeScript itself reports a decorated field that keeps its `declare`"
)

// retiredFindingsIn is every finding retiredSettings gives at path.
func retiredFindingsIn(path string) []string {
	return []string{
		path + ":10:40 " + containerWords,
		path + ":11:59 " + containerWords,
		path + ":17:9 " + containerWords,
		path + ":18:9 " + columnWords,
	}
}

// A project whose settings name a rule cohere has retired loads, at the root and in a submodule. The run says each
// place the rule is named, still checks everything else, and says the same on a replay. --fix takes every one out,
// with what is left formatted, and the run after it says nothing (#6j3ybeq).
func TestAProjectThatNamesARetiredRuleLoadsAndIsMended(test *testing.T) {
	test.Parallel()
	root := writeLibraryRepository(test, "{}", "", map[string]string{
		".gitignore":                ".cache/\n",
		"NexusCohere.jsonc":         `{"format":{"ignore":[]}}`,
		"Cohere.ts":                 retiredSettings,
		"Tidy.ts":                   "export const tidy = 1;\n",
		"Broken.ts":                 "export const broken: string = 1;\n",
		"library/NexusCohere.jsonc": `{"format":{"ignore":[]}}`,
		"library/Cohere.ts":         retiredSettings,
		"library/Tidy.ts":           "export const thing = 1;\n",
	})
	want := append(retiredFindingsIn("Cohere.ts"), retiredFindingsIn("library/Cohere.ts")...)
	for _, attempt := range []string{"cold", "again"} {
		output, code := runInProcess(test, root, nil, "--no-fix", "--json")
		requireSettingsFindingsAs(test, retiredRuleId, root, output, want...)
		if code != 1 || !strings.Contains(output, `"rule":"TS2322"`) {
			test.Errorf("%s: exit %d, want 1 with the type error beside them:\n%s", attempt, code, output)
		}
	}
	requireContents(test, filepath.Join(root, "Cohere.ts"), retiredSettings)

	writeTree(test, root, map[string]string{"Broken.ts": "export const mended = 1;\n"})
	fixed, fixedCode := runInProcess(test, root, nil, "--json")
	requireSettingsFindingsAs(test, retiredRuleId, root, fixed)
	requireContents(test, filepath.Join(root, "Cohere.ts"), retiredTakenOut)
	requireContents(test, filepath.Join(root, "library", "Cohere.ts"), retiredTakenOut)
	if fixedCode != 0 {
		test.Errorf("the run that takes them out exits %d, want 0:\n%s", fixedCode, fixed)
	}
	after, afterCode := runInProcess(test, root, nil, "--no-fix", "--json")
	requireSettingsFindingsAs(test, retiredRuleId, root, after)
	if afterCode != 0 {
		test.Errorf("the run after it exits %d, want 0:\n%s", afterCode, after)
	}
}

// A replay of a run that found a retired rule says so again.
func TestARetiredRuleComesBackOnAReplay(test *testing.T) {
	test.Parallel()
	root := writeSettingsRepository(test, "{}", map[string]string{
		".gitignore":    ".cache/\n",
		"tsconfig.json": dispatchTsconfig,
		"Cohere.ts":     retiredSettings,
		"Tidy.ts":       "export const tidy = 1;\n",
	})
	for _, isReplay := range []bool{false, true} {
		output, code := runInProcess(test, root, nil, "--no-fix", "--verbose")
		if isRunCacheReplay(output) != isReplay || code != 1 ||
			strings.Count(output, "[settings/retired-rule]") != len(retiredFindingsIn("Cohere.ts")) {
			test.Errorf("exit %d, want 1 and each place named, from a replay %t:\n%s", code, isReplay, output)
		}
	}
}

// A rule that goes by another name now is named at its line with the new one, and left for a person to write: taking
// the line out would drop what they said about it.
func TestARenamedRuleIsNamedAndLeftAsItIs(test *testing.T) {
	test.Parallel()
	const own = settingsHead + "    rules: {\n        'nexus/correctness-require-json-decode': 'error',\n    },\n" +
		settingsTail
	root := writeSettingsRepository(test, "{}", map[string]string{
		"tsconfig.json": dispatchTsconfig,
		"Cohere.ts":     own,
		"Tidy.ts":       "export const tidy = 1;\n",
	})
	for _, mode := range []string{"--no-fix", "--fix"} {
		output, code := runInProcess(test, root, nil, mode, "--no-format", "--json")
		requireSettingsFindingsAs(test, retiredRuleId, root, output, "Cohere.ts:6:9 "+
			"nexus/correctness-require-json-decode is nexus/correctness-no-raw-json now, since it judges "+
			"`JSON.stringify` as well: name that rule here, or remove this")
		if code != 1 {
			test.Errorf("%s exits %d, want 1:\n%s", mode, code, output)
		}
		requireContents(test, filepath.Join(root, "Cohere.ts"), own)
	}
}

// A JSON file between the project and its set is said to name one, at its place on the file's first line too, and is
// left for a person to mend, as one with a restated rule is. A file two chains hold is said once.
func TestARetiredRuleInAnotherFileIsSaidOnce(test *testing.T) {
	test.Parallel()
	const between = `{"rules":{"base/boundary-no-global-container":"error"}}`
	root := writeSettingsRepository(test, `{"extends":"./Between.json"}`, map[string]string{
		"tsconfig.json": dispatchTsconfig,
		"Between.json":  between,
		"Tidy.ts":       "export const tidy = 1;\n",
	})
	for _, mode := range []string{"--no-fix", "--fix"} {
		output, code := runInProcess(test, root, nil, mode, "--no-format", "--json")
		requireSettingsFindingsAs(test, retiredRuleId, root, output, "Between.json:1:11 "+containerWords)
		if code != 1 {
			test.Errorf("%s exits %d, want 1:\n%s", mode, code, output)
		}
		requireContents(test, filepath.Join(root, "Between.json"), between)
	}

	shared := writeLibraryRepository(test, `{"extends":"./library/Cohere.ts"}`, "", map[string]string{
		"Root.ts": "export const root = 1;\n",
		"library/Cohere.ts": settingsHead + "    rules: { 'base/boundary-no-global-container': 'error' },\n" +
			settingsTail,
		"library/Tidy.ts": "export const tidy = 1;\n",
	})
	output, _ := runInProcess(test, shared, nil, "--no-fix", "--no-format", "--json")
	requireSettingsFindingsAs(test, retiredRuleId, shared, output, "library/Cohere.ts:5:14 "+containerWords)
}

// A mistyped name is no retired rule, so it still refuses the settings, naming itself.
func TestAMistypedRuleIsStillRefused(test *testing.T) {
	test.Parallel()
	root := writeSettingsRepository(test, `{"rules":{"base/boundary-no-global-containr":"error"}}`, map[string]string{
		"tsconfig.json": dispatchTsconfig,
		"Tidy.ts":       "export const tidy = 1;\n",
	})
	output, code := runInProcess(test, root, nil, "--no-fix")
	if code == 0 || !strings.Contains(output, `"base/boundary-no-global-containr"`) ||
		!strings.Contains(output, "registers no rule by that name") {
		test.Errorf("exit %d, want the settings refused for the name:\n%s", code, output)
	}
}
