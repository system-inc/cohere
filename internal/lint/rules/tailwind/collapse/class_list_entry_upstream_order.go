package tailwind

import (
	"regexp"
	"sort"
)

// upstreamFractionValue is upstream's test for a suggested value that is a fraction, the `fa` its
// getClassList marks an entry with: `/^\d+\/\d+$/`.
var upstreamFractionValue = regexp.MustCompile(`^\d+/\d+$`)

// ClassListInUpstreamOrder is the class list in the order upstream's getClassList returns it, which
// BuildClassList leaves aside because nothing that reads the list for its classes reads its order.
//
// The readings oracle reads it. Its populations were first built by walking `getClassList()` in
// order, and one of them takes every eleventh modifier of that walk, so the same classes come out
// only from the same order (#1mcvp3r).
//
// Upstream sorts by utils/compare.ts and then groups the entries by utility, a run at a time: an
// entry's utility is its functional root, `-root` for a negative suggestion, or its own name for a
// static no functional root also offers. A fraction is lifted out of its run and appended to the last
// run of its utility, so `w-1/2` follows `w-full` rather than sitting between `w-1` and `w-2`.
func ClassListInUpstreamOrder(list []ClassListEntry) []ClassListEntry {
	sorted := append([]ClassListEntry(nil), list...)
	sort.SliceStable(sorted, func(left, right int) bool {
		return compareClassNames(sorted[left].Name, sorted[right].Name) < 0
	})

	type run struct {
		utility string
		entries []ClassListEntry
	}
	var runs []*run
	lastRunOf := map[string]*run{}
	fractionsOf := map[string][]ClassListEntry{}
	var fractionUtilities []string
	for _, entry := range sorted {
		utility, isFraction := entry.upstreamUtility()
		if len(runs) == 0 || runs[len(runs)-1].utility != utility {
			runs = append(runs, &run{utility: utility})
			lastRunOf[utility] = runs[len(runs)-1]
		}
		if !isFraction {
			runs[len(runs)-1].entries = append(runs[len(runs)-1].entries, entry)
			continue
		}
		if _, seen := fractionsOf[utility]; !seen {
			fractionUtilities = append(fractionUtilities, utility)
		}
		fractionsOf[utility] = append(fractionsOf[utility], entry)
	}
	for _, utility := range fractionUtilities {
		lastRunOf[utility].entries = append(lastRunOf[utility].entries, fractionsOf[utility]...)
	}

	ordered := make([]ClassListEntry, 0, len(sorted))
	for _, each := range runs {
		ordered = append(ordered, each.entries...)
	}
	return ordered
}

// upstreamUtility is the utility upstream's getClassList files an entry under, and whether any value
// that offered it is a fraction.
//
// Upstream writes the utility of a functional suggestion over the static's, the functional loop
// running second. Two functional roots offering one name would leave the one registered last, an
// order this package does not keep, so the greatest root stands in for it; the readings generator
// checks the whole order against `getClassList()`, which is where a wrong choice would show.
func (entry ClassListEntry) upstreamUtility() (string, bool) {
	utility := entry.Name
	hasFunctional := false
	isFraction := false
	for _, source := range entry.sources {
		if source.static {
			continue
		}
		if !hasFunctional || source.root > utility {
			utility = source.root
		}
		hasFunctional = true
		if upstreamFractionValue.MatchString(source.value) {
			isFraction = true
		}
	}
	return utility, isFraction
}
