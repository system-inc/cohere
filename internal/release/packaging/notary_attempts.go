package release

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

// notaryPauses are the waits before a submission is asked again, so their number is how many times it is. They are
// notary-credentials.sh's, which stores the key these submissions use.
var notaryPauses = []time.Duration{10 * time.Second, 30 * time.Second}

// appleAnswered matches the status Apple gave a request, in both ways notarytool writes one. A request that got no
// answer says `statusCode: nil`, with a network error's own number further on, which is no status.
var appleAnswered = regexp.MustCompile(`HTTP status code: \d+|statusCode: *\d{3}`)

// networkFailed says whether a submission ended because a request got no answer, by what the tool that made it said.
// notarytool names Foundation's network errors, and rcodesign says it couldn't send. Anything Apple answered is
// Apple's word, whatever else is said beside it, and so is anything neither tool is known to say of a network.
func networkFailed(said string) bool {
	if appleAnswered.MatchString(said) || strings.Contains(said, "appstore connect error") {
		return false
	}
	return strings.Contains(said, "NSURLErrorDomain") || strings.Contains(said, "error sending request for url")
}

// submitToNotary runs a submission, and runs it again when only the network failed (#jpmasyj): one request that timed
// out while Apple was judging a binary once threw away a release after a 15 minute build. The binary is submitted
// afresh, which Apple allows, rather than the earlier submission waited on, since a request can fail before there is
// one. An answer from Apple is never asked for again.
//
// submit returns what the tool printed for the release to read, and everything it said, which may be the same.
func submitToNotary(
	binaryPath string,
	progress io.Writer,
	pause func(time.Duration),
	submit func() (output []byte, said string, submitError error),
) ([]byte, error) {
	for _, wait := range notaryPauses {
		output, said, submitError := submit()
		if submitError == nil || !networkFailed(said) {
			return output, submitError
		}
		if announceError := announce(
			progress,
			"notarizing %s met a network error, so it is submitted again in %s\n",
			binaryPath,
			wait,
		); announceError != nil {
			return nil, announceError
		}
		pause(wait)
	}
	output, said, submitError := submit()
	if submitError != nil && networkFailed(said) {
		return output, fmt.Errorf("a network error on all %d tries: %w", len(notaryPauses)+1, submitError)
	}
	return output, submitError
}
