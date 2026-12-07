package every_copy

import (
	"path/filepath"
	"reflect"
	"slices"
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

// The walk passes every name its whole tree key leaves out by unread (command/steward's namesJudged, #83fbr26): a
// folder of names namesJudged matches none of, planted beside the fixture's copies and its file of ours, leaves what
// the walk covers, each file's path and digest, the copies it finds, the recorded paths they name and the bytes it
// keeps of each as they were, and those are all the judge and the questions across files are handed. So the key,
// which a folder like it moves no part of, replays an answer the folder could not have changed. Red with a Go file
// planted in the folder.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	fixture := writeCopyFixture(test)
	without := walkFixture(test, fixture)
	for name, contents := range unjudgedFolder {
		writeFixtureFile(test, filepath.Join(fixture.root, filepath.FromSlash(name)), []byte(contents))
	}
	with := walkFixture(test, fixture)
	if !reflect.DeepEqual(with, without) {
		test.Errorf("the walk moved with the folder: it covered %v and found the copies %v naming %v, without it %v, "+
			"%v and %v", with.covered, with.copies, with.named, without.covered, without.copies, without.named)
	}
	if want := []string{"copies/faithful.go", "copies/unmarked.go"}; len(without.covered) != 3 ||
		!slices.Equal(without.copies, want) || !without.named[recordedUrl] {
		test.Errorf("without the folder the walk covered %v and found the copies %v naming %v, want three files and "+
			"the copies %v naming %s", without.covered, without.copies, without.named, want, recordedUrl)
	}
}
