package micromark

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/testing/recorded"
)

// The event oracle: the fork's own micromark, run by Node with the extensions parse-markdown.js passes, asked
// for the event stream of each input. The Go port must produce the same stream, every token's type, direction
// and both positions, before mdast-util-from-markdown is ever involved, so a construct is measured at the
// layer it was written in.
//
// Upstream's answers are recorded, so the tests run no node and read nothing outside this repository. They are
// micromark 4.0.2's with micromark-extension-gfm 3.0.0, micromark-extension-math 3.1.0,
// @braindb/micromark-extension-wiki-link 0.1.0 and the fork's own liquid and html-text extensions, from the
// Prettier fork's node_modules and src, each package's production build, which is what the bundle carries,
// run by Node 24.14.1 on 2026-11-26. TestHtmlFlowEvents and TestHtmlTextOverrideEvents were recorded again whole
// on 2026-11-30, when a row joined each for a litmus gap (#gnejse1), and every earlier answer came back the same;
// those two rows' events, kept then as fingerprints, were written from the port's, which had the very ones kept.
// The one thing Node cannot reproduce is the bundle's rewritten Unicode punctuation class, which is why the Go
// side generates that table from the bundle instead; inputs here should not depend on a code point whose
// classification changed between the bundle's Unicode and the recording Node's.
//
// Each test's answers are testdata/micromark_js/<TestName>.json, plain JSON: the day they were recorded, which
// of the recorder's modes asked for them, and one answer a line. The inputs are the fixture lists beside each
// construct, and each answer records its input's text, or the text's sha256 for a long one, and is paired with
// it by recorded.Match, so an edited, added or removed fixture fails naming itself alone rather than comparing
// against a stale answer. They were paired by order under one fingerprint of every input for a while
// (#1mcvp3r), and a deleted answer then set every row after it against its neighbour's. An
// answer keeps upstream's events whole, one JSON array of event descriptions on its line, and a mismatch
// shows upstream's events beside the port's, one a line, through differential.Beside, so the red lands on the
// event that moved. The answers were kept as fingerprints for a while (#1mcvp3r), and a red could then show only
// the port's side; each was written back (#fje72wc) from the answers as recorded, only where its fingerprint was
// the one kept. Upstream's can never be recorded again, since the packages that answered are gone from this
// repository. The recorders were the two files attached to #vs0zx54: record-micromark-inputs_test.go, copied into
// this package for one run, wrote every recorded test's inputs to a JSON file, and record-micromark-events.mjs,
// run by Node in a sandbox with no network, read that file and wrote each test's answers with their events whole.
//
// Each construct's list was then cut (#fje72wc) to the rows that catch mutants planted in the port: 184 of them,
// five to twelve a construct, each a flipped condition, an off-by-one, a dropped case, a wrong token type or a lost
// position behind a switch, every one run against every row. A list keeps, for each mutant it caught, two rows that
// catch it where the whole list had two, and its first row, its plainest case, and after the cut every mutant
// fails exactly the tests it failed before. So a heading in a list names the behaviour its rows sit in, not every
// case it once held. eventFixtures, the core's own list, is kept whole, and the documents were cut the same way
// (#mvc27qm) to the five eventDocuments names.

// micromarkJsDirectory holds upstream's recorded answers, one file per test.
var micromarkJsDirectory = filepath.Join("testdata", "micromark_js")

// eventAnswers is one test's recorded answers: the day they were recorded, which of the recorder's modes asked
// for them, and one answer per input.
type eventAnswers struct {
	Recorded string        `json:"recorded"`
	Mode     string        `json:"mode"`
	Answers  []eventAnswer `json:"answers"`
}

// eventAnswer is upstream's answer for one input, paired with it by the input's inputKey: its text, or the
// text's sha256 when it is digestedInputLength bytes or longer. In the Events modes it is the event descriptions
// upstream gave, as portEvents writes them (or one "error: " line when upstream threw); in the table align mode
// it is each table's `_align`, joined by commas. Text is a pointer so the empty input reads as recorded.
type eventAnswer struct {
	Text   *string  `json:"text"`
	Sha256 string   `json:"sha256"`
	Events []string `json:"events"`
	Aligns []string `json:"aligns"`
}

// digestedInputLength is the length from which an answer records its input's sha256 instead of its text, so a
// whole document is not kept twice.
const digestedInputLength = 200

// inputKey is what an answer records of input: its text, or its sha256 from digestedInputLength bytes on.
func inputKey(input string) string {
	if len(input) < digestedInputLength {
		return input
	}
	return recorded.Digest([]byte(input))
}

// entry is the answer as recorded.Match pairs it: its input's key as both its name and what it was recorded for.
func (answer eventAnswer) entry() recorded.Entry {
	if answer.Text != nil {
		return recorded.Entry{Name: *answer.Text, Input: *answer.Text}
	}
	return recorded.Entry{Name: answer.Sha256, Input: answer.Sha256}
}

// eventsDifference compares the port's events for an input with upstream's recorded ones, each written one
// description a line, which no description breaks, and on a mismatch gives differential.Beside's account: the
// first event where they part, the events around it on each side, numbered, and then both lists whole.
// Upstream's can never be recorded again, so the port's are what to fix.
func eventsDifference(expected []string, actual []string) string {
	expectedText, actualText := strings.Join(expected, "\n"), strings.Join(actual, "\n")
	if expectedText == actualText {
		return ""
	}
	return "upstream's events and the port's part at " +
		differential.Beside("upstream's", expectedText, "the port's", actualText)
}

// unansweredEvents is the failure for an input the recorded answers hold no answer for: the port's events, whole
// and one a line, so the red still shows what the port gives.
func unansweredEvents(actual []string) string {
	return fmt.Sprintf("no recorded answer, and the port's events are, whole:\n%s", strings.Join(actual, "\n"))
}

// readEventAnswers reads the test's recorded answers, asked in mode, and returns beside each input its answer,
// paired by recorded.Match on the input's key, so the order of the fixtures is not the answers'. A file whose
// JSON does not read whole, that declares a field eventAnswers does not, or that holds an answer recording both
// or neither of a text and a sha256, or not what its mode asks for, is refused, and so is a compressed copy
// beside it, since compressed fixtures never land on a public repository. Where Match finds an input with no
// answer, an answer with no input, or one twice, the test fails without stopping, naming that one input, and
// each input still answered is compared, so the red is the one fixture that moved: its place beside an input
// is nil, for the caller to show the port's answer whole.
func readEventAnswers(test *testing.T, mode string, inputs []string) []*eventAnswer {
	test.Helper()
	path := filepath.Join(micromarkJsDirectory, test.Name()+".json")
	switch _, statError := os.Stat(path + ".gz"); {
	case statError == nil:
		test.Fatalf("%s.gz is compressed, and compressed fixtures never land on a public repository", path)
	case !errors.Is(statError, fs.ErrNotExist):
		test.Fatal(statError)
	}
	answers, readJsonError := recorded.ReadJson[eventAnswers](path)
	if readJsonError != nil {
		test.Fatal(readJsonError)
	}
	if answers.Mode != mode {
		test.Fatalf("%s was recorded in mode %q, and this test asks %q", path, answers.Mode, mode)
	}
	answerEntries := make([]recorded.Entry, len(answers.Answers))
	answerByKey := make(map[string]*eventAnswer, len(answers.Answers))
	for index := range answers.Answers {
		answer := &answers.Answers[index]
		if (answer.Text != nil) == (answer.Sha256 != "") {
			test.Fatalf("%s's answer %d records both or neither of a text and a sha256", path, index+1)
		}
		wantsAligns := mode == "TableAlign"
		if (answer.Aligns != nil) != wantsAligns || (answer.Events != nil) == wantsAligns {
			test.Fatalf("%s's answer %d does not hold exactly what mode %q asks for", path, index+1, mode)
		}
		answerEntries[index] = answer.entry()
		answerByKey[answerEntries[index].Name] = answer
	}
	inputEntries := make([]recorded.Entry, len(inputs))
	for index, input := range inputs {
		key := inputKey(input)
		inputEntries[index] = recorded.Entry{Name: key, Input: key}
	}
	if _, matchError := recorded.Match(inputEntries, answerEntries); matchError != nil {
		test.Errorf("%s: %v", path, matchError)
	}
	paired := make([]*eventAnswer, len(inputs))
	for index, inputEntry := range inputEntries {
		paired[index] = answerByKey[inputEntry.Name]
	}
	return paired
}

// compareEventAnswers reports each input whose events, as port gives them, differ from upstream's recorded
// ones, each named by name, and each input with no answer with the port's events whole.
func compareEventAnswers(
	test *testing.T,
	answers []*eventAnswer,
	inputs []string,
	port func(string) []string,
	name func(int) string,
) (failures int) {
	test.Helper()
	for index, input := range inputs {
		actual := port(input)
		if answers[index] == nil {
			failures++
			test.Errorf("%s: %s", name(index), unansweredEvents(actual))
			continue
		}
		if difference := eventsDifference(answers[index].Events, actual); difference != "" {
			failures++
			test.Errorf("%s: %s", name(index), difference)
		}
	}
	return failures
}

// compareEvents reports each input whose events, through the full extension set, differ from upstream's
// recorded ones.
func compareEvents(test *testing.T, inputs []string) (failures int) {
	test.Helper()
	answers := readEventAnswers(test, "Events", inputs)
	return compareEventAnswers(test, answers, inputs, portEvents, func(index int) string {
		return fmt.Sprintf("input %q", truncateInput(inputs[index]))
	})
}

// TestEventsMatchUpstream runs every fixture through both sides.
func TestEventsMatchUpstream(test *testing.T) {
	test.Parallel()
	compareEvents(test, eventFixtures)
}

// TestEventOracleCanFail proves the comparison sees a difference: a fixture compared against the events of a
// different input must fail. A wrong recorded answer would fail that too, so the control first holds the answer
// to the events of its own input.
func TestEventOracleCanFail(test *testing.T) {
	test.Parallel()
	answers := readEventAnswers(test, "Events", []string{"*a*"})
	if answers[0] == nil {
		test.Fatalf("input %q: %s", "*a*", unansweredEvents(portEvents("*a*")))
	}
	if difference := eventsDifference(answers[0].Events, portEvents("*a*")); difference != "" {
		test.Fatalf("input %q: %s", "*a*", difference)
	}
	if eventsDifference(answers[0].Events, portEvents("**a**")) == "" {
		test.Fatal("the comparison found no difference between the events of *a* and **a**")
	}
}

// documentsDirectory is the markdown package's documents (see its documents_test.go): whole files built around
// tables, nested lists and embedded code, the constructs the corpus harnesses reported most.
var documentsDirectory = filepath.Join("..", "testdata", "documents")

// eventDocuments are the documents whose events are compared, five of the six (#mvc27qm). Of 41 mutants planted
// in the port for them, each of these five is the only document that catches at least one: embeds.md a fence's
// info typed as its meta, mixed.md a block quote line holding only `>` and a delimiter row opening on `:`,
// nested_lists.md `+` and `)` markers, an ordered list interrupting, a checked task and indented code in an item,
// prose.md closed headings, basic html, footnotes, references, entities and autolinks, tables.md an escaped pipe in
// a body cell and an astral character's columns and offsets. cjk.md left: every mutant it caught, two of the others
// catch. The five are still past 50 KB, and the size is the point: they are the only rows that set many constructs
// side by side, every event carries both its positions, and upstream can never be asked again.
var eventDocuments = []string{"embeds.md", "mixed.md", "nested_lists.md", "prose.md", "tables.md"}

// TestDocumentEventsMatchUpstream compares the events of each of eventDocuments with upstream's. It replaces
// TestCorpusEventsMatchUpstream, which walked whatever directory a variable named with a live Node; these
// documents are in the repository, and put many constructs side by side in one file, as the fixtures do not.
func TestDocumentEventsMatchUpstream(test *testing.T) {
	test.Parallel()
	inputs := make([]string, len(eventDocuments))
	for index, name := range eventDocuments {
		contents, readError := os.ReadFile(filepath.Join(documentsDirectory, name))
		if readError != nil {
			test.Fatal(readError)
		}
		inputs[index] = string(contents)
	}
	answers := readEventAnswers(test, "Events", inputs)
	compareEventAnswers(test, answers, inputs, portEvents, func(index int) string {
		return eventDocuments[index]
	})
}
