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

	"github.com/system-inc/steward-go/source/report"
	"github.com/system-inc/steward-go/source/steward"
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
	root, exit, objects, _ := runGenerateSaying(test, files, steps, tools)
	return root, exit, objects
}

// runGenerateSaying is runGenerate, also answering everything the run printed on standard output, the lines a person
// reads among the report's.
func runGenerateSaying(
	test *testing.T, files map[string]string, steps []generateStep, tools steward.ToolRunner,
) (string, int, []string, string) {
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
	return root, exit, objects, standardOutput.String()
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
// with what it needs, the generator beside it still runs, and the run never reads as a plain pass, since it checked
// only part of the generated files. Its Coverage step counts them and ends the run NotNow, exit 75.
func TestASkippedGeneratorSaysWhatItNeeds(test *testing.T) {
	test.Parallel()
	skipped := generateStep{name: "Corpus", description: "a corpus", skip: "needs the network"}
	tools := writingTools(map[string]string{"made/table.txt": "made\n"})
	_, exit, objects := runGenerate(test, map[string]string{"made/table.txt": "made\n"},
		[]generateStep{skipped, plantedStep}, tools)
	if exit != 75 {
		test.Errorf("generate with a skipped generator exited %d, want 75\n%s", exit, strings.Join(objects, "\n"))
	}
	coverage := "1 of 2 generators checked, 1 skipped for what this box lacks: not every generated file is checked"
	for _, want := range []string{
		`{"type":"StepEnded","name":"Corpus","phase":"Build","outcome":"Skipped","seconds":0,"reason":"needs the network"}`,
		`{"type":"StepEnded","name":"Table","phase":"Build","outcome":"Passed","seconds":0}`,
		`{"type":"End","outcome":"NotNow","seconds":0,"reason":"not now, said Coverage: ` + coverage + `"}`,
	} {
		if !slices.Contains(objects, want) {
			test.Errorf("the report doesn't hold %s\n%s", want, strings.Join(objects, "\n"))
		}
	}
}

// TestASkippedGeneratorNeverHidesADrift runs a skipped generator beside one that finds drift: the drift fails the run,
// exit 1, as it does with nothing skipped, and the Coverage step still says how many generators were checked.
func TestASkippedGeneratorNeverHidesADrift(test *testing.T) {
	test.Parallel()
	skipped := generateStep{name: "Corpus", description: "a corpus", skip: "needs the network"}
	tools := writingTools(map[string]string{"made/table.txt": "made\n"})
	_, exit, objects := runGenerate(test, map[string]string{"made/table.txt": "planted\n"},
		[]generateStep{skipped, plantedStep}, tools)
	if exit != 1 {
		test.Errorf("generate with a drift and a skip exited %d, want 1\n%s", exit, strings.Join(objects, "\n"))
	}
	for _, want := range []string{
		`{"type":"StepEnded","name":"Coverage","phase":"Build","outcome":"Skipped","seconds":0,"reason":"1 of 2 ` +
			`generators checked, 1 skipped for what this box lacks; the drift above fails the run"}`,
		`{"type":"End","outcome":"Failed","seconds":0}`,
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

// overlappingOwns names each path two of steps' generators both own, one being the other or under it, as
// "<first> and <second> both own <path>".
func overlappingOwns(steps []generateStep) []string {
	overlaps := []string{}
	owners := map[string]string{}
	for _, declared := range steps {
		if declared.generator == nil {
			continue
		}
		for _, owned := range declared.generator.Owns {
			for other, owner := range owners {
				if owned == other || strings.HasPrefix(owned, other+"/") || strings.HasPrefix(other, owned+"/") {
					// Of two paths one holds, the one holding is its prefix, and so the lesser.
					overlaps = append(overlaps, owner+" and "+declared.name+" both own "+min(owned, other))
				}
			}
			owners[owned] = declared.name
		}
	}
	slices.Sort(overlaps)
	return overlaps
}

// TestNoTwoGeneratorsOwnTheSameFile holds every generator generate runs to Owns of its own: no path one owns is a path
// another owns, or under one. The library refuses Owns that overlap only among the generators one RunGenerators call
// is handed, and each step hands it one, so two steps owning one file would each remove what the other makes.
func TestNoTwoGeneratorsOwnTheSameFile(test *testing.T) {
	test.Parallel()
	if overlaps := overlappingOwns(generateSteps); len(overlaps) > 0 {
		test.Errorf("generators own the same files:\n%s", strings.Join(overlaps, "\n"))
	}
	planted := []generateStep{
		plantedStep,
		{name: "Tables", description: "tables", generator: new(goRunGenerator("tables", "./tools/tables",
			[]string{"made"}))},
	}
	if overlaps := overlappingOwns(planted); !slices.Equal(overlaps, []string{"Table and Tables both own made"}) {
		test.Errorf("a directory owned over another generator's file reads as %q", overlaps)
	}
}
