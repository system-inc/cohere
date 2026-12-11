package environment_variables

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/system-inc/cohere/internal/testing/guard/environment_variables/source_extensions"
	"github.com/system-inc/cohere/internal/testing/repository"
	"github.com/system-inc/steward-go/source/gotest"
)

// unjudgedNamesPlanted is the name only the planted folder mentions, so a walk that read any of its files would find
// it.
const unjudgedNamesPlanted = "COHERE_UNJUDGED_NAMES_PLANTED"

// unjudgedNamesKept is the name the module's script mentions and its test holds in a constant.
const unjudgedNamesKept = "COHERE_UNJUDGED_NAMES_KEPT"

// unjudgedNamesModule is a module of names steward's whole tree key holds for this package (whole_tree_readers'
// NamesJudged, #83fbr26): a script mentioning a name, and a package whose test holds it in a constant. Its go.mod
// declares cohere's module, so the repository's root is found at the fixture's from the package.
var unjudgedNamesModule = map[string]string{
	"go.mod":            "module github.com/system-inc/cohere\n\ngo 1.27\n",
	"tool.sh":           "echo \"$" + unjudgedNamesKept + "\"\n",
	"tool/tool.go":      "// Package tool is read.\npackage tool\n",
	"tool/tool_test.go": "package tool\n\nconst keptVariable = \"" + unjudgedNamesKept + "\"\n",
}

// unjudgedFolder is a folder of names this package's NamesJudged matches none of, its case folded, each mentioning
// unjudgedNamesPlanted: a document, notes, data, a picture's name and a document named in capitals, one level down and
// two, as PR #816's new root folder was.
var unjudgedFolder = map[string]string{
	"README.md":        "# " + unjudgedNamesPlanted + "\n",
	"plan.txt":         unjudgedNamesPlanted + "\n",
	"data.json":        "{\"" + unjudgedNamesPlanted + "\": 1}\n",
	"deeper/table.csv": unjudgedNamesPlanted + ",b\n",
	"deeper/image.png": unjudgedNamesPlanted + "\n",
	"deeper/NOTES.MD":  "# " + unjudgedNamesPlanted + "\n",
}

// unjudgedFolderPlaces are where the folder is planted: at the module's root, and inside the package, whose Go files
// packageConstants lists.
var unjudgedFolderPlaces = []string{"notes", "tool/notes"}

// judgedControls are names this package's walks act on, slash paths below the fixture's root, one for each pattern of
// its NamesJudged (whole_tree_readers' NamesJudged, #83fbr26): a source of each kind source_extensions.Extensions
// lists, each mentioning unjudgedNamesPlanted, which the walk for mentions reads, and a go.mod in the package declaring
// cohere's module, at which the search for the repository's root stops. Steward parses this list and holds each
// control to a pattern of the declaration (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy), so a pattern dropped
// from it is red there.
var judgedControls = []string{
	"notes/control.go",
	"notes/control.swift",
	"notes/control.sh",
	"notes/control.zsh",
	"notes/control.bash",
	"notes/control.js",
	"notes/control.mjs",
	"notes/control.cjs",
	"notes/control.ts",
	"notes/control.a",
	"notes/control.py",
	"tool/go.mod",
}

// controlContents are the bytes a control is planted with where mentioning unjudgedNamesPlanted would not show its
// name acted on; a control not here holds that mention.
var controlContents = map[string]string{
	"tool/go.mod": "module github.com/system-inc/cohere\n\ngo 1.27\n",
}

// walkedAnswer is what this package's walks make of a module: the repository's root found from the package, the test
// files found, each from the fixture's root, the names a source outside the tests mentions, and the constants of the
// directory holding the test.
type walkedAnswer struct {
	root      string
	testFiles []string
	mentioned map[string]bool
	constants map[string]string
}

// answerAt is the walkedAnswer of the module at root, or why it couldn't be read. It runs on goroutines
// gotest.PlantUnjudgedNames starts, so what it reads itself fails by its error, which reaches the test; the walk for
// mentions, the package's constants and the test files' walk fail by stopping their goroutine, which
// PlantUnjudgedNames refuses by the control's name, never reading it as moved.
func answerAt(test *testing.T, root string) (walkedAnswer, error) {
	test.Helper()
	answer := walkedAnswer{
		mentioned: mentionedOutsideTests(test, root, map[string][]string{unjudgedNamesKept: nil,
			unjudgedNamesPlanted: nil}),
		constants: packageConstants(test, filepath.Join(root, "tool")),
	}
	found, rootError := repository.RootAbove(filepath.Join(root, "tool"))
	if rootError != nil {
		return walkedAnswer{}, rootError
	}
	foundFromRoot, relativeError := filepath.Rel(root, found)
	if relativeError != nil {
		return walkedAnswer{}, relativeError
	}
	answer.root = filepath.ToSlash(foundFromRoot)
	for _, path := range repository.OurTestFiles(test, root, source_extensions.LeftOut...) {
		relative, relativeError := filepath.Rel(root, path)
		if relativeError != nil {
			return walkedAnswer{}, relativeError
		}
		answer.testFiles = append(answer.testFiles, filepath.ToSlash(relative))
	}
	return answer, nil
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

// unjudgedFolders is unjudgedFolder at each of unjudgedFolderPlaces, each file by its slash path below the fixture's
// root.
func unjudgedFolders() map[string]string {
	folders := map[string]string{}
	for _, place := range unjudgedFolderPlaces {
		for name, contents := range unjudgedFolder {
			folders[place+"/"+name] = contents
		}
	}
	return folders
}

// This package's walks pass every name its whole tree key leaves out by unread (whole_tree_readers' NamesJudged,
// #83fbr26): a folder of names NamesJudged matches none of, each mentioning a name nothing else does, planted at a
// module's root and inside its package, leaves the test files found, the names mentioned outside the tests and the
// package's constants as they were. So the key, which a folder like it moves no part of, replays an answer the folder
// could not have changed. Each of judgedControls, planted beside the folder alone, moves that answer
// (gotest.PlantUnjudgedNames), so a walk that comes to pass one of those names by is red here, by its control's name.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	fixtures := test.TempDir()
	without, _, failures := gotest.PlantUnjudgedNames(gotest.PlantedNames[walkedAnswer]{
		Lay: func() (string, error) {
			root, makeError := os.MkdirTemp(fixtures, "fixture")
			if makeError != nil {
				return "", makeError
			}
			return root, layFiles(root, unjudgedNamesModule)
		},
		Read:     func(root string) (walkedAnswer, error) { return answerAt(test, root) },
		Unjudged: unjudgedFolders(),
		Controls: judgedControls,
		Plant: func(root string, control string) error {
			contents, isListed := controlContents[control]
			if !isListed {
				contents = "echo " + unjudgedNamesPlanted + "\n"
			}
			return layFiles(root, map[string]string{control: contents})
		},
	})
	for _, failure := range failures {
		test.Error(failure)
	}
	if !without.mentioned[unjudgedNamesKept] || without.mentioned[unjudgedNamesPlanted] {
		test.Errorf("the names mentioned are %v, want %s alone", without.mentioned, unjudgedNamesKept)
	}
	if want := []string{"tool/tool_test.go"}; !reflect.DeepEqual(without.testFiles, want) {
		test.Errorf("the test files found are %v, want %v", without.testFiles, want)
	}
	if without.constants["keptVariable"] != unjudgedNamesKept {
		test.Errorf("the package's constants are %v, want keptVariable holding %s", without.constants,
			unjudgedNamesKept)
	}
	if without.root != "." {
		test.Errorf("the repository's root was found at %s, want the fixture's", without.root)
	}
}
