//go:build cohere_rules

package driver

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// One rule heads each group of imports and another folds long runs of line comments. A header stays out of the fold, so
// the first rule finds the one it wrote and writes no second, and a second run changes nothing (#nhsgb9r).
func TestAHeaderOfImportsAmongNotesIsWrittenOnce(test *testing.T) {
	test.Parallel()
	const header = "// Dependencies - Local\n"
	const notes = "// one\n// two\n// three\n// four\n"
	const folded = "/*\n * one\n * two\n * three\n * four\n * five\n */\n"
	const code = "import { apple } from './Apple';\n\nexport const all = [apple];\n"
	for _, row := range []struct{ name, source, want string }{
		{"four notes under the header", header + notes + code, header + notes + code},
		{"four notes over the header", notes + header + code, notes + header + code},
		{"five notes under the header", header + notes + "// five\n" + code, header + folded + code},
		{"five notes over the header", notes + "// five\n" + header + code, folded + header + code},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root := realPathIn(test, test.TempDir(), ".")
			writeTree(test, root, map[string]string{
				"tsconfig.json": `{"compilerOptions":{"target":"es2022","strict":true,"noEmit":true,` +
					`"module":"esnext","moduleResolution":"bundler","types":[]},"include":["*.ts"],"exclude":["Cohere.ts"]}`,
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{` +
					`"nexus/consistency-no-long-line-comment":"error",` +
					`"structure/consistency-require-organized-imports":"error"}}`),
				"Apple.ts": "export const apple = 1;\n",
				"All.ts":   row.source,
			})
			for _, run := range []string{"first", "second"} {
				said, _ := runInProcess(test, root, nil, "--fix", "--no-format", "--no-cache")
				if got := readForTest(test, filepath.Join(root, "All.ts")); got != row.want {
					test.Fatalf("the %s --fix left\n%s\nwant\n%s\n%s", run, got, row.want, said)
				}
			}
		})
	}
}
