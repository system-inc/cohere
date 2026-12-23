//go:build cohere_rules

package driver

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// Two rules that both rewrite one import end with both fixes in and code that compiles, in one `--fix` (#q9r5b28):
// no-import-type-side-effects writes `type` after `import` and takes it from each name, and the sorting rule rewrites
// all between the braces. With the first rule's edits judged one by one, only its `type` after `import` landed, and
// `import type { type Client, ... }` is TS2206. The same through --stdin-filepath, an editor's save.
func TestTwoRulesOverOneImportBothLandAndItCompiles(test *testing.T) {
	test.Parallel()
	const uses = "import { type SecretReference, type User, type Client } from './Types';\n\n" +
		"export type Used = [Client, SecretReference, User];\n"
	const want = "import type { Client, SecretReference, User } from './Types';\n\n" +
		"export type Used = [Client, SecretReference, User];\n"
	project := func() string {
		root := realPathIn(test, test.TempDir(), ".")
		writeTree(test, root, map[string]string{
			"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"module":"esnext",` +
				`"moduleResolution":"bundler","types":[]},"include":["*.ts"],"exclude":["Cohere.ts"]}`,
			"Cohere.ts": settings_fixture.CohereTypeScript(
				`{"rules":{"@typescript-eslint/no-import-type-side-effects":"error",` +
					`"nexus/consistency-require-sorted-named-imports":"error"}}`),
			"Types.ts": "export interface Client {\n    client: string;\n}\n" +
				"export interface SecretReference {\n    key: string;\n}\nexport interface User {\n    name: string;\n}\n",
			"Uses.ts": uses,
		})
		return root
	}

	root := project()
	fixing, fixExit := runInProcess(test, root, nil, "--fix", "--no-format", "--no-cache")
	if got := readForTest(test, filepath.Join(root, "Uses.ts")); fixExit != 0 || got != want {
		test.Errorf("--fix exited %d and left %q, want %q\n%s", fixExit, got, want, fixing)
	}
	if after, exit := runInProcess(test, root, nil, "--types", "--no-cache"); exit != 0 {
		test.Errorf("the fixed project doesn't type-check, exit %d:\n%s", exit, after)
	}

	root = project()
	saved, stderr, code := runCohereWithStdin(test, inProcessRun{}, root, uses, "--fix", "--stdin-filepath", "Uses.ts")
	if code != 0 || saved != want {
		test.Errorf("the save answered %q, exit %d, want %q\n%s", saved, code, want, stderr)
	}
}
