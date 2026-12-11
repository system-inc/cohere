package driver

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// Every file walked on a checker other than its own finds exactly what its own checker finds: the same
// findings and the same type diagnostics. The walk lets a worker whose group is done take files from
// another group and walk and type-check them on its own checker (program.walkQueue, FusedCheck); this is the
// instrument that proves a file's answers do not depend on which checker gives them, by forcing every file
// to be stolen. The baseline is one checker, which steals nothing, and the forced runs have 4 and 12 checkers,
// each of which has met different files first (#tcbrgdx). The runs are in process, each given its checker count
// by the COHERE_TEST_CHECKERS instrument where a binary was given it by its `GOMAXPROCS`.
//
// A fixture with type-aware findings, one with a type error and one whose diagnostics depend on check order run.
func TestEveryFileWalkedOnAForeignCheckerFindsTheSame(test *testing.T) {
	test.Parallel()
	fixture := func(files map[string]string) string {
		root := test.TempDir()
		for name, contents := range files {
			path := filepath.Join(root, name)
			if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
				test.Fatal(createDirectoryError)
			}
			if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		}
		return root
	}
	common := map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext","moduleResolution":"bundler"},"include":["source"]}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{"@typescript-eslint/no-floating-promises":"error",` +
			`"@typescript-eslint/no-unsafe-assignment":"error",` +
			`"@typescript-eslint/no-misused-promises":"error","@typescript-eslint/no-redundant-type-constituents":"error"}}`),
	}
	findingsTree := map[string]string{}
	typeErrorTree := map[string]string{}
	for name, contents := range common {
		findingsTree[name], typeErrorTree[name] = contents, contents
	}
	// Enough files that every checker has a group, each reaching types through an import.
	for index := range 48 {
		name := filepath.Join("source", "f"+string(rune('a'+index%26))+string(rune('a'+index/26))+".ts")
		findingsTree[name] = "import { load } from './shared';\n" +
			"export async function run(): Promise<void> {\n" +
			"    load();\n" +
			"    const value: any = JSON.parse('1');\n" +
			"    const kept: number = value;\n" +
			"    if (load()) {\n" +
			"        void kept;\n" +
			"    }\n" +
			"}\n" +
			"export type Either = string | 'literal';\n"
		typeErrorTree[name] = "import { load } from './shared';\nexport const wrong: number = load();\n"
	}
	findingsTree["source/shared.ts"] = "export async function load(): Promise<number> {\n    return 1;\n}\n"
	typeErrorTree["source/shared.ts"] = findingsTree["source/shared.ts"]

	// A file whose type diagnostics depend on what its checker checked before it (#tcbrgdx, from types' review):
	// classVarianceResolveCircularity2 split across three files. tsgo single-threaded reports TS7022 at bar.ts:4:5
	// when foo.ts or use.ts is checked before bar.ts, and nothing when bar.ts goes first, because a checker's
	// diagnostics for a file include errors it recorded there while resolving other files. Which checker gets
	// which file decides whether it trips here, so a pass is weak evidence; a failure is upstream's order effect
	// in type resolution, not the walk's. anchor.ts gives the home run a line to compare.
	historyTree := map[string]string{
		"source/anchor.ts": "export const wrong: number = 'x';\n",
		"source/bar.ts":    "import { Foo, callme } from './foo';\nexport class Bar<T> {\n    num!: number;\n    Value = callme(new Foo(this)).bar.num;\n    Field: number = callme(new Foo(this)).bar.num;\n}\n",
		"source/foo.ts":    "import { Bar } from './bar';\nexport declare function callme(x: Foo<any>): Foo<any>;\nexport declare function callme(x: object): string;\nexport class Foo<T> {\n    bar!: Bar<T>;\n    constructor(bar: Bar<T>) {\n        this.bar = bar;\n    }\n}\n",
		"source/use.ts":    "import { Foo } from './foo';\nimport { Bar } from './bar';\nexport function f(x: Foo<string>, y: Bar<number>): Foo<unknown> { return x; }\n",
	}
	for name, contents := range common {
		historyTree[name] = contents
	}

	roots := map[string]string{
		"type-aware findings": fixture(findingsTree),
		"type errors":         fixture(typeErrorTree),
		"check history":       fixture(historyTree),
	}

	reported := regexp.MustCompile(`(?m)^\S+:\d+:\d+ - .*$`)
	moved := regexp.MustCompile(`foreign checkers: (\d+) of (\d+) files walked`)
	said := regexp.MustCompile(`checkers: (\d+), under COHERE_TEST_CHECKERS`)
	// checkers is the run's checker count (testCheckerCount).
	run := func(test *testing.T, root string, foreign bool, checkers string) []string {
		test.Helper()
		environment := []string{"COHERE_TEST_FOREIGN_CHECKERS=", "COHERE_TEST_CHECKERS=" + checkers}
		if foreign {
			environment[0] = "COHERE_TEST_FOREIGN_CHECKERS=1"
		}
		output, _ := runInProcess(test, root, environment, "--verbose", "--no-fix", "--no-cache")
		// The graph is built with the count asked: every root here holds at least four files, so a count up to four is
		// built as asked, and a larger one is clamped to the files and no lower. A count stuck at the build's default
		// says one number for 1, 4 and 12 alike, so it fails one of them.
		match := said.FindStringSubmatch(output)
		if match == nil {
			test.Fatalf("the run asked for %s checkers and never said how many it built:\n%s", checkers, output)
		}
		built, builtError := strconv.Atoi(match[1])
		asked, askedError := strconv.Atoi(checkers)
		if builtError != nil || askedError != nil || built > asked || built < min(asked, 4) {
			test.Fatalf("the run asked for %s checkers and built %s", checkers, match[1])
		}
		if foreign {
			// The instrument has to have moved the files, or an identical run proves nothing.
			if match := moved.FindStringSubmatch(output); match == nil || match[1] == "0" || match[1] != match[2] {
				test.Fatalf("the foreign run did not walk every file on a foreign checker (%v):\n%s", match, output)
			}
		}
		return reported.FindAllString(output, -1)
	}
	for name, root := range roots {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			home := run(test, root, false, "1")
			if len(home) == 0 {
				test.Fatalf("the home run reported nothing, so an identical foreign run proves nothing")
			}
			for _, checkers := range []string{"4", "12"} {
				foreign := run(test, root, true, checkers)
				if strings.Join(home, "\n") != strings.Join(foreign, "\n") {
					test.Fatalf(
						"walked on %s foreign checkers, %d lines differ from %d on one checker\n--- one checker\n%s\n--- foreign\n%s",
						checkers,
						len(foreign),
						len(home),
						strings.Join(home, "\n"),
						strings.Join(foreign, "\n"),
					)
				}
			}
			test.Logf("%d findings and type diagnostics, identical on 4 and 12 foreign checkers", len(home))
		})
	}
}
