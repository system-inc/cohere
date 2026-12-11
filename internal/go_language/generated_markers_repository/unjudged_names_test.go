package generated_markers_repository

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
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
// its NamesJudged (whole_tree_readers' NamesJudged, #83fbr26): a Go file, which the walk covers by its bytes. Steward
// parses this list and holds each control to a pattern of the declaration
// (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy), so a pattern dropped from it is red there.
var judgedControls = []string{
	"notes/deeper/control.go",
}

// The walk passes every name its whole tree key leaves out by unread, and acts on a name of each pattern it keeps
// (whole_tree_readers' NamesJudged, #83fbr26): a folder of names NamesJudged matches none of, planted beside the
// fixture's Go files, leaves what the walk covers, each file's path and digest, and the marked files it counts as they
// were, and those are all the judge is handed. So the key, which a folder like it moves no part of, replays an answer
// the folder could not have changed. Each of judgedControls, planted beside the folder alone, moves what the walk
// covers (gotest.PlantUnjudgedNames), each read in place before and after its planting, so a walk that comes to pass
// one of those names by is red here, by its control's name. writeMarkersFixture and walkTree fail the test themselves,
// which on PlantUnjudgedNames' goroutines stops the reading, refused by the control's name.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	without, _, failures := gotest.PlantUnjudgedNames(gotest.PlantedNames[walkedTree]{
		Lay:  func() (string, error) { return writeMarkersFixture(test), nil },
		Read: func(root string) (walkedTree, error) { return walkTree(test, root), nil },
		// What the judge is handed, never the root the walk was handed.
		Difference: func(with walkedTree, without walkedTree) string {
			if reflect.DeepEqual(with.covered, without.covered) && with.marked == without.marked {
				return ""
			}
			return fmt.Sprintf("it covered %v and counted %d marked, without it %v and %d", with.covered,
				with.marked, without.covered, without.marked)
		},
		Unjudged: unjudgedFolder,
		Controls: judgedControls,
		InPlace:  true,
		Plant: func(root string, control string) error {
			path := filepath.Join(root, filepath.FromSlash(control))
			if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
				return makeError
			}
			return os.WriteFile(path, []byte("package control\n"), 0o644)
		},
	})
	for _, failure := range failures {
		test.Error(failure)
	}
	if len(without.covered) != len(markersFixture) || without.marked != 2 {
		test.Errorf("without the folder the walk covered %d files and counted %d marked, want %d and 2",
			len(without.covered), without.marked, len(markersFixture))
	}
}
