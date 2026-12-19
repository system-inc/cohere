//go:build cohere_rules

package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// The CLI gives a directive the aliases the registry declares and nothing more (#gkw218q, G11 on #nr5nnna):
// Nexus's `nexus/require-await` silences core require-await as the core name does, and `structure/require-await`,
// a rule no plugin has, silences nothing and is reported as unknown, with the registered name. Before, any
// prefix on a core rule's name silenced it by its shape. Each quiet shape follows the reported one.
func TestADirectiveSilencesACoreRuleByItsNameOrItsDeclaredTwin(test *testing.T) {
	test.Parallel()
	for _, shape := range []struct {
		directive string
		reported  bool
	}{
		{"structure/require-await", true},
		{"nexus/require-await", false},
		{"require-await", false},
	} {
		test.Run(shape.directive, func(test *testing.T) {
			test.Parallel()
			root := unusedDisableFixture(test)
			writeTree(test, root, map[string]string{
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules": {
					"nexus/consistency-no-ambiguous-identifier": "off",
					"@typescript-eslint/no-inferrable-types": "off",
					"require-await": "error"
				}}`),
				"source/a.ts": "// eslint-disable-next-line " + shape.directive + " -- the contract is async\n" +
					"export async function handler(): Promise<number> {\n    return 1;\n}\n",
			})
			output, _ := runCohereInProcess(test, root, "--lint", "--no-cache", "--json")
			findings, _ := unusedDisableRecords(test, output)
			missingAwait, unknown := 0, []string{}
			for _, finding := range findings {
				switch {
				case finding.Rule == "require-await":
					missingAwait++
				case finding.MessageId == "ruleNotFound":
					unknown = append(unknown, finding.Message)
				}
			}
			if (missingAwait > 0) != shape.reported {
				test.Fatalf("require-await reported %d findings, want reported %v:\n%s",
					missingAwait, shape.reported, output)
			}
			if !shape.reported {
				if len(unknown) != 0 {
					test.Fatalf("a real spelling was reported unknown: %q", unknown)
				}
				return
			}
			if len(unknown) != 1 || !strings.Contains(unknown[0], "cohere registers this rule as 'require-await'") {
				test.Fatalf("want one unknown-rule finding naming the registered rule, got %q", unknown)
			}
		})
	}
}
