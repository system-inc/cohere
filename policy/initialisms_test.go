package policy

import (
	"strings"
	"testing"
)

// minimalInitialisms is a file every refusal below starts from, changed in one place, so each refusal is the one under
// test rather than some other.
const minimalInitialisms = `{"about": "a", "groups": [{"reason": "r", "initialisms": ["HTTP", "API"]}, ` +
	`{"reason": "s", "initialisms": ["SHA2"]}]}`

// The minimal file loads and names its initialisms, and each one-place change that would misread is refused.
func TestInitialismsLoaderRefusesWhatWouldReadAsSomethingElse(test *testing.T) {
	test.Parallel()
	vocabulary, loadError := loadInitialisms([]byte(minimalInitialisms))
	if loadError != nil {
		test.Fatalf("the minimal file is refused (%v), so no refusal below would mean anything", loadError)
	}
	read := map[string]bool{"HTTP": true, "API": true, "SHA2": true, "Http": false, "XML": false}
	for initialism, want := range read {
		if got := vocabulary.Has(initialism); got != want {
			test.Errorf("Has(%q) = %t, want %t", initialism, got, want)
		}
	}
	for _, refused := range []struct {
		name        string
		original    string
		replacement string
	}{
		{"an unknown top-level key", `"about": "a"`, `"about": "a", "aliases": []`},
		{"an unknown key on a group", `"reason": "r"`, `"reason": "r", "note": "n"`},
		{"an empty about", `"about": "a"`, `"about": " "`},
		{"no group", `"groups": [{"reason": "r", "initialisms": ["HTTP", "API"]}, ` +
			`{"reason": "s", "initialisms": ["SHA2"]}]`, `"groups": []`},
		{"a group with no reason", `"reason": "r"`, `"reason": ""`},
		{"a group with no initialisms", `["SHA2"]`, `[]`},
		{"a duplicate", `["SHA2"]`, `["HTTP"]`},
		{"a lowercase initialism", `"API"`, `"Api"`},
		{"a one-letter initialism", `"API"`, `"A"`},
		{"an initialism opening with a digit", `"API"`, `"2FA"`},
		{"an initialism with an underscore", `"API"`, `"API_KEY"`},
		{"trailing data", `]}]}`, `]}]} {}`},
	} {
		changed := strings.Replace(minimalInitialisms, refused.original, refused.replacement, 1)
		if changed == minimalInitialisms {
			test.Fatalf("%s: the change did not apply, so it would test nothing", refused.name)
		}
		if _, refusedError := loadInitialisms([]byte(changed)); refusedError == nil {
			test.Errorf("%s is accepted: %s", refused.name, changed)
		}
	}
}

// The embedded file loads, which the package's init already proves by not panicking, and holds the initialisms the
// rule's fixtures split at, so a file trimmed by mistake is caught here as well as there.
func TestInitialismsHoldsTheFixturesSplits(test *testing.T) {
	test.Parallel()
	for _, initialism := range []string{"API", "HTTP", "HTTPS", "JSON", "XML"} {
		if !Initialisms.Has(initialism) {
			test.Errorf("the embedded list does not hold %s", initialism)
		}
	}
}
