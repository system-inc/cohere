package driver

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// mixedTreeFiles is a tree of several kinds of file, each shaped to give a different set of rules something to say:
// plain and type-aware TypeScript, React components, a Next route, Tailwind class lists, a script, a module with a
// type error and a declaration file. Many copies of the plain kinds, so each of the walk's workers has a group of its
// own and the others' files to steal.
func mixedTreeFiles() map[string]string {
	files := map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
			`"moduleResolution":"bundler","jsx":"react-jsx","allowJs":true,"checkJs":false},"include":["source","app"]}`,
		"package.json": `{"name":"mixed","private":true,"type":"module"}`,
		"source/shared.ts": "export async function load(): Promise<number> {\n    return 1;\n}\n" +
			"export type Either = string | 'literal';\n",
		"source/Wrong.ts":     "import { load } from './shared';\nexport const wrong: number = load();\n",
		"source/Script.js":    "var legacy = 1;\ndebugger;\nexport { legacy };\n",
		"source/Module.mts":   "export const moduleValue: any = JSON.parse('1');\n",
		"source/Ambient.d.ts": "declare const ambient: any;\nexport default ambient;\n",
		"source/Card.tsx": "import { useState } from 'react';\n" +
			"export function Card({ title }: { title: string }) {\n" +
			"    const [open, setOpen] = useState(false);\n" +
			"    return <div className=\"p-4 flex m-2 text-sm\" onClick={() => setOpen(!open)}>{title}</div>;\n}\n",
		"app/page.tsx": "export default function Page() {\n    return <main className=\"mx-auto p-8\">home</main>;\n}\n",
		"app/api/route.ts": "export async function GET() {\n    return new Response('ok');\n}\n" +
			"export const dynamic = 'force-dynamic';\n",
	}
	for index := range 24 {
		files[fmt.Sprintf("source/Task%02d.ts", index)] = "import { load } from './shared';\n" +
			"export async function run" + fmt.Sprint(index) + "(): Promise<void> {\n" +
			"    load();\n" +
			"    const value: any = JSON.parse('1');\n" +
			"    const kept: number = value;\n" +
			"    if (load()) {\n" +
			"        void kept;\n" +
			"    }\n" +
			"}\n"
	}
	return files
}

// walkMixedTree walks every project file of the mixed tree with every registered rule, on a program built with the
// given checker count, and returns each finding as one sorted line, so two walks compare as the text a reader sees.
func walkMixedTree(test *testing.T, directory string, checkers int, singleThreaded bool) ([]string, program.Result) {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json",
		CurrentDirectory:      directory,
		Checkers:              checkers,
		SingleThreaded:        singleThreaded,
	})
	if buildError != nil {
		test.Fatalf("building the mixed tree: %v", buildError)
	}
	if got := graph.Workers(); singleThreaded && got != 1 || !singleThreaded && got < min(checkers, 2) {
		test.Fatalf("asked for %d checkers (single threaded %v) and the walk has %d workers", checkers,
			singleThreaded, got)
	}
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), registry.All())
	if walkError != nil {
		test.Fatalf("walking the mixed tree: %v", walkError)
	}
	lines := make([]string, 0, len(result.Diagnostics))
	for _, diagnostic := range result.Diagnostics {
		fileName, line, column := diagnostic.Location()
		lines = append(lines, fmt.Sprintf("%s:%d:%d %s: %s", strings.TrimPrefix(fileName, directory), line, column,
			diagnostic.RuleName, diagnostic.Message.Description))
	}
	slices.Sort(lines)
	return lines, result
}

// Every registered rule lints a tree of several file kinds on many workers at once, and finds what it finds on one.
// A rule holding state shared between the files it walks, a package variable or a cache with no lock, is a data race
// here, red under -race, and a rule that lets one file's state reach another's gives a different set of findings on
// many workers than on one. It is the test a change to rules alone runs the driver's -race for, in place of the whole
// package (race_gated.go, #ed15d0h).
func TestEveryRegisteredRuleLintsAMixedTreeInParallel(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	for name, contents := range mixedTreeFiles() {
		path := filepath.Join(directory, filepath.FromSlash(name))
		if createError := os.MkdirAll(filepath.Dir(path), 0o755); createError != nil {
			test.Fatal(createError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}

	serial, _ := walkMixedTree(test, directory, 1, true)
	if len(serial) == 0 {
		test.Fatal("the serial walk found nothing, so a parallel walk that found nothing too proves nothing")
	}
	test.Logf("one worker: %d findings", len(serial))
	for _, checkers := range []int{4, 8, 16} {
		parallel, result := walkMixedTree(test, directory, checkers, false)
		if want := len(registry.All()); result.Coverage.RulesRun != want {
			test.Errorf("%d checkers: %d rules ran, and the registry holds %d", checkers, result.Coverage.RulesRun,
				want)
		}
		test.Logf("%d checkers: %d rules ran, %d findings", checkers, result.Coverage.RulesRun, len(parallel))
		if !slices.Equal(serial, parallel) {
			test.Errorf("%d checkers found %d findings and one found %d; only on one side:\n%s", checkers,
				len(parallel), len(serial), onlyOneSide(serial, parallel))
		}
	}
}

// onlyOneSide is the lines held by exactly one of the serial and the parallel walk, each marked with the side holding
// it, so a difference between two walks reads as the findings that moved and not as two long lists.
func onlyOneSide(serial []string, parallel []string) string {
	moved := []string{}
	for _, line := range serial {
		if !slices.Contains(parallel, line) {
			moved = append(moved, "serial   "+line)
		}
	}
	for _, line := range parallel {
		if !slices.Contains(serial, line) {
			moved = append(moved, "parallel "+line)
		}
	}
	return strings.Join(moved, "\n")
}
