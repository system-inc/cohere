//go:build cohere_rules

package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// structureNetworkServiceModule is the module cohere:system-inc/structure names as the rule's networkServiceModule.
const structureNetworkServiceModule = "@structure/source/services/network/NetworkService"

// networkServiceSettings is the fixture's settings with structure/network-no-direct-fetch naming moduleName as the
// module its NetworkService lives in. The fixture's settings extend Structure's set, so a module other than the set's
// is a departure and gives its reason.
func networkServiceSettings(moduleName string) string {
	departures := ""
	if moduleName != structureNetworkServiceModule {
		departures = `"departures":{"structure/network-no-direct-fetch":"The fixture names another module."},`
	}
	return settings_fixture.CohereTypeScript(`{` + departures + `"rules":{"structure/network-no-direct-fetch":` +
		`["error",{"networkServiceModule":"` + moduleName + `"}]}}`)
}

// networkServiceFetchFinding is the finding the rule gives the fixture's one call to fetch, as `--json` writes it,
// after the fixture's root.
const networkServiceFetchFinding = `/source/Load.ts","line":2,"column":12,"severity":"error",` +
	`"rule":"structure/network-no-direct-fetch"`

// The module structure/network-no-direct-fetch reads NetworkService from is an option of the file's own settings
// (#930a4x9), so an edit naming another module, with every source file unchanged, moves the rule's verdict on a file
// whose findings are on record: the settings are in the file's findings key, and the module the option names is in
// the rule's program fingerprint. A warm run after each edit gives what a cold one does, the finding going when the
// option names a module that exports no NetworkService and coming back when it names Structure's again.
func TestAChangedNetworkServiceModuleMovesTheFetchRulesCachedVerdict(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("tsconfig.json", `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",`+
		`"module":"esnext","moduleResolution":"bundler","incremental":true,`+
		`"tsBuildInfoFile":".cache/ts/tsconfig.tsbuildinfo","paths":{"@structure/*":["./source/structure/*"]}},`+
		`"include":["source"]}`)
	fixture.write("Cohere.ts", networkServiceSettings(structureNetworkServiceModule))
	fixture.write("source/structure/source/services/network/NetworkService.ts", "export class NetworkService {}\n")
	fixture.write("source/structure/source/services/network/NetworkCache.ts", "export class NetworkCache {}\n")
	fixture.write("source/Load.ts", "export async function load(url: string) {\n    return fetch(url);\n}\n")
	fixture.commit()
	ruleSettingsCacheRecord(fixture)

	requireFetchVerdict := func(change string, wantFinding bool) {
		test.Helper()
		warm, warmExit := fixture.run(true, "--no-fix", "--json")
		cold, coldExit := fixture.run(false, "--no-fix", "--json")
		if ruleSettingsCacheFindings(warm) != ruleSettingsCacheFindings(cold) || warmExit != coldExit {
			test.Errorf("after %s the warm run differs from a cold one (exit %d against %d):\n--- warm\n%s\n"+
				"--- cold\n%s", change, warmExit, coldExit, warm, cold)
		}
		if strings.Contains(warm, networkServiceFetchFinding) != wantFinding {
			test.Errorf("after %s the warm run's finding on the fetch is %t, want %t:\n%s", change,
				strings.Contains(warm, networkServiceFetchFinding), wantFinding, warm)
		}
		ruleSettingsCacheRecord(fixture)
	}

	requireFetchVerdict("recording under Structure's NetworkService module", true)
	fixture.write("Cohere.ts", networkServiceSettings("@structure/source/services/network/NetworkCache"))
	requireFetchVerdict("the option named a module that exports no NetworkService", false)
	fixture.write("Cohere.ts", networkServiceSettings(structureNetworkServiceModule))
	requireFetchVerdict("the option named Structure's NetworkService module again", true)
}
