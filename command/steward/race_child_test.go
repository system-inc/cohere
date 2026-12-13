package main

import (
	"fmt"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// childOnlyRefusals is every way entry's childOnly records fail the package at directory, whose sites and their
// digests are sites and digests (readConcurrencySites): a record with no reason, of a site the code no longer holds or
// whose code moved, of a site that runs as the package starts, in its test binary too, of one in a function the gate's
// -race build doesn't compile, and of one a top-level test reaches through the package's calls, named with one way it
// does, or the package's main doesn't. Its graph is the package's packageCallGraph, the one the guard that no parallel
// test reaches the streams reads, typed only when a record asks.
func childOnlyRefusals(test *testing.T, entry raceEntry, directory string, sites []string,
	digests map[string]string) []string {
	test.Helper()
	refusals := []string{}
	if len(entry.kept.childOnly) == 0 {
		return refusals
	}
	graph := packageCallGraphOf(test, directory, packageWideStreamsPath)
	for _, record := range entry.kept.childOnly {
		if strings.TrimSpace(record.reason) == "" {
			refusals = append(refusals, fmt.Sprintf("it records %s as reached only by a child with no reason",
				record.site))
		}
		if !slices.Contains(sites, record.site) {
			refusals = append(refusals, fmt.Sprintf("it records %s as reached only by a child, which the package's "+
				"code no longer holds", record.site))
			continue
		}
		if record.digest != digests[record.site] {
			refusals = append(refusals, fmt.Sprintf("its code at %s is not the code it was recorded at as reached "+
				"only by a child (digest %q, now %q): read again whether a test reaches it", record.site,
				record.digest, digests[record.site]))
		}
		// A site's key is `<file>:<function>#<ordinal>` (concurrencySites).
		function := record.site[:strings.LastIndex(record.site, "#")]
		_, owner, _ := strings.Cut(function, ":")
		if owner == "package" || owner == "init" {
			refusals = append(refusals, fmt.Sprintf("it records %s as reached only by a child, and it runs as the "+
				"package starts, in its test binary too", record.site))
			continue
		}
		enclosing, compiled := graph.declared[function]
		if !compiled {
			refusals = append(refusals, fmt.Sprintf("it records %s as reached only by a child, and the gate's -race "+
				"build compiles no %s", record.site, function))
			continue
		}
		reachesSite := func(candidate *types.Func) bool { return candidate == enclosing }
		for _, name := range slices.Sorted(maps.Keys(graph.tests)) {
			if path := shortestPath([]*types.Func{graph.tests[name]}, graph.calls, reachesSite); path != nil {
				refusals = append(refusals, fmt.Sprintf("it records %s as reached only by a child, and %s reaches it: "+
					"%s", record.site, name, strings.Join(pathNames(path), " -> ")))
				break
			}
		}
		if graph.main == nil || shortestPath([]*types.Func{graph.main}, graph.calls, reachesSite) == nil {
			refusals = append(refusals, fmt.Sprintf("it records %s as reached only by a child, and the package's "+
				"main doesn't reach it through the package's calls", record.site))
		}
	}
	return refusals
}

// A site only the package's main reaches is recorded rather than claimed, and the record is refused when a test
// reaches the site, one only linux/amd64 compiles too, naming how, when main doesn't, when the site runs as the package
// starts, in init or a package variable, when the gate's -race build doesn't compile its function, when it is also
// claimed, gone, moved or left with no reason, and a site with neither claims nor a record still reads red. The
// race_sites fixture has no main, so this reads a fixture of its own.
func TestANarrowedRaceRunIsRefusedForEachChildOnlySiteItGetsWrong(test *testing.T) {
	test.Parallel()
	directory := "command/steward/testdata/race_child"
	// Each site's digest as its code reads now, so the whole list is one its records were made at.
	_, digests, digestsError := readConcurrencySites(filepath.Join("..", "..", directory))
	if digestsError != nil {
		test.Fatal(digestsError)
	}
	claimedTwice := func(site string) raceSite {
		return raceSite{site: site, digest: digests[site], claims: []raceClaim{{test: "TestShares", width: 2},
			{test: "TestSharesToo", width: 2}}}
	}
	childOnly := func(site string) raceChildSite {
		return raceChildSite{site: site, digest: digests[site], reason: "reached only in a child built without -race"}
	}
	whole := func() *raceKept {
		return &raceKept{
			census: "J-0000000",
			sites: []raceSite{claimedTwice("child.go:shared#1"), claimedTwice("child.go:unreached#1"),
				claimedTwice("child.go:init#1"), claimedTwice("child.go:package#1"),
				claimedTwice("child_norace.go:quiet#1"), claimedTwice("child.go:relay#1")},
			childOnly: []raceChildSite{childOnly("child.go:serve#1")},
		}
	}
	// recordedInstead takes site's claims out of entry's list and records it as reached only by a child.
	recordedInstead := func(entry *raceEntry, site string) {
		entry.kept.sites = slices.DeleteFunc(entry.kept.sites, func(claimed raceSite) bool {
			return claimed.site == site
		})
		entry.kept.childOnly = append(entry.kept.childOnly, childOnly(site))
	}
	for name, change := range map[string]struct {
		change  func(entry *raceEntry)
		refusal string
	}{
		"whole": {func(*raceEntry) { /* The whole list, unchanged, which nothing refuses. */ }, ""},
		"a child-only site a test reaches": {func(entry *raceEntry) {
			recordedInstead(entry, "child.go:shared#1")
		}, "it records child.go:shared#1 as reached only by a child, and TestShares reaches it: TestShares -> shared"},
		"a child-only site a test only linux/amd64 compiles reaches": {func(entry *raceEntry) {
			recordedInstead(entry, "child.go:relay#1")
		}, "it records child.go:relay#1 as reached only by a child, and TestRelaysOnLinux reaches it: " +
			"TestRelaysOnLinux -> relay"},
		"a child-only site main doesn't reach": {func(entry *raceEntry) {
			recordedInstead(entry, "child.go:unreached#1")
		}, "it records child.go:unreached#1 as reached only by a child, and the package's main doesn't reach it"},
		"a child-only site in init": {func(entry *raceEntry) {
			recordedInstead(entry, "child.go:init#1")
		}, "it records child.go:init#1 as reached only by a child, and it runs as the package starts"},
		"a child-only site in a package variable": {func(entry *raceEntry) {
			recordedInstead(entry, "child.go:package#1")
		}, "it records child.go:package#1 as reached only by a child, and it runs as the package starts"},
		"a child-only site the race build doesn't compile": {func(entry *raceEntry) {
			recordedInstead(entry, "child_norace.go:quiet#1")
		}, "it records child_norace.go:quiet#1 as reached only by a child, and the gate's -race build compiles no " +
			"child_norace.go:quiet"},
		"a site both claimed and recorded": {func(entry *raceEntry) {
			entry.kept.childOnly = append(entry.kept.childOnly, childOnly("child.go:shared#1"))
		}, "it both claims child.go:shared#1 and records it as reached only by a child"},
		"a stale child-only site": {func(entry *raceEntry) {
			entry.kept.childOnly = append(entry.kept.childOnly, childOnly("child.go:gone#1"))
		}, "it records child.go:gone#1 as reached only by a child, which the package's code no longer holds"},
		"a child-only site whose code moved": {func(entry *raceEntry) {
			entry.kept.childOnly[0].digest = "00000000"
		}, "its code at child.go:serve#1 is not the code it was recorded at"},
		"a child-only site with no reason": {func(entry *raceEntry) {
			entry.kept.childOnly[0].reason = ""
		}, "it records child.go:serve#1 as reached only by a child with no reason"},
		"a site neither claimed nor recorded": {func(entry *raceEntry) { entry.kept.childOnly = nil },
			"its code starts goroutines at child.go:serve#1, which no kept test claims"},
	} {
		entry := raceEntry{directory: directory, kept: whole()}
		change.change(&entry)
		refusals := strings.Join(narrowedRaceRunRefusals(test, entry, filepath.Join("..", "..")), "; ")
		if (change.refusal == "") != (refusals == "") || !strings.Contains(refusals, change.refusal) {
			test.Errorf("%s: the list is refused as %q, want %q", name, refusals, change.refusal)
		}
	}
}
