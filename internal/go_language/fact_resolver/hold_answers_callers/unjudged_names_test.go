package hold_answers_callers_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/steward-go/source/gotest"
)

// unjudgedFolder is a folder of names this reader's NamesJudged matches none of, its case folded (whole_tree_readers'
// NamesJudged, #83fbr26): a document, notes, data, a picture's name and a document named in capitals, one level down
// and two, each holding a call the walk would find were it to read the file.
var unjudgedFolder = map[string]string{
	"notes/README.md":        "resolver.HoldAnswers(nil)\n",
	"notes/plan.txt":         "resolver.HoldAnswers(nil)\n",
	"notes/data.json":        "resolver.HoldAnswers(nil)\n",
	"notes/deeper/table.csv": "resolver.HoldAnswers(nil)\n",
	"notes/deeper/image.png": "resolver.HoldAnswers(nil)\n",
	"notes/deeper/NOTES.MD":  "resolver.HoldAnswers(nil)\n",
}

// judgedControls are names this reader's walk acts on, slash paths below the fixture's root, one for each pattern of
// its NamesJudged (whole_tree_readers' NamesJudged, #83fbr26): a Go file in no test, which the walk reads for a call.
// Steward parses this list and holds each control to a pattern of the declaration
// (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy), so a pattern dropped from it is red there.
var judgedControls = []string{
	"notes/deeper/control.go",
}

// callerFile is the Go file the walk judges, beside the folder: one call of HoldAnswers, in no test.
var callerFile = map[string]string{"kept/caller.go": "package kept\n\nfunc f() { resolver.HoldAnswers(nil) }\n"}

// The walk passes every name this reader's whole tree key leaves out by unread, and acts on a name of each pattern it
// keeps (whole_tree_readers' NamesJudged, #83fbr26): a folder of names NamesJudged matches none of, each holding a
// call, planted beside a Go file that calls HoldAnswers, leaves the calls the walk finds as they were, that file's
// alone. So the key, which a folder like it moves no part of, replays an answer the folder could not have changed. Each
// of judgedControls, planted beside the folder alone and holding the same call, moves that answer
// (gotest.PlantUnjudgedNames), each read in place before and after its planting, so a walk that comes to pass one of
// those names by is red here, by its control's name. answerHolders fails the test itself, which on
// PlantUnjudgedNames' goroutines stops the reading, refused by the control's name.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	fixtures := test.TempDir()
	without, _, failures := gotest.PlantUnjudgedNames(gotest.PlantedNames[[]string]{
		Lay: func() (string, error) {
			root, makeError := os.MkdirTemp(fixtures, "fixture")
			if makeError != nil {
				return "", makeError
			}
			return root, writeFiles(root, callerFile)
		},
		// Each file that calls HoldAnswers, by its slash path below root.
		Read: func(root string) ([]string, error) {
			var callers []string
			for _, caller := range answerHolders(test, root) {
				relative, relativeError := filepath.Rel(root, caller)
				if relativeError != nil {
					return nil, relativeError
				}
				callers = append(callers, filepath.ToSlash(relative))
			}
			return callers, nil
		},
		Unjudged: unjudgedFolder,
		Controls: judgedControls,
		InPlace:  true,
		Plant: func(root string, control string) error {
			return writeFiles(root, map[string]string{control: "resolver.HoldAnswers(nil)\n"})
		},
	})
	for _, failure := range failures {
		test.Error(failure)
	}
	if want := slices.Collect(maps.Keys(callerFile)); !slices.Equal(without, want) {
		test.Errorf("without the folder the walk found calls in %q, want %q alone", without, want)
	}
}

// writeFiles writes each of files, a slash path below root to its contents, making its directories, or says why it
// couldn't.
func writeFiles(root string, files map[string]string) error {
	for filePath, contents := range files {
		absolute := filepath.Join(root, filepath.FromSlash(filePath))
		if makeError := os.MkdirAll(filepath.Dir(absolute), 0o755); makeError != nil {
			return makeError
		}
		if writeError := os.WriteFile(absolute, []byte(contents), 0o644); writeError != nil {
			return writeError
		}
	}
	return nil
}
