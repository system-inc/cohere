package program_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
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

// ownedFixture is a root that loads one file at run time and names three by type alone: one of the project's, one a
// nearer tsconfig owns and so is left out of the project's files, and a library's declaration. A file of the project's
// that nothing imports stays out of the program.
var ownedFixture = map[string]string{
	"tsconfig.json": runtimeConfiguration,
	"root.ts": strings.Join([]string{
		"import { value } from './runtime';",
		"import type { Shape } from './shape';",
		"import type { Elsewhere } from './elsewhere';",
		"import type { Library } from 'library';",
		"export const used: Shape | Elsewhere | Library | number = value;",
		"",
	}, "\n"),
	"runtime.ts":                        "export const value = 1;\n",
	"shape.ts":                          "export type Shape = number;\n",
	"elsewhere.ts":                      "export type Elsewhere = number;\n",
	"unreached.ts":                      "export const nobody = 1;\n",
	"node_modules/library/package.json": `{"name":"library","types":"index.d.ts"}`,
	"node_modules/library/index.d.ts":   "export type Library = string;\n",
}

// buildOwning builds ownedFixture's root, handed the project files named, relative to directory.
func buildOwning(test *testing.T, directory string, projectFiles ...string) (*program.Graph, error) {
	test.Helper()
	names := make([]string, len(projectFiles))
	for index, projectFile := range projectFiles {
		names[index] = filepath.Join(directory, projectFile)
	}
	return program.Build(program.Options{
		ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
		CurrentDirectory:      directory,
		Roots:                 []string{filepath.Join(directory, "root.ts")},
		ProjectFileNames:      names,
	})
}

// A program built from roots and handed the project's files holds as its own every one of them it loads, the roots
// first, whether it loads the file at run time or names it by a type alone. A file it loads that is not among them,
// a library's declaration or a file a nearer tsconfig owns, is no project file, and one among them that it never
// loads is not in it at all.
func TestAProgramHandedTheProjectFileNamesHoldsEveryOneItLoads(test *testing.T) {
	test.Parallel()
	directory := writeProject(test, ownedFixture)
	graph, buildError := buildOwning(test, directory, "root.ts", "runtime.ts", "shape.ts", "unreached.ts")
	if buildError != nil {
		test.Fatal(buildError)
	}
	var projectFiles []string
	for _, sourceFile := range graph.ProjectFiles() {
		projectFiles = append(projectFiles, filepath.Base(sourceFile.FileName().AsString()))
	}
	if len(projectFiles) == 0 || projectFiles[0] != "root.ts" {
		test.Fatalf("the project files are %v, want the root first", projectFiles)
	}
	slices.Sort(projectFiles)
	if want := []string{"root.ts", "runtime.ts", "shape.ts"}; !slices.Equal(projectFiles, want) {
		test.Errorf("the project files are %v, want %v", projectFiles, want)
	}
	// By suffix, since the compiler names a package's file by its real path, and a temporary directory on macOS is
	// reached through a link (/var is /private/var).
	for _, held := range []string{"/elsewhere.ts", "/node_modules/library/index.d.ts"} {
		if !slices.ContainsFunc(graph.SourceFiles(), func(sourceFile *ast.SourceFile) bool {
			return strings.HasSuffix(sourceFile.FileName().AsString(), held)
		}) {
			test.Errorf("%s is not in the program, so its absence from the project files proves nothing", held)
		}
	}
}

// A program's import reach from a root is every file a program built from that root holds, read before that program
// exists: the files it loads at run time and those it names by a type alone, and none of a library's (#zbed9xx). Read
// from the whole project's program, it names the same project files the root's own program holds as its own.
func TestTheImportReachIsWhatAProgramFromTheRootsHolds(test *testing.T) {
	test.Parallel()
	directory := writeProject(test, ownedFixture)
	whole, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
		CurrentDirectory:      directory,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	reached, reachError := whole.ImportReach([]string{filepath.Join(directory, "root.ts")})
	if reachError != nil {
		test.Fatal(reachError)
	}
	var names []string
	for fileName := range reached {
		names = append(names, filepath.Base(fileName))
	}
	slices.Sort(names)
	// elsewhere.ts is the project's here, which the root's own program was told it is not; it still reaches it.
	if want := []string{"elsewhere.ts", "root.ts", "runtime.ts", "shape.ts"}; !slices.Equal(names, want) {
		test.Errorf("the import reach is %v, want %v", names, want)
	}
	rooted, buildError := buildOwning(test, directory, "root.ts", "runtime.ts", "shape.ts", "unreached.ts")
	if buildError != nil {
		test.Fatal(buildError)
	}
	for _, sourceFile := range rooted.ProjectFiles() {
		if !reached[sourceFile.FileName().AsString()] {
			test.Errorf("%s is the root's program's own, and not in the import reach", sourceFile.FileName())
		}
	}
}

// A file that names another by a `/// <reference path>` or `/// <reference types>` directive is said to carry one, and
// a file that only imports is not.
func TestAReachCarriesTheReferenceDirectivesOfItsFiles(test *testing.T) {
	test.Parallel()
	directory := writeProject(test, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"moduleResolution":"bundler","module":"esnext","noEmit":true,` +
			`"types":[]},"include":["*.ts"]}`,
		"plain.ts":       "import { shape } from './shape';\nexport const plain = shape;\n",
		"shape.ts":       "export const shape = 1;\n",
		"referencing.ts": "/// <reference path=\"./shape.ts\" />\nexport const referencing = 1;\n",
	})
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
		CurrentDirectory:      directory,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	for root, want := range map[string]bool{"plain.ts": false, "referencing.ts": true} {
		reached, reachError := graph.ImportReach([]string{filepath.Join(directory, root)})
		if reachError != nil {
			test.Fatal(reachError)
		}
		if got := graph.CarriesReferenceDirectives(reached); got != want {
			test.Errorf("the reach from %s carries a reference directive: %t, want %t", root, got, want)
		}
	}
}

// A program's type directives reach a project file when a type package they load leads to one, through its imports,
// whatever directory holds the package: here node_modules/@types/web-env imports source/shape.ts's type. A type
// package that leads nowhere in the project, and a program loading none, reach none.
func TestTypeDirectivesReachTheProjectFilesTheirPackagesImport(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		types string
		want  bool
	}{
		"Importing":  {types: `["web-env"]`, want: true},
		"Library":    {types: `["plain-env"]`, want: false},
		"NoPackages": {types: `[]`, want: false},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			// By its real path, since the compiler names a type package's file, and what it imports, by theirs, and a
			// temporary directory on macOS is reached through a link (/tmp is /private/tmp).
			directory, realPathError := filepath.EvalSymlinks(writeProject(test, map[string]string{
				"tsconfig.json": `{"compilerOptions":{"moduleResolution":"bundler","module":"esnext","noEmit":true,` +
					`"types":` + row.types + `},"include":["source"]}`,
				"source/index.ts": "export const index = 1;\n",
				"source/shape.ts": "export interface Shape {\n    size: number;\n}\n",
				"node_modules/@types/web-env/index.d.ts": "import type { Shape } from '../../../source/shape';\n" +
					"declare global {\n    var pageShape: Shape;\n}\n",
				"node_modules/@types/plain-env/index.d.ts": "declare global {\n    var plain: number;\n}\nexport {};\n",
			}))
			if realPathError != nil {
				test.Fatal(realPathError)
			}
			graph, buildError := program.Build(program.Options{
				ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
				CurrentDirectory:      directory,
			})
			if buildError != nil {
				test.Fatal(buildError)
			}
			if got := graph.TypeDirectivesReachProjectFiles(); got != row.want {
				test.Errorf("TypeDirectivesReachProjectFiles is %t, want %t", got, row.want)
			}
		})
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
	test.Run("a root the project file names leave out", func(test *testing.T) {
		test.Parallel()
		directory := writeProject(test, ownedFixture)
		_, buildError := buildOwning(test, directory, "runtime.ts", "shape.ts")
		if buildError == nil || !strings.Contains(buildError.Error(), filepath.Join(directory, "root.ts")) {
			test.Errorf("a root outside the project's files built, or was refused as %v", buildError)
		}
	})
	test.Run("project file names without roots", func(test *testing.T) {
		test.Parallel()
		directory := writeProject(test, ownedFixture)
		_, buildError := program.Build(program.Options{
			ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
			CurrentDirectory:      directory,
			ProjectFileNames:      []string{filepath.Join(directory, "root.ts")},
		})
		if buildError == nil || !strings.Contains(buildError.Error(), "no roots") {
			test.Errorf("project file names without roots built, or were refused as %v", buildError)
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

// A stop keeps a file, and what only it reaches, out of a reach, and never a root; a file another root reaches by a
// path past the stop is still reached, by the walk that does not stop.
func TestAReachStoppingAtAFileExcludesWhatOnlyItReaches(test *testing.T) {
	test.Parallel()
	directory := writeProject(test, map[string]string{
		"tsconfig.json": runtimeConfiguration,
		"route.ts":      "import { gate } from './gate';\nexport const route = gate;\n",
		"gate.ts":       "import { behind } from './behind';\nexport const gate = behind;\n",
		"behind.ts":     "export const behind = 1;\n",
		"page.ts":       "import { behind } from './behind';\nexport const page = behind;\n",
	})
	graph, buildError := buildFromRoots(test, directory, "route.ts", "page.ts")
	if buildError != nil {
		test.Fatal(buildError)
	}
	stopsAtGate := func(sourceFile *ast.SourceFile) bool {
		return filepath.Base(sourceFile.FileName().AsString()) == "gate.ts"
	}
	names := func(files map[string]bool) []string {
		var found []string
		for fileName := range files {
			found = append(found, filepath.Base(fileName))
		}
		slices.Sort(found)
		return found
	}
	route := []string{filepath.Join(directory, "route.ts")}
	stopped, reachError := graph.RunTimeReachStopping(route, stopsAtGate)
	if reachError != nil {
		test.Fatal(reachError)
	}
	if got := names(stopped.Files); !slices.Equal(got, []string{"route.ts"}) {
		test.Errorf("the run-time reach stopping at gate.ts is %v, want route.ts alone", got)
	}
	imported, importError := graph.ImportReachStopping(route, stopsAtGate)
	if importError != nil {
		test.Fatal(importError)
	}
	if got := names(imported); !slices.Equal(got, []string{"route.ts"}) {
		test.Errorf("the import reach stopping at gate.ts is %v, want route.ts alone", got)
	}
	rooted, rootedError := graph.RunTimeReachStopping([]string{filepath.Join(directory, "gate.ts")}, stopsAtGate)
	if rootedError != nil {
		test.Fatal(rootedError)
	}
	if got := names(rooted.Files); !slices.Equal(got, []string{"behind.ts", "gate.ts"}) {
		test.Errorf("a root the stop names is reached with %v, want gate.ts and behind.ts", got)
	}
}
