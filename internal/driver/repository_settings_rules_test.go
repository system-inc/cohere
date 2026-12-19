//go:build cohere_rules

package driver

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// `--print-configuration` answers for a file with the settings that govern it: a file in a submodule by the
// submodule's own Cohere.ts, a file of the repository by the root's (#r1wsj43). A file in a submodule that keeps none
// is on the house sets, decided per file, which the view says it can't answer, as it says for a project with none.
func TestPrintConfigurationAnswersAFileByItsOwnRepositorysSettings(test *testing.T) {
	test.Parallel()
	root := writeSettingsRepository(test, `{"extends":"cohere:adamic","rules":{"no-debugger":"error"}}`,
		map[string]string{
			"tsconfig.json": `{"compilerOptions": {"strict": true, "noEmit": true}, "include": ["**/*.ts"]}`,
			"Index.ts":      "export const index = 1;\n",
			".gitmodules": "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n" +
				"[submodule \"bare\"]\n\tpath = bare\n\turl = ../bare\n",
			"library/.git":  "gitdir: ../.git/modules/library\n",
			"bare/.git":     "gitdir: ../.git/modules/bare\n",
			"bare/Thing.ts": "export const thing = 1;\n",
			"library/Cohere.ts": settings_fixture.CohereTypeScript(
				`{"extends":"cohere:adamic","rules":{"no-debugger":"off"}}`,
			),
			"library/Thing.ts": "export const thing = 1;\n",
		})
	for file, want := range map[string]string{"Index.ts": "2", "library/Thing.ts": "0"} {
		// The view as asked, so not runCohereInProcess, which adds --verbose.
		output, code := runInProcess(test, root, nil, "--print-configuration", file)
		if code != 0 {
			test.Fatalf("%s: exit %d:\n%s", file, code, output)
		}
		var printed struct {
			Rules map[string][]json.RawMessage `json:"rules"`
		}
		if decodeError := json.Unmarshal([]byte(output), &printed); decodeError != nil {
			test.Fatalf("%s: %v\n%s", file, decodeError, output)
		}
		if got := printed.Rules["no-debugger"]; len(got) == 0 || string(got[0]) != want {
			test.Errorf("%s: no-debugger printed as %s, want [%s] by the settings that govern it", file, got, want)
		}
	}
	// The sentence after its first word, which the error printer capitalizes.
	const perFile = "has no settings file that names its sets, so which house sets apply to a file is decided"
	if output, code := runInProcess(test, root, nil, "--print-configuration", "bare/Thing.ts"); code != 1 ||
		!strings.Contains(output, perFile) {
		test.Errorf("bare/Thing.ts: exit %d, want 1 and %q:\n%s", code, perFile, output)
	}

	// A parent's ignore wins, as it does in the lint (#r1wsj43): a file the root's ignorePatterns take, or an
	// intermediate repository's, is answered as ignored, naming the pattern and the file that wrote it, never by the
	// rules of the repository it sits in.
	for _, row := range []struct {
		name, rootSettings, probe, want string
		files                           map[string]string
	}{
		{
			name:         "the root ignores the library",
			rootSettings: `{"extends":"cohere:adamic","ignorePatterns":["library/**"],"rules":{"no-debugger":"off"}}`,
			probe:        "library/Thing.ts",
			want:         `is excluded by ignore pattern "library/**" in Cohere.ts`,
			files: map[string]string{
				".gitmodules":  "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n",
				"library/.git": "gitdir: ../.git/modules/library\n",
				"library/Cohere.ts": settings_fixture.CohereTypeScript(
					`{"extends":"cohere:adamic","rules":{"no-debugger":"error"}}`,
				),
				"library/Thing.ts": "export const thing = 1;\n",
			},
		},
		{
			name:         "an intermediate repository ignores its own submodule",
			rootSettings: `{"extends":"cohere:adamic","rules":{"no-debugger":"off"}}`,
			probe:        "a/b/Thing.ts",
			want:         `is excluded by ignore pattern "b/**" in a/Cohere.ts`,
			files: map[string]string{
				".gitmodules":   "[submodule \"a\"]\n\tpath = a\n\turl = ../a\n",
				"a/.git":        "gitdir: ../.git/modules/a\n",
				"a/.gitmodules": "[submodule \"b\"]\n\tpath = b\n\turl = ../b\n",
				"a/Cohere.ts": settings_fixture.CohereTypeScript(
					`{"extends":"cohere:adamic","ignorePatterns":["b/**"],"rules":{"no-debugger":"off"}}`,
				),
				"a/b/.git": "gitdir: ../../.git/modules/a/modules/b\n",
				"a/b/Cohere.ts": settings_fixture.CohereTypeScript(
					`{"extends":"cohere:adamic","rules":{"no-debugger":"error"}}`,
				),
				"a/b/Thing.ts": "export const thing = 1;\n",
			},
		},
	} {
		files := map[string]string{
			"tsconfig.json": `{"compilerOptions": {"strict": true, "noEmit": true}, "include": ["**/*.ts"]}`,
			"Index.ts":      "export const index = 1;\n",
		}
		for name, contents := range row.files {
			files[name] = contents
		}
		ignoring := writeSettingsRepository(test, row.rootSettings, files)
		output, code := runInProcess(test, ignoring, nil, "--print-configuration", row.probe)
		if code != 0 || !strings.Contains(output, row.want) || strings.Contains(output, `"rules"`) {
			test.Errorf("%s: exit %d, want 0, %q and no rules:\n%s", row.name, code, row.want, output)
		}
	}
}
