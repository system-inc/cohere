package driver

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/testing/written_repository"
)

// A zero-config project below its repository's root, a tsconfig with no Cohere.ts anywhere, takes the sets of the
// library its own tsconfig reaches (#v0bpjbt): the repository's root, whose Cohere.ts would govern the project, holds
// no tsconfig to recognize anything through, so recognition reads the project's own directory (#r1wsj43).
func TestAZeroConfigProjectBelowItsRepositorysRootIsRecognizedByItsOwnTsconfig(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	if writeError := written_repository.Write(root); writeError != nil {
		test.Fatal(writeError)
	}
	writeTree(test, root, map[string]string{
		"app/tsconfig.json":         librarySetsTsconfig("libraries"),
		"app/" + networkServicePath: networkService,
		"app/source/Index.ts":       "export const index = 1;\n",
	})
	output, _ := runCohereInProcess(test, filepath.Join(root, "app"), "--lint")
	want := "sets: extends cohere:react, cohere:next, cohere:tailwind, cohere:system-inc/structure, since @structure " +
		"resolves NetworkService (app/" + networkServicePath + ") and there is no Cohere.ts"
	if !strings.Contains(output, want) {
		test.Fatalf("the run does not say %q:\n%s", want, output)
	}
}

// Discovery's ignores and the folder check read the settings that govern the walk's root, the Cohere.ts at its
// repository's root, when the root is a project below it (#r1wsj43), never a file beside the project's tsconfig. The
// patterns are written from the repository's root, so discovery reads them from app/: app/vendor/** leaves out
// app/vendor/Cohere.ts, which a run at app/ then never refuses, and src/**, which names the root's src/, reaches
// nothing below app/ and hides nothing there.
func TestDiscoveryAndTheFolderCheckReadTheRepositorysRootSettings(test *testing.T) {
	test.Parallel()
	root := writeSettingsRepository(test,
		`{"ignorePatterns":["app/vendor/**","src/**"],"rules":{"`+settings.AbbreviatedFolderName+`":"warn"}}`,
		map[string]string{
			"app/tsconfig.json":      plainFolderTsconfig,
			"app/Index.ts":           "export const index = 1;\n",
			"app/vendor/Cohere.ts":   settings_fixture.CohereTypeScript(`{"rules":{}}`),
			"app/vendor/Vendored.ts": "export const vendored = 1;\n",
		})
	app := filepath.Join(root, "app")
	entries, rootIgnoreEntriesError := rootIgnoreEntries(app)
	if rootIgnoreEntriesError != nil {
		test.Fatal(rootIgnoreEntriesError)
	}
	if patterns := settings_file.IgnorePatternsFrom(entries); !slices.Equal(patterns, []string{"vendor/**"}) {
		test.Errorf("discovery read the ignorePatterns %v at app/, want the repository root's app/vendor/** read "+
			"from app/ as vendor/**, and nothing of src/**", patterns)
	}
	if output, code := runCohereInProcess(
		test,
		app,
		"--lint",
	); code != 0 || strings.Contains(output, plainFolderRefusal) {
		test.Errorf("--lint at app/: exit %d, want 0 and app/vendor/Cohere.ts left out, as the root's settings "+
			"say:\n%s", code, output)
	}
	severities, folderCheckSeveritiesError := folderCheckSeverities(app, "")
	if folderCheckSeveritiesError != nil {
		test.Fatal(folderCheckSeveritiesError)
	}
	if severity := severities[settings.AbbreviatedFolderName]; severity != settings.SeverityWarn {
		test.Errorf("the folder check read %v at app/, want the repository root's warn", severity)
	}
}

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
