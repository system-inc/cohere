package driver

import (
	"encoding/json"
	"strings"
	"testing"
)

// A project whose settings name no `extends` takes the sets of the library of ours its tsconfig reaches (#v0bpjbt).
// These run cohere whole, on a project with stand-ins for Structure's and nexus's recognizing modules: which library
// is recognized decides what runs, so the run cache must re-judge when the outcome moves, and every account of the run
// says where the sets came from.

// The stand-in modules, where the fixture's tsconfig maps @structure and @nexus, and what each says.
const (
	networkServicePath  = "libraries/structure/source/services/network/NetworkService.ts"
	networkService      = "export class NetworkService {}\n"
	nexusCapabilityPath = "libraries/nexus/source/capabilities/Capability.ts"
	nexusCapability     = "export function defineCapability(): void {}\n"
)

// The sets lines a run prints for each outcome.
const (
	structureSetsLine = "sets: extends cohere:react, cohere:next, cohere:tailwind, cohere:system-inc/structure, " +
		"since @structure resolves NetworkService (" + networkServicePath + ") and Cohere.ts names none"
	nexusSetsLine = "sets: extends cohere:system-inc/base, since @nexus resolves defineCapability (" +
		nexusCapabilityPath + ") and Cohere.ts names none"
)

// librarySetsTsconfig is the fixture's tsconfig with paths mapping @structure and @nexus under libraryDirectory.
func librarySetsTsconfig(libraryDirectory string) string {
	return `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
		`"moduleResolution":"bundler","incremental":true,"tsBuildInfoFile":".cache/ts/tsconfig.tsbuildinfo",` +
		`"paths":{"@structure/*":["./` + libraryDirectory + `/structure/*"],"@nexus/*":["./` + libraryDirectory +
		`/nexus/*"]}},"include":["source"]}`
}

// newLibrarySetsFixture is the run cache fixture as a project on Structure, with nexus beside it, both under libraries
// and reached through the tsconfig's aliases, and a file only the Nexus tier reports.
func newLibrarySetsFixture(test *testing.T) *runCacheFixture {
	test.Helper()
	fixture := newRunCacheFixture(test)
	fixture.write("tsconfig.json", librarySetsTsconfig("libraries"))
	// The project's own Cohere.ts, in place of the fixture's, names no extends, and inside our tiers it may turn
	// nothing off without a reason.
	fixture.write("Cohere.ts", cohereTsHolding("{}"))
	fixture.write(networkServicePath, networkService)
	fixture.write(nexusCapabilityPath, nexusCapability)
	fixture.write("source/say.ts", "export function say(): void {\n    console.log('said');\n}\n")
	fixture.commit()
	return fixture
}

// requireSetsLine fails unless the run's output carries line, the account of the outcome it was judged under.
func requireSetsLine(test *testing.T, output string, line string) {
	test.Helper()
	if !strings.Contains(output, line) {
		test.Fatalf("the run does not say %q:\n%s", line, output)
	}
}

// replayedOnce runs the fixture until a run replays, failing when the third does not: a run over files written this
// second is not recorded, so the second records and the third replays.
func replayedOnce(test *testing.T, fixture *runCacheFixture) string {
	test.Helper()
	fixture.run(true, "--no-fix")
	fixture.run(true, "--no-fix")
	replayed, _ := fixture.run(true, "--no-fix")
	if !isRunCacheReplay(replayed) {
		test.Fatalf("an unchanged tree did not replay:\n%s", replayed)
	}
	return replayed
}

// An edit to the library's code that leaves what it exports as it was re-judges nothing: the outcome is the key, not
// the module's bytes. Nexus's module and not Structure's, since rules ask whether a project can import NetworkService,
// and a run that asked whether a file is there is judged again when the file changes.
func TestAnEditThatKeepsTheExportReplays(test *testing.T) {
	test.Parallel()
	fixture := newLibrarySetsFixture(test)
	fixture.remove(networkServicePath)
	fixture.commit()
	requireSetsLine(test, replayedOnce(test, fixture), nexusSetsLine)

	fixture.write(nexusCapabilityPath, "// Defines one.\n"+nexusCapability+"export const isShared = true;\n")
	replayed, _ := fixture.run(true, "--no-fix")
	if !isRunCacheReplay(replayed) {
		test.Fatalf("an edit that kept defineCapability exported did not replay:\n%s", replayed)
	}
}

// Under --tsconfig naming another tsconfig, the library is still looked for through the tsconfig.json beside the
// settings file, since every reader of the settings knows the settings file and nothing else: here the named tsconfig
// maps nothing, and the project still takes the sets of the library tsconfig.json reaches.
func TestDetectionReadsTheTsconfigBesideTheSettingsFileUnderTsconfig(test *testing.T) {
	test.Parallel()
	fixture := newLibrarySetsFixture(test)
	fixture.write(
		"tsconfig.other.json",
		`{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext","moduleResolution":"bundler"},"include":["source"]}`,
	)
	fixture.commit()
	output, _ := fixture.run(false, "--no-fix", "--tsconfig", "tsconfig.other.json")
	requireSetsLine(test, output, structureSetsLine)
}

// --print-configuration and --explain say where the sets came from.
func TestPrintConfigurationAndExplainSayWhereTheSetsCameFrom(test *testing.T) {
	test.Parallel()
	fixture := newLibrarySetsFixture(test)
	printed, printedExit := fixture.runAs(inProcessRun{}, fixture.root, nil, "--print-configuration", "source/say.ts")
	if printedExit != 0 {
		test.Fatalf("--print-configuration exited %d:\n%s", printedExit, printed)
	}
	var document struct {
		ExtendsFrom string `json:"extendsFrom"`
	}
	if decodeError := json.Unmarshal([]byte(printed[strings.Index(printed, "{"):]), &document); decodeError != nil {
		test.Fatalf("--print-configuration printed no JSON: %v\n%s", decodeError, printed)
	}
	if want := strings.TrimPrefix(structureSetsLine, "sets: "); document.ExtendsFrom != want {
		test.Errorf("extendsFrom reads %q, want %q", document.ExtendsFrom, want)
	}

	explained, _ := fixture.run(false, "--no-fix", "--explain", "source/say.ts")
	if !strings.Contains(explained, "  "+structureSetsLine) {
		test.Errorf("--explain does not say where the sets came from:\n%s", explained)
	}
}
