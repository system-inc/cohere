package driver

import (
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
func TestAZeroConfigurationProjectBelowItsRepositorysRootIsRecognizedByItsOwnTsconfig(test *testing.T) {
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
