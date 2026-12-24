package program_test

import (
	"path"
	"path/filepath"
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// seenProject is a project whose Shown.ts is seen by a file it names, one it imports from outside, and an installed
// one. Global.ts and the installed declarer.ts each declare a global.
func seenProject(test *testing.T) *program.Graph {
	test.Helper()
	root := writeProject(test, map[string]string{
		"tsconfig.json": `{"compilerOptions": {"noEmit": true, "skipLibCheck": true, "module": "esnext",` +
			` "moduleResolution": "bundler", "paths": {"app/*": ["./src/*"]}}, "include": ["src"]}`,
		"src/Shown.ts":                  "export interface Shown {\n    held: string;\n}\n",
		"src/Named.ts":                  "import type { Shown } from './Shown';\nexport type Named = Shown;\n",
		"src/Global.ts":                 "export {};\ndeclare global {\n    interface HeldByAll {\n        held: string;\n    }\n}\n",
		"src/Entry.ts":                  "export * from '../outside/Sees';\nexport * from '../outside/Blind';\nexport * from 'pkg';\n",
		"outside/Sees.ts":               "import type { Shown } from '../src/Shown';\nexport type Sees = Shown;\n",
		"outside/Blind.ts":              "export const blind = 1;\n",
		"node_modules/pkg/package.json": `{"name": "pkg", "version": "1.0.0", "types": "index.ts"}`,
		"node_modules/pkg/index.ts": "import type { Shown } from 'app/Shown';\n" +
			"export type Installed = Shown;\nexport * from './declarer';\n",
		"node_modules/pkg/declarer.ts": "export const declarer = 1;\n" +
			"declare global {\n    interface HeldByPackage {\n        held: string;\n    }\n}\n",
	})
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json", CurrentDirectory: root,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	return graph
}

// pathOf is the path of the graph's file with name.
func pathOf(test *testing.T, graph *program.Graph, name string) tspath.PathKey {
	test.Helper()
	for _, sourceFile := range graph.Program.GetSourceFiles() {
		if path.Base(sourceFile.FileName().AsString()) == name {
			return sourceFile.PathKey()
		}
	}
	test.Fatalf("the program has no %s", name)
	return ""
}

// A file the type check reports on was asked by a check that replays, so it is never among those left to ask, whether
// the tsconfig names it or a file it names imports it. One that sees none of the files is left out too, but for a file
// everyone sees, which leaves every other.
func TestTheUncheckedFilesThatSeeAFileLeaveOutThoseChecked(test *testing.T) {
	test.Parallel()
	graph := seenProject(test)
	imported := namesOf(graph.ImportedFiles())
	if want := []string{"Blind.ts", "Sees.ts"}; !slices.Equal(imported, want) {
		test.Fatalf("the project imports %v, want %v, so this proves nothing", imported, want)
	}
	for name, want := range map[string][]string{
		"Shown.ts":  {"index.ts"},
		"Named.ts":  nil,
		"Global.ts": {"declarer.ts", "index.ts"},
	} {
		see := graph.UncheckedFilesThatSee(map[tspath.PathKey]bool{pathOf(test, graph, name): true})
		if got := namesOf(see); !slices.Equal(got, want) {
			test.Errorf("%v are left to ask about %s, want %v", got, name, want)
		}
	}
}

// Everywhere is each file of the project that can change another's types without being imported, and no other: an empty
// one would let a fix break a file through a global and go unsaid, and one that held every file would hold every fix.
func TestOwnImportsKnowTheFilesSeenEverywhere(test *testing.T) {
	test.Parallel()
	graph := seenProject(test)
	if got, want := graph.OwnImports().Everywhere, []tspath.PathKey{pathOf(test, graph, "Global.ts")}; !slices.Equal(
		got, want) {
		test.Errorf("%v are seen everywhere, want %v", got, want)
	}
}

// namesOf is the base name of each of files, in order.
func namesOf(files []*ast.SourceFile) []string {
	var names []string
	for _, sourceFile := range files {
		names = append(names, path.Base(filepath.ToSlash(sourceFile.FileName().AsString())))
	}
	slices.Sort(names)
	return names
}
