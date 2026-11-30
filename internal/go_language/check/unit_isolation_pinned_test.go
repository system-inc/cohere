package check

import (
	"go/ast"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/fact_resolver"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rule"
)

// pinnedFindings are the findings the pin keeps, each resting on a fact or an answer about a callee the variant stubs:
// Unreached's value is never used because halt never returns, Leaks drops its cancel function on a path that exists
// because proceed returns, Discards drops the result of double, which is pure, Starts starts stops as a goroutine,
// which stops the test, and Typed compares with nil the result of typed, which never returns a nil interface and is
// not trivial.
var pinnedFindings = map[string]string{
	rule.Namespace + "SA4006":     "Unreached",
	rule.Namespace + "lostcancel": "Leaks",
	rule.Namespace + "SA4017":     "Discards",
	rule.Namespace + "SA2002":     "Starts",
	rule.Namespace + "SA4023":     "Typed",
}

// storedPinnedFindings are the findings the pin through a store keeps: pinnedFindings', and Compares's SA4023, which
// rests on the nil-ness of typedNil, whose result is never a nil interface because missing's is not. SA4023
// reads typedNil's body too, to leave a trivial callee alone, so it is missing the variant stubs, never typedNil.
var storedPinnedFindings = func() map[string]string {
	findings := maps.Clone(pinnedFindings)
	findings[rule.Namespace+"SA4023"] = "Compares"
	return findings
}()

// pinnedRules are the isolated rules whose findings the pin keeps.
func pinnedRules(test *testing.T) []rule.Rule {
	test.Helper()
	return slices.DeleteFunc(isolatedRules(test), func(registered rule.Rule) bool {
		return pinnedFindings[registered.Name] == ""
	})
}

// pinnedRun is the pin's variant run: the findings in the units it kept, by unit, and every finding the whole package
// has there.
type pinnedRun struct {
	whole   map[string][]string
	variant map[string][]string
}

// runPinned loads the test's own fixture twice, runs the pinned rules whole and on a variant stubbing halt, proceed,
// double, stops and typed, and is what each found in the units the pin keeps. Faithful, the variant is the isolation
// test's own: each stub returns as ctrlflow reads it exactly when the whole run found its function returns, and every
// answer is the whole run's. Otherwise every stub is panic(0), and the variant computes its answers from the stubs.
func runPinned(test *testing.T, faithful bool) pinnedRun {
	test.Helper()
	fixture := gopathFixture(test, "unit_isolation", filepath.Join("testdata", "unit_isolation"))
	whole, wholeError := load.Packages(fixture.directory, fixture.patterns, fixture.environment, nil)
	fresh, freshError := load.Packages(fixture.directory, fixture.patterns, fixture.environment, nil)
	if wholeError != nil || freshError != nil || len(whole.Roots) != 1 || len(fresh.Roots) != 1 {
		test.Fatalf("loading the fixture: %v, %v", wholeError, freshError)
	}
	pinned := pinnedRules(test)
	answered := &answeredWhole{analyzed: map[*types.Package]*packages.Package{whole.Roots[0].Types: whole.Roots[0]},
		answers: map[heldAnswerKey][]byte{}}
	wholeRun, runError := runIsolated(pinned, whole.Roots, answered)
	if runError != nil {
		test.Fatal(runError)
	}
	units := functionUnits(whole.Roots[0])
	stubbed := slices.DeleteFunc(slices.Clone(units), func(unit functionUnit) bool {
		return unit.name != "halt" && unit.name != "proceed" && unit.name != "double" && unit.name != "stops" &&
			unit.name != "typed"
	})
	noReturn := wholeRun.noReturn
	var held fact_resolver.Held
	if faithful {
		answers := &answeredFromWhole{whole: answered.answers, variants: map[*types.Package]heldVariant{}}
		held = answers
		defer func() {
			for _, miss := range answers.misses {
				test.Errorf("an answer %s", miss)
			}
		}()
	} else {
		noReturn = map[unitAt]bool{}
		for _, file := range fresh.Roots[0].Syntax {
			for _, declaration := range file.Decls {
				if function, isFunction := declaration.(*ast.FuncDecl); isFunction {
					if named, isPlaced := positionAt(fresh.Roots[0].Fset, function.Name.Pos()); isPlaced {
						noReturn[named] = true
					}
				}
			}
		}
	}
	variant, variantError := variantOf(fresh.Roots[0], 0, stubbed, noReturn)
	if variantError != nil {
		test.Fatal(variantError)
	}
	if answers, isAnswers := held.(*answeredFromWhole); isAnswers {
		answers.variants[variant.Types] = heldVariant{fileSet: variant.Fset, originalIdentifier: whole.Roots[0].ID}
	}
	variantRun, variantError := runIsolated(pinned, []*packages.Package{variant}, held)
	if variantError != nil {
		test.Fatal(variantError)
	}
	inUnits := func(findings []isolationFinding) map[string][]string {
		found := map[string][]string{}
		for _, finding := range findings {
			if unit := unitNamed(units, finding.at); pinnedFindings[finding.rule] == unit {
				found[unit] = append(found[unit], findingLine(finding))
			}
		}
		return found
	}
	return pinnedRun{whole: inUnits(wholeRun.findings[whole.Roots[0]]), variant: inUnits(variantRun.findings[variant])}
}

// The pin (#h350vqr): a kept unit whose finding rests on a fact or answer about a callee the variant stubs keeps the
// finding, the fact or answer held at the whole run's. Unreached keeps SA4006 with halt, which never returns, stubbed;
// Leaks keeps both lostcancel findings with proceed, which returns, stubbed by a panic, which would not; Discards
// keeps SA4017 with double, which is pure, stubbed; Starts keeps SA2002 with stops, which stops the test, stubbed; and
// Typed keeps SA4023 with typed, which is not trivial, stubbed by a lone panic, which is. The control runs the same
// variant with every stub a bare panic(0) and answers computed from the stubs, and loses Leaks's, Discards's, Starts's
// and Typed's findings, so the pin holds something a naive stub breaks.
//
// For SA2002 this is the only proof that the finding itself rests on the answer. A rule that asks about a function the
// package declares and then reads that function's blocks whenever they happen to be built passes every test beside
// the rule, parity and each function judged alone among them, and is red only here, where the blocks built are the
// stub's. One that reads them without asking is red here too, and in the rule's own census of what it asked.
func TestAKeptUnitKeepsTheFindingThatRestsOnAStubbedCallee(test *testing.T) {
	test.Parallel()
	faithful := runPinned(test, true)
	for _, unit := range slices.Sorted(maps.Values(pinnedFindings)) {
		if len(faithful.whole[unit]) == 0 {
			test.Errorf("%s: the whole package finds nothing there, so the pin pins nothing", unit)
		}
		if !slices.Equal(faithful.variant[unit], faithful.whole[unit]) {
			test.Errorf("%s: the variant finds %q, the whole package %q", unit, faithful.variant[unit],
				faithful.whole[unit])
		}
	}
	naive := runPinned(test, false)
	for _, unit := range []string{"Leaks", "Discards", "Starts", "Typed"} {
		if slices.Equal(naive.variant[unit], naive.whole[unit]) {
			test.Errorf("%s: with bare stubs and answers computed from them the variant still finds %q, so the pin "+
				"holds nothing a naive stub breaks", unit, naive.variant[unit])
		}
	}
	// Through a store (#k7k3wwc): the host's run writes its entries, and the variant's resolver is handed the placed
	// hand made of them, every function standing, rather than a test's hand, so every pinned unit keeps its finding,
	// Compares's SA4023 too, which rests on the nil-ness of typedNil, kept, which rests on missing's, stubbed. The
	// stubs return as the whole run read each function either way; without the hand, the answers computed from the
	// stubs lose Discards's and Compares's findings.
	handed := runPinnedFromStore(test, true)
	for _, unit := range slices.Sorted(maps.Values(storedPinnedFindings)) {
		if len(handed.whole[unit]) == 0 {
			test.Errorf("%s, through a store: the whole package finds nothing there, so the pin pins nothing", unit)
		}
		if !slices.Equal(handed.variant[unit], handed.whole[unit]) {
			test.Errorf("%s, through a store: the variant handed the host's answers finds %q, the whole package %q",
				unit, handed.variant[unit], handed.whole[unit])
		}
	}
	unhanded := runPinnedFromStore(test, false)
	for _, unit := range []string{"Discards", "Compares"} {
		if slices.Equal(unhanded.variant[unit], unhanded.whole[unit]) {
			test.Errorf("%s, through a store: with no hand the variant still finds %q, so the hand holds nothing "+
				"the stubs break", unit, unhanded.variant[unit])
		}
	}
}

// runPinnedFromStore is runPinned through a store: the fixture, written as a module of the test's own, is checked by
// a host's run with a store, keeping its entries for builds, and then by a variant stubbing halt, proceed, double and
// missing, each stub returning as the whole run read its function, whose resolver is handed, when handed, the placed
// hand made of the host's kept entry of the package, the same answers the store's entry holds, with every function
// standing, and no hand otherwise. The rules are the pinned ones, SA4023 among them.
func runPinnedFromStore(test *testing.T, handed bool) pinnedRun {
	test.Helper()
	source := filepath.Join("testdata", "unit_isolation", "src", "calls")
	entries, readError := os.ReadDir(source)
	if readError != nil {
		test.Fatal(readError)
	}
	files := map[string]string{"go.mod": "module example.com/calls\n\ngo 1.24\n"}
	for _, entry := range entries {
		contents, contentsError := os.ReadFile(filepath.Join(source, entry.Name()))
		if contentsError != nil {
			test.Fatal(contentsError)
		}
		files[entry.Name()] = string(contents)
	}
	root := test.TempDir()
	writeFiles(test, root, files)
	pinned := pinnedRules(test)
	caching := cachingAt(test.TempDir(), pinned)
	hostResult, hostSession := hostSessionWith(test, root, caching, pinned, nil)
	whole, wholeError := load.Packages(root, []string{"./..."}, []string{"GOWORK=off"}, nil)
	fresh, freshError := load.Packages(root, []string{"./..."}, []string{"GOWORK=off"}, nil)
	if wholeError != nil || freshError != nil || len(whole.Roots) != 1 || len(fresh.Roots) != 1 {
		test.Fatalf("loading the module: %v, %v", wholeError, freshError)
	}
	placed, kept := hostResult.Host.placedOf(whole.Roots[0].ID)
	stored, isStored := storedPlacedAt(caching.Store, sessionKey(test, hostSession, whole.Roots[0].PkgPath))
	if !kept || !isStored || len(placed) == 0 || !reflect.DeepEqual(placed, stored) {
		test.Fatalf("want the host's kept entry and its stored one to hold the same placed answers, got %d kept "+
			"(%t) and %d stored (%t)", len(placed), kept, len(stored), isStored)
	}
	wholeRun, runError := runIsolated(pinned, whole.Roots, nil)
	if runError != nil {
		test.Fatal(runError)
	}
	units := functionUnits(whole.Roots[0])
	stubbed := slices.DeleteFunc(slices.Clone(units), func(unit functionUnit) bool {
		return !slices.Contains([]string{"halt", "proceed", "double", "missing"}, unit.name)
	})
	variant, variantError := variantOf(fresh.Roots[0], 0, stubbed, wholeRun.noReturn)
	if variantError != nil {
		test.Fatal(variantError)
	}
	var held fact_resolver.Held
	if handed {
		hand := newPlacedHand()
		hand.hold(variant, placed, func(fact_resolver.Place) bool { return true }, diskDigests(test))
		held = hand
	}
	variantRun, variantError := runIsolated(pinned, []*packages.Package{variant}, held)
	if variantError != nil {
		test.Fatal(variantError)
	}
	inUnits := func(findings []isolationFinding) map[string][]string {
		found := map[string][]string{}
		for _, finding := range findings {
			if unit := unitNamed(units, finding.at); storedPinnedFindings[finding.rule] == unit {
				found[unit] = append(found[unit], findingLine(finding))
			}
		}
		return found
	}
	return pinnedRun{whole: inUnits(wholeRun.findings[whole.Roots[0]]), variant: inUnits(variantRun.findings[variant])}
}
