package differential

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The rule list a real cohere build printed, parsed by the code CompiledRulesOf reads `-rules` with.
//
// The parse has to be proven against output a build actually printed rather than a fixture written to
// match it, because a fixture is a copy of what its author believed the format was, and the failure
// this guards against is the format not matching that belief. testdata/rules_output.txt is the stdout
// of `cohere -rules`, run on 2026-11-29 in internal/rename/testdata/symbols (a TypeScript project, so
// the list is the TypeScript one this harness compares) by a local build of 42e5ced5b, as its stderr
// note said: "504 rules from a local build of 42e5ced5ba9d3306c96459d658e0b0dd86a04b9e".
//
// The parse gives 490 names from those 504 lines: NormalizeRuleName merges 14 of them today, nine
// `@typescript-eslint/x` with core `x`, `react/no-deprecated` with `@typescript-eslint/no-deprecated`,
// and the six `react-hooks/*` rules into one `react-hooks`. That is pinned here as the behavior there
// is, not as a ruling that it is right.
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
	if len(names) != 490 {
		test.Errorf("the recorded rule list parses to %d names, want 490", len(names))
	}
	for _, name := range []string{
		"no-compare-neg-zero",
		"eqeqeq",
		"consistency-no-abbreviated-identifier",
		"react-component-no-forward-ref",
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
		if got := NormalizeRuleName(strings.TrimSpace(line)); got != rule || !names[rule] {
			test.Errorf("better-tailwindcss/%s parses as %q, want it kept as %q", rule, got, rule)
		}
		tailwindRules[rule] = true
	}
	if len(tailwindRules) != 12 {
		test.Errorf("the recording holds %d better-tailwindcss rules, want its 12", len(tailwindRules))
	}
}
