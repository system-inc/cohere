package main

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/release/notices"
)

// TestTheNoticesGeneratorOwnsWhatItsProgramWrites holds the generator's Owns to the two file names notices.Generate
// writes, which its program writes at the root, so a file renamed there is owned, and so checked, rather than written
// unseen. Generate itself runs go, so the names are read from the package's constants it keys its files by.
func TestTheNoticesGeneratorOwnsWhatItsProgramWrites(test *testing.T) {
	test.Parallel()
	written := slices.Sorted(slices.Values([]string{notices.NoticeFileName, notices.ThirdPartyNoticesFileName}))
	if owned := slices.Sorted(slices.Values(noticesGenerator.Owns)); !slices.Equal(owned, written) {
		test.Errorf("notices owns %q, and its program writes %q", owned, written)
	}
}
