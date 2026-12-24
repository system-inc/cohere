package driver

import (
	"errors"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// The run names each cache crash its programs' walks met: the project's own, its walk of the files runtimes lint, and
// each runtime's. A rule that crashed alike in several is named once, and one that crashed two ways once for each.
func TestEveryWalksCacheCrashIsNamedOnce(test *testing.T) {
	test.Parallel()
	walkOf := func(crashes ...program.FingerprintCrash) program.Result {
		return program.Result{Coverage: program.Coverage{FingerprintsCrashed: crashes}}
	}
	crash := func(ruleName string, cause string) program.FingerprintCrash {
		return program.FingerprintCrash{RuleName: ruleName, Cause: errors.New(cause)}
	}
	merged := mergeLint(
		walkOf(crash("test/b", "boom"), crash("test/b", "bang")),
		&runtimeLint{result: walkOf(crash("test/a", "boom"))},
		[]runtimeLint{
			{name: "Node", result: walkOf(crash("test/b", "boom"))},
			{name: "Browser", result: walkOf(crash("test/c", "boom"))},
		},
	)
	want := []cacheCrash{
		{Rule: "test/a", Cause: "boom"},
		{Rule: "test/b", Cause: "bang"},
		{Rule: "test/b", Cause: "boom"},
		{Rule: "test/c", Cause: "boom"},
	}
	if named := cacheCrashesFrom(merged.result.Coverage); !slices.Equal(named, want) {
		test.Errorf("the run names %+v, want %+v", named, want)
	}
}
