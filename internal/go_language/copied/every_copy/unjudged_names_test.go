package every_copy

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/system-inc/steward-go/source/gotest"
)

// unjudgedFolder is a folder of names this reader's NamesJudged matches none of, its case folded: a document, notes,
// data, a picture's name and a document named in capitals, one level down and two.
var unjudgedFolder = map[string]string{
	"notes/README.md":        "# notes\n",
	"notes/plan.txt":         "plan\n",
	"notes/data.json":        "{}\n",
	"notes/deeper/table.csv": "a,b\n",
	"notes/deeper/image.png": "png\n",
	"notes/deeper/NOTES.MD":  "# NOTES\n",
}

// judgedControls are names this reader's walk acts on, slash paths below the fixture's root, one for each pattern of
// its NamesJudged (whole_tree_readers' NamesJudged, #83fbr26): a Go file, which the walk covers, and the recorded text
// the fixture's copies name, at recordedSpelled, where the reader reads the recorded tree, which moves each copy's
// key. Steward parses this list and holds each control to a pattern of the declaration
// (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy), so a pattern dropped from it is red there.
var judgedControls = []string{
	"notes/control.go",
	"internal/go_language/copied/upstream_text/testdata/upstream/golang.org/x/tools@v0.50.0/internal/analysis/driverutil/url.go",
}

// controlContents are the bytes each of judgedControls is planted with: a Go file's, and as recorded text, any bytes
// move a copy's key from the text being absent.
const controlContents = "package control\n"

// treeAnswer is what the reader makes of the tree at root, the recorded tree read below it at recordedSpelled, as the
// module's is: everything the walk hands the judge and the questions across files.
func treeAnswer(test *testing.T, root string) walkedTree {
	test.Helper()
	return walkTree(test, root, os.DirFS(filepath.Join(root, filepath.FromSlash(recordedSpelled))))
}

// writeTree writes each of files below root, a slash path to its contents, making the directories it needs, or says
// why it couldn't.
func writeTree(root string, files map[string]string) error {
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

// The walk passes every name its whole tree key leaves out by unread, and acts on a name of each pattern it keeps
// (whole_tree_readers' NamesJudged, #83fbr26). A folder of names NamesJudged matches none of, planted beside the
// fixture's copies and its file of ours, leaves what the walk covers, each file's path and digest, the copies it finds,
// the recorded paths they name and the bytes it keeps of each as they were, and those are all the judge and the
// questions across files are handed. So the key, which a folder like it moves no part of, replays an answer the folder
// could not have changed. Each of judgedControls, planted beside the folder alone, moves that answer
// (gotest.PlantUnjudgedNames), each read in place before and after its planting, so a walk that comes to pass one of
// those names by is red here, by its control's name. writeCopyFixture and walkTree fail the test themselves, which on
// PlantUnjudgedNames' goroutines stops the reading, refused by the control's name. The fixture's own recorded tree,
// apart from it, is left unread: the reader's is read in the tree, where a control can be planted.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	without, _, failures := gotest.PlantUnjudgedNames(gotest.PlantedNames[walkedTree]{
		Lay:  func() (string, error) { return writeCopyFixture(test).root, nil },
		Read: func(root string) (walkedTree, error) { return treeAnswer(test, root), nil },
		Difference: func(with walkedTree, without walkedTree) string {
			if reflect.DeepEqual(with, without) {
				return ""
			}
			return fmt.Sprintf("it covered %v and found the copies %v naming %v, without it %v, %v and %v",
				with.covered, with.copies, with.named, without.covered, without.copies, without.named)
		},
		Unjudged: unjudgedFolder,
		Controls: judgedControls,
		InPlace:  true,
		Plant: func(root string, control string) error {
			return writeTree(root, map[string]string{control: controlContents})
		},
	})
	for _, failure := range failures {
		test.Error(failure)
	}
	if want := []string{"copies/faithful.go", "copies/unmarked.go"}; len(without.covered) != 3 ||
		!slices.Equal(without.copies, want) || !without.named[recordedUrl] {
		test.Errorf("without the folder the walk covered %v and found the copies %v naming %v, want three files and "+
			"the copies %v naming %s", without.covered, without.copies, without.named, want, recordedUrl)
	}
}
