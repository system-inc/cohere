package main

import (
	"maps"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/settings/schema"
)

// TestTheSettingsSchemaGeneratorOwnsWhatBuildMakes holds the generator's Owns to the files schema.Build makes, which
// its program writes, so a file Build starts making is owned, and so checked, rather than written unseen.
func TestTheSettingsSchemaGeneratorOwnsWhatBuildMakes(test *testing.T) {
	test.Parallel()
	files, buildError := schema.Build(nil)
	if buildError != nil {
		test.Fatal(buildError)
	}
	made := slices.Sorted(maps.Keys(files))
	if owned := slices.Sorted(slices.Values(settingsSchemaGenerator.Owns)); !slices.Equal(owned, made) {
		test.Errorf("settings_schema owns %q, and its program writes %q", owned, made)
	}
}
