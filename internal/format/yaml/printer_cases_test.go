package yaml

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
	"github.com/system-inc/cohere/internal/format/printing"
	"github.com/system-inc/cohere/internal/testing/recorded"
)

// printerCasesDirectory holds the printer's cases that a litmus of planted mutants (#1mcvp3r) found no fixture
// reaching, written for them (#3jkxxs1): inputs.json, and answers.json, what the fork's formatter printed for
// each. The goldens under testdata/oracle are read-only, pinned to the bundles that recorded them, so these are a
// recorded set of their own (see package recorded). Its answers came from those same bundles, recovered from
// cohere's history and checked against the pin before an answer was taken, run by node in a sandbox; the
// recorder is record-yaml.mjs, attached to #3jkxxs1, its format mode. They were kept as fingerprints at first,
// and each answer's text was written back (#fje72wc) from our printer's output, which had exactly the recorded
// fingerprint, the first 16 hex digits of its SHA-256 and its length, for every one.
var printerCasesDirectory = filepath.Join("testdata", "printer_cases")

// printerCaseOptions are the options the recorder passed the fork, the standard format's as they stood, spelled out
// so a change to the standard format cannot leave these answers compared under options they were not recorded for.
var printerCaseOptions = format_options.Options{
	TabWidth:        4,
	UseTabs:         false,
	Semi:            true,
	SingleQuote:     true,
	PrintWidth:      120,
	TrailingComma:   "all",
	BracketSpacing:  true,
	BracketSameLine: false,
	ArrowParens:     "always",
	EndOfLine:       "lf",
}

// printerCaseProseWraps are the proseWraps every case is formatted under, each its own answer.
var printerCaseProseWraps = []string{"preserve", "always", "never"}

// printerCaseAnswer is one recorded answer: the case it was recorded for, the proseWrap, and what the fork
// printed or the error it gave.
type printerCaseAnswer struct {
	recorded.RecordedFor
	ProseWrap string `json:"proseWrap"`
	oracle_testing.Answer
}

// printerCaseKey is an answer's name as Match pairs it: the case's name and the proseWrap.
func printerCaseKey(name string, proseWrap string) string {
	return name + ", proseWrap " + proseWrap
}

// printerCasesKeptByTheFork are the cases whose fork answer keeps a node as written after a prettier-ignore, which
// cohere reads as an ordinary comment and so formats (#ft27ahs): each is compared, under every proseWrap, with the
// fork's answer with the nodes named here put as ours prints them (oracle_testing.Answer.WithKeptNodesFormatted),
// and everything else must match it byte for byte.
var printerCasesKeptByTheFork = map[string][]oracle_testing.KeptNode{
	"two leading comments": {{Kept: "key:   [a,b]", Formatted: "key: [a, b]"}},
}

// TestPrinterCasesMatchTheFork formats each case under every proseWrap and holds it to the fork's recorded
// answer: the same text, or a refusal on both sides, ours a syntax error. A mismatch shows the lines where the
// fork's text and ours part, and both in full.
func TestPrinterCasesMatchTheFork(test *testing.T) {
	test.Parallel()
	inputs, inputEntries, readInputsError := recorded.ReadInputs(filepath.Join(printerCasesDirectory, "inputs.json"))
	if readInputsError != nil {
		test.Fatal(readInputsError)
	}
	answersFile, readJsonError := recorded.ReadJson[recorded.Answers[printerCaseAnswer]](
		filepath.Join(printerCasesDirectory, "answers.json"),
	)
	if readJsonError != nil {
		test.Fatal(readJsonError)
	}
	var caseEntries []recorded.Entry
	for index, input := range inputs {
		for _, proseWrap := range printerCaseProseWraps {
			caseEntries = append(caseEntries, recorded.Entry{
				Name:  printerCaseKey(input.Name, proseWrap),
				Input: inputEntries[index].Input,
			})
		}
	}
	answerEntries := make([]recorded.Entry, len(answersFile.Answers))
	for index, answer := range answersFile.Answers {
		answerEntries[index] = recorded.Entry{
			Name:  printerCaseKey(answer.Name, answer.ProseWrap),
			Input: answer.Entry().Input,
		}
	}
	indexes, matchError := recorded.Match(caseEntries, answerEntries)
	if matchError != nil {
		test.Fatalf("%s: %v: record them again with record-yaml.mjs, attached to #3jkxxs1", printerCasesDirectory,
			matchError)
	}
	for index, input := range inputs {
		for proseWrapIndex, proseWrap := range printerCaseProseWraps {
			answer := answersFile.Answers[indexes[index*len(printerCaseProseWraps)+proseWrapIndex]]
			ours, formatError := formatFullStack("fixture.yaml", input.Text, printerCaseOptions, proseWrap, nil)
			if keptNodes, isKept := printerCasesKeptByTheFork[input.Name]; isKept {
				var keptError error
				if answer.Answer, keptError = answer.WithKeptNodesFormatted(keptNodes); keptError != nil {
					test.Errorf("%s, proseWrap %s: %v", input.Name, proseWrap, keptError)
					continue
				}
			}
			switch {
			case answer.Refused():
				if formatError == nil || !printing.IsSyntax(formatError) {
					test.Errorf("%s, proseWrap %s: the fork refused it (%v) and Format gave %q, %v", input.Name,
						proseWrap, answer.Answer, ours, formatError)
				}
			case formatError != nil:
				test.Errorf("%s, proseWrap %s: Format: %v", input.Name, proseWrap, formatError)
			case !answer.Is(ours):
				test.Errorf("%s, proseWrap %s: %s", input.Name, proseWrap, answer.Against(ours))
			}
		}
	}
	test.Logf("%d cases under %d proseWraps, answered by %s, recorded %s", len(inputs), len(printerCaseProseWraps),
		answersFile.Source, answersFile.Recorded)
}
