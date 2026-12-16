package program_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// runtimeConfiguration is a runtime's tsconfig: verbatimModuleSyntax set, and an include that matches every file, so
// a program built from roots shows that the roots, not the include, decide what it holds.
const runtimeConfiguration = `{"compilerOptions":{"strict":true,"module":"esnext","moduleResolution":"bundler",` +
	`"target":"es2022","noEmit":true,"verbatimModuleSyntax":true},"include":["*.ts"]}`

// reachFixture is one root importing a module in each form, every target a file of its own, so each form's verdict is
// one file in or out of the reach. Under verbatimModuleSyntax the compiler emits `import {} from './specifierType'`
// for `import { type ... }` and `export {} from './exportSpecifierType'` for `export { type ... }`, so both still
// load their module; the forms marked `type` as a whole are dropped (tsc 7.1.1-rc's own emit, read on #zbed9xx).
var reachFixture = map[string]string{
	"tsconfig.json": runtimeConfiguration,
	"root.ts": strings.Join([]string{
		"import { value } from './runtime';",
		"import type { Named } from './typeOnly';",
		"import { type Specified } from './specifierType';",
		"export type * from './exportTypeStar';",
		"export type { Exported } from './exportTypeNamed';",
		"export { type Reexported } from './exportSpecifierType';",
		"import './sideEffect';",
		"export const load = () => import('./dynamic');",
		"export const unread = (name: string) => import(name);",
		"export type Imported = import('./importType').Imported;",
		"export const used: Named | Specified | number = value;",
		"",
	}, "\n"),
	"runtime.ts":             "import { deep } from './deep';\nexport const value = deep;\n",
	"deep.ts":                "export const deep = 1;\n",
	"typeOnly.ts":            "export type Named = number;\n",
	"specifierType.ts":       "export type Specified = number;\n",
	"exportTypeStar.ts":      "export type Starred = number;\n",
	"exportTypeNamed.ts":     "export type Exported = number;\n",
	"exportSpecifierType.ts": "export type Reexported = number;\n",
	"sideEffect.ts":          "export {};\n",
	"dynamic.ts":             "export const loaded = 1;\n",
	"importType.ts":          "export type Imported = number;\n",
	"unreached.ts":           "export const nobody = 1;\n",
}

// buildFromRoots builds the tsconfig in directory with roots, the file names given relative to it.
func buildFromRoots(test *testing.T, directory string, roots ...string) (*program.Graph, error) {
	test.Helper()
	absolute := make([]string, len(roots))
	for index, root := range roots {
		absolute[index] = filepath.Join(directory, root)
	}
	return program.Build(program.Options{
		ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
		CurrentDirectory:      directory,
		Roots:                 absolute,
	})
}

// A runtime reaches what its roots load at run time, and only that: each import form lands in or out exactly, the
// walk follows a reached file's own imports, and an `import()` of a name the compiler can't read is returned as a
// gap with its place, never dropped.
func TestARuntimeReachesWhatItsRootsLoadAtRunTime(test *testing.T) {
	test.Parallel()
	directory := writeProject(test, reachFixture)
	graph, buildError := buildFromRoots(test, directory, "root.ts")
	if buildError != nil {
		test.Fatalf("building from a root: %v", buildError)
	}
	reach, reachError := graph.RunTimeReach([]string{filepath.Join(directory, "root.ts")})
	if reachError != nil {
		test.Fatal(reachError)
	}
	var reached []string
	for fileName := range reach.Files {
		reached = append(reached, filepath.Base(fileName))
	}
	slices.Sort(reached)
	want := []string{"deep.ts", "dynamic.ts", "exportSpecifierType.ts", "root.ts", "runtime.ts", "sideEffect.ts",
		"specifierType.ts"}
	if !slices.Equal(reached, want) {
		test.Errorf("the reach is %v, want %v", reached, want)
	}
	if len(reach.UnresolvedDynamicImports) != 1 {
		test.Fatalf("the unresolved dynamic imports are %+v, want the one `import(name)`",
			reach.UnresolvedDynamicImports)
	}
	if gap := reach.UnresolvedDynamicImports[0]; filepath.Base(gap.File) != "root.ts" || gap.Line != 9 ||
		gap.Specifier != "name" {
		test.Errorf("the gap is %+v, want root.ts line 9 naming `name`", gap)
	}
}

// A program built from roots holds their closure, not the tsconfig's include: a file the include matches and nothing
// imports stays out, and the project files are the roots.
func TestAProgramBuiltFromRootsHoldsTheirClosureAlone(test *testing.T) {
	test.Parallel()
	directory := writeProject(test, reachFixture)
	graph, buildError := buildFromRoots(test, directory, "root.ts")
	if buildError != nil {
		test.Fatal(buildError)
	}
	if graph.Program.GetSourceFile(tspath.RootedFilePath(filepath.Join(directory, "unreached.ts"))) != nil {
		test.Error("a file the include matches and no root imports is in the program")
	}
	if files := graph.ProjectFiles(); len(files) != 1 || filepath.Base(files[0].FileName().AsString()) != "root.ts" {
		test.Errorf("the project files are %d, want the one root", len(files))
	}
}

// Roots are refused where the reach could not be read honestly, or where there is nothing to build.
func TestRootsAreRefusedWhereTheReachCannotBeRead(test *testing.T) {
	test.Parallel()
	test.Run("a tsconfig without verbatimModuleSyntax", func(test *testing.T) {
		test.Parallel()
		directory := writeProject(test, map[string]string{
			"tsconfig.json": strings.Replace(runtimeConfiguration, `,"verbatimModuleSyntax":true`, "", 1),
			"root.ts":       "export const value = 1;\n",
		})
		_, buildError := buildFromRoots(test, directory, "root.ts")
		if buildError == nil || !strings.Contains(buildError.Error(), "verbatimModuleSyntax") ||
			!strings.Contains(buildError.Error(), "tsconfig.json") {
			test.Errorf("a runtime's tsconfig without verbatimModuleSyntax built, or was refused as %v", buildError)
		}
	})
	test.Run("no roots", func(test *testing.T) {
		test.Parallel()
		directory := writeProject(test, reachFixture)
		if _, buildError := buildFromRoots(test, directory); buildError == nil {
			test.Error("a program with an empty root list built")
		}
	})
	test.Run("a relative root", func(test *testing.T) {
		test.Parallel()
		directory := writeProject(test, reachFixture)
		_, buildError := program.Build(program.Options{
			ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
			CurrentDirectory:      directory,
			Roots:                 []string{"root.ts"},
		})
		if buildError == nil {
			test.Error("a relative root built")
		}
	})
	test.Run("a reach from a file the program doesn't hold", func(test *testing.T) {
		test.Parallel()
		directory := writeProject(test, reachFixture)
		graph, buildError := buildFromRoots(test, directory, "root.ts")
		if buildError != nil {
			test.Fatal(buildError)
		}
		if _, reachError := graph.RunTimeReach([]string{filepath.Join(directory, "unreached.ts")}); reachError == nil {
			test.Error("a reach started from a file the program doesn't hold")
		}
	})
}
