package driver

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// A project whose settings name no `extends` takes the sets of the library of ours its tsconfig reaches (#v0bpjbt).
// These run cohere whole: the library's module and the `paths` that reach it decide what runs, so the run cache must
// re-judge when either moves, and every account of the run says where the sets came from.

// nexusCapabilityPath is where the fixture's nexus keeps the module that recognizes it, and nexusCapability what the
// module says.
const (
	nexusCapabilityPath = "libraries/nexus/source/capabilities/Capability.ts"
	nexusCapability     = "export function defineCapability(): void {}\n"
)

// librarySetsFinding is a finding line, as the run prints one.
var librarySetsFinding = regexp.MustCompile(`(?m)^\S+:\d+:\d+ - .*$`)

// librarySetsFindings are the run's findings, one per line, in the order printed.
func librarySetsFindings(output string) string {
	return strings.Join(librarySetsFinding.FindAllString(output, -1), "\n")
}

// newLibrarySetsFixture is the run cache fixture as a project on nexus, under libraries/nexus and reached through the
// tsconfig's @nexus alias, so it gets the house tier, with a file only that tier's rules report.
func newLibrarySetsFixture(test *testing.T) *runCacheFixture {
	test.Helper()
	fixture := newRunCacheFixture(test)
	fixture.write(
		"tsconfig.json",
		`{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext","moduleResolution":"bundler","incremental":true,"tsBuildInfoFile":".cache/ts/tsconfig.tsbuildinfo","paths":{"@nexus/*":["./libraries/nexus/*"]}},"include":["source"]}`,
	)
	// The project's own file names no extends, and inside our tiers it may turn nothing off without a reason.
	fixture.write("Cohere.jsonc", `{}`)
	fixture.write(nexusCapabilityPath, nexusCapability)
	fixture.write("source/say.ts", "export function say(): void {\n    console.log('said');\n}\n")
	fixture.commit()
	return fixture
}

// requireConsoleFinding fails unless the house tier's console rule reported source/say.ts, which is what tells a run
// that recognized nexus from one that did not.
func requireConsoleFinding(test *testing.T, output string, want bool) {
	test.Helper()
	reported := strings.Contains(librarySetsFindings(output), "consistency-no-console")
	if reported != want {
		test.Fatalf("the house tier's console rule reported: %v, want %v:\n%s", reported, want, output)
	}
}

// A library module that stops exporting the name that recognizes it re-judges the tree: the run cache does not replay
// the verdict the library's sets gave, and the warm run reports what a run with no cache reports.
func TestALibraryNoLongerRecognizedReJudgesTheTree(test *testing.T) {
	test.Parallel()
	fixture := newLibrarySetsFixture(test)
	// A run over files written this second is not recorded, so the second run records and the third replays.
	fixture.run(true, "--no-fix")
	fixture.run(true, "--no-fix")
	replayed, _ := fixture.run(true, "--no-fix")
	if !isRunCacheReplay(replayed) {
		test.Fatalf("an unchanged tree did not replay:\n%s", replayed)
	}
	requireConsoleFinding(test, replayed, true)
	if !strings.Contains(replayed, "sets: extends cohere:system-inc/base, since Cohere.jsonc names none and @nexus "+
		"resolves defineCapability ("+nexusCapabilityPath) {
		test.Errorf("the verbose account does not say where the sets came from:\n%s", replayed)
	}

	fixture.write(nexusCapabilityPath, "export function defineAdapter(): void {}\n")
	warm, warmExit := fixture.run(true, "--no-fix")
	cold, coldExit := fixture.run(false, "--no-fix")
	if isRunCacheReplay(warm) {
		test.Fatalf("a run after the library's module stopped exporting its name replayed the verdict before:\n%s",
			warm)
	}
	requireConsoleFinding(test, cold, false)
	if librarySetsFindings(warm) != librarySetsFindings(cold) || warmExit != coldExit {
		test.Errorf("after the library's module was edited the warm run disagrees with a run with no cache:\n"+
			"--- warm\n%s\n--- cold\n%s", warm, cold)
	}
}

// Editing the tsconfig's paths so @nexus no longer reaches nexus re-judges the tree: the project is back on the house
// stack, and the warm run says what a run with no cache says.
func TestPathsThatNoLongerReachTheLibraryReJudgeTheTree(test *testing.T) {
	test.Parallel()
	fixture := newLibrarySetsFixture(test)
	fixture.run(true, "--no-fix")
	fixture.run(true, "--no-fix")
	replayed, _ := fixture.run(true, "--no-fix")
	if !isRunCacheReplay(replayed) {
		test.Fatalf("an unchanged tree did not replay:\n%s", replayed)
	}
	requireConsoleFinding(test, replayed, true)

	fixture.write(
		"tsconfig.json",
		`{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext","moduleResolution":"bundler","incremental":true,"tsBuildInfoFile":".cache/ts/tsconfig.tsbuildinfo","paths":{"@nexus/*":["./libraries/elsewhere/*"]}},"include":["source"]}`,
	)
	warm, warmExit := fixture.run(true, "--no-fix")
	cold, coldExit := fixture.run(false, "--no-fix")
	if isRunCacheReplay(warm) {
		test.Fatalf("a run after the paths moved replayed the verdict the library's sets gave:\n%s", warm)
	}
	requireConsoleFinding(test, cold, false)
	if !strings.Contains(cold, "sets: cohere:typescript on every file") {
		test.Errorf("with no library reached, the house stack's line is not the account:\n%s", cold)
	}
	if librarySetsFindings(warm) != librarySetsFindings(cold) || warmExit != coldExit {
		test.Errorf("after the paths moved the warm run disagrees with a run with no cache:\n"+
			"--- warm\n%s\n--- cold\n%s", warm, cold)
	}
}

// A library's module written where the paths already pointed, at a file that was not there, re-judges the tree: each
// path it was missed at is an input by its absence.
func TestALibraryWrittenWhereThePathsPointReJudgesTheTree(test *testing.T) {
	test.Parallel()
	fixture := newLibrarySetsFixture(test)
	fixture.remove(nexusCapabilityPath)
	fixture.commit()
	fixture.run(true, "--no-fix")
	fixture.run(true, "--no-fix")
	replayed, _ := fixture.run(true, "--no-fix")
	if !isRunCacheReplay(replayed) {
		test.Fatalf("an unchanged tree did not replay:\n%s", replayed)
	}
	requireConsoleFinding(test, replayed, false)

	fixture.write(nexusCapabilityPath, nexusCapability)
	warm, _ := fixture.run(true, "--no-fix")
	if isRunCacheReplay(warm) {
		test.Fatalf("a run after the library's module was written replayed the house stack's verdict:\n%s", warm)
	}
	requireConsoleFinding(test, warm, true)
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
	requireConsoleFinding(test, output, true)
	if !strings.Contains(output, "through tsconfig.json's \"@nexus/*\")") {
		test.Errorf("the account does not name the tsconfig the library was reached through:\n%s", output)
	}
}

// --print-config and --explain say where the sets came from.
func TestPrintConfigAndExplainSayWhereTheSetsCameFrom(test *testing.T) {
	test.Parallel()
	fixture := newLibrarySetsFixture(test)
	printed, printedExit := fixture.runAs(inProcessRun{}, fixture.root, nil, "--print-config", "source/say.ts")
	if printedExit != 0 {
		test.Fatalf("--print-config exited %d:\n%s", printedExit, printed)
	}
	var document struct {
		ExtendsFrom string `json:"extendsFrom"`
	}
	if decodeError := json.Unmarshal([]byte(printed[strings.Index(printed, "{"):]), &document); decodeError != nil {
		test.Fatalf("--print-config printed no JSON: %v\n%s", decodeError, printed)
	}
	if !strings.HasPrefix(document.ExtendsFrom, "extends cohere:system-inc/base, since Cohere.jsonc names none") ||
		!strings.Contains(document.ExtendsFrom, "@nexus resolves defineCapability") {
		test.Errorf("extendsFrom reads %q", document.ExtendsFrom)
	}

	explained, _ := fixture.run(false, "--no-fix", "--explain", "source/say.ts")
	if !strings.Contains(explained, "  sets: extends cohere:system-inc/base, since Cohere.jsonc names none") {
		test.Errorf("--explain does not say where the sets came from:\n%s", explained)
	}
}
