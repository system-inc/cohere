package settings

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/project_kind"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A project says what it is in its own file, an application when it says nothing, and a value that is neither kind
// is refused naming the file.
func TestAProjectsOwnFileDeclaresItsKind(test *testing.T) {
	test.Parallel()

	for contents, want := range map[string]project_kind.Kind{
		`{"project": "Library"}`:     project_kind.Library,
		`{"project": "Application"}`: project_kind.Application,
		`{"rules": {}}`:              project_kind.Application,
	} {
		loaded, loadError := Load(writeSettingsFiles(test, map[string]string{
			"Cohere.ts": settings_fixture.CohereTypeScript(contents),
		}))
		if loadError != nil {
			test.Fatalf("%s: %v", contents, loadError)
		}
		if loaded.ProjectKind != want {
			test.Errorf("%s read as %q, want %q", contents, loaded.ProjectKind, want)
		}
	}

	_, loadError := Load(writeSettingsFiles(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"project": "library"}`),
	}))
	if loadError == nil || !strings.Contains(loadError.Error(), "Cohere.ts") ||
		!strings.Contains(loadError.Error(), `"Library"`) {
		test.Fatalf("a kind spelled otherwise should be refused naming the file and the kinds, got %v", loadError)
	}
}

// Only the project's own file says what the project is: a file it extends would decide for every project extending
// it, and a set is never a project.
func TestOnlyTheProjectsOwnFileDeclaresItsKind(test *testing.T) {
	test.Parallel()

	_, loadError := Load(writeSettingsFiles(test, map[string]string{
		"Base.json": `{"project": "Library"}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "./Base.json"}`),
	}))
	if loadError == nil ||
		!strings.Contains(loadError.Error(), "only a project's own file may say what the project is") {
		test.Fatalf("a kind in an extended file should be refused, got %v", loadError)
	}
}

// Not parallel: it swaps settings_file's set files for a stand-in set through withSetFiles, which every loading test
// would see.
func TestASetMayNotDeclareAProjectKind(test *testing.T) {
	withSetFiles(test, map[string]string{"declares-kind": `{"project": "Library"}`})

	_, loadError := Load(writeSettingsFiles(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "cohere:declares-kind"}`),
	}))
	if loadError == nil || !strings.Contains(loadError.Error(), "a set is never a project") ||
		!strings.Contains(loadError.Error(), "cohere:declares-kind") {
		test.Fatalf("a set declaring a kind should be refused naming it, got %v", loadError)
	}

	// Read as the configuration itself, the set is the last layer and still no project.
	if _, loadError := Load("cohere:declares-kind"); loadError == nil ||
		!strings.Contains(loadError.Error(), "a set is never a project") {
		test.Fatalf("a set read alone declaring a kind should be refused, got %v", loadError)
	}

	// The baseline: the same set without the key loads.
	withSetFiles(test, map[string]string{"declares-kind": `{}`})
	if _, loadError := Load(writeSettingsFiles(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "cohere:declares-kind", "project": "Library"}`),
	})); loadError != nil {
		test.Fatalf("a project's own kind beside a set that declares none should load: %v", loadError)
	}
}
