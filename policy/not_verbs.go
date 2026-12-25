package policy

import (
	_ "embed"
	"fmt"
	"strings"
	"sync"
)

// notVerbsFile is NotVerbs.txt, which Verbs.txt's comment tells of.
//
//go:embed NotVerbs.txt
var notVerbsFile []byte

// The headings of NotVerbs.txt, in the file's order. A thing is a noun, and a quality an adjective or an adverb.
const (
	ThingsHeading             = "[things]"
	ThingsAndQualitiesHeading = "[things and qualities]"
	QualitiesHeading          = "[qualities]"
)

// NotVerbs is the words that are no verb, read from NotVerbs.txt.
type NotVerbs struct {
	things             Words
	thingsAndQualities Words
	qualities          Words
}

// Has reports whether word is listed as no verb.
func (notVerbs NotVerbs) Has(word string) bool {
	return notVerbs.HasThing(word) || notVerbs.HasQuality(word)
}

// HasThing reports whether word is no verb and the name of a thing, `meeting`.
func (notVerbs NotVerbs) HasThing(word string) bool {
	return notVerbs.things.Has(word) || notVerbs.thingsAndQualities.Has(word)
}

// HasQuality reports whether word is no verb and says how something is or is done, `deep`.
func (notVerbs NotVerbs) HasQuality(word string) bool {
	return notVerbs.qualities.Has(word) || notVerbs.thingsAndQualities.Has(word)
}

// KnownNotVerbs is the embedded NotVerbs.txt, read the first time a caller asks and never again. A word it lacks may be
// a verb or a word nobody listed, so only a word it holds says anything.
var KnownNotVerbs = sync.OnceValue(func() NotVerbs {
	words, loadError := loadNotVerbs(notVerbsFile)
	if loadError != nil {
		// Invariant: the file is embedded and its loader is tested, so a refusal here is a broken build of policy.
		panic(fmt.Sprintf("NotVerbs.txt: %v", loadError))
	}
	return words
})

// loadNotVerbs reads the file: the comment lines that open it, then each heading in its order with its words under it,
// sorted, each word lowercase ASCII letters alone.
func loadNotVerbs(data []byte) (NotVerbs, error) {
	var notVerbs NotVerbs
	_, rest, isHeaded := strings.Cut("\n"+string(data), "\n"+ThingsHeading+"\n")
	things, rest, hasBoth := strings.Cut(rest, ThingsAndQualitiesHeading+"\n")
	both, qualities, hasQualities := strings.Cut(rest, QualitiesHeading+"\n")
	if !isHeaded || !hasBoth || !hasQualities {
		return NotVerbs{}, fmt.Errorf("the file lacks one of its three headings, or has them in another order")
	}
	for _, section := range []struct {
		heading string
		text    string
		words   *Words
	}{
		{ThingsHeading, things, &notVerbs.things},
		{ThingsAndQualitiesHeading, both, &notVerbs.thingsAndQualities},
		{QualitiesHeading, qualities, &notVerbs.qualities},
	} {
		words, loadError := loadWords([]byte(section.text))
		if loadError != nil {
			return NotVerbs{}, fmt.Errorf("under %s: %w", section.heading, loadError)
		}
		*section.words = words
	}
	return notVerbs, nil
}
