package documentation_data

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/system-inc/cohere/internal/documentation_data/capture"
	"github.com/system-inc/cohere/internal/documentation_data/paths"
)

// Examples is examples/<rule>.json: the cases a rule's own tests assert, the shortest of each kind that
// parses, and what every asserted case says about the rule.
type Examples struct {
	Rule string `json:"rule"`
	// Firing is the shortest case the tests assert findings on, with its fixed source when the rule's
	// tests assert one. Clean is the shortest case they assert silence on.
	Firing *Example `json:"firing,omitempty"`
	Clean  *Example `json:"clean,omitempty"`
	// AssertedMessageIds is every message id any asserted case reported, sorted.
	AssertedMessageIds []string `json:"assertedMessageIds,omitempty"`
	// AssertsFix and AssertsSuggestion are whether any asserted case carried a fix, or a suggestion.
	AssertsFix        bool `json:"assertsFix,omitempty"`
	AssertsSuggestion bool `json:"assertsSuggestion,omitempty"`
}

// Example is one asserted case, run with no options.
//
// It has no options field on purpose. A test hands a rule its decoded options value, never the JSON a
// settings file writes, and for most rules the two differ: a list decoder's struct has no settings-file
// shape at all, and many decoders normalize what they read ("type-annotation" decodes to TypeAnnotation,
// an untagged field encodes under its Go name). Measured 2026-10-03: of 96 shown cases that ran with
// options, 157 option keys were Go field names. So a case run with options is never shown, and the field
// that could carry them does not exist.
type Example struct {
	File        string            `json:"file"`
	Source      string            `json:"source"`
	Findings    []capture.Finding `json:"findings,omitempty"`
	FixedSource string            `json:"fixedSource,omitempty"`
}

// MessageIds is what rules.json reports as the rule's message ids.
func (examples Examples) MessageIds() []string {
	return examples.AssertedMessageIds
}

// firesNothing is whether the case shown as firing holds no finding, so a reader who tries it sees nothing.
func (examples Examples) firesNothing() bool {
	return examples.Firing != nil && len(examples.Firing.Findings) == 0
}

// FixKind is what rules.json reports as the rule's fix kind, empty when no asserted case shows either.
func (examples Examples) FixKind() string {
	switch {
	case examples.AssertsFix && examples.AssertsSuggestion:
		return "both"
	case examples.AssertsFix:
		return "fix"
	case examples.AssertsSuggestion:
		return "suggestion"
	}
	return ""
}

// ReadCaptures reads every record the harness wrote into directory.
func ReadCaptures(directory string) ([]capture.Record, error) {
	paths, globError := filepath.Glob(filepath.Join(directory, "capture-*.jsonl"))
	if globError != nil {
		return nil, globError
	}
	sort.Strings(paths)
	var records []capture.Record
	for _, path := range paths {
		file, openError := os.Open(path)
		if openError != nil {
			return nil, openError
		}
		scanner := bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 0, 1<<20), 1<<28)
		for scanner.Scan() {
			var record capture.Record
			if decodeError := json.Unmarshal(scanner.Bytes(), &record); decodeError != nil {
				file.Close() // Ignored: the file was only read, and the decode error is the failure to report.
				return nil, fmt.Errorf("documentation_data: %s: %w", path, decodeError)
			}
			records = append(records, record)
		}
		scanError := scanner.Err()
		file.Close() // Ignored: the file was only read, and everything it held was already scanned.
		if scanError != nil {
			return nil, fmt.Errorf("documentation_data: %s: %w", path, scanError)
		}
	}
	return records, nil
}

// PickExamples chooses each rule's examples from its captured records, and returns how many distinct
// cases ran with options, which count toward a rule's message ids and fix kind and are never shown.
//
// The shortest case wins, among those a reader can run as shown: run with no options (see Example), a case
// that parses before one that doesn't, and then a case standing alone before one whose program held other
// files. A rule whose tests assert a fix shows a case with its fixed source. Ties break on everything an
// example shows (compareCases), so the choice never depends on the order the tests ran in.
//
// Tests assert one source against different programs, so records alike in rule, file, source, options and
// outcome can differ in their findings and fixed source. Every record is read for the rule's message ids
// and fix kind and stands to be picked, since keeping one of them would let the first test to run decide.
// Only the count of cases run with options counts them as one.
func PickExamples(records []capture.Record) (map[string]Examples, int) {
	type caseKey struct{ rule, file, source, options, outcome string }
	ranWithOptions := map[caseKey]bool{}
	byRule := map[string][]capture.Record{}
	for _, record := range records {
		if record.Rule == "" {
			continue
		}
		if len(record.Options) > 0 {
			ran := caseKey{record.Rule, record.File, record.Source, string(record.Options), record.Outcome}
			ranWithOptions[ran] = true
		}
		byRule[record.Rule] = append(byRule[record.Rule], record)
	}

	picked := make(map[string]Examples, len(byRule))
	for name, cases := range byRule {
		examples := Examples{Rule: name}
		messageIds := map[string]bool{}
		var firing []capture.Record
		var clean []capture.Record
		var fixed []capture.Record
		for _, record := range cases {
			for _, finding := range record.Findings {
				messageIds[finding.MessageId] = true
				examples.AssertsFix = examples.AssertsFix || finding.Fix
				examples.AssertsSuggestion = examples.AssertsSuggestion || finding.Suggestions > 0
			}
			if len(record.Options) > 0 {
				continue
			}
			switch record.Outcome {
			case capture.OutcomeClean:
				clean = append(clean, record)
			case capture.OutcomeFindings:
				firing = append(firing, record)
			case capture.OutcomeFixed:
				fixed = append(fixed, record)
			}
		}
		for id := range messageIds {
			examples.AssertedMessageIds = append(examples.AssertedMessageIds, id)
		}
		sort.Strings(examples.AssertedMessageIds)
		if len(fixed) > 0 {
			firing = fixed
		}
		examples.Firing = shortest(firing)
		examples.Clean = shortest(clean)
		picked[name] = examples
	}
	return picked, len(ranWithOptions)
}

// shortest is the case PickExamples prefers among candidates, or nil when there are none.
func shortest(candidates []capture.Record) *Example {
	if len(candidates) == 0 {
		return nil
	}
	best := slices.MinFunc(candidates, compareCases)
	return &Example{
		File:        best.File,
		Source:      best.Source,
		Findings:    best.Findings,
		FixedSource: best.FixedSource,
	}
}

// compareCases orders two cases by which a reader is better shown: one that parses, since a test of half-written
// code is often the shortest a rule has, then one standing alone, then the shorter. The rest settles a tie by all an
// example shows, so two that compare equal are shown the same.
func compareCases(left capture.Record, right capture.Record) int {
	unparsedLast := 0
	switch {
	case right.Unparsed && !left.Unparsed:
		unparsedLast = -1
	case left.Unparsed && !right.Unparsed:
		unparsedLast = 1
	}
	return cmp.Or(
		unparsedLast,
		cmp.Compare(min(left.OtherFiles, 1), min(right.OtherFiles, 1)),
		cmp.Compare(len(left.Source), len(right.Source)),
		cmp.Compare(left.Source, right.Source),
		cmp.Compare(left.File, right.File),
		cmp.Compare(left.FixedSource, right.FixedSource),
		cmp.Compare(fmt.Sprintf("%+v", left.Findings), fmt.Sprintf("%+v", right.Findings)),
	)
}

// ReadCommittedExamples reads the example files under root back, keyed by rule name, for a run that
// does not recapture.
func ReadCommittedExamples(root string) (map[string]Examples, error) {
	examples := map[string]Examples{}
	directory := filepath.Join(root, paths.ExamplesDirectory)
	walkError := filepath.WalkDir(directory, func(path string, entry os.DirEntry, pathError error) error {
		if os.IsNotExist(pathError) && path == directory {
			return filepath.SkipDir
		}
		if pathError != nil || entry.IsDir() || !strings.HasSuffix(path, ".json") {
			return pathError
		}
		contents, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		var example Examples
		if decodeError := json.Unmarshal(contents, &example); decodeError != nil {
			return fmt.Errorf("documentation_data: %s: %w", path, decodeError)
		}
		examples[example.Rule] = example
		return nil
	})
	return examples, walkError
}
