//go:build cohere_rules

package driver

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// TestARelinterDecodesARulesOptionsOnceForEachSettingsResult: files the settings resolve alike share one decoding of
// their rules' options, and a file an override gives other options is judged by those. Decoded again for every pass
// over every file, options were 21 of the 45 seconds the fix phase asked rules for on a project of 2,500 files to fix.
func TestARelinterDecodesARulesOptionsOnceForEachSettingsResult(test *testing.T) {
	test.Parallel()
	const name = "nexus/consistency-no-iso-string-date-cut"
	files := map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(fmt.Sprintf(
			"{ \"extends\": \"./NexusCohere.jsonc\", \"rules\": { %q: [\"error\", {\"said\": \"everywhere\"}] }, "+
				"\"overrides\": [{ \"files\": [\"special/**\"], \"rules\": { %q: [\"error\", {\"said\": \"special\"}] } }] }\n",
			name, name)),
		"NexusCohere.jsonc": "{}\n",
		"special/File.ts":   "export const special = 1;\n",
	}
	for index := range 10 {
		files[fmt.Sprintf("source/File%d.ts", index)] = "export const value = 1;\n"
	}
	graph, directory := buildNarrowFixtureGraph(test, files)
	location := projectLocation{
		Root:                      directory,
		ConfigurationFileName:     filepath.Join(directory, "tsconfig.json"),
		LintConfigurationFileName: filepath.Join(directory, "Cohere.ts"),
	}
	if _, configureError := configureLint(isolatedInvocation(), graph, location, nil); configureError != nil {
		test.Fatal(configureError)
	}
	decoded := map[string]int{}
	ran := map[string]int{}
	graph.RuleOptions = settings.OptionsRegistry{name: {Decode: func(raw json.RawMessage) (rule.Bound, error) {
		decoded[string(raw)]++
		return rule.Bound{Traits: rule.Traits{Name: name}, Run: func(rule.Context) rule.Listeners {
			ran[string(raw)]++
			return nil
		}}, nil
	}}}

	asked := newRelinter(graph, []rule.Entry{{Traits: rule.Traits{Name: name}}}, noCrash(test))
	for range 3 {
		for fileName := range files {
			if filepath.Ext(fileName) != ".ts" || fileName == "Cohere.ts" {
				continue
			}
			if _, askError := asked.proposals(filepath.Join(directory, fileName), files[fileName]); askError != nil {
				test.Fatal(askError)
			}
		}
	}

	if len(decoded) != 2 {
		test.Fatalf("options were decoded for %d settings results, want 2: %v", len(decoded), decoded)
	}
	for raw, count := range decoded {
		want := 30
		if raw == `{"said":"special"}` || raw == `{"said": "special"}` {
			want = 3
		}
		if count != 1 || ran[raw] != want {
			test.Errorf("%s was decoded %d times and judged %d texts, want once and %d", raw, count, ran[raw], want)
		}
	}
}
