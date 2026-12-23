package settings

import (
	"path/filepath"
	"testing"
)

// TestPathsMatchingTheSameOverridesShareOneResolution covers the memo (#9jpmqm9). Two paths matching the
// same overrides resolve to one shared answer, and a path matching a different set gets its own, with the
// settings each set implies: the memo may save the copy, never change the result.
func TestPathsMatchingTheSameOverridesShareOneResolution(test *testing.T) {
	test.Parallel()
	configuration := &Configuration{
		Rules: map[string]RuleSetting{"no-var": {Severity: SeverityError}, "eqeqeq": {Severity: SeverityError}},
		Overrides: []Override{
			{Files: []string{"modules/**"}, Rules: map[string]RuleSetting{"no-var": {Severity: SeverityOff}}},
			{Files: []string{"**/*.Test.ts"}, Rules: map[string]RuleSetting{"eqeqeq": {Severity: SeverityWarn}}},
		},
	}

	first := configuration.Resolve("modules/a.ts")
	second := configuration.Resolve("modules/b.ts")
	tested := configuration.Resolve("modules/c.Test.ts")
	unmatched := configuration.Resolve("source/d.ts")

	if first.Identity() == nil || first.Identity() != second.Identity() {
		test.Fatalf(
			"two paths matching the same override resolved apart: %v and %v",
			first.Identity(),
			second.Identity(),
		)
	}
	if tested.Identity() == first.Identity() ||
		unmatched.Identity() == first.Identity() ||
		tested.Identity() == unmatched.Identity() {
		test.Fatal("paths matching different overrides shared a resolution")
	}

	for _, check := range []struct {
		resolved Resolved
		rule     string
		want     Status
	}{
		{second, "no-var", StatusScopedOff},
		{second, "eqeqeq", StatusEnabled},
		{tested, "no-var", StatusScopedOff},
		{unmatched, "no-var", StatusEnabled},
	} {
		if status, _ := check.resolved.StatusOf(check.rule); status != check.want {
			test.Errorf("%s is %v, want %v", check.rule, status, check.want)
		}
	}
	if setting := tested.Rules["eqeqeq"]; setting.Severity != SeverityWarn {
		test.Errorf("the second override did not apply on top of the first: eqeqeq is %v", setting.Severity)
	}
}

// TestDetectedSetsVariantsNeverShareAResolution is the zero-config case @system_cohere_lint_sets named. A React
// file and a Node file can match the same overrides and still resolve through different variants of the detected sets,
// so the memo lives per variant, after the dispatch, and the two never share an answer.
//
// Not parallel: withDetectedSetsForTest swaps the package-level detected sets for the length of the test.
func TestDetectedSetsVariantsNeverShareAResolution(test *testing.T) {
	withDetectedSetsForTest(test)
	root := test.TempDir()
	component := filepath.Join(root, "source", "Button.tsx")
	server := filepath.Join(root, "server", "index.ts")
	loaded, loadDetectedSetsError := LoadDetectedSets(filepath.Join(root, "Cohere.ts"), "", "", nil, DetectedSets{
		ReactFiles:      map[string]bool{component: true},
		TailwindSkipped: "no Tailwind stylesheet",
	})
	if loadDetectedSetsError != nil {
		test.Fatal(loadDetectedSetsError)
	}

	// Resolved twice each, so a memo shared across variants would hand the second ask the first's answer.
	for range 2 {
		react, node := loaded.Resolve(component), loaded.Resolve(server)
		if react.Identity() == node.Identity() {
			test.Fatal("a React file and a Node file shared one resolution across variants of the detected sets")
		}
		if !react.Enabled("react/no-danger") || node.Enabled("react/no-danger") {
			test.Fatalf("react/no-danger: %v in the React file and %v in the Node file, want only the first",
				react.Enabled("react/no-danger"), node.Enabled("react/no-danger"))
		}
	}
}

// A path asked about before the nested repositories are attached was resolved by the run's own settings, and is
// resolved by its repository's once they are: the answer kept for it before is dropped, not handed out (#t6fjv4v).
func TestAPathIsResolvedAgainOnceItsRepositoryIsAttached(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	nested := filepath.Join(root, "libraries", "base")
	settingsFile := filepath.Join(nested, "Cohere.ts")
	path := filepath.Join(nested, "source", "a.ts")
	configuration := &Configuration{
		Root:  root,
		Rules: map[string]RuleSetting{"no-var": {Severity: SeverityError}},
	}
	if before := configuration.Resolve(path); !before.Enabled("no-var") || before.SettingsFile != "" {
		test.Fatalf("before the repository is attached the run's own settings resolve the file, and gave %v", before)
	}

	configuration.AttachNested([]NestedRepository{{
		Directory:    nested,
		SettingsFile: settingsFile,
		Configuration: &Configuration{
			Root:  nested,
			Rules: map[string]RuleSetting{"no-var": {Severity: SeverityOff}},
		},
	}})

	// Twice, so the answer kept after the first ask is read too.
	for range 2 {
		if after := configuration.Resolve(path); after.Enabled("no-var") || after.SettingsFile != settingsFile {
			test.Fatalf("the repository's own settings turn no-var off for the file, and it resolved to %v", after)
		}
	}
}
