package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

/*
 * What a run checks and what it may write are two different sets.
 *
 * A named path is checked together with everything that imports it, because a change to an exported
 * type breaks its consumers and a check that stopped at the named file would miss those findings.
 * Above the closure limit the whole tree is checked. Both widenings are about seeing more, and both
 * are honest when the coverage line says so.
 *
 * Writing is not seeing. The fix phase used to rewrite every file the checked set handed it, so
 * `cohere --fix app` in www-phi-health reached past 500 files, fell back to the whole tree, and
 * rewrote 15 files inside libraries/structure and 2 inside its nested nexus, none of them named.
 * The caller said which files this run is about; widening the check must never widen that.
 *
 * Every case puts the same fixable violation in a file that was named and in one that was not, so
 * the named file changing is the control that proves the fixer ran, and the other staying
 * byte-identical is the boundary.
 */

const fixScopeTsconfig = `{
    "compilerOptions": {
        "target": "ES2022",
        "module": "esnext",
        "moduleResolution": "bundler",
        "strict": true,
        "noEmit": true
    },
    "include": ["**/*.ts"]
}`

// fixScopeProject writes a project where the named file, a file that imports it, and an unrelated
// sibling all carry the same `debugger` statement, which `no-debugger` repairs.
func fixScopeProject(test *testing.T, root string, extra map[string]string) {
	test.Helper()
	files := map[string]string{
		"tsconfig.json": fixScopeTsconfig,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"}}`,
		),
		"NexusCohere.jsonc": `{"format":{"ignore":[]}}`,
		"Producer.ts":       "export function value(): number {\n    debugger;\n    return 1;\n}\n",
		"Consumer.ts":       "import { value } from './Producer';\n\nexport function doubled(): number {\n    debugger;\n    return value() * 2;\n}\n",
		"Sibling.ts":        "export function alone(): number {\n    debugger;\n    return 3;\n}\n",
	}
	for name, contents := range extra {
		files[name] = contents
	}
	writeTree(test, root, files)
}

func readForTest(test *testing.T, path string) string {
	test.Helper()
	contents, readError := os.ReadFile(path)
	if readError != nil {
		test.Fatal(readError)
	}
	return string(contents)
}

// plantClone makes a directory look like a clone the way cohere looks: a `.git` directory, which is all
// format_files.HasOwnRepository asks. No git runs, so the fixture holds where git is absent.
func plantClone(test *testing.T, directory string) {
	test.Helper()
	writeTree(test, directory, map[string]string{".git/HEAD": "ref: refs/heads/main\n"})
}

// A dead suppression in a nested repository is removed by a whole-tree fix run, as one in the project's own file is
// (Kirk's ruling on #s1jv8bs: submodules get no special treatment). The project's own file is the control, so the two
// files differ only in which repository holds them.
func TestADeadSuppressionInANestedRepositoryIsRemovedLikeAnyOther(test *testing.T) {
	test.Parallel()
	stale := "// cohere-disable-next-line no-debugger -- stale\nexport const stale: number = 1;\n"
	root := test.TempDir()
	fixScopeProject(test, root, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends":"./NexusCohere.jsonc","rules":{` +
			`"no-debugger":"error","unused-disable":"error","@typescript-eslint/no-inferrable-types":"off",` +
			`"nexus/consistency-no-ambiguous-identifier":"off"}}`),
		"Own.ts":          stale,
		"nested/Stale.ts": stale,
	})
	plantClone(test, filepath.Join(root, "nested"))

	output, _ := runCohereInProcess(test, root, "--no-format")
	for _, path := range []string{"Own.ts", filepath.Join("nested", "Stale.ts")} {
		if got := readForTest(test, filepath.Join(root, path)); strings.Contains(got, "cohere-disable") {
			test.Errorf("the dead suppression in %s stayed:\n%s\noutput:\n%s", path, got, output)
		}
	}
	if strings.Contains(output, "not applied:") {
		test.Errorf("a fix was reported as not applied:\n%s", output)
	}
}
