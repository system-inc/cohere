//go:build cohere_rules

package driver

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

/*
 * `nexus/import-require-path-alias` must not go dark because of where the config was written.
 *
 * A project may commit `/Users/someone/Projects/shop` as its repositoryRoot. In every worktree and on
 * every other machine no checked file is under it, so a rule that read it as written would decline
 * every file, and the run would print the same thing a tree with no deep imports prints. A relative
 * root would be worse: it never matches an absolute file name at all.
 *
 * These run the real binary from a directory below the project, so a root resolved against the
 * process's working directory would land in the wrong place and the finding would vanish.
 */

const pathAliasImporter = "import { thing } from '../../foundation/Thing';\n\nexport const used = thing;\n"

func pathAliasProject(test *testing.T, ruleOptions string) string {
	test.Helper()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": fixScopeTsconfig,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"rules":{"nexus/import-require-path-alias":["error",` + ruleOptions + `]}}`,
		),
		"foundation/Thing.ts":         "export const thing = 1;\n",
		"source/features/Importer.ts": pathAliasImporter,
	})
	return root
}

func TestPathAliasRootIsAnchoredToTheConfiguration(test *testing.T) {
	test.Parallel()
	const aliases = `"aliases":[{"directory":".","alias":"@project"}]`

	for name, options := range map[string]string{
		"a relative root, run from below the project": `{` + aliases + `,"repositoryRoot":"."}`,
		"an absent root defaults to the project":      `{` + aliases + `}`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := pathAliasProject(test, options)
			output, _ := runCohereInProcess(test, filepath.Join(root, "source", "features"), "--no-fix", "--lint")
			if !strings.Contains(output, "import-require-path-alias") ||
				!strings.Contains(output, "@project/foundation/Thing") {
				test.Errorf(
					"the rule reported nothing on an import that climbs two levels, so it ran inert:\n%s",
					output,
				)
			}
		})
	}

	// Never silently inert: a root that cannot hold any checked file stops the run and names itself.
	test.Run("an impossible root fails loudly", func(test *testing.T) {
		test.Parallel()
		root := pathAliasProject(test, `{`+aliases+`,"repositoryRoot":"./does-not-exist"}`)
		output, code := runCohereInProcess(test, root, "--no-fix", "--lint")
		if code == 0 {
			test.Fatalf("a run with an impossible repositoryRoot exited 0:\n%s", output)
		}
		if !strings.Contains(output, "repositoryRoot") || !strings.Contains(output, "does-not-exist") {
			test.Errorf("the failure does not name the option and its value:\n%s", output)
		}
	})
}
