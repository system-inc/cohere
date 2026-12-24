package flow

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// TestAPairIsJudgedAtEveryMeetingAndGoneIntoOnce: the judge is asked of a pair wherever the walk meets it, and the
// pair's own parts are walked the first time alone, so a type that holds itself ends at its first turn, long before
// maximumDepth.
func TestAPairIsJudgedAtEveryMeetingAndGoneIntoOnce(test *testing.T) {
	test.Parallel()
	const declarations = `interface Ring<N> { readonly next: Ring<N>; readonly held: N }
interface Twice<N> { readonly one: { readonly kept: Held<N> }; readonly two: Held<N> }
interface Held<N> { readonly held: N }
interface Makers { readonly one: () => Held<number>; readonly two: () => Held<number> }
class Made { readonly held: 1 = 1; }
const written = (): Held<1> => ({ held: 1 });
const built = (): Held<1> => new Made();
const writtenTwice = { one: written, two: written };
const builtThenWritten = { one: built, two: written };`
	for name, row := range map[string]struct {
		source, target string
		newContainer   bool
		judged         []string
	}{
		"a type that holds itself": {`Ring<1>`, `Ring<number>`, false, []string{"", ".next", ".held"}},
		"a type met at two places": {
			`Twice<1>`, `Twice<number>`, false, []string{"", ".one", ".one.kept", ".one.kept.held", ".two"},
		},
		// The new ring's own slots are spared and the held one's aren't, so those alone are judged once more.
		"a new value of a type that holds itself": {
			`Ring<1>`, `Ring<number>`, true, []string{"", ".next", ".next.next", ".next.held", ".held"},
		},
		"a value written as one literal at two places": {
			`typeof writtenTwice`, `Makers`, false, []string{"", ".one", ".one()", ".one().held", ".two", ".two()"},
		},
		// The literal's own slots are judged, since the first meeting may have been too deep to judge them.
		"a value built and then written as a literal": {
			`typeof builtThenWritten`, `Makers`, false,
			[]string{"", ".one", ".one()", ".one().held", ".two", ".two()", ".two().held"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			withTypes(test, declarations, map[string]string{"source": row.source, "target": row.target},
				func(typeChecker *checker.Checker, named func(name string) *checker.Type) {
					var judged []string
					site := Site{Source: named("source"), Target: named("target"), NewContainer: row.newContainer}
					NewWalker(typeChecker).Walk(site, func(pair Pair) (bool, bool) {
						judged = append(judged, PathText(pair.Path))
						return false, true
					})
					if !slices.Equal(judged, row.judged) {
						test.Errorf("the walk judged %q, want %q", judged, row.judged)
					}
				})
		})
	}
}

// TestAWalkAfterOneAJudgePanickedInGoesInto: one walker serves every rule on a file, and a rule that panics leaves it
// for the next. The panic here comes as the walk judges the held ring's own slots a second time, so a walker that kept
// that state would go into nothing on its next walk, and report nothing.
func TestAWalkAfterOneAJudgePanickedInGoesInto(test *testing.T) {
	test.Parallel()
	withTypes(test, `interface Ring<N> { readonly next: Ring<N>; readonly held: N }`,
		map[string]string{"source": `Ring<1>`, "target": `Ring<number>`},
		func(typeChecker *checker.Checker, named func(name string) *checker.Type) {
			walker := NewWalker(typeChecker)
			site := Site{Source: named("source"), Target: named("target"), NewContainer: true}
			// reportsHeld walks with a judge that finds the held ring's own slot wrong, or panics at it.
			reportsHeld := func(isPanicking bool) (found Pair, isWrong bool, hasPanicked bool) {
				defer func() { hasPanicked = recover() != nil }()
				found, isWrong = walker.Walk(site, func(pair Pair) (bool, bool) {
					isSecondLook := PathText(pair.Path) == ".next.held"
					if isPanicking && isSecondLook {
						panic("the judge")
					}
					return isSecondLook, true
				})
				return found, isWrong, false
			}
			if _, _, hasPanicked := reportsHeld(true); !hasPanicked {
				test.Fatal("the judge didn't panic, so the walk after it shows nothing")
			}
			if found, isWrong, _ := reportsHeld(false); !isWrong || PathText(found.Path) != ".next.held" {
				test.Errorf("the walk after a panic reports %t at %q, want .next.held", isWrong, PathText(found.Path))
			}
		})
}

// TestALeftPairIsRememberedAsOneGoneInto: a walk for indexed accesses alone leaves a late pair that leads to none in
// the steps left, and what it reports past that pair is what a walk that leaves nothing reports. Here the pair is met
// again near the top, where the access inside it is in reach.
func TestALeftPairIsRememberedAsOneGoneInto(test *testing.T) {
	test.Parallel()
	var declarations strings.Builder
	// Held differs on the two sides, so each field is a pair of its own and the walk grows large.
	declarations.WriteString("interface Large<N, Held> {\n")
	for field := range largeWalk {
		index := strconv.Itoa(field)
		declarations.WriteString("    readonly f" + index + ": { readonly g" + index + ": Held };\n")
	}
	declarations.WriteString(`    readonly late: { readonly b: { readonly c: { readonly d: { readonly e: Far<N> } } } };
    readonly near: Far<N>;
}
interface Far<N> { readonly p: { readonly q: { readonly r: { readonly s: N } } } }`)
	withTypes(test, declarations.String(), map[string]string{
		"source": "Large<1, 1>", "target": "Large<T['value'], number>", "near": "Far<1>", "wider": "Far<T['value']>",
	}, func(typeChecker *checker.Checker, named func(name string) *checker.Type) {
		// walk is whether a walk reports an access, and whether it judged what lies inside the late pair.
		walk := func(source string, target string, options WalkOptions) (reports bool, wentIn bool) {
			_, reports = NewWalker(typeChecker).WalkWith(Site{Source: named(source), Target: named(target)},
				func(pair Pair) (bool, bool) {
					wentIn = wentIn || PathText(pair.Path) == ".late.b.c.d.e.p"
					return IsTypeParameterIndexedAccess(pair.Target), true
				}, options)
			return reports, wentIn
		}
		asking := WalkOptions{IndexedAccessOnly: true}
		if reports, _ := walk("near", "wider", asking); !reports {
			test.Error("the pair holds no access a walk of it alone reaches, so remembering it is untested")
		}
		every, wentIn := walk("source", "target", WalkOptions{})
		left, askingWentIn := walk("source", "target", asking)
		if !wentIn || askingWentIn {
			test.Errorf("the walk went into the late pair: %t, and %t asking, so it left none", wentIn, askingWentIn)
		}
		if every != left {
			test.Errorf("the walk reports %t, and %t asking for indexed accesses alone", every, left)
		}
	})
}
