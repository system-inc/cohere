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
	} {
		if got := program.SameModuleResolution(read(row.left).CompilerOptions,
			read(row.right).CompilerOptions); got != row.same {
			test.Errorf("%s against %s: SameModuleResolution is %t, want %t", row.left, row.right, got, row.same)
		}
	}
}
