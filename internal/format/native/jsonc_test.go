package native

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/printing"
	"github.com/system-inc/cohere/internal/testing/recorded"
)

// jsoncDirectory holds the jsonc printer's recorded set (#z7d22mf): inputs.json, JSON with comments written for the
// test, with comments in every position, trailing commas present and absent, nesting, lines that break and files
// that hold no value; file_answers.json, what the fork printed for each as fixture.jsonc; and fence_answers.json,
// what it printed for some in a jsonc fence of fixture.md. The answers came from the fork's bundles, recovered from
// cohere's history and checked against the pin before an answer was taken, run by node in a sandbox that denied the
// network and every write outside a scratch directory; the recorder is record-jsonc.mjs, attached to #z7d22mf. Each
// answer is the fork's text, so a red shows both sides (#fje72wc): they were recorded again with the recorder
// keeping the text it had kept only as a fingerprint, and every text came back to the fingerprint it replaced.
//
// To keep the package's fixtures under 50 KB (#ch4b1dj), an answer names its input and option set and no longer
// repeats the input's text, which inputs.json holds. For 128 of the 136 recorded fence answers the fork printed
// exactly the fenced file answer, jsoncFenced of it, so those are derived from file_answers.json: checked byte for
// byte against every recorded fence answer before they were deleted, the derivation compares exactly what they did.
// fence_answers.json keeps the 8 it does not give, the empty file and the whitespace-only one under each option set,
// where the file answer is nothing and the fence holds a blank line. The trailingComma es5 set, whose 34 answers were
// the house set's byte for byte, keeps the 15 rows needed by the 16 of 19 mutants planted in the jsonc path that it
// caught, by the keep rule of #ch4b1dj's cuts: its first row, and two catching rows for each mutant, one if only one.
var jsoncDirectory = filepath.Join("testdata", "jsonc")

// jsoncOptionSets are the options the recorder passed the fork under each name, spelled out so a change to the
// defaults cannot leave these answers compared under options they were not recorded for: the house's, Prettier's
// own defaults, and the house's under each other trailingComma a project may set. everyInput says every input is
// answered under the set, so an input with no answer there fails; the es5 set answers only the inputs it was cut to.
var jsoncOptionSets = []struct {
	name       string
	options    format_options.Options
	everyInput bool
}{
	{"house", jsoncHouseOptions("all"), true},
	{"Prettier's defaults", format_options.Options{
		TabWidth:        2,
		UseTabs:         false,
		Semi:            true,
		SingleQuote:     false,
		PrintWidth:      80,
		TrailingComma:   "all",
		BracketSpacing:  true,
		BracketSameLine: false,
		ArrowParens:     "always",
		EndOfLine:       "lf",
	}, true},
	{"house, trailingComma es5", jsoncHouseOptions("es5"), false},
	{"house, trailingComma none", jsoncHouseOptions("none"), true},
}

// jsoncHouseOptions are format_options.Default() as the recorder passed them, with trailingComma given.
func jsoncHouseOptions(trailingComma string) format_options.Options {
	return format_options.Options{
		TabWidth:        4,
		UseTabs:         false,
		Semi:            true,
		SingleQuote:     true,
		PrintWidth:      120,
		TrailingComma:   trailingComma,
		BracketSpacing:  true,
		BracketSameLine: false,
		ArrowParens:     "always",
		EndOfLine:       "lf",
	}
}

// jsoncAnswer is one recorded answer: the name of the input it was recorded for, the option set's name, and what
// the fork printed, or the message of the error it gave instead. Output is a pointer because a file with no value
// prints as nothing, which is an answer of its own and not a missing one.
type jsoncAnswer struct {
	Name    string  `json:"name"`
	Options string  `json:"options"`
	Output  *string `json:"output,omitempty"`
	Error   string  `json:"error,omitempty"`
}

// jsoncKey is an answer's name as readJsoncAnswers pairs it: the input's name and the option set's.
func jsoncKey(name string, options string) string {
	return name + ", options " + options
}

// jsoncFenced is an input in a jsonc fence, as the recorder built it. Every input is empty or ends in a newline,
// which the recorder refused to record otherwise.
func jsoncFenced(text string) string {
	return "```jsonc\n" + text + "```\n"
}

// TestJsoncMatchesTheFork formats each input as a .jsonc file and in a markdown jsonc fence under every option set
// and holds it to the fork's answer, both ways: the same text as the fork's, or a refusal on both sides, ours a
// syntax error; and our output formatted again is itself, since the format phase writes a file only once a pass
// leaves it unchanged. A mismatch names the input and prints the fork's text beside ours (differential.Beside). The
// fence answer is the one recorded for the input and option set, or else the fenced file answer (jsoncDirectory).
func TestJsoncMatchesTheFork(test *testing.T) {
	test.Parallel()
	inputs, _, readInputsError := recorded.ReadInputs(filepath.Join(jsoncDirectory, "inputs.json"))
	if readInputsError != nil {
		test.Fatal(readInputsError)
	}
	fileAnswers, fileAnswersByKey := readJsoncAnswers(test, "file_answers.json", inputs)
	fenceAnswers, fenceAnswersByKey := readJsoncAnswers(test, "fence_answers.json", inputs)
	for key := range fenceAnswersByKey {
		if _, fileAnswered := fileAnswersByKey[key]; !fileAnswered {
			test.Errorf("fence_answers.json answers %s, which file_answers.json does not", key)
		}
	}
	compared := 0
	for _, input := range inputs {
		for _, optionSet := range jsoncOptionSets {
			key := jsoncKey(input.Name, optionSet.name)
			fileAnswer, fileAnswered := fileAnswersByKey[key]
			if !fileAnswered {
				if optionSet.everyInput {
					test.Errorf("%s has no recorded answer: record it again with record-jsonc.mjs, attached to "+
						"#z7d22mf", key)
				}
				continue
			}
			fenceAnswer, fenceRecorded := fenceAnswersByKey[key]
			switch {
			case fenceRecorded:
				if fileAnswer.Output != nil && fenceAnswer.Output != nil &&
					*fenceAnswer.Output == jsoncFenced(*fileAnswer.Output) {
					test.Errorf("fence_answers.json records %s as the fenced file answer, which is derived", key)
				}
			case fileAnswer.Output == nil:
				test.Errorf("%s: the fork refused the file, so its fence answer cannot be derived", key)
				continue
			default:
				fenced := jsoncFenced(*fileAnswer.Output)
				fenceAnswer = jsoncAnswer{Name: input.Name, Options: optionSet.name, Output: &fenced}
			}
			formatter := Formatter{Options: optionSet.options}
			checkJsoncAnswer(test, formatter, "fixture.jsonc", input.Text, key, fileAnswer)
			checkJsoncAnswer(test, formatter, "fixture.md", jsoncFenced(input.Text), key, fenceAnswer)
			compared++
		}
	}
	test.Logf("%d inputs under %d option sets, %d answered, as fixture.jsonc answered by %s and in a fixture.md "+
		"fence by %s, recorded %s", len(inputs), len(jsoncOptionSets), compared, fileAnswers.Source,
		fenceAnswers.Source, fileAnswers.Recorded)
}

// readJsoncAnswers reads an answers file of jsoncDirectory and its answers by jsoncKey. An answer twice, or for a
// name no input has or an option set jsoncOptionSets does not name, fails, so a renamed or removed input leaves no
// answer standing for nothing.
func readJsoncAnswers(
	test *testing.T,
	fileName string,
	inputs []recorded.Input,
) (recorded.Answers[jsoncAnswer], map[string]jsoncAnswer) {
	test.Helper()
	answersFile, readJsonError := recorded.ReadJson[recorded.Answers[jsoncAnswer]](
		filepath.Join(jsoncDirectory, fileName),
	)
	if readJsonError != nil {
		test.Fatal(readJsonError)
	}
	cases := map[string]bool{}
	for _, input := range inputs {
		for _, optionSet := range jsoncOptionSets {
			cases[jsoncKey(input.Name, optionSet.name)] = true
		}
	}
	answersByKey := make(map[string]jsoncAnswer, len(answersFile.Answers))
	for _, answer := range answersFile.Answers {
		key := jsoncKey(answer.Name, answer.Options)
		if !cases[key] {
			test.Fatalf("%s answers %s, and no input and option set have that name", fileName, key)
		}
		if _, repeated := answersByKey[key]; repeated {
			test.Fatalf("%s answers %s twice", fileName, key)
		}
		answersByKey[key] = answer
	}
	return answersFile, answersByKey
}

// checkJsoncAnswer formats text as fileName and holds it to answer, and our output to a second pass over itself.
func checkJsoncAnswer(
	test *testing.T,
	formatter Formatter,
	fileName string,
	text string,
	key string,
	answer jsoncAnswer,
) {
	test.Helper()
	ours, formatError := formatter.Format(fileName, text)
	label := fileName + ", " + key
	switch {
	case answer.Error != "":
		if formatError == nil || !printing.IsSyntax(formatError) {
			test.Errorf("%s: the fork refused it (%s) and Format gave %q, %v", label, answer.Error, ours, formatError)
		}
		return
	case answer.Output == nil:
		test.Errorf("%s: the answer holds neither an output nor an error", label)
		return
	case formatError != nil:
		test.Errorf("%s: Format: %v", label, formatError)
		return
	case ours != *answer.Output:
		test.Errorf("%s: ours is not the fork's, %s", label,
			differential.Beside("the fork's", *answer.Output, "ours", ours))
		return
	}
	again, formatAgainError := formatter.Format(fileName, ours)
	if formatAgainError != nil || again != ours {
		test.Errorf("%s: a second pass over ours gave %v and\n%s", label, formatAgainError, again)
	}
}

// TestJsoncKeepsEveryComment holds the recorded set to what it is for, so an answer recorded from a fork that
// dropped a comment could not pass it: every comment of every input is in our output under every option set. Our
// output is the fork's, which TestJsoncMatchesTheFork holds.
func TestJsoncKeepsEveryComment(test *testing.T) {
	test.Parallel()
	inputs, _, readInputsError := recorded.ReadInputs(filepath.Join(jsoncDirectory, "inputs.json"))
	if readInputsError != nil {
		test.Fatal(readInputsError)
	}
	comments := 0
	for _, input := range inputs {
		for _, optionSet := range jsoncOptionSets {
			ours, formatError := Formatter{Options: optionSet.options}.Format("fixture.jsonc", input.Text)
			if formatError != nil {
				test.Errorf("%s: Format: %v", jsoncKey(input.Name, optionSet.name), formatError)
				continue
			}
			for _, comment := range jsoncComments(input.Text) {
				comments++
				if !strings.Contains(ours, comment) {
					test.Errorf("%s: %q is not in\n%s", jsoncKey(input.Name, optionSet.name), comment, ours)
				}
			}
		}
	}
	if comments == 0 {
		test.Fatal("the inputs hold no comment, so this proves nothing")
	}
}

// jsoncComments are the line and block comments of a text of the corpus, as written. A multi-line block comment is
// given line by line, trimmed, since the printer reindents it; the corpus writes no comment marker inside a string.
func jsoncComments(text string) []string {
	var comments []string
	for position := 0; position < len(text); position++ {
		rest := text[position:]
		switch {
		case strings.HasPrefix(rest, "//"):
			end := strings.IndexByte(rest, '\n')
			if end < 0 {
				end = len(rest)
			}
			comments = append(comments, rest[:end])
			position += end
		case strings.HasPrefix(rest, "/*"):
			end := strings.Index(rest, "*/") + len("*/")
			for _, line := range strings.Split(rest[:end], "\n") {
				comments = append(comments, strings.TrimSpace(line))
			}
			position += end - 1
		}
	}
	return comments
}

// TestJsoncIsRegisteredForFilesAndFences: the format walk offers a .jsonc file to the printer rather than declining
// it, whatever its name's case, and a markdown jsonc fence reaches the same printer through embeddedFileNames.
func TestJsoncIsRegisteredForFilesAndFences(test *testing.T) {
	test.Parallel()
	formatter := Formatter{Options: format_options.Default()}
	for _, name := range []string{"Cohere.jsonc", "settings.JSONC"} {
		if !formatter.Handles(name) {
			test.Errorf("the formatter declines %s", name)
		}
	}
	if embeddedFileNames["jsonc"] != "embedded.jsonc" || !formatter.Handles(embeddedFileNames["jsonc"]) {
		test.Errorf("a jsonc fence formats as %q, which no printer handles", embeddedFileNames["jsonc"])
	}
}
