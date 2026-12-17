package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/cache_directory"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// TestTheIgnoreNoteReadsTheRepositorysRules: whether a project's cache would be tracked is asked of git's ignore rules
// as the repository sees them, from its root down to the project. A project nested in a repository whose root
// `.gitignore` ignores `.cache/` is not told its cache would be tracked, as every project of a multi-project root
// once was; one in a repository whose rules do not ignore it still is, when its cache directory was there already
// without the ignore file a run that creates it writes (#6vhp0vd). One whose run creates the directory is not told,
// since that cache ignores itself. The note names the .gitignore beside the `.cache` that holds the cache: the
// project's for its own, and the run root's for a folder its parent handed it there (#f2dnhaz), which `.cache/` in
// the project's would leave tracked.
func TestTheIgnoreNoteReadsTheRepositorysRules(test *testing.T) {
	test.Parallel()
	for _, fixture := range []struct {
		rootRules string
		// existing is whether the project's cache directory is there before the run, as an older cohere made it.
		existing bool
		// handed is whether the run is one of discovery's children, handed its folder below the root's.
		handed   bool
		wantTold bool
	}{
		{rootRules: ".cache/\n", existing: true, wantTold: false},
		{rootRules: "node_modules/\n", existing: true, wantTold: true},
		{rootRules: "node_modules/\n", existing: false, wantTold: false},
		{rootRules: ".cache/\n", existing: true, handed: true, wantTold: false},
		{rootRules: "node_modules/\n", existing: true, handed: true, wantTold: true},
	} {
		root := newRepository(test, map[string]string{
			".gitignore":             fixture.rootRules,
			"apps/web/tsconfig.json": incrementalFixtureConfiguration + "\n",
			// At the repository's root, the one place a repository keeps its settings (#r1wsj43).
			"Cohere.ts":         settings_fixture.CohereTypeScript("{ \"rules\": {} }\n"),
			"apps/web/index.ts": "export const value = 1;\n",
		})
		project := filepath.Join(root, "apps", "web")
		cacheDirectory := cache_directory.For(project, ".")
		// The project's .gitignore, by its path from the run root, since the run names the project by its real path.
		wantNamed := filepath.Join("apps", "web", ".gitignore") + " does not ignore"
		var environment []string
		if fixture.handed {
			cacheDirectory = cache_directory.For(root, "apps/web")
			wantNamed = filepath.Join(root, ".gitignore") + " does not ignore"
			environment = []string{projectKindVariable + "=" + string(projectKindTypeScriptProgram),
				cache_directory.Variable + "=" + cacheDirectory}
		}
		if fixture.existing {
			if createDirectoryError := os.MkdirAll(cacheDirectory, 0o755); createDirectoryError != nil {
				test.Fatal(createDirectoryError)
			}
		}
		_, stderr, _ := runInProcessApart(test, project, environment, "--no-fix", "--no-format", "--verbose")
		if told := strings.Contains(stderr, "does not ignore .cache/"); told != fixture.wantTold {
			test.Errorf("under a root ignoring %q, the cache there already %t, handed %t, the project was told its "+
				"cache would be tracked: %t, want %t:\n%s", strings.TrimSpace(fixture.rootRules), fixture.existing,
				fixture.handed, told, fixture.wantTold, stderr)
		}
		if fixture.wantTold && !strings.Contains(stderr, wantNamed) {
			test.Errorf("handed %t, the note named another .gitignore than the one ending %q:\n%s", fixture.handed,
				wantNamed, stderr)
		}
	}
}
