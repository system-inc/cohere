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
	"slices"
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
	// Misspelled is a word no source knows, one slip from a verb in use, `publsh`.
	Misspelled
)

// Reading is what a word is and the words to write instead.
type Reading struct {
	Kind Kind
	// Words are what to write instead, in lowercase: the two words of one RunTogether where the two are a verb WordNet
	// has, as check out is and cart on isn't, the plain form of an OtherForm, and the one or two nearest verbs of a
	// Misspelled word. The others have none.
	Words []string
}

// particles are the small words English joins to a verb to make another, `check out`, `sign in`. They are a closed set
// of the language's, so the list has no word to learn.
var particles = []string{"in", "out", "up", "down", "off", "on", "over", "back", "away", "through"}

// verbPrefixes are what English, and software with it, puts before a verb to make another: `unarchive`, `prefetch`.
var verbPrefixes = []string{
	"auto", "back", "co", "de", "dis", "down", "mis", "out", "over", "pre", "re", "trans", "un", "under", "up",
}

// shortestWord is how short a verb before a particle or after a prefix may be, since a shorter one is as likely part of
// some other word.
const shortestWord = 3

// shortestSlip is how short a word may be and still be a slip. A word of three letters that no source knows is nearly
// always initials, and nearly always one letter from some verb: `otp` is one from top.
const shortestSlip = 4

// shortestLetterSlip is how short a word may be and still be a slip by a letter missing, extra or wrong. A shorter one
// is a slip only by two letters swapped, as `lsit` is, since initials run to four letters too and are seldom a verb's
// letters out of order: `iban` and `totp` are a letter from ban and top.
const shortestLetterSlip = 5

// verbMakingEndings are the endings that make a verb of any word, `linkify` and `tokenise`, so a word with one is a
// verb somebody made and never a slip.
var verbMakingEndings = []string{"ify", "ize", "ise"}

// Read is what word is, in lowercase. A word with anything but letters in it, `e2e`, is no word to judge, and may be a
// verb. Of the rest, the first answer wins:
//
//  1. a verb, one of WordNet's or of commands, the caller's own;
//  2. a verb and a particle run together, where the spelling list knows the two as one word;
//  3. another form of a verb;
//  4. a word that is no verb, one that only looks like a verb under a prefix among them, `outcome`;
//  5. a verb under a prefix;
//  6. a word the spelling list knows, one too short to be a slip, or one with an ending that makes verbs, of which
//     nothing more is known;
//  7. a word one slip from a verb in use, which for one of four letters is two letters swapped;
//  8. a word nobody knows.
func Read(word string, commands map[string]bool) Reading {
	if strings.Trim(word, "abcdefghijklmnopqrstuvwxyz") != "" {
		return Reading{Kind: MayBeVerb}
	}
	verbs := policy.KnownVerbs()
	isVerb := verbTest(commands)
	if isVerb(word) {
		return Reading{Kind: MayBeVerb}
	}
	if verb, particle, isRunTogether := splitAtParticle(word, isVerb); isRunTogether {
		if !verbs.HasJoined(verb, particle) {
			return Reading{Kind: RunTogether}
		}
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
	case isPrefixedVerb(word, isVerb), policy.KnownWords().Has(word),
		len(word) < shortestSlip, hasVerbMakingEnding(word):
		return Reading{Kind: MayBeVerb}
	}
	if nearest := nearestVerbs(word, verbs, commands); len(nearest) > 0 {
		return Reading{Kind: Misspelled, Words: nearest}
	}
	return Reading{Kind: MayBeVerb}
}

// verbTest is the question whether a word is a verb in its plain form: one of WordNet's, which has the British
// spellings too, or one of commands, also with `our` where that has `or`, since a British writer's `favourite` is the
// verb an American's `favorite` is.
func verbTest(commands map[string]bool) func(word string) bool {
	verbs := policy.KnownVerbs()
	return func(word string) bool {
		return verbs.Has(word) || commands[word] || commands[strings.Replace(word, "our", "or", 1)]
	}
}

// IsVerbAlone reports whether word is shown to be a verb that says something without another beside it: one of
// WordNet's or of commands, one under a prefix, or one with an ending that makes verbs. `out` and `back` are verbs too,
// and after another word they are its particle, `LoggedOut`.
func IsVerbAlone(word string, commands map[string]bool) bool {
	isVerb := verbTest(commands)
	switch {
	case slices.Contains(particles, word):
		return false
	case isVerb(word):
		return true
	}
	return !policy.KnownNotVerbs().Has(word) && (isPrefixedVerb(word, isVerb) || hasVerbMakingEnding(word))
}

// IsThing reports whether word is the name of a thing by itself, whatever verb it is a form of: `meeting` is, and
// `cancelled` isn't.
func IsThing(word string) bool {
	return policy.KnownNotVerbs().HasThing(word)
}

// IsQuality reports whether word is no verb and says how something is or is done, as `deep` and `forced` do, so that
// before a verb it says how the verb is done.
func IsQuality(word string) bool {
	return policy.KnownNotVerbs().HasQuality(word)
}

// hasVerbMakingEnding reports whether word ends as a verb made of another word does.
func hasVerbMakingEnding(word string) bool {
	return slices.ContainsFunc(verbMakingEndings, func(ending string) bool { return strings.HasSuffix(word, ending) })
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
