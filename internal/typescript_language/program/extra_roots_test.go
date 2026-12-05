package program

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// extraRootsPrelude is where an embedder's declaration is named here, a path no disk holds, so a build that read
// it from disk would fail to find it.
const extraRootsPrelude = "/adamic-prelude/prelude.d.ts"

// extraRootsConfiguration names one file, which calls what only the prelude declares.
const extraRootsConfiguration = `{
    "compilerOptions": {"strict": true, "noEmit": true, "lib": ["ES2022"], "types": []},
    "files": ["Index.ts"]
}`

// A declaration an embedder hands the program (#d0m9ewb) is seen by the file the tsconfig names, served from
// memory at a path no disk holds, and is no project file: the tsconfig named one file and ProjectFiles is that
// one. Without it the same file is a TS2304, so the declaration is what the check read.
func TestAnExtraRootIsADeclarationTheProjectSeesAndNeverAProjectFile(test *testing.T) {
	test.Parallel()
	if _, statError := os.Stat(extraRootsPrelude); statError == nil {
		test.Fatalf("%s exists on this disk, so this test cannot tell memory from disk", extraRootsPrelude)
	}
	directory := writeMismatchFixture(test, map[string]string{
		"tsconfig.json": extraRootsConfiguration,
		"Index.ts":      "export const greeting: number = preludeGreeting();\n",
	})
	prelude := []RootDeclaration{{
		Name:     extraRootsPrelude,
		Contents: []byte("declare function preludeGreeting(): number;\n"),
	}}

	for name, testCase := range map[string]struct {
		roots     []RootDeclaration
		wantCodes []int32
	}{
		"with the prelude":    {prelude, nil},
		"without the prelude": {nil, []int32{2304}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			graph, buildError := Build(Options{
				ConfigurationFileName: "tsconfig.json",
				CurrentDirectory:      directory,
				ExtraRoots:            testCase.roots,
			})
			if buildError != nil {
				test.Fatalf("building: %v", buildError)
			}
			projectFiles := graph.ProjectFiles()
			if len(projectFiles) != 1 || !strings.HasSuffix(projectFiles[0].FileName().AsString(), "/Index.ts") {
				test.Fatalf("ProjectFiles is %d files, want Index.ts alone", len(projectFiles))
			}
			parts := graph.AllDiagnosticParts(context.Background())
			var codes []int32
			for _, diagnostics := range [][]*ast.Diagnostic{parts.Syntactic, parts.Bind, parts.Semantic} {
				for _, diagnostic := range diagnostics {
					codes = append(codes, diagnostic.Code())
				}
			}
			if len(codes) != len(testCase.wantCodes) ||
				(len(codes) > 0 && codes[0] != testCase.wantCodes[0]) {
				test.Fatalf("the check reported codes %v, want %v", codes, testCase.wantCodes)
			}
		})
	}
}

// An extra root's name must be an absolute path, and one name names one declaration, so a relative name and a
// repeated one are refused before anything is built.
func TestAnExtraRootIsRefusedForARelativeOrRepeatedName(test *testing.T) {
	test.Parallel()
	directory := writeMismatchFixture(test, map[string]string{
		"tsconfig.json": extraRootsConfiguration,
		"Index.ts":      "export const greeting = 1;\n",
	})
	declaration := []byte("declare const preludeValue: number;\n")
	for name, testCase := range map[string]struct {
		roots []RootDeclaration
		want  string
	}{
		"relative": {[]RootDeclaration{{Name: "prelude.d.ts", Contents: declaration}}, "not an absolute path"},
		"repeated": {
			[]RootDeclaration{
				{Name: extraRootsPrelude, Contents: declaration},
				{Name: extraRootsPrelude, Contents: declaration},
			},
			"two extra root declarations",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			_, buildError := Build(Options{
				ConfigurationFileName: "tsconfig.json",
				CurrentDirectory:      directory,
				ExtraRoots:            testCase.roots,
			})
			if buildError == nil || !strings.Contains(buildError.Error(), testCase.want) {
				test.Fatalf("got %v, want a refusal saying %q", buildError, testCase.want)
			}
		})
	}
}
