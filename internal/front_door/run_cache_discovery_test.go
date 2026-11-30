package front_door

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A file created after discovery lists the tree, and before the run cache starts its clock, is never replayed
// over. The build's tsconfig enumeration reads discovery's listings (#bjv0tg4), so a run like that checks a tree
// without the file. If its record watched the directory from after the file appeared, the directory's time
// would match on the next run and the verdict would replay, clean, over a file with a type error in it. The
// record's clock starts before discovery reads anything, so that run is never recorded. Found in format's
// review of the listed format walk (#g3046x5).
func TestAFileCreatedAfterDiscoveryIsNeverReplayedOver(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.establishHit()

	late := filepath.Join(fixture.root, "source", "late.ts")
	// A run that saw the file fails on it, which is fine: what it left behind is the question.
	fixture.runAs(inProcessRun{}, fixture.root, []string{"COHERE_TEST_CREATE_AFTER_DISCOVERY=" + late},
		verboseArguments([]string{"--no-format"})...)
	if _, statError := os.Stat(late); statError != nil {
		test.Fatalf("the instrument created no file, so nothing below is about it: %v", statError)
	}

	output, _ := fixture.run(true)
	if isRunCacheReplay(output) {
		test.Fatalf(
			"the run after a file appeared beside discovery's listing replayed a verdict that never saw it:\n%s",
			output,
		)
	}
	if !strings.Contains(output, "late.ts") {
		test.Errorf("the file with a type error in it was not reported:\n%s", output)
	}
}

// The same moment, seen by the format walk: a bare run's walk ahead reads discovery's listings (#g3046x5), so a
// file created after discovery listed its directory is not in that run's format universe. The run is never
// recorded, since the clock started before the listing, so the next run walks again, finds the file and formats
// it, rather than replaying a verdict that never saw it.
func TestAFileCreatedAfterDiscoveryIsFormattedNextRun(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	formatting := func(environment ...string) string {
		test.Helper()
		output, _ := fixture.runAs(inProcessRun{}, fixture.root, environment, verboseArguments(nil)...)
		return output
	}
	// The fixture's JSON is written unformatted, and a run that writes is never recorded: the first run formats
	// it, the second records, the third replays.
	formatting()
	formatting()
	if output := formatting(); !isRunCacheReplay(output) {
		test.Fatalf(
			"an unchanged, formatted tree did not replay, so nothing below can show a change was noticed:\n%s",
			output,
		)
	}

	late := filepath.Join(fixture.root, "documentation", "late.md")
	unformatted := "#   Late\n\n\n\nA paragraph.\n"
	formatting("COHERE_TEST_CREATE_AFTER_DISCOVERY="+late, "COHERE_TEST_CREATE_AFTER_DISCOVERY_TEXT="+unformatted)
	if contents, readError := os.ReadFile(late); readError != nil || string(contents) == "" {
		test.Fatalf("the instrument created no file, so nothing below is about it: %v", readError)
	}

	if output := formatting(); isRunCacheReplay(output) {
		test.Fatalf(
			"the run after a file appeared beside discovery's listing replayed a verdict whose walk never saw it:\n%s",
			output,
		)
	}
	contents, readError := os.ReadFile(late)
	if readError != nil {
		test.Fatal(readError)
	}
	if string(contents) == unformatted {
		test.Errorf("the file created after discovery's listing was never formatted:\n%s", contents)
	}
}
