package driver

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The reasons NotJudged.jsonl gives, in cohere-swift's words
// (swift_language/Sources/CohereSwift/Contract/LintRecord.swift).
const (
	typeErrorReason = "the code there, or code it uses, doesn't type-check; `cohere --types` shows why"
	ownershipReason = "which modules are the project's own could not be told: neither the index nor the build's " +
		"compile arguments name the module of Kit"
)

// renderNotJudged renders a Swift stream that ends its run with exit 1 under one output mode, and returns what it
// printed with the run and its summary.
func renderNotJudged(test *testing.T, mode outputMode, lines []string) (string, *cohereInvocation) {
	test.Helper()
	invocation := isolatedInvocation()
	invocation.output = outputSettings{Mode: mode}
	output, exitCode, renderError := renderRecordsOwn(test, invocation, swiftLanguage, contractModeCheck, lines, 1, nil)
	if renderError != nil || exitCode != 1 {
		test.Fatalf("exit %d, err %v\n%s", exitCode, renderError, output)
	}
	return output, invocation
}

// A Swift run whose typed rules left files unjudged says so once for each reason, with its count, and never as a crash
// (#qbwphz7): the files only under `--verbose`, one marker in the footer every view ends with, and each file with its
// reason in `--json`'s gaps. The run found nothing and every other rule judged every file, so the files are still
// counted checked, and this gap alone is what fails it.
func TestASwiftRunSaysWhatItsTypedRulesDidNotJudge(test *testing.T) {
	test.Parallel()
	stream := contractFixture(test, "NotJudged.jsonl")
	const several = "  2 Swift files not judged by the typed rules, since " + typeErrorReason + "\n"
	const one = "  1 Swift file not judged by the typed rules, since " + ownershipReason + "\n"
	const marker = "⚠ 3 Swift files not judged by the typed rules"
	const broken = "/project/Sources/Sample/Broken.swift"
	const clock = "/project/Sources/Sample/Clock.swift"
	const user = "/project/Sources/Sample/User.swift"

	human, invocation := renderNotJudged(test, outputHuman, stream)
	requireLines(test, human, several+one, marker, "✗", "4 checked")
	forbidLines(test, human, broken, clock, user, "crash", "bug in cohere", "could not finish", "--verbose says where")

	summary := invocation.summary
	want := []uncheckedContractFile{
		{File: broken, Reason: typeErrorReason, Language: "Swift"},
		{File: clock, Reason: ownershipReason, Language: "Swift"},
		{File: user, Reason: typeErrorReason, Language: "Swift"},
	}
	if !reflect.DeepEqual(summary.Gaps.NotJudged, want) {
		test.Errorf("the gap is %+v, want %+v", summary.Gaps.NotJudged, want)
	}
	if summary.Findings != 0 || summary.TypeErrors != 0 || summary.Gaps.CrashedFiles != 0 || summary.Gaps.Unread != "" {
		test.Errorf("the run failed on more than the files not judged: %+v", summary)
	}
	if !summary.failed() {
		test.Error("a run whose only fault is files not judged did not fail")
	}
	summary.Gaps.NotJudged = nil
	if summary.failed() {
		test.Error("the control: the same run with every file judged fails on something else")
	}

	verbose, _ := renderNotJudged(test, outputVerbose, stream)
	requireLines(test, verbose,
		several+"    "+broken+"\n    "+user+"\n"+one+"    "+clock+"\n",
		"  0 files crashed",
		marker,
	)

	jsonOutput, _ := renderNotJudged(test, outputJson, stream)
	var decoded struct {
		Verdict string `json:"verdict"`
		Gaps    struct {
			NotJudged []uncheckedContractFile `json:"notJudged"`
		} `json:"gaps"`
	}
	summaryLine := summaryJsonOf(test, jsonOutput)
	if decodeError := json.Unmarshal([]byte(summaryLine), &decoded); decodeError != nil {
		test.Fatalf("the summary line does not decode: %v\n%s", decodeError, summaryLine)
	}
	if !reflect.DeepEqual(decoded.Gaps.NotJudged, want) || decoded.Verdict != "fail" {
		test.Errorf("under --json the verdict is %q and the gap %+v:\n%s", decoded.Verdict, decoded.Gaps.NotJudged,
			summaryLine)
	}
	forbidLines(test, jsonOutput, "not judged by the typed rules")
}

// Such a run is never recorded, so the next one judges the files again rather than replay the gap.
func TestARunWithFilesNotJudgedIsNeverRecorded(test *testing.T) {
	test.Parallel()
	run := newContractRun(isolatedInvocation(), discardedOutput(), contractModeCheck, swiftLanguage, "", time.Now())
	for _, line := range contractFixture(test, "NotJudged.jsonl") {
		if acceptError := run.accept([]byte(line)); acceptError != nil {
			test.Fatal(acceptError)
		}
	}
	if reason := contractRunUnrecordable(run, 1); !strings.Contains(reason, "did not check everything") {
		test.Errorf("a run with files not judged may be recorded: %q", reason)
	}
}

// A record without the field, every one of a run that judged its files, says nothing of it in any view.
func TestARunThatJudgedEveryFileSaysNothingOfIt(test *testing.T) {
	test.Parallel()
	for _, mode := range []outputMode{outputHuman, outputVerbose, outputJson} {
		output, invocation := renderNotJudged(test, mode, contractFixture(test, "LintOnly.jsonl"))
		forbidLines(test, output, "not judged", "notJudged")
		if invocation.summary.Gaps.NotJudged != nil {
			test.Errorf("the gap is %v, want none", invocation.summary.Gaps.NotJudged)
		}
	}
}

// A stream that contradicts itself over a file not judged is refused: a summary calling the run complete, a file named
// as crashed too, or twice, and one with no reason.
func TestAStreamThatContradictsItsFilesNotJudgedIsRefused(test *testing.T) {
	test.Parallel()
	const broken = "/project/Sources/Sample/Broken.swift"
	for name, given := range map[string]struct{ replace, with, want string }{
		"complete": {
			replace: `"complete":false,"exitCode":1`, with: `"complete":true,"exitCode":0`,
			want: "calls the run complete",
		},
		"crashed too": {
			replace: `"crashes":[]`, with: `"crashes":[{"file":"` + broken + `","error":"it failed"}]`,
			want: "names " + broken + " as not judged and as crashed",
		},
		"named twice": {
			replace: "/project/Sources/Sample/User.swift", with: broken,
			want: "names " + broken + " as not judged twice",
		},
		"no reason": {
			replace: ownershipReason, with: "",
			want: "with no file or no reason",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			stream := strings.Join(contractFixture(test, "NotJudged.jsonl"), "\n")
			if strings.Count(stream, given.replace) != 1 {
				test.Fatalf("NotJudged.jsonl holds %q %d times, want once", given.replace,
					strings.Count(stream, given.replace))
			}
			lines := strings.Split(strings.Replace(stream, given.replace, given.with, 1), "\n")
			output, _, renderError := renderRecordsOwn(test, isolatedInvocation(), swiftLanguage, contractModeCheck,
				lines, 1, nil)
			if renderError == nil || !strings.Contains(renderError.Error(), given.want) {
				test.Errorf("the stream was not refused for %q: %v\n%s", given.want, renderError, output)
			}
		})
	}
}
