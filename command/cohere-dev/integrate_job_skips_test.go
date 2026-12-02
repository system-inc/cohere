//go:build unix

package main

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A gate's skip count is kept for the next job only once the whole job passes (#fqq150p): a job whose tests pass and
// whose checks then refuse never lands, so it keeps nothing, and the next job still reads the count from before it; a
// job that passes whole keeps its own. Each reads the count kept before it.
func TestAnIntegrateJobKeepsItsSkipCountOnlyOnceItPassesWhole(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	cache := filepath.Join(test.TempDir(), "integrate cache")
	before := gateSkips{Skipped: 7, Merge: strings.Repeat("5", 40)}
	if keepError := keepGateSkips(cache, before); keepError != nil {
		test.Fatal(keepError)
	}
	// The Swift package's tests, a check the job runs after the Go tests, fail in the first job, so its checks refuse
	// once its tests have passed, and pass in the second.
	environment := append(fixture.withSwiftTests(true, swiftTestsFailing), integrateJobCacheVariable+"="+cache)
	fixture.reply("swift.exit", "1")
	merge := fixture.merged()
	refused := fixture.integrateJob(merge, environment...)
	if refused.exit != 1 || !regexp.MustCompile(`integrate-job step tests [0-9]`).MatchString(refused.errors) ||
		!strings.Contains(refused.errors, integrateJobMarker+"step swift-tests ") ||
		!strings.Contains(refused.errors, "integrate-job step checks refused in ") {
		test.Fatalf("the job exited %d, want its tests passed and its checks refused:\n%s", refused.exit,
			refused.errors)
	}
	// It read the count before it, so it has one to read a jump against.
	if strings.Contains(refused.errors, "no skip count to read a jump against") {
		test.Errorf("the job read no skip count, though one was kept before it:\n%s", refused.errors)
	}
	if kept := readGateSkips(cache); kept != (previousSkips{count: before.Skipped, merge: before.Merge}) {
		test.Errorf("a job whose checks refused left the count %+v, want the one before it, %+v", kept, before)
	}
	fixture.reply("swift.reply", swiftTestsPassing)
	fixture.reply("swift.exit", "0")
	passed := fixture.integrateJob(merge, environment...)
	if passed.exit != 0 {
		test.Fatalf("the job exited %d:\n%s", passed.exit, passed.errors)
	}
	if kept := readGateSkips(cache); kept != (previousSkips{count: 0, merge: merge}) {
		test.Errorf("a job that passed whole left the count %+v, want its own 0 at %s", kept, shortCommit(merge))
	}
}
