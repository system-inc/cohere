package program_test

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// Two programs resolve imports alike while their tsconfigs differ only in what they type-check: lib, types,
// strictness and the tsconfig's own name. `paths`, the directory they resolve from, the module resolution and custom
// conditions each decide which file an import loads, so a difference in any of them is a difference (#zbed9xx).
func TestSameModuleResolutionIgnoresOnlyWhatChecks(test *testing.T) {
	test.Parallel()
	const shared = `"moduleResolution":"bundler","module":"esnext","target":"es2022","noEmit":true`
	paths := `"paths":{"#shared":["./source/shared/Web.ts"]}`
	root := writeProject(test, map[string]string{
		"source/index.ts": "export const index = 1;\n",
		"tsconfig.json":   `{"compilerOptions":{` + shared + `,"strict":true,"lib":["ES2022"]},"include":["source"]}`,
		"web.json": `{"compilerOptions":{` +
			shared +
			`,"strict":false,"lib":["ES2021","DOM"],"types":[]},"include":["source"]}`,
		"paths.json":        `{"compilerOptions":{` + shared + `,` + paths + `},"include":["source"]}`,
		"pathsAgain.json":   `{"compilerOptions":{` + shared + `,"strict":false,` + paths + `},"include":["source"]}`,
		"nested/paths.json": `{"compilerOptions":{` + shared + `,` + paths + `},"include":["../source"]}`,
		"conditions.json":   `{"compilerOptions":{` + shared + `,"customConditions":["browser"]},"include":["source"]}`,
		"resolution.json":   `{"compilerOptions":{"moduleResolution":"node16","module":"node16","target":"es2022","noEmit":true},"include":["source"]}`,
		// checkJs is blind, yet turns allowJs on where allowJs is unset, so JavaScript files resolve.
		"checkJs.json": `{"compilerOptions":{` + shared + `,"checkJs":true},"include":["source"]}`,
		"checkJsAllowed.json": `{"compilerOptions":{` + shared + `,"checkJs":true,"allowJs":false},` +
			`"include":["source"]}`,
		// With module unset, the target picks the module kind, which resolution reads.
		"es2015.json": `{"compilerOptions":{"moduleResolution":"bundler","target":"es2015","noEmit":true},` +
			`"include":["source"]}`,
		"es2022.json": `{"compilerOptions":{"moduleResolution":"bundler","target":"es2022","noEmit":true},` +
			`"include":["source"]}`,
	})
	read := func(name string) program.ProjectConfiguration {
		test.Helper()
		configuration, readError := program.ReadProjectConfiguration(filepath.Join(root, name))
		if readError != nil {
			test.Fatal(readError)
		}
		return configuration
	}
	for _, row := range []struct {
		left, right string
		same        bool
	}{
		{"tsconfig.json", "web.json", true},
		{"paths.json", "pathsAgain.json", true},
		{"tsconfig.json", "paths.json", false},
		{"paths.json", "nested/paths.json", false},
		{"tsconfig.json", "conditions.json", false},
		{"tsconfig.json", "resolution.json", false},
		{"tsconfig.json", "checkJs.json", false},
		{"tsconfig.json", "checkJsAllowed.json", true},
		{"es2015.json", "es2022.json", false},
	} {
		if got := program.SameModuleResolution(read(row.left).CompilerOptions,
			read(row.right).CompilerOptions); got != row.same {
			test.Errorf("%s against %s: SameModuleResolution is %t, want %t", row.left, row.right, got, row.same)
		}
	}
}

// A program's own type directives can hold a project file no import names only through a type root outside every
// node_modules directory, or a `types` entry written as a path. Packages under node_modules/@types are libraries.
func TestTypesBeyondLibrariesNamesOnlyTypesOutsideNodeModules(test *testing.T) {
	test.Parallel()
	const shared = `"moduleResolution":"bundler","module":"esnext","target":"es2022","noEmit":true`
	root := writeProject(test, map[string]string{
		"source/index.ts": "export const index = 1;\n",
		"default.json":    `{"compilerOptions":{` + shared + `,"types":["node"]},"include":["source"]}`,
		"typeRoots.json": `{"compilerOptions":{` + shared + `,"typeRoots":["./node_modules/@types","./types"]},` +
			`"include":["source"]}`,
		"libraryRoots.json": `{"compilerOptions":{` + shared + `,"typeRoots":["./node_modules/@types"]},` +
			`"include":["source"]}`,
		"pathTypes.json": `{"compilerOptions":{` + shared + `,"types":["./types/env"]},"include":["source"]}`,
	})
	for name, want := range map[string]bool{
		"default.json": false, "libraryRoots.json": false, "typeRoots.json": true, "pathTypes.json": true,
	} {
		configuration, readError := program.ReadProjectConfiguration(filepath.Join(root, name))
		if readError != nil {
			test.Fatal(readError)
		}
		if got := program.TypesBeyondLibraries(configuration.CompilerOptions); got != want {
			test.Errorf("%s: TypesBeyondLibraries is %t, want %t", name, got, want)
		}
	}
}
