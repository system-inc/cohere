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
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
)

/*
 * The authorities' own test rows for every rule cohere ports from ESLint, eslint-plugin-react,
 * eslint-plugin-react-hooks and typescript-eslint, replayed through cohere's rule (#jjfa7qb, #1mcvp3r). Each
 * rule's authority is whoever wrote it, not whichever reimplementation we ported from, and these rows are
 * what its authors believe it does.
 *
 * The rows are vendored under testdata/<authority>-corpus/<package>-<version>, one file per rule, each with
 * the authority's verdict recorded when it was extracted (internal/typescript_language/tools/eslint_corpus/extract.mjs,
 * which nothing runs). Every core row runs as Case.ts in both linters, as the source type ESLint's test gives
 * it, a module, a script or CommonJS, which cohere runs as a module (corpusProgram.run); every React row as
 * Case.tsx; typescript-eslint's run as its tester runs them, file.ts or react.tsx in its own fixture project,
 * which is vendored beside them. A row agrees when cohere reports findings at the same places the authority
 * does, the same start and end offsets and not only the same text, with the same message ids, where the
 * authority's rule fixes, fixes the row to the same source, and offers each finding the suggestions the
 * authority's finding offers. A row's own disable comments silence cohere's findings as they silence a
 * run's, since the authority's verdict was recorded with them honoured.
 *
 * Message ids compare through eslintMessageIds, which names cohere's id for the authority's where a port chose
 * another name for the same message. Fixes compare as one pass, which is what ESLint's RuleTester asserts as
 * a row's output: the authority's fixes once through ESLint's SourceCodeFixer, and cohere's once through the
 * fix pass, overlap policy and parse refusal included. A row of a fixable rule whose fix the authority did
 * not make records a null output, and cohere fixing it is a disagreement as much as cohere not fixing one
 * the authority did.
 *
 * Suggestions compare as RuleTester asserts them: each finding's list in order, each suggestion by its id,
 * through the same map, and by the row's source with that suggestion alone applied. A finding that offers
 * none where the authority's offers some disagrees, and so does the reverse. upstream-changes.json's older
 * verdicts were recorded before suggestions were, so a row's older verdict does not compare them.
 *
 * Every row that does not agree is listed in its corpus's known-gaps.json under its rule, with the way it
 * disagrees, and the list is held exactly: an unlisted disagreement fails, a listed one that now disagrees
 * differently fails, and a listed one that now agrees fails until it is taken off. The list only shrinks
 * on purpose. Kirk's resolution order decides each one: first principles, and the authority when that is
 * unclear. A divergence kept on first principles is recorded at the rule's line as well as here.
 *
 * COHERE_ESLINT_CORPUS_WRITE_GAPS=1 rewrites the lists from what the run found, for a wave that settles
 * rows. Read the diff it leaves: a row leaving a list is the point, a row joining it is a regression.
 *
 * A corpus recorded at a later version than its ports were measured against has an upstream-changes.json
 * beside its gaps: each known gap where upstream's verdict changed between the two versions and cohere still
 * gives the older one, with that older verdict. Such a row is upstream's change rather than a port's bug, and
 * the list is held as exactly as the gaps: each row on it must be a known gap and must agree with its older
 * verdict.
 */

// eslintCorpus is one authority's vendored rows: where they are, the prefix cohere names its rules by, and
// how a row is run
type eslintCorpus struct {
	// name is the package and version the rows were recorded from, which names the corpus's subtest
	name      string
	directory string
	gapsFile  string
	prefix    string

	// rowCount is the whole of the authority's rows for the rules cohere registers. Asserted so a re-extract
	// that lost rows fails here rather than reading as agreement.
	rowCount int

	// defaultFilename is the file a row runs as when it names none
	defaultFilename string

	// fixtures is the fixture project a row runs in, a directory beside the rows, or empty for a row run alone
	fixtures string

	// withoutRows names each registered rule the authority's tester has no rows for, with where it is
	// proven instead
	withoutRows map[string]string

	// gapReasons says why a known gap is one, by rule and row key, for the rows whose list cannot: what the
	// row needs that its program lacks, the rule's comment that chose it, or the task that will close it
	gapReasons map[string]map[string]string

	// upstreamChangesFile lists the known gaps that are upstream's changes since an older version, or is
	// empty for a corpus at the version its ports were measured against
	upstreamChangesFile string
}

// corpusUpstreamChanges is a corpus's upstream-changes.json: the version its ports were measured against, and
// for each rule the known gaps where cohere gives that version's verdict, each with the verdict
type corpusUpstreamChanges struct {
	Since string                                    `json:"since"`
	Rows  map[string]map[string]eslintCorpusVerdict `json:"rows"`
}

// reactCompilerFixtures is where the React Compiler's rules are proven, which eslint-plugin-react-hooks runs
// through ESLint's tester only for immutability's few rows
const reactCompilerFixtures = "the React Compiler's own fixtures, replayed by rules/react/conformance"

var eslintCorpora = []eslintCorpus{
	{
		name:            "eslint-10.8.1",
		directory:       "testdata/eslint-corpus/eslint-10.8.1",
		gapsFile:        "testdata/eslint-corpus/known-gaps.json",
		rowCount:        18588,
		defaultFilename: "Case.ts",
		gapReasons: map[string]map[string]string{
			"no-global-assign": {
				"7ccd679e7386": "`onload` is a global a page may set, and cohere reports it (#h4cwj2k)",
			},
			"no-implicit-globals": {
				"94eda3495984": "`window` is read-only, a message NoImplicitGlobals' comment declines (#h4cwj2k)",
			},
			"no-implied-eval": {
				"3a993ab1da58": "a constant's value, which NoImpliedEval's comment says the rule does not work out",
				"e3d63ab71bc4": "a call's value, which NoImpliedEval's comment says the rule does not work out",
				"6592839c63fd": "`execScript` is declared by no TypeScript library",
				"e0d8fd9f5a45": "`global` is Node's, and the row's program has no Node types",
				"fc9dff5ecb40": "`global` is Node's, and the row's program has no Node types",
			},
			"no-restricted-globals": {
				"4c1473e747f6": "`myGlobal` is declared by the row's ESLint globals and by nothing else",
			},
		},
	},
	{
		name:            "eslint-plugin-react-7.37.5",
		directory:       "testdata/eslint-plugin-react-corpus/eslint-plugin-react-7.37.5",
		gapsFile:        "testdata/eslint-plugin-react-corpus/known-gaps.json",
		prefix:          "react/",
		rowCount:        2864,
		defaultFilename: "Case.tsx",
	},
	{
		name:            "eslint-plugin-react-hooks-7.1.1",
		directory:       "testdata/eslint-plugin-react-hooks-corpus/eslint-plugin-react-hooks-7.1.1",
		gapsFile:        "testdata/eslint-plugin-react-hooks-corpus/known-gaps.json",
		prefix:          "react-hooks/",
		rowCount:        468,
		defaultFilename: "Case.tsx",
		withoutRows: map[string]string{
			"config":                       reactCompilerFixtures,
			"error-boundaries":             reactCompilerFixtures,
			"gating":                       reactCompilerFixtures,
			"globals":                      reactCompilerFixtures,
			"incompatible-library":         reactCompilerFixtures,
			"no-deriving-state-in-effects": reactCompilerFixtures,
			"preserve-manual-memoization":  reactCompilerFixtures,
			"purity":                       reactCompilerFixtures,
			"refs":                         reactCompilerFixtures,
			"set-state-in-effect":          reactCompilerFixtures,
			"set-state-in-render":          reactCompilerFixtures,
			"static-components":            reactCompilerFixtures,
			"unsupported-syntax":           reactCompilerFixtures,
			"use-memo":                     reactCompilerFixtures,
			"void-use-memo":                reactCompilerFixtures,
		},
	},
	{
		name:            "typescript-eslint-8.71.0",
		directory:       "testdata/typescript-eslint-corpus/typescript-eslint-8.71.0",
		gapsFile:        "testdata/typescript-eslint-corpus/known-gaps.json",
		prefix:          "@typescript-eslint/",
		rowCount:        8744,
		defaultFilename: "file.ts",
		fixtures:        "fixtures",
		// Most typescript ports that name a version were measured against 8.67.0's build
		upstreamChangesFile: "testdata/typescript-eslint-corpus/upstream-changes.json",
	},
}

// eslintCorpusRow is one vendored row: the code, its options, and the authority's verdict as message id and
// offsets, with the fixed source where the authority's rule fixes
type eslintCorpusRow struct {
	Code        string            `json:"code"`
	Options     []json.RawMessage `json:"options"`
	UsesGlobals bool              `json:"usesGlobals"`
	Skipped     string            `json:"skipped"`
	EsLint      []eslintFinding   `json:"eslint"`

	// Output is the authority's source after one pass of the row's fixes, as JSON: a string, or null where
	// the rule fixed nothing. Empty where the extractor recorded none, for a rule the authority does not
	// declare fixable or a row with no findings.
	Output json.RawMessage `json:"output"`

	// Suggestions is each finding's suggestions, a list per finding in the order of EsLint, empty for a
	// finding that offers none. Nil where no finding on the row offered any.
	Suggestions [][]eslintSuggestion `json:"suggestions"`

	// suggestionsUnrecorded marks a verdict recorded before the corpus recorded suggestions, which
	// upstream-changes.json's older verdicts are, so nothing says what its suggestions were and they are
	// not compared.
	suggestionsUnrecorded bool

	// Key is the row's key as the extractor computed it, written only for a row too large to vendor, whose
	// code is cut and so no longer hashes to it.
	Key string `json:"key"`

	// Rule is the core rule a plugin's test runs the row through in place of its own, which jsx-uses-vars
	// and its kin are tested by. Empty for a row of the file's rule.
	Rule string `json:"rule"`

	// Filename is the file the row runs as, relative to the fixture project where there is one, when it is
	// not the corpus's default.
	Filename string `json:"filename"`

	// Tsconfig is the fixture project's tsconfig the row's program is built from, when not tsconfig.json.
	Tsconfig string `json:"tsconfig"`

	// Settings and ParserOptions are a plugin row's ESLint settings and the parser options it sets beyond
	// the ones every row runs with. cohere carries no React settings and takes compiler options from a
	// tsconfig, so neither reaches the rule, and a row leaning on one is named for it when it disagrees.
	Settings      json.RawMessage `json:"settings"`
	ParserOptions json.RawMessage `json:"parserOptions"`

	// SourceType is what the authority's parser analyzed the row as, when not a module: a script declares its
	// top-level names globally, so one code can be two rows with two verdicts. A row alone runs as a script
	// through the harness's script form, and a corpus with a fixture project runs it as a script too, since
	// that project detects modules by their imports and exports.
	SourceType string `json:"sourceType"`

	// Environment is `browser` for a row the authority ran with a browser's globals declared, which are the
	// names the DOM library declares, so the row runs with that library (corpusProgram.run). Empty for any
	// other row.
	Environment string `json:"environment"`
}

// key names a row by its code and options, and by its file, project, settings, parser options, source type and
// environment where it has any, so the gaps list survives a re-extract that reorders rows and two runs of one code stay
// apart
func (row eslintCorpusRow) key() string {
	if row.Key != "" {
		return row.Key
	}
	// Ignored: the options were decoded from the corpus file as raw JSON, so encoding them again cannot fail.
	options, _ := json.Marshal(row.Options)
	identity := row.Code + "\x00" + string(options)
	extras := []string{row.Rule, row.Filename, row.Tsconfig, string(row.Settings), string(row.ParserOptions)}
	// Appended only where set, so a module row keeps the key it had before source types were recorded
	if row.SourceType != "" {
		extras = append(extras, row.SourceType)
	}
	if row.Environment != "" {
		extras = append(extras, row.Environment)
	}
	if slices.ContainsFunc(extras, func(extra string) bool { return extra != "" }) {
		identity += "\x00" + strings.Join(extras, "\x00")
	}
	sum := sha256.Sum256([]byte(identity))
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
// a message differently (eslintMessageIds), every id ESLint reports anywhere in the rule's rows, which tells
// an id the map lacks from an id that is ESLint's and still not the one ESLint reports at that place, and
// every id ESLint's suggestions carry there, which the map may name as well.
type corpusMessageIds struct {
	toEsLint         map[string]string
	esLint           map[string]bool
	esLintSuggestion map[string]bool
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
// Places are asked first, then message ids, then the fix, then the suggestions, and the first question that
// disagrees names the verdict: an id is only comparable on a finding both linters put in one place, and a
// fix or a finding's suggestions only once both found the same things.
func corpusVerdict(
	test *testing.T,
	registration rule.Entry,
	row eslintCorpusRow,
	messageIds corpusMessageIds,
	program corpusProgram,
) string {
	bound, problem := bindCorpusOptions(registration, row.Options)
	if problem != "" {
		return "options"
	}

	var result rule_testing.Result
	ran := false
	// Not parallel: the verdict reads result and ran as soon as Run returns, and a parallel subtest would
	// not have run by then. The rules' own subtests are what run side by side.
	test.Run(row.key(), func(test *testing.T) {
		result = program.run(test, bound, row)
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
	// The row's own disable comments silence its findings, as they do in a cohere run (the dispatcher asks the
	// same index) and as ESLint honoured them when the row was recorded. The fix pass sees only what is left.
	// ESLint's RuleTester registers the rule under test as `rule-to-test/<name>`, so a row's directive names it
	// that way, the one spelling of the rule a row can write besides its own.
	directives := suppression.Build(code)
	directives.SetSpelling(func(named string, ruleName string) bool { return named == "rule-to-test/"+ruleName })
	kept := make([]rule.Diagnostic, 0, len(result.Diagnostics))
	for _, diagnostic := range result.Diagnostics {
		if !directives.Suppresses(registration.Name, diagnostic.Range.Pos()) {
			kept = append(kept, diagnostic)
		}
	}
	result.Diagnostics = kept
	byteOffset := utf16ToByteOffsets(code)
	if row.Suggestions != nil && len(row.Suggestions) != len(row.EsLint) {
		test.Errorf("row %s: %d lists of ESLint's suggestions for %d findings", row.key(), len(row.Suggestions),
			len(row.EsLint))
		return "harness"
	}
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
	// A finding the authority reports with a message and no id, as eslint-plugin-react-hooks' rules do, leaves
	// only its place to compare, so cohere's finding at that place is compared without its id
	unnamedAt := map[string]int{}
	for _, finding := range expected {
		if finding.messageId == "" {
			unnamedAt[finding.place]++
		}
	}
	// Each finding's suggestions by its place and id, the authority's in the order of its findings
	expectedSuggestions := map[string][][]corpusSuggestion{}
	for index, finding := range expected {
		wanted := []corpusSuggestion{}
		if row.Suggestions != nil {
			for _, suggestion := range row.Suggestions[index] {
				wanted = append(wanted, corpusSuggestion{
					messageId: suggestion.MessageId,
					output:    corpusWithoutMark(suggestion.Output, firstLineEnd),
				})
			}
		}
		findingKey := finding.place + "\x00" + finding.messageId
		expectedSuggestions[findingKey] = append(expectedSuggestions[findingKey], wanted)
	}
	reportedSuggestions := map[string][][]corpusSuggestion{}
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
		}
		switch {
		case unnamedAt[place] > 0:
			unnamedAt[place]--
			messageId = ""
		case !isMapped && !messageIds.esLint[messageId]:
			unmapped = true
		}
		reported = append(reported, corpusFinding{place: place, messageId: messageId})
		offered := make([]corpusSuggestion, 0, len(diagnostic.Suggestions))
		for _, suggestion := range diagnostic.Suggestions {
			suggestionId, isSuggestionMapped := messageIds.toEsLint[suggestion.Message.Id]
			if !isSuggestionMapped {
				suggestionId = suggestion.Message.Id
			}
			output, isApplied := corpusSuggestedSource(code, suggestion)
			if !isApplied {
				output = "<a suggestion whose fixes overlap or fall outside the text>"
			}
			offered = append(offered, corpusSuggestion{messageId: suggestionId, output: output})
		}
		findingKey := place + "\x00" + messageId
		reportedSuggestions[findingKey] = append(reportedSuggestions[findingKey], offered)
	}
	samePlaces := corpusPlaces(reported) == corpusPlaces(expected)
	sortCorpusFindings(expected)
	sortCorpusFindings(reported)
	sameIds := samePlaces && slices.Equal(reported, expected)

	switch {
	case !samePlaces && row.UsesGlobals:
		// ESLint's globals are configuration cohere has no counterpart for: it asks the checker what a name is
		return "globals"
	case !samePlaces && len(row.Settings) > 0:
		return "settings"
	case !samePlaces && len(row.ParserOptions) > 0:
		return "parserOptions"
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

	if len(row.Output) > 0 {
		var esLintOutput *string
		if decodeError := json.Unmarshal(row.Output, &esLintOutput); decodeError != nil {
			test.Errorf("row %s: reading ESLint's output %s: %v", row.key(), row.Output, decodeError)
			return "harness"
		}
		// A null output is ESLint fixing nothing, so the row as cohere read it is what a fix must leave
		wanted := code
		if esLintOutput != nil {
			wanted = corpusWithoutMark(*esLintOutput, firstLineEnd)
		}
		fixed := corpusFixedSource(result)
		switch {
		case fixed == code && fixed != wanted:
			return "unfixed"
		case fixed != wanted:
			return "fix"
		}
	}

	if !row.suggestionsUnrecorded && !corpusSuggestionsAgree(expectedSuggestions, reportedSuggestions) {
		return "suggestion"
	}
	return "agree"
}

// corpusWithoutMark is one of ESLint's outputs as cohere's text would hold it: a row that began with a byte
// order mark is compared without it, since the compiler's reader drops it. firstLineEnd is below zero for a
// row without one.
func corpusWithoutMark(output string, firstLineEnd int) string {
	if firstLineEnd < 0 {
		return output
	}
	return strings.TrimPrefix(output, "\ufeff")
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

// corpusSuggestion is one suggestion as the verdict compares it: its message id in ESLint's vocabulary, empty
// where the authority gave it none, and the source with it alone applied
type corpusSuggestion struct {
	messageId string
	output    string
}

// corpusSuggestedSource is the row's source with one of cohere's suggestions applied alone, as RuleTester
// applies one of ESLint's to assert its output. ESLint merges a suggestion's fixes in source order, so two
// insertions at one point land in the order the rule gave them; applied back to front from that order, each
// fix's offsets are into text nothing has moved yet. False where a fix falls outside the text or two fixes
// overlap, which ESLint refuses as well.
func corpusSuggestedSource(text string, suggestion rule.Suggestion) (string, bool) {
	fixes := slices.Clone(suggestion.Fixes)
	sort.SliceStable(fixes, func(first, second int) bool {
		return fixes[first].Range.Pos() < fixes[second].Range.Pos()
	})
	suggested := text
	limit := len(text)
	for index := len(fixes) - 1; index >= 0; index-- {
		start, end := fixes[index].Range.Pos(), fixes[index].Range.End()
		if start < 0 || start > end || end > limit {
			return "", false
		}
		suggested = suggested[:start] + fixes[index].Text + suggested[end:]
		limit = start
	}
	return suggested, true
}

// corpusSuggestionsAgree says whether every finding offers the suggestions ESLint's finding in its place and
// under its id does, each list in order, as RuleTester asserts them. Findings are keyed by place and id, and
// two findings under one key pair off by their suggestions, so the lists compare as multisets of findings.
// A suggestion the authority names no id for compares by its output alone.
func corpusSuggestionsAgree(expected map[string][][]corpusSuggestion, reported map[string][][]corpusSuggestion) bool {
	suggestionAgrees := func(wanted corpusSuggestion, offered corpusSuggestion) bool {
		return wanted.output == offered.output && (wanted.messageId == "" || wanted.messageId == offered.messageId)
	}
	listsAgree := func(wanted []corpusSuggestion, offered []corpusSuggestion) bool {
		return slices.EqualFunc(wanted, offered, suggestionAgrees)
	}
	for key, wantedLists := range expected {
		offeredLists := slices.Clone(reported[key])
		for _, wanted := range wantedLists {
			index := slices.IndexFunc(offeredLists, func(offered []corpusSuggestion) bool {
				return listsAgree(wanted, offered)
			})
			if index < 0 {
				return false
			}
			offeredLists = slices.Delete(offeredLists, index, index+1)
		}
	}
	return true
}

// corpusPlace names a finding by where it is, as byte offsets into the row's code.
func corpusPlace(start int, end int) string {
	return fmt.Sprintf("%d-%d", start, end)
}

func TestCohereAgreesWithEsLintsCorpora(test *testing.T) {
	test.Parallel()

	registrations := map[string]rule.Entry{}
	for _, registration := range rule.Registered() {
		registrations[registration.Name] = registration
	}

	// A map entry for a rule no corpus holds is a map gone stale
	for name := range eslintMessageIds {
		held := false
		for _, corpus := range eslintCorpora {
			shortName, hasPrefix := strings.CutPrefix(name, corpus.prefix)
			rowsPath := filepath.Join(corpus.directory, shortName+".json")
			if _, statError := os.Stat(rowsPath); hasPrefix && statError == nil {
				held = true
			}
		}
		if !held {
			test.Errorf("eslintMessageIds names %s, which has no vendored rows", name)
		}
	}

	for _, corpus := range eslintCorpora {
		test.Run(corpus.name, func(test *testing.T) {
			test.Parallel()
			replayEsLintCorpus(test, corpus, registrations)
		})
	}
}

// replayEsLintCorpus replays every row of one corpus and holds its disagreements to its known-gaps list
func replayEsLintCorpus(test *testing.T, corpus eslintCorpus, registrations map[string]rule.Entry) {
	ruleNames := []string{}
	for name := range registrations {
		shortName, hasPrefix := strings.CutPrefix(name, corpus.prefix)
		if hasPrefix && !strings.Contains(shortName, "/") {
			ruleNames = append(ruleNames, shortName)
		}
	}
	sort.Strings(ruleNames)

	gapsText, readError := os.ReadFile(corpus.gapsFile)
	if readError != nil {
		test.Fatal(readError)
	}
	knownGaps := map[string]map[string]string{}
	if decodeError := json.Unmarshal(gapsText, &knownGaps); decodeError != nil {
		test.Fatalf("reading %s: %v", corpus.gapsFile, decodeError)
	}

	rowsByRule := map[string][]eslintCorpusRow{}
	rowCount := 0
	for _, name := range ruleNames {
		text, readError := os.ReadFile(filepath.Join(corpus.directory, name+".json"))
		_, isWithoutRows := corpus.withoutRows[name]
		switch {
		case readError != nil && isWithoutRows:
			continue
		case readError != nil:
			test.Errorf(
				"%s has no vendored rows: re-extract with internal/typescript_language/tools/eslint_corpus",
				name,
			)
			continue
		case isWithoutRows:
			test.Errorf("%s has vendored rows and is listed as having none", name)
		}
		rows, decodeError := decodeCorpusRows(text)
		if decodeError != nil {
			test.Fatalf("reading %s's rows: %v", name, decodeError)
		}
		rowsByRule[name] = rows
		rowCount += len(rows)
	}
	if rowCount != corpus.rowCount {
		test.Fatalf("%d vendored rows, and %s has %d for these rules: a re-extract lost or gained rows",
			rowCount, corpus.name, corpus.rowCount)
	}
	for name := range knownGaps {
		if _, hasRows := rowsByRule[name]; !hasRows {
			test.Errorf("%s lists %s, which has no vendored rows", corpus.gapsFile, name)
		}
	}
	for name, reasons := range corpus.gapReasons {
		for key := range reasons {
			if _, isGap := knownGaps[name][key]; !isGap {
				test.Errorf("%s gives a reason for %s's row %s, which is not a known gap", corpus.name, name, key)
			}
		}
	}
	for name := range corpus.withoutRows {
		if _, isRegistered := registrations[corpus.prefix+name]; !isRegistered {
			test.Errorf("%s lists %s as having no rows, and cohere registers no such rule", corpus.name, name)
		}
	}
	upstreamChanges := corpusUpstreamChanges{}
	if corpus.upstreamChangesFile != "" {
		changesText, readError := os.ReadFile(corpus.upstreamChangesFile)
		if readError != nil {
			test.Fatal(readError)
		}
		if decodeError := json.Unmarshal(changesText, &upstreamChanges); decodeError != nil {
			test.Fatalf("reading %s: %v", corpus.upstreamChangesFile, decodeError)
		}
		// A row on the list that is no known gap is either settled or never was one, and either way off the list
		for name, changes := range upstreamChanges.Rows {
			for key := range changes {
				if _, isGap := knownGaps[name][key]; !isGap {
					test.Errorf("%s lists %s's row %s, which is not a known gap", corpus.upstreamChangesFile, name, key)
				}
			}
		}
	}

	program := corpusProgram{defaultFilename: corpus.defaultFilename}
	if corpus.fixtures != "" {
		program.fixtures = readCorpusFixtures(test, filepath.Join(corpus.directory, corpus.fixtures))
	}

	// Each rule's ids as the authority reports them across the rows run through it, and the map from
	// cohere's where they differ. A mapping onto an id the authority never reports for the rule, on a finding
	// or a suggestion, is a map gone stale or written wrong.
	messageIds := map[string]corpusMessageIds{}
	for name, rows := range rowsByRule {
		for _, row := range rows {
			ruleName := corpusRowRule(corpus, name, row)
			ids, isKnown := messageIds[ruleName]
			if !isKnown {
				ids = corpusMessageIds{
					toEsLint:         eslintMessageIds[ruleName],
					esLint:           map[string]bool{},
					esLintSuggestion: map[string]bool{},
				}
				messageIds[ruleName] = ids
			}
			for _, finding := range row.EsLint {
				ids.esLint[finding.messageId] = true
			}
			for _, suggestions := range row.Suggestions {
				for _, suggestion := range suggestions {
					ids.esLintSuggestion[suggestion.MessageId] = true
				}
			}
		}
	}
	for name, ids := range messageIds {
		for cohereId, esLintId := range ids.toEsLint {
			if !ids.esLint[esLintId] && !ids.esLintSuggestion[esLintId] {
				test.Errorf("eslintMessageIds maps %s's %q to %q, which %s never reports for it",
					name, cohereId, esLintId, corpus.name)
			}
		}
	}

	var mutex sync.Mutex
	found := map[string]map[string]string{}
	// Not parallel: this group holds its parallel per-rule subtests until they finish, so the test can
	// read found after it returns.
	test.Run("rules", func(test *testing.T) {
		for _, name := range ruleNames {
			rows, hasRows := rowsByRule[name]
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
					if !slices.Contains([]string{"", "script", "commonjs"}, row.SourceType) && corpus.fixtures == "" {
						// A row alone runs as a module or a script (corpusProgram.run), so another would replay as one
						test.Errorf("row %s is a %s, which %s cannot run a row as", row.key(), row.SourceType,
							corpus.name)
						continue
					}
					ruleName := corpusRowRule(corpus, name, row)
					registration, isRegistered := registrations[ruleName]
					if !isRegistered {
						test.Errorf("row %s runs through %s, which cohere does not register", row.key(), ruleName)
						continue
					}
					verdict := corpusVerdict(test, registration, row, messageIds[ruleName], program)
					if verdict != "agree" {
						gaps[row.key()] = verdict
					}
					older, isUpstreamChange := upstreamChanges.Rows[name][row.key()]
					if !isUpstreamChange {
						continue
					}
					olderRow := row
					olderRow.EsLint, olderRow.Output = older.EsLint, older.Output
					olderRow.Suggestions, olderRow.suggestionsUnrecorded = nil, true
					olderVerdict := corpusVerdict(test, registration, olderRow, messageIds[ruleName], program)
					if olderVerdict != "agree" {
						test.Errorf(
							"row %s is listed as upstream's change since %s, and disagrees with %s's verdict too (%s)",
							row.key(), upstreamChanges.Since, upstreamChanges.Since, olderVerdict)
					}
				}
				mutex.Lock()
				found[name] = gaps
				mutex.Unlock()

				listed := knownGaps[name]
				for key, verdict := range gaps {
					switch listedVerdict, isListed := listed[key]; {
					case !isListed:
						test.Errorf("row %s disagrees with %s (%s) and is not a known gap", key, corpus.name, verdict)
					case listedVerdict != verdict:
						test.Errorf("row %s is a known %s gap and now disagrees as %s", key, listedVerdict, verdict)
					}
				}
				for key := range listed {
					if _, stillDisagrees := gaps[key]; !stillDisagrees {
						test.Errorf("row %s now agrees with %s: take it off %s", key, corpus.name, corpus.gapsFile)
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
		if writeError := os.WriteFile(corpus.gapsFile, append(encoded, '\n'), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
}

// corpusRowRule is the cohere rule a row runs through: the core rule a plugin's test names for it, or the
// file's rule under the corpus's prefix
func corpusRowRule(corpus eslintCorpus, fileRule string, row eslintCorpusRow) string {
	if row.Rule != "" {
		return row.Rule
	}
	return corpus.prefix + fileRule
}

// readCorpusFixtures reads a corpus's fixture project, every file by its slash path relative to the root
func readCorpusFixtures(test *testing.T, root string) map[string]string {
	test.Helper()
	fixtures := map[string]string{}
	walkError := filepath.WalkDir(root, func(fixturePath string, entry os.DirEntry, walkError error) error {
		if walkError != nil || entry.IsDir() {
			return walkError
		}
		text, readError := os.ReadFile(fixturePath)
		if readError != nil {
			return readError
		}
		relative, relativeError := filepath.Rel(root, fixturePath)
		if relativeError != nil {
			return relativeError
		}
		fixtures[filepath.ToSlash(relative)] = string(text)
		return nil
	})
	if walkError != nil {
		test.Fatalf("reading the fixture project %s: %v", root, walkError)
	}
	if len(fixtures) == 0 {
		test.Fatalf("the fixture project %s holds no files", root)
	}
	return fixtures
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
		program := corpusProgram{defaultFilename: "Case.ts"}
		verdict := corpusVerdict(test, probe(testCase.occurrence), row, messageIds, program)
		if verdict != testCase.want {
			test.Errorf("%s: the verdict is %q, want %q", testCase.name, verdict, testCase.want)
		}
	}
}

// TestCorpusVerdictComparesIdsAndFixes plants each way a finding in ESLint's place can still disagree.
//
// The probe reports the first `x` in `let x; x = 0;` as "probe", and, when it is handed replacement text,
// fixes it to that text. An id ESLint reports for the rule but not at this place is an id gap; an id ESLint
// never reports and the map does not name is an unmapped one, and naming it in the map makes the row
// agree; a finding the authority names no id for compares by place alone. A row with an output agrees only
// when cohere's one pass of fixes leaves exactly that text, and a null output, ESLint fixing nothing, holds
// cohere to fixing nothing too.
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
		{"a finding the authority names no id for", "", "", []string{""}, nil, "", "agree"},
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
		program := corpusProgram{defaultFilename: "Case.ts"}
		verdict := corpusVerdict(test, probe(testCase.replacement), row, messageIds, program)
		if verdict != testCase.want {
			test.Errorf("%s: the verdict is %q, want %q", testCase.name, verdict, testCase.want)
		}
	}
}

// TestCorpusVerdictComparesSuggestions plants each way a finding that agrees in place, id and fix can still
// disagree in what it suggests.
//
// The probe reports the first `x` in `let x; x = 0;` and offers the suggestions it is handed, each a list of
// fixes at byte offsets. A row agrees only when each finding offers ESLint's suggestions in ESLint's order,
// each under ESLint's id, or the id the map names for it, and each writing ESLint's output. A suggestion the
// authority names no id for compares by its output alone, and a verdict recorded before the corpus recorded
// suggestions does not compare them. A suggestion's fixes land in source order whatever order the rule gave
// them in, two insertions at one point in the rule's order, and fixes that overlap write no output at all.
func TestCorpusVerdictComparesSuggestions(test *testing.T) {
	test.Parallel()

	type offer struct {
		id    string
		fixes []rule.Fix
	}
	probe := func(offers []offer) rule.Entry {
		return rule_testing.EntryOf(test, rule.Rule[rule.NoOptions]{
			Name: "corpus-suggestion-probe",
			Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
				reported := false
				return rule.Listeners{
					ast.KindIdentifier: func(node *ast.Node) {
						if node.Text() != "x" || reported {
							return
						}
						reported = true
						suggestions := []rule.Suggestion{}
						for _, offered := range offers {
							suggestions = append(suggestions, rule.Suggestion{
								Message: rule.Message{Id: offered.id, Description: "Write it otherwise."},
								Fixes:   offered.fixes,
							})
						}
						message := rule.Message{Id: "probe", Description: "One x."}
						ruleContext.ReportNodeWithSuggestions(node, message, suggestions...)
					},
				}
			},
		})
	}
	at := func(start int, end int, text string) rule.Fix {
		return rule.Fix{Range: core.NewTextRange(start, end), Text: text}
	}
	useY := offer{"use", []rule.Fix{at(4, 5, "y")}}
	useZ := offer{"useZ", []rule.Fix{at(4, 5, "z")}}
	wantY := eslintSuggestion{MessageId: "use", Output: "let y; x = 0;"}
	wantZ := eslintSuggestion{MessageId: "useZ", Output: "let z; x = 0;"}

	cases := []struct {
		name        string
		offers      []offer
		suggestions [][]eslintSuggestion
		toEsLint    map[string]string
		unrecorded  bool
		want        string
	}{
		{"the same suggestion", []offer{useY}, [][]eslintSuggestion{{wantY}}, nil, false, "agree"},
		{
			"another suggestion id", []offer{useY},
			[][]eslintSuggestion{{{MessageId: "other", Output: "let y; x = 0;"}}}, nil, false, "suggestion",
		},
		{
			"another output", []offer{useY},
			[][]eslintSuggestion{{{MessageId: "use", Output: "let z; x = 0;"}}}, nil, false, "suggestion",
		},
		{"a suggestion cohere does not offer", nil, [][]eslintSuggestion{{wantY}}, nil, false, "suggestion"},
		{"a suggestion ESLint does not offer", []offer{useY}, nil, nil, false, "suggestion"},
		{"no suggestion from either", nil, nil, nil, false, "agree"},
		{
			"a suggestion id the map names", []offer{useY},
			[][]eslintSuggestion{{{MessageId: "renamed", Output: "let y; x = 0;"}}},
			map[string]string{"use": "renamed"}, false, "agree",
		},
		{
			"a suggestion the authority names no id for", []offer{useY},
			[][]eslintSuggestion{{{Description: "Use y.", Output: "let y; x = 0;"}}}, nil, false, "agree",
		},
		{
			"a suggestion the authority names no id for, another output", []offer{useY},
			[][]eslintSuggestion{{{Description: "Use z.", Output: "let z; x = 0;"}}}, nil, false, "suggestion",
		},
		{
			"two suggestions in ESLint's order", []offer{useY, useZ}, [][]eslintSuggestion{{wantY, wantZ}}, nil, false,
			"agree",
		},
		{
			"two suggestions in another order", []offer{useZ, useY}, [][]eslintSuggestion{{wantY, wantZ}}, nil, false,
			"suggestion",
		},
		{
			"fixes given back to front", []offer{{"use", []rule.Fix{at(7, 8, "z"), at(4, 5, "y")}}},
			[][]eslintSuggestion{{{MessageId: "use", Output: "let y; z = 0;"}}}, nil, false, "agree",
		},
		{
			"two insertions at one point", []offer{{"use", []rule.Fix{at(4, 4, "a"), at(4, 4, "b")}}},
			[][]eslintSuggestion{{{MessageId: "use", Output: "let abx; x = 0;"}}}, nil, false, "agree",
		},
		{
			"fixes that overlap", []offer{{"use", []rule.Fix{at(4, 6, "a"), at(5, 7, "b")}}},
			[][]eslintSuggestion{{{MessageId: "use", Output: "let ab x = 0;"}}}, nil, false, "suggestion",
		},
		{"a verdict recorded before suggestions were", []offer{useY}, nil, nil, true, "agree"},
	}
	for _, testCase := range cases {
		row := eslintCorpusRow{
			Code:                  "let x; x = 0;",
			EsLint:                []eslintFinding{{messageId: "probe", start: 4, end: 5}},
			Suggestions:           testCase.suggestions,
			suggestionsUnrecorded: testCase.unrecorded,
		}
		messageIds := corpusMessageIds{toEsLint: testCase.toEsLint, esLint: map[string]bool{"probe": true}}
		program := corpusProgram{defaultFilename: "Case.ts"}
		verdict := corpusVerdict(test, probe(testCase.offers), row, messageIds, program)
		if verdict != testCase.want {
			test.Errorf("%s: the verdict is %q, want %q", testCase.name, verdict, testCase.want)
		}
	}
}
