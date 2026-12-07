package generated_markers_repository

import (
	"path/filepath"
	"reflect"
	"testing"
)

// unjudgedFolder is a folder of names this reader's namesJudged matches none of, its case folded: a document, notes,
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
// its namesJudged (command/steward's namesJudged, #83fbr26): a Go file, which the walk covers by its bytes. Steward
// parses this list and holds each control to a pattern of the declaration
// (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy), so a pattern dropped from it is red there.
var judgedControls = []string{
	"notes/deeper/control.go",
}

// The walk passes every name its whole tree key leaves out by unread, and acts on a name of each pattern it keeps
// (command/steward's namesJudged, #83fbr26): a folder of names namesJudged matches none of, planted beside the
// fixture's Go files, leaves what the walk covers, each file's path and digest, and the marked files it counts as they
// were, and those are all the judge is handed. So the key, which a folder like it moves no part of, replays an answer
// the folder could not have changed. Each of judgedControls, planted beside the folder alone, moves what the walk
// covers, so a walk that comes to pass one of those names by is red here, its control's subtest named by it.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	root := writeMarkersFixture(test)
	without := walkTree(test, root)
	for name, contents := range unjudgedFolder {
		writeFixtureFile(test, filepath.Join(root, filepath.FromSlash(name)), contents)
	}
	with := walkTree(test, root)
	if !reflect.DeepEqual(with.covered, without.covered) || with.marked != without.marked {
		test.Errorf("the walk moved with the folder: it covered %v and counted %d marked, without it %v and %d",
			with.covered, with.marked, without.covered, without.marked)
	}
	if len(without.covered) != len(markersFixture) || without.marked != 2 {
		test.Errorf("without the folder the walk covered %d files and counted %d marked, want %d and 2",
			len(without.covered), without.marked, len(markersFixture))
	}

	for _, control := range judgedControls {
		test.Run(control, func(test *testing.T) {
			test.Parallel()
			root := writeMarkersFixture(test)
			for name, contents := range unjudgedFolder {
				writeFixtureFile(test, filepath.Join(root, filepath.FromSlash(name)), contents)
			}
			alone := walkTree(test, root)
			writeFixtureFile(test, filepath.Join(root, filepath.FromSlash(control)), "package control\n")
			if reflect.DeepEqual(walkTree(test, root).covered, alone.covered) {
				test.Errorf("%s left what the walk covers as it was, so the walk passes its name by", control)
			}
		})
	}
}
