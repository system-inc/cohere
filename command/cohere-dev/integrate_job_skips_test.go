//go:build unix

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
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
	// The fixture's go fails go vet when INTEGRATE_JOB_VET_FAILS is set, so the checks refuse after the tests pass;
	// every other call goes to the fixture's own stand-in, moved aside.
	standIn := filepath.Join(filepath.Dir(fixture.log), "go")
	if renameError := os.Rename(standIn, standIn+"-fixture"); renameError != nil {
		test.Fatal(renameError)
	}
	vetFails := "#!/bin/sh\n[ \"$1\" = vet ] && [ -n \"${INTEGRATE_JOB_VET_FAILS:-}\" ] && exit 1\nexec " +
		shellQuoted(standIn+"-fixture") + " \"$@\"\n"
	if writeError := executable_testing.WriteFile(standIn, []byte(vetFails), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	merge := fixture.merged()
	refused := fixture.integrateJob(merge, integrateJobCacheVariable+"="+cache, "INTEGRATE_JOB_VET_FAILS=1")
	if refused.exit != 1 || !regexp.MustCompile(`integrate-job step tests [0-9]`).MatchString(refused.errors) ||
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
	passed := fixture.integrateJob(merge, integrateJobCacheVariable+"="+cache)
	if passed.exit != 0 {
		test.Fatalf("the job exited %d:\n%s", passed.exit, passed.errors)
	}
	if kept := readGateSkips(cache); kept != (previousSkips{count: 0, merge: merge}) {
		test.Errorf("a job that passed whole left the count %+v, want its own 0 at %s", kept, shortCommit(merge))
	}
}
