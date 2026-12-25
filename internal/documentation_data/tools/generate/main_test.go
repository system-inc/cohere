package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/documentation_data"
	"github.com/system-inc/cohere/internal/documentation_data/capture"
	"github.com/system-inc/cohere/internal/documentation_data/paths"
	"github.com/system-inc/cohere/internal/format/native"
)

// moduleRoot is the module's root: go test runs in this package's directory, four below it.
const moduleRoot = "../../../.."

// moduleCopy copies every file a check reads into a fresh directory: documentation/generated, the rule names and the
// record Build writes in internal/rule_names, and the sources beside them that SourceInputs reads. A test plants a
// change in the copy and never touches the module's own files.
func moduleCopy(test *testing.T) string {
	test.Helper()
	root := test.TempDir()
	copyFile := func(relative string) {
		contents, readError := os.ReadFile(filepath.Join(moduleRoot, relative))
		if readError != nil {
			test.Fatal(readError)
		}
		destination := filepath.Join(root, relative)
		if createDirectoryError := os.MkdirAll(filepath.Dir(destination), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(destination, contents, 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	for _, relative := range []string{
		"internal/documentation_data/SwiftPortVerdicts.json",
		"swift_language/Rules.json",
		"CHANGELOG.md",
		"documentation/changelog/2026-11/05-bbp9r1k.md",
		paths.RuleNamesPath,
		paths.RuleRecordPath,
	} {
		copyFile(relative)
	}
	records, globError := filepath.Glob(filepath.Join(moduleRoot, "bench", "results", "*.json"))
	if globError != nil {
		test.Fatal(globError)
	}
	for _, record := range records {
		copyFile(filepath.Join("bench", "results", filepath.Base(record)))
	}
	walkError := filepath.WalkDir(filepath.Join(
		moduleRoot,
		paths.Directory,
	), func(path string, entry os.DirEntry, pathError error) error {
		if pathError != nil || entry.IsDir() {
			return pathError
		}
		relative, relativePathError := filepath.Rel(moduleRoot, path)
		if relativePathError != nil {
			return relativePathError
		}
		copyFile(relative)
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return root
}

// recordsReproducing is capture records from which PickExamples picks exactly these examples: the shown
// cases as they were asserted, and every other message id and fix kind as a case run with options, which
// counts and is never shown.
func recordsReproducing(examples documentation_data.Examples) []capture.Record {
	var records []capture.Record
	if firing := examples.Firing; firing != nil {
		outcome := capture.OutcomeFindings
		if firing.FixedSource != "" {
			outcome = capture.OutcomeFixed
		}
		records = append(records, capture.Record{Rule: examples.Rule, File: firing.File, Source: firing.Source,
			Outcome: outcome, Findings: firing.Findings, FixedSource: firing.FixedSource})
	}
	if clean := examples.Clean; clean != nil {
		records = append(
			records,
			capture.Record{Rule: examples.Rule, File: clean.File, Source: clean.Source, Outcome: capture.OutcomeClean},
		)
	}
	suggestions := 0
	if examples.AssertsSuggestion {
		suggestions = 1
	}
	for _, id := range examples.AssertedMessageIds {
		records = append(
			records,
			capture.Record{
				Rule:     examples.Rule,
				File:     "options.ts",
				Source:   id,
				Options:  json.RawMessage(`{}`),
				Outcome:  capture.OutcomeFindings,
				Findings: []capture.Finding{{MessageId: id, Fix: examples.AssertsFix, Suggestions: suggestions}},
			},
		)
	}
	if len(records) == 0 {
		records = append(records, capture.Record{
			Rule:    examples.Rule,
			File:    "options.ts",
			Options: json.RawMessage(`{}`),
			Outcome: capture.OutcomeClean,
		})
	}
	return records
}

// lintTestsAsCommitted is a capture whose lint tests assert exactly the module's committed examples: what
// the real capture records when the committed examples are current.
func lintTestsAsCommitted(test *testing.T) func(directory string) error {
	test.Helper()
	committed, readCommittedExamplesError := documentation_data.ReadCommittedExamples(moduleRoot)
	if readCommittedExamplesError != nil {
		test.Fatal(readCommittedExamplesError)
	}
	if len(committed) == 0 {
		test.Fatal("the module has no committed examples, so a check against them would prove nothing")
	}
	return func(directory string) error {
		if createDirectoryError := os.MkdirAll(directory, 0o755); createDirectoryError != nil {
			return createDirectoryError
		}
		var lines []string
		for _, examples := range committed {
			for _, record := range recordsReproducing(examples) {
				encoded, encodeError := json.Marshal(record)
				if encodeError != nil {
					return encodeError
				}
				lines = append(lines, string(encoded))
			}
		}
		sort.Strings(lines)
		return os.WriteFile(filepath.Join(directory, "capture-1.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644)
	}
}

// noHelp leaves cli.json out of the check, since building the binary is not what this test is about.
func noHelp(string) ([]byte, map[string][]byte, error) { return nil, nil, nil }

// plantStaleExample rewrites one committed example's firing source in root, as an example looks when its
// rule's tests changed and nobody recaptured, and returns its path.
func plantStaleExample(test *testing.T, root string) string {
	test.Helper()
	committed, readCommittedExamplesError := documentation_data.ReadCommittedExamples(root)
	if readCommittedExamplesError != nil {
		test.Fatal(readCommittedExamplesError)
	}
	var names []string
	for name, examples := range committed {
		if examples.Firing != nil {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	planted := committed[names[0]]
	firing := *planted.Firing
	firing.Source += "// a case the rule's tests no longer assert\n"
	planted.Firing = &firing
	encoded, encodeError := json.MarshalIndent(planted, "", "    ")
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	path := documentation_data.ExamplePath(planted.Rule)
	// In the standard format, as the generator writes an example, so the only thing stale about it is its case.
	formatted, formatStandardError := native.FormatStandard(path, append(encoded, '\n'))
	if formatStandardError != nil {
		test.Fatal(formatStandardError)
	}
	if writeError := os.WriteFile(filepath.Join(root, path), formatted, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	return path
}

// TestCheckRecapturesTheExamples is #d7vx76v in both directions: -check passes a tree whose examples are
// what the lint tests assert, and names an example planted stale. The rendering depth, which reads the
// examples back, passes the planted tree, which is why it must never be the one called a check.
func TestCheckRecapturesTheExamples(test *testing.T) {
	test.Parallel()
	capturing := lintTestsAsCommitted(test)

	test.Run("a fresh tree passes -check", func(test *testing.T) {
		test.Parallel()
		root := moduleCopy(test)
		stale, staleFilesError := staleFiles(
			sources{root: root, help: noHelp, capture: capturing},
			test.TempDir(),
			true,
		)
		if staleFilesError != nil {
			test.Fatal(staleFilesError)
		}
		if len(stale) > 0 {
			test.Errorf("a copy of the module's own files is stale: %v", stale)
		}
	})

	test.Run("a planted stale example fails -check", func(test *testing.T) {
		test.Parallel()
		root := moduleCopy(test)
		planted := plantStaleExample(test, root)
		stale, staleFilesError := staleFiles(
			sources{root: root, help: noHelp, capture: capturing},
			test.TempDir(),
			true,
		)
		if staleFilesError != nil {
			test.Fatal(staleFilesError)
		}
		if !slices.Contains(stale, planted) {
			test.Errorf("-check missed the planted %s: %v", planted, stale)
		}
	})

	test.Run("the rendering depth cannot see a stale example", func(test *testing.T) {
		test.Parallel()
		root := moduleCopy(test)
		plantStaleExample(test, root)
		noCapture := func(string) error {
			test.Error("the rendering depth ran the lint tests")
			return nil
		}
		stale, staleFilesError := staleFiles(
			sources{root: root, help: noHelp, capture: noCapture},
			test.TempDir(),
			false,
		)
		if staleFilesError != nil {
			test.Fatal(staleFilesError)
		}
		if len(stale) > 0 {
			test.Errorf("the rendering depth reads the examples back, so it should find nothing stale here: %v", stale)
		}
	})

	test.Run("a capture that recorded nothing is refused", func(test *testing.T) {
		test.Parallel()
		recordsNothing := func(directory string) error { return os.MkdirAll(directory, 0o755) }
		_, staleFilesError := staleFiles(
			sources{root: moduleCopy(test), help: noHelp, capture: recordsNothing},
			test.TempDir(),
			true,
		)
		if staleFilesError == nil || !strings.Contains(staleFilesError.Error(), "recorded no case") {
			test.Errorf("an empty capture passed as a check: %v", staleFilesError)
		}
	})

	test.Run("a firing case with no finding is refused by its rule's name", func(test *testing.T) {
		test.Parallel()
		const ruleName = "react/no-array-index-key"
		// The shortest source there can be, so it is the firing example the generator picks for the rule.
		silent, encodeError := json.Marshal(capture.Record{
			Rule:    ruleName,
			File:    "silent.tsx",
			Outcome: capture.OutcomeFindings,
		})
		if encodeError != nil {
			test.Fatal(encodeError)
		}
		recordsASilentCase := func(directory string) error {
			if captureError := capturing(directory); captureError != nil {
				return captureError
			}
			return os.WriteFile(filepath.Join(directory, "capture-2.jsonl"), append(silent, '\n'), 0o644)
		}
		var output bytes.Buffer
		writeError := writeFiles(
			sources{root: moduleCopy(test), help: noHelp, capture: recordsASilentCase},
			test.TempDir(),
			true,
			&output,
		)
		if writeError == nil || !strings.Contains(writeError.Error(), ruleName) {
			test.Errorf("a firing case with no finding was not refused by name: %v", writeError)
		}
		if output.Len() > 0 {
			test.Errorf("the refused write wrote files:\n%s", output.String())
		}
	})
}

// A rule that is gone and not listed as retired fails every write, its files written, and stays in the record, so
// running the generator again never quiets it. Once a person deletes its line, no write brings it back. A record that
// lacks a rule is stale, as any file that is behind.
func TestAWriteFailsWhileARuleIsGoneAndUnlisted(test *testing.T) {
	test.Parallel()
	const gone = "nexus/gone"
	root := moduleCopy(test)
	recordPath := filepath.Join(root, filepath.FromSlash(paths.RuleRecordPath))
	committed, readError := os.ReadFile(recordPath)
	if readError != nil {
		test.Fatal(readError)
	}
	first, isCut := strings.CutSuffix(string(committed), "\n")
	if !isCut {
		test.Fatal("the committed record doesn't end in a line break")
	}
	source := sources{root: root, help: noHelp}
	writeRecord := func(contents string) {
		test.Helper()
		if writeError := os.WriteFile(recordPath, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}

	writeRecord(first + "\n" + gone + "\n")
	for range 2 {
		var output bytes.Buffer
		if writeError := writeFiles(source, test.TempDir(), false, &output); !errors.Is(writeError, errorUnlisted) {
			test.Errorf("a write with %s gone and unlisted returned %v, want errorUnlisted", gone, writeError)
		}
		if said := documentation_data.UnlistedRetirementMessage(gone); !strings.Contains(output.String(), said) {
			test.Errorf("the write doesn't say %q:\n%s", said, output.String())
		}
		written, readError := os.ReadFile(recordPath)
		if readError != nil {
			test.Fatal(readError)
		}
		if !slices.Contains(strings.Split(string(written), "\n"), gone) {
			test.Errorf("the write took %s out of the record", gone)
		}
	}

	writeRecord(string(committed))
	if writeError := writeFiles(source, test.TempDir(), false, &bytes.Buffer{}); writeError != nil {
		test.Errorf("a write with the line deleted by hand failed: %v", writeError)
	}
	if written, readError := os.ReadFile(recordPath); readError != nil || !bytes.Equal(written, committed) {
		test.Errorf("a write changed the record once the line was deleted, or it can't be read: %v", readError)
	}

	const recorded = "max-lines"
	writeRecord(strings.Replace(string(committed), "\n"+recorded+"\n", "\n", 1))
	stale, staleFilesError := staleFiles(source, test.TempDir(), false)
	if staleFilesError != nil {
		test.Fatal(staleFilesError)
	}
	if !slices.Equal(stale, []string{paths.RuleRecordPath}) {
		test.Errorf("a record that lacks %s leaves %v stale, want the record alone", recorded, stale)
	}
}
