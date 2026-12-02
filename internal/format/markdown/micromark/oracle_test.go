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
// run by Node 24.14.1 on 2026-11-26.
// The one thing Node cannot reproduce is the bundle's rewritten Unicode punctuation class, which is why the Go
// side generates that table from the bundle instead; inputs here should not depend on a code point whose
// classification changed between the bundle's Unicode and the recording Node's.
//
// Each test's answers are testdata/micromark_js/<TestName>.json, plain JSON: the day they were recorded, which
// of the recorder's modes asked for them, the inputsFingerprint of the inputs they answer, and one answer per
// input in the test's order. The inputs are the fixture lists beside each construct, read from there rather than
// repeated beside each answer (#1mcvp3r): the fingerprint holds the file to exactly those inputs, so an edited,
// added, removed or reordered fixture fails its test rather than comparing against a stale answer. An
// answer keeps upstream's events whole, one JSON array of event descriptions on its own line, and a mismatch
// shows upstream's events beside the port's, one a line, through differential.Beside, so the red lands on the
// event that moved. The answers were kept as fingerprints for a while (#1mcvp3r), and a red could then show only
// the port's side; each was written back (#fje72wc) from the answers as recorded, only where its fingerprint was
// the one kept. Upstream's can never be recorded again, since the packages that answered are gone from this
// repository. The recorders were the two files attached to #vs0zx54: record-micromark-inputs_test.go, copied into
// this package for one run, wrote every recorded test's inputs to a JSON file, and record-micromark-events.mjs,
// run by Node in a sandbox with no network, read that file and wrote each test's answers with their events whole.

// micromarkJsDirectory holds upstream's recorded answers, one file per test.
var micromarkJsDirectory = filepath.Join("testdata", "micromark_js")

// eventAnswers is one test's recorded answers: the day they were recorded, which of the recorder's modes asked
// for them, the inputsFingerprint of the inputs they answer, and one answer per input in the test's order. In the
// Events modes each answer is the event descriptions upstream gave, as portEvents writes them (or one "error: "
// line when upstream threw); in the table align mode it is each table's `_align`, joined by commas.
type eventAnswers struct {
	Recorded string     `json:"recorded"`
	Mode     string     `json:"mode"`
	Inputs   string     `json:"inputs"`
	Events   [][]string `json:"events"`
	Aligns   [][]string `json:"aligns"`
}

// inputsFingerprint is the recorded.Fingerprint a file keeps of the inputs it answers: each input's length in
// bytes and its text, each closed with a NUL, so no two lists of inputs run together into the same bytes.
func inputsFingerprint(inputs []string) string {
	var builder strings.Builder
	for _, input := range inputs {
		fmt.Fprintf(&builder, "%d\x00%s\x00", len(input), input)
	}
	return recorded.Fingerprint(builder.String())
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

// readEventAnswers reads the test's recorded answers and requires them to be for exactly inputs, in order, asked
// in mode, with one answer per input. A file whose JSON does not read whole, or that declares a field
// eventAnswers does not, is refused, and so is a compressed copy beside it, since compressed fixtures never land
// on a public repository. A file holding another count of answers than inputs fails the test without stopping
// it, so each input is still compared with the answer in its place, and one past the last answer is shown with
// the port's events whole: a deleted answer's red shows both sides from the row where it went.
func readEventAnswers(test *testing.T, mode string, inputs []string) eventAnswers {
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
	if fingerprint := inputsFingerprint(inputs); answers.Inputs != fingerprint {
		test.Fatalf(
			"%s answers inputs %s, and this test's are %s: a fixture was edited, added, removed or moved since "+
				"they were recorded, and the packages that recorded them are gone",
			path,
			answers.Inputs,
			fingerprint,
		)
	}
	answered, misplaced := len(answers.Events), answers.Aligns != nil
	if mode == "TableAlign" {
		answered, misplaced = len(answers.Aligns), answers.Events != nil
	}
	if misplaced {
		test.Fatalf("%s holds both events and aligns, and a recording holds the one its mode asks for", path)
	}
	if answered != len(inputs) {
		test.Errorf(
			"%s holds %d answers for its %d inputs: one was added or deleted, so from there on each input is "+
				"compared with the answer in its place",
			path,
			answered,
			len(inputs),
		)
	}
	return answers
}

// compareEventAnswers reports each input whose events, as port gives them, differ from upstream's recorded
// ones, each named by name, and each input past the last answer with the port's events whole.
func compareEventAnswers(
	test *testing.T,
	answers eventAnswers,
	inputs []string,
	port func(string) []string,
	name func(int) string,
) (failures int) {
	test.Helper()
	for index, input := range inputs {
		actual := port(input)
		if index >= len(answers.Events) {
			failures++
			test.Errorf("%s: %s", name(index), unansweredEvents(actual))
			continue
		}
		if difference := eventsDifference(answers.Events[index], actual); difference != "" {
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
	if len(answers.Events) != 1 {
		test.Fatalf("input %q: %s", "*a*", unansweredEvents(portEvents("*a*")))
	}
	if difference := eventsDifference(answers.Events[0], portEvents("*a*")); difference != "" {
		test.Fatalf("input %q: %s", "*a*", difference)
	}
	if eventsDifference(answers.Events[0], portEvents("**a**")) == "" {
		test.Fatal("the comparison found no difference between the events of *a* and **a**")
	}
}

// documentsDirectory is the markdown package's documents (see its documents_test.go): whole files built around
// tables, nested lists and embedded code, the constructs the corpus harnesses reported most.
var documentsDirectory = filepath.Join("..", "testdata", "documents")

// TestDocumentEventsMatchUpstream compares the events of every document with upstream's. It replaces
// TestCorpusEventsMatchUpstream, which walked whatever directory a variable named with a live Node; these
// documents are in the repository, and put many constructs side by side in one file, as the fixtures do not.
func TestDocumentEventsMatchUpstream(test *testing.T) {
	test.Parallel()
	paths, globError := filepath.Glob(filepath.Join(documentsDirectory, "*.md"))
	if globError != nil {
		test.Fatal(globError)
	}
	if len(paths) < 6 {
		test.Fatalf("%s holds %d documents, fewer than the six it was written with", documentsDirectory, len(paths))
	}
	inputs := make([]string, len(paths))
	for index, path := range paths {
		contents, readError := os.ReadFile(path)
		if readError != nil {
			test.Fatal(readError)
		}
		inputs[index] = string(contents)
	}
	answers := readEventAnswers(test, "Events", inputs)
	compareEventAnswers(test, answers, inputs, portEvents, func(index int) string {
		return filepath.Base(paths[index])
	})
}
