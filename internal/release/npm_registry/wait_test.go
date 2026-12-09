package npm_registry

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Every wait here runs against a fake registry on a fake clock: the registry answers each package's documents from
// the poll the clock is on, and sleeping only moves the clock, so a wait of minutes takes no real time and reaches no
// network.

// testVersion is the version every wait here waits for.
const testVersion = "0.2.931"

// testInterval and testBound are the waits' poll interval and bound: eight intervals, so nine polls.
const (
	testInterval = 15 * time.Second
	testBound    = 2 * time.Minute
)

// answer is what the fake registry gives for one document of a package on one poll, the first poll being 1.
type answer func(poll int, accept string) (status int, body []byte, fetchError error)

// fakeRegistry is a registry and a clock: Fetch answers from answers by the poll the clock is on, and Sleep advances
// the clock and refuses to go past the bound, which a correct wait never sleeps beyond.
type fakeRegistry struct {
	test    *testing.T
	start   time.Time
	now     time.Time
	answers map[string]answer
	// polls counts each package's reads of its full document, one per poll that read it.
	polls map[string]int
}

func newFakeRegistry(test *testing.T, answers map[string]answer) *fakeRegistry {
	start := time.Date(2026, 12, 8, 1, 24, 0, 0, time.UTC)
	return &fakeRegistry{test: test, start: start, now: start, answers: answers, polls: map[string]int{}}
}

// elapsed is how long the wait has slept in all.
func (registry *fakeRegistry) elapsed() time.Duration {
	return registry.now.Sub(registry.start)
}

// poll is the wait with registry as its registry and clock, at testInterval and the given bound.
func (registry *fakeRegistry) poll(bound time.Duration) Poll {
	return Poll{
		Fetch:    registry.fetch,
		Now:      func() time.Time { return registry.now },
		Sleep:    registry.sleep,
		Interval: testInterval,
		Bound:    bound,
	}
}

func (registry *fakeRegistry) fetch(url string, accept string) (int, []byte, error) {
	// The document's URL is the registry's, with the scope's slash escaped as npm escapes it.
	escaped, isRegistry := strings.CutPrefix(url, "https://registry.npmjs.org/@system-inc%2f")
	if !isRegistry {
		registry.test.Fatalf("the wait read %s, which is no scoped package's document on registry.npmjs.org", url)
	}
	packageName := "@system-inc/" + escaped
	packageAnswer, known := registry.answers[packageName]
	if !known {
		registry.test.Fatalf("the wait read %s, a package the test never named", packageName)
	}
	if accept != FullDocumentAccept && accept != InstallDocumentAccept {
		registry.test.Fatalf("the wait asked for %s with Accept %q, which is neither document npm reads", packageName,
			accept)
	}
	if accept == FullDocumentAccept {
		registry.polls[packageName]++
	}
	return packageAnswer(int(registry.elapsed()/testInterval)+1, accept)
}

func (registry *fakeRegistry) sleep(duration time.Duration) {
	registry.now = registry.now.Add(duration)
	if registry.elapsed() > testBound {
		registry.test.Fatalf("the wait slept to %s, past its bound of at most %s", registry.elapsed(), testBound)
	}
}

// document is a package's document serving the given versions, with `dist-tags` already naming testVersion, as a
// document can before it serves the version, so a wait reading the tag would pass it.
func document(versions ...string) []byte {
	served := make([]string, 0, len(versions))
	for _, version := range versions {
		served = append(served, strconv.Quote(version)+`:{"version":`+strconv.Quote(version)+`}`)
	}
	return []byte(`{"dist-tags":{"latest":"` + testVersion + `"},"versions":{` + strings.Join(served, ",") + `}}`)
}

// servedFrom answers with a document holding testVersion from the given poll on, and before it with one holding only
// the version before.
func servedFrom(firstServedPoll int) answer {
	return func(poll int, _ string) (int, []byte, error) {
		if poll < firstServedPoll {
			return 200, document("0.2.930"), nil
		}
		return 200, document("0.2.930", testVersion), nil
	}
}

// failingUntil answers with failure before the given poll, and from it on with a document holding testVersion.
func failingUntil(firstServedPoll int, failure answer) answer {
	return func(poll int, accept string) (int, []byte, error) {
		if poll < firstServedPoll {
			return failure(poll, accept)
		}
		return 200, document(testVersion), nil
	}
}

// never is a poll no wait reaches, for an answer that never recovers.
const never = 1 << 30

// notServed is the packages waitError names as unserved, failing the test when waitError is not a *NotServedError.
func notServed(test *testing.T, waitError error) []string {
	test.Helper()
	var notServedError *NotServedError
	if !errors.As(waitError, &notServedError) {
		test.Fatalf("the wait returned %v, want a *NotServedError", waitError)
	}
	var names []string
	for _, unserved := range notServedError.Unserved {
		names = append(names, unserved.Package)
	}
	return names
}

// A package the registry serves only on the third poll is waited for: the wait sleeps two intervals, reads the
// lagging package three times, and then passes, while the packages served from the start pass beside it.
func TestAPackageServedOnTheThirdPollIsWaitedForAndThenPasses(test *testing.T) {
	test.Parallel()
	registry := newFakeRegistry(test, map[string]answer{
		"@system-inc/cohere-linux-x64":    servedFrom(1),
		"@system-inc/cohere-darwin-arm64": servedFrom(3),
		"@system-inc/cohere-win32-x64":    servedFrom(1),
	})
	waitError := WaitUntilServed(
		testVersion,
		[]string{"@system-inc/cohere-linux-x64", "@system-inc/cohere-darwin-arm64", "@system-inc/cohere-win32-x64"},
		registry.poll(testBound),
	)
	if waitError != nil {
		test.Fatalf("the wait failed though every package was served by the third poll: %v", waitError)
	}
	if registry.elapsed() != 2*testInterval || registry.polls["@system-inc/cohere-darwin-arm64"] != 3 {
		test.Fatalf("the wait slept %s and read the lagging package %d times, want %s and 3", registry.elapsed(),
			registry.polls["@system-inc/cohere-darwin-arm64"], 2*testInterval)
	}
}

// A package never served within the bound fails the wait once the bound has passed, not before, and the error names
// that package and no other, with the reason its last poll gave.
func TestAPackageNeverServedWithinTheBoundIsTheOneTheErrorNames(test *testing.T) {
	test.Parallel()
	registry := newFakeRegistry(test, map[string]answer{
		"@system-inc/cohere-linux-x64":    servedFrom(1),
		"@system-inc/cohere-darwin-x64":   servedFrom(never),
		"@system-inc/cohere-linux-arm64":  servedFrom(4),
		"@system-inc/cohere-darwin-arm64": servedFrom(2),
	})
	waitError := WaitUntilServed(
		testVersion,
		[]string{
			"@system-inc/cohere-linux-x64",
			"@system-inc/cohere-darwin-x64",
			"@system-inc/cohere-linux-arm64",
			"@system-inc/cohere-darwin-arm64",
		},
		registry.poll(testBound),
	)
	if names := notServed(test, waitError); !slices.Equal(names, []string{"@system-inc/cohere-darwin-x64"}) {
		test.Fatalf("the error names %v, want only @system-inc/cohere-darwin-x64: %v", names, waitError)
	}
	if registry.elapsed() != testBound || registry.polls["@system-inc/cohere-darwin-x64"] != 9 {
		test.Fatalf("the wait gave up after %s and %d polls, want its bound of %s and 9 polls", registry.elapsed(),
			registry.polls["@system-inc/cohere-darwin-x64"], testBound)
	}
	if !strings.Contains(waitError.Error(), "@system-inc/cohere-darwin-x64 (its full document holds no 0.2.931)") {
		test.Fatalf("the error does not say why the package is unserved: %v", waitError)
	}
}

// A document that holds other versions, one of them sharing this one's prefix, and whose `dist-tags` already names
// this one, does not serve it: only a key of `versions` equal to the version does.
func TestADocumentHoldingOtherVersionsButNotThisOneIsNotServed(test *testing.T) {
	test.Parallel()
	registry := newFakeRegistry(test, map[string]answer{
		"@system-inc/cohere-darwin-arm64": func(int, string) (int, []byte, error) {
			return 200, document("0.2.930", "0.2.9310", "0.2.931-beta.1"), nil
		},
	})
	waitError := WaitUntilServed(testVersion, []string{"@system-inc/cohere-darwin-arm64"}, registry.poll(0))
	if names := notServed(test, waitError); !slices.Equal(names, []string{"@system-inc/cohere-darwin-arm64"}) {
		test.Fatalf("the error names %v, want @system-inc/cohere-darwin-arm64", names)
	}
	if !strings.Contains(waitError.Error(), "holds no 0.2.931") {
		test.Fatalf("the error does not say the document holds no 0.2.931: %v", waitError)
	}
}

// A package whose document answers 404, as a package npm has not yet served at all does, is not served: the wait
// polls on and passes once it is, and names it as not found when it never is.
func TestAPackageThatAnswers404IsNotServedYet(test *testing.T) {
	test.Parallel()
	notFound := func(int, string) (int, []byte, error) { return 404, []byte(`{"error":"Not found"}`), nil }

	recovering := newFakeRegistry(test, map[string]answer{"@system-inc/cohere-win32-arm64": failingUntil(3, notFound)})
	if waitError := WaitUntilServed(
		testVersion,
		[]string{"@system-inc/cohere-win32-arm64"},
		recovering.poll(testBound),
	); waitError != nil || recovering.elapsed() != 2*testInterval {
		test.Fatalf("the wait returned %v after %s, want nil after %s", waitError, recovering.elapsed(), 2*testInterval)
	}

	missing := newFakeRegistry(test, map[string]answer{"@system-inc/cohere-win32-arm64": notFound})
	waitError := WaitUntilServed(testVersion, []string{"@system-inc/cohere-win32-arm64"}, missing.poll(testBound))
	notServed(test, waitError)
	if !strings.Contains(waitError.Error(), "@system-inc/cohere-win32-arm64 (its full document is not found)") {
		test.Fatalf("the error does not name the package as not found: %v", waitError)
	}
}

// A failure that says nothing about the version, a 5xx, a body that is no document, or no answer at all, is read
// again on the next poll: the wait passes once it recovers, and names the failure when it never does.
func TestAFailureThatLaterRecoversIsRetriedWithinTheBound(test *testing.T) {
	test.Parallel()
	for _, failure := range []struct {
		name   string
		answer answer
		reason string
	}{
		{
			name:   "a 5xx",
			answer: func(int, string) (int, []byte, error) { return 503, []byte("Service Unavailable"), nil },
			reason: "its full document answered HTTP 503",
		},
		{
			name:   "a body that is no document",
			answer: func(int, string) (int, []byte, error) { return 200, []byte("<html>"), nil },
			reason: "its full document is not JSON a document is read from",
		},
		{
			name: "no answer",
			answer: func(int, string) (int, []byte, error) {
				return 0, nil, errors.New("dial tcp: connection refused")
			},
			reason: "its full document gave no answer: dial tcp: connection refused",
		},
	} {
		test.Run(failure.name, func(test *testing.T) {
			test.Parallel()
			recovering := newFakeRegistry(test, map[string]answer{
				"@system-inc/cohere-darwin-x64": failingUntil(3, failure.answer),
			})
			if waitError := WaitUntilServed(
				testVersion,
				[]string{"@system-inc/cohere-darwin-x64"},
				recovering.poll(testBound),
			); waitError != nil || recovering.elapsed() != 2*testInterval {
				test.Fatalf("the wait returned %v after %s, want nil after %s once %s recovered on the third poll",
					waitError, recovering.elapsed(), 2*testInterval, failure.name)
			}

			failing := newFakeRegistry(test, map[string]answer{"@system-inc/cohere-darwin-x64": failure.answer})
			waitError := WaitUntilServed(
				testVersion,
				[]string{"@system-inc/cohere-darwin-x64"},
				failing.poll(testBound),
			)
			notServed(test, waitError)
			if !strings.Contains(waitError.Error(), failure.reason) {
				test.Fatalf("the error does not say %q: %v", failure.reason, waitError)
			}
		})
	}
}

// The install document `npm install` reads is a response of its own, and can lag the full document `npm view` reads,
// so a package whose full document holds the version and whose install document does not is not served yet.
func TestAnInstallDocumentLaggingTheFullOneIsNotServedYet(test *testing.T) {
	test.Parallel()
	installLags := func(poll int, accept string) (int, []byte, error) {
		if accept == InstallDocumentAccept && poll < 2 {
			return 200, document("0.2.930"), nil
		}
		return 200, document("0.2.930", testVersion), nil
	}

	lagging := newFakeRegistry(test, map[string]answer{"@system-inc/cohere-darwin-arm64": installLags})
	waitError := WaitUntilServed(testVersion, []string{"@system-inc/cohere-darwin-arm64"}, lagging.poll(0))
	notServed(test, waitError)
	if !strings.Contains(waitError.Error(), "its install document holds no 0.2.931") {
		test.Fatalf("the error does not say the install document lags: %v", waitError)
	}

	waited := newFakeRegistry(test, map[string]answer{"@system-inc/cohere-darwin-arm64": installLags})
	if waitError := WaitUntilServed(
		testVersion,
		[]string{"@system-inc/cohere-darwin-arm64"},
		waited.poll(testBound),
	); waitError != nil || waited.elapsed() != testInterval {
		test.Fatalf("the wait returned %v after %s, want nil after %s", waitError, waited.elapsed(), testInterval)
	}
}

// A wait over no package, or with no interval between polls, is refused before it reads anything: the first would
// pass having proven nothing, and the second would read the registry without pause.
func TestAWaitThatCouldProveNothingIsRefused(test *testing.T) {
	test.Parallel()
	registry := newFakeRegistry(test, map[string]answer{})
	if waitError := WaitUntilServed(testVersion, nil, registry.poll(testBound)); waitError == nil {
		test.Fatal("a wait over no package passed")
	}
	noInterval := registry.poll(testBound)
	noInterval.Interval = 0
	waitError := WaitUntilServed(testVersion, []string{"@system-inc/cohere-linux-x64"}, noInterval)
	if waitError == nil {
		test.Fatal("a wait with no interval between polls was accepted")
	}
}
