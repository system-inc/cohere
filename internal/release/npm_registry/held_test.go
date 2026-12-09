package npm_registry

import (
	"strings"
	"testing"
)

// Held answers from one read of the full document and nothing else: held only when the document holds the version,
// not held when it is not found or holds other versions, and an error naming the package and the failure when the
// answer says nothing about the version, so a publish never guesses.
func TestHeldReadsTheFullDocumentOnceAndAnswersOnlyFromItsVersions(test *testing.T) {
	test.Parallel()
	for _, held := range []struct {
		name    string
		answer  answer
		held    bool
		failure string
	}{
		{
			name:   "a document holding the version",
			answer: func(int, string) (int, []byte, error) { return 200, document("0.2.930", testVersion), nil },
			held:   true,
		},
		{
			name: "a document holding other versions",
			answer: func(int, string) (int, []byte, error) {
				return 200, document("0.2.930", "0.2.9310", "0.2.931-beta.1"), nil
			},
		},
		{
			name:   "a 404",
			answer: func(int, string) (int, []byte, error) { return 404, []byte(`{"error":"Not found"}`), nil },
		},
		{
			name:    "a 5xx",
			answer:  func(int, string) (int, []byte, error) { return 502, []byte("Bad Gateway"), nil },
			failure: "the full document of @system-inc/cohere-darwin-arm64 answered HTTP 502",
		},
	} {
		test.Run(held.name, func(test *testing.T) {
			test.Parallel()
			registry := newFakeRegistry(test, map[string]answer{
				"@system-inc/cohere-darwin-arm64": func(poll int, accept string) (int, []byte, error) {
					if accept != FullDocumentAccept {
						test.Fatalf("Held read the document with Accept %q, want the full document's", accept)
					}
					return held.answer(poll, accept)
				},
			})
			holds, heldError := Held(testVersion, "@system-inc/cohere-darwin-arm64", registry.fetch)
			if held.failure != "" {
				if heldError == nil || !strings.Contains(heldError.Error(), held.failure) {
					test.Fatalf("Held returned %v and %v, want an error saying %q", holds, heldError, held.failure)
				}
				return
			}
			if heldError != nil || holds != held.held {
				test.Fatalf("Held returned %v and %v, want %v", holds, heldError, held.held)
			}
			if registry.polls["@system-inc/cohere-darwin-arm64"] != 1 || registry.elapsed() != 0 {
				test.Fatalf("Held read the document %d times over %s, want once with no wait",
					registry.polls["@system-inc/cohere-darwin-arm64"], registry.elapsed())
			}
		})
	}
}
