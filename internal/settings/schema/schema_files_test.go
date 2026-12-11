package schema

import (
	"maps"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/settings/schema/schema_files"
)

// TestBuildMakesExactlyTheFilesSchemaFilesNames holds schema_files.Paths, which steward's generator owns, to the
// files Build makes, which its program writes, so a file Build starts making is owned, and so checked, rather than
// written unseen.
func TestBuildMakesExactlyTheFilesSchemaFilesNames(test *testing.T) {
	test.Parallel()
	files, buildError := Build(RuleCatalogs{})
	if buildError != nil {
		test.Fatal(buildError)
	}
	made := slices.Sorted(maps.Keys(files))
	if named := slices.Sorted(slices.Values(schema_files.Paths)); !slices.Equal(named, made) {
		test.Errorf("schema_files names %q, and Build makes %q", named, made)
	}
}
