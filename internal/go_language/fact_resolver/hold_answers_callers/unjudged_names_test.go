package hold_answers_callers_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// unjudgedFolder is a folder of names this reader's namesJudged matches none of, its case folded (command/steward's
// namesJudged, #83fbr26): a document, notes, data, a picture's name and a document named in capitals, one level down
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
// its namesJudged (command/steward's namesJudged, #83fbr26): a Go file in no test, which the walk reads for a call.
// Steward parses this list and holds each control to a pattern of the declaration
// (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy), so a pattern dropped from it is red there.
var judgedControls = []string{
	"notes/deeper/control.go",
}

// callerFile is the Go file the walk judges, beside the folder: one call of HoldAnswers, in no test.
var callerFile = map[string]string{"kept/caller.go": "package kept\n\nfunc f() { resolver.HoldAnswers(nil) }\n"}

// The walk passes every name this reader's whole tree key leaves out by unread, and acts on a name of each pattern it
// keeps (command/steward's namesJudged, #83fbr26): a folder of names namesJudged matches none of, each holding a call,
// planted beside a Go file that calls HoldAnswers, leaves the calls the walk finds as they were, that file's alone. So
// the key, which a folder like it moves no part of, replays an answer the folder could not have changed. Each of
// judgedControls, planted beside the folder alone and holding the same call, moves that answer, so a walk that comes to
// pass one of those names by is red here, its control's subtest named by it.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	caller := filepath.Join(root, "kept", "caller.go")
	writeFiles(test, root, callerFile)
	without := answerHolders(test, root)
	writeFiles(test, root, unjudgedFolder)
	with := answerHolders(test, root)
	if !slices.Equal(with, without) {
		test.Errorf("the walk found calls in %q with the folder, without it %q", with, without)
	}
	if !slices.Equal(without, []string{caller}) {
		test.Errorf("without the folder the walk found calls in %q, want %s alone", without, caller)
	}

	for _, control := range judgedControls {
		test.Run(control, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeFiles(test, root, callerFile)
			writeFiles(test, root, unjudgedFolder)
			alone := answerHolders(test, root)
			writeFiles(test, root, map[string]string{control: "resolver.HoldAnswers(nil)\n"})
			if slices.Equal(answerHolders(test, root), alone) {
				test.Errorf("%s left the calls found as they were, so the walk passes its name by", control)
			}
		})
	}
}

// writeFiles writes each of files, a slash path below root to its contents, making its directories.
func writeFiles(test *testing.T, root string, files map[string]string) {
	test.Helper()
	for filePath, contents := range files {
		absolute := filepath.Join(root, filepath.FromSlash(filePath))
		if makeError := os.MkdirAll(filepath.Dir(absolute), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(absolute, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
}
