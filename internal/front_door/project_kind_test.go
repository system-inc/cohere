package front_door

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// A kind's value is what `COHERE_PROJECT_KIND` and the run cache's key spell, and its label is what a reader sees:
// the language for a program, package or module, and Formats for the root's format-only project (#9gjmwgs).
func TestAProjectKindIsSpelledForScriptsAndLabeledForReaders(test *testing.T) {
	test.Parallel()
	for _, each := range []struct {
		kind  projectKind
		value string
		label string
	}{
		{projectKindTypeScriptProgram, "TypeScriptProgram", "TypeScript"},
		{projectKindSwiftPackage, "SwiftPackage", "Swift"},
		{projectKindGoModule, "GoModule", "Go"},
		{projectKindFolder, "Folder", "Formats"},
	} {
		if string(each.kind) != each.value || each.kind.label() != each.label {
			test.Errorf("%s is labeled %q, want the value %q labeled %q", each.kind, each.kind.label(), each.value,
				each.label)
		}
	}
}

// The project's heading, its label beside another project in its directory, the summary's counts and the overall
// footer all say the label, never the value.
func TestTheHeadingsAndTheSummariesSayTheKindsLabel(test *testing.T) {
	test.Parallel()
	module := discoveredProject{Directory: ".", Kind: projectKindGoModule}
	folder := discoveredProject{Directory: ".", Kind: projectKindFolder}
	if heading := sectionHeading(module); heading != "== . (Go) ==" {
		test.Errorf("the module's heading is %q, want == . (Go) ==", heading)
	}
	if heading := sectionHeading(folder); heading != "== . (Formats) ==" {
		test.Errorf("the folder's heading is %q, want == . (Formats) ==", heading)
	}
	labels := runLabels([]discoveredProject{module, folder})
	if !slices.Equal(labels, []string{".", ". (Formats)"}) {
		test.Errorf("the two projects at the root are labeled %q, want . and . (Formats)", labels)
	}
	runs := []projectRun{{project: module, label: labels[0]}, {project: folder, label: labels[1]}}
	if line := summaryLine(discovery{}, runs); !strings.Contains(line, "2 checked (1 Go, 1 Formats)") {
		test.Errorf("the summary line is %q, want it to count 1 Go, 1 Formats", line)
	}
	if footer := overallFooter(overallFactsOf(runs, time.Second), plain); !strings.Contains(footer,
		"2 projects: 1 Formats, 1 Go") {
		test.Errorf("the overall footer is %q, want it to count 1 Formats, 1 Go", footer)
	}
}

// A kind's summary language is the one its own run's `--json` summary names, and a project's run that never finished
// is said under `--json` by a failed summary in that language, so the format-only run alone in a directory, its label
// the directory's, still reads as a format run and never as a project (the Go Square's should on #377).
func TestARunThatNeverFinishedSaysItsKindsLanguage(test *testing.T) {
	test.Parallel()
	for kind, language := range map[projectKind]string{
		projectKindTypeScriptProgram: "TypeScript",
		projectKindSwiftPackage:      "Swift",
		projectKindGoModule:          "Go",
		projectKindFolder:            "Format",
	} {
		line := unfinishedSummaryJson(projectRun{project: discoveredProject{Directory: "documentation", Kind: kind},
			label: "documentation", elapsed: time.Second}, errors.New("the run did not finish"))
		if kind.summaryLanguage() != language || line.Language != language || line.Label != "documentation" ||
			line.Verdict != "fail" || line.Error == "" {
			test.Errorf("%s's unfinished run says %+v, its kind's language %q, want the language %q, failed",
				kind, line, kind.summaryLanguage(), language)
		}
	}
}
