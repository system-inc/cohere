package oracle_testing

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/json_value"
	"github.com/system-inc/cohere/internal/testing/recorded"
)

// fingerprintPattern is the shape of recorded.Fingerprint, which goldens once kept in place of the fork's text
// (#1mcvp3r, undone by #fje72wc). A golden holding one is refused, since a red against it could show only our
// side, never what changed.
var fingerprintPattern = regexp.MustCompile(`^[0-9a-f]{16}:(0|[1-9][0-9]*)$`)

// shownLength is how much of an output String quotes before it says how many bytes it left out.
const shownLength = 200

// Answer is one recorded answer, kept as the fork gave it: Output, the text it printed, or Error, the error it
// gave. Pointers, so an empty output is an answer and not the absence of one. The zero Answer is no answer, the
// one an unrecorded key gets: it is neither a refusal nor any text.
type Answer struct {
	Output *string `json:"output,omitempty"`
	Error  *string `json:"error,omitempty"`
	// key is the answer's key in its golden, which a failure names beside the case the test names. An answer
	// read from anywhere else has none.
	key string
}

// Refused says the oracle gave an error rather than an output.
func (answer Answer) Refused() bool {
	return answer.Error != nil
}

// Is says the oracle printed exactly text: no error, and the output recorded is text, byte for byte.
func (answer Answer) Is(text string) bool {
	return answer.Output != nil && *answer.Output == text
}

// String is the answer as a failure names it: what kind of answer, and its text, an output's cut short past
// shownLength bytes.
func (answer Answer) String() string {
	switch {
	case answer.Refused():
		return "a refusal, " + *answer.Error
	case answer.Output != nil && len(*answer.Output) > shownLength:
		return fmt.Sprintf(
			"an output, %q and %d bytes more",
			(*answer.Output)[:shownLength],
			len(*answer.Output)-shownLength,
		)
	case answer.Output != nil:
		return fmt.Sprintf("an output, %q", *answer.Output)
	}
	return "no answer"
}

// Against is a failure's account of ours beside the answer: the answer's key, and differential.Beside's account
// of the fork's text and ours, the first line where they part, the lines around it on each side, and both texts
// whole, so a person sees the case, the line that moved, and everything around it.
func (answer Answer) Against(ours string) string {
	var builder strings.Builder
	builder.WriteString("the fork's answer")
	if answer.key != "" {
		builder.WriteString(" " + answer.key)
	}
	switch {
	case answer.Refused():
		fmt.Fprintf(&builder, " is a refusal, %s, and ours printed:\n%s", *answer.Error, ours)
	case answer.Output == nil:
		fmt.Fprintf(&builder, " was never recorded, and ours printed:\n%s", ours)
	default:
		fmt.Fprintf(
			&builder,
			" (want) and ours (got) part at %s",
			differential.Beside("the fork's", *answer.Output, "ours", ours),
		)
	}
	return builder.String()
}

// validate refuses an answer that is not exactly one of an output and an error, an error with no text, and an
// answer that holds a fingerprint where the fork's text belongs.
func (answer Answer) validate() error {
	switch {
	case answer.Output != nil && answer.Error != nil:
		return errors.New("holds both an output and an error")
	case answer.Output == nil && answer.Error == nil:
		return errors.New("holds neither an output nor an error")
	case answer.Error != nil && *answer.Error == "":
		return errors.New("holds an error with no text, and a refusal keeps the fork's words")
	case answer.Output != nil && fingerprintPattern.MatchString(*answer.Output):
		return fmt.Errorf("holds a fingerprint, %s, where the fork's output belongs", *answer.Output)
	case answer.Error != nil && fingerprintPattern.MatchString(*answer.Error):
		return fmt.Errorf("holds a fingerprint, %s, where the fork's error belongs", *answer.Error)
	}
	return nil
}

// Tree is value as a golden keeps a tree the fork answered: the value recorded.CanonicalJson writes, so keys are
// sorted and every number is its float64, but one value a line, indented a space a level, with <, > and & left
// as they are. A tree on one line gives a failure's line diff nothing to point at; one value a line, it lands
// on the node that moved.
func Tree[Value any](value Value) (string, error) {
	canonical, canonicalError := recorded.CanonicalJson(value)
	if canonicalError != nil {
		return "", canonicalError
	}
	parsed, parseError := json_value.Parse([]byte(canonical))
	if parseError != nil {
		return "", parseError
	}
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", " ")
	if encodeError := encoder.Encode(parsed); encodeError != nil {
		return "", encodeError
	}
	return strings.TrimSuffix(encoded.String(), "\n"), nil
}
