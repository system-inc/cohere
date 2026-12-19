//go:build cohere_rules

package driver

import (
	"regexp"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// (a) A whole-run replay prints the readiness its recording run measured, and that is the cold number.
func TestAReplayedRunReadsTheReadinessACheckedOneDoes(test *testing.T) {
	test.Parallel()
	fixture := readinessFixture(test)
	fixture.establishHit(readinessFlag)
	replayed, _ := fixture.run(true, readinessFlag)
	if !isRunCacheReplay(replayed) {
		test.Fatalf("an unchanged tree did not replay:\n%s", replayed)
	}
	cold := fixture.coldReadiness()
	if got := readinessIn(test, replayed); got != cold {
		test.Errorf("replayed readiness %q, cold %q", got, cold)
	}
	if !regexp.MustCompile(`^\d+% `).MatchString(cold) || cold[:4] == "100%" {
		test.Errorf(
			"the cold run reads %q: the fixture's failing files did not fail, so the comparison proves nothing",
			cold,
		)
	}
}

// (c) Readiness counts before suppression, so a file whose only adamic finding a comment disables, or one the
// project's chain turns the rule off for, is not ready, warm as cold. The suppressed finding never reaches the
// report, which is how a cache that kept only reported findings would replay the file as ready.
func TestASuppressedAdamicFindingKeepsItsFileUnreadyWarm(test *testing.T) {
	test.Parallel()
	fixture := readinessFixture(test)
	fixture.write(
		"source/definite.ts",
		"export class Account {\n    // eslint-disable-next-line adamic/no-definite-assignment\n    balance!: number;\n}\n",
	)
	fixture.write("source/chained.ts", "export let total!: number;\n")
	fixture.write(
		"Cohere.ts",
		settings_fixture.CohereTypeScript(
			`{"rules":{"nexus/consistency-no-ambiguous-identifier":"off","@typescript-eslint/no-inferrable-types":"off","no-debugger":"error","no-var":"error","adamic/no-definite-assignment":"off"}}`,
		),
	)
	fixture.commit()
	cold := fixture.coldReadiness()

	fixture.establishHit(readinessFlag)
	replayed, _ := fixture.run(true, readinessFlag)
	if got := readinessIn(test, replayed); got != cold {
		test.Errorf("replayed readiness %q, cold %q", got, cold)
	}
	fixture.write("source/a.ts", "export const a: number = 3;\n")
	warm, _ := fixture.run(true, readinessFlag)
	if got, coldNow := readinessIn(test, warm), fixture.coldReadiness(); got != coldNow {
		test.Errorf("readiness from the findings cache %q, cold %q", got, coldNow)
	}

	// The control: with the suppressed files' findings gone from the source, readiness rises, so the cold
	// number above counted them.
	fixture.write("source/definite.ts", "export class Account {\n    balance = 0;\n}\n")
	fixture.write("source/chained.ts", "export const total = 0;\n")
	if fixed := fixture.coldReadiness(); fixed == cold {
		test.Errorf("readiness reads %q with and without the suppressed findings, so it never counted them", cold)
	}
}

// (d) An unchanged file whose import's shape changed is measured again: types.ts's Value becomes any, use.ts's
// bytes stay, and its unsafe assignment makes it unready, warm as cold. A findings cache keyed on use.ts's bytes
// alone would replay it ready.
func TestAnImportsShapeChangeIsMeasuredAgainWarm(test *testing.T) {
	test.Parallel()
	fixture := readinessFixture(test)
	fixture.establishHit(readinessFlag)
	before := fixture.coldReadiness()

	// `any` without the keyword, so no-explicit-any stays quiet and types.ts stays as ready as it was: only
	// use.ts can move.
	fixture.write("source/types.ts", "export type Value = ReturnType<typeof JSON.parse>;\n")
	warm, _ := fixture.run(true, readinessFlag)
	if isRunCacheReplay(warm) {
		test.Fatalf("an edited tree replayed the whole run:\n%s", warm)
	}
	cold := fixture.coldReadiness()
	if got := readinessIn(test, warm); got != cold {
		test.Errorf("readiness after an imported shape changed %q, cold %q", got, cold)
	}
	if cold == before {
		test.Errorf(
			"readiness reads %q before and after use.ts's import became any, so the fixture does not move it",
			cold,
		)
	}
}
