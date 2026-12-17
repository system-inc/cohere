package driver

import (
	"encoding/json"
	"regexp"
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
	nexusReactSetsLine = "sets: extends cohere:react, cohere:system-inc/base, since @nexus resolves " +
		"defineCapability (" + nexusCapabilityPath + ") and package.json depends on react, and Cohere.ts names none"
	houseStackSetsLine = "sets: cohere:typescript on every file"
)

// librarySetsTsconfig is the fixture's tsconfig with paths mapping @structure and @nexus under libraryDirectory.
func librarySetsTsconfig(libraryDirectory string) string {
	return `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
		`"moduleResolution":"bundler","incremental":true,"tsBuildInfoFile":".cache/ts/tsconfig.tsbuildinfo",` +
		`"paths":{"@structure/*":["./` + libraryDirectory + `/structure/*"],"@nexus/*":["./` + libraryDirectory +
		`/nexus/*"]}},"include":["source"]}`
}

// librarySetsFinding is a finding line, as the run prints one.
var librarySetsFinding = regexp.MustCompile(`(?m)^\S+:\d+:\d+ - .*$`)

// librarySetsFindings are the run's findings, one per line, in the order printed.
func librarySetsFindings(output string) string {
	return strings.Join(librarySetsFinding.FindAllString(output, -1), "\n")
}

// newLibrarySetsFixture is the run cache fixture as a project on Structure, with nexus beside it, both under libraries
// and reached through the tsconfig's aliases, and a file only nexus's house tier reports.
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

// requireWarmMatchesCold fails unless a run through the cache and one with none report alike, after a change the
// cache must not replay across.
func requireWarmMatchesCold(test *testing.T, fixture *runCacheFixture, change string) string {
	test.Helper()
	warm, warmExit := fixture.run(true, "--no-fix")
	cold, coldExit := fixture.run(false, "--no-fix")
	if isRunCacheReplay(warm) {
		test.Fatalf("a run after %s replayed the verdict before it:\n%s", change, warm)
	}
	if librarySetsFindings(warm) != librarySetsFindings(cold) || warmExit != coldExit {
		test.Fatalf("after %s the warm run disagrees with a run with no cache:\n--- warm\n%s\n--- cold\n%s",
			change, warm, cold)
	}
	return warm
}

// Structure's module is read afresh every run, never keyed by its bytes, so a cached run still notices an export
// that's gone: with NetworkService no longer exported, the project falls to nexus's sets, and the verdict with them.
func TestAnExportGoneFromTheLibraryFlipsTheSetsThroughTheCache(test *testing.T) {
	test.Parallel()
	fixture := newLibrarySetsFixture(test)
	replayed := replayedOnce(test, fixture)
	requireSetsLine(test, replayed, structureSetsLine)

	fixture.write(networkServicePath, "export class Network {}\n")
	warm := requireWarmMatchesCold(test, fixture, "NetworkService's export went")
	requireSetsLine(test, warm, nexusSetsLine)
	if librarySetsFindings(warm) == librarySetsFindings(replayed) {
		test.Fatalf("the sets changed and the findings did not, so the run proves nothing:\n%s", warm)
	}
}

// An edit to the library's code that leaves what it exports as it was re-judges nothing: the outcome is the key, not
// the module's bytes.
func TestAnEditThatKeepsTheExportReplays(test *testing.T) {
	test.Parallel()
	fixture := newLibrarySetsFixture(test)
	replayedOnce(test, fixture)

	fixture.write(networkServicePath, "// Reads the network.\nexport class NetworkService {\n    read(): void {}\n}\n")
	replayed, _ := fixture.run(true, "--no-fix")
	if !isRunCacheReplay(replayed) {
		test.Fatalf("an edit that kept NetworkService exported did not replay:\n%s", replayed)
	}
}

// Editing the tsconfig's paths so neither alias reaches a library of ours re-judges the tree: the project is back on
// the house stack, and the warm run says what a run with no cache says.
func TestPathsThatNoLongerReachTheLibraryReJudgeTheTree(test *testing.T) {
	test.Parallel()
	fixture := newLibrarySetsFixture(test)
	requireSetsLine(test, replayedOnce(test, fixture), structureSetsLine)

	fixture.write("tsconfig.json", librarySetsTsconfig("elsewhere"))
	requireSetsLine(test, requireWarmMatchesCold(test, fixture, "the paths moved"), houseStackSetsLine)
}

// A library's module written where the paths already pointed, at a file that was not there, re-judges the tree.
func TestALibraryWrittenWhereThePathsPointReJudgesTheTree(test *testing.T) {
	test.Parallel()
	fixture := newLibrarySetsFixture(test)
	fixture.remove(networkServicePath)
	fixture.commit()
	requireSetsLine(test, replayedOnce(test, fixture), nexusSetsLine)

	fixture.write(networkServicePath, networkService)
	requireSetsLine(test, requireWarmMatchesCold(test, fixture, "NetworkService was written"), structureSetsLine)
}

// A project on nexus takes cohere:react beside Base's set once its package.json depends on react, and the cached run
// before it is not replayed: the package.json decides the sets, so it is an input, and the outcome names the set.
func TestReactAddedToPackageJsonGivesItsSetThroughTheCache(test *testing.T) {
	test.Parallel()
	fixture := newLibrarySetsFixture(test)
	fixture.remove(networkServicePath)
	fixture.commit()
	requireSetsLine(test, replayedOnce(test, fixture), nexusSetsLine)

	fixture.write("package.json", `{"name":"fixture","private":true,"type":"module","dependencies":{"react":"19.2.0"}}`)
	requireSetsLine(test, requireWarmMatchesCold(test, fixture, "react became a dependency"), nexusReactSetsLine)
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
func TestPrintConfigAndExplainSayWhereTheSetsCameFrom(test *testing.T) {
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

// A project with no settings file whose tsconfig reaches a library of ours keeps its findings cache: the missing file
// heads its chain as the layer the library's sets are read into, and is keyed as absent rather than refused, which
// left every such project walking each file on every run that missed whole (#cqzwpnc). An unrelated edit replays the
// other files' findings, and a Cohere.ts created afterward is noticed, the warm run saying what a run with no cache
// says.
func TestALibrarysProjectWithNoSettingsFileReplaysItsFindings(test *testing.T) {
	test.Parallel()
	fixture := newLibrarySetsFixture(test)
	fixture.remove("Cohere.ts")
	fixture.commit()
	replayedOnce(test, fixture)

	fixture.write("source/other.ts", "export const other: number = 1;\n")
	unrelated, _ := fixture.run(true, "--no-fix")
	if isRunCacheReplay(unrelated) || !strings.Contains(unrelated, "files replayed from cache") {
		test.Fatalf("an unrelated edit replayed no file's findings:\n%s", unrelated)
	}

	fixture.write("Cohere.ts", cohereTsHolding("{}"))
	created := requireWarmMatchesCold(test, fixture, "a Cohere.ts was created")
	if strings.Contains(created, "files replayed from cache") {
		test.Fatalf("a Cohere.ts created where there was none replayed findings taken without it:\n%s", created)
	}
}
