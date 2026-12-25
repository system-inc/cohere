package verb_words

import (
	"slices"
	"testing"
)

// commands stands in for a caller's own verbs, two of which WordNet lacks or has only as a noun.
var commands = map[string]bool{"slugify": true, "uppercase": true, "delete": true, "colorcode": true, "courtyard": true}

// Each step of Read answers for a word only it can answer, beside a neighbor of the word that another step answers.
func TestReadJudgesAWordByWhatShowsItIsNoVerb(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name string
		word string
		want Reading
	}{
		{"a verb", "publish", Reading{Kind: MayBeVerb}},
		{"a thing that is also a verb", "order", Reading{Kind: MayBeVerb}},
		{"a verb only the caller knows", "slugify", Reading{Kind: MayBeVerb}},
		{"a noun the caller has as a verb", "uppercase", Reading{Kind: MayBeVerb}},
		{"a verb of WordNet's in a British spelling", "rumour", Reading{Kind: MayBeVerb}},
		{"a verb of the caller's in one", "colourcode", Reading{Kind: MayBeVerb}},
		{"a noun with those letters the caller has as a verb", "courtyard", Reading{Kind: MayBeVerb}},
		{"a verb whose own letters are the same", "pour", Reading{Kind: MayBeVerb}},
		{"a noun with those letters", "hourglass", Reading{Kind: NoVerb}},
		{"a noun like it the caller lacks", "lowlife", Reading{Kind: NoVerb}},

		{"a verb and a particle run together", "checkout", Reading{Kind: RunTogether, Words: []string{"check", "out"}}},
		{"another", "login", Reading{Kind: RunTogether, Words: []string{"log", "in"}}},
		{"a run of the two that no dictionary has as one verb", "carton", Reading{Kind: RunTogether}},
		{"a word that only ends as one", "coupon", Reading{Kind: NoVerb}},
		{"a run of the two the spelling list lacks", "publishout", Reading{Kind: MayBeVerb}},

		{"an irregular form", "sent", Reading{Kind: OtherForm, Words: []string{"send"}}},
		{"a form in s", "creates", Reading{Kind: OtherForm, Words: []string{"create"}}},
		{"a form in es", "passes", Reading{Kind: OtherForm, Words: []string{"pass"}}},
		{"a form in ies", "replies", Reading{Kind: OtherForm, Words: []string{"reply"}}},
		{"a form in ied", "replied", Reading{Kind: OtherForm, Words: []string{"reply"}}},
		{"a form in ed", "archived", Reading{Kind: OtherForm, Words: []string{"archive"}}},
		{"a form with its last letter doubled", "focussed", Reading{Kind: OtherForm, Words: []string{"focus"}}},
		{"a form in ing", "publishing", Reading{Kind: OtherForm, Words: []string{"publish"}}},
		{"a word that only ends as a form", "address", Reading{Kind: MayBeVerb}},

		{"a verb under a prefix", "unarchive", Reading{Kind: MayBeVerb}},
		{"a verb under a prefix, one slip from another verb", "reget", Reading{Kind: MayBeVerb}},
		{"a thing that only looks like one", "outcome", Reading{Kind: NoVerb}},

		{"a noun", "thing", Reading{Kind: NoVerb}},
		{"an adjective", "latest", Reading{Kind: NoVerb}},
		{"a noun people use as a verb", "snapshot", Reading{Kind: MayBeVerb}},
		{"a word of software's that WordNet lacks", "upsert", Reading{Kind: MayBeVerb}},

		{"a letter missing", "publsh", Reading{Kind: Misspelled, Words: []string{"publish"}}},
		{"a letter too many", "publishh", Reading{Kind: Misspelled, Words: []string{"publish"}}},
		{"a wrong letter", "publosh", Reading{Kind: Misspelled, Words: []string{"publish"}}},
		{"two letters swapped", "dleete", Reading{Kind: Misspelled, Words: []string{"delete"}}},
		{"two words joined, near only a rare verb", "blocklist", Reading{Kind: MayBeVerb}},
		{"two slips", "pblsh", Reading{Kind: MayBeVerb}},
		{"the same first letter before a more used verb", "aprove", Reading{
			Kind: Misspelled, Words: []string{"approve", "prove"},
		}},
		{"the same letters before the same first letter", "erport", Reading{
			Kind: Misspelled, Words: []string{"report", "export"},
		}},
		{"four letters near two verbs", "lsit", Reading{
			Kind: Misspelled, Words: []string{"list", "slit"},
		}},
		{"three letters one slip from a verb, as likely initials", "otp", Reading{Kind: MayBeVerb}},
		{"four letters with two swapped", "sned", Reading{Kind: Misspelled, Words: []string{"send"}}},
		{"four letters with one too many, as likely initials", "totp", Reading{Kind: MayBeVerb}},
		{"four letters with one more at the front", "iban", Reading{Kind: MayBeVerb}},
		{"four letters with one wrong", "saml", Reading{Kind: MayBeVerb}},
		{"five letters with one missing", "delte", Reading{Kind: Misspelled, Words: []string{"delete"}}},
		{"a letter alone, which is a noun to WordNet", "b", Reading{Kind: MayBeVerb}},
		{"a word near only a rare verb", "vimeo", Reading{Kind: MayBeVerb}},
		{"a word with a number in it, one letter from a verb", "publ1sh", Reading{Kind: MayBeVerb}},
		{"a verb made with -ify, one letter from modify", "podify", Reading{Kind: MayBeVerb}},
		{"a verb made with -ize, one letter from itemize", "stemize", Reading{Kind: MayBeVerb}},
		{"a verb made with -ise, one letter from poise", "podise", Reading{Kind: MayBeVerb}},
		{"a word near nothing", "xyzzyx", Reading{Kind: MayBeVerb}},
	} {
		got := Read(row.word, commands)
		if got.Kind != row.want.Kind || !slices.Equal(got.Words, row.want.Words) {
			test.Errorf("%s: Read(%q) is %v, want %v", row.name, row.word, got, row.want)
		}
	}
}

// A word is shown to be a verb by a list, a prefix or an ending, and never where a list says it is none or it is only
// a verb's particle.
func TestReadJudgesAVerbAlone(test *testing.T) {
	test.Parallel()
	for word, want := range map[string]bool{
		"close": true, "slugify": true, "rumour": true, "unarchive": true, "podify": true,
		"back": false, "thing": false, "outcome": false, "paradise": false, "xyzzyx": false, "cancelled": false,
	} {
		if IsVerbAlone(word, commands) != want {
			test.Errorf("IsVerbAlone(%q) is %t, want %t", word, !want, want)
		}
	}
}

// A word is a thing, a quality, or both, as WordNet has it.
func TestReadJudgesAThingAndAQuality(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		word      string
		isThing   bool
		isQuality bool
	}{
		{"meeting", true, false}, {"forced", false, true}, {"deep", true, true}, {"cancelled", false, true},
		{"borrowed", false, false},
		{"order", false, false},
	} {
		if IsThing(row.word) != row.isThing || IsQuality(row.word) != row.isQuality {
			test.Errorf("%q is a thing: %t, and a quality: %t, want %t and %t",
				row.word, IsThing(row.word), IsQuality(row.word), row.isThing, row.isQuality)
		}
	}
}
