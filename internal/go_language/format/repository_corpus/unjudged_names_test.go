package repository_corpus

import (
	"io/fs"
	"maps"
	"path/filepath"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/system-inc/cohere/internal/testing/verdict_store"
)

// unjudgedFolder is a folder of names this reader's NamesJudged matches none of, its case folded (whole_tree_readers'
// NamesJudged, #83fbr26): a document, notes, data, a picture's name and a document named in capitals, one level down
// and two.
var unjudgedFolder = map[string]string{
	"notes/README.md":        "# notes\n",
	"notes/plan.txt":         "plan\n",
	"notes/data.json":        "{}\n",
	"notes/deeper/table.csv": "a,b\n",
	"notes/deeper/image.png": "png\n",
	"notes/deeper/NOTES.MD":  "# NOTES\n",
}

// judgedControls are names this reader's walks act on, slash paths below the fixture's root, one for each pattern of
// its NamesJudged (whole_tree_readers' NamesJudged, #83fbr26): a Go file, which the walk covers, and a go.work above
// the directory the root is found from, which the root is found at. Steward parses this list and holds each control to
// a pattern of the declaration (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy), so a pattern dropped from it is red
// there.
var judgedControls = []string{
	"notes/control.go",
	"notes/go.work",
}

// controlContents are the bytes each of judgedControls is planted with.
var controlContents = map[string]string{
	"notes/control.go": "package control\n",
	"notes/go.work":    "go 1.27\n",
}

// corpusStart is the directory of the fixture its root is found from, as the test finds the repository's from its
// package's directory: one below the folder, so a go.work planted on the way up is one the search reaches.
const corpusStart = "notes/deeper"

// corpusAnswer is what the reader makes of a tree: the root it finds from corpusStart, and every Go file the walk
// covers there, with its bytes.
type corpusAnswer struct {
	root     string
	found    bool
	covered  []verdict_store.Covered
	contents map[string][]byte
}

// answerOf is the corpusAnswer of tree.
func answerOf(test *testing.T, tree fstest.MapFS) corpusAnswer {
	test.Helper()
	answer := corpusAnswer{}
	answer.root, answer.found = rootAbove(corpusStart, func(file string) bool {
		_, statError := fs.Stat(tree, filepath.ToSlash(file))
		return statError == nil
	})
	if !answer.found {
		return answer
	}
	below, subError := fs.Sub(tree, filepath.ToSlash(answer.root))
	if subError != nil {
		test.Fatal(subError)
	}
	var walkError error
	answer.covered, answer.contents, walkError = walkCorpus(below)
	if walkError != nil {
		test.Fatal(walkError)
	}
	return answer
}

// rootedFixture is the corpus fixture with a go.work at its root, the one the search finds.
func rootedFixture() fstest.MapFS {
	tree := corpusFixture()
	tree["go.work"] = &fstest.MapFile{Data: []byte("go 1.27\n")}
	return tree
}

// planted is a copy of tree with files added, each a slash path to its contents.
func planted(tree fstest.MapFS, files map[string]string) fstest.MapFS {
	grown := maps.Clone(tree)
	for filePath, contents := range files {
		grown[filePath] = &fstest.MapFile{Data: []byte(contents)}
	}
	return grown
}

// The walk passes every name this reader's whole tree key leaves out by unread, and acts on a name of each pattern it
// keeps (whole_tree_readers' NamesJudged, #83fbr26). A folder of names NamesJudged matches none of, planted beside the
// corpus fixture's Go files, leaves the root the search finds and what the walk hands the judge as they were, every
// covered path, its digest and its bytes. So the key, which a folder like it moves no part of, replays a verdict the
// folder could not have changed. Each of judgedControls, planted beside the folder alone, moves that answer, so a walk
// or a search that comes to pass one of those names by is red here, its control's subtest named by it.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	without := answerOf(test, rootedFixture())
	if with := answerOf(test, planted(rootedFixture(), unjudgedFolder)); !reflect.DeepEqual(with, without) {
		test.Errorf("the answer moved with the folder: found %q covering %v, without it %q covering %v", with.root,
			with.covered, without.root, without.covered)
	}
	if without.root != "." || len(without.covered) != len(corpusFixture()) {
		test.Errorf("without the folder the search found %q and the walk covered %v, want the root and the "+
			"fixture's %d Go files", without.root, without.covered, len(corpusFixture()))
	}

	for _, control := range judgedControls {
		test.Run(control, func(test *testing.T) {
			test.Parallel()
			alone := planted(rootedFixture(), unjudgedFolder)
			controlled := planted(alone, map[string]string{control: controlContents[control]})
			if reflect.DeepEqual(answerOf(test, controlled), answerOf(test, alone)) {
				test.Errorf("%s left the answer as it was, so the reader passes its name by", control)
			}
		})
	}
}
