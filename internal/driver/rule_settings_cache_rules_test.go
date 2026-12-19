//go:build cohere_rules

package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// `--verbose` names each trust a guard withdraws, once, with the first file the guard is off for and the override
// that does it (#pcdwwnr): adamic/single-spread and adamic/no-type-predicate both trust adamic/no-optional-widening,
// which an override turns off for source/nested/.
func TestVerboseNamesEachWithdrawnTrust(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"extends": ["cohere:typescript"], `+
		`"rules": {"adamic/single-spread": "error", "adamic/no-type-predicate": "error", `+
		`"adamic/no-optional-widening": "error", "adamic/no-hidden-key-write": "error"}, "overrides": [`+
		`{"files": ["source/nested/**"], "rules": {"adamic/no-optional-widening": "off"}}]}`))
	fixture.commit()
	output, _ := fixture.run(false, "--no-fix")
	for _, trusting := range []string{"adamic/no-type-predicate", "adamic/single-spread"} {
		want := "  trust withdrawn: " + trusting + " trusts adamic/no-optional-widening to be on for every linted " +
			"file, and the settings turn it off for `source/nested/b.ts` by the override for `source/nested/**` in " +
			"`Cohere.ts`\n"
		if strings.Count(output, want) != 1 {
			test.Errorf("--verbose doesn't name %s's withdrawn trust once (%q):\n%s", trusting, want, output)
		}
	}
	if strings.Contains(output, "trusts adamic/no-hidden-key-write") {
		test.Errorf("--verbose names a trust adamic/no-hidden-key-write, on for every file, doesn't withdraw:\n%s",
			output)
	}
}
