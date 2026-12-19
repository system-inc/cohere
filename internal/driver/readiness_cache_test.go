package driver

import (
	"regexp"
	"strings"
	"testing"
)

// Adamic readiness through the caches (#drbrp8c): every number a cached run prints is the number a `--no-cache`
// run prints over the same tree. Readiness is measured only under --adamic-readiness (#9tgm3dq), so every run
// here asks for it, and the last two tests change the flag between runs. A replayed file that was never measured, or
// one replayed as ready when its imports moved, would read as Adamic-ready with nothing behind it, the cache's one
// failure that looks like a success. Each test runs the cold truth on the tree the cached run saw and compares the
// segments whole.

// readinessFlag asks a run to measure readiness.
const readinessFlag = "--adamic-readiness"

// readinessPattern is the footer's readiness segment, measured or not.
var readinessPattern = regexp.MustCompile(`\d+% Adamic-ready \([^)]*\)|Adamic readiness not measured: [^\n•]*`)

// readinessIn is a run's readiness segment, failing the test when the run printed none.
func readinessIn(test *testing.T, output string) string {
	test.Helper()
	segment := readinessPattern.FindString(output)
	if segment == "" {
		test.Fatalf("the run printed no readiness segment:\n%s", output)
	}
	return segment
}

// readinessFixture is the run cache's fixture with one file ready, one an adamic rule fails, and one that fails
// only through what it imports: an `any` arriving from types.ts is unsafe to assign, which no-unsafe-assignment
// (type-aware, in cohere:adamic) reports.
func readinessFixture(test *testing.T) *runCacheFixture {
	test.Helper()
	fixture := newRunCacheFixture(test)
	fixture.write("source/definite.ts", "export class Account {\n    balance!: number;\n}\n")
	fixture.write("source/types.ts", "export type Value = number;\n")
	// A parameter, not an ambient declare: adamic/no-ambient-declarations refuses a declare read as a value, which
	// would make use.ts unready before its import changes and leave the fixture nothing to move.
	fixture.write(
		"source/use.ts",
		"import type { Value } from \"./types\";\n\nexport function doubled(value: Value): number {\n    const result: number = value;\n    return result;\n}\n",
	)
	fixture.commit()
	return fixture
}

// coldReadiness is the readiness a `--no-cache` run reads over the tree as it is now.
func (fixture *runCacheFixture) coldReadiness() string {
	fixture.test.Helper()
	output, _ := fixture.run(false, readinessFlag)
	return readinessIn(fixture.test, output)
}

// (b) A run the whole-run cache misses, by an edit to one file, replays every other file from the findings cache,
// and readiness counted from those entries is the cold number: each entry carries its file's counts.
func TestReadinessFromTheFindingsCacheIsTheCheckedReadiness(test *testing.T) {
	test.Parallel()
	fixture := readinessFixture(test)
	fixture.establishHit(readinessFlag)
	fixture.write("source/a.ts", "export const a: number = 2;\n")
	warm, _ := fixture.run(true, readinessFlag)
	if isRunCacheReplay(warm) {
		test.Fatalf("an edited tree replayed the whole run:\n%s", warm)
	}
	if got, cold := readinessIn(test, warm), fixture.coldReadiness(); got != cold {
		test.Errorf("readiness from the findings cache %q, cold %q", got, cold)
	}
}

// (e) A run that asks after runs that did not measures: the whole-run cache keys on the flag, so it never replays
// a summary recorded without readiness, and the findings cache misses on every entry recorded without it rather
// than replaying those files as unmeasured.
func TestARunThatAsksForReadinessAfterOnesThatDidNotMeasuresIt(test *testing.T) {
	test.Parallel()
	fixture := readinessFixture(test)
	fixture.establishHit()
	asked, _ := fixture.run(true, readinessFlag)
	if isRunCacheReplay(asked) {
		test.Fatalf("a run that asked for readiness replayed a run that did not:\n%s", asked)
	}
	cold := fixture.coldReadiness()
	if got := readinessIn(test, asked); got != cold {
		test.Errorf("readiness after unasked runs %q, cold %q", got, cold)
	}

	// Through the findings cache alone: an edit misses the whole run, and every other file's entry was recorded
	// by an unasked run.
	fixture.establishHit()
	fixture.write("source/a.ts", "export const a: number = 4;\n")
	warm, _ := fixture.run(true, readinessFlag)
	if isRunCacheReplay(warm) {
		test.Fatalf("an edited tree replayed the whole run:\n%s", warm)
	}
	if got, coldNow := readinessIn(test, warm), fixture.coldReadiness(); got != coldNow {
		test.Errorf("readiness from entries recorded unasked %q, cold %q", got, coldNow)
	}
}

// (f) A run that does not ask, after runs that did, prints no readiness, though the whole-run cache holds a
// summary that has it.
func TestARunThatDoesNotAskPrintsNoReadinessAfterOnesThatDid(test *testing.T) {
	test.Parallel()
	fixture := readinessFixture(test)
	fixture.establishHit(readinessFlag)
	unasked, _ := fixture.run(true)
	if segment := readinessPattern.FindString(unasked); segment != "" {
		test.Errorf("a run that did not ask printed readiness %q:\n%s", segment, unasked)
	}
	if strings.Contains(unasked, "Adamic") {
		test.Errorf("a run that did not ask names Adamic:\n%s", unasked)
	}
}
