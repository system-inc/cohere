package program

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"testing"
)

// Only a file whose own check gave up on a type is checked again on every other checker, and one nobody has checked.
// One that expects an ordinary error is known to be whole once it is checked, and a second walk changes neither.
func TestOnlyAFileThatGaveUpIsCheckedAgain(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	for name, text := range map[string]string{
		"tsconfig.json": `{ "compilerOptions": { "noEmit": true, "strict": true, "types": [] }, "include": ["*.ts"] }`,
		"deep.ts": "type Deep<Size extends number, Held extends unknown[] = []> =\n" +
			"    Held['length'] extends Size ? Held : Deep<Size, [...Held, 0]> & { deep: Size };\n" +
			"// @ts-expect-error: deeper than the checker goes\nexport type Held = Deep<5000>;\n",
		"ordinary.ts": "// @ts-expect-error: a number is no string\nexport const wrong: string = 1;\n",
		"plain.ts":    "export const plain = 1;\n",
	} {
		if writeError := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); writeError != nil {
			test.Fatal(writeError)
		}
	}
	graph, buildError := Build(Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: root, Checkers: 1})
	if buildError != nil {
		test.Fatal(buildError)
	}
	graph.FusedCheck = NewFusedCheck()
	expected, expectedError := expectedErrorsOf(graph)
	if expectedError != nil {
		test.Fatal(expectedError)
	}
	wholeByName := func() map[string]bool {
		whole := map[string]bool{}
		for _, file := range expected.files {
			whole[filepath.Base(file.sourceFile.FileName().AsString())] = file.isWhole.Load()
		}
		return whole
	}
	if whole := wholeByName(); len(whole) != 2 || whole["deep.ts"] || whole["ordinary.ts"] {
		test.Fatalf("before any check these are known to be whole: %v, want neither of two", whole)
	}
	for _, step := range []string{"the first walk", "a second"} {
		for _, sourceFile := range graph.ProjectFiles() {
			expected.during(context.Background(), checkPass{sourceFile, sourceFile}, func() {
				graph.FusedCheck.checkFile(context.Background(), graph, sourceFile, sourceFile)
			})
		}
		if whole := wholeByName(); whole["deep.ts"] || !whole["ordinary.ts"] {
			test.Errorf("after %s these are known to be whole: %v, want ordinary.ts alone", step, whole)
		}
	}
}

// Plain JavaScript is among the files each checker is told of only where a file the project hears of can see it, since
// its errors stop no rule anywhere else. In a project of JavaScript alone that is none, so none is
// checked by another's checker.
func TestPlainJavaScriptNobodyHeardSeesIsNoExpectedError(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		files map[string]string
		want  int
	}{
		"JavaScript alone":     {map[string]string{}, 0},
		"TypeScript beside it": {map[string]string{"/project/apart.ts": "export const apart = 1;\n"}, 0},
		"TypeScript that imports one": {
			map[string]string{"/project/uses.ts": "import { one } from './one';\nexport const uses = one;\n"}, 2,
		},
	} {
		files := map[string]string{
			"/project/tsconfig.json": `{"compilerOptions": {"allowJs": true, "noEmit": true},
				"include": ["*.js", "*.ts"]}`,
			"/project/one.js":   "import { two } from './two';\nexport const one = two;\n",
			"/project/two.js":   "export const two = 2;\n",
			"/project/three.js": "export const three = 3;\n",
		}
		maps.Copy(files, row.files)
		graph, buildError := Build(Options{
			ConfigurationFileName: "/project/tsconfig.json", CurrentDirectory: "/project",
			FileSystem: NewMemoryFileSystem(files), Checkers: 2,
		})
		if buildError != nil {
			test.Fatal(buildError)
		}
		graph.FusedCheck = NewFusedCheck()
		expected, expectedError := expectedErrorsOf(graph)
		if expectedError != nil {
			test.Fatal(expectedError)
		}
		if len(expected.files) != row.want {
			test.Errorf("%s: %d files are told of, want %d", name, len(expected.files), row.want)
		}
	}
}
