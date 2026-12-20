package markdown

import (
	"path/filepath"
	"strconv"
	"testing"

	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/markdown/markdown_testing"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
	"github.com/system-inc/cohere/internal/testing/recorded"
)

// printerCasesDirectory holds the printer's cases that a litmus of planted mutants (#1mcvp3r) found no fixture
// reaching, written for them (#gnejse1): inputs.json, and answers.json, what the fork's formatter printed for
// each. The goldens under testdata/oracle are read-only, pinned to the bundles that recorded them, so these are a
// recorded set of their own (see package recorded). Its answers came from those same bundles, recovered from
// cohere's history and checked against the pin before an answer was taken, run by node in a sandbox; the
// recorder is record-markdown.mjs, attached to #gnejse1, its format mode. Each answer is the fork's text, so a red
// shows both sides (#fje72wc): they were recorded first as fingerprints, then again with the recorder keeping the
// text, and every text came back to the fingerprint it replaced. An answer names its case and not the case's
// text, which inputs.json already holds, so an edited input is caught by the output it changes.
var printerCasesDirectory = filepath.Join("testdata", "printer_cases")

// printerCaseOptions are the options the recorder passed the fork but tabWidth, the standard format's as they stood,
// spelled out so a change to the standard format cannot leave these answers compared under options they were not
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

// printerCaseCombination is one proseWrap and tabWidth a case is formatted under, each its own answer.
type printerCaseCombination struct {
	proseWrap string
	tabWidth  int
}

// printerCaseCombinations are the combinations each case is formatted under, named by the case. Every case was
// recorded under all nine of proseWrap preserve, always and never by tabWidth 4, 2 and 8, then kept (#gnejse1)
// under the default, preserve at 4, and the combinations that catch its mutant, two where two do, the default
// counted where it is one: the rest caught nothing more. A case's mutant is named beside it, with where it fails.
var printerCaseCombinations = map[string][]printerCaseCombination{
	// M3, every combination.
	"doubled backslash before a star in emphasis": {{"preserve", 4}, {"always", 4}},
	// M10, every combination.
	"code ending in a backtick": {{"preserve", 4}, {"always", 4}},
	// M11 and M12, every combination.
	"title with both quotes and a parenthesis": {{"preserve", 4}, {"always", 4}},
	// M14, never alone.
	"long footnote definition": {{"preserve", 4}, {"never", 4}, {"never", 2}},
	// M15, always alone.
	"long definition": {{"preserve", 4}, {"always", 4}, {"always", 2}},
	// M16, always alone.
	"dash after a wrapped line": {{"preserve", 4}, {"always", 4}, {"always", 2}},
	// M17, tabWidth 8 alone.
	"ordered list aligned four short of a tab stop": {{"preserve", 4}, {"preserve", 8}, {"always", 8}},
	// M21, never alone.
	"table wider than the print width": {{"preserve", 4}, {"never", 4}, {"never", 2}},
	// M22, every combination.
	"html block after a paragraph": {{"preserve", 4}, {"always", 4}},
	// M24, always and never.
	"wiki link holding a tab": {{"preserve", 4}, {"always", 4}, {"never", 4}},
	// M28, every combination.
	"ordered list numbered from zero": {{"preserve", 4}, {"always", 4}},
	// M39, every combination.
	"star opening the second part of an emphasis": {{"preserve", 4}, {"always", 4}},
	// M42, always and never.
	"line break before leading punctuation": {{"preserve", 4}, {"always", 4}, {"never", 4}},
	// M44, always alone.
	"long setext heading": {{"preserve", 4}, {"always", 4}, {"always", 2}},
	// M45, always alone.
	"Latin and Hangul with no space": {{"preserve", 4}, {"always", 4}, {"always", 2}},
	// M47, every combination.
	"bare URL in emphasis": {{"preserve", 4}, {"always", 4}},
	// M48, every combination.
	"html block ending in a no-break space": {{"preserve", 4}, {"always", 4}},
	// M53, tabWidth 2 alone.
	"indented ordered list": {{"preserve", 4}, {"preserve", 2}, {"always", 2}},
}

// printerCasesKeepingMarkers are the cases, by printerCaseKey, whose emphasis markers the fork rewrites and ours
// keeps as written (#ztfxyw0): each differs from the fork's answer by markers alone, and keeps the input's (see
// markdown_testing.Compare).
var printerCasesKeepingMarkers = map[string]bool{
	"dash after a wrapped line, proseWrap preserve, tabWidth 4": true,
	"dash after a wrapped line, proseWrap always, tabWidth 4":   true,
	"dash after a wrapped line, proseWrap always, tabWidth 2":   true,
}

// printerCaseAnswer is one recorded answer: the case it was recorded for, by name, the proseWrap and the
// tabWidth, and what the fork printed or the error it gave.
type printerCaseAnswer struct {
	Name      string `json:"name"`
	ProseWrap string `json:"proseWrap"`
	TabWidth  int    `json:"tabWidth"`
	oracle_testing.Answer
}

// printerCaseKey is an answer's name as Match pairs it: the case's name, the proseWrap and the tabWidth.
func printerCaseKey(name string, combination printerCaseCombination) string {
	return name + ", proseWrap " + combination.proseWrap + ", tabWidth " + strconv.Itoa(combination.tabWidth)
}

// TestPrinterCasesMatchTheFork formats each case under its printerCaseCombinations and holds it to the fork's
// recorded answer: the same text, or a refusal on both sides. Answers pair with combinations by name, so an
// answer for no case or combination, one given twice, or a combination with none fails. A mismatch names the case
// and shows the lines where the fork's text and ours part, and both in full.
func TestPrinterCasesMatchTheFork(test *testing.T) {
	test.Parallel()
	inputs, _, readInputsError := recorded.ReadInputs(filepath.Join(printerCasesDirectory, "inputs.json"))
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
	inputNames := make(map[string]bool, len(inputs))
	for _, input := range inputs {
		inputNames[input.Name] = true
		combinations, named := printerCaseCombinations[input.Name]
		if !named {
			test.Fatalf("%q names no combinations in printerCaseCombinations", input.Name)
		}
		for _, combination := range combinations {
			caseEntries = append(caseEntries, recorded.Entry{Name: printerCaseKey(input.Name, combination)})
		}
	}
	for name := range printerCaseCombinations {
		if !inputNames[name] {
			test.Errorf("printerCaseCombinations names %q, which is no case in inputs.json", name)
		}
	}
	answerEntries := make([]recorded.Entry, len(answersFile.Answers))
	for index, answer := range answersFile.Answers {
		answerEntries[index] = recorded.Entry{
			Name: printerCaseKey(answer.Name, printerCaseCombination{answer.ProseWrap, answer.TabWidth}),
		}
	}
	indexes, matchError := recorded.Match(caseEntries, answerEntries)
	if matchError != nil {
		test.Fatalf("%s: %v: record them again with record-markdown.mjs, attached to #gnejse1",
			printerCasesDirectory, matchError)
	}
	position := 0
	for _, input := range inputs {
		for _, combination := range printerCaseCombinations[input.Name] {
			answer := answersFile.Answers[indexes[position]]
			position++
			options := printerCaseOptions
			options.TabWidth = combination.tabWidth
			ours, formatError := formatWithProseWrap(input.Text, options, combination.proseWrap, nil)
			switch {
			case answer.Refused():
				if formatError == nil {
					test.Errorf("%s: the fork refused it (%v) and Format gave %q",
						printerCaseKey(input.Name, combination), answer.Answer, ours)
				}
			case formatError != nil:
				test.Errorf("%s: Format: %v", printerCaseKey(input.Name, combination), formatError)
			default:
				key := printerCaseKey(input.Name, combination)
				departures := markdown_testing.Departures{KeepsMarkers: printerCasesKeepingMarkers[key]}
				compareError := markdown_testing.Compare(answer.Answer, input.Text, ours, departures)
				if compareError != nil {
					test.Errorf("%s: %v", key, compareError)
				}
			}
		}
	}
	test.Logf("%d cases under %d combinations, answered by %s, recorded %s", len(inputs), len(caseEntries),
		answersFile.Source, answersFile.Recorded)
}
