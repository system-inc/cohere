package suppression

import (
	"strings"
	"testing"
)

// twinSpelling is the spelling RuleSpelling gives a file under a registry where core `no-use-before-define`
// declares Nexus's twin as its alias, and no config key reaches it.
func twinSpelling(named string, ruleName string) bool {
	return named == "nexus/no-use-before-define" && ruleName == "no-use-before-define"
}

// A directive may name a rule by the id ESLint runs it under in one of our repositories, the Nexus twin of a core
// rule, and cohere honors it as naming the core rule it pairs with (#004vj72).
//
// ESLint matches a directive by exact id, and where Nexus' twin replaces a core rule only the twin's id
// silences it, so a directive of ours has to be twin-spelled. cohere registers the core id, and the rule
// declares the twin as its alias, so one spelling works in both linters. The core spelling keeps working
// too: cohere ships to users with no Nexus, whose core-spelled directives must not change meaning.
func TestTwinSpelledAndCoreSpelledDirectivesBothSilenceTheCoreRule(test *testing.T) {
	test.Parallel()

	for _, named := range []string{"nexus/no-use-before-define", "no-use-before-define"} {
		test.Run(named, func(test *testing.T) {
			test.Parallel()

			source := "export function run() {\n    // eslint-disable-next-line " +
				named +
				" -- the cycle cannot run early\n    return later();\n}\nfunction later() {\n    return 1;\n}\n"
			index := buildText(source)
			index.SetSpelling(twinSpelling)
			if !suppressesAt(index, "no-use-before-define", strings.Index(source, "later();")) {
				test.Fatalf("a directive naming %s did not silence no-use-before-define on the line below", named)
			}
			if index.AppliedCount(0) != 1 || len(index.Unused()) != 0 {
				test.Fatalf("the directive naming %s applied %d times and %d directives read unused, want 1 and 0",
					named, index.AppliedCount(0), len(index.Unused()))
			}
		})
	}

	// The controls: the twin spelling silences by naming the rule, not by being a directive at all.
	source := "export function run() {\n    // eslint-disable-next-line nexus/no-use-before-define -- the cycle cannot run early\n    return later();\n}\nfunction later() {\n    return 1;\n}\n"
	index := buildText(source)
	index.SetSpelling(twinSpelling)
	if suppressesAt(index, "require-await", strings.Index(source, "later();")) {
		test.Fatal("a directive naming nexus/no-use-before-define silenced require-await")
	}
	if len(index.Unused()) != 1 {
		test.Fatalf("a directive that silenced nothing read as used: %d unused", len(index.Unused()))
	}
}

// A plugin prefix on a rule's name is a spelling of it only when the index is told so (#gkw218q). Before, any
// `<prefix>/x` silenced core `x` by its shape, so `structure/no-use-before-define`, a rule no plugin has,
// silenced the core rule and nothing said so. Each prefixed name here follows the twin that does silence.
func TestAPrefixNoSpellingDeclaresSilencesNothing(test *testing.T) {
	test.Parallel()
	for _, shape := range []struct {
		named    string
		spelling Spelling
		silences bool
	}{
		{"nexus/no-use-before-define", twinSpelling, true},
		{"structure/no-use-before-define", twinSpelling, false},
		{"nexus/no-use-before-define", nil, false},
		{"no-use-before-define", nil, true},
	} {
		source := "// eslint-disable-next-line " + shape.named + " -- why\nlater();\n"
		index := buildText(source)
		index.SetSpelling(shape.spelling)
		got := suppressesAt(index, "no-use-before-define", strings.Index(source, "later();"))
		if got != shape.silences {
			test.Errorf("%s with a spelling given %v silences no-use-before-define %v, want %v",
				shape.named, shape.spelling != nil, got, shape.silences)
		}
	}
}
