package registry

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/lint/rule"
	"github.com/system-inc/cohere/internal/lint/testing"
)

/*
 * ESLint 10.8.1's own test rows for every core rule cohere registers, replayed through cohere's rule
 * (#jjfa7qb). Each rule's authority is whoever wrote it, not whichever reimplementation we ported from,
 * and these rows are what ESLint's authors believe each rule does.
 *
 * The rows are vendored in testdata/eslint-corpus/eslint-10.8.1, one file per rule, each with ESLint's
 * verdict recorded when it was extracted (internal/lint/tools/eslint_corpus/extract.mjs, which nothing
 * runs). Every row runs as a module named Case.ts in both linters. A row agrees when cohere reports
 * findings at the same places ESLint does, the same start and end offsets and not only the same text,
 * with the same message ids, and, where ESLint's rule fixes, fixes the row to the same source.
 *
 * Message ids compare through eslintMessageIds, which names cohere's id for ESLint's where a port chose
 * another name for the same message. Fixes compare as one pass, which is what RuleTester asserts as a
 * row's output: ESLint's fixes once through its SourceCodeFixer, and cohere's once through the fix pass,
 * overlap policy and parse refusal included. A row of a fixable rule whose fix ESLint did not make
 * records a null output, and cohere fixing it is a disagreement as much as cohere not fixing one ESLint
 * did.
 *
 * Every row that does not agree is listed in known-gaps.json under its rule, with the way it disagrees,
 * and the list is held exactly: an unlisted disagreement fails, a listed one that now disagrees
 * differently fails, and a listed one that now agrees fails until it is taken off. The list only shrinks
 * on purpose. Kirk's resolution order decides each one: first principles, and ESLint when that is
 * unclear. A divergence kept on first principles is recorded at the rule's line as well as here.
 *
 * COHERE_ESLINT_CORPUS_WRITE_GAPS=1 rewrites the list from what the run found, for a wave that settles
 * rows. Read the diff it leaves: a row leaving the list is the point, a row joining it is a regression.
 */

const (
	eslintCorpusDirectory = "testdata/eslint-corpus/eslint-10.8.1"
	eslintCorpusGapsFile  = "testdata/eslint-corpus/known-gaps.json"

	// The whole of ESLint 10.8.1's test rows for the 168 core rules cohere registers. Asserted so a
	// re-extract that lost rows fails here rather than reading as agreement.
	eslintCorpusRowCount = 18588
)

// eslintCorpusRow is one vendored row: the code, its options, and ESLint's verdict as message id and offsets,
// with the fixed source where ESLint's rule fixes
type eslintCorpusRow struct {
	Code        string            `json:"code"`
	Options     []json.RawMessage `json:"options"`
	UsesGlobals bool              `json:"usesGlobals"`
	Skipped     string            `json:"skipped"`
	EsLint      []eslintFinding   `json:"eslint"`

	// Output is ESLint's source after one pass of the row's fixes, as JSON: a string, or null where the rule
	// fixed nothing. Empty where the extractor recorded none, for a rule ESLint does not declare fixable or a
	// row with no findings.
	Output json.RawMessage `json:"output"`

	// Key is the row's key as the extractor computed it, written only for a row too large to vendor, whose
	// code is cut and so no longer hashes to it.
	Key string `json:"key"`
}

// key names a row by its code and options, so the gaps list survives a re-extract that reorders rows
func (row eslintCorpusRow) key() string {
	if row.Key != "" {
		return row.Key
	}
	// Ignored: the options were decoded from the corpus file as raw JSON, so encoding them again cannot fail.
	options, _ := json.Marshal(row.Options)
	sum := sha256.Sum256([]byte(row.Code + "\x00" + string(options)))
	return hex.EncodeToString(sum[:6])
}

// bindCorpusOptions binds the rule to a row's ESLint options, as the config layer would
func bindCorpusOptions(registration rule.Entry, options []json.RawMessage) (rule.Bound, string) {
	switch registration.Arity {
	case rule.OptionArityList:
		var list []byte
		if len(options) > 0 {
			var encodeError error
			list, encodeError = json.Marshal(options)
			if encodeError != nil {
				return rule.Bound{}, "options did not encode: " + encodeError.Error()
			}
		}
		bound, bindError := registration.Bind(list, rule.OptionsBase{})
		if bindError != nil {
			return rule.Bound{}, "options refused: " + bindError.Error()
		}
		return bound, ""
	case rule.OptionArityOne:
		if len(options) > 1 {
			return rule.Bound{}, "more option elements than cohere's decoder takes"
		}
		if len(options) == 0 {
			return registration.Unconfigured, ""
		}
		bound, bindError := registration.Bind(options[0], rule.OptionsBase{})
		if bindError != nil {
			return rule.Bound{}, "options refused: " + bindError.Error()
		}
		return bound, ""
	case rule.OptionArityAt:
		return rule.Bound{}, "options anchored on disk, which a corpus row cannot name"
	default:
		if len(options) > 0 {
			return rule.Bound{}, "cohere's rule takes no options"
		}
		return registration.Unconfigured, ""
	}
}

// utf16ToByteOffsets maps each UTF-16 offset in code to its byte offset, one entry past the end included.
//
// ESLint's offsets are JavaScript string indices, which count UTF-16 code units, and Go slices bytes. On
// ASCII the two agree, so the difference hid until a row had a non-ASCII character before its finding:
// then the expected slice was the wrong text, and 122 rows of the unicode rules read as span gaps that
// were not there. A character outside the Basic Multilingual Plane is two units and four bytes; a lone
// surrogate, which several rows hold on purpose, decodes to U+FFFD, one unit either way.
func utf16ToByteOffsets(code string) []int {
	offsets := make([]int, 0, len(code)+1)
	for index, character := range code {
		offsets = append(offsets, index)
		if character > 0xFFFF {
			offsets = append(offsets, index)
		}
	}
	return append(offsets, len(code))
}

// corpusMessageIds is how one rule's message ids meet ESLint's: cohere's id to ESLint's where the port named
// a message differently (eslintMessageIds), and every id ESLint reports anywhere in the rule's rows, which
// tells an id the map lacks from an id that is ESLint's and still not the one ESLint reports at that place.
type corpusMessageIds struct {
	toEsLint map[string]string
	esLint   map[string]bool
}

// corpusFinding is one finding as the verdict compares it: where, as byte offsets, and its message id in
// ESLint's vocabulary
type corpusFinding struct {
	place     string
	messageId string
}

// corpusPlaces is the findings' places alone, sorted, so two lists compare as multisets of places
func corpusPlaces(findings []corpusFinding) string {
	places := make([]string, 0, len(findings))
	for _, finding := range findings {
		places = append(places, finding.place)
	}
	sort.Strings(places)
	return strings.Join(places, "\x00")
}

// sortCorpusFindings orders findings by place and then id, so two lists with the same places compare as
// multisets of findings
func sortCorpusFindings(findings []corpusFinding) {
	sort.Slice(findings, func(first, second int) bool {
		if findings[first].place != findings[second].place {
			return findings[first].place < findings[second].place
		}
		return findings[first].messageId < findings[second].messageId
	})
}

// corpusVerdict replays one row through the rule and says how cohere's answer compares with ESLint's.
//
// Places are asked first, then message ids, then the fix, and the first question that disagrees names the
// verdict: an id is only comparable on a finding both linters put in one place, and a fix only once both
// found the same things.
func corpusVerdict(test *testing.T, registration rule.Entry, row eslintCorpusRow, messageIds corpusMessageIds) string {
	bound, problem := bindCorpusOptions(registration, row.Options)
	if problem != "" {
		return "options"
	}

	var result rule_testing.Result
	ran := false
	// Not parallel: the verdict reads result and ran as soon as Run returns, and a parallel subtest would
	// not have run by then. The rules' own subtests are what run side by side.
	test.Run(row.key(), func(test *testing.T) {
		result = rule_testing.RunTypedVerbatimBound(test, bound, "Case.ts", row.Code)
		ran = true
	})
	if !ran {
		return "harness"
	}

	// The row is written verbatim, so cohere's offsets are into the row's own bytes, with one
	// exception: the compiler's reader drops a leading byte order mark, so the file cohere sees is the
	// row without it. ESLint's offsets are moved into that same text. ESLint counts columns after the
	// mark, and the extractor counted line starts with it, so a finding on the first line is already an
	// offset into the text without the mark, and one on a later line is one unit past it.
	//
	// The places compare as offsets and not as text. Comparing the text alone read a finding on the
	// wrong occurrence of the same text as agreement: ESLint reports prefer-const at the write in
	// `let x; x = 0;` and the port at the declaration, both slices are `x`, and the row agreed even
	// across two lines (#jjfa7qb). TestCorpusVerdictComparesPlaces plants that shape.
	code := row.Code
	firstLineEnd := -1
	if strings.HasPrefix(code, "\ufeff") {
		code = strings.TrimPrefix(code, "\ufeff")
		firstLineEnd = utf16LineBreakEnd(row.Code)
	}
	if result.SourceFile.Text() != code {
		return "harness"
	}
	byteOffset := utf16ToByteOffsets(code)
	expected := make([]corpusFinding, 0, len(row.EsLint))
	for _, finding := range row.EsLint {
		start, end := finding.start, finding.end
		if firstLineEnd >= 0 {
			if start >= firstLineEnd {
				start--
			}
			if end >= firstLineEnd {
				end--
			}
		}
		expected = append(expected, corpusFinding{
			place:     corpusPlace(byteOffset[start], byteOffset[end]),
			messageId: finding.messageId,
		})
	}
	reported := make([]corpusFinding, 0, len(result.Diagnostics))
	unmapped := false
	for _, diagnostic := range result.Diagnostics {
		start, end := diagnostic.Range.Pos(), diagnostic.Range.End()
		place := fmt.Sprintf("<range %d-%d>", start, end)
		if start >= 0 && end <= len(code) && start <= end {
			place = corpusPlace(start, end)
		}
		messageId, isMapped := messageIds.toEsLint[diagnostic.Message.Id]
		if !isMapped {
			messageId = diagnostic.Message.Id
			if !messageIds.esLint[messageId] {
				unmapped = true
			}
		}
		reported = append(reported, corpusFinding{place: place, messageId: messageId})
	}
	samePlaces := corpusPlaces(reported) == corpusPlaces(expected)
	sortCorpusFindings(expected)
	sortCorpusFindings(reported)
	sameIds := samePlaces && slices.Equal(reported, expected)

	switch {
	case !samePlaces && row.UsesGlobals:
		// ESLint's globals are configuration cohere has no counterpart for: it asks the checker what a name is
		return "globals"
	case !samePlaces && len(reported) == len(expected):
		return "span"
	case !samePlaces && len(reported) > len(expected):
		return "extra"
	case !samePlaces:
		return "missing"
	case !sameIds && unmapped:
		// cohere reported an id ESLint never reports for this rule, and eslintMessageIds names no ESLint id for it
		return "unmapped"
	case !sameIds:
		return "id"
	}

	if len(row.Output) == 0 {
		return "agree"
	}
	var esLintOutput *string
	if decodeError := json.Unmarshal(row.Output, &esLintOutput); decodeError != nil {
		test.Errorf("row %s: reading ESLint's output %s: %v", row.key(), row.Output, decodeError)
		return "harness"
	}
	// A null output is ESLint fixing nothing, so the row as cohere read it is what a fix must leave. A row
	// that began with a byte order mark is compared without it, since cohere's text never held it.
	wanted := code
	if esLintOutput != nil {
		wanted = *esLintOutput
		if firstLineEnd >= 0 {
			wanted = strings.TrimPrefix(wanted, "\ufeff")
		}
	}
	fixed := corpusFixedSource(result)
	switch {
	case fixed == wanted:
		return "agree"
	case fixed == code:
		return "unfixed"
	default:
		return "fix"
	}
}

// corpusFixedSource is the row's source after one pass of cohere's fixes, through the fix pass itself: its
// overlap policy, its back to front application, and its refusal of a pass that leaves the file unparsed.
// One pass because that is what ESLint's RuleTester asserts as a row's output, and a second pass would
// apply fixes ESLint's row never saw. The text is returned unchanged where the fix pass could not start,
// for a row whose text the compiler's parser refuses, as cohere would leave such a file.
func corpusFixedSource(result rule_testing.Result) string {
	text := result.SourceFile.Text()
	proposed := false
	// Two passes: the first applies the row's fixes and the second, proposing nothing, is how FixText
	// learns the file settled, since a budget spent while fixes still landed discards them all.
	fixResult, fixError := edit.FixText(result.SourceFile.FileName().AsString(), text,
		func(string, string) ([]edit.Proposal, error) {
			if proposed {
				return nil, nil
			}
			proposed = true
			return edit.ProposalsFrom(result.Diagnostics), nil
		}, 2)
	if fixError != nil {
		return text
	}
	return fixResult.Text
}

// utf16LineBreakEnd is the UTF-16 offset just past the first line break, as the extractor counts line
// starts, or one past the end when there is none.
func utf16LineBreakEnd(code string) int {
	units := 0
	runes := []rune(code)
	for index, character := range runes {
		switch character {
		case '\r':
			if index+1 < len(runes) && runes[index+1] == '\n' {
				return units + 2
			}
			return units + 1
		case '\n', '\u2028', '\u2029':
			return units + 1
		}
		units++
		if character > 0xFFFF {
			units++
		}
	}
	return units + 1
}

// corpusPlace names a finding by where it is, as byte offsets into the row's code.
func corpusPlace(start int, end int) string {
	return fmt.Sprintf("%d-%d", start, end)
}

func TestCohereAgreesWithEsLintsCoreCorpus(test *testing.T) {
	test.Parallel()

	registrations := map[string]rule.Entry{}
	coreRules := []string{}
	for _, registration := range rule.Registered() {
		registrations[registration.Name] = registration
		if !strings.Contains(registration.Name, "/") {
			coreRules = append(coreRules, registration.Name)
		}
	}

	gapsText, readError := os.ReadFile(eslintCorpusGapsFile)
	if readError != nil {
		test.Fatal(readError)
	}
	knownGaps := map[string]map[string]string{}
	if decodeError := json.Unmarshal(gapsText, &knownGaps); decodeError != nil {
		test.Fatalf("reading %s: %v", eslintCorpusGapsFile, decodeError)
	}

	corpus := map[string][]eslintCorpusRow{}
	rowCount := 0
	for _, name := range coreRules {
		text, readError := os.ReadFile(filepath.Join(eslintCorpusDirectory, name+".json"))
		if readError != nil {
			test.Errorf("%s has no vendored ESLint rows: re-extract with internal/lint/tools/eslint_corpus", name)
			continue
		}
		var rows []eslintCorpusRow
		if decodeError := json.Unmarshal(text, &rows); decodeError != nil {
			test.Fatalf("reading %s's rows: %v", name, decodeError)
		}
		corpus[name] = rows
		rowCount += len(rows)
	}
	if rowCount != eslintCorpusRowCount {
		test.Fatalf("%d vendored rows, and ESLint 10.8.1 has %d for these rules: a re-extract lost or gained rows",
			rowCount, eslintCorpusRowCount)
	}
	for name := range knownGaps {
		if _, isCore := corpus[name]; !isCore {
			test.Errorf("known-gaps.json lists %s, which has no vendored rows", name)
		}
	}

	// Each rule's ids as ESLint reports them across its rows, and the map from cohere's where they differ.
	// A mapping onto an id ESLint never reports for the rule is a map gone stale or written wrong.
	messageIds := map[string]corpusMessageIds{}
	for name, rows := range corpus {
		esLintIds := map[string]bool{}
		for _, row := range rows {
			for _, finding := range row.EsLint {
				esLintIds[finding.messageId] = true
			}
		}
		messageIds[name] = corpusMessageIds{toEsLint: eslintMessageIds[name], esLint: esLintIds}
		for cohereId, esLintId := range eslintMessageIds[name] {
			if !esLintIds[esLintId] {
				test.Errorf("eslintMessageIds maps %s's %q to %q, which ESLint never reports for it",
					name, cohereId, esLintId)
			}
		}
	}
	for name := range eslintMessageIds {
		if _, isCore := corpus[name]; !isCore {
			test.Errorf("eslintMessageIds names %s, which has no vendored rows", name)
		}
	}

	var mutex sync.Mutex
	found := map[string]map[string]string{}
	// Not parallel: this group holds its parallel per-rule subtests until they finish, so the test can
	// read found after it returns.
	test.Run("rules", func(test *testing.T) {
		for _, name := range coreRules {
			rows, hasRows := corpus[name]
			if !hasRows {
				continue
			}
			test.Run(name, func(test *testing.T) {
				test.Parallel()
				gaps := map[string]string{}
				for _, row := range rows {
					if row.Skipped != "" {
						continue
					}
					if verdict := corpusVerdict(test, registrations[name], row, messageIds[name]); verdict != "agree" {
						gaps[row.key()] = verdict
					}
				}
				mutex.Lock()
				found[name] = gaps
				mutex.Unlock()

				listed := knownGaps[name]
				for key, verdict := range gaps {
					switch listedVerdict, isListed := listed[key]; {
					case !isListed:
						test.Errorf("row %s disagrees with ESLint (%s) and is not a known gap", key, verdict)
					case listedVerdict != verdict:
						test.Errorf("row %s is a known %s gap and now disagrees as %s", key, listedVerdict, verdict)
					}
				}
				for key := range listed {
					if _, stillDisagrees := gaps[key]; !stillDisagrees {
						test.Errorf("row %s now agrees with ESLint: take it off known-gaps.json", key)
					}
				}
			})
		}
	})

	if os.Getenv("COHERE_ESLINT_CORPUS_WRITE_GAPS") == "1" {
		for name, gaps := range found {
			if len(gaps) == 0 {
				delete(found, name)
			}
		}
		encoded, encodeError := json.MarshalIndent(found, "", "    ")
		if encodeError != nil {
			test.Fatal(encodeError)
		}
		if writeError := os.WriteFile(eslintCorpusGapsFile, append(encoded, '\n'), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
}

// ESLint counts UTF-16 units: é is one unit and two bytes, 😀 is two units and four bytes.
func TestUtf16OffsetsBecomeByteOffsets(test *testing.T) {
	test.Parallel()

	code := "é😀x"
	offsets := utf16ToByteOffsets(code)
	// Units: é at 0, 😀 at 1 and 2, x at 3, the end at 4
	want := []int{0, 2, 2, 6, 7}
	if fmt.Sprint(offsets) != fmt.Sprint(want) {
		test.Fatalf("offsets %v, want %v", offsets, want)
	}
	if got := code[offsets[3]:offsets[4]]; got != "x" {
		test.Fatalf("unit 3 slices to %q, want x", got)
	}
}

// TestCorpusVerdictComparesPlaces plants the shape a text-only comparison read as agreement, and its
// twin.
//
// The probe reports one occurrence of `x` in `let x; x = 0;`. A row whose ESLint finding is the other
// `x` has the same text and a different place, and must not agree: it is a span gap. Its twin names
// the same `x` and must agree. Behind a leading blank line, which the corpus no longer trims, both
// still hold. Behind a byte order mark, which the compiler's reader drops, ESLint's offset on the first
// line is already past the mark and one on a later line is not, so both lines are planted.
func TestCorpusVerdictComparesPlaces(test *testing.T) {
	test.Parallel()

	probe := func(occurrence int) rule.Entry {
		return rule_testing.EntryOf(test, rule.Rule[rule.NoOptions]{
			Name: "corpus-place-probe",
			Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
				seen := 0
				return rule.Listeners{
					ast.KindIdentifier: func(node *ast.Node) {
						if node.Text() != "x" {
							return
						}
						seen++
						if seen == occurrence {
							ruleContext.ReportNode(node, rule.Message{Id: "probe", Description: "One x."})
						}
					},
				}
			},
		})
	}

	cases := []struct {
		name       string
		code       string
		occurrence int
		start      int
		want       string
	}{
		{"same text, another place", "let x; x = 0;", 1, 7, "span"},
		{"same text, the same place", "let x; x = 0;", 1, 4, "agree"},
		{"behind a blank line, another place", "\nlet x; x = 0;", 1, 8, "span"},
		{"behind a blank line, the same place", "\nlet x; x = 0;", 1, 5, "agree"},
		{"behind a mark, the first line", "\ufefflet x; x = 0;", 1, 4, "agree"},
		{"behind a mark, the first line, another place", "\ufefflet x; x = 0;", 1, 7, "span"},
		{"behind a mark, a later line", "\ufefflet x;\nx = 0;", 2, 8, "agree"},
		{"behind a mark, a later line, another place", "\ufefflet x;\nx = 0;", 1, 8, "span"},
	}
	for _, testCase := range cases {
		row := eslintCorpusRow{
			Code:   testCase.code,
			EsLint: []eslintFinding{{messageId: "probe", start: testCase.start, end: testCase.start + 1}},
		}
		messageIds := corpusMessageIds{esLint: map[string]bool{"probe": true}}
		if verdict := corpusVerdict(test, probe(testCase.occurrence), row, messageIds); verdict != testCase.want {
			test.Errorf("%s: the verdict is %q, want %q", testCase.name, verdict, testCase.want)
		}
	}
}

// TestCorpusVerdictComparesIdsAndFixes plants each way a finding in ESLint's place can still disagree.
//
// The probe reports the first `x` in `let x; x = 0;` as "probe", and, when it is handed replacement text,
// fixes it to that text. An id ESLint reports for the rule but not at this place is an id gap; an id ESLint
// never reports and the map does not name is an unmapped one, and naming it in the map makes the row
// agree. A row with an output agrees only when cohere's one pass of fixes leaves exactly that text, and a
// null output, ESLint fixing nothing, holds cohere to fixing nothing too.
func TestCorpusVerdictComparesIdsAndFixes(test *testing.T) {
	test.Parallel()

	probe := func(replacement string) rule.Entry {
		return rule_testing.EntryOf(test, rule.Rule[rule.NoOptions]{
			Name: "corpus-id-probe",
			Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
				reported := false
				return rule.Listeners{
					ast.KindIdentifier: func(node *ast.Node) {
						if node.Text() != "x" || reported {
							return
						}
						reported = true
						message := rule.Message{Id: "probe", Description: "One x."}
						if replacement == "" {
							ruleContext.ReportNode(node, message)
							return
						}
						ruleContext.ReportNodeWithFixes(node, message, ruleContext.ReplaceNode(node, replacement))
					},
				}
			},
		})
	}

	cases := []struct {
		name        string
		replacement string
		esLintId    string
		esLintIds   []string
		toEsLint    map[string]string
		output      string
		want        string
	}{
		{"the same id", "", "probe", []string{"probe"}, nil, "", "agree"},
		{"another of ESLint's ids", "", "other", []string{"probe", "other"}, nil, "", "id"},
		{"an id ESLint never reports", "", "renamed", []string{"renamed"}, nil, "", "unmapped"},
		{"an id the map names", "", "renamed", []string{"renamed"}, map[string]string{"probe": "renamed"}, "", "agree"},
		{
			"the map naming the wrong id", "", "renamed", []string{"renamed", "other"},
			map[string]string{"probe": "other"}, "", "id",
		},
		{"the same fix", "y", "probe", []string{"probe"}, nil, `"let y; x = 0;"`, "agree"},
		{"another fix", "z", "probe", []string{"probe"}, nil, `"let y; x = 0;"`, "fix"},
		{"a fix ESLint does not make", "y", "probe", []string{"probe"}, nil, "null", "fix"},
		{"no fix where ESLint fixes", "", "probe", []string{"probe"}, nil, `"let y; x = 0;"`, "unfixed"},
		{"no fix where ESLint makes none", "", "probe", []string{"probe"}, nil, "null", "agree"},
	}
	for _, testCase := range cases {
		row := eslintCorpusRow{
			Code:   "let x; x = 0;",
			EsLint: []eslintFinding{{messageId: testCase.esLintId, start: 4, end: 5}},
			Output: json.RawMessage(testCase.output),
		}
		messageIds := corpusMessageIds{toEsLint: testCase.toEsLint, esLint: map[string]bool{}}
		for _, id := range testCase.esLintIds {
			messageIds.esLint[id] = true
		}
		if verdict := corpusVerdict(test, probe(testCase.replacement), row, messageIds); verdict != testCase.want {
			test.Errorf("%s: the verdict is %q, want %q", testCase.name, verdict, testCase.want)
		}
	}
}
