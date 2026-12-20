package main

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/system-inc/cohere/modules/jsonc"
	measuresettings "github.com/system-inc/cohere/steward"
)

// measuredReference is the reference steward/Measure.jsonc names, as steward's reader reads it
// (measuresettings.MeasureReference), for a test that names the reference corpus: a file that doesn't read fails the
// test, naming why.
func measuredReference(test *testing.T) measuresettings.Reference {
	test.Helper()
	reference, referenceError := measuresettings.MeasureReference()
	if referenceError != nil {
		test.Fatal(referenceError)
	}
	return reference
}

// The schedule runs corpus by corpus and round by round, base first in odd rounds and branch first in even ones,
// and each side's cache-on run before its `--no-cache` run.
func TestScheduleAlternatesWhichSideRunsFirst(test *testing.T) {
	test.Parallel()
	names := []string{}
	for _, planned := range schedule([]string{corpusRoot, corpusLoom}, 3) {
		names = append(names, planned.name())
	}
	want := []string{}
	for _, corpusName := range []string{"root", "loom"} {
		want = append(want,
			corpusName+"-base-1-cache", corpusName+"-base-1-no-cache",
			corpusName+"-branch-1-cache", corpusName+"-branch-1-no-cache",
			corpusName+"-branch-2-cache", corpusName+"-branch-2-no-cache",
			corpusName+"-base-2-cache", corpusName+"-base-2-no-cache",
			corpusName+"-base-3-cache", corpusName+"-base-3-no-cache",
			corpusName+"-branch-3-cache", corpusName+"-branch-3-no-cache",
		)
	}
	if !slices.Equal(names, want) {
		test.Errorf("the schedule is\n%q\nwant\n%q", names, want)
	}
}

// The corpora run smallest first, the order every pair has been posted in.
func TestCorpusOrderIsRootReferenceLoomAdamic(test *testing.T) {
	test.Parallel()
	if want := []string{"root", measuredReference(test).Tag, "loom", "adamic"}; !slices.Equal(corpusOrder, want) {
		test.Errorf("the corpora run in the order %q, want %q", corpusOrder, want)
	}
}

// The reference corpus is named by and checked out at the tag steward/Measure.jsonc names, read here on its own,
// encoding/json straight into the file's shape, apart from steward's reader: a reader that names a tag of its own,
// whatever the file says, fails here, so a refresh of the reference moves a pair's reference corpus with it.
func TestTheReferenceCorpusIsTheTagMeasureJsoncNames(test *testing.T) {
	test.Parallel()
	standard, standardError := jsonc.Standardize(measuresettings.MeasureFile())
	if standardError != nil {
		test.Fatal(standardError)
	}
	file := struct {
		Reference struct {
			Tag string `json:"tag"`
		} `json:"reference"`
	}{}
	if decodeError := json.Unmarshal(standard, &file); decodeError != nil || file.Reference.Tag == "" {
		test.Fatalf("Measure.jsonc, decoded on its own, names no tag (%v): %+v", decodeError, file)
	}
	if corpusReference != file.Reference.Tag {
		test.Errorf("the reference corpus is %q, where Measure.jsonc names the tag %q", corpusReference,
			file.Reference.Tag)
	}
}
