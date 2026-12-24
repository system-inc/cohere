//go:build cohere_rules

package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A `tests` folder holding a page of the program is a route Next serves, so its files are judged as product. Without a
// page it is a tests folder, whose files may hold several components. A page the tsconfig doesn't name is in the
// program only while something imports it. So a fix that drops its last import changes the verdict on the files beside
// it, though their own bytes and types stay as they were, and the findings an earlier run saved of them no longer hold.
// The run that makes the fix says what it says with no cache.
func TestAFixThatTakesAPageOutOfTheProgramLeavesNoVerdictThatRestedOnIt(test *testing.T) {
	test.Parallel()
	const severalComponents = "react/no-multi-comp"
	importing := map[string]string{
		"Entry.ts": "import { page } from './app/tests/page';\n\nexport const entry = 1;\n",
	}
	root := writeGuardedProject(test, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
			`"moduleResolution":"bundler","lib":["ES2021"],"types":[],"jsx":"preserve"},` +
			`"include":["*.ts","app/tests/Cards.tsx"],"exclude":["Cohere.ts"]}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{"` + severalComponents + `":"error",` +
			`"@typescript-eslint/no-unused-vars":["error",{"enableAutofixRemoval":{"imports":true}}]}}`),
		"Entry.ts": importing["Entry.ts"],
		"Elements.d.ts": "declare namespace JSX {\n    interface Element {\n        kind: string;\n    }\n" +
			"    interface IntrinsicElements {\n        div: object;\n    }\n}\n",
		"app/tests/page.ts": "export function page(): number {\n    return 1;\n}\n",
		"app/tests/Cards.tsx": "export function First(): JSX.Element {\n    return <div />;\n}\n\n" +
			"export function Second(): JSX.Element {\n    return <div />;\n}\n",
	})
	// The first run formats the settings and the tsconfig, whose bytes findings are recorded under too, so nothing but
	// the import moves after it.
	runInProcess(test, root, nil)
	writeTree(test, root, importing)
	settled := treeForTest(test, root)

	served, _ := runInProcess(test, root, nil, "--no-fix", "--json")
	if !strings.Contains(ruleSettingsCacheFindings(served), severalComponents) {
		test.Fatalf("beside a page the components are no finding, so no verdict can go stale:\n%s", served)
	}
	if findingsOnRecord(test, root)["findings.gob"] == "" {
		test.Fatal("the cache holds no findings, so nothing is replayed")
	}

	cached, cachedExit := runInProcess(test, root, nil, "--json")
	cachedTree := treeForTest(test, root)
	writeTree(test, root, settled)
	cold, coldExit := runInProcess(test, root, nil, "--json", "--no-cache")

	changed := changedBetween(settled, cachedTree)
	if len(changed) != 1 || changed["Entry.ts"] == "" || strings.Contains(changed["Entry.ts"], "import") {
		test.Fatalf("the run changed %v, want Entry.ts alone, without its import", changed)
	}
	if strings.Contains(ruleSettingsCacheFindings(cold), severalComponents) {
		test.Fatalf("with the page gone the components are still a finding, so this proves nothing:\n%s", cold)
	}
	if ruleSettingsCacheFindings(cached) != ruleSettingsCacheFindings(cold) || cachedExit != coldExit {
		test.Errorf("the run exits %d and finds\n%s\nwith no cache it exits %d and finds\n%s", cachedExit,
			ruleSettingsCacheFindings(cached), coldExit, ruleSettingsCacheFindings(cold))
	}
}
