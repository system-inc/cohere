package release

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// What each tool said when the network failed under it, and Apple's own answers beside them.
const (
	// notarytool on a release's Intel Mac, while it waited for a verdict (run 51537139424, 2026-12-24). It holds
	// `statusCode: nil` and, further on, the network error's own number, which is not a status. Its
	// identifiers are cut short.
	recordedNotarytoolTimeout = "Error: HTTPError(statusCode: nil, " +
		"error: Error Domain=NSURLErrorDomain Code=-1001 \"The request timed out.\" " +
		"UserInfo={_kCFStreamErrorCodeKey=60, NSUnderlyingError=0x60000021b210 " +
		"{Error Domain=kCFErrorDomainCFNetwork Code=-1001 \"(null)\"}, " +
		"NSLocalizedDescription=The request timed out., " +
		"NSErrorFailingURLStringKey=https://appstoreconnect.apple.com/notary/v2/submissions/ce312106?})\n"

	// rcodesign 0.29.0 with nobody listening where it was sent, and with a name that doesn't resolve: it said the same
	// of both (run 51544910253, 2026-12-24).
	recordedRcodesignUnsent = "Error: error sending request for url " +
		"(https://appstoreconnect.apple.com/notary/v2/submissions)\n"

	// rcodesign when Apple doesn't know the key (run 51428270045, 2026-12-23).
	recordedRcodesignRefusal = "Error: appstore connect error:\n" +
		"POST https://appstoreconnect.apple.com/notary/v2/submissions\nUnauthenticated\n"
)

func TestOnlyARequestAppleNeverAnsweredIsANetworkError(test *testing.T) {
	test.Parallel()

	for _, said := range []string{recordedNotarytoolTimeout, recordedRcodesignUnsent} {
		if !networkFailed(said) {
			test.Errorf("read as Apple's answer: %s", said)
		}
	}
	for _, said := range []string{
		"",
		recordedRcodesignRefusal,
		"Error: HTTP status code: 401. Unable to authenticate.",
		"Error: HTTPError(statusCode: 503, error: Error Domain=NSURLErrorDomain Code=-1011)",
		recordedRcodesignUnsent + recordedRcodesignRefusal,
		"Error: No Keychain password item found for profile: cohere-notary",
	} {
		if networkFailed(said) {
			test.Errorf("read as a network error: %s", said)
		}
	}
}

// A submission is made again only after a network error, at most three times in all, and each wait is announced.
func TestASubmissionIsMadeAgainOnlyWhenTheNetworkFailed(test *testing.T) {
	test.Parallel()

	failed := errors.New("exit status 1")
	const accepted = `{"id":"2efe2717","status":"Accepted"}`
	for _, submission := range []struct {
		name   string
		says   []string
		waits  []time.Duration
		output string
		fails  string
	}{
		{"accepted at once", []string{""}, nil, accepted, ""},
		{"accepted after one network error", []string{recordedNotarytoolTimeout, ""}, notaryPauses[:1], accepted, ""},
		{
			"accepted at the last try",
			[]string{recordedNotarytoolTimeout, recordedRcodesignUnsent, ""},
			notaryPauses,
			accepted,
			"",
		},
		{
			"a network error every time",
			[]string{recordedNotarytoolTimeout, recordedNotarytoolTimeout, recordedNotarytoolTimeout},
			notaryPauses,
			"",
			"a network error on all 3 tries: exit status 1",
		},
		{"refused at once", []string{recordedRcodesignRefusal}, nil, "", "exit status 1"},
		{
			"refused after a network error",
			[]string{recordedRcodesignUnsent, recordedRcodesignRefusal},
			notaryPauses[:1],
			"",
			"exit status 1",
		},
	} {
		var waits []time.Duration
		var progress bytes.Buffer
		asked := 0
		output, submitError := submitToNotary(
			"dist/cohere",
			&progress,
			func(wait time.Duration) { waits = append(waits, wait) },
			func() ([]byte, string, error) {
				if asked == len(submission.says) {
					test.Fatalf("%s: submitted more than %d times", submission.name, asked)
				}
				said := submission.says[asked]
				asked++
				if said == "" {
					return []byte(accepted), "", nil
				}
				return nil, said, failed
			},
		)
		if asked != len(submission.says) || !slices.Equal(waits, submission.waits) {
			test.Errorf("%s: submitted %d times, waiting %v", submission.name, asked, waits)
		}
		if string(output) != submission.output {
			test.Errorf("%s: gave %q", submission.name, output)
		}
		fails := ""
		if submitError != nil {
			fails = submitError.Error()
		}
		if fails != submission.fails {
			test.Errorf("%s: ended with %q", submission.name, fails)
		}
		if announced := strings.Count(progress.String(), "submitted again in"); announced != len(waits) {
			test.Errorf("%s: announced %d of %d waits", submission.name, announced, len(waits))
		}
	}
}
