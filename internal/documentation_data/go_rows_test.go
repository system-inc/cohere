package documentation_data

import (
	"encoding/json"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/documentation_data/paths"
	golanguagerule "github.com/system-inc/cohere/internal/go_language/rule"
)

// placeholderAnalyzer stands in for a rule's analyzer: the rows read a rule's naming and provenance, never
// what its analyzer does, so any analyzer that Validate accepts will do.
var placeholderAnalyzer = &analysis.Analyzer{
	Name: "placeholder",
	Doc:  "placeholder stands in for a rule's analyzer in the docs rows' tests",
	Run:  func(*analysis.Pass) (any, error) { return nil, nil },
}

// TestAGoRuleHasARowInRulesJson: a Go rule of our own and a ported vet rule each reach rules.json through Build,
// under the Go language, the cohere-go namespace and their own origin, with our own rule's category
// split by the naming scheme and the port's upstream name kept.
func TestAGoRuleHasARowInRulesJson(test *testing.T) {
	test.Parallel()
	inputs := sourceInputs(test)
	inputs.GoRules = []golanguagerule.Rule{
		{
			Name:     "cohere-go/performance-require-parallel-test",
			Origin:   golanguagerule.OriginOwn,
			Analyzer: placeholderAnalyzer,
		},
		{
			Name:         "cohere-go/printf",
			Origin:       golanguagerule.OriginVet,
			UpstreamName: "printf",
			TypeAware:    true,
			Analyzer:     placeholderAnalyzer,
		},
	}
	// The registry's fixing rules are not among these two, and a fix claimed for an unlisted rule refuses the build.
	inputs.GoFixingRules = nil
	var rules Rules
	if decodeError := json.Unmarshal(built(test, inputs)[paths.RulesPath], &rules); decodeError != nil {
		test.Fatal(decodeError)
	}
	rowsByName := map[string]RuleRow{}
	for _, row := range rules.Rules {
		if row.Language == "Go" {
			rowsByName[row.Name] = row
		}
	}
	if len(rowsByName) != 2 {
		test.Fatalf("rules.json has %d Go rows, expected the 2 registered: %v", len(rowsByName), rowsByName)
	}
	ownRow := rowsByName["cohere-go/performance-require-parallel-test"]
	if ownRow.Namespace != "cohere-go" || ownRow.Origin != "own" || ownRow.Category != "performance" ||
		ownRow.UpstreamName != "" {
		test.Errorf("our own rule's row is %+v", ownRow)
	}
	ported := rowsByName["cohere-go/printf"]
	if ported.Namespace != "cohere-go" || ported.Origin != "vet" || ported.UpstreamName != "printf" ||
		ported.Category != "" || !ported.TypeAware {
		test.Errorf("the ported rule's row is %+v", ported)
	}
}

// TestAGoRuleARunFixesIsMarkedFix: the rule a run without --no-fix fixes reads fixKind "fix" in rules.json, as a
// TypeScript rule whose tests show a fix does, and one it does not fix reads none.
func TestAGoRuleARunFixesIsMarkedFix(test *testing.T) {
	test.Parallel()
	inputs := sourceInputs(test)
	inputs.GoRules = []golanguagerule.Rule{
		{Name: "cohere-go/consistency-no-long-line", Origin: golanguagerule.OriginOwn, Analyzer: placeholderAnalyzer},
		{Name: "cohere-go/performance-require-parallel-test", Origin: golanguagerule.OriginOwn,
			Analyzer: placeholderAnalyzer},
	}
	inputs.GoFixingRules = []string{"cohere-go/consistency-no-long-line"}
	var rules Rules
	if decodeError := json.Unmarshal(built(test, inputs)[paths.RulesPath], &rules); decodeError != nil {
		test.Fatal(decodeError)
	}
	fixKinds := map[string]string{}
	for _, row := range rules.Rules {
		if row.Language == "Go" {
			fixKinds[row.Name] = row.FixKind
		}
	}
	if fixKinds["cohere-go/consistency-no-long-line"] != "fix" ||
		fixKinds["cohere-go/performance-require-parallel-test"] != "" {
		test.Errorf("the Go rows' fix kinds are %v", fixKinds)
	}
}

// A fix claimed for a rule the registry does not hold refuses the build, so the docs never say a run fixes what they
// do not list.
func TestAFixingRuleTheRegistryDoesNotHoldRefusesTheBuild(test *testing.T) {
	test.Parallel()
	registered := []golanguagerule.Rule{
		{Name: "cohere-go/performance-require-parallel-test", Origin: golanguagerule.OriginOwn,
			Analyzer: placeholderAnalyzer},
	}
	_, buildError := buildGoRows(registered, []string{"cohere-go/consistency-no-long-line"})
	if buildError == nil || !strings.Contains(buildError.Error(), "cohere-go/consistency-no-long-line") {
		test.Fatalf("buildGoRows refused with %v, expected an error naming the unregistered rule", buildError)
	}
}

// TestAMalformedGoRuleRefusesTheBuild: one of our own rules outside the naming scheme, and a rule the registry's
// own Validate refuses, each stop the docs from publishing rather than reaching the site.
func TestAMalformedGoRuleRefusesTheBuild(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name     string
		goRule   golanguagerule.Rule
		expected string
	}{
		{
			name: "a name of our own outside the scheme",
			goRule: golanguagerule.Rule{
				Name:     "cohere-go/nothing-like-a-category",
				Origin:   golanguagerule.OriginOwn,
				Analyzer: placeholderAnalyzer,
			},
			expected: "cohere-go/nothing-like-a-category",
		},
		{
			name: "a port with no upstream name",
			goRule: golanguagerule.Rule{
				Name:     "cohere-go/printf",
				Origin:   golanguagerule.OriginVet,
				Analyzer: placeholderAnalyzer,
			},
			expected: "names no upstream rule",
		},
		{
			name: "a rule with no analyzer",
			goRule: golanguagerule.Rule{
				Name:         "cohere-go/printf",
				Origin:       golanguagerule.OriginVet,
				UpstreamName: "printf",
			},
			expected: "has no analyzer",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			_, buildError := buildGoRows([]golanguagerule.Rule{testCase.goRule}, nil)
			if buildError == nil || !strings.Contains(buildError.Error(), testCase.expected) {
				test.Fatalf("buildGoRows refused with %v, expected an error naming %q", buildError, testCase.expected)
			}
		})
	}
}
