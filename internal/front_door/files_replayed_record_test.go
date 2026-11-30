package front_door

import (
	"strings"
	"testing"
	"time"
)

// A lint record's filesReplayed reaches the summary from either child (#q5bqgkx): of the files walked, the cached and
// cache.filesReplayed are its count and checked is the rest, as a TypeScript run splits them, and the summary names
// the child's language. A record replaying more files than it walked is refused, since its summary could only lie.
//
// Not parallel: it drives check runs through contractRun, whose record acceptors set testInvocation's summary.
func TestALintRecordsReplayedFilesReachTheSummary(test *testing.T) {
	restorePackageStateAfter(test)
	_, goSummary := renderGoStreamAs(test, outputJson, goStreamWithLintField(test, "filesReplayed", "2"))
	if goSummary.Language != "Go" || goSummary.FilesInScope != 3 || goSummary.FilesChecked != 1 ||
		goSummary.FilesCached != 2 || goSummary.Cache.FilesReplayed != 2 {
		test.Errorf("a Go record replaying 2 of its 3 files gave the summary %+v", goSummary)
	}

	// A stand-in cohere-swift's stream, its lint record replaying 1 of the 2 files it walked.
	swiftLines := contractFixture(test, "Clean.jsonl")
	replayed := 0
	for index, line := range swiftLines {
		if strings.HasPrefix(line, `{"kind":"lint"`) {
			swiftLines[index] = strings.Replace(line, `"filesReplayed":0`, `"filesReplayed":1`, 1)
			replayed++
		}
	}
	if replayed != 1 || !strings.Contains(strings.Join(swiftLines, "\n"), `"filesWalked":2`) {
		test.Fatalf("Clean.jsonl no longer holds one lint record walking 2 files with filesReplayed 0")
	}
	testInvocation.output, testInvocation.summary = outputSettings{Mode: outputJson}, runSummary{}
	output, exitCode, renderError := renderRecordsStartedAt(test, swiftLanguage, contractModeCheck, swiftLines, 0, nil,
		time.Now())
	if renderError != nil || exitCode != 0 {
		test.Fatalf("exit %d, err %v\n%s", exitCode, renderError, output)
	}
	if testInvocation.summary.Language != "Swift" || testInvocation.summary.FilesInScope != 2 ||
		testInvocation.summary.FilesChecked != 1 || testInvocation.summary.FilesCached != 1 ||
		testInvocation.summary.Cache.FilesReplayed != 1 {
		test.Errorf("a Swift record replaying 1 of its 2 files gave the summary %+v", testInvocation.summary)
	}

	testInvocation.output, testInvocation.summary = outputSettings{Mode: outputJson}, runSummary{}
	_, _, refusal := renderRecordsStartedAt(test, goLanguage("module"), contractModeCheck,
		goStreamWithLintField(test, "filesReplayed", "4"), 0, nil, time.Now())
	if refusal == nil || !strings.Contains(refusal.Error(), "replays 4 files of the 3 it walked") {
		test.Errorf("a record replaying 4 of the 3 files it walked was not refused: %v", refusal)
	}
}
