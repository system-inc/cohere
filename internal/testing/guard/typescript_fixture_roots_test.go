package guard

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/repository"
	"github.com/system-inc/cohere/internal/testing/typescript_fixtures"
)

// settingsFilesUnder is every Cohere.ts below root, outside the directories typescript_fixtures.Under leaves out: the
// one name this guard's walk acts on, which guard's NamesJudged holds (whole_tree_readers' NamesJudged, #83fbr26), so
// an edit to any other TypeScript file moves none of guard's key. The name is matched as written, as the settings
// loader reads it (settings_file.FileName).
func settingsFilesUnder(root string) []string {
	return slices.DeleteFunc(typescript_fixtures.Under(root, filepath.Ext(settings_file.FileName)),
		func(file string) bool {
			return filepath.Base(file) != settings_file.FileName
		})
}

// Every Cohere.ts in the module is named by file in typescript_fixtures.Roots, and Roots names nothing else, since the
// public settings reader's test compares each Cohere.ts Roots names by file and reads Roots for nothing more
// (TestThePublicReaderReadsEveryCohereTypeScriptAsTheLoaderDoes). A Cohere.ts left unnamed, wherever it lies, is one
// that test never reads, so it fails here by name; an entry that names a directory, or anything but a Cohere.ts the
// module holds, is one no test reads. It walks the whole module, as the other checks here do.
func TestEveryCohereTypeScriptIsNamedInRoots(test *testing.T) {
	test.Parallel()
	root, rootError := repository.Root()
	if rootError != nil {
		test.Fatal(rootError)
	}
	found := []string{}
	for _, file := range settingsFilesUnder(root) {
		relative, relativeError := filepath.Rel(root, file)
		if relativeError != nil {
			test.Fatal(relativeError)
		}
		found = append(found, filepath.ToSlash(relative))
	}
	if !slices.Contains(found, settings_file.FileName) {
		test.Fatalf("the walk found %q and not the module's own %s, so it didn't read the module", found,
			settings_file.FileName)
	}
	for _, settingsFile := range found {
		if !slices.Contains(typescript_fixtures.Roots, settingsFile) {
			test.Errorf("%s is a %s typescript_fixtures.Roots doesn't name by file, so the public settings "+
				"reader's test never compares it with the loader: add it to Roots", settingsFile,
				settings_file.FileName)
		}
	}
	for _, named := range typescript_fixtures.Roots {
		if !slices.Contains(found, named) {
			test.Errorf("typescript_fixtures.Roots names %s, which is no %s the module holds, so no test reads "+
				"it: Roots names each settings file alone, for the public settings reader's test", named,
				settings_file.FileName)
		}
	}
}
