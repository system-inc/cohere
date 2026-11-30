package oracle_testing

import (
	"errors"
	"fmt"
	"regexp"

	"github.com/system-inc/cohere/internal/testing/recorded"
)

// fingerprintPattern is the shape of recorded.Fingerprint, so a golden holding text where a fingerprint belongs
// is refused rather than compared against nothing that could ever match.
var fingerprintPattern = regexp.MustCompile(`^[0-9a-f]{16}:(0|[1-9][0-9]*)$`)

// Answer is one recorded answer: the Fingerprint (package recorded) of what the oracle printed, or of the error
// it gave. The zero Answer is no answer, the one an unrecorded key gets: it is neither a refusal nor any text.
type Answer struct {
	Output string `json:"output,omitempty"`
	Error  string `json:"error,omitempty"`
}

// Refused says the oracle gave an error rather than an output. Its text is kept only as a fingerprint, since
// a refusal on both sides is what a test holds ours to, never the fork's wording.
func (answer Answer) Refused() bool {
	return answer.Error != ""
}

// Is says the oracle printed exactly text: no error, and the fingerprint recorded is text's.
func (answer Answer) Is(text string) bool {
	return answer.Output != "" && answer.Output == recorded.Fingerprint(text)
}

// String is the answer as a failure names it: what kind of answer, and its fingerprint.
func (answer Answer) String() string {
	switch {
	case answer.Refused():
		return "a refusal, " + answer.Error
	case answer.Output != "":
		return "an output, " + answer.Output
	}
	return "no answer"
}

// Against is a failure's account of ours beside the answer: the fingerprint recorded, ours, and ours in full,
// since the fork's text is not kept and a person fixes the printer from our side alone.
func (answer Answer) Against(ours string) string {
	return fmt.Sprintf("the fork's answer is %s and ours is %s, in full:\n%s", answer, recorded.Fingerprint(ours), ours)
}

// validate refuses an answer that is not exactly one fingerprint, an output's or an error's.
func (answer Answer) validate() error {
	switch {
	case answer.Output != "" && answer.Error != "":
		return errors.New("holds both an output and an error")
	case answer.Output == "" && answer.Error == "":
		return errors.New("holds neither an output nor an error")
	case answer.Output != "" && !fingerprintPattern.MatchString(answer.Output):
		return fmt.Errorf("holds an output that is not a fingerprint: %.40q", answer.Output)
	case answer.Error != "" && !fingerprintPattern.MatchString(answer.Error):
		return fmt.Errorf("holds an error that is not a fingerprint: %.40q", answer.Error)
	}
	return nil
}
