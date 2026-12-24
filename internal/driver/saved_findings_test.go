package driver

import "testing"

// A run reads the findings on record without recording any exactly when it is `--fix`, with or without `--types`, and
// is otherwise a run the cache serves. None of them is a run the cache replays or records whole.
func TestOnlyARunThatOnlyFixesReadsSavedFindings(test *testing.T) {
	test.Parallel()
	for _, given := range []struct {
		arguments []string
		cacheOff  bool
		reads     bool
	}{
		{[]string{"--fix"}, false, true},
		{[]string{"--fix", "--types"}, false, true},
		{[]string{"--types", "--verbose", "--fix", "--no-format"}, false, true},
		{[]string{"--fix", "--profile", "run.pprof"}, false, true},
		{[]string{"--fix", "--cache-directory", "elsewhere"}, false, true},
		{[]string{"--fix"}, true, false},
		{nil, false, false},
		{[]string{"--no-fix"}, false, false},
		{[]string{"--types"}, false, false},
		{[]string{"--fix", "--lint"}, false, false},
		{[]string{"--fix", "--timing"}, false, false},
		{[]string{"--fix", "source"}, false, false},
	} {
		invocation := testInvocationIn(test.TempDir())
		invocation.arguments = append([]string{"cohere"}, given.arguments...)
		invocation.cacheOff = given.cacheOff
		if got := readsSavedFindings(invocation); got != given.reads {
			test.Errorf("cohere %v, caches off %t: reads saved findings %t, want %t",
				given.arguments, given.cacheOff, got, given.reads)
		}
		if given.reads && (runCacheEligible(invocation) || runCacheMeasures(invocation)) {
			test.Errorf("cohere %v is one the run cache records, so its findings would be saved", given.arguments)
		}
	}
}
