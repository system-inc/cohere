package differential_test

import (
	"testing"

	"github.com/system-inc/cohere/internal/differential"
)

// A slash means different things depending on who wrote it, and getting it wrong does not look like a
// parse failure.
//
// `NormalizeRuleName` had no test at all, which is how a bug survived the fix written for it. The
// original defect collapsed every config key to its plugin, so the configured set became
// `{nexus, structure, typescript}` and every genuine disagreement was excused as not-configured. The
// fix told the two forms apart by looking for a hyphen in the first segment, and that was right for
// every plugin whose name has no hyphen.
//
// **`better-tailwindcss` has one.** So all eight of its rules collapsed to `better-tailwindcss` and
// the family read as unconfigured, which is the same failure in a narrower form. It survived because
// nothing here asserted the plugin-prefixed direction on a hyphenated plugin name.
//
// The next fix looked at the second segment instead, and then dropped the plugin, which merged a
// plugin's rule with core's rule of its name and read single-word rules as message ids (#3yp57wc).
// The key is now the rule as cohere registers it, plugin included, and the gate's plugin spellings
// are translated to cohere's. A message id never reaches this function: ParseCohere takes it off.
func TestNormalizeRuleName(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name  string
		raw   string
		want  string
		notes string
	}{
		{
			name:  "hyphenated plugin prefix",
			raw:   "better-tailwindcss/no-duplicate-classes",
			want:  "better-tailwindcss/no-duplicate-classes",
			notes: "the case that once collapsed an entire family to its plugin name",
		},
		{name: "plain plugin prefix", raw: "nexus/consistency-no-enum", want: "nexus/consistency-no-enum"},
		{
			name:  "the gate's typescript prefix",
			raw:   "typescript/no-unused-vars",
			want:  "@typescript-eslint/no-unused-vars",
			notes: "oxlint's config keys typescript-eslint's rules as typescript/",
		},
		{
			name:  "a single-word rule after its plugin",
			raw:   "react-hooks/refs",
			want:  "react-hooks/refs",
			notes: "once read as rule react-hooks with message id refs",
		},
		{name: "a plugin holding a slash", raw: "@next/next/no-img-element", want: "@next/next/no-img-element"},
		{name: "bare name", raw: "no-debugger", want: "no-debugger"},
		{
			name: "parenthesized plugin",
			raw:  "structure(react-component-no-multiple-primary)",
			want: "structure/react-component-no-multiple-primary",
		},
		{name: "the gate's core plugin", raw: "eslint(no-debugger)", want: "no-debugger"},
		{name: "surrounding space", raw: "  no-debugger  ", want: "no-debugger"},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			got := differential.NormalizeRuleName(testCase.raw)
			if got != testCase.want {
				message := "normalizing %q gave %q, wanted %q"
				if testCase.notes != "" {
					message += " (" + testCase.notes + ")"
				}
				test.Errorf(message, testCase.raw, got, testCase.want)
			}
		})
	}
}
