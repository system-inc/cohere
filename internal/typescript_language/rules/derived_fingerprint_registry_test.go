package rules

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// Every rule with a program fingerprint has a row in fingerprintRows (#d7vh72f). The rules are read from the registry
// by whether they carry a fingerprint, never from a list, so one added later fails here by name until it has a row, and
// none is excused. It counts a rule with one row as done, so a rule that comes to read a new kind of data passes with
// no row for it (TestAFingerprintedRuleRunsAgainWhenItsDataMoves says what a row proves).
func TestEveryFingerprintedRuleHasARow(test *testing.T) {
	test.Parallel()
	rowed := map[string]bool{}
	for _, row := range fingerprintRows {
		rowed[row.rule] = true
	}
	fingerprinted := 0
	for _, entry := range registry.All() {
		if !entry.HasProgramFingerprint {
			continue
		}
		fingerprinted++
		if !rowed[entry.Name] {
			test.Errorf("%s has a program fingerprint and no row; write one for each kind of program data its "+
				"verdict reads", entry.Name)
		}
	}
	if fingerprinted == 0 {
		test.Fatal("the registry holds no rule with a program fingerprint, so this checked nothing")
	}
}
