package settings

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A settings file that names a rule cohere has retired loads as if it didn't, wherever it names it, with the rest of
// what it says in force, and says which rules those are (#6j3ybeq).
func TestARetiredRuleIsLeftOutAndTheRestLoads(test *testing.T) {
	test.Parallel()
	const container = "base/boundary-no-global-container"
	const column = "base/correctness-require-orm-column-declare"
	for name, fixture := range map[string]struct {
		files map[string]string
		want  map[string][]string
	}{
		"on, beside a rule that is": {
			files: map[string]string{"Cohere.ts": `{"rules": {"` + container + `": "error", "no-console": "error"}}`},
			want:  map[string][]string{"Cohere.ts": {container}},
		},
		"off, with a reason": {
			files: map[string]string{"Cohere.ts": `{"rules": {"` + container + `": "off", "no-console": "error"},
				"reasons": {"` + container + `": "This project has its own."}}`},
			want: map[string][]string{"Cohere.ts": {container}},
		},
		"with a departure from a set that had it": {
			files: map[string]string{"Cohere.ts": `{"rules": {"` + container + `": "off", "no-console": "error"},
				"departures": {"` + container + `": "This project has its own."}}`},
			want: map[string][]string{"Cohere.ts": {container}},
		},
		"in a reason and a departure whose rows are gone": {
			files: map[string]string{"Cohere.ts": `{"rules": {"no-console": "error"},
				"reasons": {"` + container + `": "Why."}, "departures": {"` + column + `": "Why."}}`},
			want: map[string][]string{"Cohere.ts": {container, column}},
		},
		"in an override, two of them": {
			files: map[string]string{"Cohere.ts": `{"rules": {"no-console": "error"}, "overrides": [
				{"files": ["a/**"], "rules": {"` + container + `": "off"}},
				{"files": ["b/**"], "rules": {"` + container + `": "off", "` + column + `": "warn"}}]}`},
			want: map[string][]string{"Cohere.ts": {container, column}},
		},
		"under a prefix of its own": {
			files: map[string]string{"Cohere.ts": `{"rules": {
				"ours/` + container + `": "error", "no-console": "error"}}`},
			want: map[string][]string{"Cohere.ts": {"ours/" + container}},
		},
		"in a file the project extends, and in its own": {
			files: map[string]string{
				"base.json": `{"rules": {"` + column + `": "error", "no-console": "error"}}`,
				"Cohere.ts": `{"extends": "./base.json", "rules": {"` + container + `": "error"}}`,
			},
			want: map[string][]string{"base.json": {column}, "Cohere.ts": {container}},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture.files["Cohere.ts"] = settings_fixture.CohereTypeScript(fixture.files["Cohere.ts"])
			directory := writeConfigs(test, fixture.files)
			loaded, loadError := LoadFor(filepath.Join(directory, "Cohere.ts"), "", "", []string{"no-console"})
			if loadError != nil {
				test.Fatal(loadError)
			}
			found := map[string][]string{}
			for _, retired := range loaded.Retired {
				file := filepath.Base(retired.File)
				found[file] = append(found[file], retired.Name)
				if retired.Why == "" {
					test.Errorf("%s says nothing of why it went", retired.Name)
				}
			}
			if len(found) != len(fixture.want) {
				test.Errorf("found %v, want %v", found, fixture.want)
			}
			for file, want := range fixture.want {
				if !slices.Equal(found[file], want) {
					test.Errorf("%s: found %v, want %v", file, found[file], want)
				}
			}
			if loaded.Rules["no-console"].Severity != SeverityError {
				test.Errorf("no-console is %v, want on beside the rule that went", loaded.Rules["no-console"])
			}
			for _, override := range append(loaded.Overrides, Override{Rules: loaded.Rules}) {
				for rule := range override.Rules {
					if strings.HasSuffix(rule, container) || rule == column {
						test.Errorf("%s is still in what the settings say", rule)
					}
				}
			}
		})
	}
}

// Only a rule cohere had is let by: a name nobody ever had is refused beside one, a set naming a retired rule is
// refused as ours to mend, and a load that knows no rules judges none.
func TestOnlyARuleCohereHadIsLeftOut(test *testing.T) {
	test.Parallel()
	const container = "base/boundary-no-global-container"
	directory := writeConfigs(test, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(
		`{"rules": {"` + container + `": "error", "base/boundary-no-global-containr": "error"}}`)})
	path := filepath.Join(directory, "Cohere.ts")
	_, loadError := LoadFor(path, "", "", []string{"no-console"})
	if loadError == nil || !strings.Contains(loadError.Error(), `names "base/boundary-no-global-containr" under`) {
		test.Errorf("a mistyped name beside a retired rule: %v, want it refused alone", loadError)
	}
	set := settings_file.Layer{Path: "cohere:typescript"}
	set.Raw.Rules = map[string]json.RawMessage{container: json.RawMessage(`"error"`)}
	if layer, retired := withoutRetiredRules(set, newRuleReach([]string{"no-console"})); len(retired) != 0 ||
		len(layer.Raw.Rules) != 1 {
		test.Errorf("a set naming a retired rule was read without it (%v), want it left to be refused", retired)
	}
	project := settings_file.Layer{Path: path}
	project.Raw.Rules = map[string]json.RawMessage{container: json.RawMessage(`"error"`)}
	if _, retired := withoutRetiredRules(project, newRuleReach(nil)); len(retired) != 0 {
		test.Errorf("a load that knows no rules left out %v", retired)
	}
	// A name today's registry answers to is today's rule.
	if _, retired := withoutRetiredRules(project, newRuleReach([]string{container})); len(retired) != 0 {
		test.Errorf("a rule cohere has was left out: %v", retired)
	}
}
