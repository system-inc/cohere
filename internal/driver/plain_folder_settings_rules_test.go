//go:build cohere_rules

package driver

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A project whose tsconfig sits below its repository's root is governed by the Cohere.ts at the repository's root,
// never by a file beside its tsconfig, and a Cohere.ts beside the tsconfig is a plain folder's, refused by name for a
// run started there. The root's file turns no-debugger off, so the debugger in the project's file is no finding; zero
// config with no file of the project's own, which a run reading the project's own directory falls to, runs it at
// error.
func TestAProjectBelowItsRepositorysRootReadsTheRootsSettings(test *testing.T) {
	test.Parallel()
	rootSettings := `{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"off"}}`
	root := writeSettingsRepository(test, rootSettings, map[string]string{
		"app/tsconfig.json": plainFolderTsconfig,
		"app/Index.ts":      "export function index(): number {\n    debugger;\n    return 1;\n}\n",
	})
	app := filepath.Join(root, "app")
	output, exitCode := runCohereInProcess(test, app, "--lint")
	if exitCode != 0 || strings.Contains(output, "no-debugger") {
		test.Fatalf("exit %d, want 0 under the root's settings, which turn no-debugger off:\n%s", exitCode, output)
	}

	writeTree(test, app, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{}}`)})
	output, exitCode = runCohereInProcess(test, app, "--lint")
	want := `app/Cohere.ts ` + plainFolderRefusal
	if exitCode != 1 || !strings.Contains(output, want) {
		test.Fatalf("with app/Cohere.ts: exit %d, want 1 and %q:\n%s", exitCode, want, output)
	}
}
