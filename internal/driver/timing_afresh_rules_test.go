//go:build cohere_rules

package driver

import (
	"strings"
	"testing"
)

// A `--timing` run after one that kept every finding still checks every file, keeps nothing for the run after it, and
// says so. No other run does.
func TestATimedRunChecksEverythingAndSaysSo(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"package.json":  `{"name":"fixture","private":true}`,
		".gitignore":    ".cache/\n",
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"types":[]},"include":["*.ts"]}`,
		"First.ts":      "export const first = 1;\n",
		"Second.ts":     "export const second = 2;\n",
	})
	run := func(arguments ...string) string {
		test.Helper()
		output, _ := runInProcess(test, root, nil, append([]string{"--no-fix", "--no-format"}, arguments...)...)
		return output
	}
	if plain := run("--verbose"); strings.Contains(plain, measuredAfresh) {
		test.Errorf("a run that times nothing speaks of timing:\n%s", plain)
	}
	for _, which := range []string{"first", "second"} {
		timed := run("--timing")
		if strings.Count(timed, measuredAfresh) != 1 || !strings.Contains(timed, "2 checked") {
			test.Errorf("the %s timed run doesn't check both files, or doesn't say it always does:\n%s", which, timed)
		}
	}
	if after := run("--verbose"); !strings.Contains(after, "replayed") {
		test.Errorf("the run kept before the timed ones is no longer replayed:\n%s", after)
	}
}
