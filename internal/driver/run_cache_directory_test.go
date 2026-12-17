package driver

import (
	"path/filepath"
	"strings"
	"testing"
)

// writeOneTypeScriptProject writes a project of one TypeScript file, the shape a run with no discovery takes directly,
// never through a child, so the run cache judges the command line as typed.
func writeOneTypeScriptProject(test *testing.T) string {
	test.Helper()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
			`"moduleResolution":"bundler"},"include":["source"]}`,
		"source/Value.ts": "export const value = 1;\n",
		"package.json":    `{"name":"fixture","private":true,"type":"module"}`,
		".gitignore":      ".cache/\n",
	})
	return root
}

// A run of one project given `--cache-directory` replays an unchanged tree from the run cache, whichever way the
// command line spells the flag, and a run over another folder never replays it (#1rckjwz). Before, the flag kept every
// such run off the record, so a warm run type-checked and linted again.
func TestOneProjectGivenACacheDirectoryReplaysAnUnchangedTree(test *testing.T) {
	test.Parallel()
	root := writeOneTypeScriptProject(test)
	replays := func(arguments ...string) (bool, string) {
		runArguments := append([]string{"--no-fix", "--no-format"}, arguments...)
		output, _ := runCohereInProcess(test, root, runArguments...)
		return strings.HasPrefix(output, "cached: "), output
	}
	folder := filepath.Join(test.TempDir(), "cache")
	replays("--cache-directory", folder)
	if replayed, output := replays("--cache-directory", folder); !replayed {
		test.Errorf("an unchanged tree given --cache-directory did not replay:\n%s", output)
	}

	joined := filepath.Join(test.TempDir(), "joined")
	replays("--cache-directory=" + joined)
	if replayed, output := replays("--cache-directory=" + joined); !replayed {
		test.Errorf("an unchanged tree given --cache-directory=<path> did not replay:\n%s", output)
	}

	if replayed, output := replays("--cache-directory", filepath.Join(test.TempDir(), "other")); replayed {
		test.Errorf("a run over another folder replayed:\n%s", output)
	}
}

// A run the run cache never records says which argument keeps it off, under `--verbose`, where a run that missed says
// why it missed: one that says nothing reads as a cache that failed.
func TestARunTheCacheNeverRecordsNamesTheArgument(test *testing.T) {
	test.Parallel()
	root := writeOneTypeScriptProject(test)
	want := "cache: not replayed whole: the run cache records no run given --no-fix twice"
	for range 2 {
		output, _ := runCohereInProcess(test, root, "--no-fix", "--no-fix", "--no-format", "--verbose")
		if !strings.Contains(output, want) {
			test.Fatalf("a run given --no-fix twice does not say %q:\n%s", want, output)
		}
	}
}
