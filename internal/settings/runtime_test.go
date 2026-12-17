package settings

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A project's own file names its runtimes, and each loads with its tsconfig made absolute and both kinds of root
// decoded, sorted by name.
func TestAProjectsOwnFileDeclaresItsRuntimes(test *testing.T) {
	test.Parallel()

	settingsPath := writeSettingsFiles(test, map[string]string{
		"TypeScriptNode.jsonc": `{}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"runtimes": {
			"Node": {"configuration": "TypeScriptNode.jsonc", "roots": ["**/*.test.ts", "Cohere.ts"]},
			"WebBrowser": {"configuration": "./TypeScriptNode.jsonc", "roots": [{"directive": "use client"}]}
		}}`),
	})
	loaded, loadError := Load(settingsPath)
	if loadError != nil {
		test.Fatal(loadError)
	}

	configuration := filepath.ToSlash(filepath.Join(filepath.Dir(settingsPath), "TypeScriptNode.jsonc"))
	want := []Runtime{
		{
			Name:          "Node",
			Configuration: configuration,
			Roots:         []RuntimeRoot{{Glob: "**/*.test.ts"}, {Glob: "Cohere.ts"}},
			DeclaredIn:    settingsPath,
		},
		{
			Name:          "WebBrowser",
			Configuration: configuration,
			Roots:         []RuntimeRoot{{Directive: "use client"}},
			DeclaredIn:    settingsPath,
		},
	}
	if len(loaded.Runtimes) != len(want) {
		test.Fatalf("loaded %d runtimes, want %d: %+v", len(loaded.Runtimes), len(want), loaded.Runtimes)
	}
	for index, runtime := range loaded.Runtimes {
		if runtime.Name != want[index].Name || runtime.Configuration != want[index].Configuration ||
			runtime.DeclaredIn != want[index].DeclaredIn || len(runtime.Roots) != len(want[index].Roots) {
			test.Fatalf("runtime %d is %+v, want %+v", index, runtime, want[index])
		}
		for rootIndex, root := range runtime.Roots {
			if root != want[index].Roots[rootIndex] {
				test.Errorf("%s root %d is %+v, want %+v", runtime.Name, rootIndex, root, want[index].Roots[rootIndex])
			}
		}
	}

	withoutRuntimes, withoutError := Load(writeSettingsFiles(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules": {}}`),
	}))
	if withoutError != nil || len(withoutRuntimes.Runtimes) != 0 {
		test.Fatalf("a file with no runtimes should load none: %+v, %v", withoutRuntimes.Runtimes, withoutError)
	}
}

// Each way a runtimes block is wrong is refused naming the settings file and the key at fault.
func TestARuntimesBlockThatIsWrongIsRefusedByFileAndKey(test *testing.T) {
	test.Parallel()

	for name, row := range map[string]struct {
		block string
		key   string
	}{
		"a name that is not PascalCase": {
			`{"node": {"configuration": "T.jsonc", "roots": ["a"]}}`, `"runtimes"`,
		},
		"a missing tsconfig": {
			`{"Node": {"configuration": "Missing.jsonc", "roots": ["a"]}}`, `"runtimes.Node.configuration"`,
		},
		"no configuration key": {`{"Node": {"roots": ["a"]}}`, `"runtimes.Node.configuration"`},
		"empty roots":          {`{"Node": {"configuration": "T.jsonc", "roots": []}}`, `"runtimes.Node.roots"`},
		"no roots key":         {`{"Node": {"configuration": "T.jsonc"}}`, `"runtimes.Node.roots"`},
		"an empty glob": {
			`{"Node": {"configuration": "T.jsonc", "roots": [""]}}`, `"runtimes.Node.roots[0]"`,
		},
		"a root object with another key": {
			`{"Node": {"configuration": "T.jsonc", "roots": ["a", {"glob": "b"}]}}`, `"runtimes.Node.roots[1]"`,
		},
		"a root object with two keys": {
			`{"Node": {"configuration": "T.jsonc", "roots": [{"directive": "use client", "glob": "b"}]}}`,
			`"runtimes.Node.roots[0]"`,
		},
		"an empty directive": {
			`{"Node": {"configuration": "T.jsonc", "roots": [{"directive": ""}]}}`, `"runtimes.Node.roots[0]"`,
		},
		"an unknown runtime key": {
			`{"Node": {"configuration": "T.jsonc", "roots": ["a"], "globals": []}}`, `"runtimes.Node.globals"`,
		},
		"an empty block": {`{}`, `"runtimes"`},
		"two names that differ in case alone": {
			`{"Web": {"configuration": "T.jsonc", "roots": ["a"]}, "WEb": {"configuration": "T.jsonc", "roots": ["b"]}}`,
			`"runtimes" names "Web" and "WEb"`,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			settingsPath := writeSettingsFiles(test, map[string]string{
				"T.jsonc":   `{}`,
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"runtimes": ` + row.block + `}`),
			})
			_, loadError := Load(settingsPath)
			if loadError == nil || !strings.Contains(loadError.Error(), settingsPath) ||
				!strings.Contains(loadError.Error(), row.key) {
				test.Fatalf("want a refusal naming %s and %s, got %v", settingsPath, row.key, loadError)
			}
		})
	}
}

// A runtime written twice is refused by name, which a decode into a map would hide by keeping the last.
func TestARuntimeWrittenTwiceIsRefused(test *testing.T) {
	test.Parallel()

	_, runtimesError := runtimesOf(settings_file.Layer{
		Path: "/project/Cohere.ts",
		Raw: settings_file.RawConfiguration{Runtimes: json.RawMessage(
			`{"Node": {"configuration": "a", "roots": ["a"]}, "Node": {"configuration": "b", "roots": ["b"]}}`,
		)},
	})
	if runtimesError == nil || !strings.Contains(runtimesError.Error(), "/project/Cohere.ts") ||
		!strings.Contains(runtimesError.Error(), `"runtimes"`) || !strings.Contains(runtimesError.Error(), `"Node"`) {
		test.Fatalf("a runtime written twice should be refused naming the file and key, got %v", runtimesError)
	}
}

// Only the project's own file writes runtimes: a file it extends would decide for every project extending it.
func TestOnlyTheProjectsOwnFileDeclaresRuntimes(test *testing.T) {
	test.Parallel()

	baseSettingsPath := writeSettingsFiles(test, map[string]string{
		"T.jsonc":   `{}`,
		"Base.json": `{"runtimes": {"Node": {"configuration": "T.jsonc", "roots": ["a"]}}}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "./Base.json"}`),
	})
	_, loadError := Load(baseSettingsPath)
	if loadError == nil || !strings.Contains(loadError.Error(), "Base.json") ||
		!strings.Contains(loadError.Error(), `"runtimes"`) ||
		!strings.Contains(loadError.Error(), "only a project's own file") {
		test.Fatalf("runtimes in an extended file should be refused naming it and the key, got %v", loadError)
	}
}

// Not parallel: it swaps settings_file's set files for a stand-in set through withSetFiles, which every loading test
// would see.
func TestASetMayNotDeclareRuntimes(test *testing.T) {
	withSetFiles(test, map[string]string{
		"declares-runtimes": `{"runtimes": {"Node": {"configuration": "T.jsonc", "roots": ["a"]}}}`,
	})

	_, loadError := Load(writeSettingsFiles(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "cohere:declares-runtimes"}`),
	}))
	if loadError == nil || !strings.Contains(loadError.Error(), "cohere:declares-runtimes") ||
		!strings.Contains(loadError.Error(), `"runtimes"`) {
		test.Fatalf("a set declaring runtimes should be refused naming it and the key, got %v", loadError)
	}
}
