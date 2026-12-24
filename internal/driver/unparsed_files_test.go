package driver

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// TypeScript stops at a file that doesn't parse, wherever it is, and checks no types. One the run says nothing of ended
// the check with nobody told, and every type error of the project went unsaid (#gxf5j6t). The run goes on without it,
// says so once, and doesn't fail for it alone.

// unparsedProjects is a project for each way a file that doesn't parse is one the run says nothing of, by the file.
func unparsedProjects() map[string]map[string]string {
	const broken = "export const broken = ;\n"
	return map[string]map[string]string{
		"src/Broken.ts": {
			"src/Broken.ts": broken,
			"Cohere.ts":     settings_fixture.CohereTypeScript(`{"ignorePatterns":["src/Broken.ts"]}`),
		},
		"node_modules/installed/index.d.ts": {
			"node_modules/installed/package.json": `{"name":"installed","version":"1.0.0","types":"index.d.ts"}`,
			"node_modules/installed/index.d.ts":   "export declare const installed: ;\n",
			"src/Uses.ts": "import { installed } from 'installed';\n\n" +
				"export const uses = installed;\n",
		},
		"outside/Broken.ts": {
			"outside/Broken.ts": broken,
			"src/Uses.ts":       "import { broken } from '../outside/Broken';\n\nexport const uses = broken;\n",
			"Cohere.ts":         settings_fixture.CohereTypeScript(`{"ignorePatterns":["outside/**"]}`),
		},
	}
}

// wantUnparsed holds a `--json` run's output to naming want alone as checked without.
func wantUnparsed(test *testing.T, output string, want ...string) {
	test.Helper()
	if got := checkIgnoreSummary(test, output).Gaps.Unparsed; !slices.Equal(got, want) {
		test.Errorf("the run says it checked without %q, want %q:\n%s", got, want, output)
	}
}

func TestAFileThatDoesNotParseHidesNoOtherError(test *testing.T) {
	test.Parallel()
	for unparsed, files := range unparsedProjects() {
		test.Run(unparsed, func(test *testing.T) {
			test.Parallel()
			root := writeImportingProject(test, files)
			for _, name := range []string{"One", "Two", "Three", "Four"} {
				writeTree(test, root, map[string]string{"src/" + name + ".ts": "export const value = 1;\n"})
			}
			wrong := []string{"src/Bad.ts TS2322"}
			for index, arguments := range [][]string{
				{"--types", "--no-cache"}, {"--types"}, {"--types"}, {"--no-fix"}, {"--no-fix"}, {"--fix", "--types"},
			} {
				// With nothing wrong the file alone fails no run, and is named by each, a replay among them.
				writeTree(test, root, map[string]string{"src/Bad.ts": "export const right = 1;\n"})
				wantUnparsed(test, wantTypeErrors(test, root, []string{}, arguments...), unparsed)
				writeTree(test, root, map[string]string{"src/Bad.ts": wrongNumber})
				wantUnparsed(test, wantTypeErrors(test, root, wrong, arguments...), unparsed)
				wantUnparsed(test, wantTypeErrors(test, root, wrong, arguments...), unparsed)
				writeTree(test, root, map[string]string{"src/One.ts": strings.Repeat("// moved\n", index+1)})
				wantUnparsed(test, wantTypeErrors(test, root, wrong, arguments...), unparsed)
			}
		})
	}
}

// What a run past such a file finds is kept, so the next replays what didn't change.
func TestARunPastAFileThatDoesNotParseIsReplayedByFile(test *testing.T) {
	test.Parallel()
	files := unparsedProjects()["src/Broken.ts"]
	for _, name := range []string{"One", "Two", "Three", "Four"} {
		files["src/"+name+".ts"] = "export const value = 1;\n"
	}
	root := writeImportingProject(test, files)
	runCohereInProcess(test, root, "--types")
	writeTree(test, root, map[string]string{"src/One.ts": "export const value = 2;\n"})
	output, exitCode := runCohereInProcess(test, root, "--types")
	if exitCode != 0 || !strings.Contains(output, "3 of 4 files' semantic diagnostics replayed") ||
		strings.Count(output, "checked without src/Broken.ts, which doesn't parse") != 1 {
		test.Errorf("the run exited %d, and either replayed too little or didn't name the file once:\n%s", exitCode,
			output)
	}
}

// A run stops at a file that doesn't parse where it reports on that file, as TypeScript does, and names no other gap.
// One over other files goes on past it.
func TestARunStopsAtAFileThatDoesNotParseOnlyWhereItReportsIt(test *testing.T) {
	test.Parallel()
	root := writeImportingProject(test, map[string]string{
		"src/Broken.ts": "export const broken = ;\n", "src/Bad.ts": wrongNumber,
	})
	wantUnparsed(test, wantTypeErrors(test, root, []string{"src/Broken.ts TS1109"}, "--types", "--no-cache"))
	wantUnparsed(test, wantTypeErrors(test, root, []string{"src/Bad.ts TS2322"}, "--types", "--no-cache", "src/Bad.ts"),
		"src/Broken.ts")
}

// A runtime's own check goes on past such a file too, and the file two programs hold is named once.
func TestARuntimeGoesOnPastAFileThatDoesNotParse(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"source/Page.tsx": "'use client';\n\nimport { broken } from './Broken';\n\n" +
			"export const page = [broken, document.title];\nexport const wrong: number = document.title;\n",
		"source/tools/Read.ts": "export const read = 1;\n",
		"source/Broken.ts":     "export const broken = ;\n",
	}
	root := writeRuntimesProject(test, `{`+twoRuntimes+`,"ignorePatterns":["source/Broken.ts"]}`, maps.Clone(files))
	for _, cache := range []string{"--no-cache", "--types"} {
		output := wantTypeErrors(test, root, []string{"source/Page.tsx TS2322"}, "--types", cache)
		wantUnparsed(test, output, filepath.ToSlash("source/Broken.ts"))
	}
}
