package driver

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A file the project imports and its tsconfig doesn't name is type-checked as TypeScript checks it (#g5ktq4v). Its
// errors went unsaid, and one that doesn't parse hid every other type error of the project, so a run was green where
// `tsc` was not.

// importingTsconfig includes src alone, with options added to what every project here sets.
func importingTsconfig(options string) string {
	return `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
		`"moduleResolution":"bundler","resolveJsonModule":true,"lib":["ES2022"],"types":[],` + options +
		`},"include":["src"]}`
}

const (
	importedHandler = "export interface Handler {\n    run: (value: string | number) => void;\n}\n"
	// importedCaller doesn't fit importedHandler, TS2322 on its line 4, and fits narrowHandler.
	importedCaller = "import type { Handler } from '../src/Handler';\n\nexport const narrow: Handler = {\n" +
		"    run: function (value: string): void {\n        value.trim();\n    },\n};\n"
	narrowHandler = "export interface Handler {\n    run: (value: string) => void;\n}\n"
	importedEntry = "import { narrow } from '../outside/Caller';\n\nexport const entry = narrow;\n"
	wrongNumber   = "export const wrong: number = 'text';\n"
)

// writeImportingProject writes files over a project that includes src alone, and returns its real path.
func writeImportingProject(test *testing.T, files map[string]string) string {
	test.Helper()
	root := realTemporaryDirectory(test)
	tree := map[string]string{
		"tsconfig.json": importingTsconfig(`"skipLibCheck":true`),
		".gitignore":    ".cache/\nnode_modules/\n",
	}
	maps.Copy(tree, files)
	writeTree(test, root, tree)
	return root
}

// typeErrorPlaces is each type error of a `--json` run as its path and code, in order.
func typeErrorPlaces(test *testing.T, root string, output string) []string {
	test.Helper()
	places := []string{}
	for _, found := range typeErrorsIn(test, root, output) {
		places = append(places, found.Path+" "+found.Rule)
	}
	slices.Sort(places)
	return places
}

// wantTypeErrors runs cohere in root and holds it to exactly want, each a path and a code. It holds a run with errors
// to exiting 1, and a run of types alone to exiting 0 with none, since any other has more to find in these projects.
func wantTypeErrors(test *testing.T, root string, want []string, arguments ...string) string {
	test.Helper()
	output, code := runInProcess(test, root, nil, append([]string{"--json"}, arguments...)...)
	if got := typeErrorPlaces(test, root, output); !slices.Equal(got, want) {
		test.Errorf("cohere %s reported %q, want %q:\n%s", strings.Join(arguments, " "), got, want, output)
	}
	if hasErrors := len(want) > 0; hasErrors && code != 1 ||
		!hasErrors && code != 0 && slices.Contains(arguments, "--types") {
		test.Errorf("cohere %s exited %d over %d errors:\n%s", strings.Join(arguments, " "), code, len(want), output)
	}
	return output
}

func TestAnImportedFileIsTypeChecked(test *testing.T) {
	test.Parallel()
	const installedEntry = "import { wrong } from 'installed';\n\nexport const entry = wrong;\n"
	installed := func(types string) string {
		return `{"name":"installed","version":"1.0.0","types":"` + types + `"}`
	}
	for _, testCase := range []struct {
		name     string
		files    map[string]string
		links    map[string]string
		want     []string
		imported int
	}{
		{
			name: "one a project file imports",
			files: map[string]string{
				"src/Handler.ts": importedHandler, "outside/Caller.ts": importedCaller, "src/Entry.ts": importedEntry,
			},
			want: []string{"outside/Caller.ts TS2322"}, imported: 1,
		},
		{
			name: "one another imported file imports",
			files: map[string]string{
				"src/Entry.ts":    "import { deep } from '../outside/Near';\n\nexport const entry = deep;\n",
				"outside/Near.ts": "import { wrong } from './Far';\n\nexport const deep = wrong;\n",
				"outside/Far.ts":  wrongNumber,
			},
			want: []string{"outside/Far.ts TS2322"}, imported: 2,
		},
		{
			name: "one that doesn't parse",
			files: map[string]string{
				"src/Entry.ts":      "import { broken } from '../outside/Broken';\n\nexport const entry = broken;\n",
				"outside/Broken.ts": "export const broken = ;\n",
			},
			want: []string{"outside/Broken.ts TS1109"}, imported: 1,
		},
		{
			name: "a JSON module that doesn't parse",
			files: map[string]string{
				"src/Entry.ts":      "import data from '../outside/data.json';\n\nexport const entry = data;\n",
				"outside/data.json": "{ \"a\": 1 \"b\": 2 }\n",
			},
			want: []string{"outside/data.json TS1005"}, imported: 1,
		},
		{
			name: "a JSON module that parses",
			files: map[string]string{
				"src/Entry.ts":      "import data from '../outside/data.json';\n\nexport const entry = data;\n",
				"outside/data.json": "{ \"a\": 1 }\n",
			},
		},
		{
			name: "a declaration skipLibCheck leaves out",
			files: map[string]string{
				"src/Entry.ts":       "import type { A } from '../outside/types';\n\nexport const entry: A = 1;\n",
				"outside/types.d.ts": "export type A = Missing | number;\n",
			},
		},
		{
			name: "a declaration checked without skipLibCheck",
			files: map[string]string{
				"tsconfig.json":      importingTsconfig(`"skipLibCheck":false`),
				"src/Entry.ts":       "import type { A } from '../outside/types';\n\nexport const entry: A = 1;\n",
				"outside/types.d.ts": "export type A = Missing | number;\n",
			},
			want: []string{"outside/types.d.ts TS2304"}, imported: 1,
		},
		{
			name: "an installed package's source",
			files: map[string]string{
				"src/Entry.ts":                        installedEntry,
				"node_modules/installed/package.json": installed("index.ts"),
				"node_modules/installed/index.ts":     wrongNumber,
			},
		},
		{
			name: "an installed package's source, imported by its path",
			files: map[string]string{
				"src/Entry.ts": strings.Replace(installedEntry, "'installed'",
					"'../node_modules/installed/index'", 1),
				"node_modules/installed/index.ts": wrongNumber,
			},
		},
		{
			// No import leads to it, so the compiler doesn't count it among the installed.
			name: "an installed file, referred to by its path",
			files: map[string]string{
				"src/Entry.ts": "/// <reference path=\"../node_modules/installed/global.ts\" />\n\n" +
					"export const entry = 1;\n",
				"node_modules/installed/global.ts": "const wrong: number = 'text';\n",
			},
		},
		{
			name: "a package of the repository's own, linked where packages are installed",
			files: map[string]string{
				"src/Entry.ts":                    installedEntry,
				"packages/installed/package.json": installed("index.ts"),
				"packages/installed/index.ts":     wrongNumber,
			},
			links: map[string]string{"node_modules/installed": "../packages/installed"},
			want:  []string{"packages/installed/index.ts TS2322"}, imported: 1,
		},
		{
			name: "one the settings ignore",
			files: map[string]string{
				"src/Entry.ts":     "import { wrong } from '../outside/Wrong';\n\nexport const entry = wrong;\n",
				"outside/Wrong.ts": wrongNumber,
				"Cohere.ts":        settings_fixture.CohereTypeScript(`{"ignorePatterns":["outside/**"]}`),
			},
		},
		{
			name: "one the settings ignore but for its types",
			files: map[string]string{
				"src/Entry.ts":     "import { wrong } from '../outside/Wrong';\n\nexport const entry = wrong;\n",
				"outside/Wrong.ts": wrongNumber,
				"Cohere.ts": settings_fixture.CohereTypeScript(
					`{"ignorePatterns":[{"pattern":"outside/**","check":"Types","reason":"Read by the types alone."}]}`),
			},
			want: []string{"outside/Wrong.ts TS2322"}, imported: 1,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			root := writeImportingProject(test, testCase.files)
			for link, target := range testCase.links {
				path := filepath.Join(root, link)
				if createError := os.MkdirAll(filepath.Dir(path), 0o755); createError != nil {
					test.Fatal(createError)
				}
				if linkError := os.Symlink(target, path); linkError != nil {
					test.Fatal(linkError)
				}
			}
			want := append([]string{}, testCase.want...)
			output := wantTypeErrors(test, root, want, "--types", "--no-cache")
			if got := checkIgnoreSummary(test, output).TypesOnly; got != testCase.imported {
				test.Errorf("%d files counted as types-only, want %d", got, testCase.imported)
			}
			// The first run records, the second replays the whole run, and one after an edit replays by file.
			wantTypeErrors(test, root, want, "--types")
			wantTypeErrors(test, root, want, "--types")
			writeTree(test, root, map[string]string{"src/New.ts": "export const added = 1;\n"})
			wantTypeErrors(test, root, want, "--types")
			wantTypeErrors(test, root, want, "--no-fix")
		})
	}
}

// An edit to a file the tsconfig names can break one it doesn't, and mend it, and a cached run says so both times.
func TestAnImportedFileIsCheckedAgainWhenWhatItImportsChanges(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"src/Handler.ts": narrowHandler, "outside/Caller.ts": importedCaller, "src/Entry.ts": importedEntry,
	}
	for _, name := range []string{"One", "Two", "Three", "Four", "Five", "Six"} {
		files["src/"+name+".ts"] = "export const value = 1;\n"
	}
	root := writeImportingProject(test, files)
	broken := []string{"outside/Caller.ts TS2322"}
	for _, arguments := range [][]string{{"--types"}, {"--no-fix"}} {
		wantTypeErrors(test, root, []string{}, arguments...)
		writeTree(test, root, map[string]string{"src/Handler.ts": importedHandler})
		wantTypeErrors(test, root, broken, arguments...)
		// An edit to a file it can't see leaves its error said.
		writeTree(test, root, map[string]string{"src/One.ts": "export const value = 2;\n"})
		wantTypeErrors(test, root, broken, arguments...)
		writeTree(test, root, map[string]string{"src/Handler.ts": narrowHandler})
		wantTypeErrors(test, root, []string{}, arguments...)
		writeTree(test, root, map[string]string{"src/One.ts": "export const value = 1;\n"})
		wantTypeErrors(test, root, []string{}, arguments...)
	}
	// With nothing it can see changed it is replayed as the project's own files are: all nine but the one edited.
	writeTree(test, root, map[string]string{"src/One.ts": "export const value = 3;\n"})
	output, _ := runCohereInProcess(test, root, "--types")
	if !strings.Contains(output, "8 of 9 files' semantic diagnostics replayed") {
		test.Errorf("the imported file wasn't replayed:\n%s", output)
	}
}

// A run over one file reports an imported file that sees it, no other, and follows imports through one.
func TestARunOverOneFileFollowsImportsThroughAnImportedFile(test *testing.T) {
	test.Parallel()
	root := writeImportingProject(test, map[string]string{
		"src/Handler.ts":       importedHandler,
		"outside/Caller.ts":    importedCaller,
		"src/Entry.ts":         importedEntry,
		"outside/Forwarded.ts": "export type { Handler } from '../src/Handler';\n",
		"src/Through.ts": "import type { Handler } from '../outside/Forwarded';\n\n" +
			"export const through: Handler = { run: 1 };\n",
		"src/Apart.ts":     "import { wrong } from '../outside/Wrong';\n\nexport const apart = wrong;\n",
		"outside/Wrong.ts": wrongNumber,
	})
	reached := []string{"outside/Caller.ts TS2322", "src/Through.ts TS2322"}
	for _, cache := range []string{"--no-cache", "--types"} {
		wantTypeErrors(test, root, reached, "--types", cache, "src/Handler.ts")
		wantTypeErrors(test, root, []string{}, "--types", cache, "src/Apart.ts")
		wantTypeErrors(test, root, []string{"outside/Wrong.ts TS2322"}, "--types", cache, "src/Apart.ts",
			"outside/Wrong.ts")
	}
	// A path that names no file of the project is refused still, though something in the project imports it.
	if output, code := runCohereInProcess(test, root, "--types", "outside/Wrong.ts"); code == 0 {
		test.Errorf("a run over a file outside the project passed:\n%s", output)
	}
}

// An imported file in a repository of its own is judged by that repository's ignores, and by those enclosing it.
func TestAnImportedFileOfANestedRepositoryKeepsItsIgnores(test *testing.T) {
	test.Parallel()
	const kept = "library/source/Wrong.ts TS2322"
	for _, testCase := range []struct {
		name     string
		settings map[string]string
		want     []string
	}{
		{"none", nil, []string{kept}},
		{"its own", map[string]string{"library/Cohere.ts": `{"ignorePatterns":["source/Wrong.ts"]}`}, []string{}},
		{"its own of another file", map[string]string{"library/Cohere.ts": `{"ignorePatterns":["source/Other.ts"]}`},
			[]string{kept}},
		{"the root's", map[string]string{"Cohere.ts": `{"ignorePatterns":["library/**"]}`}, []string{}},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{
				".git/HEAD":         "ref: refs/heads/main\n",
				"library/.git/HEAD": "ref: refs/heads/main\n",
				"src/Entry.ts": "import { other } from '../library/source/Other';\n" +
					"import { wrong } from '../library/source/Wrong';\n\nexport const entry = [other, wrong];\n",
				"library/source/Other.ts": "export const other = 1;\n",
				"library/source/Wrong.ts": wrongNumber,
			}
			for name, settings := range testCase.settings {
				files[name] = settings_fixture.CohereTypeScript(settings)
			}
			root := writeImportingProject(test, files)
			wantTypeErrors(test, root, testCase.want, "--types", "--no-cache")
			wantTypeErrors(test, root, testCase.want, "--types")
			writeTree(test, root, map[string]string{"src/New.ts": "export const added = 1;\n"})
			wantTypeErrors(test, root, testCase.want, "--types")
			wantTypeErrors(test, root, testCase.want, "--no-fix")
		})
	}
}

// Of several projects, the one whose tsconfig names a file reports it, and one that only imports it doesn't say it
// again. Where none that runs names it, the importer reports it, one edit of the other's tsconfig later included.
func TestAnImportedFileAnotherProjectHoldsIsThatProjectsToReport(test *testing.T) {
	test.Parallel()
	run := inProcessRun{children: buildCohere(test)}
	root := realTemporaryDirectory(test)
	writeTree(test, root, map[string]string{
		".gitignore":           ".cache/\n",
		"web/tsconfig.json":    importingTsconfig(`"skipLibCheck":true`),
		"web/src/Entry.ts":     "import { wrong } from '../../shared/src/Wrong';\n\nexport const entry = wrong;\n",
		"shared/tsconfig.json": importingTsconfig(`"skipLibCheck":true`),
		"shared/src/Wrong.ts":  wrongNumber,
		"shared/src/Right.ts":  "export const right = 1;\n",
	})
	want := func(when string, directory string, arguments ...string) {
		test.Helper()
		output, code := runInProcessAs(test, run, directory, nil, append([]string{"--json"}, arguments...)...)
		if got := strings.Count(output, `"rule":"TS2322"`); got != 1 || code != 1 {
			test.Errorf("%s: %d TS2322 and exit %d, want one and 1:\n%s", when, got, code, output)
		}
	}
	want("cold", root, "--types", "--no-cache")
	want("recording types", root, "--types")
	// A run given neither flag is the one replayed whole, so it alone can miss an edit nobody told its cache of.
	want("recording the run", root, "--no-fix")
	want("the importer alone", filepath.Join(root, "web"), "--types")
	writeTree(test, root, map[string]string{
		"shared/tsconfig.json": strings.Replace(importingTsconfig(`"skipLibCheck":true`), `["src"]`,
			`["src/Right.ts"]`, 1),
	})
	want("once the holder names it no more", root, "--types")
	want("the run replayed once the holder names it no more", root, "--no-fix")
}

// A run that left out every file of the project's own has checked nothing of it, whatever those files import.
func TestImportedFilesAloneAreNoProjectChecked(test *testing.T) {
	test.Parallel()
	root := writeImportingProject(test, map[string]string{
		"src/Entry.ts":     "import { right } from '../outside/Right';\n\nexport const entry = right;\n",
		"outside/Right.ts": "export const right = 1;\n",
		"Cohere.ts":        settings_fixture.CohereTypeScript(`{"ignorePatterns":["src/**"]}`),
	})
	output, code := runInProcess(test, root, nil, "--json", "--types")
	if summary := checkIgnoreSummary(test, output); code != 1 || !summary.Gaps.NothingToCheck {
		test.Errorf("the run exited %d and says it had something to check %t:\n%s", code,
			!summary.Gaps.NothingToCheck, output)
	}
}

// Each runtime that holds an imported file checks it under its own globals, as it does the project's own files.
func TestARuntimeChecksTheImportedFilesItHolds(test *testing.T) {
	test.Parallel()
	settings := `{` + twoRuntimes + `}`
	files := map[string]string{
		"source/Page.tsx": "'use client';\n\nimport { title } from '../outside/Title';\n\n" +
			"export const page = title();\n",
		"source/tools/Read.ts": "import { read } from '../../outside/Read';\n\nexport const text = read();\n",
		"outside/Title.ts":     "export function title(): string {\n    return document.title;\n}\n",
		"outside/Read.ts": "import { readFileSync } from 'node:fs';\n\n" +
			"export function read(): string {\n    return readFileSync('a');\n}\n",
	}
	root := writeRuntimesProject(test, settings, files)
	wantTypeErrors(test, root, []string{}, "--types", "--no-cache")
	wantTypeErrors(test, root, []string{}, "--types")

	writeTree(test, root, map[string]string{
		"outside/Title.ts": "export function title(): string {\n    return document.childElementCount;\n}\n",
	})
	for _, cache := range []string{"--no-cache", "--types"} {
		output := wantTypeErrors(test, root, []string{"outside/Title.ts TS2322"}, "--types", cache)
		if errors := typeErrorsIn(test, root, output); len(errors) == 1 &&
			!slices.Equal(errors[0].Runtimes, []string{"WebBrowser"}) {
			test.Errorf("the error names the runtimes %q, want WebBrowser", errors[0].Runtimes)
		}
	}
}
