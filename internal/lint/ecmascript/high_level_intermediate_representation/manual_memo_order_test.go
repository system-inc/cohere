package high_level_intermediate_representation

import (
	"fmt"
	"slices"
	"testing"
)

// The open memo blocks are compared in the order their memo calls were met, ascending id, every run (#mryytx0).
// Eight open blocks recorded into the maps in a shuffled order, asked 128 times, must answer 0 to 7 each time, and a
// block closed or recording no dependencies is left out. The control is the map range this replaced: over the same
// 128 asks it gives more than one order, so the test can tell the two apart.
func TestOpenMemoBlocksAreComparedInTheOrderTheirCallsWereMet(test *testing.T) {
	test.Parallel()
	validator := manualMemoValidator{openMemoBlocks: map[int]bool{}, sourceDeps: map[int][]ManualMemoDependency{}}
	for _, id := range []int{5, 2, 7, 0, 3, 6, 1, 4} {
		validator.openMemoBlocks[id] = true
		validator.sourceDeps[id] = []ManualMemoDependency{}
	}
	validator.sourceDeps[9] = []ManualMemoDependency{}
	validator.openMemoBlocks[8] = true
	want := []int{0, 1, 2, 3, 4, 5, 6, 7}
	const repetitions = 128
	mapOrders := map[string]bool{}
	for range repetitions {
		if got := validator.openMemoIdsInOrder(); !slices.Equal(got, want) {
			test.Fatalf("the open blocks came in the order %v, want %v", got, want)
		}
		var ranged []int
		for id := range validator.sourceDeps {
			if validator.openMemoBlocks[id] {
				ranged = append(ranged, id)
			}
		}
		mapOrders[fmt.Sprint(ranged)] = true
	}
	if len(mapOrders) < 2 {
		test.Fatalf("the map range gave one order in %d runs, so this test cannot tell a stated order from it",
			repetitions)
	}
}
