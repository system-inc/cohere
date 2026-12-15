package oracle_testing

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// printed is the answer a golden keeps for an oracle that printed text.
func printed(text string) Answer {
	output := text
	return Answer{Output: &output}
}

// refused is the answer a golden keeps for an oracle that gave the error message.
func refused(message string) Answer {
	refusal := message
	return Answer{Error: &refusal}
}

// tree is the answer a golden keeps for a tree the fork answered, written as text.
func tree(text string) Answer {
	return Answer{Tree: json.RawMessage(text)}
}

// writeGolden writes contents as plain JSON to path, making its directory, and returns path.
func writeGolden[Contents any](test *testing.T, path string, contents Contents) string {
	test.Helper()
	if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	encoded, marshalError := json.Marshal(contents)
	if marshalError != nil {
		test.Fatal(marshalError)
	}
	if writeError := os.WriteFile(path, encoded, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	return path
}

// TestAGoldenFromOtherBundlesIsRefused is the property the golden exists to keep: answers recorded from
// bundles other than the ones named are never compared against.
func TestAGoldenFromOtherBundlesIsRefused(test *testing.T) {
	test.Parallel()
	base := filepath.Join(test.TempDir(), "golden")
	writeGolden(test, base+".json", record{Digest: "recorded", Answers: map[string]Answer{"k": printed("x")}})
	if _, _, readError := read(
		base,
		"embedded",
	); readError == nil || !strings.Contains(readError.Error(), "recorded from Prettier bundles recorded") {
		test.Fatalf("a golden from other bundles was read: %v", readError)
	}
	// The control: the same file, with the digest it was recorded under, reads.
	answers, _, readError := read(base, "recorded")
	if readError != nil || !answers["k"].Is("x") {
		test.Fatalf("a golden from these bundles was refused: %v, %v", answers, readError)
	}
}

// TestAMissingGoldenIsRefused: no golden is a failure, never an empty pass.
func TestAMissingGoldenIsRefused(test *testing.T) {
	test.Parallel()
	if _, _, readError := read(filepath.Join(test.TempDir(), "absent"), "embedded"); readError == nil {
		test.Fatal("a missing golden read as empty")
	}
}

// TestAGoldenNamedInAnotherCaseIsRefused: a golden whose stored name differs from its test's only in case
// fails on every disk, not only on a case-sensitive one where the open itself would miss it.
func TestAGoldenNamedInAnotherCaseIsRefused(test *testing.T) {
	test.Parallel()
	base := filepath.Join(test.TempDir(), "golden")
	writeGolden(test, base+".json", record{Digest: "embedded", Answers: map[string]Answer{"k": printed("k")}})
	if _, _, readError := read(
		filepath.Join(filepath.Dir(base), "Golden"),
		"embedded",
	); readError == nil || !strings.Contains(readError.Error(), "rename it to Golden.json") {
		test.Errorf("a golden stored as %s was read as Golden: %v", base, readError)
	}
	// The control: the name as stored reads.
	if answers, _, readError := read(base, "embedded"); readError != nil || !answers["k"].Is("k") {
		test.Errorf("a golden read by its stored name, %s, was refused: %v, %v", base, answers, readError)
	}
}

// TestACompressedGoldenIsRefused: a gzipped golden is refused before anything reads it, since compressed
// fixtures never land on a public repository.
func TestACompressedGoldenIsRefused(test *testing.T) {
	test.Parallel()
	base := filepath.Join(test.TempDir(), "golden")
	writeGolden(test, base+".json.gz", record{Digest: "embedded", Answers: map[string]Answer{}})
	if _, _, readError := read(base, "embedded"); readError == nil ||
		!strings.Contains(readError.Error(), "never land on a public repository") {
		test.Errorf("a compressed golden at %s was read: %v", base, readError)
	}
}

// TestASplitGoldenIsRefused: a golden is one file, so a directory of parts in its place is refused, beside a
// whole golden or alone, rather than read as some of its answers or none.
func TestASplitGoldenIsRefused(test *testing.T) {
	test.Parallel()
	for name, withWhole := range map[string]bool{"alone": false, "beside a whole golden": true} {
		base := filepath.Join(test.TempDir(), "golden")
		part := record{Digest: "embedded", Answers: map[string]Answer{"a": printed("a")}}
		writeGolden(test, filepath.Join(base, "part_1.json"), part)
		if withWhole {
			writeGolden(test, base+".json", part)
		}
		if _, _, readError := read(base, "embedded"); readError == nil ||
			!strings.Contains(readError.Error(), "a golden is one file") {
			test.Errorf("%s: a split golden was read: %v", name, readError)
		}
	}
}

// TestKeysDoNotRunTogether: inputs that concatenate to the same text are different keys.
func TestKeysDoNotRunTogether(test *testing.T) {
	test.Parallel()
	if Key("ab", "c") == Key("a", "bc") {
		test.Fatal("two different inputs share a key")
	}
	// Two calls, so the comparison is of two keys computed apart rather than one expression with itself.
	first := Key("a", "b")
	second := Key("a", "b")
	if first != second {
		test.Fatal("one input has two keys")
	}
	if len(first) != 16 {
		test.Fatalf("a key is %d hex digits, not 16: %s", len(first), first)
	}
}

// TestAGoldenAnsweringAKeyTwiceIsRefused: two inputs whose keys are one are a collision, which encoding/json would
// read as the last answer alone, so a golden file naming a key twice is refused, while one naming each once reads.
func TestAGoldenAnsweringAKeyTwiceIsRefused(test *testing.T) {
	test.Parallel()
	answer := `{"output": "x"}`
	for name, testCase := range map[string]struct {
		answers string
		want    string
	}{
		"a key twice":   {`"a": ` + answer + `, "b": ` + answer + `, "a": ` + answer, "answers a twice"},
		"each key once": {`"a": ` + answer + `, "b": ` + answer, ""},
	} {
		base := filepath.Join(test.TempDir(), "golden")
		text := `{"digest": "embedded", "answers": {` + testCase.answers + `}}`
		if writeError := os.WriteFile(base+".json", []byte(text), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		_, _, readError := read(base, "embedded")
		switch {
		case testCase.want == "" && readError != nil:
			test.Errorf("%s: refused: %v", name, readError)
		case testCase.want != "" && (readError == nil || !strings.Contains(readError.Error(), testCase.want)):
			test.Errorf("%s: want an error naming %q, got %v", name, testCase.want, readError)
		}
	}
}

// recordingTest is a testing.TB whose errors are kept rather than failing the test that holds it, so a
// golden's own complaint can be asserted.
type recordingTest struct {
	testing.TB
	errors []string
}

func (recording *recordingTest) Errorf(format string, arguments ...any) {
	recording.errors = append(recording.errors, fmt.Sprintf(format, arguments...))
}

// Failed says an error was kept, as a test that reported one has failed.
func (recording *recordingTest) Failed() bool {
	return len(recording.errors) > 0 || recording.TB.Failed()
}

// TestAnAnswerIsWhatWasRecorded: a recorded output agrees with that text and no other, an empty output is an
// output, a recorded refusal is a refusal that agrees with no text, and an answer never recorded fails the test,
// naming its key, and agrees with nothing, never an empty pass.
func TestAnAnswerIsWhatWasRecorded(test *testing.T) {
	test.Parallel()
	recording := &recordingTest{TB: test}
	golden := &Golden{
		test: recording,
		path: "golden.json",
		answers: map[string]Answer{
			Key("printed"): printed("x\n"),
			Key("empty"):   printed(""),
			Key("refused"): refused("SyntaxError: Unexpected token (1:2)"),
		},
		asked: map[string]bool{},
	}
	if answer := golden.Answer(Key("printed")); !answer.Is("x\n") || answer.Is("x") || answer.Refused() {
		test.Errorf("a recorded output answered %v", answer)
	}
	if answer := golden.Answer(Key("empty")); !answer.Is("") || answer.Is("\n") || answer.Refused() {
		test.Errorf("a recorded empty output answered %v", answer)
	}
	if answer := golden.Answer(Key("refused")); !answer.Refused() || answer.Is("") ||
		answer.Is("SyntaxError: Unexpected token (1:2)") {
		test.Errorf("a recorded refusal answered %v", answer)
	}
	if len(recording.errors) != 0 {
		test.Fatalf("recorded answers failed the test: %v", recording.errors)
	}
	if answer := golden.Answer(Key("never")); answer.Refused() || answer.Is("") || len(recording.errors) != 1 ||
		!strings.Contains(recording.errors[0], Key("never")) {
		test.Errorf("an answer never recorded gave %v and failed the test with %v", answer, recording.errors)
	}
}

// TestAFailureShowsBothSides: a failure's account names the answer's key, shows the first line where the fork's
// text and ours part and the lines around it on each side, numbered, and then both texts whole; a refusal's
// account shows the fork's error, and an unrecorded answer's says so, each beside ours.
func TestAFailureShowsBothSides(test *testing.T) {
	test.Parallel()
	recording := &recordingTest{TB: test}
	golden := &Golden{
		test: recording,
		path: "golden.json",
		answers: map[string]Answer{
			Key("printed"): printed("a {\n  color: red;\n}\n"),
			Key("refused"): refused("CssSyntaxError: Unclosed block"),
		},
		asked: map[string]bool{},
	}
	ours := "a {\n  color:red;\n}\n"
	account := golden.Answer(Key("printed")).Against(ours)
	for _, want := range []string{
		Key("printed"),
		`line 2: want "  color: red;", got "  color:red;"`,
		"the fork's, around line 2:\n       1 | a {\n  >    2 |   color: red;\n       3 | }",
		"ours, around line 2:\n       1 | a {\n  >    2 |   color:red;\n       3 | }",
		"the fork's, whole, 20 bytes:\na {\n  color: red;\n}\nours, whole, 19 bytes:\na {\n  color:red;\n}",
	} {
		if !strings.Contains(account, want) {
			test.Errorf("a failure's account lacks %q:\n%s", want, account)
		}
	}
	for key, want := range map[string]string{
		"refused": "is a refusal, CssSyntaxError: Unclosed block, and ours printed:\n" + ours,
		"never":   "was never recorded, and ours printed:\n" + ours,
	} {
		if account := golden.Answer(Key(key)).Against(ours); !strings.Contains(account, want) ||
			!strings.Contains(account, Key(key)) {
			test.Errorf("%s: a failure's account lacks %q or the key:\n%s", key, want, account)
		}
	}
}

// TestATreeIsComparedOnOneLineAndShownIndented: a recorded tree agrees with the tree Tree writes for the same
// values, whatever spacing the golden holds it in, and with no other; a failure indents both, so its first
// differing line is the value that moved, numbered on each side.
func TestATreeIsComparedOnOneLineAndShownIndented(test *testing.T) {
	test.Parallel()
	if written, treeError := Tree(map[string]any{"b": []int{2, 3}, "a": "<x> & y", "c": 1.0}); treeError != nil ||
		written != `{"a":"<x> & y","b":[2,3],"c":1}` {
		test.Errorf("Tree wrote %q, %v, and a golden keeps keys sorted on one line, <, > and & as they are", written,
			treeError)
	}
	recording := &recordingTest{TB: test}
	golden := &Golden{
		test:    recording,
		path:    "golden.json",
		answers: map[string]Answer{Key("tree"): tree(`{"b": [2, 3], "a": 1}`), Key("printed"): printed(`{"a":1}`)},
		asked:   map[string]bool{},
	}
	answer := golden.Answer(Key("tree"))
	if !answer.IsTree(`{"a":1,"b":[2,3]}`) || answer.IsTree(`{"a":1,"b":[2,4]}`) || answer.Is(`{"a":1,"b":[2,3]}`) {
		test.Errorf("a recorded tree answered %v", answer)
	}
	if printedAnswer := golden.Answer(Key("printed")); printedAnswer.IsTree(`{"a":1}`) {
		test.Errorf("a recorded output agreed with a tree: %v", printedAnswer)
	}
	account := answer.AgainstTree(`{"a":1,"b":[2,4]}`)
	for _, want := range []string{
		Key("tree"),
		`line 5: want "  3", got "  4"`,
		"the fork's, around line 5:\n       3 |  \"b\": [\n       4 |   2,\n  >    5 |   3\n       6 |  ]\n       7 | }",
		"ours, around line 5:\n       3 |  \"b\": [\n       4 |   2,\n  >    5 |   4\n       6 |  ]\n       7 | }",
	} {
		if !strings.Contains(account, want) {
			test.Errorf("a tree failure's account lacks %q:\n%s", want, account)
		}
	}
	if account := golden.Answer(Key("printed")).AgainstTree(`{"a":1}`); !strings.Contains(account,
		"is an output, not a tree, and ours is the tree:\n{\n \"a\": 1\n}") {
		test.Errorf("an output held to a tree gave the account:\n%s", account)
	}
	if text := TreeText(make(chan int)); !strings.HasPrefix(text, "a tree that does not encode as JSON") {
		test.Errorf("a value that does not encode gave the tree text %q", text)
	}
	if len(recording.errors) != 0 {
		test.Fatalf("recorded answers failed the test: %v", recording.errors)
	}
}

// TestAGoldenHoldingAFingerprintIsRefused: an answer is the fork's text, exactly one of an output, a tree and an
// error, so a golden still holding a fingerprint where an output or an error belongs, an error with no text, or an
// answer with more than one or none, is refused rather than compared against something no output could ever be.
func TestAGoldenHoldingAFingerprintIsRefused(test *testing.T) {
	test.Parallel()
	for name, testCase := range map[string]struct {
		answer Answer
		want   string
	}{
		"an output's fingerprint": {printed("3f2a9c0b1d4e5f67:1204"), "a fingerprint, 3f2a9c0b1d4e5f67:1204, where"},
		"an error's fingerprint":  {refused("3f2a9c0b1d4e5f67:12"), "where the fork's error belongs"},
		"an error with no text":   {refused(""), "an error with no text"},
		"an output and an error": {
			Answer{Output: printed("x").Output, Error: refused("y").Error},
			"more than one",
		},
		"a tree and an output": {Answer{Tree: tree(`{}`).Tree, Output: printed("x").Output}, "more than one"},
		"neither":              {Answer{}, "neither"},
	} {
		base := filepath.Join(test.TempDir(), "golden")
		writeGolden(test, base+".json", record{Digest: "embedded", Answers: map[string]Answer{"k": testCase.answer}})
		if _, _, readError := read(base, "embedded"); readError == nil ||
			!strings.Contains(readError.Error(), testCase.want) {
			test.Errorf("%s: want an error naming %q, got %v", name, testCase.want, readError)
		}
	}
	// The controls: text that only looks near a fingerprint, and an empty output, are answers.
	for _, answer := range []Answer{
		printed("3f2a9c0b:12"),
		printed("3f2a9c0b1d4e5f67:1204\n"),
		printed(""),
		tree(`{"a":1}`),
	} {
		base := filepath.Join(test.TempDir(), "golden")
		writeGolden(test, base+".json", record{Digest: "embedded", Answers: map[string]Answer{"k": answer}})
		if _, _, readError := read(base, "embedded"); readError != nil {
			test.Errorf("the answer %v was refused: %v", answer, readError)
		}
	}
}

// TestAnAnswerNothingAskedForFailsTheTest: once a test opening a golden ends clean, each answer it never asked
// for fails it, naming the golden and the answer, as package recorded fails an answer no input has.
func TestAnAnswerNothingAskedForFailsTheTest(test *testing.T) {
	test.Parallel()
	if filteredToSubtests() {
		test.Skip("this run is filtered to subtests, and a filtered run asks no golden for every answer")
	}
	base := filepath.Join(test.TempDir(), "golden")
	writeGolden(test, base+".json", record{
		Digest:  pinnedBundlesDigest,
		Answers: map[string]Answer{Key("asked"): printed("asked"), Key("unasked"): printed("unasked")},
	})
	for _, testCase := range []struct {
		name string
		ask  []string
		want int
	}{
		{"one of two asked", []string{"asked"}, 1},
		{"both asked", []string{"asked", "unasked"}, 0},
		// A changed fixture: its new key is unrecorded and its old answer unasked, and both are named.
		{"one asked under a changed key", []string{"asked", "changed"}, 2},
	} {
		recording := &recordingTest{}
		// Not parallel: the subtest must have ended, its cleanup and all, when Run returns, so the errors its
		// golden reported can be read here.
		test.Run(testCase.name, func(subtest *testing.T) {
			recording.TB = subtest
			golden := open(recording, base)
			for _, ask := range testCase.ask {
				if answer := golden.Answer(Key(ask)); !answer.Is(ask) && ask != "changed" {
					subtest.Fatalf("%s answered %v", ask, answer)
				}
			}
		})
		if len(recording.errors) != testCase.want {
			test.Errorf("%s: the golden failed the test %d times: %v", testCase.name, len(recording.errors),
				recording.errors)
			continue
		}
		// The unasked answer is the last failure, after any ask the golden held no answer for.
		if last := len(recording.errors) - 1; last >= 0 && (!strings.Contains(recording.errors[last], Key("unasked")) ||
			!strings.Contains(recording.errors[last], base+".json")) {
			test.Errorf(
				"%s: the failure names neither the answer nor the golden: %s",
				testCase.name,
				recording.errors[last],
			)
		}
	}
}

// TestAGoldenStampedOtherwiseIsRefused: Open holds every golden to the pinned digest, so one stamped with any
// other is refused, not compared.
func TestAGoldenStampedOtherwiseIsRefused(test *testing.T) {
	test.Parallel()
	base := filepath.Join(test.TempDir(), "golden")
	writeGolden(test, base+".json", record{Digest: "recorded", Answers: map[string]Answer{"k": printed("x")}})
	if _, openError := openAt(test, base); openError == nil ||
		!strings.Contains(openError.Error(), "pinned to "+pinnedBundlesDigest) {
		test.Fatalf("a golden stamped with another digest was opened: %v", openError)
	}
	// The control: the same answers stamped with the pinned digest open.
	pinned := filepath.Join(test.TempDir(), "golden")
	writeGolden(
		test,
		pinned+".json",
		record{Digest: pinnedBundlesDigest, Answers: map[string]Answer{"k": printed("x")}},
	)
	golden, openError := openAt(test, pinned)
	if openError != nil || !golden.answers["k"].Is("x") {
		test.Fatalf("a golden stamped with the pinned digest was refused: %v", openError)
	}
}

func TestWithKeptNodesFormattedReplacesEachNodeAfterItsOwnPrettierIgnore(test *testing.T) {
	test.Parallel()
	answer := printed("# prettier-ignore\na:   1\nb:   1\n# prettier-ignore\nc:   1\n")
	formatted, formattedError := answer.WithKeptNodesFormatted([]KeptNode{
		{Kept: "a:   1", Formatted: "a: 1"},
		{Kept: "c:   1", Formatted: "c: 1"},
	})
	if want := "# prettier-ignore\na: 1\nb:   1\n# prettier-ignore\nc: 1\n"; formattedError != nil ||
		!formatted.Is(want) {
		test.Errorf("WithKeptNodesFormatted gave %s (%v), want %q", formatted, formattedError, want)
	}
	// Each refusal: a node with no prettier-ignore of its own before it, one the fork's output does not hold, a
	// node before the comment, and an answer that is no output.
	refusals := []struct {
		answer Answer
		nodes  []KeptNode
	}{
		{answer: answer, nodes: []KeptNode{{Kept: "a:   1"}, {Kept: "b:   1"}, {Kept: "c:   1"}}},
		{answer: answer, nodes: []KeptNode{{Kept: "d:   1"}}},
		{answer: printed("a:   1\n# prettier-ignore\n"), nodes: []KeptNode{{Kept: "a:   1"}}},
		{answer: printed("a: 1\n"), nodes: []KeptNode{{Kept: "a: 1"}}},
		{answer: refused("SyntaxError"), nodes: []KeptNode{{Kept: "a"}}},
		{answer: tree(`{"type":"root"}`), nodes: []KeptNode{{Kept: "root"}}},
		{answer: Answer{}, nodes: []KeptNode{{Kept: "a"}}},
	}
	for _, refusal := range refusals {
		if _, keptError := refusal.answer.WithKeptNodesFormatted(refusal.nodes); keptError == nil {
			test.Errorf("%s took %+v, which it does not keep after a prettier-ignore", refusal.answer, refusal.nodes)
		}
	}
}
