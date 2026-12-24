// Package verb_words judges whether a name's first word is a verb, for a rule that asks a name to say what it does.
//
// It refuses a word only when something shows it is no verb, and says nothing of a word nobody knows. A closed list of
// verbs would refuse every new one, `upsert` and `unarchive`, and a project would teach it words for good. So a name
// may open with a thing that is also a verb, `order` or `form`, and pass.
//
// The words are policy's: Verbs.txt and NotVerbs.txt from Princeton WordNet, and Words.txt, the spelling list. It lives
// in its own package, importing nothing heavier than policy, so a rule of any language reads it without linking another
// language's checker.
package verb_words

import (
	"strings"

	"github.com/system-inc/cohere/policy"
)

// Kind is what a word is, where that shows it is no verb.
type Kind int

const (
	// MayBeVerb is a verb, or a word nothing shows to be anything else.
	MayBeVerb Kind = iota
	// RunTogether is a verb and a small word written as one, `checkout`, which is the thing and not the doing.
	RunTogether
	// OtherForm is a verb in a form other than its plain one, `cancelled` or `sent`.
	OtherForm
	// NoVerb is a noun, an adjective or an adverb that no source knows as a verb, `thing`.
	NoVerb
	// Misspelled is a word no source knows, one slip from a verb, `publsh`.
	Misspelled
)

// Reading is what a word is and the words to write instead.
type Reading struct {
	Kind Kind
	// Words are what to write instead, in lowercase: the two words of one RunTogether, the plain form of an OtherForm,
	// and the one or two nearest verbs of a Misspelled word, none where only rare verbs are near. The others have none.
	Words []string
}

// particles are the small words English joins to a verb to make another, `check out`, `sign in`. They are a closed set
// of the language's, so the list has no word to learn.
var particles = []string{"in", "out", "up", "down", "off", "on", "over", "back", "away", "through"}

// verbPrefixes are what English, and software with it, puts before a verb to make another: `unarchive`, `prefetch`.
var verbPrefixes = []string{
	"auto", "back", "co", "de", "dis", "down", "mis", "out", "over", "pre", "re", "trans", "un", "under", "up",
}

// shortestWord is how short a verb before a particle or after a prefix may be, and how short a word may be and still be
// a slip: any shorter word is as likely initials, or part of some other word.
const shortestWord = 3

// Read is what word is, in lowercase letters alone. The first answer wins:
//
//  1. a verb, one of WordNet's or of commands, the caller's own;
//  2. a verb and a particle run together, where the spelling list knows the two as one word;
//  3. another form of a verb;
//  4. a word that is no verb, one that only looks like a verb under a prefix among them, `outcome`;
//  5. a verb under a prefix;
//  6. a word the spelling list knows, or two of its words joined, of which nothing more is known;
//  7. a word one slip from a verb;
//  8. a word nobody knows.
func Read(word string, commands map[string]bool) Reading {
	verbs := policy.KnownVerbs()
	isVerb := func(candidate string) bool { return verbs.Has(candidate) || commands[candidate] }
	if isVerb(word) {
		return Reading{Kind: MayBeVerb}
	}
	if verb, particle, isRunTogether := splitAtParticle(word, isVerb); isRunTogether {
		return Reading{Kind: RunTogether, Words: []string{verb, particle}}
	}
	if verb, isIrregular := verbs.OfIrregularForm(word); isIrregular {
		return Reading{Kind: OtherForm, Words: []string{verb}}
	}
	if verb, isForm := plainFormOf(word, isVerb); isForm {
		return Reading{Kind: OtherForm, Words: []string{verb}}
	}
	switch {
	case policy.KnownNotVerbs().Has(word):
		return Reading{Kind: NoVerb}
	case isPrefixedVerb(word, isVerb), policy.KnownWords().Has(word), isTwoWords(word),
		len(word) < shortestWord:
		return Reading{Kind: MayBeVerb}
	}
	if nearest, isSlip := nearestVerbs(word, verbs, commands); isSlip {
		return Reading{Kind: Misspelled, Words: nearest}
	}
	return Reading{Kind: MayBeVerb}
}

// shortestJoinedWord is how short each of two joined words may be. The spelling list holds hundreds of words of three
// letters, so with them nearly any slip would read as two.
const shortestJoinedWord = 4

// isTwoWords reports whether word is two whole words joined, which is a new word and no slip: `blocklist` is one letter
// from blacklist and is meant.
func isTwoWords(word string) bool {
	known := policy.KnownWords()
	for end := shortestJoinedWord; end <= len(word)-shortestJoinedWord; end++ {
		if known.Has(word[:end]) && known.Has(word[end:]) {
			return true
		}
	}
	return false
}

// splitAtParticle is the verb and the particle word joins, and whether it does: check and out for `checkout`.
func splitAtParticle(word string, isVerb func(string) bool) (string, string, bool) {
	if !policy.KnownWords().Has(word) {
		return "", "", false
	}
	for _, particle := range particles {
		verb, endsWithParticle := strings.CutSuffix(word, particle)
		if endsWithParticle && len(verb) >= shortestWord && isVerb(verb) {
			return verb, particle, true
		}
	}
	return "", "", false
}

// isPrefixedVerb reports whether word is a prefix and then a verb.
func isPrefixedVerb(word string, isVerb func(string) bool) bool {
	for _, prefix := range verbPrefixes {
		verb, hasPrefix := strings.CutPrefix(word, prefix)
		if hasPrefix && len(verb) >= shortestWord && isVerb(verb) {
			return true
		}
	}
	return false
}
