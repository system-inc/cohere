package registry

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// kindExternalAgreementFile is where each agreement row's kind is written.
const kindExternalAgreementFile = "/repository/source/HttpMethod.ts"

// kindExternalAgreementSource is a kind named kind, its values, and the type alias that reads them as a union, which
// is what makes the constant a kind for nexus/consistency-no-uppercase-initialism.
func kindExternalAgreementSource(kind string, values string) string {
	return "export const " + kind + " = " + values + " as const;\n" +
		"export type " + kind + "Type = (typeof " + kind + ")[keyof typeof " + kind + "];\n"
}

// registeredRuleNamed is the registry's entry for name, so the agreement rows run each rule as a config naming it
// would.
func registeredRuleNamed(test *testing.T, name string) rule.Entry {
	test.Helper()
	for _, entry := range All() {
		if entry.Name == name {
			return entry
		}
	}
	test.Fatalf("the registry holds no rule named %s", name)
	return rule.Entry{}
}

// TestKindExternalNameSatisfiesBothKindRules pins the agreement between the two rules that read a kind's name
// (#y65dqzz). nexus/consistency-no-uppercase-initialism leaves the keys and values of a kind named `...External`, and
// nexus/consistency-require-type-suffix asks an enum-shaped const to end in `Kind`, so another system's spellings take
// `...KindExternal`, which each rule reads through rule.IsExternalKindName. Each row runs both registered rules over
// one program's files: the name both ask for is quiet in both, each other name is reported by the rule whose shape
// it misses, and the name require-type-suffix suggests for an External kind is the quiet one.
func TestKindExternalNameSatisfiesBothKindRules(test *testing.T) {
	test.Parallel()

	initialism := registeredRuleNamed(test, "nexus/consistency-no-uppercase-initialism")
	typeSuffix := registeredRuleNamed(test, "nexus/consistency-require-type-suffix")
	// A kind of `GET` and `POST` the initialism rule judges is told of each at its key and at its value.
	capitalizedKeysAndValues := []string{
		"uppercaseInitialismKind", "uppercaseInitialismKind",
		"uppercaseInitialismKind", "uppercaseInitialismKind",
	}

	cases := []struct {
		name            string
		sourceText      string
		initialismIds   []string
		typeSuffixIds   []string
		suggestedByType string
	}{
		{
			name:       "another system's spellings named KindExternal",
			sourceText: kindExternalAgreementSource("HttpMethodKindExternal", "{ GET: 'GET', POST: 'POST' }"),
		},
		{
			name:          "another system's spellings named Kind",
			sourceText:    kindExternalAgreementSource("HttpMethodKind", "{ GET: 'GET', POST: 'POST' }"),
			initialismIds: capitalizedKeysAndValues,
		},
		{
			name:          "the house's spellings named neither Kind nor KindExternal",
			sourceText:    kindExternalAgreementSource("Operator", "{ Add: 'Add', Subtract: 'Subtract' }"),
			typeSuffixIds: []string{"noConstEnumSuffix"},
		},
		{
			name:            "another system's spellings named External without Kind",
			sourceText:      kindExternalAgreementSource("HttpMethodExternal", "{ GET: 'GET', POST: 'POST' }"),
			typeSuffixIds:   []string{"noConstEnumSuffix"},
			suggestedByType: "HttpMethodKindExternal",
		},
		{
			name:          "a look-alike of the External ending",
			sourceText:    kindExternalAgreementSource("HttpMethodKindExternalish", "{ GET: 'GET', POST: 'POST' }"),
			initialismIds: capitalizedKeysAndValues,
			typeSuffixIds: []string{"noConstEnumSuffix"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			initialismResult := rule_testing.RunTypedBound(test, initialism.Unconfigured, kindExternalAgreementFile,
				testCase.sourceText)
			typeSuffixResult := rule_testing.RunTypedBound(test, typeSuffix.Unconfigured, kindExternalAgreementFile,
				testCase.sourceText)
			rule_testing.ExpectFindings(test, initialismResult, testCase.initialismIds...)
			rule_testing.ExpectFindings(test, typeSuffixResult, testCase.typeSuffixIds...)
			if testCase.suggestedByType == "" {
				return
			}
			want := `Rename to "` + testCase.suggestedByType + `"`
			if got := typeSuffixResult.Diagnostics[0].Message.Description; !strings.Contains(got, want) {
				test.Errorf("message = %q, want it to contain %q", got, want)
			}
		})
	}
}
