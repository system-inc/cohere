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

// minimalSpellings is minimalInitialisms with a spelling group, the file every spelling refusal below starts from.
const minimalSpellings = `{"about": "a", "groups": [{"reason": "r", "initialisms": ["HTTP"]}], "spellings": ` +
	`[{"reason": "k", "words": [{"written": "SQLite", "spelled": "Sqlite"}, {"written": "OAuth", "spelled": "OAuth"}]}]}`

// The minimal spellings load longest first, and each one-place change that would misread is refused: a written form
// word casing would never change, one that is no identifier's letters, and a spelling of ours with other letters or
// another first capital, any of which would let the list rewrite a name into something else.
func TestInitialismsLoaderRefusesASpellingThatWouldReadAsSomethingElse(test *testing.T) {
	test.Parallel()
	vocabulary, loadError := loadInitialisms([]byte(minimalSpellings))
	if loadError != nil {
		test.Fatalf("the minimal file is refused (%v), so no refusal below would mean anything", loadError)
	}
	spellings := vocabulary.SpellingsLongestFirst()
	if len(spellings) != 2 || spellings[0].Written != "SQLite" || spellings[1].Written != "OAuth" {
		test.Fatalf("SpellingsLongestFirst() = %v, want SQLite then OAuth", spellings)
	}
	for _, refused := range []struct {
		name        string
		original    string
		replacement string
	}{
		{"an unknown key on a spelling", `"spelled": "Sqlite"`, `"spelled": "Sqlite", "note": "n"`},
		{"a spelling group with no reason", `"reason": "k"`, `"reason": ""`},
		{"a spelling group with no words", `"words": [{"written": "SQLite", "spelled": "Sqlite"}, ` +
			`{"written": "OAuth", "spelled": "OAuth"}]`, `"words": []`},
		{"a word written twice", `"written": "OAuth", "spelled": "OAuth"`, `"written": "SQLite", "spelled": "Sqlite"`},
		{"a written form with no two capitals side by side", `"written": "OAuth", "spelled": "OAuth"`,
			`"written": "Oauth", "spelled": "Oauth"`},
		{"a written form opening lowercase", `"written": "SQLite", "spelled": "Sqlite"`,
			`"written": "sQLite", "spelled": "sqlite"`},
		{"a written form with a separator", `"written": "SQLite", "spelled": "Sqlite"`,
			`"written": "SQL-ite", "spelled": "Sql-ite"`},
		{"a spelling with other letters", `"spelled": "Sqlite"`, `"spelled": "Sqlyte"`},
		{"a spelling with another first capital", `"spelled": "Sqlite"`, `"spelled": "sqlite"`},
	} {
		changed := strings.Replace(minimalSpellings, refused.original, refused.replacement, 1)
		if changed == minimalSpellings {
			test.Fatalf("%s: the change did not apply, so it would test nothing", refused.name)
		}
		if _, refusedError := loadInitialisms([]byte(changed)); refusedError == nil {
			test.Errorf("%s is accepted: %s", refused.name, changed)
		}
	}
}
