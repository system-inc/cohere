package driver

import (
	"slices"
	"testing"
)

// `--profile <file>` comes off a command line however it is spelled, and nothing else does: another flag's value that
// reads like it stays, and a `--profile` naming no file stays for the command line to refuse.
func TestTheProfileComesOffACommandLineAlone(test *testing.T) {
	test.Parallel()
	for _, given := range []struct {
		arguments, want []string
		profiled        bool
	}{
		{nil, []string{}, false},
		{[]string{"--no-fix"}, []string{"--no-fix"}, false},
		{[]string{"--profile", "run.pprof"}, []string{}, true},
		{[]string{"--no-fix", "--profile", "run.pprof", "--json"}, []string{"--no-fix", "--json"}, true},
		{[]string{"--profile=run.pprof", "--no-fix"}, []string{"--no-fix"}, true},
		{
			[]string{"--cache-directory", "--profile", "--no-fix"},
			[]string{"--cache-directory", "--profile", "--no-fix"},
			false,
		},
		{[]string{"--no-fix", "--profile"}, []string{"--no-fix", "--profile"}, false},
	} {
		unprofiled, profiled := withoutProfile(given.arguments)
		if !slices.Equal(unprofiled, given.want) || profiled != given.profiled {
			test.Errorf("%q: got %q, profiled %t; want %q, %t",
				given.arguments, unprofiled, profiled, given.want, given.profiled)
		}
	}
}

// A profiled run keeps its findings exactly when the run without the flag does, and is never one the cache replays or
// records whole.
func TestAProfiledRunMeasuresOnlyARunTheCacheServes(test *testing.T) {
	test.Parallel()
	for _, given := range []struct {
		arguments []string
		cacheOff  bool
		measures  bool
	}{
		{[]string{"--no-fix", "--profile", "run.pprof"}, false, true},
		{[]string{"--profile=run.pprof"}, false, true},
		{[]string{"--no-fix"}, false, false},
		{[]string{"--no-fix", "--profile", "run.pprof"}, true, false},
		{[]string{"--no-fix", "--lint", "--profile", "run.pprof"}, false, false},
		{[]string{"--no-fix", "--timing", "--profile", "run.pprof"}, false, false},
	} {
		invocation := testInvocationIn(test.TempDir())
		invocation.arguments = append([]string{"cohere"}, given.arguments...)
		invocation.cacheOff = given.cacheOff
		if got := runCacheMeasures(invocation); got != given.measures {
			test.Errorf("cohere %v, caches off %t: measures %t, want %t",
				given.arguments, given.cacheOff, got, given.measures)
		}
		if given.measures && runCacheEligible(invocation) {
			test.Errorf("cohere %v is one the run cache replays, which leaves nothing to profile", given.arguments)
		}
	}
}
