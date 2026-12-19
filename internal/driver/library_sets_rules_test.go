//go:build cohere_rules

package driver

import (
	"testing"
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
