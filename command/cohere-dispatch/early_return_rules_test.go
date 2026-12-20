//go:build cohere_rules && !windows

package main

import "testing"

// A run that returns early gives its caller what a run that waits gives when the finding is a lint rule's, which the
// stub cohere the plain scenarios start never reports: the real cohere, with every rule linked, on a file with a
// `debugger` statement under no-debugger, exits 1 both ways with the same bytes.
func TestReturningEarlyChangesNothingTheCallerSeesOnARuleFinding(test *testing.T) {
	test.Parallel()
	dispatcher, cohere := buildBinary(test, "."), buildBinary(test, "../cohere")
	requireReturningEarlyChangesNothing(test, dispatcher, cohere, earlyReturnScenario{
		name:      "a rule finding",
		files:     map[string]string{"Producer.ts": "export function value(): number {\n  debugger;\n  return 1;\n}\n"},
		arguments: []string{"--no-fix"},
		exitCode:  1,
		says:      "no-debugger",
	})
}
