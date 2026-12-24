package policy

import (
	"strings"
	"testing"
)

// minimalTimeWords is a file every refusal below starts from, changed in one place, so each refusal is the one under
// test rather than some other.
const (
	minimalTimeWordList = `[{"word": "at", "position": "Ending", "kind": "Instant"}, ` +
		`{"word": "elapsed", "position": "Ending", "kind": "Duration", "unitExample": "elapsedInDays"}, ` +
		`{"word": "looked at", "position": "Ending", "kind": "Duration"}, ` +
		`{"word": "elapsed", "position": "Opening", "kind": "Duration"}, ` +
		`{"word": "elapsed near", "position": "Opening", "kind": "Either"}]`
	minimalTimeWords = `{"about": "a", "words": ` + minimalTimeWordList +
		`, "units": [{"word": "seconds"}, {"word": "days"}]}`
)

// The minimal file loads and holds exactly its words, each in its own position, and each one-place change that would
// misread is refused.
func TestTimeWordsLoaderRefusesWhatWouldReadAsSomethingElse(test *testing.T) {
	test.Parallel()
	vocabulary, loadError := loadTimeWords([]byte(minimalTimeWords))
	if loadError != nil {
		test.Fatalf("the minimal file is refused (%v), so no refusal below would mean anything", loadError)
	}
	entry, found := vocabulary.Ending([]string{"at"})
	if !found || entry.Kind != TimeKindInstant || entry.UnitExample != "" {
		test.Errorf("at ends a name as %+v, %v, expected an Instant with no unit example", entry, found)
	}
	for _, ending := range []struct {
		words []string
		kind  TimeKind
	}{
		{[]string{"looked", "at"}, TimeKindDuration},
		{[]string{"last", "looked", "at"}, TimeKindDuration},
		{[]string{"created", "at"}, TimeKindInstant},
		{[]string{"looked", "at", "count"}, ""},
		{[]string{"looked"}, ""},
		{nil, ""},
	} {
		if entry, found := vocabulary.Ending(ending.words); found != (ending.kind != "") || entry.Kind != ending.kind {
			test.Errorf("%q ends as %+v, %v, expected kind %q", ending.words, entry, found, ending.kind)
		}
	}
	if entry, found := vocabulary.Ending([]string{"elapsed"}); !found || entry.UnitExample != "elapsedInDays" {
		test.Errorf("elapsed ends a name as %+v, %v, expected its unit example elapsedInDays", entry, found)
	}
	for _, opening := range []struct {
		words []string
		kind  TimeKind
	}{
		{[]string{"elapsed"}, TimeKindDuration},
		{[]string{"elapsed", "count"}, TimeKindDuration},
		{[]string{"elapsed", "near"}, TimeKindEither},
		{[]string{"elapsed", "near", "count"}, TimeKindEither},
		{[]string{"last", "elapsed"}, ""},
		{[]string{"at"}, ""},
		{nil, ""},
	} {
		entry, found := vocabulary.Opening(opening.words)
		if found != (opening.kind != "") || entry.Kind != opening.kind {
			test.Errorf("%q opens as %+v, %v, expected kind %q", opening.words, entry, found, opening.kind)
		}
	}
	if !vocabulary.IsUnit("seconds") || !vocabulary.IsUnit("days") || vocabulary.IsUnit("Seconds") ||
		vocabulary.IsUnit("hours") {
		test.Errorf("the minimal file's units are %v, expected exactly seconds and days", vocabulary.units)
	}
	for _, refused := range []struct {
		name        string
		original    string
		replacement string
	}{
		{"an unknown top-level key", `"about": "a"`, `"about": "a", "aliases": []`},
		{"an unknown key on a word", `{"word": "at",`, `{"word": "at", "note": "n",`},
		{"an unknown key on a unit", `{"word": "days"}`, `{"word": "days", "note": "n"}`},
		{"an empty word list", minimalTimeWordList, `[]`},
		{"a missing word list", `"words": ` + minimalTimeWordList + `, `, ``},
		{"an empty unit list", `[{"word": "seconds"}, {"word": "days"}]`, `[]`},
		{"a missing unit list", `, "units": [{"word": "seconds"}, {"word": "days"}]`, ``},
		{"a word twice in one position", `"word": "at", "position"`, `"word": "elapsed", "position"`},
		{"a unit twice", `{"word": "days"}`, `{"word": "seconds"}`},
		{"a capitalized word", `"word": "at"`, `"word": "At"`},
		{"an empty word", `"word": "at"`, `"word": ""`},
		{"a word with a digit", `"word": "at"`, `"word": "at2"`},
		{"two spaces between words", `"looked at"`, `"looked  at"`},
		{"a capital in a later word", `"looked at"`, `"looked At"`},
		{"several words twice", `"word": "at"`, `"word": "looked at"`},
		{"several words twice at the opening", `"word": "elapsed", "position": "Opening"`,
			`"word": "elapsed near", "position": "Opening"`},
		{"a capitalized unit", `"word": "days"`, `"word": "Days"`},
		{"a position the file doesn't define", `"position": "Ending"`, `"position": "Middle"`},
		{"a kind the file doesn't define", `"kind": "Instant"`, `"kind": "Moment"`},
		{"a missing position", `"position": "Ending", "kind": "Instant"`, `"kind": "Instant"`},
		{"a unit example opening with a capital", `"elapsedInDays"`, `"ElapsedInDays"`},
		{"a unit example with a digit", `"elapsedInDays"`, `"elapsedIn2Days"`},
		{"a unit example with an underscore", `"elapsedInDays"`, `"elapsed_in_days"`},
	} {
		changed := strings.Replace(minimalTimeWords, refused.original, refused.replacement, 1)
		if changed == minimalTimeWords {
			test.Fatalf("%s: the change did not apply, so it would test nothing", refused.name)
		}
		if _, refusedError := loadTimeWords([]byte(changed)); refusedError == nil {
			test.Errorf("%s is accepted: %s", refused.name, changed)
		}
	}
}

// The embedded file loads, which the package's init already proves by not panicking, and holds a word of each kind in
// each position and a unit at each end of the scale, so a file trimmed by mistake is caught here rather than as a
// rule gone quiet.
func TestTimeWordsHoldsEachKindAndPosition(test *testing.T) {
	test.Parallel()
	for _, expected := range []struct {
		word     string
		position TimePosition
		kind     TimeKind
	}{
		{"at", TimePositionEnding, TimeKindInstant},
		{"timeout", TimePositionEnding, TimeKindDuration},
		{"time", TimePositionEnding, TimeKindEither},
		{"expires", TimePositionOpening, TimeKindEither},
		{"expires at", TimePositionOpening, TimeKindInstant},
		{"expires in", TimePositionOpening, TimeKindDuration},
		{"expires after", TimePositionOpening, TimeKindDuration},
		{"elapsed", TimePositionOpening, TimeKindDuration},
	} {
		words := strings.Split(expected.word, " ")
		entry, found := TimeWords.Ending(words)
		if expected.position == TimePositionOpening {
			entry, found = TimeWords.Opening(words)
		}
		if !found || entry.Kind != expected.kind {
			test.Errorf("%s as an %s word is %+v, %v, expected %s", expected.word, expected.position, entry, found,
				expected.kind)
		}
	}
	if entry, _ := TimeWords.Ending([]string{"age"}); entry.UnitExample != "ageInYears" {
		test.Errorf("age's unit example is %q, expected ageInYears", entry.UnitExample)
	}
	for _, unit := range []string{"nanoseconds", "milliseconds", "weeks", "months", "years"} {
		if !TimeWords.IsUnit(unit) {
			test.Errorf("the embedded vocabulary has no unit %q", unit)
		}
	}
}
