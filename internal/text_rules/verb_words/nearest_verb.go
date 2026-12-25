package verb_words

import (
	"maps"
	"slices"

	"github.com/system-inc/cohere/policy"
)

// suggestionLimit is how many verbs a slip is told: where two are near, the right one is among the first two for nearly
// every slip, and a longer list says only that we don't know.
const suggestionLimit = 2

// nearestVerbs is the verbs a word is one slip from, the likeliest first and at most suggestionLimit. Only a verb
// WordNet's texts use, or one of the caller's, counts: a word near nothing but rare verbs is a name or a new word far
// more often than a slip, as `vimeo` is. A word shorter than shortestLetterSlip is a slip only by a swap.
//
// Where any of them is one of the caller's, only those are told: the caller lists what programs do, so `delte` is
// delete and not delve.
//
// The likeliest is one of the same letters in another order, as two letters swapped are the commonest slip, then one
// with the same first letter, which people rarely miss, then the one used most.
func nearestVerbs(word string, verbs policy.Verbs, commands map[string]bool) []string {
	isNear := func(verb string) bool {
		return isOneSlip(word, verb) && (len(word) >= shortestLetterSlip || hasSameLetters(word, verb))
	}
	var near []string
	for _, verb := range verbs.Used() {
		if isNear(verb) {
			near = append(near, verb)
		}
	}
	for _, verb := range slices.Sorted(maps.Keys(commands)) {
		if isNear(verb) && !slices.Contains(near, verb) {
			near = append(near, verb)
		}
	}
	if slices.ContainsFunc(near, func(verb string) bool { return commands[verb] }) {
		near = slices.DeleteFunc(near, func(verb string) bool { return !commands[verb] })
	}
	slices.SortStableFunc(near, func(left string, right string) int {
		return slipRank(word, left) - slipRank(word, right)
	})
	return near[:min(len(near), suggestionLimit)]
}

// slipRank orders the verbs near a word: 0 for the same letters in another order, 1 for the same first letter, 2 for
// any other.
func slipRank(word string, verb string) int {
	switch {
	case hasSameLetters(word, verb):
		return 0
	case word[0] == verb[0]:
		return 1
	}
	return 2
}

// hasSameLetters reports whether two words are the same letters, in whatever order.
func hasSameLetters(left string, right string) bool {
	return len(left) == len(right) && slices.Equal(sortedLetters(left), sortedLetters(right))
}

// sortedLetters is a word's letters in order.
func sortedLetters(word string) []byte {
	letters := []byte(word)
	slices.Sort(letters)
	return letters
}

// isOneSlip reports whether two different words of ASCII letters are one slip of the hand apart: a letter missing, a
// letter too many, a wrong letter, or two neighbors swapped. text.MinimumEditDistance counts a swap as two, which puts
// `cancle` nearer to candle than to cancel.
func isOneSlip(left string, right string) bool {
	start := 0
	for start < min(len(left), len(right)) && left[start] == right[start] {
		start++
	}
	switch len(left) - len(right) {
	case -1:
		return left[start:] == right[start+1:]
	case 1:
		return left[start+1:] == right[start:]
	case 0:
		if start == len(left) {
			return false
		}
	default:
		return false
	}
	if left[start+1:] == right[start+1:] {
		return true
	}
	return start+1 < len(left) && left[start] == right[start+1] && left[start+1] == right[start] &&
		left[start+2:] == right[start+2:]
}
