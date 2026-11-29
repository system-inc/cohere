package rules_source_repository

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// No source under rules but deprecated_use's and standing_facts' imports the deprecated facts, where it would take
// their result: those two read the deprecated facts analyzer's listing one recorded question at a time (check's
// listingsRead), each recording a Deprecated lookup for every question it asks of the result, so a third importer
// fails here until its reads are recorded too. check's TestOnlyTheDeprecatedFactsAreListed holds the other half, that
// no registered analyzer marks a package by a listing of every fact.
func TestOnlyDeprecatedUseAndStandingFactsImportTheDeprecatedFacts(test *testing.T) {
	test.Parallel()

	var readers []string
	// This package sits in the go_language directory, as check does, so rules is its sibling either way.
	walkError := filepath.WalkDir(filepath.Join(
		"..",
		"rules",
	), func(path string, entry fs.DirEntry, walkError error) error {
		if walkError != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return walkError
		}
		source, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		if strings.Contains(string(source), `"honnef.co/go/tools/analysis/facts/deprecated"`) {
			readers = append(readers, filepath.ToSlash(path))
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	want := []string{"../rules/deprecated_use/analyzer.go", "../rules/standing_facts/analyzer.go",
		"../rules/standing_facts/pushed_facts.go"}
	if !slices.Equal(readers, want) {
		test.Errorf("the sources importing the deprecated facts are %v, want deprecated_use's and standing_facts', "+
			"each recording a Deprecated lookup for every question it asks of the result: %v", readers, want)
	}
}
