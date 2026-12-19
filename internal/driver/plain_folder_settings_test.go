package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/testing/written_repository"
)

// plainFolderRefusal is the clause every refusal of a plain folder's settings file says (#r1wsj43).
const plainFolderRefusal = "is not at a repository's root, where cohere reads settings"

// plainFolderTsconfig is a program of the files at its own directory, so a folder below it is in no program.
const plainFolderTsconfig = `{"compilerOptions": {"strict": true, "noEmit": true}, "include": ["*.ts"]}`

// writeSettingsRepository writes files into a fresh repository of their own, written without git, and returns its
// root: the Cohere.ts there extends a local Nexus tier, so no rule cohere carries judges the files unless the test
// names one.
func writeSettingsRepository(test *testing.T, rootSettings string, files map[string]string) string {
	test.Helper()
	root := test.TempDir()
	if writeError := written_repository.Write(root); writeError != nil {
		test.Fatal(writeError)
	}
	tree := map[string]string{
		"Cohere.ts":         settings_fixture.CohereTypeScript(rootSettings),
		"NexusCohere.jsonc": `{"format":{"ignore":[]}}`,
	}
	for name, contents := range files {
		tree[name] = contents
	}
	writeTree(test, root, tree)
	return root
}

// A Cohere.ts in a plain folder of a repository is refused by name, naming the file that governs in its place and the
// override that keeps its scope, so nothing hides debt one folder down. Discovery finds it in the listings it reads,
// though no program holds its folder. One the root's ignorePatterns match is never read by anything, and a Cohere.ts
// at a submodule's root is that repository's own, and neither is refused.
func TestAPlainFoldersSettingsFileIsRefusedByName(test *testing.T) {
	test.Parallel()
	refused := writeSettingsRepository(test, `{"extends":"./NexusCohere.jsonc","rules":{}}`, map[string]string{
		"tsconfig.json":   plainFolderTsconfig,
		"Index.ts":        "export const index = 1;\n",
		"tools/Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{}}`),
		"tools/Tool.ts":   "export const tool = 1;\n",
	})
	output, exitCode := runCohereInProcess(test, refused, "--lint")
	want := `tools/Cohere.ts ` + plainFolderRefusal + `: each file is judged by the Cohere.ts at its repository's ` +
		`root (Cohere.ts), so write its rules there as an override for "tools/**", or delete it`
	if exitCode != 1 || !strings.Contains(output, want) {
		test.Fatalf("exit %d, want 1 and %q:\n%s", exitCode, want, output)
	}

	for _, kept := range []struct {
		name         string
		rootSettings string
		files        map[string]string
	}{
		{
			name:         "a plain folder the root's ignorePatterns match",
			rootSettings: `{"extends":"./NexusCohere.jsonc","ignorePatterns":["tools/**"],"rules":{}}`,
			files:        map[string]string{"tools/Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{}}`)},
		},
		{
			name:         "a submodule's root",
			rootSettings: `{"extends":"./NexusCohere.jsonc","rules":{}}`,
			files: map[string]string{
				".gitmodules":       "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n",
				"library/.git":      "gitdir: ../.git/modules/library\n",
				"library/Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{}}`),
			},
		},
	} {
		files := map[string]string{"tsconfig.json": plainFolderTsconfig, "Index.ts": "export const index = 1;\n"}
		for name, contents := range kept.files {
			files[name] = contents
		}
		root := writeSettingsRepository(test, kept.rootSettings, files)
		output, exitCode := runCohereInProcess(test, root, "--lint")
		if exitCode != 0 || strings.Contains(output, plainFolderRefusal) {
			test.Errorf("%s: exit %d, want 0 and no refusal:\n%s", kept.name, exitCode, output)
		}
	}
}
