package differential

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The rule list a real cohere build printed, parsed by the code CompiledRulesOf reads `-rules` with.
//
// The parse has to be proven against output a build actually printed rather than a fixture written to match it, because
// a fixture is a copy of what its author believed the format was, and the failure this guards against is the format not
// matching that belief. testdata/rules_output.txt is the stdout of `cohere -rules`, run on 2026-11-29 in
// internal/typescript_language/rename/testdata/symbols (a TypeScript project, so the list is the TypeScript one this
// harness compares) by a local build of 42e5ced5b, as its stderr note said: "504 rules from a local build of
// 42e5ced5ba9d3306c96459d658e0b0dd86a04b9e".
//
// The parse gives 504 names from those 504 lines, each the line itself: NormalizeRuleName keys a rule
// by its registered name, plugin included. It gave 490 before (#3yp57wc), merging eight
// `@typescript-eslint/x` with core `x`, `react/no-deprecated` with `@typescript-eslint/no-deprecated`,
// and the six single-word `react-hooks/*` rules into one `react-hooks`.
func TestARecordedRuleListParses(test *testing.T) {
	test.Parallel()
	recording, readError := os.ReadFile(filepath.Join("testdata", "rules_output.txt"))
	if readError != nil {
		test.Fatal(readError)
	}
	names, namesFromRuleLinesError := namesFromRuleLines(string(recording))
	if namesFromRuleLinesError != nil {
		test.Fatalf("a rule list a real build printed does not parse: %v", namesFromRuleLinesError)
	}
	if len(names) != 504 {
		test.Errorf("the recorded rule list parses to %d names, want 504", len(names))
	}
	// A registered name is already the key, so normalizing one must change nothing: a name it changed
	// could meet another rule's.
	for line := range strings.Lines(string(recording)) {
		if registered := strings.TrimSpace(line); registered != "" && NormalizeRuleName(registered) != registered {
			test.Errorf(
				"the registered rule %s normalizes to %q, want itself",
				registered, NormalizeRuleName(registered),
			)
		}
	}
	for _, name := range []string{
		"no-compare-neg-zero",
		"eqeqeq",
		"nexus/consistency-no-abbreviated-identifier",
		"structure/react-component-no-forward-ref",
	} {
		if !names[name] {
			test.Errorf("the recorded rule list does not hold %s", name)
		}
	}

	// better-tailwindcss's own name is hyphenated, which once collapsed all its rules into one entry
	// (NormalizeRuleName's comment tells it), so each of its lines must keep a name of its own.
	tailwindRules := map[string]bool{}
	for line := range strings.Lines(string(recording)) {
		rule, found := strings.CutPrefix(strings.TrimSpace(line), "better-tailwindcss/")
		if !found {
			continue
		}
		if registered := strings.TrimSpace(line); NormalizeRuleName(registered) != registered || !names[registered] {
			test.Errorf("better-tailwindcss/%s parses as %q, want it kept whole", rule, NormalizeRuleName(registered))
		}
		tailwindRules[rule] = true
	}
	if len(tailwindRules) != 12 {
		test.Errorf("the recording holds %d better-tailwindcss rules, want its 12", len(tailwindRules))
	}
}
