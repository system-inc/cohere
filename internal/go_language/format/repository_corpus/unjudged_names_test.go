package repository_corpus

import (
	"maps"
	"slices"
	"testing"
	"testing/fstest"
)

// unjudgedFolder is a folder of names this reader's namesJudged matches none of, its case folded (command/steward's
// namesJudged, #83fbr26): a document, notes, data, a picture's name and a document named in capitals, one level down
// and two.
var unjudgedFolder = map[string]string{
	"notes/README.md":        "# notes\n",
	"notes/plan.txt":         "plan\n",
	"notes/data.json":        "{}\n",
	"notes/deeper/table.csv": "a,b\n",
	"notes/deeper/image.png": "png\n",
	"notes/deeper/NOTES.MD":  "# NOTES\n",
}

// The walk passes every name this reader's whole tree key leaves out by unread (command/steward's namesJudged,
// #83fbr26): a folder of names namesJudged matches none of, planted beside the corpus fixture's Go files, leaves what
// the walk hands the judge as it was, every covered path, its digest and its bytes. So the key, which a folder like it
// moves no part of, replays a verdict the folder could not have changed.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	tree := corpusFixture()
	withoutCovered, withoutContents := walkFixture(test, tree)
	for filePath, contents := range unjudgedFolder {
		tree[filePath] = &fstest.MapFile{Data: []byte(contents)}
	}
	withCovered, withContents := walkFixture(test, tree)
	if !slices.Equal(withCovered, withoutCovered) {
		test.Errorf("the walk covered %v with the folder, without it %v", withCovered, withoutCovered)
	}
	if !maps.EqualFunc(withContents, withoutContents, slices.Equal) {
		test.Errorf("the walk held %v with the folder, without it %v", slices.Sorted(maps.Keys(withContents)),
			slices.Sorted(maps.Keys(withoutContents)))
	}
	if len(withoutCovered) != len(corpusFixture()) {
		test.Errorf("without the folder the walk covered %v, want the fixture's %d Go files", withoutCovered,
			len(corpusFixture()))
	}
}
