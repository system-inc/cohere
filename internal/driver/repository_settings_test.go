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
// repository's root, when the root is a project below it (#r1wsj43), never a file beside the project's tsconfig.
func TestDiscoveryAndTheFolderCheckReadTheRepositorysRootSettings(test *testing.T) {
	test.Parallel()
	root := writeSettingsRepository(test,
		`{"ignorePatterns":["app/vendor/**"],"rules":{"`+settings.AbbreviatedFolderName+`":"warn"}}`,
		map[string]string{"app/tsconfig.json": plainFolderTsconfig})
	app := filepath.Join(root, "app")
	entries, rootIgnoreEntriesError := rootIgnoreEntries(app)
	if rootIgnoreEntriesError != nil {
		test.Fatal(rootIgnoreEntriesError)
	}
	if patterns := settings_file.IgnorePatternsFrom(entries); !slices.Contains(patterns, "app/vendor/**") {
		test.Errorf("discovery read the ignorePatterns %v at app/, want the repository root's app/vendor/**", patterns)
	}
	severity, folderCheckSeverityError := folderCheckSeverity(app, "")
	if folderCheckSeverityError != nil {
		test.Fatal(folderCheckSeverityError)
	}
	if severity != settings.SeverityWarn {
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
}
