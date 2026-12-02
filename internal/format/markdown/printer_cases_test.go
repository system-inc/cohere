package markdown

import (
	"path/filepath"
	"strconv"
	"testing"

	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/testing/recorded"
)

// printerCasesDirectory holds the printer's cases that a litmus of planted mutants (#1mcvp3r) found no fixture
// reaching, written for them (#gnejse1): inputs.json, and answers.json, what the fork's formatter printed for
// each. The goldens under testdata/oracle are read-only, pinned to the bundles that recorded them, so these are a
// recorded set of their own (see package recorded). Its answers came from those same bundles, recovered from
// cohere's history and checked against the pin before an answer was taken, run by node in a sandbox; the
// recorder is record-markdown.mjs, attached to #gnejse1, its format mode. Each answer is the fork's text, so a red
// shows both sides (#fje72wc): they were recorded again with the recorder keeping the text it had kept only as a
// fingerprint, and every text came back to the fingerprint it replaced.
var printerCasesDirectory = filepath.Join("testdata", "printer_cases")

// printerCaseOptions are the options the recorder passed the fork but tabWidth, format_options.Default() as it
// stood, spelled out so a change to the defaults cannot leave these answers compared under options they were not
// recorded for.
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

// printerCaseTabWidths are the tabWidths every case is formatted under: the default, and 2 and 8, where a list's
// alignment to a tab stop reads differently.
var printerCaseTabWidths = []int{4, 2, 8}

// printerCaseProseWraps are the proseWraps every case is formatted under at each tabWidth, each its own answer.
var printerCaseProseWraps = []string{"preserve", "always", "never"}

// printerCaseAnswer is one recorded answer: the case it was recorded for, the proseWrap and the tabWidth, and what
// the fork printed, or the message of the error it gave instead. Output is a pointer because an empty text is an
// answer of its own and not a missing one.
type printerCaseAnswer struct {
	recorded.RecordedFor
	ProseWrap string  `json:"proseWrap"`
	TabWidth  int     `json:"tabWidth"`
	Output    *string `json:"output,omitempty"`
	Error     string  `json:"error,omitempty"`
}

// printerCaseKey is an answer's name as Match pairs it: the case's name, the proseWrap and the tabWidth.
func printerCaseKey(name string, proseWrap string, tabWidth int) string {
	return name + ", proseWrap " + proseWrap + ", tabWidth " + strconv.Itoa(tabWidth)
}

// TestPrinterCasesMatchTheFork formats each case under every tabWidth and proseWrap and holds it to the fork's
// recorded answer: the same text, or a refusal on both sides. A mismatch names the case and prints the fork's text
// beside ours (differential.Beside), since the bundles that printed it are not part of cohere.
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
		for _, tabWidth := range printerCaseTabWidths {
			for _, proseWrap := range printerCaseProseWraps {
				caseEntries = append(caseEntries, recorded.Entry{
					Name:  printerCaseKey(input.Name, proseWrap, tabWidth),
					Input: inputEntries[index].Input,
				})
			}
		}
	}
	answerEntries := make([]recorded.Entry, len(answersFile.Answers))
	for index, answer := range answersFile.Answers {
		answerEntries[index] = recorded.Entry{
			Name:  printerCaseKey(answer.Name, answer.ProseWrap, answer.TabWidth),
			Input: answer.Entry().Input,
		}
	}
	indexes, matchError := recorded.Match(caseEntries, answerEntries)
	if matchError != nil {
		test.Fatalf("%s: %v: record them again with record-markdown.mjs, attached to #gnejse1",
			printerCasesDirectory, matchError)
	}
	position := 0
	for _, input := range inputs {
		for _, tabWidth := range printerCaseTabWidths {
			options := printerCaseOptions
			options.TabWidth = tabWidth
			for _, proseWrap := range printerCaseProseWraps {
				answer := answersFile.Answers[indexes[position]]
				position++
				ours, formatError := formatWithProseWrap(input.Text, options, proseWrap, nil)
				switch {
				case answer.Error != "":
					if formatError == nil {
						test.Errorf("%s: the fork refused it (%s) and Format gave %q",
							printerCaseKey(input.Name, proseWrap, tabWidth), answer.Error, ours)
					}
				case answer.Output == nil:
					test.Errorf("%s: the answer holds neither an output nor an error",
						printerCaseKey(input.Name, proseWrap, tabWidth))
				case formatError != nil:
					test.Errorf("%s: Format: %v", printerCaseKey(input.Name, proseWrap, tabWidth), formatError)
				case ours != *answer.Output:
					test.Errorf("%s: ours is not the fork's, %s", printerCaseKey(input.Name, proseWrap, tabWidth),
						differential.Beside("the fork's", *answer.Output, "ours", ours))
				}
			}
		}
	}
	test.Logf("%d cases under %d tabWidths and %d proseWraps, answered by %s, recorded %s", len(inputs),
		len(printerCaseTabWidths), len(printerCaseProseWraps), answersFile.Source, answersFile.Recorded)
}
