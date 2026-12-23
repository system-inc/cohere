package check

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/cache_directory"
	"github.com/system-inc/cohere/internal/go_language/cache"
	"github.com/system-inc/cohere/internal/go_language/rule"
)

// cachingOf is cachingAt for the executable whose identity is executable: its store is that identity's (cache.Open)
// and its keys hold it, so it hits no entry another executable wrote.
func cachingOf(directory string, executable string, rules []rule.Rule) *Caching {
	caching := cachingAt(directory, rules)
	caching.Store = cache.Open(cache_directory.For(directory, "."), executable, nil)
	caching.Context.ExecutableIdentity = executable
	return caching
}

// Export data is shared by every executable identity over one tree, in `go/content`, since it is named by its own
// digest (#h3dxwph): a second executable's first run, which hits no entry of the first's, writes none of base's export
// data again, the file the first wrote standing, and its later runs read that file, so with it removed they check
// base from source.
func TestExportDataIsSharedByEveryIdentity(test *testing.T) {
	test.Parallel()

	root := loadedFixtures(test)
	rules := []rule.Rule{ownRule(markedAnalyzer), ownRule(targetAnalyzer)}
	directory := test.TempDir()
	first := cachingOf(directory, "the first executable", rules)
	firstCold := runWithSession(test, root, first, rules)
	digest := storedRecordAt(test, first.Store, sessionKey(test, firstCold.session, "example.com/fixture/base")).
		ExportData
	if digest == nil {
		test.Fatal("want base's record to name its export data")
	}
	blob := exportDataKey(digest).String()
	exportDataPath := filepath.Join(directory, ".cache", "cohere", "go", "content", blob[:2], blob)
	written, statError := os.Stat(exportDataPath)
	if statError != nil {
		test.Fatalf("the first executable's run kept base's export data elsewhere: %v", statError)
	}

	second := cachingOf(directory, "the second executable", rules)
	secondCold := runWithSession(test, root, second, rules)
	if secondCold.result.Cache.Hit != 0 {
		test.Fatalf("want the second executable's first run to hit no entry, got %d", secondCold.result.Cache.Hit)
	}
	if again, againError := os.Stat(exportDataPath); againError != nil || !os.SameFile(again, written) ||
		!again.ModTime().Equal(written.ModTime()) {
		test.Errorf("want the second executable's first run to leave the export data the first wrote, got %v",
			againError)
	}
	if secondDigest := storedRecordAt(test, second.Store,
		sessionKey(test, secondCold.session, "example.com/fixture/base")).ExportData; string(secondDigest) !=
		string(digest) {
		test.Fatalf("the second executable's record of base names other export data, %x, than the first's, %x",
			secondDigest, digest)
	}

	// With user's entry corrupt, user needs base's types, which the second executable reads from the export data.
	userKey := sessionKey(test, secondCold.session, "example.com/fixture/user")
	if putError := second.Store.Put(userKey, []byte("corrupt")); putError != nil {
		test.Fatal(putError)
	}
	if read := runWithSession(test, root, second, rules); read.loaded.PackagesFromExportData != 1 {
		test.Fatalf("want base's types read from export data, got %d packages read so and %d files parsed",
			read.loaded.PackagesFromExportData, read.loaded.FilesParsed)
	}
	if removeError := os.Remove(exportDataPath); removeError != nil {
		test.Fatal(removeError)
	}
	if putError := second.Store.Put(userKey, []byte("corrupt")); putError != nil {
		test.Fatal(putError)
	}
	if parsed := runWithSession(test, root, second, rules); parsed.loaded.PackagesFromExportData != 0 ||
		parsed.loaded.FilesParsed != 2 {
		test.Errorf("want base checked from source once the export data the first executable wrote is gone, got %d "+
			"packages read from export data and %d files parsed", parsed.loaded.PackagesFromExportData,
			parsed.loaded.FilesParsed)
	}
}

// A listing kept by one executable is read kept by the run of another over the same tree, since a listing's key holds
// no identity and every identity shares `go/listings` (#h3dxwph).
func TestAListingIsSharedByEveryIdentity(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	writeFiles(test, root, unimportedFiles)
	rules := []rule.Rule{ownRule(markedAnalyzer)}
	directory := test.TempDir()
	if first := runWithSession(test, root, cachingOf(directory, "the first executable", rules), rules); first.loaded.
		ListingKept {
		test.Fatal("the first executable's run read a listing kept before it")
	}
	second := runWithSession(test, root, cachingOf(directory, "the second executable", rules), rules)
	if !second.loaded.ListingKept {
		test.Error("the second executable's run listed again what the first kept")
	}
	if second.result.Cache.Hit != 0 {
		test.Errorf("want the second executable's run to hit no entry of the first's, got %d", second.result.Cache.Hit)
	}
}

// A session that keeps no pack, as the host's of a project with no extra build, sweeps the project's store when asked
// (SweepOtherIdentities), and its save sweeps nothing: four executables run over one tree in turn, each marking its
// identity used as a run does, an hour apart, and the fourth's sweep, not its save, removes the first's directory,
// keeping its own and the two run before it.
func TestASessionWithNoPackSweepsOtherIdentities(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	writeFiles(test, root, unimportedFiles)
	rules := []rule.Rule{ownRule(markedAnalyzer)}
	directory := test.TempDir()
	start := time.Now().Add(-24 * time.Hour)
	executables := []string{"the first executable", "the second executable", "the third executable",
		"the fourth executable"}
	var last sessionRun
	for turn, executable := range executables {
		caching := cachingOf(directory, executable, rules)
		if markError := caching.Store.MarkIdentityUsed(); markError != nil {
			test.Fatal(markError)
		}
		// The time a run this many hours after the first would leave on its identity's used file.
		at := start.Add(time.Duration(turn) * time.Hour)
		if timesError := os.Chtimes(filepath.Join(identityDirectory(directory, executable), "used"), at,
			at); timesError != nil {
			test.Fatal(timesError)
		}
		run := runWithSession(test, root, caching, rules)
		if run.result.Cache.Packs != nil || len(run.result.Cache.Problems) != 0 {
			test.Fatalf("%s's run kept packs %+v or said problems %v", executable, run.result.Cache.Packs,
				run.result.Cache.Problems)
		}
		last = run
	}
	if _, statError := os.Stat(identityDirectory(directory, executables[0])); statError != nil {
		test.Errorf("want a save to sweep nothing, and the first executable's directory there, got %v", statError)
	}
	if swept := last.session.SweepOtherIdentities(); swept.RemovedFiles == 0 || swept.IdentitiesLeft != 0 {
		test.Errorf("want the last executable's sweep to remove the first's files and leave no set, got %+v", swept)
	}
	for index, executable := range executables {
		_, statError := os.Stat(identityDirectory(directory, executable))
		if removed := index == 0; removed != os.IsNotExist(statError) {
			test.Errorf("want %s's directory removed %v, got %v", executable, removed, statError)
		}
	}
}
