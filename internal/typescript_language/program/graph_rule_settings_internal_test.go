package program

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A read of the linted files that panics keeps nothing, so the next rule to ask is told of every file rather than of
// none, which would read as every rule on everywhere (#hx41vaa). A graph with no configuration is the crash.
func TestLintedResolutionsThatPanickedAreReadAgain(test *testing.T) {
	test.Parallel()
	graph := buildFixtureGraph(test, map[string]string{"a.ts": "export {};\n", "b.ts": "export {};\n"})
	if crash := ContainRule("test/asks", "a.ts", func() { graph.lintedResolutions() }); crash == nil {
		test.Fatal("the first ask didn't panic, so the second shows nothing")
	}
	root := filepath.Dir(fileNamed(test, graph, "a.ts").FileName().AsString())
	graph.LintConfiguration = &settings.Configuration{Root: root}
	files := []string{}
	for _, linted := range graph.lintedResolutions() {
		files = append(files, linted.file)
	}
	if !slices.Contains(files, "a.ts") {
		test.Errorf("after a read that panicked, the linted files are %v, want a.ts among them", files)
	}
}

// One pattern holding a comma and two patterns either side of it are different overrides, and a finding naming one
// names words the other's doesn't, so their lines of RulesOffSomewhere differ, and so does the findings key that holds
// them (#r1wsj43). Joined by a bare comma, the two read as one line. A tab moved from one field into the next
// is kept apart the same way.
func TestARuleOffSomewhereLineKeepsEachPartWhole(test *testing.T) {
	test.Parallel()
	for _, pair := range []struct {
		name          string
		first, second rule.RuleOff
	}{
		{"a pattern holding a comma",
			rule.RuleOff{File: "a.ts", OverrideIn: "Cohere.ts", OverrideFiles: []string{"a,b"}},
			rule.RuleOff{File: "a.ts", OverrideIn: "Cohere.ts", OverrideFiles: []string{"a", "b"}}},
		{"a tab moved between the file and the override's file",
			rule.RuleOff{File: "a\tb", OverrideIn: "Cohere.ts", OverrideFiles: []string{"a"}},
			rule.RuleOff{File: "a", OverrideIn: "b\tCohere.ts", OverrideFiles: []string{"a"}}},
	} {
		if first, second := ruleOffSomewhereLine("guard", pair.first), ruleOffSomewhereLine(
			"guard",
			pair.second,
		); first == second {
			test.Errorf("%s: %+v and %+v read as one line, %q", pair.name, pair.first, pair.second, first)
		}
	}
}
