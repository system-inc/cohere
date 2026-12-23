package go_language

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/rules"
)

// judgedModule and judgedOnWindows are the module both projects below are, and the file only windows builds of each, so
// a run of every build judges a windows build.
const (
	judgedModule    = "module example.com/judged\n\ngo 1.21\n"
	judgedOnWindows = "package a\n\n// OnWindows is one.\nconst OnWindows = 1\n"
)

// A run under `--build-dependence` that renames judges its builds as a run after it does (#40yzc8c), over a system
// cache that lacks a standard-library package the project imports. The first run is of a project that imports fmt
// alone, so it leaves the cache without text/tabwriter. The renaming run's first load then checks that package from
// source and the load after its rename restores it, so the standard library's graph, made for the first load, has none
// of it. Used again as it is, it answers for no object of the package, and the unit that reads it is called dependent.
// Both runs are under `--no-cache`: with a findings cache the first load's check leaves the package's record in the
// project's store, and the second reads it from there.
func TestARunThatRenamedJudgesItsBuildsAsTheRunAfterIt(test *testing.T) {
	test.Parallel()

	systemCache := sharingSystemCache(test.TempDir())
	filling := writtenFixture(test, map[string]string{
		"project/go.mod":         judgedModule,
		"project/a/a_windows.go": judgedOnWindows,
		"project/a/a.go": `// Package a is a.
package a

import "fmt"

// Say says it.
func Say() { fmt.Println() }
`,
	})
	runOverExiting(test, filling, rules.All(), systemCache, "--no-fix")
	root := writtenFixture(test, map[string]string{
		"project/go.mod":         judgedModule,
		"project/a/a_windows.go": judgedOnWindows,
		"project/a/a.go": `// Package a is a.
package a

import (
	"fmt"
	"io"
	"text/tabwriter"
)

// Say says it.
func Say(output io.Writer) error {
	srcName := tabwriter.NewWriter(output, 0, 8, 1, ' ', 0)
	fmt.Fprintln(srcName, "said")
	return srcName.Flush()
}
`,
	})

	switches := append(slices.Clone(recordsSwitches), "--no-cache")
	renaming, renamingStream, _, _ := runOverExiting(test, root, rules.All(), systemCache, switches...)
	if !renaming.renamed {
		test.Fatal("the run renamed nothing, so it shows nothing of a renamed run")
	}
	after, afterStream, _, _ := runOverExiting(test, root, rules.All(), systemCache, switches...)
	if after.renamed {
		test.Fatal("the run after the rename renamed again, so it is not the answer a renamed run must give")
	}
	got, want := restoredOf(test, renamingStream), restoredOf(test, afterStream)
	if want.Packages == 0 || want.WithoutPackage != 0 {
		test.Fatalf("the run after the rename counts %+v, want the standard library restored and answered for", want)
	}
	// How long each step took is the two runs' own.
	for _, counts := range []*contract.RestoredDependence{&got, &want} {
		counts.LoadMilliseconds, counts.GraphMilliseconds = 0, 0
	}
	if got != want {
		test.Errorf("the run that renamed counts %+v, want the %+v of the run after it", got, want)
	}
	expectSameVerdicts(test, "the run that renamed against the run after it", everyGraphVerdict(test, after),
		everyGraphVerdict(test, renaming))
}
