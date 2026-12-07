package environment_variables

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/system-inc/cohere/internal/testing/repository"
)

// unjudgedNamesPlanted is the name only the planted folder mentions, so a walk that read any of its files would find
// it.
const unjudgedNamesPlanted = "COHERE_UNJUDGED_NAMES_PLANTED"

// unjudgedNamesKept is the name the module's script mentions and its test holds in a constant.
const unjudgedNamesKept = "COHERE_UNJUDGED_NAMES_KEPT"

// unjudgedNamesModule is a module of names steward's whole tree key holds for this package (command/steward's
// namesJudged, #83fbr26): a script mentioning a name, and a package whose test holds it in a constant.
var unjudgedNamesModule = map[string]string{
	"go.mod":            "module example.com/unjudged\n\ngo 1.27\n",
	"tool.sh":           "echo \"$" + unjudgedNamesKept + "\"\n",
	"tool/tool.go":      "// Package tool is read.\npackage tool\n",
	"tool/tool_test.go": "package tool\n\nconst keptVariable = \"" + unjudgedNamesKept + "\"\n",
}

// unjudgedFolder is a folder of names this package's namesJudged matches none of, its case folded, each mentioning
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

// walkedAnswer is what this package's walks make of a module: the test files found, each from its root, the names
// a source outside the tests mentions, and the constants of the directory holding the test.
type walkedAnswer struct {
	testFiles []string
	mentioned map[string]bool
	constants map[string]string
}

// answerAt is the walkedAnswer of the module at root.
func answerAt(test *testing.T, root string) walkedAnswer {
	test.Helper()
	answer := walkedAnswer{
		mentioned: mentionedOutsideTests(test, root, map[string][]string{unjudgedNamesKept: nil,
			unjudgedNamesPlanted: nil}),
		constants: packageConstants(test, filepath.Join(root, "tool")),
	}
	for _, path := range repository.OurTestFiles(test, root) {
		relative, relativeError := filepath.Rel(root, path)
		if relativeError != nil {
			test.Fatal(relativeError)
		}
		answer.testFiles = append(answer.testFiles, filepath.ToSlash(relative))
	}
	return answer
}

// layFiles writes files, each named by its slash-separated path, below root.
func layFiles(test *testing.T, root string, files map[string]string) {
	test.Helper()
	for name, contents := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
}

// This package's walks pass every name its whole tree key leaves out by unread (command/steward's namesJudged,
// #83fbr26): a folder of names namesJudged matches none of, each mentioning a name nothing else does, planted at a
// module's root and inside its package, leaves the test files found, the names mentioned outside the tests and the
// package's constants as they were. So the key, which a folder like it moves no part of, replays an answer the folder
// could not have changed.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	layFiles(test, root, unjudgedNamesModule)
	without := answerAt(test, root)
	for _, place := range unjudgedFolderPlaces {
		layFiles(test, filepath.Join(root, filepath.FromSlash(place)), unjudgedFolder)
	}
	with := answerAt(test, root)
	if !reflect.DeepEqual(with, without) {
		test.Errorf("the walks moved with the folder: %+v, without it %+v", with, without)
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
}
