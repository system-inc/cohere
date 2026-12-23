//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/temporary_links"
)

// vouchesPins are a reader's pins for the module cache's ancestors: a module whose path the cache escapes, one beside
// it under golang.org, and one pinned by its go.mod alone.
var vouchesPins = modulePins{
	"github.com/Microsoft/go-winio": {"v0.6.2": true},
	"golang.org/x/tools":            {"v0.50.0": true},
	"example.com/modonly":           {"v1.0.0": false},
}

// vouchesRead is one read of a path below the module cache and whether a stat and an open of it are vouched.
type vouchesRead struct {
	relative     string
	stat, opened bool
}

// checkModuleCacheReads holds a reader that starts go to each of reads below its module cache, a stat and an open.
func checkModuleCacheReads(test *testing.T, reads []vouchesRead) {
	test.Helper()
	base := resolvedTemporary(test)
	child := &wholeTreeGo{root: filepath.Join(base, "go"), modules: filepath.Join(base, "modules"),
		cache: filepath.Join(base, "cache")}
	outside := wholeTreeOutside{temporary: filepath.Join(base, "binaries", "0123.test.tmp"), child: child,
		pins: vouchesPins}
	for _, read := range reads {
		absolute := filepath.Join(child.modules, filepath.FromSlash(read.relative))
		if got := outside.vouched(absolute, true) == ""; got != read.stat {
			test.Errorf("a stat of %s: vouched %t, want %t (%s)", read.relative, got, read.stat,
				outside.vouched(absolute, true))
		}
		if got := outside.vouched(absolute, false) == ""; got != read.opened {
			test.Errorf("an open of %s: vouched %t, want %t (%s)", read.relative, got, read.opened,
				outside.vouched(absolute, false))
		}
	}
}

// go's module lookup stats each directory on its way down to a module version (#1sj7d01: J-w1wrkq9's load stated
// github.com/!microsoft and golang.org/x). A stat of a directory strictly above a version whose whole source a pin
// holds, spelled as the cache escapes it, is vouched; an open of one lists it and is refused, and so is a stat of a
// directory that leads to no such version: no pin, a go.mod-only one, a name beside the way, or the unescaped spelling.
func TestAStatOnTheWayToAPinnedModuleIsVouched(test *testing.T) {
	test.Parallel()
	checkModuleCacheReads(test, []vouchesRead{
		{"github.com", true, false},
		{"github.com/!microsoft", true, false},
		{"golang.org", true, false},
		{"golang.org/x", true, false},
		{"golang.org/x/tools@v0.50.0/go.mod", true, true},
		{"github.com/microsoft", false, false},
		{"github.com/Microsoft", false, false},
		{"github.com/!microsoft/go-winio", false, false},
		{"github.com/dlclark", false, false},
		{"golang.org/x/tools", false, false},
		{"golang.org/x/sys", false, false},
		{"example.com", false, false},
		{"honnef.co", false, false},
	})
}

// The download cache is reached the same way (#1sj7d01): a stat of a directory strictly above
// `cache/download/<module>/@v`, for a module any pin names, a go.mod-only one among them, is vouched; an open of one
// is refused, and so is the `@v` listing itself, a stat leading to no pinned module, and the cache's other stores.
func TestAStatOnTheWayToAPinnedModulesDownloadsIsVouched(test *testing.T) {
	test.Parallel()
	checkModuleCacheReads(test, []vouchesRead{
		{"cache", true, false},
		{"cache/download", true, false},
		{"cache/download/github.com", true, false},
		{"cache/download/github.com/!microsoft", true, false},
		{"cache/download/github.com/!microsoft/go-winio", true, false},
		{"cache/download/example.com/modonly", true, false},
		{"cache/download/golang.org/x/tools/@v/v0.50.0.zip", true, true},
		{"cache/download/github.com/!microsoft/go-winio/@v", false, false},
		{"cache/download/golang.org/x/tools/@v/list", false, false},
		{"cache/download/github.com/microsoft", false, false},
		{"cache/download/github.com/dlclark", false, false},
		{"cache/download/example.com/elsewhere", false, false},
		{"cache/vcs", false, false},
	})
}

// go's workspace lookup from a fixture under the temporary root, and load's lister after it, try go.work in each
// directory above the root (#1sj7d01). An open or a stat of go.work strictly above the temporary root is vouched, for
// a reader that starts go and one that starts nothing, since the job's guard holds every such directory empty of one;
// go.mod there is refused, and so is a go.work beside the way.
func TestGoWorkAboveTheTemporaryRootIsVouchedAndNothingElse(test *testing.T) {
	test.Parallel()
	base := resolvedTemporary(test)
	temporary := filepath.Join(base, "binaries", "0123.test.tmp")
	child := &wholeTreeGo{root: filepath.Join(base, "go"), modules: filepath.Join(base, "modules"),
		cache: filepath.Join(base, "cache")}
	for _, outside := range []wholeTreeOutside{{temporary: temporary, child: child}, {temporary: temporary}} {
		for _, read := range []struct {
			path    string
			vouched bool
		}{
			{filepath.Join(base, "binaries", "go.work"), true},
			{filepath.Join(base, "go.work"), true},
			{"/go.work", true},
			{filepath.Join(base, "binaries", "go.mod"), false},
			{filepath.Join(base, "go.work.sum"), false},
			{filepath.Join(base, "binaries", "4567.test.tmp", "go.work"), false},
			{filepath.Join(base, "beside", "go.work"), false},
			{filepath.Join(base, "binaries", "go.work", "go.work"), false},
		} {
			for _, stat := range []bool{true, false} {
				if got := outside.vouched(read.path, stat) == ""; got != read.vouched {
					test.Errorf("a stat %t of %s, starting go %t: vouched %t, want %t (%s)", stat, read.path,
						outside.child != nil, got, read.vouched, outside.vouched(read.path, stat))
				}
			}
		}
	}
}

// A go.work in the binaries folder or above it would steer every go a reader starts from its temporary root, and the
// key would replay over it (#1sj7d01). So the job refuses, naming the path, before a reader is judged to replay or
// runs: with no pass kept, nothing runs apart and no wrapper is written; with one kept, nothing is skipped. Any entry
// at that name counts, a file, a directory, or a link whose target is gone.
func TestAGoWorkAboveTheReadersRefusesTheJob(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	plant := map[string]func(job *integrateJobRun) string{
		"a file": func(job *integrateJobRun) string {
			workspace := filepath.Join(job.scratch, "go.work")
			writeFixtureFile(test, workspace, "go 1.27\n\nuse .\n")
			return workspace
		},
		"a directory": func(job *integrateJobRun) string {
			workspace := filepath.Join(job.readers.wholeTreeBinaries(), "go.work")
			if makeError := os.MkdirAll(workspace, 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			return workspace
		},
		"a link whose target is gone": func(job *integrateJobRun) string {
			target, workspace := filepath.Join(job.scratch, "gone"), filepath.Join(job.scratch, "go.work")
			writeFixtureFile(test, target, "go 1.27\n")
			temporary_links.Make(test, target, workspace)
			if removeError := os.Remove(target); removeError != nil {
				test.Fatal(removeError)
			}
			return workspace
		},
	}
	refuses := func(stage string) {
		test.Helper()
		for name, planted := range plant {
			job := fixture.job(test)
			workspace := planted(job)
			kept, due, fallbacks, wholeTreeError := job.readers.plan(fixture.readers, fixture.packages(), nil,
				fixture.build)
			if wholeTreeError == nil || !strings.Contains(wholeTreeError.Error(), workspace) || len(due) != 0 ||
				kept != nil || fallbacks != nil || len(job.readers.taken) != 0 {
				test.Errorf("%s, %s as go.work above the readers: kept %q, ran %v apart, took %q, fell back on %v "+
					"(%v), want the job refused naming %s", stage, name, kept, due, job.readers.taken, fallbacks,
					wholeTreeError, workspace)
			}
			if _, statError := os.Stat(filepath.Join(job.scratch, wholeTreeWrapperName)); statError == nil {
				test.Errorf("%s, %s as go.work above the readers: the wrapper was written", stage, name)
			}
		}
	}
	refuses("with no pass kept")
	first := fixture.job(test)
	_, due, _, wholeTreeError := first.readers.plan(fixture.readers, fixture.packages(), nil, fixture.build)
	if wholeTreeError != nil || len(due) != 1 {
		test.Fatalf("with no go.work above it the first job ran %v apart (%v), want the corpus", due, wholeTreeError)
	}
	if proveError := first.proveWholeTree(fixture.readers, due,
		wholeTreeRunsRead{reads: fixture.walked(), ends: passedEnds(due)}); proveError != nil {
		test.Fatal(proveError)
	}
	first.readers.keepWholeTreePasses()
	refuses("with a pass kept")
}
