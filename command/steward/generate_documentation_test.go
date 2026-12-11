package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/documentation_data/paths"
	"github.com/system-inc/steward-go/source/steward"
)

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
	rules := paths.RulesPath
	example := paths.ExamplesDirectory + "/rule.json"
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
		if !strings.Contains(words, paths.ExamplesDirectory) ||
			!strings.Contains(words, "verify's Documentation step") {
			test.Errorf("the Documentation step doesn't say %s is checked by verify's Documentation step, not here:"+
				"\n%s", paths.ExamplesDirectory, words)
		}
	}
}
