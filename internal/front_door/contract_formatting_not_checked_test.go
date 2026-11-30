package front_door

import (
	"encoding/json"
	"strings"
	"testing"
)

// strayFormatReason is cohere-swift's reason for formatting nothing while a `.swift-format` is there, as
// HouseSwiftFormat.formattingSkipped spells it.
const strayFormatReason = "a .swift-format is at or above the files, so formatting was skipped until it is deleted"

// swiftStreamStrayFormat is the clean Swift stream as cohere-swift writes it over a package with a `.swift-format` at
// its root (#bj5egnw): the leftover's finding before the fix record, a fix record that formatted nothing and says why,
// and a summary that fails on the finding. With skipped false the fix record leaves out formattingNotChecked, as a
// child before the field does.
func swiftStreamStrayFormat(test *testing.T, skipped bool) []string {
	test.Helper()
	lines := contractFixture(test, "Clean.jsonl")
	var stream []string
	found := false
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, `{"kind":"fix"`):
			stream = append(stream, `{"kind":"finding","source":"format","file":"/project/.swift-format","line":1,`+
				`"column":1,"severity":"error","rule":"cohere-swift/consistency-require-formatting",`+
				`"messageId":"leftoverConfiguration","message":"this is a .swift-format","fixes":[],"suggestions":[]}`)
			fix := strings.Replace(line, `"filesNotFormatted":0,"notFormattedReasons":{}`,
				`"filesNotFormatted":2,"notFormattedReasons":{"`+strayFormatReason+`":2}`, 1)
			if skipped {
				fix = strings.TrimSuffix(fix, "}") + `,"formattingNotChecked":"` + strayFormatReason + `"}`
			}
			stream = append(stream, fix)
			found = true
		case strings.HasPrefix(line, `{"kind":"summary"`):
			stream = append(stream, `{"kind":"summary","findings":1,"complete":true,"exitCode":1}`)
		default:
			stream = append(stream, line)
		}
	}
	if !found {
		test.Fatal("Clean.jsonl holds no fix record")
	}
	return stream
}

// renderSwiftStreamFailing renders a Swift stream under one output mode from a fresh summary, for a stream whose
// summary exits 1.
func renderSwiftStreamFailing(test *testing.T, mode outputMode, lines []string) (string, runSummary) {
	test.Helper()
	testInvocation.output, testInvocation.summary = outputSettings{Mode: mode}, runSummary{}
	output, exitCode, renderRecordsInError := renderRecordsIn(test, swiftLanguage, contractModeCheck, lines, 1, nil)
	if renderRecordsInError != nil || exitCode != 1 {
		test.Fatalf("exit %d, err %v, want exit 1\n%s", exitCode, renderRecordsInError, output)
	}
	return output, testInvocation.summary
}

// A Swift run that skipped formatting while a `.swift-format` was there (#bj5egnw) names the skip as the gap a
// TypeScript run without a formatter names: `💅 formatting not checked` on the footer, `gaps.formattingNotChecked`
// under `--json`, beside the leftover's finding, and the run fails on that finding. It is not read as a run that fell
// short without saying where, since every phase ran and the run is complete.
// Not parallel: it swaps testInvocation's output and summary, which the record acceptors set
func TestASwiftRunNamesFormattingSkippedForAStraySwiftFormat(test *testing.T) {
	restorePackageStateAfter(test)
	stream := swiftStreamStrayFormat(test, true)
	const marker = "💅 formatting not checked"

	verbose, summary := renderSwiftStreamFailing(test, outputVerbose, stream)
	requireLines(test, verbose,
		"/project/.swift-format:1:1 - this is a .swift-format",
		strayFormatReason,
		marker,
	)
	forbidLines(test, verbose, "did not run", "without saying where", "--verbose says where")
	if !summary.Gaps.FormattingNotChecked {
		test.Error("the gap is not set")
	}

	human, _ := renderSwiftStreamFailing(test, outputHuman, stream)
	requireLines(test, human, marker)

	jsonOutput, _ := renderSwiftStreamFailing(test, outputJson, stream)
	var decoded struct {
		Gaps struct {
			FormattingNotChecked bool `json:"formattingNotChecked"`
		} `json:"gaps"`
	}
	summaryLine := summaryJsonOf(test, jsonOutput)
	if decodeError := json.Unmarshal([]byte(summaryLine), &decoded); decodeError != nil {
		test.Fatalf("the summary line does not decode: %v\n%s", decodeError, summaryLine)
	}
	if !decoded.Gaps.FormattingNotChecked {
		test.Errorf("under --json the gap is not named:\n%s", summaryLine)
	}
}

// A fix record without the field, from a run that skipped nothing or a child before it, names no formatting gap.
// Not parallel: it swaps testInvocation's output and summary, which the record acceptors set
func TestASwiftRunThatSkippedNoFormattingNamesNoGap(test *testing.T) {
	restorePackageStateAfter(test)
	for _, run := range []struct {
		name   string
		stream []string
		exit   int
	}{
		{name: "a clean run", stream: contractFixture(test, "Clean.jsonl"), exit: 0},
		{name: "a fix record without the field", stream: swiftStreamStrayFormat(test, false), exit: 1},
	} {
		testInvocation.output, testInvocation.summary = outputSettings{Mode: outputHuman}, runSummary{}
		human, exitCode, renderError := renderRecordsIn(test, swiftLanguage, contractModeCheck, run.stream, run.exit,
			nil)
		if renderError != nil || exitCode != run.exit {
			test.Fatalf("%s: exit %d, err %v\n%s", run.name, exitCode, renderError, human)
		}
		forbidLines(test, human, "formatting not checked")
		if testInvocation.summary.Gaps.FormattingNotChecked {
			test.Errorf("%s: the gap is set", run.name)
		}
	}
}
