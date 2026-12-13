package native

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/steward-go/source/gotest"
)

// unjudgedNamesFixtures are the TypeScript fixtures of a tree the walk is handed, each by its slash path below the
// fixture's root: one in a port's source folder, as adamic's are, and one in a testdata folder.
var unjudgedNamesFixtures = map[string]string{
	"adamic/cohere/yaml/YamlPrinter.ts":    "export const printer = 1;\n",
	"internal/fixture/testdata/sample.tsx": "export const sample = <div />;\n",
}

// unjudgedFolder is a folder of names native's NamesJudged matches none of, its case folded: the gaps document PR
// #1007 changed, a document, notes, data, a picture's name, a document named in capitals, a JavaScript file and the
// two TypeScript kinds no printer of native's takes a tree for, one level down and two.
var unjudgedFolder = map[string]string{
	"Gaps.md":           "# Gaps\n",
	"README.md":         "# notes\n",
	"plan.txt":          "plan\n",
	"data.json":         "{}\n",
	"deeper/table.csv":  "a,b\n",
	"deeper/image.png":  "png\n",
	"deeper/NOTES.MD":   "# NOTES\n",
	"deeper/scripts.js": "export const script = 1;\n",
	"deeper/module.mts": "export const module = 1;\n",
	"deeper/common.cts": "export const common = 1;\n",
}

// unjudgedBeside is a fixture whose extension is a TypeScript kind in upper case, planted beside the port's fixture:
// the walk reads only the extensions it judges as written, since steward's key judges a file's content by its
// extension exactly (#01vve6z).
var unjudgedBeside = map[string]string{
	"adamic/cohere/yaml/Upper.TS": "export const upper = 1;\n",
}

// unjudgedFolderPlaces are where the folder is planted: a new folder at the root, and beside a fixture, where PR
// #1007's Gaps.md files sat.
var unjudgedFolderPlaces = []string{"notes", "adamic/cohere/yaml"}

// judgedControls are names native's walk acts on, slash paths below the fixture's root, one for each pattern of its
// NamesJudged (whole_tree_readers' NamesJudged, #83fbr26): a file of each kind tree_tests.Extensions lists, which the
// walk reads. Steward parses this list and holds each control to a pattern of the declaration
// (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy), so a pattern dropped from it is red there.
var judgedControls = []string{
	"notes/control.ts",
	"notes/control.tsx",
}

// layFiles writes files, each named by its slash-separated path, below root, or says why it couldn't.
func layFiles(root string, files map[string]string) error {
	for name, contents := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			return makeError
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			return writeError
		}
	}
	return nil
}

// unjudgedFolders is unjudgedFolder at each of unjudgedFolderPlaces, and unjudgedBeside, each file by its slash path
// below the fixture's root.
func unjudgedFolders() map[string]string {
	folders := maps.Clone(unjudgedBeside)
	for _, place := range unjudgedFolderPlaces {
		for name, contents := range unjudgedFolder {
			folders[place+"/"+name] = contents
		}
	}
	return folders
}

// corpusFrom is what typeScriptCorpus finds below root, each file by its slash path from root, sorted, or why a path
// couldn't be read from it.
func corpusFrom(root string) ([]string, error) {
	files := []string{}
	for _, path := range typeScriptCorpus(root) {
		relative, relativeError := filepath.Rel(root, path)
		if relativeError != nil {
			return nil, relativeError
		}
		files = append(files, filepath.ToSlash(relative))
	}
	slices.Sort(files)
	return files, nil
}

// Native's walk passes every name its whole tree key leaves out by unread (whole_tree_readers' NamesJudged, #83fbr26,
// #01vve6z): a folder of names NamesJudged matches none of, planted in a new folder at the root and beside a fixture,
// leaves the files the walk finds, every one the tree tests read, as they were. So the key, which a folder like it
// moves no part of, replays an answer the folder could not have changed. So does Upper.TS beside the fixture
// (unjudgedBeside), whose name the key keeps with its case folded and whose content it doesn't judge, so the walk
// reads no file the key can't vouch for. Each of judgedControls, planted beside the folder alone, moves that answer
// (gotest.PlantUnjudgedNames), so a walk that comes to pass one of those names by is red here, by its control's name.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	fixtures := test.TempDir()
	without, _, failures := gotest.PlantUnjudgedNames(gotest.PlantedNames[[]string]{
		Lay: func() (string, error) {
			root, makeError := os.MkdirTemp(fixtures, "fixture")
			if makeError != nil {
				return "", makeError
			}
			return root, layFiles(root, unjudgedNamesFixtures)
		},
		Read:     corpusFrom,
		Unjudged: unjudgedFolders(),
		Controls: judgedControls,
		Plant: func(root string, control string) error {
			return layFiles(root, map[string]string{control: "export const control = 1;\n"})
		},
	})
	for _, failure := range failures {
		test.Error(failure)
	}
	if want := []string{"adamic/cohere/yaml/YamlPrinter.ts", "internal/fixture/testdata/sample.tsx"}; !slices.Equal(
		without, want) {
		test.Errorf("the walk found %v, want %v", without, want)
	}
}
