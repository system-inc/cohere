package driver

import (
	"fmt"
	"slices"
	"testing"
)

// A search finds a smallest set of fixes that leaves the error, whatever sets do: for up to six suspects, and every
// one or two sets of them that leave it, what it finds is one of those sets that holds no other. Each set after the
// first is there to be mistaken for it. One cause among a hundred takes nine questions.
func TestAFixSearchFindsTheFixesToBlame(test *testing.T) {
	test.Parallel()
	for count := 1; count <= 6; count++ {
		suspects := make([]fixUnit, count)
		for index := range suspects {
			suspects[index] = fixUnit{ruleName: fmt.Sprint(index)}
		}
		for first := 1; first < 1<<count; first++ {
			for second := first; second < 1<<count; second++ {
				found, _ := searchFor(test, suspects, []int{first, second})
				isFirst, isSecond := found == first && second&first != second, found == second && first&second != first
				if !isFirst && !isSecond && (first != second || found != first) {
					test.Fatalf("%d suspects, with the sets %b and %b leaving the error: found %b",
						count, first, second, found)
				}
			}
		}
	}

	hundred := make([]fixUnit, 100)
	for index := range hundred {
		hundred[index] = fixUnit{ruleName: fmt.Sprint(index)}
	}
	for guilty := range hundred {
		remains := func(leftOut []fixUnit) bool { return !slices.Contains(leftOut, hundred[guilty]) }
		search := &fixSearch{suspects: hundred}
		questions := answer(search, remains)
		if !search.found || !slices.Equal(search.causes, hundred[guilty:guilty+1]) || questions > 9 {
			test.Errorf("suspect %d of 100: found %v in %d questions, want it alone in 9 at most",
				guilty, search.causes, questions)
		}
	}
}

// searchFor is what a search of suspects finds when any of sets, bits by suspect, leaves the error with all of it in,
// and how many questions it took.
func searchFor(test *testing.T, suspects []fixUnit, sets []int) (int, int) {
	test.Helper()
	search := &fixSearch{suspects: suspects}
	questions := answer(search, func(leftOut []fixUnit) bool {
		in := 0
		for index, unit := range suspects {
			if !slices.Contains(leftOut, unit) {
				in |= 1 << index
			}
		}
		return slices.ContainsFunc(sets, func(set int) bool { return in&set == set })
	})
	if !search.found || !search.cleared {
		test.Fatalf("a search of %d suspects with the sets %b ended without its cause", len(suspects), sets)
	}
	found := 0
	for index, unit := range suspects {
		if slices.Contains(search.causes, unit) {
			found |= 1 << index
		}
	}
	return found, questions
}

// answer runs search to its end, each question answered by remains, and returns how many there were.
//
// Mutates: search it holds what it found
func answer(search *fixSearch, remains func(leftOut []fixUnit) bool) int {
	questions := 0
	for leftOut := range search.questions {
		questions++
		search.remains = remains(leftOut)
	}
	return questions
}

// A search whose error is there with every suspect left out finds nothing and says the cause isn't among them, and one
// stopped part way has found nothing yet.
func TestAFixSearchSaysWhenTheCauseIsElsewhere(test *testing.T) {
	test.Parallel()
	suspects := []fixUnit{{ruleName: "one"}, {ruleName: "two"}, {ruleName: "three"}}
	elsewhere := &fixSearch{suspects: suspects}
	questions := answer(elsewhere, func([]fixUnit) bool { return true })
	if questions != 1 || elsewhere.cleared || elsewhere.found || len(elsewhere.causes) > 0 {
		test.Errorf("after %d questions the search is %+v, want one question and no cause", questions, elsewhere)
	}
	stopped := &fixSearch{suspects: suspects}
	for range stopped.questions {
		stopped.remains = false
		if stopped.cleared {
			break
		}
	}
	if !stopped.cleared || stopped.found {
		test.Errorf("a search stopped part way is %+v, want it cleared and nothing found", stopped)
	}
}
