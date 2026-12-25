package verb_words

import "strings"

// verbEnding is a regular ending a verb takes, and what the plain form has in its place.
type verbEnding struct {
	ending       string
	replacements []string
}

// verbEndings are the regular endings, each longer one before the shorter one it ends with, so `replies` is read as
// reply and never as a verb `repli`.
var verbEndings = []verbEnding{
	{"ies", []string{"y"}},
	{"es", []string{"", "e"}},
	{"s", []string{""}},
	{"ied", []string{"y"}},
	{"ed", []string{"e", ""}},
	{"ing", []string{"e", ""}},
}

// plainFormOf is the verb a word is a regular form of, and whether it is one: cancel for `cancels`, `cancelled` and
// `cancelling`.
func plainFormOf(word string, isVerb func(string) bool) (string, bool) {
	for _, verbEnding := range verbEndings {
		stem, hasEnding := strings.CutSuffix(word, verbEnding.ending)
		if !hasEnding {
			continue
		}
		for _, replacement := range verbEnding.replacements {
			if verb := stem + replacement; len(verb) >= shortestWord && isVerb(verb) {
				return verb, true
			}
		}
		if verb, isDoubled := withoutDoubledEnd(stem); isDoubled && len(verb) >= shortestWord && isVerb(verb) {
			return verb, true
		}
	}
	return "", false
}

// withoutDoubledEnd is a stem less its last letter where that letter is doubled, stop for `stopp`, and whether it is.
func withoutDoubledEnd(stem string) (string, bool) {
	last := len(stem) - 1
	if last < 1 || stem[last] != stem[last-1] {
		return "", false
	}
	return stem[:last], true
}
