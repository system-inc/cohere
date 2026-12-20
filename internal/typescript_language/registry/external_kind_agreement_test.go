package registry

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// externalKindAgreementFile is where each agreement row's kind is written.
const externalKindAgreementFile = "/repository/source/HttpMethod.ts"

// externalKindAgreementSource is a kind named kind, its values, and the type alias that reads them as a union, which
// is what makes the constant a kind for nexus/consistency-no-uppercase-initialism.
func externalKindAgreementSource(kind string, values string) string {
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

// TestExternalKindNameSatisfiesBothKindRules pins the agreement between the two rules that read a kind's name.
// External goes right before the role word it describes, so another system's spellings take `...ExternalKind`:
// nexus/consistency-no-uppercase-initialism leaves the keys and values of a kind so named (rule.IsExternalKindName),
// and nexus/consistency-require-type-suffix passes it, since it ends in `Kind`, and refuses External after the role
// word. Each row runs both registered rules over one program's files: the name both ask for is quiet in both, each
// other name is reported by the rule whose shape it misses, and the name either rule offers for another system's
// spellings is the quiet one.
func TestExternalKindNameSatisfiesBothKindRules(test *testing.T) {
	test.Parallel()

	initialism := registeredRuleNamed(test, "nexus/consistency-no-uppercase-initialism")
	typeSuffix := registeredRuleNamed(test, "nexus/consistency-require-type-suffix")
	// A kind of `GET` and `POST` the initialism rule judges is told of each at its key and at its value.
	capitalizedKeysAndValues := []string{
		"uppercaseInitialismKind", "uppercaseInitialismKind",
		"uppercaseInitialismKind", "uppercaseInitialismKind",
	}
	values := "{ GET: 'GET', POST: 'POST' }"

	cases := []struct {
		name          string
		sourceText    string
		initialismIds []string
		typeSuffixIds []string
		// typeSuffixSays and initialismSays are what the first finding of each rule says, where a row pins it.
		typeSuffixSays string
		initialismSays string
	}{
		{
			name:       "another system's spellings named ExternalKind",
			sourceText: externalKindAgreementSource("HttpMethodExternalKind", values),
		},
		{
			name:           "another system's spellings named Kind",
			sourceText:     externalKindAgreementSource("HttpMethodKind", values),
			initialismIds:  capitalizedKeysAndValues,
			initialismSays: "name the kind HttpMethodExternalKind,",
		},
		{
			name:          "the project's spellings named neither Kind nor ExternalKind",
			sourceText:    externalKindAgreementSource("Operator", "{ Add: 'Add', Subtract: 'Subtract' }"),
			typeSuffixIds: []string{"noConstEnumSuffix"},
		},
		// The next two kinds are left by the initialism rule through their paired aliases, `HttpMethodExternalType` and
		// `HttpMethodKindExternalType`, each ending in ExternalType, an External contract's name, whose read of a kind
		// says its values are another system's. The type suffix rule names the one spelling that needs no such read.
		{
			name:           "another system's spellings named External without Kind",
			sourceText:     externalKindAgreementSource("HttpMethodExternal", values),
			typeSuffixIds:  []string{"noConstEnumSuffix"},
			typeSuffixSays: `Rename to "HttpMethodExternalKind"`,
		},
		{
			name:           "another system's spellings named with External after Kind",
			sourceText:     externalKindAgreementSource("HttpMethodKindExternal", values),
			typeSuffixIds:  []string{"externalAfterRoleWord", "externalAfterRoleWord"},
			typeSuffixSays: `spell it "HttpMethodExternalKind"`,
		},
		{
			name:          "a look-alike of the ExternalKind ending",
			sourceText:    externalKindAgreementSource("HttpMethodExternalKindish", values),
			initialismIds: capitalizedKeysAndValues,
			typeSuffixIds: []string{"noConstEnumSuffix"},
		},
		{
			name:           "ExternalKind alone, a kind of the project's",
			sourceText:     externalKindAgreementSource("ExternalKind", values),
			initialismIds:  capitalizedKeysAndValues,
			initialismSays: "name the kind ExternalExternalKind,",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			initialismResult := rule_testing.RunTypedBound(test, initialism.Unconfigured, externalKindAgreementFile,
				testCase.sourceText)
			typeSuffixResult := rule_testing.RunTypedBound(test, typeSuffix.Unconfigured, externalKindAgreementFile,
				testCase.sourceText)
			rule_testing.ExpectFindings(test, initialismResult, testCase.initialismIds...)
			rule_testing.ExpectFindings(test, typeSuffixResult, testCase.typeSuffixIds...)
			if testCase.typeSuffixSays != "" {
				if got := typeSuffixResult.Diagnostics[0].Message.Description; !strings.Contains(
					got,
					testCase.typeSuffixSays,
				) {
					test.Errorf("type suffix message = %q, want it to contain %q", got, testCase.typeSuffixSays)
				}
			}
			if testCase.initialismSays != "" {
				if got := initialismResult.Diagnostics[0].Message.Description; !strings.Contains(
					got,
					testCase.initialismSays,
				) {
					test.Errorf("initialism message = %q, want it to contain %q", got, testCase.initialismSays)
				}
			}
		})
	}
}
