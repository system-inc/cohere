package registry

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rules/nexus"
)

// TestStandardStreamsKnowsEveryConsoleRule: nexus/correctness-require-standard-streams declines its fix on a call a
// directive covers for another rule that judges the console, by the names in nexus.StandardStreamsConsoleRules. A
// console rule registered later and missing there would have its directive walked past by the fix, so every
// registered rule whose name ends in `no-console` must be listed.
func TestStandardStreamsKnowsEveryConsoleRule(test *testing.T) {
	test.Parallel()
	found := 0
	for _, name := range Names() {
		if !strings.HasSuffix(name, "no-console") {
			continue
		}
		found++
		if !slices.Contains(nexus.StandardStreamsConsoleRules, name) {
			test.Errorf("%s judges console calls and is missing from nexus.StandardStreamsConsoleRules, so the "+
				"standard-streams fix would rewrite a call its directive covers", name)
		}
	}
	if found == 0 {
		// A test that finds nothing to check passes for the wrong reason.
		test.Fatal("found no registered rule ending in no-console, so this test proved nothing")
	}
}
