//go:build unix

package main

import (
	"maps"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/steward-go/source/gotest"
	"github.com/system-inc/steward-go/source/report"
)

// namingReader is keyedReader declaring the names its walks act on: Go files, and as load does, a go.mod and a vendor
// directory at any depth (#83fbr26).
var namingReader = func() whole_tree_readers.Reader {
	reader := keyedReader
	reader.NamesJudged = []string{"**/*.go", "**/go.mod", "**/vendor"}
	reader.NamesJudgedReason = "a fixture"
	return reader
}()

// namesTree is a change to keyedTree: the files it ends with, which of them are executable, and the links and
// gitlinks committedTreeWith adds.
type namesTree struct {
	files       map[string]string
	executables []string
	gitlinks    map[string]string
	links       map[string]string
}

// keyWithNames is reader's key over tree and the key's names input.
func keyWithNames(test *testing.T, tree namesTree, reader whole_tree_readers.Reader) (string, string) {
	test.Helper()
	root, listing := committedTreeWith(test, tree.files, tree.executables, tree.gitlinks, tree.links)
	key, inputs, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "v" }, "b1", "r1", nil,
		nil, nil, nil, nil, "26B131")
	if keyError != nil {
		test.Fatal(keyError)
	}
	for _, input := range inputs {
		if strings.HasPrefix(input, "names ") {
			return key, input
		}
	}
	test.Fatal("the key has no names part")
	return "", ""
}

// A reader that declares the names its walks act on is keyed by those alone in its names part (#83fbr26): a folder of
// Markdown alone, as PR #816's new root folder was, or a document beside a Go file, moves nothing, while a Go file
// added under a new folder, one added in a new directory below a walked one, one renamed, one made executable, and a
// link or gitlink added in a folder of Markdown alone each move it, since a walk can reach judged files through either
// and its name says nothing of what is behind it. So do a go.mod and a vendor directory named in another case, which a
// case-insensitive volume finds where go looks for go.mod and vendor, and a document whose name holds a character
// outside ASCII, which steward-go doesn't fold as the volume does and so keeps (gotest.NamesJudged). A file it judges
// by content, outside the names it declares, moves its key by its contents part while its names part stays. The same
// reader declaring nothing is moved by every change here.
func TestANamesJudgedKeyMovesOnlyWithTheNamesItsWalksActOn(test *testing.T) {
	test.Parallel()
	changed := func(change func(files map[string]string)) namesTree {
		files := maps.Clone(keyedTree)
		change(files)
		return namesTree{files: files}
	}
	base := namesTree{files: keyedTree}
	for _, row := range []struct {
		name          string
		tree          namesTree
		namingMoves   bool
		contentsMoves bool
	}{
		{name: "a folder of Markdown alone added", tree: changed(func(files map[string]string) {
			files["notes/README.md"] = "# notes\n"
			files["notes/deeper/plan.md"] = "# plan\n"
		})},
		{name: "a document added beside a Go file", tree: changed(func(files map[string]string) {
			files["internal/reader/notes.md"] = "# notes\n"
		})},
		{name: "a Go file added under a new folder", tree: changed(func(files map[string]string) {
			files["fresh/fresh.go"] = "package fresh\n"
		}), namingMoves: true},
		{name: "a directory holding a Go file added below a walked one", tree: changed(func(files map[string]string) {
			files["internal/fresh/deeper/fresh.go"] = "package deeper\n"
		}), namingMoves: true},
		{name: "a Go file renamed", tree: changed(func(files map[string]string) {
			files["renamed.go"] = files["top.go"]
			delete(files, "top.go")
		}), namingMoves: true},
		{name: "a Go file made executable", tree: namesTree{files: keyedTree, executables: []string{"top.go"}},
			namingMoves: true},
		{name: "a go.mod named in another case added", tree: changed(func(files map[string]string) {
			files["fresh/Go.mod"] = "module example.com/fresh\n"
		}), namingMoves: true},
		{name: "a vendor directory named in another case added", tree: changed(func(files map[string]string) {
			files["Vendor/README.md"] = "# vendored\n"
		}), namingMoves: true},
		{name: "a document named outside ASCII added", tree: changed(func(files map[string]string) {
			files["notes/Café.md"] = "# café\n"
		}), namingMoves: true},
		{name: "a file judged by content added outside the names declared", tree: changed(func(
			files map[string]string,
		) {
			files["internal/reader/testdata/new.txt"] = "new\n"
		}), contentsMoves: true},
		{name: "a link added in a folder of Markdown alone", tree: namesTree{files: changed(func(
			files map[string]string,
		) {
			files["linked/README.md"] = "# linked\n"
		}).files, links: map[string]string{"linked/reader": "../internal/reader"}}, namingMoves: true},
		{name: "a gitlink added in a folder of Markdown alone", tree: namesTree{files: changed(func(
			files map[string]string,
		) {
			files["vendored/README.md"] = "# vendored\n"
		}).files, gitlinks: map[string]string{"vendored/library": strings.Repeat("5", 40)}}, namingMoves: true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			namingKey, namingNames := keyWithNames(test, row.tree, namingReader)
			baseKey, baseNames := keyWithNames(test, base, namingReader)
			if moved := namingNames != baseNames; moved != row.namingMoves {
				test.Errorf("the names part of the reader declaring namesJudged moved: %t, want %t", moved,
					row.namingMoves)
			}
			// What its walks pass by moves no part of its key, the contents part among them, and what it judges by
			// content moves it whatever its names part says.
			if keyMoved := namingKey != baseKey; !row.namingMoves && keyMoved != row.contentsMoves {
				test.Errorf(
					"the key of the reader declaring namesJudged moved: %t, want %t",
					keyMoved,
					row.contentsMoves,
				)
			}
			_, walkingNames := keyWithNames(test, row.tree, keyedReader)
			if _, walkingBase := keyWithNames(test, base, keyedReader); walkingNames == walkingBase {
				test.Error("the names part of the reader declaring nothing stayed, want it moved by every change here")
			}
		})
	}
}

// A reader declaring NamesJudged has its proof vouch for an absence only of a path its key would hold were it to arrive
// (absenceKeyed): a stat of an absent document, or of one below a file, is refused, since a document arriving there
// would move nothing, while an absent Go file, a Go file below a file, a go.mod named in another case, a document named
// outside ASCII, which its names part keeps, a file it judges by content and a `.git` in any case probed in a
// directory, which git never holds, are vouched for. The reader declaring nothing is vouched for each, its names part
// holding every path.
func TestTheProofVouchesForAnAbsenceANamesJudgedKeyHolds(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, keyedTree)
	for _, read := range []struct {
		name          string
		line          string
		namingRefused bool
	}{
		{name: "an absent document", line: "stat ../../docs/README.md", namingRefused: true},
		{name: "an absent document below a file", line: "stat ../../top.go/README.md", namingRefused: true},
		{name: "an absent Go file", line: "stat ../../fresh/fresh.go"},
		{name: "an absent Go file below a file", line: "stat ../../documentation/guide.md/fresh.go"},
		{name: "an absent .git in a directory", line: "stat ../../documentation/.git"},
		{name: "an absent .GIT in a directory", line: "stat ../../documentation/.GIT"},
		{name: "an absent go.mod named in another case", line: "stat ../../fresh/GO.MOD"},
		{name: "an absent document named outside ASCII", line: "stat ../../docs/Café.md"},
		{name: "an absent file it judges by content", line: "stat ../../internal/reader/testdata/new.txt"},
	} {
		test.Run(read.name, func(test *testing.T) {
			test.Parallel()
			log := []string{gotest.LogHeaderLine, read.line}
			outside := wholeTreeReadsOutside(root, listing, namingReader, wholeTreeOutside{}, log)
			if refused := len(outside) > 0; refused != read.namingRefused {
				test.Errorf("the reader declaring namesJudged was refused %t, want %t: %q", refused, read.namingRefused,
					outside)
			}
			if outside := wholeTreeReadsOutside(root, listing, keyedReader, wholeTreeOutside{}, log); len(outside) > 0 {
				test.Errorf("the reader declaring nothing was refused: %q", outside)
			}
		})
	}
}

// The Tests step counts, for each whole tree reader the tests keyed, how many of its NamesJudged patterns it takes on
// trust, once each under its import path and in that order, zero included, for a reader declaring names as for one
// declaring nothing (writeUncontrolledCounts), so the report says how much of each reader's reach no test has shown can
// move. The step runs through the library, and the report it writes is read back.
func TestTheTestsStepCountsEachKeyedReadersPatternsTakenOnTrust(test *testing.T) {
	test.Parallel()
	job := &integrateJobRun{readers: &wholeTreeStage{keyed: map[string]whole_tree_readers.Reader{
		"example.com/walking": keyedReader, "example.com/naming": namingReader}}}
	counts, contents := testsStepCounts(test, job.writeUncontrolledCounts)
	want := []report.Count{
		{Name: gotest.UncontrolledCount + " example.com/naming", Value: 0, Step: new("Tests")},
		{Name: gotest.UncontrolledCount + " example.com/walking", Value: 0, Step: new("Tests")},
	}
	if !sameCounts(counts, want) {
		test.Errorf("the report holds the Counts %s, want %s:\n%s", countsSaid(counts), countsSaid(want), contents)
	}
}
