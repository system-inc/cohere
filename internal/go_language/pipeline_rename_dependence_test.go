package go_language

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rules"
)

// judgedModule and judgedOnWindows are the module both projects below are, and the file only windows builds of each, so
// a run of every build judges a windows build.
const (
	judgedModule    = "module example.com/judged\n\ngo 1.21\n"
	judgedOnWindows = "package a\n\n// OnWindows is one.\nconst OnWindows = 1\n"
)

// judgedProject is a project whose one function has a name a rename changes and reads text/tabwriter.
func judgedProject(test *testing.T) string {
	test.Helper()
	return writtenFixture(test, map[string]string{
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
}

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
	root := judgedProject(test)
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

// A run that renames over a system cache with every standard-library package it imports judges its builds on the graph
// of the standard library its first load made (#40yzc8c): the load after the rename restores what the first did, and
// another graph would cost each such run a second load of the standard library from source. The hook runs between the
// rename and the second load's graph, so it sees the first.
func TestARunThatRenamedUsesTheStandardLibrarysGraphAgain(test *testing.T) {
	test.Parallel()

	systemCache := sharingSystemCache(test.TempDir())
	root := judgedProject(test)
	runOverExiting(test, root, rules.All(), systemCache, "--no-fix", "--no-cache")
	var first *standardLibraryDependence
	watching := func(pipeline *pipeline) {
		systemCache(pipeline)
		pipeline.typesLoaded = func(*load.Loaded) { first = pipeline.dependence.standardLibrary }
	}
	renaming, _, _, _ := runOverExiting(test, root, rules.All(), watching,
		append(slices.Clone(recordsSwitches), "--no-cache")...)
	if !renaming.renamed || first == nil {
		test.Fatalf("the run renamed: %t, and its first load made the graph %p, want a rename after a graph",
			renaming.renamed, first)
	}
	if renaming.dependence.standardLibrary != first {
		test.Error("the load after the rename made the standard library's graph again, though the first holds it all")
	}
}
