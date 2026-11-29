package go_language

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rules"
)

// packageListing is how the run's account names go list's listing of a load's packages (load.Children), the one go
// command a load on a vendored workspace runs, once for its patterns and once for what only its tests import.
const packageListing = "go list -e -deps"

// listingsOf counts the listings of packages among named, go commands as the run's account names them.
func listingsOf(named []string) int {
	count := 0
	for _, each := range named {
		if each == packageListing {
			count++
		}
	}
	return count
}

// A run under `--no-fix` over a vendored module, whose lister state fails, so every load lists by go list, starts
// every build's go list in the early batch, before the host's first load (#6tj6hxk), with the findings cache off and
// on: none of them is started after the load began, which the lint record would count and name, as it named each a
// build listed in its load before.
func TestAVendoredRunStartsNoGoCommandAfterItsFirstLoad(test *testing.T) {
	test.Parallel()
	for _, mode := range [][]string{{"--no-cache"}, nil} {
		root := copyFixture(test, filepath.Join("testdata", "vendored-builds"))
		pipeline, stream := runOverWith(test, root, exitClean, append([]string{"--no-fix"}, mode...)...)
		if len(pipeline.buildRuns) != 2 {
			test.Fatalf("the run %q checked %d builds, want the host's and one extra", mode, len(pipeline.buildRuns))
		}
		lint := lintRecordOf(test, stream)
		test.Logf("the run %q: childProcessesAfterLoad %d, childProcessesAfterLoadNamed %q", mode,
			lint.ChildProcessesAfterLoad, lint.ChildProcessesAfterLoadNamed)
		if lint.ChildProcessesAfterLoad != 0 || len(lint.ChildProcessesAfterLoadNamed) != 0 {
			test.Errorf("the run %q started %d go commands after its first load began, want 0: %s", mode,
				lint.ChildProcessesAfterLoad, strings.Join(lint.ChildProcessesAfterLoadNamed, "; "))
		}
	}
}

// A run that fixes reads the disk only after gofmt has written it, so on the same vendored module every load lists by
// go list in the load, as it always has, and the lint record names each listing as started after the first load began
// (#6tj6hxk): two a build, its packages and then what only its tests import.
func TestAFixingVendoredRunListsInItsLoads(test *testing.T) {
	test.Parallel()
	pipeline, stream := runOver(test, copyFixture(test, filepath.Join("testdata", "vendored-builds")), exitClean)
	lint := lintRecordOf(test, stream)
	if late := listingsOf(lint.ChildProcessesAfterLoadNamed); late != 2*len(pipeline.buildRuns) {
		test.Errorf("the run listed by go list %d times after its first load began, want two a build, %d: %s", late,
			2*len(pipeline.buildRuns), strings.Join(lint.ChildProcessesAfterLoadNamed, "; "))
	}
}

// A run under `--no-fix` over the vendored module, with the findings cache warm, starts no go list of its packages at
// all (#6tj6hxk): each build's listing is kept from the run before, which its load reads, so the early batch, which
// reads the same store under the same key, starts none whose answer is kept already, and nothing is started late.
func TestAWarmVendoredRunStartsNoListing(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, filepath.Join("testdata", "vendored-builds"))
	listings, stop := load.WatchPackageListings(root)
	defer stop()
	cold, _ := runOverWith(test, root, exitClean, "--no-fix")
	if listed := listings.Load(); listed != int64(2*len(cold.buildRuns)) {
		test.Fatalf("the cold run listed by go list %d times, want two a build, %d", listed, 2*len(cold.buildRuns))
	}
	listings.Store(0)
	_, stream := runOverWith(test, root, exitClean, "--no-fix")
	if listed := listings.Load(); listed != 0 {
		test.Errorf("the warm run listed by go list %d times, want 0", listed)
	}
	if lint := lintRecordOf(test, stream); lint.ChildProcessesAfterLoad != 0 {
		test.Errorf("the warm run started %d go commands after its first load began, want 0: %s",
			lint.ChildProcessesAfterLoad, strings.Join(lint.ChildProcessesAfterLoadNamed, "; "))
	}
}

// A run under `--no-fix --no-cache` over the vendored module and a system cache a run before it warmed keeps its extra
// build's build context, so the build would be one predicted to fork nothing after its go env, whose wait the first
// load ends once that go env has started (#sfjj2rh). Its build list is the host's, which fails, so it lists by go list
// in the early batch, and is predicted to fork after, waited out whole for that (#6tj6hxk): the run starts nothing
// after its first load began, where a build let go at its go env would list after it, when its go list lost the race
// to the first load.
func TestAVendoredRunOverAWarmSystemCacheStartsNothingLate(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, filepath.Join("testdata", "vendored-builds"))
	systemCacheRoot := test.TempDir()
	contexts, stop := load.WatchBuildContexts(root)
	defer stop()
	run := func() (*pipeline, string) {
		test.Helper()
		arguments := []string{"--contract", fmt.Sprint(contract.Version), "--root", root, "--no-cache", "--no-fix"}
		request, parseError := parseInvocation(arguments)
		if parseError != nil {
			test.Fatal(parseError)
		}
		request.standardLibrary.systemCacheRoot = systemCacheRoot
		pipeline, standardOutput, standardError, exitCode := runOverRequest(test, request, rules.All(), nil)
		if exitCode != exitClean {
			test.Fatalf("the run exited %d, want %d:\n%s\n%s", exitCode, exitClean, standardOutput, standardError)
		}
		if len(pipeline.buildRuns) != 2 {
			test.Fatalf("the run checked %d builds, want the host's and one extra", len(pipeline.buildRuns))
		}
		return pipeline, normalize(standardOutput, root)
	}
	run()
	contexts.Store(0)
	pipeline, warm := run()
	if ran := contexts.Load(); ran != 0 {
		test.Fatalf("the run over a warm system cache ran %d build contexts, want none", ran)
	}
	for name, build := range pipeline.buildGoEnvironments {
		if build.answer(); build.forksNothingAfter {
			test.Errorf("the %s build was predicted to fork nothing after its go env, though its go list follows it",
				name)
		}
	}
	if lint := lintRecordOf(test, warm); lint.ChildProcessesAfterLoad != 0 {
		test.Errorf("the warm run started %d go commands after its first load began, want 0: %s",
			lint.ChildProcessesAfterLoad, strings.Join(lint.ChildProcessesAfterLoadNamed, "; "))
	}
}
