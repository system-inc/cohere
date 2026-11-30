package tailwind

import (
	"slices"
	"testing"
)

// TestClassListInUpstreamOrderSortsAndMovesFractions holds the order to getClassList's own on a list small
// enough to read, where each of its three rules changes the answer.
//
// The compare is utils/compare.ts, so `w-2` precedes `w-10`, where byte order puts `w-10` first. A
// fraction leaves its place and joins the end of its utility's last run, so `w-1/2` follows `w-full`
// rather than `w-1`, and `w-fit`, a static of its own sorting between them, splits the `w` entries into
// two runs and leaves the fractions behind the second. `w-full` is offered by a static and by `w` alike,
// and files under `w`, the functional root upstream writes last; filed under its own name it would end a
// run of its own and pull the fractions up before it.
//
// tools/generate_readings checks the order against `getClassList()` over a whole theme every time it
// runs. This is the case a reader can follow, and the one that fails here rather than there.
func TestClassListInUpstreamOrderSortsAndMovesFractions(test *testing.T) {
	test.Parallel()
	functional := func(name string, root string, value string) ClassListEntry {
		return ClassListEntry{Name: name, sources: []classListSource{{root: root, value: value}}}
	}
	static := func(name string) ClassListEntry {
		return ClassListEntry{Name: name, sources: []classListSource{{static: true, root: name}}}
	}
	full := functional("w-full", "w", "full")
	full.sources = append([]classListSource{{static: true, root: "w-full"}}, full.sources...)

	list := []ClassListEntry{
		functional("w-1/3", "w", "1/3"),
		full,
		functional("w-10", "w", "10"),
		static("w-fit"),
		functional("w-1/2", "w", "1/2"),
		static("flex"),
		functional("w-2", "w", "2"),
		functional("-m-1", "-m", "1"),
		functional("w-1", "w", "1"),
	}

	var got []string
	for _, entry := range ClassListInUpstreamOrder(list) {
		got = append(got, entry.Name)
	}
	want := []string{"-m-1", "flex", "w-1", "w-2", "w-10", "w-fit", "w-full", "w-1/2", "w-1/3"}
	if !slices.Equal(got, want) {
		test.Errorf("the class list in upstream order is %v, and getClassList orders it %v", got, want)
	}
}
