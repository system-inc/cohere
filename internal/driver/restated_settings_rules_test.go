//go:build cohere_rules

package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A run that writes goes round until nothing is left to fix, and what it left alone is said once at the end. Settings
// above the project are still among it after a round that fixed something else, and settings in the project are mended
// once beside that fix (#mjh873q).
func TestSettingsAreMendedBesideAFixThatTakesAnotherRound(test *testing.T) {
	test.Parallel()
	const tsconfig = `{"compilerOptions": {"strict": true, "noEmit": true}, "include": ["*.ts"], ` +
		`"exclude": ["Cohere.ts"]}`
	files := map[string]string{
		"NexusCohere.jsonc": settingsBelow,
		"Cohere.ts":         restatingSettings,
		"tsconfig.json":     tsconfig,
		"Total.ts":          "export function total(): number {\n    let sum = 1;\n    return sum;\n}\n",
	}
	root := writeSettingsRepository(test, "{}", files)
	output, _ := runInProcess(test, root, nil, "--fix", "--no-format", "--json")
	requireSettingsFindings(test, root, output)
	requireContents(test, filepath.Join(root, "Cohere.ts"), restatesNothing)
	requireFixed(test, filepath.Join(root, "Total.ts"))

	above := writeSettingsRepository(test, "{}", map[string]string{
		"NexusCohere.jsonc": settingsBelow,
		"Cohere.ts":         restatingSettings,
		"app/tsconfig.json": tsconfig,
		"app/Total.ts":      files["Total.ts"],
	})
	left, code := runInProcess(test, filepath.Join(above, "app"), nil, "--fix", "--no-format", "--verbose")
	if code != 1 || !strings.Contains(left, "1 fix not applied") {
		test.Errorf("exit %d, want 1 and the fix it didn't apply named:\n%s", code, left)
	}
	requireContents(test, filepath.Join(above, "Cohere.ts"), restatingSettings)
	requireFixed(test, filepath.Join(above, "app", "Total.ts"))
}

// A person names a rule their set leaves out. The set turns it on for a while and off again, as one did, and --fix runs
// at each turn. Their row stands throughout, so the rule is still on for them at the end (#mjh873q).
func TestARuleAPersonNamedStaysOnWhateverItsSetDoes(test *testing.T) {
	test.Parallel()
	const own = settingsHead + "    rules: {\n        'no-debugger': 'error',\n    },\n" + settingsTail
	root := writeSettingsRepository(test, "{}", map[string]string{
		"tsconfig.json": dispatchTsconfig,
		"Cohere.ts":     own,
		"Stops.ts":      debuggedSource,
	})
	for _, turn := range []struct{ name, set string }{
		{"the set leaves it out", `{"format":{"ignore":[]},"rules":{}}`},
		{"the set turns it on", settingsBelow},
		{"the set turns it off again", `{"format":{"ignore":[]},"rules":{"no-debugger":"off"}}`},
	} {
		// --fix takes the statement out, so each turn puts it back.
		writeTree(test, root, map[string]string{"NexusCohere.jsonc": turn.set, "Stops.ts": debuggedSource})
		output, code := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json")
		requireSettingsFindings(test, root, output)
		if code != 1 || !strings.Contains(output, `"rule":"no-debugger"`) {
			test.Errorf("%s: exit %d, want 1 with the rule still on for them:\n%s", turn.name, code, output)
		}
		runInProcess(test, root, nil, "--fix", "--no-format", "--json")
		requireContents(test, filepath.Join(root, "Cohere.ts"), own)
	}
}

// requireFixed fails unless prefer-const's fix is in the file at path, without which no second round ran.
func requireFixed(test *testing.T, path string) {
	test.Helper()
	contents, readError := os.ReadFile(path)
	if readError != nil {
		test.Fatal(readError)
	}
	if strings.Contains(string(contents), "let sum") {
		test.Errorf("%s was not fixed:\n%s", filepath.Base(path), contents)
	}
}
