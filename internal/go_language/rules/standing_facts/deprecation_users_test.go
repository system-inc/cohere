package standing_facts_test

import (
	"testing"

	"honnef.co/go/tools/analysis/facts/deprecated"

	"github.com/system-inc/cohere/internal/go_language/fact_reach"
)

// An object whose deprecation the build can't read, as one it has no object of, takes out the body whose signature
// names it with the body that uses it (#wzrvyyh): SA1019 reads the deprecation of both.
func TestADeprecationTheBuildCannotReadTakesOutTheSignaturesUserToo(test *testing.T) {
	test.Parallel()
	found := loadFacts(test)
	caller, warm := found.place(test, "Caller"), found.place(test, "Warm")
	host := &fakeHost{
		standing: map[fact_reach.Place]bool{caller: true, warm: true},
		places:   []fact_reach.Place{caller, warm},
		deprecated: []fact_reach.PushedObject{{Object: "below.Absent", Identity: imported("below", "Absent"),
			Pushed: map[string]string{deprecated.Analyzer.Name: ""}}},
		users:      map[fact_reach.Object][]fact_reach.Place{"below.Absent": {caller}},
		signatures: map[fact_reach.Object][]fact_reach.Place{"below.Absent": {warm}},
	}
	result, _ := settle(test, found, host)
	requireRemoved(test, result,
		fact_reach.Removal{Place: caller, Object: "below.Absent", Reason: "unknown deprecation"},
		fact_reach.Removal{Place: warm, Object: "below.Absent", Reason: "unknown deprecation"})
	if result.PushedCompared != 1 || result.PushedNamed != 1 {
		test.Errorf("compared %d pushed facts and named %d, want one of each", result.PushedCompared,
			result.PushedNamed)
	}
}

// A function the build has none of has a deprecation it can't read either, so the body whose signature names the
// function leaves with the body that calls it.
func TestAFunctionTheBuildLacksTakesOutTheSignaturesUserToo(test *testing.T) {
	test.Parallel()
	found := loadFacts(test)
	caller, warm := found.place(test, "Caller"), found.place(test, "Warm")
	host := &fakeHost{
		standing:   map[fact_reach.Place]bool{caller: true, warm: true},
		places:     []fact_reach.Place{caller, warm},
		functions:  []fact_reach.Function{{Object: "below.Absent", Identity: imported("below", "Absent")}},
		users:      map[fact_reach.Object][]fact_reach.Place{"below.Absent": {caller}},
		signatures: map[fact_reach.Object][]fact_reach.Place{"below.Absent": {warm}},
	}
	result, _ := settle(test, found, host)
	requireRemoved(test, result,
		fact_reach.Removal{Place: caller, Object: "below.Absent", Reason: "unknown no-return"},
		fact_reach.Removal{Place: warm, Object: "below.Absent", Reason: "unknown no-return"})
}

// Any other fact that differs is one no rule reads of an object a signature names, so the body whose signature names
// it stands, and the body that uses it leaves: the host held stop, which never returns, as returning.
func TestAFactThatIsNoDeprecationLeavesTheSignaturesUserStanding(test *testing.T) {
	test.Parallel()
	found := loadFacts(test)
	caller, warm := found.place(test, "Caller"), found.place(test, "Warm")
	host := &fakeHost{
		standing: map[fact_reach.Place]bool{caller: true, warm: true},
		places:   []fact_reach.Place{caller, warm},
		functions: []fact_reach.Function{{Object: "facts.stop", Identity: found.identity("stop"),
			Pushed: map[string]string{deprecated.Analyzer.Name: ""}}},
		users:      map[fact_reach.Object][]fact_reach.Place{"facts.stop": {caller}},
		signatures: map[fact_reach.Object][]fact_reach.Place{"facts.stop": {warm}},
	}
	result, _ := settle(test, found, host)
	requireRemoved(test, result, fact_reach.Removal{Place: caller, Object: "facts.stop", Reason: "no-return"})
	if !result.Stands(warm.File, warm.Offset) {
		test.Error("the body whose signature names stop left for a fact no rule reads of it")
	}
}

// A declaration no identity names is compared by its place, so one at a place the build declares none at reads
// unknown, and its one user leaves.
func TestAnUnnamedDeclarationTheBuildLacksTakesItsBodyOut(test *testing.T) {
	test.Parallel()
	found := loadFacts(test)
	caller := found.place(test, "Caller")
	host := &fakeHost{
		standing: map[fact_reach.Place]bool{caller: true},
		places:   []fact_reach.Place{caller},
		unnamed:  []fact_reach.UnnamedDeclaration{{Object: "unnamed", Place: caller}},
		users:    map[fact_reach.Object][]fact_reach.Place{"unnamed": {caller}},
	}
	result, _ := settle(test, found, host)
	requireRemoved(test, result,
		fact_reach.Removal{Place: caller, Object: "unnamed", Reason: "unknown deprecation"})
}
