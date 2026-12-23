package driver

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// fixUnit is one rule's fixes in one file, the least the guard holds.
type fixUnit struct {
	pathKey  tspath.PathKey
	ruleName string
}

// fixSearch finds which fixes leave one new type error in one file, by asking whether it remains with some of them left
// out. It halves its suspects down to the last one the error needs, and when that one leaves no error alone it looks
// for the next beside it, so two rules that only break a file together are both found.
//
// It asks nothing itself: each question is yielded, and whoever runs it sets remains before taking the next, so
// searches that can't affect one another share a trial (fixTrials.run).
type fixSearch struct {
	// broken is the file with the error, and leaves the error's signature.
	broken tspath.PathKey
	leaves string
	// scope is how far from the file suspects were taken, and suspects the fixes one or more of which may be to blame.
	scope    suspectScope
	suspects []fixUnit

	// remains is the answer to the last question: whether the error is still there.
	remains bool

	// cleared is whether the error goes with every suspect left out, so the cause is among them.
	cleared bool
	// causes is the fixes found, each needed for the error, and found whether they leave it with no other suspect in.
	causes []fixUnit
	found  bool
}

// questions yields the fixes to leave out for each trial, and ends once the search is done or yield says to stop.
//
// Mutates: search what the answers show is kept on it
func (search *fixSearch) questions(yield func(leftOut []fixUnit) bool) {
	if !yield(search.suspects) || search.remains {
		return
	}
	search.cleared = true
	// Throughout, the error is there with leftOut alone left out, and gone with candidates left out too.
	var leftOut []fixUnit
	candidates := search.suspects
	for {
		// The error is there with the first low of candidates left out as well, and gone with the first high.
		low, high := 0, len(candidates)
		for high-low > 1 {
			middle := (low + high) / 2
			if !yield(slices.Concat(leftOut, candidates[:middle])) {
				return
			}
			if search.remains {
				low = middle
			} else {
				high = middle
			}
		}
		search.causes = append(search.causes, candidates[low])
		leftOut = append(leftOut, candidates[:low]...)
		candidates = candidates[high:]
		if len(candidates) > 0 && !yield(slices.Concat(leftOut, candidates)) {
			return
		}
		// With no candidate left, what is in is the causes alone, and the error was there with those in.
		if len(candidates) == 0 || search.remains {
			search.found = true
			return
		}
	}
}
