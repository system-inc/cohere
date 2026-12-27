package registry

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// fetchOptionsRule is the rule whose networkServiceModule option these tests load through the real config layer.
const fetchOptionsRule = "structure/network-no-direct-fetch"

// fetchOptionsSkip is the note the rule skips a file with when its settings name no NetworkService module.
const fetchOptionsSkip = rule.SkippedNotePrefix + "the settings name no NetworkService module (networkServiceModule)"

// fetchOptionsFiles is a project that maps Structure, whose NetworkService module exports the class, beside a module
// of Structure's that doesn't, and a file calling fetch.
var fetchOptionsFiles = map[string]string{
	"tsconfig.json": `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@structure/*": ["./libraries/structure/*"] }
	},
	"include": ["**/*.ts"]
}`,
	"globals.d.ts": "declare function fetch(input: string): Promise<unknown>;\n",
	"libraries/structure/source/services/network/NetworkService.ts": "export class NetworkService {}\n",
	"libraries/structure/source/services/network/NetworkCache.ts":   "export class NetworkCache {}\n",
	"source/Probe.ts": "export async function load(url: string) {\n    return fetch(url);\n}\n",
}

// TestTheFetchRuleReadsTheNetworkServiceItsSettingsName: the module networkServiceModule names reaches the rule
// through the real config layer, so one program's verdict on one unchanged file moves with the option alone. A bare
// severity names no module and the file is skipped, with the skip named; the module NetworkService lives in reports;
// a module that exports no NetworkService is quiet (#930a4x9).
func TestTheFetchRuleReadsTheNetworkServiceItsSettingsName(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name     string
		value    string
		want     []string
		wantSkip int
	}{
		{"a bare severity", `"error"`, nil, 1},
		{
			"Structure's NetworkService module",
			`["error", {"networkServiceModule": "@structure/source/services/network/NetworkService"}]`,
			[]string{"noDirectFetch"}, 0,
		},
		{
			"a module that exports no NetworkService",
			`["error", {"networkServiceModule": "@structure/source/services/network/NetworkCache"}]`,
			nil, 0,
		},
	}
	for _, optionsCase := range cases {
		test.Run(optionsCase.name, func(test *testing.T) {
			test.Parallel()
			bound, decodeError := optionsThroughTheConfigurationLayer(test, fetchOptionsRule, optionsCase.value)
			if decodeError != nil {
				test.Fatalf("%s refused %s: %v", fetchOptionsRule, optionsCase.value, decodeError)
			}
			result := rule_testing.RunTypedVerbatimFilesBound(test, bound, fetchOptionsFiles, "source/Probe.ts")
			if optionsCase.want == nil {
				rule_testing.ExpectClean(test, result)
			} else {
				rule_testing.ExpectFindings(test, result, optionsCase.want...)
			}
			if result.Notes[fetchOptionsSkip] != optionsCase.wantSkip {
				test.Errorf("the skip %q counted %d, want %d (all: %v)", fetchOptionsSkip,
					result.Notes[fetchOptionsSkip], optionsCase.wantSkip, result.Notes)
			}
		})
	}
}

// TestTheStructureSetNamesTheFetchRulesNetworkService: cohere:system-inc/structure gives the rule the module its
// NetworkService lives in, so a project extending it reports a direct fetch, read through the project fixture, which
// names no option of its own.
func TestTheStructureSetNamesTheFetchRulesNetworkService(test *testing.T) {
	test.Parallel()
	loaded, loadError := settings.Load(projectConfigurationPath())
	if loadError != nil {
		test.Fatalf("loading the project config: %v", loadError)
	}
	resolved := loaded.Resolve(filepath.Join(loaded.Root, "source", "Probe.ts"))
	bound, decodeError := Options().Decode(fetchOptionsRule, resolved.RawOptionsFor(fetchOptionsRule))
	if decodeError != nil {
		test.Fatalf("%s refused the set's options: %v", fetchOptionsRule, decodeError)
	}
	result := rule_testing.RunTypedVerbatimFilesBound(test, bound, fetchOptionsFiles, "source/Probe.ts")
	rule_testing.ExpectFindings(test, result, "noDirectFetch")
}

// TestTheFetchRuleRefusesAModuleNoFileImports: a networkServiceModule holding whitespace is no specifier a program's
// `paths` map, so it is refused through the real config layer, naming the rule and the value, rather than loading and
// leaving every file's gate shut.
func TestTheFetchRuleRefusesAModuleNoFileImports(test *testing.T) {
	test.Parallel()
	value := `["error", {"networkServiceModule": "@structure/source/services/network/Network Service"}]`
	_, decodeError := optionsThroughTheConfigurationLayer(test, fetchOptionsRule, value)
	if decodeError == nil {
		test.Fatalf("%s loaded %s, which no file imports", fetchOptionsRule, value)
	}
	for _, want := range []string{
		fetchOptionsRule,
		`networkServiceModule is "@structure/source/services/network/Network Service"`,
	} {
		if !strings.Contains(decodeError.Error(), want) {
			test.Errorf("the refusal does not name %q, so the author cannot tell what to fix: %v", want, decodeError)
		}
	}
}
