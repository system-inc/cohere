package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/steward-go/report"
	"github.com/system-inc/steward-go/steward"
)

// writingTools is a ToolRunner that starts nothing: every program it is asked to run writes made into the directory
// it runs in, as a generator run in place writes its files.
func writingTools(made map[string]string) steward.ToolRunner {
	return steward.ToolRunner{
		Find: func(name string) (string, error) { return "/fake/bin/" + name, nil },
		Run: func(_ context.Context, command steward.ToolCommand) (steward.ToolExit, error) {
			for name, content := range made {
				file := filepath.Join(command.Directory, filepath.FromSlash(name))
				if createError := os.MkdirAll(filepath.Dir(file), 0o755); createError != nil {
					return steward.ToolExit{}, createError
				}
				if writeError := os.WriteFile(file, []byte(content), 0o644); writeError != nil {
					return steward.ToolExit{}, writeError
				}
			}
			return steward.ToolExit{}, nil
		},
	}
}

// runGenerate runs generate over steps in a checkout at root holding files, with tools, and answers its exit and the
// JSON text of every object its report holds.
func runGenerate(
	test *testing.T, files map[string]string, steps []generateStep, tools steward.ToolRunner,
) (string, int, []string) {
	test.Helper()
	root := test.TempDir()
	for name, content := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if createError := os.MkdirAll(filepath.Dir(file), 0o755); createError != nil {
			test.Fatal(createError)
		}
		if writeError := os.WriteFile(file, []byte(content), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	var standardOutput bytes.Buffer
	var standardError bytes.Buffer
	project := steward.Project{Name: "cohere", Generate: generateCommandOf(steps)}
	exit := steward.Run(project, []string{"generate", "--report", "Log"}, steward.Environment{
		StandardOutput:     &standardOutput,
		StandardError:      &standardError,
		Variables:          map[string]string{},
		WorkingDirectory:   root,
		Now:                func() time.Time { return time.Date(2026, time.December, 6, 12, 0, 0, 0, time.UTC) },
		Tools:              tools,
		TemporaryDirectory: test.TempDir(),
	})
	read, readError := report.ReadLog(strings.NewReader(standardOutput.String()), report.ReadOptions{Exit: &exit})
	if readError != nil || read.Answer != report.AnswerRead {
		test.Fatalf("the report doesn't read: %v %v\n%s", readError, read.Refusal, standardError.String())
	}
	objects := make([]string, len(read.Objects))
	for index, object := range read.Objects {
		objects[index] = string(object.Text)
	}
	return root, exit, objects
}

// plantedStep is a generator step whose program makes made/table.txt, which it owns.
var plantedStep = generateStep{
	name:        "Table",
	description: "a table",
	generator:   new(goRunGenerator("table", "./tools/generate_table", []string{"made/table.txt"})),
}

// TestGenerateFailsOnDrift plants a stale generated file: generate writes the generator's file back, names it in a
// Generated finding and fails, and a second run over the tree it left passes with nothing changed.
func TestGenerateFailsOnDrift(test *testing.T) {
	test.Parallel()
	tools := writingTools(map[string]string{"made/table.txt": "made\n"})
	root, exit, objects := runGenerate(test, map[string]string{"made/table.txt": "planted\n"},
		[]generateStep{plantedStep}, tools)
	if exit != 1 {
		test.Errorf("generate over a planted file exited %d, want 1\n%s", exit, strings.Join(objects, "\n"))
	}
	if !slices.ContainsFunc(objects, func(object string) bool {
		return strings.Contains(object, `"type":"Finding"`) && strings.Contains(object, `"file":"made/table.txt"`)
	}) {
		test.Errorf("no finding names made/table.txt\n%s", strings.Join(objects, "\n"))
	}
	content, readError := os.ReadFile(filepath.Join(root, "made", "table.txt"))
	if readError != nil || string(content) != "made\n" {
		test.Errorf("generate left made/table.txt as %q (%v), want the generator's", content, readError)
	}

	_, exit, objects = runGenerate(test, map[string]string{"made/table.txt": "made\n"},
		[]generateStep{plantedStep}, tools)
	if exit != 0 {
		test.Errorf("generate over a fresh file exited %d, want 0\n%s", exit, strings.Join(objects, "\n"))
	}
}

// TestASkippedGeneratorSaysWhatItNeeds declares a generator that can't run where generate runs: its step ends Skipped
// with what it needs, and the generator beside it still runs.
func TestASkippedGeneratorSaysWhatItNeeds(test *testing.T) {
	test.Parallel()
	skipped := generateStep{name: "Corpus", description: "a corpus", skip: "needs the network"}
	tools := writingTools(map[string]string{"made/table.txt": "made\n"})
	_, exit, objects := runGenerate(test, map[string]string{"made/table.txt": "made\n"},
		[]generateStep{skipped, plantedStep}, tools)
	if exit != 0 {
		test.Errorf("generate exited %d, want 0\n%s", exit, strings.Join(objects, "\n"))
	}
	for _, want := range []string{
		`{"type":"StepEnded","name":"Corpus","phase":"Build","outcome":"Skipped","seconds":0,"reason":"needs the network"}`,
		`{"type":"StepEnded","name":"Table","phase":"Build","outcome":"Passed","seconds":0}`,
	} {
		if !slices.Contains(objects, want) {
			test.Errorf("the report doesn't hold %s\n%s", want, strings.Join(objects, "\n"))
		}
	}
}

// TestEveryGeneratorIsDeclaredOnce holds every declared generator to a step name of its own, and to being either run,
// with a Generator, or skipped, with what it needs, never both and never neither.
func TestEveryGeneratorIsDeclaredOnce(test *testing.T) {
	test.Parallel()
	seen := map[string]bool{}
	for _, declared := range append(slices.Clone(generateSteps), skippedGenerateSteps...) {
		if seen[declared.name] {
			test.Errorf("two generators are declared as %s", declared.name)
		}
		seen[declared.name] = true
		if (declared.generator == nil) == (declared.skip == "") {
			test.Errorf("%s is declared with a generator %t and a skip %q; it takes one of them", declared.name,
				declared.generator != nil, declared.skip)
		}
		if declared.description == "" {
			test.Errorf("%s says nothing of what it makes", declared.name)
		}
	}
	for _, declared := range generateSteps {
		if declared.generator == nil {
			test.Errorf("%s runs with generateSteps, and has no generator to run", declared.name)
		}
	}
}
