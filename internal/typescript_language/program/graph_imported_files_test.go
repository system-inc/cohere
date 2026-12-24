package program_test

import (
	"path"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// A file that another project of the run names is that project's to report, and one whose tsconfig can't be read holds
// what is under its folder. The other's tsconfig is an input of the build then, so an edit that lets go of the file is
// seen, and it isn't read for a program that imports no file from outside.
func TestAFileAnotherProjectNamesIsNotAmongTheImported(test *testing.T) {
	test.Parallel()
	const names = `{"compilerOptions": {"noEmit": true}, "include": ["src"]}`
	const wrong = "export const wrong: number = 'text';\n"
	const imports = "import { wrong } from '../../shared/src/wrong';\nexport const entry = wrong;\n"
	for name, row := range map[string]struct {
		shared string
		entry  string
		others []string
		want   []string
		isRead bool
	}{
		"no other project runs": {names, imports, nil, []string{"wrong.ts"}, false},
		"the other names it":    {names, imports, []string{"shared"}, nil, true},
		"the other names another": {
			`{"files": ["src/right.ts"]}`, imports, []string{"shared"}, []string{"wrong.ts"}, true,
		},
		"the other can't be read":     {`{"extends": "./gone.json"}`, imports, []string{"shared"}, nil, true},
		"nothing outside is imported": {names, "export const entry = 1;\n", []string{"shared"}, nil, false},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := writeProject(test, map[string]string{
				"web/tsconfig.json": names, "web/src/entry.ts": row.entry,
				"shared/tsconfig.json": row.shared, "shared/src/wrong.ts": wrong,
				"shared/src/right.ts": "export const right = 1;\n",
			})
			var others []string
			for _, other := range row.others {
				others = append(others, filepath.Join(root, other, "tsconfig.json"))
			}
			inputs := program.NewInputRecorder()
			graph, buildError := program.Build(program.Options{
				ConfigurationFileName: "tsconfig.json", CurrentDirectory: filepath.Join(root, "web"),
				OtherProjects: others, Inputs: inputs,
			})
			if buildError != nil {
				test.Fatal(buildError)
			}
			var imported []string
			for _, sourceFile := range graph.ImportedFiles() {
				imported = append(imported, path.Base(sourceFile.FileName().AsString()))
			}
			if !slices.Equal(imported, row.want) {
				test.Errorf("the imported files are %v, want %v", imported, row.want)
			}
			present, _, _ := inputs.Inputs()
			isRead := slices.Contains(present, filepath.ToSlash(filepath.Join(root, "shared", "tsconfig.json")))
			if isRead != row.isRead {
				test.Errorf("the other's tsconfig is an input of the build %t, want %t", isRead, row.isRead)
			}
		})
	}
}

// The project a file sits in the folder of is asked first, and no other once it holds the file. One in another folder
// that includes it is still found, with each that was asked before it an input of the build.
func TestTheNearestProjectIsAskedFirstForAnImportedFile(test *testing.T) {
	test.Parallel()
	const own = `{"compilerOptions": {"noEmit": true}, "include": ["src"]}`
	for name, row := range map[string]struct {
		shared string
		apart  string
		want   []string
		read   []string
	}{
		"its own folder's names it": {own, own, nil, []string{"shared"}},
		"another folder's names it": {
			`{"files": ["src/right.ts"]}`, `{"include": ["src", "../shared"]}`, nil, []string{"apart", "shared"},
		},
		"none names it": {
			`{"files": ["src/right.ts"]}`, own, []string{"wrong.ts"}, []string{"apart", "shared"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := writeProject(test, map[string]string{
				"web/tsconfig.json":    own,
				"web/src/entry.ts":     "import { wrong } from '../../shared/src/wrong';\nexport const entry = wrong;\n",
				"shared/tsconfig.json": row.shared, "shared/src/wrong.ts": "export const wrong = 1;\n",
				"shared/src/right.ts": "export const right = 1;\n",
				"apart/tsconfig.json": row.apart, "apart/src/apart.ts": "export const apart = 1;\n",
			})
			inputs := program.NewInputRecorder()
			graph, buildError := program.Build(program.Options{
				ConfigurationFileName: "tsconfig.json", CurrentDirectory: filepath.Join(root, "web"), Inputs: inputs,
				OtherProjects: []string{
					filepath.Join(root, "apart", "tsconfig.json"), filepath.Join(root, "shared", "tsconfig.json"),
				},
			})
			if buildError != nil {
				test.Fatal(buildError)
			}
			var imported []string
			for _, sourceFile := range graph.ImportedFiles() {
				imported = append(imported, path.Base(sourceFile.FileName().AsString()))
			}
			present, _, _ := inputs.Inputs()
			var read []string
			for _, other := range []string{"apart", "shared"} {
				if slices.Contains(present, filepath.ToSlash(filepath.Join(root, other, "tsconfig.json"))) {
					read = append(read, other)
				}
			}
			if !slices.Equal(imported, row.want) || !slices.Equal(read, row.read) {
				test.Errorf("the imported files are %v and the tsconfigs read %v, want %v and %v", imported, read,
					row.want, row.read)
			}
		})
	}
}
