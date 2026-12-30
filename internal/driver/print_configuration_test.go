package driver

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A reader not known to the command must work just like today's readers, without registering global
// test state. Its split also supplies an off rule's key, which must not leak into this file's settings.
func TestPrintConfigurationSettingsReaders(test *testing.T) {
	test.Parallel()
	base := rule.OptionsBase{Settings: map[string]json.RawMessage{
		"future-plugin": json.RawMessage(`{"read":"yes","off":"no"}`),
		"unregistered":  json.RawMessage(`{"ignored":true}`),
	}}
	registrations := []rule.SettingsRegistration{{
		Namespaces: []string{"future-plugin", "future-alias"},
		Split: func(raw []byte) (map[string]json.RawMessage, error) {
			var keys map[string]json.RawMessage
			if decodeError := json.Unmarshal(raw, &keys); decodeError != nil {
				return nil, decodeError
			}
			return map[string]json.RawMessage{
				"future/read": json.RawMessage(`{"read":` + string(keys["read"]) + `}`),
				"future/off":  json.RawMessage(`{"off":` + string(keys["off"]) + `}`),
			}, nil
		},
	}}
	resolved := settings.Resolved{Rules: map[string]settings.RuleSetting{
		"future/read": {Severity: settings.SeverityWarn},
		"future/off":  {Severity: settings.SeverityOff},
	}}
	fileSettings, settingsForFileError := settingsForFile(base, resolved, registrations)
	if settingsForFileError != nil {
		test.Fatal(settingsForFileError)
	}
	if len(fileSettings) != 1 || string(fileSettings["future-plugin"]) != `{"read":"yes"}` {
		test.Errorf("registered settings = %s", fileSettings)
	}
	resolved.Rules["future/read"] = settings.RuleSetting{Severity: settings.SeverityOff}
	fileSettings, settingsForFileError = settingsForFile(base, resolved, registrations)
	if settingsForFileError != nil || len(fileSettings) != 0 {
		test.Errorf("settings without a reader = %s, %v", fileSettings, settingsForFileError)
	}
}

// `--print-configuration` names the project's runtimes and whether the file asked about is one of each one's roots:
// by a glob, by the directive its prologue opens with, or by neither. A string that is no prologue directive, sitting
// below code, roots nothing (#zbed9xx).
func TestPrintConfigurationNamesTheRuntimesAFileRoots(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	settings := `{"extends":"cohere:adamic","runtimes":{` +
		`"WebBrowser":{"configuration":"tsconfig.json","roots":[{"directive":"use client"}]},` +
		`"Node":{"configuration":"tsconfig.json","roots":["tools/**"]}}}`
	tsconfig := `{"compilerOptions":{"target":"ES2022","module":"ESNext","lib":["ES2022"],"strict":true},` +
		`"include":["**/*.ts"]}`
	writeTree(test, root, map[string]string{
		"tsconfig.json":   tsconfig,
		"Client.ts":       "'use client';\nexport const client = 1;\n",
		"Late.ts":         "export const late = 1;\n'use client';\n",
		"tools/Script.ts": "export const script = 1;\n",
		"Cohere.ts":       settings_fixture.CohereTypeScript(settings),
	})
	rooted := func(file string) map[string]bool {
		test.Helper()
		output, code := runInProcess(test, root, nil, "--print-configuration", file)
		if code != 0 {
			test.Fatalf("print-configuration %s: exit %d\n%s", file, code, output)
		}
		var document struct {
			Runtimes []printedRuntime `json:"runtimes"`
		}
		if decodeError := json.Unmarshal([]byte(output), &document); decodeError != nil {
			test.Fatalf("JSON: %v\n%s", decodeError, output)
		}
		answers := map[string]bool{}
		for _, runtime := range document.Runtimes {
			if !strings.HasSuffix(runtime.Configuration, "/tsconfig.json") || len(runtime.Roots) != 1 {
				test.Errorf("%s printed as %+v", runtime.Name, runtime)
			}
			answers[runtime.Name] = runtime.Root
		}
		return answers
	}
	for file, want := range map[string]map[string]bool{
		"Client.ts":       {"Node": false, "WebBrowser": true},
		"Late.ts":         {"Node": false, "WebBrowser": false},
		"tools/Script.ts": {"Node": true, "WebBrowser": false},
	} {
		if got := rooted(file); !reflect.DeepEqual(got, want) {
			test.Errorf("%s roots %v, want %v", file, got, want)
		}
	}
}
