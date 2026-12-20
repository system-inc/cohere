package program

import "testing"

// TestRuleNameCatalogExistsIsTheTestCoversApplies pins "exists" to what a directive can actually
// resolve to, in both directions.
//
// Too strict and a real rule's directive is reported. Too loose and a directive that silences nothing
// stays silent, which is the defect the check exists for. The bare-name row is the loose mistake most
// likely to be made, since bareRuleName is right there: `consistency-no-enum` against a registered
// `nexus/consistency-no-enum` silences nothing, so it must not count as existing. A plugin prefix on a
// known name is the other loose mistake: it exists only as an alias a rule declares (#gkw218q).
func TestRuleNameCatalogExistsIsTheTestCoversApplies(test *testing.T) {
	test.Parallel()
	catalog := newRuleNameCatalog(
		[]string{"no-console", "nexus/consistency-no-enum", "@typescript-eslint/no-explicit-any", "require-await"},
		[]string{"react-internal/not-ported-here"},
		map[string]string{"nexus/require-await": "require-await"},
	)

	cases := []struct {
		name   string
		exists bool
	}{
		{"no-console", true},
		{"@typescript-eslint/no-explicit-any", true},
		{"nexus/consistency-no-enum", true},
		{"nexus/require-await", true},            // an alias the rule declares
		{"plugin/no-console", false},             // a prefix no rule declares
		{"structure/require-await", false},       // a prefix of ours no rule declares
		{"react-internal/not-ported-here", true}, // a config key proves the rule exists
		{"no-consol", false},
		{"consistency-no-enum", false},           // bare, which Covers does not resolve
		{"structure/consistency-no-enum", false}, // a stale prefix
		{"not-ported-here", false},
	}
	for _, testCase := range cases {
		if got := catalog.exists(testCase.name); got != testCase.exists {
			test.Errorf("exists(%q) = %v, want %v", testCase.name, got, testCase.exists)
		}
	}

	if got := catalog.registeredByBareName["consistency-no-enum"]; got != "nexus/consistency-no-enum" {
		test.Errorf("the suggestion for a stale prefix should name the registered rule, got %q", got)
	}
	if newRuleNameCatalog(nil, []string{"anything"}, nil) != nil {
		test.Error("with no registry the catalog must be nil, or every name would read as unknown")
	}
}
