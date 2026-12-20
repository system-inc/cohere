//go:build cohere_rules

package driver

import (
	"regexp"
	"strings"
	"testing"
)

// The findings comparisons live in this tagged file, so the plain binary can't call them: on stub rules every run
// reports nothing, and a plain test holding one run's findings to another's would compare two empty answers and pass
// (#wc07fwd).

// librarySetsFinding is a finding line, as the run prints one.
var librarySetsFinding = regexp.MustCompile(`(?m)^\S+:\d+:\d+ - .*$`)

// librarySetsFindings are the run's findings, one per line, in the order printed.
func librarySetsFindings(output string) string {
	return strings.Join(librarySetsFinding.FindAllString(output, -1), "\n")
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

// The sets lines only the tests below read.
const (
	nexusReactSetsLine = "sets: extends cohere:react, cohere:system-inc/base, since @nexus resolves " +
		"defineCapability (" + nexusCapabilityPath + ") and package.json depends on react, and Cohere.ts names none"
	detectedSetsLine = "sets: cohere:typescript on every file"
)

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

// Editing the tsconfig's paths so neither alias reaches a library of ours re-judges the tree: the project is back on
// the detected sets, and the warm run says what a run with no cache says.
func TestPathsThatNoLongerReachTheLibraryReJudgeTheTree(test *testing.T) {
	test.Parallel()
	fixture := newLibrarySetsFixture(test)
	requireSetsLine(test, replayedOnce(test, fixture), structureSetsLine)

	fixture.write("tsconfig.json", librarySetsTsconfig("elsewhere"))
	requireSetsLine(test, requireWarmMatchesCold(test, fixture, "the paths moved"), detectedSetsLine)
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
