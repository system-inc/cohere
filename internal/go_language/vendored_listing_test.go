package go_language

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

// addedFile is a Go file of the vendored fixture's root package that its first run's description never read, with an
// else after a return, so a run whose listing holds it finds it.
const addedFile = "package vendored\n\n// Sign is + for a number above zero and - for any other.\n" +
	"func Sign(number int) string {\n\tif number > 0 {\n\t\treturn \"+\"\n\t} else {\n\t\treturn \"-\"\n\t}\n}\n"

// A Go file added to the vendored module's root package after the early batch listed it, as the run's first load
// begins, moves what that listing was read from, so every load lists by go list of its own, after its first load
// began, two a build, as main's loads do (#6tj6hxk). The run's listing holds the file, which its census, taken before,
// never counted, so the run says it checked none of it and is incomplete. The listing each load keeps holds the file
// too, so the next run, over the same store, finds the file's else after a return; a run that took the batch's bytes
// would keep a listing without the file under a fingerprint with it, and the next run would replay it and find
// nothing.
func TestAFileAddedAfterTheEarlyBatchIsListedAndKept(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, filepath.Join("testdata", "vendored-builds"))
	added := filepath.Join(root, "added.go")
	addAsTheLoadBegins := func(pipeline *pipeline) {
		var once sync.Once
		pipeline.watchPrelude = func(step preludeStep) {
			if step != preludeLoadBegan {
				return
			}
			once.Do(func() {
				if writeError := os.WriteFile(added, []byte(addedFile), 0o644); writeError != nil {
					test.Error(writeError)
				}
			})
		}
	}
	first, firstStream, firstError, firstExit := runOverExiting(test, root, rules.All(), addAsTheLoadBegins,
		"--no-fix")
	if firstExit != exitFindings {
		// Errorf, so a run that took the stale bytes goes on to show the next run replaying them.
		test.Errorf("the first run exited %d, want %d, incomplete:\n%s\n%s", firstExit, exitFindings, firstStream,
			firstError)
	}
	if len(first.censusMissed) != 1 || first.censusMissed[0].File != added {
		test.Errorf("the first run's load reached %v outside its census, want %s alone", first.censusMissed, added)
	}
	named := lintRecordOf(test, normalize(firstStream, root)).ChildProcessesAfterLoadNamed
	if late := listingsOf(named); late != 2*len(first.buildRuns) {
		test.Errorf("the first run listed by go list %d times after its first load began, want two a build, %d: %s",
			late, 2*len(first.buildRuns), strings.Join(named, "; "))
	}
	_, nextStream := runOverWith(test, root, exitFindings, "--no-fix")
	found := false
	for _, line := range findingLines(nextStream) {
		found = found || strings.Contains(line, "added.go")
	}
	if !found {
		test.Errorf("the next run found nothing in added.go, so its listing lacks the file:\n%s",
			strings.Join(findingLines(nextStream), ""))
	}
}

// A run under `--no-fix` narrowed to a path starts no go list over a vendored module whose listing an earlier run kept,
// as a whole run starts none (#6tj6hxk, #q6fbag4): the early batch reads the kept listing before it starts one, though
// such a run reads none of the listing's folders early.
func TestANarrowedVendoredRunWithItsListingKeptStartsNoGoList(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, filepath.Join("testdata", "vendored-builds"))
	listings, stop := load.WatchPackageListings(root)
	defer stop()
	narrowed := filepath.Join(root, "vendored.go")
	runOverWith(test, root, exitClean, "--no-fix", narrowed)
	if listed := listings.Load(); listed == 0 {
		test.Fatal("the first run listed nothing by go list, so this proves nothing of the second")
	}
	listings.Store(0)
	runOverWith(test, root, exitClean, "--no-fix", narrowed)
	if listed := listings.Load(); listed != 0 {
		test.Errorf("the second run listed by go list %d times, want none", listed)
	}
}

// A Go file added as a run's first load begins, once its folders were read for the listing an earlier run kept, is
// found by the next run (#q6fbag4), whether the run it was added under tells of it or not: in process, and where go
// list lists. That run may answer of the tree as it read it, and the driver records none whose folders moved since it
// began.
func TestAFileAddedOnceTheFoldersAreReadIsFoundByTheNextRun(test *testing.T) {
	test.Parallel()
	vendored := func(test *testing.T) string {
		test.Helper()
		return copyFixture(test, filepath.Join("testdata", "vendored-builds"))
	}
	for name, each := range map[string]struct {
		module   func(test *testing.T) string
		file     string
		contents string
	}{
		"in process": {fingerprintsModule, "first/added.go", strings.Replace(addedFile, "vendored", "first", 1)},
		"go list":    {vendored, "added.go", addedFile},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := each.module(test)
			file := filepath.Join(root, filepath.FromSlash(each.file))
			runOverExiting(test, root, rules.All(), nil, "--no-fix")
			wasAdded := false
			runOverExiting(test, root, rules.All(), func(pipeline *pipeline) {
				pipeline.watchPrelude = func(step preludeStep) {
					if step != preludeLoadBegan || wasAdded {
						return
					}
					wasAdded = true
					// Every folder of the kept listing is read by now, none of them with the file in it.
					pipeline.described.awaitStarted()
					if writeError := os.WriteFile(file, []byte(each.contents), 0o644); writeError != nil {
						test.Error(writeError)
					}
				}
			}, "--no-fix")
			if !wasAdded {
				test.Fatal("no load began, so nothing was added")
			}
			_, nextStream, _, _ := runOverExiting(test, root, rules.All(), nil, "--no-fix")
			if !strings.Contains(strings.Join(findingLines(nextStream), ""), "added.go") {
				test.Errorf("the next run found nothing in %s:\n%s", file, nextStream)
			}
		})
	}
}

// A run under `--no-fix` over a module whose lister state answers, whose loads list in process, starts no go list of
// its packages at all, early or late (#6tj6hxk): the early batch lists only an answer whose lister state failed, so a
// tree that vendors nothing pays for no go list it would never read.
func TestANonVendoredRunStartsNoEarlyListing(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, filepath.Join("testdata", "other-builds"))
	listings, stop := load.WatchPackageListings(root)
	defer stop()
	pipeline, stream := runOver(test, root, exitFindings, "--no-fix")
	if len(pipeline.buildRuns) != 3 {
		test.Fatalf("the run checked %d builds, want the host's and two extra", len(pipeline.buildRuns))
	}
	if listed := listings.Load(); listed != 0 {
		test.Errorf("the run listed by go list %d times, want none", listed)
	}
	if lint := lintRecordOf(test, stream); lint.ChildProcessesAfterLoad != 0 {
		test.Errorf("the run started %d go commands after its first load began, want 0: %s",
			lint.ChildProcessesAfterLoad, strings.Join(lint.ChildProcessesAfterLoadNamed, "; "))
	}
}
