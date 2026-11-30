package go_language

import (
	"go/token"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/check"
	"github.com/system-inc/cohere/internal/go_language/fact_reach"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules"
	"github.com/system-inc/cohere/internal/go_language/rules/standing_facts"
)

// unsettledResults are what standing_facts can hand a package's standing answer where it settled nothing standing
// there: no result, one of another type, one that lints the package whole, and one whose settlement left nothing
// standing. Only read, so tests running at once may share it.
var unsettledResults = []struct {
	name  string
	after any
}{
	{"no result", nil},
	{"a result of another type", "settled"},
	{"a package linted whole", &standing_facts.Result{}},
	{"a settlement with nothing standing", &standing_facts.Result{Partial: true,
		Settlement: &fact_reach.Settlement{Standing: map[fact_reach.Place]bool{}}}},
}

// A build's standing bodies answer nothing for a package whose standing_facts result settled nothing: no result, one of
// another type, one that lints the package whole, and one whose settlement left nothing standing. A settled result is
// kept for its package, and the build's judgment reads it there alone, by the file a `//line` directive names at the
// offset as parsed, as the facts' reach keys a body: the parsed file's name at the same offset does not stand, and
// neither does another package's body at the same place.
func TestABuildsStandingBodiesReadEachPackagesSettledResult(test *testing.T) {
	test.Parallel()

	directed := fact_reach.Place{File: "/project/directed.rl", Offset: 40}
	for _, each := range unsettledResults {
		standing := &buildStanding{settled: map[string]*standing_facts.Result{}}
		if answered := standing.bodiesOf("example.com/p", each.after); answered != nil ||
			len(standing.settled) != 0 {
			test.Errorf("%s: the build answered %v and kept %v, want nothing", each.name, answered,
				standing.settled)
		}
	}

	standing := &buildStanding{settled: map[string]*standing_facts.Result{}}
	settled := &standing_facts.Result{Partial: true,
		Settlement: &fact_reach.Settlement{Standing: map[fact_reach.Place]bool{directed: true}}}
	// The build's host kept nothing here, so the take answers nil, but the package's result is kept all the same.
	standing.bodiesOf("example.com/p", settled)
	if standing.settled["example.com/p"] != settled {
		test.Fatalf("the build kept %v, want the package's settled result", standing.settled)
	}
	for _, each := range []struct {
		packageIdentifier string
		filename          string
		offset            int
		stands            bool
	}{
		{"example.com/p", directed.File, directed.Offset, true},
		{"example.com/p", "/project/planted.go", directed.Offset, false},
		{"example.com/p", directed.File, directed.Offset + 1, false},
		{"example.com/q", directed.File, directed.Offset, false},
	} {
		if stands := standing.stands(each.packageIdentifier, each.filename, each.offset); stands != each.stands {
			test.Errorf("%s's %s at %d stands %t, want %t", each.packageIdentifier, each.filename, each.offset,
				stands, each.stands)
		}
	}
	if bodies, findings := (*buildStanding)(nil).counts(); bodies != 0 || findings != 0 {
		test.Errorf("a build with no standing bodies counted %d bodies and %d findings, want none", bodies, findings)
	}
}

// A reload of a package whose result settles nothing takes none of the host's standing bodies, though an earlier load
// of the same build settled a body standing there and the host kept the package: the build's standing bodies live
// through its reloads, and still hold that earlier result, which a view of the host's would read as what stands now,
// so a rule on the reload would take the host's findings in a body it was owed its own of. The first load, partial,
// takes the host's view and its body stands, which shows the host kept the package and a view would be handed.
func TestAReloadThatSettlesNothingTakesNoneOfTheHostsStandingBodies(test *testing.T) {
	test.Parallel()

	host, identifier := keptStandingHost(test)
	directed := fact_reach.Place{File: "/project/directed.rl", Offset: 40}
	settled := &standing_facts.Result{Partial: true,
		Settlement: &fact_reach.Settlement{Standing: map[fact_reach.Place]bool{directed: true}}}
	for _, each := range unsettledResults {
		standing := newBuildStanding(host, nil, nil)
		first := standing.bodiesOf(identifier, settled)
		if first == nil || !first.Stands(directed.File, directed.Offset) {
			test.Fatalf("%s: the first load's view is %v, want the host's with its settled body standing", each.name,
				first)
		}
		if reloaded := standing.bodiesOf(identifier, each.after); reloaded != nil {
			test.Errorf("%s: the reload took the host's view, where the earlier load's body stands %t, want nothing",
				each.name, reloaded.Stands(directed.File, directed.Offset))
		}
	}
}

// A timed run keeps nothing of the host's for its builds, since it reads and writes no cache (cacheSession), so with
// the standing bodies' switch on, on the census path, its builds have no standing bodies (newBuildStanding). The host's
// side for the facts' reach is made all the same, so windows's passes are handed a side with bodies standing and
// settle it, which is what would ask a build's standing bodies for the package. With none to ask, windows checks every
// body as with the switch off: it hears PlantedKept's literal as the host does, and neither crashes nor counts a body
// standing.
func TestATimedRunsBuildsHaveNoStandingBodies(test *testing.T) {
	test.Parallel()

	heard := &heardLiterals{heard: map[string]int{}, inFile: map[*token.File]int{}}
	pipeline, _, _ := runOverRegistered(test, copyFixture(test, standingBodiesFixture), exitFindings,
		append(rules.All(), standingProbe(heard)), func(pipeline *pipeline) {
			pipeline.bodyReachCensus = filepath.Join(test.TempDir(), "reach.txt")
			pipeline.standingBodies = true
			pipeline.plantedInputs = map[string]rules.Declared{standingProbeName: {Inputs: rules.InputsPerUnit}}
		}, "--timing", "--no-fix", "--build-dependence")
	if len(pipeline.buildRuns) != 2 || !pipeline.standingConfined[standingProbeName] {
		test.Fatalf("want the host's build and windows's with the probe confined, got %d runs and %v confined",
			len(pipeline.buildRuns), pipeline.standingConfined)
	}
	windows := pipeline.buildRuns[1]
	if windows.result == nil {
		test.Fatal("windows's build has no result")
	}
	handedStanding := false
	for _, side := range windows.factHosts {
		standingSet, partial := side.Standing()
		handedStanding = handedStanding || (partial && len(standingSet) > 0)
	}
	if !handedStanding || len(windows.result.Crashes) > 0 || windows.standingDeclarations != 0 {
		test.Errorf("windows was handed a side with bodies standing %t, crashed %+v and took %d standing "+
			"declarations, want a side handed, no crash and none taken", handedStanding, windows.result.Crashes,
			windows.standingDeclarations)
	}
	heard.lock.Lock()
	defer heard.lock.Unlock()
	if kept := heard.heard[`"planted kept"`]; kept != 2 {
		test.Errorf("the builds heard PlantedKept's literal %d times, want once in the host's and once in windows's",
			kept)
	}
}

// keptStandingHost is the host's run over a copy of the standing-bodies fixture with the standing probe, keeping its
// packages for the builds as cohere-go's host does with no store, and its one root package's identifier, which the run
// kept. The run is released once the test ends.
func keptStandingHost(test *testing.T) (*check.HostRun, string) {
	test.Helper()
	enabled := []rule.Rule{standingProbe(&heardLiterals{heard: map[string]int{}, inFile: map[*token.File]int{}})}
	session := check.NewCacheSession(&check.Caching{}, enabled)
	session.KeepForBuilds()
	loaded, loadError := load.PackagesCached(copyFixture(test, standingBodiesFixture), []string{"./..."},
		[]string{"GOWORK=off"}, nil, load.Caching{Restorer: session, RecordReads: load.EveryPackage})
	if loadError != nil || len(loaded.Diagnostics) > 0 || len(loaded.Roots) != 1 {
		test.Fatalf("loading the host's build: %v %+v, want one root package", loadError, loaded.Diagnostics)
	}
	result, runError := check.Run(loaded.Packages, enabled, check.Options{Cache: session, Withheld: loaded.Withheld,
		Bodiless: loaded.Bodiless, Reads: loaded.Reads, WalkSlots: loaded.WalkSlots, KeepForBuilds: true})
	if runError != nil || len(result.Crashes) > 0 || result.Host == nil {
		test.Fatalf("running the host's build: %v %+v, kept %v", runError, result.Crashes, result.Host)
	}
	result.ReadWalks.Wait()
	test.Cleanup(result.Host.Release)
	return result.Host, loaded.Roots[0].ID
}
