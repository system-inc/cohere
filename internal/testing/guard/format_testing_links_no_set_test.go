package guard

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/guard_overlay"
)

const (
	formatTestingPackage = "github.com/system-inc/cohere/internal/testing/format_testing"
	formatOptionsPackage = "github.com/system-inc/cohere/internal/format/format_options"
)

// setsPackages hold or install the sets cohere carries.
var setsPackages = []string{
	"github.com/system-inc/cohere/internal/settings/sets",
	"github.com/system-inc/cohere/internal/settings/carried_sets",
}

// format_testing links no set, directly or through a package it imports (#fhsb5ay). The printers' tests format with its
// StandardForPrinterTests, the standard format spelled out, so that they never install the sets to read the block
// cohere:typescript carries: a set linked here would reach every one of them, and an edit to any set would rebuild and
// rerun them all. It reads the package as go list does, through the overlay guard_overlay.Variable names when a run
// names one, so a mutant run through `steward test -overlay` is judged as it would build.
func TestFormatTestingLinksNoSet(test *testing.T) {
	test.Parallel()
	root := filepath.Join("..", "..", "..")
	arguments := []string{"-buildvcs=false", "./internal/testing/format_testing"}
	if overlay := os.Getenv(guard_overlay.Variable); overlay != "" {
		arguments = append([]string{"-overlay=" + overlay}, arguments...)
	}
	// The control: format_testing reads format_options, so a listing without it compared nothing it knows.
	readsFormatOptions := false
	for _, each := range build_inputs.Listing(test, root, []string{"ImportPath"}, arguments...) {
		if each.ImportPath == formatOptionsPackage {
			readsFormatOptions = true
		}
		for _, setsPackage := range setsPackages {
			if each.ImportPath == setsPackage {
				test.Errorf("%s links %s, so an edit to a set reruns every printer's test; it spells the standard "+
					"format out, and internal/format/native, which installs the sets already, holds it equal to the "+
					"block", formatTestingPackage, setsPackage)
			}
		}
	}
	if !readsFormatOptions {
		test.Fatalf("the listing of %s holds no %s, so this test compared nothing it knows", formatTestingPackage,
			formatOptionsPackage)
	}
}
