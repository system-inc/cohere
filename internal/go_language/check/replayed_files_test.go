package check

import (
	"testing"

	"golang.org/x/tools/go/packages"
)

// A file is replayed only when every package holding it was restored (#q5bqgkx): a package and its test variant share
// their non-test files, so one restored and the other analyzed leave those files computed. Each file counts once, and
// a file counted leaves out is no file of the run's.
func TestAFileIsReplayedOnlyWhenEveryPackageHoldingItWasRestored(test *testing.T) {
	test.Parallel()
	library, variant, other := &packages.Package{ID: "library"}, &packages.Package{ID: "library [library.test]"},
		&packages.Package{ID: "other"}
	files := map[*packages.Package][]storedFile{
		library: {{Name: "library.go"}},
		variant: {{Name: "library.go"}, {Name: "library_test.go"}},
		other:   {{Name: "other.go"}, {Name: "outside.go"}},
	}
	counted := func(file string) bool { return file != "outside.go" }
	for _, scenario := range []struct {
		name     string
		restored map[*packages.Package]bool
		want     int
	}{
		{"nothing restored", map[*packages.Package]bool{}, 0},
		{"the package alone, its variant analyzed", map[*packages.Package]bool{library: true}, 0},
		{"the variant alone, which alone holds its test file", map[*packages.Package]bool{variant: true}, 1},
		{"both, and other analyzed", map[*packages.Package]bool{library: true, variant: true}, 2},
		{"every package", map[*packages.Package]bool{library: true, variant: true, other: true}, 3},
	} {
		if replayed := replayedFiles(files, scenario.restored, counted); replayed != scenario.want {
			test.Errorf("%s: %d files replayed, want %d", scenario.name, replayed, scenario.want)
		}
	}
}
