package driver

import (
	"bufio"
	"cmp"
	"fmt"
	"slices"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// cacheCrashesFrom is a walk's cache crashes, by rule and then by cause. One rule crashes alike under each value of its
// options and in each runtime's walk, so the same rule and cause is said once.
func cacheCrashesFrom(coverage program.Coverage) []cacheCrash {
	crashes := make([]cacheCrash, 0, len(coverage.FingerprintsCrashed))
	for _, crash := range coverage.FingerprintsCrashed {
		crashes = append(crashes, cacheCrash{Rule: crash.RuleName, Cause: fmt.Sprint(crash.Cause)})
	}
	slices.SortFunc(crashes, func(first cacheCrash, second cacheCrash) int {
		return cmp.Or(cmp.Compare(first.Rule, second.Rule), cmp.Compare(first.Cause, second.Cause))
	})
	return slices.Compact(crashes)
}

// nameCacheCrashes names each of a walk's cache crashes in the default view and under `--verbose`, and keeps them in
// the run's summary, which `--json` prints and the footer counts. What it prints is recorded with the run, so a replay
// says the same.
//
// Mutates: invocation the crashes are its summary's gap
func nameCacheCrashes(invocation *cohereInvocation, out *bufio.Writer, coverage program.Coverage) {
	crashes := cacheCrashesFrom(coverage)
	invocation.summary.Gaps.CacheCrashes = crashes
	if invocation.output.Mode == outputJson {
		return
	}
	for _, crash := range crashes {
		fmt.Fprintf(out, "  crashed: %s\n", crash.message())
	}
}
