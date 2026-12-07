package main

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/documentation_data"
)

// TestTheDocumentationGeneratorOwnsWhatBuildMakes holds the generator's Owns to the files documentation_data.Build
// makes from the module's sources, which its program writes: documentation_data.Directory whole, since every file
// under it is one Build makes (TestEveryFileUnderDocumentationDataIsGenerated holds that), and every file Build makes
// elsewhere by name. So a file Build starts making outside that directory is owned, and so checked, rather than
// written unseen. The inputs leave out the binary's help, so Build leaves out cli.json, which is under the directory.
func TestTheDocumentationGeneratorOwnsWhatBuildMakes(test *testing.T) {
	test.Parallel()
	// The module's root: go test runs in this package's directory, two below it.
	inputs, sourceInputsError := documentation_data.SourceInputs("../..")
	if sourceInputsError != nil {
		test.Fatal(sourceInputsError)
	}
	files, buildError := documentation_data.Build(inputs)
	if buildError != nil {
		test.Fatal(buildError)
	}
	owned := map[string]bool{}
	for path := range files {
		if strings.HasPrefix(path, documentation_data.Directory+"/") {
			owned[documentation_data.Directory] = true
			continue
		}
		owned[path] = true
	}
	made := slices.Sorted(maps.Keys(owned))
	if owns := slices.Sorted(slices.Values(documentationDataGenerator.Owns)); !slices.Equal(owns, made) {
		test.Errorf("documentation owns %q, and its program writes %q", owns, made)
	}
}
