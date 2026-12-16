package settings

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// Kirk ruled on #c9vmphb that every rule lands on at error unless it is covered by a stricter rule, inapplicable,
// or his named exception, so the house sets turn on what his ruling turned on. These read the real embedded sets
// through each tier a project extends, so a later off that undoes the ruling fails here by name.
func TestKirksRulingTurnsTheseOnInEveryTier(test *testing.T) {
	test.Parallel()
	for _, tier := range []string{"cohere:typescript", "cohere:system-inc/structure", "cohere:system-inc/base"} {
		directory := writeConfigs(test, map[string]string{
			"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "` + tier + `"}`),
		})
		loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
		resolved := loaded.Resolve(filepath.Join(directory, "source/modules/commerce/CommerceModule.ts"))
		for _, rule := range []string{"@typescript-eslint/no-dynamic-delete"} {
			status, setting := resolved.StatusOf(rule)
			if status != StatusEnabled || setting.Severity != SeverityError {
				test.Errorf("%s under %s is status %d at severity %v, want enabled at error", rule, tier, status,
					setting.Severity)
			}
		}
	}
}
