package main

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/documentation_data"
	"github.com/system-inc/steward-go/source/steward"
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

// TestTheDocumentationStepSaysItDoesNotCheckTheExamples plants a drift in an example under generate's Documentation
// step, with a program that reads the examples back as the real write does. The step can't see it, so it passes, and
// says on the run, and in what explain says of it, that the examples are not checked here but by verify's
// Documentation step.
func TestTheDocumentationStepSaysItDoesNotCheckTheExamples(test *testing.T) {
	test.Parallel()
	index := slices.IndexFunc(generateSteps, func(declared generateStep) bool {
		return declared.name == "Documentation"
	})
	if index < 0 {
		test.Fatal("generate declares no Documentation step")
	}
	documentation := generateSteps[index]
	// The same Owns, made by a program that writes rules.json and leaves the examples as the tree holds them.
	generator := *documentation.generator
	documentation.generator = &generator
	rules := documentation_data.RulesPath
	example := documentation_data.ExamplesDirectory + "/rule.json"
	readingBack := steward.ToolRunner{
		Find: func(name string) (string, error) { return "/fake/bin/" + name, nil },
		Run: func(_ context.Context, command steward.ToolCommand) (steward.ToolExit, error) {
			file := filepath.Join(command.Directory, filepath.FromSlash(rules))
			return steward.ToolExit{}, os.WriteFile(file, []byte("rules\n"), 0o644)
		},
	}
	tree := map[string]string{rules: "rules\n", example: "planted\n"}
	_, exit, objects, said := runGenerateSaying(test, tree, []generateStep{documentation}, readingBack)
	if exit != 0 {
		test.Errorf("generate over a planted example exited %d, want 0\n%s", exit, strings.Join(objects, "\n"))
	}
	for _, words := range []string{documentation.description, said} {
		if !strings.Contains(words, documentation_data.ExamplesDirectory) ||
			!strings.Contains(words, "verify's Documentation step") {
			test.Errorf("the Documentation step doesn't say %s is checked by verify's Documentation step, not here:"+
				"\n%s", documentation_data.ExamplesDirectory, words)
		}
	}
}
