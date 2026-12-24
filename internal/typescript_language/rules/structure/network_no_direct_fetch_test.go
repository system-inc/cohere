package structure

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// networkFile is the file most cases judge, an ordinary module of a Structure project.
const networkFile = "source/api/Thing.ts"

// networkServiceFile is where the fixture's `paths` map `@structure/source/services/network/NetworkService`.
const networkServiceFile = "libraries/structure/source/services/network/NetworkService.ts"

// networkTsconfig is a project that reaches Structure by its alias, as every Structure project does.
const networkTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"jsx": "preserve",
		"paths": { "@structure/*": ["./libraries/structure/*"] }
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`

// networkUnmappedTsconfig is a library below Structure: its `paths` map only its own alias, so no
// file of it can import NetworkService.
const networkUnmappedTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@library/*": ["./*"] }
	},
	"include": ["**/*.ts"]
}`

// networkGlobals declares the fetch a browser and a server both give, which ES2022's library leaves
// out, so a fixture's calls name a global as a real project's do.
const networkGlobals = `
declare function fetch(input: string, initial?: unknown): Promise<unknown>;
declare var window: { fetch: typeof fetch };
`

// networkService stands in for Structure's NetworkService module: the class a page requests
// through, its instance, and the one fetch the module is allowed.
const networkService = `
export class NetworkService {
    request(url: string): Promise<unknown> {
        return fetch(url);
    }
}
export const networkService = new NetworkService();
`

// networkFiles is the fixture's Structure program with subject at subjectFile, and each of edits'
// files in place of the fixture's own. An edit to an empty text leaves that file out.
func networkFiles(subjectFile string, subject string, edits map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":    networkTsconfig,
		"globals.d.ts":     networkGlobals,
		networkServiceFile: networkService,
		subjectFile:        subject,
	}
	for name, contents := range edits {
		if contents == "" {
			delete(files, name)
			continue
		}
		files[name] = contents
	}
	return files
}

// structureNetworkServiceModule is the module Structure's set names as the rule's networkServiceModule.
const structureNetworkServiceModule = "@structure/source/services/network/NetworkService"

// structureNetworkOptions is the rule's options as Structure's set gives them, naming its NetworkService module.
var structureNetworkOptions = rule.Configured(NetworkNoDirectFetchOptions{
	NetworkServiceModule: structureNetworkServiceModule,
})

// runNetwork runs the rule on subject at subjectFile in the fixture's Structure program, with edits, under
// Structure's settings.
func runNetwork(test *testing.T, subjectFile string, subject string, edits map[string]string) rule_testing.Result {
	test.Helper()
	return runNetworkGiven(test, subjectFile, subject, edits, structureNetworkOptions)
}

// runNetworkGiven is runNetwork under the options a row gives.
func runNetworkGiven(
	test *testing.T,
	subjectFile string,
	subject string,
	edits map[string]string,
	options rule.Given[NetworkNoDirectFetchOptions],
) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesGiven(test, NetworkNoDirectFetch, networkFiles(subjectFile, subject, edits),
		subjectFile, options)
}

// loadThroughFetch is a module calling fetch bare, the shape every gate case judges.
const loadThroughFetch = "export async function load(url: string) {\n    return fetch(url);\n}\n"

func TestNetworkNoDirectFetchFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		fileName   string
		sourceText string
	}{
		// The three spellings that reach the same primitive. A rule catching only the bare form is
		// worked around by writing window.fetch, which nobody does deliberately and every copied
		// snippet contains.
		{"a bare call", networkFile, loadThroughFetch},
		{
			"through window", networkFile,
			"export async function load(url: string) {\n    return window.fetch(url);\n}\n",
		},
		{
			"through globalThis", networkFile,
			"export async function load(url: string) {\n    return globalThis.fetch(url);\n}\n",
		},
		{
			"awaited", networkFile,
			"export async function load(url: string) {\n    const response = await fetch(url);\n    return response;\n}\n",
		},
		{
			"inside a callback", networkFile,
			"declare function later(callback: () => void): void;\nexport function load(url: string) {\n    later(() => { void fetch(url); });\n}\n",
		},
		// A Structure project's page is what the rule exists for.
		{
			"in a page of a Structure project", "app/page.tsx",
			"export default async function Page() {\n    const response = await fetch('/posts');\n    return <main>{String(response)}</main>;\n}\n",
		},
		// NetworkService is exempt by where it lives, so a file elsewhere named after it is not.
		{"in a file merely named after NetworkService", "app/_services/MyNetworkService.ts", loadThroughFetch},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runNetwork(test, testCase.fileName, testCase.sourceText, nil),
				"noDirectFetch")
		})
	}

	// The gate reads the module's exports through any alias, so a NetworkService the module
	// re-exports from a file of its own opens it as one it declares does.
	test.Run("where the module re-exports NetworkService", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectFindings(test, runNetwork(test, networkFile, loadThroughFetch, map[string]string{
			networkServiceFile: "export { NetworkService } from './internal/NetworkServiceClass';\n",
			"libraries/structure/source/services/network/internal/NetworkServiceClass.ts": networkService,
		}), "noDirectFetch")
	})
}

func TestNetworkNoDirectFetchStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		fileName   string
		sourceText string
	}{
		// The implementation is the one place the raw primitive is allowed, and a rule that
		// forbids the thing it asks people to use is a rule people learn to disable.
		{"inside NetworkService.ts", networkServiceFile, networkService},
		// The module spans internal/: the device id request must use the raw primitive, because
		// NetworkService's request() waits on the very device id it is fetching.
		{
			"inside NetworkService's internal device id",
			"libraries/structure/source/services/network/internal/NetworkServiceDeviceId.ts",
			"export async function requestDeviceId(url: string) {\n    return fetch(url);\n}\n",
		},
		// The decision boundary is "is this the global primitive", and the way to get it wrong is
		// to match the method name. Both of these are somebody's own method.
		{
			"a method named fetch on a service", networkFile,
			"declare const networkService: { fetch(url: string): Promise<unknown> };\nexport async function load(url: string) {\n    return networkService.fetch(url);\n}\n",
		},
		{
			"a method named fetch on an arbitrary object", networkFile,
			"declare const client: { fetch(url: string): Promise<unknown> };\nexport async function load(url: string) {\n    return client.fetch(url);\n}\n",
		},
		{
			"the wrapper being used as intended", networkFile,
			"import { networkService } from '@structure/source/services/network/NetworkService';\nexport async function load(url: string) {\n    return networkService.request(url);\n}\n",
		},
		{"a binding merely named fetch", networkFile, "export const fetchCount = 1;\nexport const Use = fetchCount;\n"},
		{"the word in a string", networkFile, "export const Message = 'fetch(url)';\nexport const Use = Message;\n"},
		{"no calls at all", networkFile, "export const Value = 1;\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runNetwork(test, testCase.fileName, testCase.sourceText, nil))
		})
	}
}

// A file is judged only where the program's `paths` map Structure's NetworkService module to a file
// exporting NetworkService. Nexus sits below Structure and fetch is its native HTTP adapter's to call,
// so each of these programs, with the very file that fires in a Structure project, is quiet.
func TestNetworkNoDirectFetchJudgesOnlyWhereNetworkServiceIsExported(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		edits map[string]string
	}{
		// A library below Structure, Nexus judged by its own settings: Structure's module isn't mapped.
		{"where no `paths` map Structure", map[string]string{"tsconfig.json": networkUnmappedTsconfig}},
		{"where Structure is mapped to no file", map[string]string{networkServiceFile: ""}},
		{
			"where the module exports only the instance",
			map[string]string{networkServiceFile: strings.Replace(networkService, "export class", "class", 1)},
		},
		{
			"where the module exports NetworkService only as a type",
			map[string]string{
				networkServiceFile: "export interface NetworkService {\n    request(url: string): Promise<unknown>;\n}\n",
			},
		},
		// The export is told by the module's own symbol, so a NetworkService declared outside the
		// mapped module opens nothing.
		{
			"where a NetworkService is declared only outside the module",
			map[string]string{
				networkServiceFile:                 "",
				"source/network/NetworkService.ts": networkService,
			},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runNetwork(test, networkFile, loadThroughFetch, testCase.edits))
		})
	}

	// The native adapter of a library below Structure, the call the gate exists for.
	test.Run("a library's native HTTP adapter", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectClean(test, runNetwork(test, "source/protocols/http/NativeAdapter.ts",
			"export function request(input: string, initial?: unknown) {\n    return globalThis.fetch(input, initial);\n}\n",
			map[string]string{"tsconfig.json": networkUnmappedTsconfig, networkServiceFile: ""}))
	})
}

// networkFingerprintOf is the rule's program fingerprint over a fixture under Structure's settings.
func networkFingerprintOf(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	return networkFingerprintGiven(test, files, structureNetworkOptions)
}

// networkFingerprintGiven is the rule's program fingerprint over a fixture under options, read through a probe
// that runs the rule's own ProgramFingerprint with the view the walk hands it.
func networkFingerprintGiven(
	test *testing.T,
	files map[string]string,
	options rule.Given[NetworkNoDirectFetchOptions],
) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := NetworkNoDirectFetch
	probe.Run = func(ruleContext rule.Context, options rule.Given[NetworkNoDirectFetchOptions]) rule.Listeners {
		fingerprint = NetworkNoDirectFetch.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFilesGiven(test, probe, files, networkFile, options)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// The message names NetworkService where the file's settings say it is, and nexus's Http only where the project can
// import it.
func TestNetworkNoDirectFetchNamesHttpOnlyWhereItIs(test *testing.T) {
	test.Parallel()
	both := strings.Replace(networkTsconfig, `"paths": { `, `"paths": { "@nexus/*": ["./libraries/nexus/*"], `, 1)
	const http = "libraries/nexus/source/protocols/Http.ts"
	const plain = "cache invalidation live. A direct call gets none of that"
	for name, row := range map[string]struct {
		edits map[string]string
		says  string
		never string
	}{
		"with nexus": {map[string]string{"tsconfig.json": both, http: "export {};\n"},
			"any other code uses nexus's Http (`@nexus/source/protocols/Http`), which asks", plain},
		"with a nexus of no Http": {map[string]string{"tsconfig.json": both,
			"libraries/nexus/source/time/Clock.ts": "export {};\n"}, plain, "nexus"},
		"without nexus": {nil, plain, "nexus"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runNetwork(test, networkFile, loadThroughFetch, row.edits)
			rule_testing.ExpectFindings(test, result, "noDirectFetch")
			said := result.Diagnostics[0].Message.Description
			if !strings.Contains(said, row.says) || strings.Contains(said, row.never) ||
				!strings.Contains(said, "(`"+structureNetworkServiceModule+"`)") {
				test.Errorf("said %q, want it to say %q and never %q", said, row.says, row.never)
			}
		})
	}
}

// What Structure's NetworkService module exports turns a file the rule passed into one it reports,
// with the file unchanged, so the module's file is the cache's input: the fingerprint moves with it,
// and holds across an edit that can't change what the rule reads of the program.
func TestNetworkNoDirectFetchFingerprintsNetworkService(test *testing.T) {
	test.Parallel()
	plain := networkFingerprintOf(test, networkFiles(networkFile, loadThroughFetch, nil))
	edited := func(name string, contents string) map[string]string {
		return networkFiles(networkFile, loadThroughFetch, map[string]string{name: contents})
	}
	if networkFingerprintOf(test, edited(networkServiceFile,
		strings.Replace(networkService, "export class", "class", 1))) == plain {
		test.Error("an edit to Structure's NetworkService module left the fingerprint unchanged, " +
			"so a file's verdict would replay")
	}
	for name, files := range map[string]map[string]string{
		"an edit to the subject":        edited(networkFile, loadThroughFetch+"export const kept = 1;\n"),
		"a module the rule never reads": edited("source/world/World.ts", "export const world = 1;\n"),
	} {
		if networkFingerprintOf(test, files) != plain {
			test.Errorf("%s moved the fingerprint, so the findings cache walks files whose verdict can't change", name)
		}
	}
}

// networkNoModuleSkip is the note a file whose settings name no NetworkService module is skipped with.
const networkNoModuleSkip = rule.SkippedNotePrefix + "the settings name no NetworkService module (networkServiceModule)"

// nexusAdapterFile is where Nexus's native HTTP adapter sits inside a Structure consumer: a library without a
// tsconfig of its own, so its files are in the consumer's program, which maps Structure.
const nexusAdapterFile = "libraries/nexus/source/protocols/http/HttpNativeAdapter.ts"

// nexusAdapter calls fetch as Nexus's native HTTP adapter does, where fetch belongs.
const nexusAdapter = "export function request(input: string, initial?: unknown) {\n" +
	"    return globalThis.fetch(input, initial);\n}\n"

// A file is judged only where its own settings name the module NetworkService lives in, as Structure's set does
// (#930a4x9). Nexus's files sit in a Structure consumer's program, which maps Structure, so the program gate alone
// opens for them; their settings name no module, and the file is skipped with the skip named. Each row is in a program
// that maps Structure's NetworkService, so a quiet row is the settings' doing.
func TestNetworkNoDirectFetchJudgesOnlyWhereItsSettingsNameNetworkService(test *testing.T) {
	test.Parallel()
	namingModule := func(moduleName string) rule.Given[NetworkNoDirectFetchOptions] {
		return rule.Configured(NetworkNoDirectFetchOptions{NetworkServiceModule: moduleName})
	}
	cases := []struct {
		name        string
		fileName    string
		sourceText  string
		edits       map[string]string
		options     rule.Given[NetworkNoDirectFetchOptions]
		wantFinding bool
		wantSkip    bool
	}{
		{
			"a Structure page under Structure's settings", "app/page.tsx",
			"export default async function Page() {\n    const response = await fetch('/posts');\n" +
				"    return <main>{String(response)}</main>;\n}\n",
			nil, structureNetworkOptions, true, false,
		},
		// The case the program gate alone misses: the same program, the same file, under Structure's settings.
		{
			"Nexus's adapter under Structure's settings", nexusAdapterFile, nexusAdapter,
			nil, structureNetworkOptions, true, false,
		},
		{
			"Nexus's adapter under settings naming no NetworkService", nexusAdapterFile, nexusAdapter,
			nil, rule.Given[NetworkNoDirectFetchOptions]{}, false, true,
		},
		{
			"an options element without networkServiceModule", networkFile, loadThroughFetch,
			nil, rule.Configured(NetworkNoDirectFetchOptions{}), false, true,
		},
		// The module asked is the one the settings name: another module exporting NetworkService opens the gate,
		// with Structure's own gone, and a module of Structure's that doesn't export it keeps the gate shut.
		{
			"settings naming another module that exports NetworkService", networkFile, loadThroughFetch,
			map[string]string{
				networkServiceFile: "",
				"libraries/structure/source/network/NetworkService.ts": networkService,
			},
			namingModule("@structure/source/network/NetworkService"), true, false,
		},
		{
			"settings naming a module that doesn't export NetworkService", networkFile, loadThroughFetch,
			map[string]string{
				"libraries/structure/source/services/network/NetworkCache.ts": "export class NetworkCache {}\n",
			},
			namingModule("@structure/source/services/network/NetworkCache"), false, false,
		},
		{
			"settings naming a module mapped to no file", networkFile, loadThroughFetch,
			nil, namingModule("@structure/source/services/network/Missing"), false, false,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runNetworkGiven(test, testCase.fileName, testCase.sourceText, testCase.edits, testCase.options)
			if testCase.wantFinding {
				rule_testing.ExpectFindings(test, result, "noDirectFetch")
			} else {
				rule_testing.ExpectClean(test, result)
			}
			skips := 0
			if testCase.wantSkip {
				skips = 1
			}
			if result.Notes[networkNoModuleSkip] != skips {
				test.Errorf("the skip %q counted %d, want %d (all: %v)", networkNoModuleSkip,
					result.Notes[networkNoModuleSkip], skips, result.Notes)
			}
		})
	}
}

// The module the settings name is the one the fingerprint reads, so settings naming another module fingerprint the
// same program otherwise, and a verdict taken under one is never replayed under the other.
func TestNetworkNoDirectFetchFingerprintsTheModuleItsSettingsName(test *testing.T) {
	test.Parallel()
	files := networkFiles(networkFile, loadThroughFetch, map[string]string{
		"libraries/structure/source/services/network/NetworkCache.ts": "export class NetworkCache {}\n",
	})
	structure := networkFingerprintOf(test, files)
	other := networkFingerprintGiven(test, files, rule.Configured(NetworkNoDirectFetchOptions{
		NetworkServiceModule: "@structure/source/services/network/NetworkCache",
	}))
	if structure == other {
		test.Error("settings naming another module left the fingerprint unchanged")
	}
}

// NetworkNoDirectFetch exempts the NetworkService module by its folder from the project root (#cqzwpnc), so a project
// checked out under a folder named like it judges an ordinary module's fetch as a plain root does.
func TestNetworkNoDirectFetchJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, NetworkNoDirectFetch,
		[]string{"work/source/services/network/project"}, networkFiles(networkFile, loadThroughFetch, nil),
		networkFile, structureNetworkOptions, true)
}
