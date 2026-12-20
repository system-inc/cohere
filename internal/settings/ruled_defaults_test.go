package settings

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// Kirk ruled on #c9vmphb that every rule lands on at error unless it is covered by a stricter rule, inapplicable,
// or his named exception, so the carried sets turn on what his ruling turned on. These read the real embedded sets
// through each tier a project extends, so a later off that undoes the ruling fails here by name.
func TestKirksRulingTurnsTheseOnInEveryTier(test *testing.T) {
	test.Parallel()
	for _, tier := range []string{"cohere:typescript", "cohere:system-inc/structure", "cohere:system-inc/base"} {
		directory := writeConfigs(test, map[string]string{
			"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "` + tier + `"}`),
		})
		loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
		resolved := loaded.Resolve(filepath.Join(directory, "source/modules/commerce/CommerceModule.ts"))
		for _, rule := range []string{
			"@typescript-eslint/no-dynamic-delete",
			"@typescript-eslint/unbound-method",
			"class-methods-use-this",
		} {
			status, setting := resolved.StatusOf(rule)
			if status != StatusEnabled || setting.Severity != SeverityError {
				test.Errorf("%s under %s is status %d at severity %v, want enabled at error", rule, tier, status,
					setting.Severity)
			}
		}
	}
}

// class-methods-use-this is on for private members alone, overrides ignored, as Kirk ruled: its options are the
// set's, so a later edit that widens or drops the scope fails here.
func TestClassMethodsUseThisJudgesPrivateMembersAlone(test *testing.T) {
	test.Parallel()
	directory := writeConfigs(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "cohere:typescript"}`),
	})
	loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
	elements := loaded.Resolve(filepath.Join(directory, "source/Thing.ts")).RawOptionsFor("class-methods-use-this")
	const want = `{"privateMembersOnly":true,"ignoreOverrideMethods":true}`
	if len(elements) != 1 || compactJson(elements[0]) != want {
		test.Errorf("class-methods-use-this's options are %s, want the set's %s", elements, want)
	}
}
