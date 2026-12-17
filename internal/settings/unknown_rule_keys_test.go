package settings

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A rule key that reaches no registered rule is refused at load, naming the key and the file (#yv90vjs). It
// loaded before, resolved to nothing, and the run read green with the ruling applied nowhere; only `--verbose`
// said so, and only of top-level keys.
func TestARuleKeyThatReachesNoRuleIsRefused(test *testing.T) {
	test.Parallel()
	registered := []string{"no-console", "no-unused-vars"}

	// The passing cases first, so every refusal below is shown to come from the check under test rather than
	// from a fixture that never loaded.
	for name, contents := range map[string]string{
		"a known key loads": `{"rules": {"no-console": "error"}}`,
		"a key qualifying a registered name on a slash boundary loads": `{"rules": {
			"@typescript-eslint/no-unused-vars": "error", "nexus/no-console": "off"}}`,
		"unused-disable, the linter's setting, loads at top level and in an override": `{
			"rules": {"unused-disable": "warn"},
			"overrides": [{"files": ["**/*.test.ts"], "rules": {"unused-disable": "off"}}]}`,
		"consistency-no-abbreviated-folder-name, discovery's folder check, loads on and off with a reason": `{
			"rules": {"consistency-no-abbreviated-folder-name": "off"},
			"reasons": {"consistency-no-abbreviated-folder-name": "Off until its census turns it on (#zyq63kk)."}}`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			directory := writeConfigs(test, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(contents)})
			settingsPath := filepath.Join(directory, "Cohere.ts")
			if _, loadForError := LoadFor(settingsPath, "", "", registered); loadForError != nil {
				test.Fatalf("a key that reaches a rule was refused: %v", loadForError)
			}
		})
	}

	for name, testCase := range map[string]struct {
		files map[string]string
		// refusedIn is the file the refusal must name, relative to the directory.
		refusedIn string
		want      string
	}{
		"an unknown key under rules": {
			files: map[string]string{
				"Cohere.ts": settings_fixture.CohereTypeScript(
					`{"rules": {"no-console": "error", "nexus/no-such-rule": "error"}}`,
				),
			},
			refusedIn: "Cohere.ts",
			want:      `names "nexus/no-such-rule" under "rules"`,
		},
		"an unknown key inside an override": {
			files: map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules": {"no-console": "error"},
				"overrides": [{"files": ["**/*.ts"], "rules": {"no-console": "error"}},
					{"files": ["**/*.test.ts"], "rules": {"no-such-rule": "warn"}}]}`)},
			refusedIn: "Cohere.ts",
			want:      `override 1 names "no-such-rule" under "rules"`,
		},
		"an unknown key turned off": {
			files: map[string]string{
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules": {"no-such-rule": "off"}}`),
			},
			refusedIn: "Cohere.ts",
			want:      `names "no-such-rule" under "rules"`,
		},
		// The match falls on a slash boundary, as the resolver's does, so a key ending in part of a name reaches
		// nothing.
		"a key that is the tail of a registered name": {
			files: map[string]string{
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules": {"unused-vars": "error"}}`),
			},
			refusedIn: "Cohere.ts",
			want:      `names "unused-vars" under "rules"`,
		},
		"an unknown key in a file the project extends": {
			files: map[string]string{
				"base.json": `{"rules": {"no-console": "error", "no-such-rule": "error"}}`,
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "./base.json"}`),
			},
			refusedIn: "base.json",
			want:      `names "no-such-rule" under "rules"`,
		},
		"every unknown key of one block, sorted": {
			files: map[string]string{
				"Cohere.ts": settings_fixture.CohereTypeScript(
					`{"rules": {"zeta/missing": "error", "alpha/missing": "warn"}}`,
				),
			},
			refusedIn: "Cohere.ts",
			want:      `names "alpha/missing", "zeta/missing" under "rules"`,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			directory := writeConfigs(test, testCase.files)
			_, loadForError := LoadFor(filepath.Join(directory, "Cohere.ts"), "", "", registered)
			if loadForError == nil {
				test.Fatal("a key that reaches no registered rule loaded")
			}
			for _, want := range []string{testCase.want, filepath.Join(directory, testCase.refusedIn)} {
				if !strings.Contains(loadForError.Error(), want) {
					test.Fatalf("refused, but not naming %q:\n  %v", want, loadForError)
				}
			}
		})
	}
}

// Load knows no registered names, so it has nothing to judge a key against and refuses none. Every load the
// command makes goes through LoadFor.
func TestLoadWithoutTheRegistryJudgesNoKey(test *testing.T) {
	test.Parallel()
	directory := writeConfigs(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules": {"no-such-rule": "error"}}`),
	})
	loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
}
