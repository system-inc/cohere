//go:build cohere_rules

package driver

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// An intermediate repository's ignore wins over the repository nested in it, whether or not it holds a program file
// of its own (#r1wsj43): a/ is a submodule of the root, a/b/ a submodule of a/, and a/Cohere.ts ignores a path inside
// a/b/. The ignored file is not linted, its type error is dropped, the root run's nested format pass leaves it as it
// is, and an ignore that takes the whole of a/b/ keeps the pass out of it, naming the settings file that kept it out.
// a/ is loaded for its ignores when it holds no file, so its override for its own files reaches nothing and is no
// refusal there.
func TestAnIntermediateRepositorysIgnoreWinsOverTheRepositoryNestedInIt(test *testing.T) {
	test.Parallel()
	const misformatted = "export const misformatted   =   1\n"
	const vendored = "export function vendored(): number {\n    debugger;\n    const text: number = 'text';\n" +
		"    return text;\n}\n"
	for _, row := range []struct {
		name, pattern, ignored string
		alpha                  bool
	}{
		{"a/ ignores part of a/b/ and holds a file", "b/vendored/**", "a/b/vendored", true},
		{"a/ ignores part of a/b/ and holds none", "b/vendored/**", "a/b/vendored", false},
		{"a/ ignores the whole of a/b/ and holds a file", "b/**", "a/b", true},
		{"a/ ignores the whole of a/b/ and holds none", "b/**", "a/b", false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{
				"tsconfig.json":         dispatchTsconfig,
				".gitmodules":           "[submodule \"a\"]\n\tpath = a\n\turl = ../a\n",
				"Root.ts":               "export const root = 1;\n",
				"a/.git":                "gitdir: ../.git/modules/a\n",
				"a/.gitmodules":         "[submodule \"b\"]\n\tpath = b\n\turl = ../b\n",
				"a/NexusCohere.jsonc":   `{"format":{"ignore":[]}}`,
				"a/b/.git":              "gitdir: ../../.git/modules/a/modules/b\n",
				"a/b/NexusCohere.jsonc": `{"format":{"ignore":[]}}`,
				"a/Cohere.ts": settings_fixture.CohereTypeScript(`{"extends":"./NexusCohere.jsonc",` +
					`"ignorePatterns":[{"pattern":"` + row.pattern + `","reason":"Pinned upstream code.",` +
					`"kind":"ThirdParty"}],"rules":{"no-debugger":"error"},` +
					`"overrides":[{"files":["*.ts"],"rules":{"no-debugger":"off"}}]}`),
				"a/b/Cohere.ts": settings_fixture.CohereTypeScript(
					`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"}}`,
				),
				"a/b/Thing.ts":                 debuggedSource,
				"a/b/vendored/Vendored.ts":     vendored,
				"a/b/vendored/Misformatted.ts": misformatted,
			}
			if row.alpha {
				files["a/Alpha.ts"] = "export const alpha = 1;\n"
			}
			root := writeSettingsRepository(test, `{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"}}`,
				files)
			ignoredBelow := func(relative string) bool { return strings.HasPrefix(relative, row.ignored+"/") }

			output, code := runCohereInProcess(test, root, "--no-fix", "--lint")
			for _, relative := range []string{"a/b/Thing.ts", "a/b/vendored/Vendored.ts"} {
				if found := findingAt(output, root, relative, "2:5"); found == ignoredBelow(relative) {
					test.Errorf("--lint: %s found %t, want %t (exit %d):\n%s", relative, found, !found, code, output)
				}
			}
			// a/ governs no file when it holds none, so its override reaching none is no refusal, and it has no sets
			// line of its own to print.
			if setsLine := strings.Contains(output, "\na sets: "); setsLine != row.alpha {
				test.Errorf("--lint: a sets line for a/ printed %t, want %t:\n%s", setsLine, row.alpha, output)
			}
			output, _ = runCohereInProcess(test, root, "--types")
			if findingAt(output, root, "a/b/vendored/Vendored.ts", "3:11") {
				test.Errorf("--types: the type error of a file a/Cohere.ts ignores was kept:\n%s", output)
			}
			output, _ = runCohereInProcess(test, root, "--no-fix")
			if strings.Contains(output, "a/b/vendored/Misformatted.ts:1:1") {
				test.Errorf("--no-fix: the nested pass reported drift a/Cohere.ts ignores:\n%s", output)
			}
			const keptOut = "note: nested repository a/b not read or written: the ignorePatterns of a/Cohere.ts match it"
			if wantNote := row.ignored == "a/b"; strings.Contains(output, keptOut) != wantNote {
				test.Errorf("--no-fix: the note %q said %t, want %t:\n%s", keptOut, !wantNote, wantNote, output)
			}
			output, _ = runCohereInProcess(test, root, "--format")
			if readForTest(test, filepath.Join(root, "a", "b", "vendored", "Misformatted.ts")) != misformatted {
				test.Errorf("--format: the root run formatted a file a/Cohere.ts ignores:\n%s", output)
			}
		})
	}
}
