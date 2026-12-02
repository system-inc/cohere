package cst

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
	"github.com/system-inc/cohere/internal/testing/recorded"
)

// The CST oracle: the fork's own eemeli/yaml, 2.9.0, parsing each input with
// `new Parser(lineCounter.addNewLine).parse(text)` the way yaml-unist-parser does, and every token it
// yields serialized whole. The Go port serializes its tokens to the same JSON, and the two strings must be
// identical: every field of every token at every depth, the fields' presence (an absent end against an
// empty one, an absent key against a null one, an indent a token does not have), every offset, and the
// LineCounter's lineStarts. Both sides sort object keys, so key insertion order, which carries no meaning,
// is the only thing not compared.
//
// An input can also be fed in chunks, parse(chunk, true) per chunk and parse('', false) to finish, which
// drives the lexer's incomplete-input paths (setNext and the buffer it keeps).
//
// Upstream's strings are recorded (see package recorded), so no node runs here: each answers set under
// testdata/eemeli_yaml, one plain JSON file, holds, per input and chunk size, the tree upstream wrote as
// oracle_testing.Tree writes it, on its answer's one line, beside what it was recorded for: a fixture's name
// alone, its text read from fixture_inputs.json (fixtureParses); a generated input's text, the one copy of it,
// since the test generates it again from its seed; a vendored file's Digest. Both sides are compared as
// oracle_testing.TreeText writes them, one value a line, so a red's line lands on the token that moved, beside
// upstream's. A lone surrogate reads as U+FFFD on both sides there, as encoding/json decodes it. The answers
// were kept as fingerprints for a while (#mjecaaw), and each was written back (#fje72wc) from the strings as
// recorded, or for the litmus's fixture 587, recorded after them, from the port's string, only where its
// fingerprint was the one kept. The recorder is record-yaml.mjs, attached to #jddr94a, usage in its header.

// eemeliYamlDirectory holds the inputs and upstream's recorded answers for them.
var eemeliYamlDirectory = filepath.Join("testdata", "eemeli_yaml")

// suiteDirectory holds the yaml-test-suite's cases, shared with the other YAML packages: the 69 of its 402 that
// mutants planted across the three parsers and the printer need (#fje72wc), a catch of each and a second where
// the size budget leaves room, and M5DY, which the printer's unsettled list names.
var suiteDirectory = filepath.Join("..", "testdata", "yaml_test_suite")

// corpusDirectory holds the corpus, Prettier's own format fixtures, shared with the other YAML packages: the 38
// of its 181 files that mutants planted across the three parsers, the tree loader and the printer need
// (#fje72wc), a catch of each and a second where the size budget leaves room.
var corpusDirectory = filepath.Join("..", "testdata", "prettier_tests")

// fixtureInputs is fixture_inputs.json: the hand-written fixtures of the deleted fixtures_test.go, then those
// written for the gaps a litmus found (#3jkxxs1), then the controls TestOracleCanFail compares against: the
// 70 of 586 that mutants planted across the lexer and parser need (#fje72wc), a catch of each and a second
// where the size budget leaves room, and those a comment here names.
var fixtureInputs = filepath.Join(eemeliYamlDirectory, "fixture_inputs.json")

// oracleInput is one parse: the whole text at once when Chunk is 0, else Chunk code units at a time.
type oracleInput struct {
	Name  string
	Text  string
	Chunk int
	// Recorded is what the parse's answer records of the text: the text, or a vendored text's digest.
	Recorded string
}

// digestedTextLength is the length in bytes past which an answer records its input's Digest rather than its
// text: a digest is 64 bytes, so a shorter text repeated beside its name costs less and reads in review.
const digestedTextLength = 200

// parseKey is a parse's name in an answers file: its input's name and its chunk size.
func parseKey(name string, chunk int) string { return fmt.Sprintf("%s, chunk %d", name, chunk) }

// tokensAnswer is one recorded answer: the input it was recorded for, the chunk size (absent for a parse of
// the whole text), and the tree upstream's serializer wrote for it, the line counter's lineStarts and every
// token. Upstream threw on none of the inputs, so an answer is always a tree.
type tokensAnswer struct {
	recorded.RecordedFor
	Chunk int             `json:"chunk,omitempty"`
	Tree  json.RawMessage `json:"tree"`
}

// readParses reads an inputs file and parses each of its inputs at each chunk size, each recorded for its
// entry, or for its text's Digest when the text is longer than digestedTextLength.
func readParses(test *testing.T, path string, chunks ...int) []oracleInput {
	test.Helper()
	inputs, entries, readInputsError := recorded.ReadInputs(path)
	if readInputsError != nil {
		test.Fatal(readInputsError)
	}
	parses := make([]oracleInput, 0, len(inputs)*len(chunks))
	for index, input := range inputs {
		recordedFor := entries[index].Input
		if len(input.Text) > digestedTextLength {
			recordedFor = recorded.Digest([]byte(input.Text))
		}
		for _, chunk := range chunks {
			parses = append(
				parses,
				oracleInput{Name: input.Name, Text: input.Text, Chunk: chunk, Recorded: recordedFor},
			)
		}
	}
	return parses
}

// fixtureParses parses each fixture of fixture_inputs.json at each chunk size, or only the fixtures named
// when names is not nil. A fixture's answers record its name alone, since its text is in fixture_inputs.json:
// the tokens upstream wrote hold every code unit of the text in their sources, so an edited fixture fails
// its comparison unless upstream threw on it.
func fixtureParses(test *testing.T, names []string, chunks ...int) []oracleInput {
	test.Helper()
	parses := readParses(test, fixtureInputs, chunks...)
	kept := parses[:0]
	for _, parse := range parses {
		if names == nil || slices.Contains(names, parse.Name) {
			parse.Recorded = ""
			kept = append(kept, parse)
		}
	}
	if names != nil && len(kept) != len(names)*len(chunks) {
		test.Fatalf("fixture_inputs.json holds %d of the %d fixtures named", len(kept)/len(chunks), len(names))
	}
	return kept
}

// answersPath is the answers file of testdata/eemeli_yaml named set, set_answers.json.
func answersPath(set string) string {
	return filepath.Join(eemeliYamlDirectory, set+"_answers.json")
}

// inputParts parses whole every input of the numbered inputs files of directory named prefix (recorded.Parts),
// each recorded for its entry or its text's Digest (readParses), so one answers file answers every part.
func inputParts(test *testing.T, directory string, prefix string) []oracleInput {
	test.Helper()
	paths, partsError := recorded.Parts(directory, prefix)
	if partsError != nil {
		test.Fatal(partsError)
	}
	var parses []oracleInput
	for _, path := range paths {
		parses = append(parses, readParses(test, path, 0)...)
	}
	return parses
}

// recordedOutputs reads the answers file at path and pairs its answers with the parses, returning upstream's
// tree for each, in the parses' order, and the file's source and date. An answer missing for a parse, or
// recorded for another text, fails, with the port's tree for every parse no answer is recorded for.
func recordedOutputs(test *testing.T, path string, parses []oracleInput) ([]json.RawMessage, string) {
	test.Helper()
	file, readJsonError := recorded.ReadJson[recorded.Answers[tokensAnswer]](path)
	if readJsonError != nil {
		test.Fatal(readJsonError)
	}
	answers := file.Answers
	parseEntries := make([]recorded.Entry, len(parses))
	for index, parse := range parses {
		parseEntries[index] = recorded.Entry{Name: parseKey(parse.Name, parse.Chunk), Input: parse.Recorded}
	}
	answerEntries := make([]recorded.Entry, len(answers))
	for index, answer := range answers {
		answerEntries[index] = recorded.Entry{Name: parseKey(answer.Name, answer.Chunk), Input: answer.Entry().Input}
	}
	indexes, matchError := recorded.Match(parseEntries, answerEntries)
	if matchError != nil {
		test.Fatalf("%s: %v: record them again with record-yaml.mjs, attached to #jddr94a%s", path, matchError,
			portUnanswered(parses, answers))
	}
	outputs := make([]json.RawMessage, len(parses))
	for position, index := range indexes {
		outputs[position] = answers[index].Tree
	}
	return outputs, file.Source + ", recorded " + file.Recorded
}

// portUnanswered is the port's tree for each parse no answer is recorded under the key of, so the red for an
// answer deleted, or an input added, shows the port's side whole beside the answer that is not there.
func portUnanswered(parses []oracleInput, answers []tokensAnswer) string {
	answered := make(map[string]bool, len(answers))
	for _, answer := range answers {
		answered[parseKey(answer.Name, answer.Chunk)] = true
	}
	var account strings.Builder
	for _, input := range parses {
		if answered[parseKey(input.Name, input.Chunk)] {
			continue
		}
		fmt.Fprintf(&account, "\n%s %q (chunk %d) has no recorded answer, and the port's tokens are\n%s", input.Name,
			truncateInput(input.Text), input.Chunk, oracle_testing.TreeText(json.RawMessage(portOutput(input))))
	}
	return account.String()
}

// sourceUnits is the text as a JavaScript string holds it.
func sourceUnits(text string) []uint16 {
	return utf16.Encode([]rune(text))
}

// portOutput parses like the oracle and serializes like it.
func portOutput(input oracleInput) (output string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			output = "throw"
		}
	}()
	text := sourceUnits(input.Text)
	lineCounter := NewLineCounter()
	parser := NewParser(lineCounter.AddNewLine)
	tokens := []*Token{}
	if input.Chunk == 0 {
		for token := range parser.Parse(text, false) {
			tokens = append(tokens, token)
		}
	} else {
		for index := 0; index < len(text); index += input.Chunk {
			for token := range parser.Parse(slice(text, index, index+input.Chunk), true) {
				tokens = append(tokens, token)
			}
		}
		for token := range parser.Parse([]uint16{}, false) {
			tokens = append(tokens, token)
		}
	}
	var builder strings.Builder
	builder.WriteString(`{"lineStarts":[`)
	for index, offset := range lineCounter.LineStarts {
		if index > 0 {
			builder.WriteByte(',')
		}
		builder.WriteString(strconv.Itoa(offset))
	}
	builder.WriteString(`],"tokens":`)
	writeTokenList(&builder, tokens)
	builder.WriteByte('}')
	return builder.String()
}

// The serializer writes what JSON.stringify writes for the canonicalized upstream object: keys sorted by
// code unit, absent fields left out, an absent list (nil) never confused with an empty one.

func writeTokenList(builder *strings.Builder, tokens []*Token) {
	if tokens == nil {
		builder.WriteString("null")
		return
	}
	builder.WriteByte('[')
	for index, token := range tokens {
		if index > 0 {
			builder.WriteByte(',')
		}
		writeToken(builder, token)
	}
	builder.WriteByte(']')
}

type objectWriter struct {
	builder *strings.Builder
	first   bool
}

func (writer *objectWriter) key(name string) {
	if !writer.first {
		writer.builder.WriteByte(',')
	}
	writer.first = false
	writer.builder.WriteString(`"` + name + `":`)
}

func writeToken(builder *strings.Builder, token *Token) {
	if token == nil {
		builder.WriteString("null")
		return
	}
	builder.WriteByte('{')
	writer := &objectWriter{builder: builder, first: true}
	isCollection := token.Type == "block-map" || token.Type == "block-seq" || token.Type == "flow-collection"
	if token.End != nil {
		writer.key("end")
		writeTokenList(builder, token.End)
	}
	if token.HasIndent() {
		writer.key("indent")
		builder.WriteString(strconv.Itoa(token.Indent))
	}
	if isCollection || token.Items != nil {
		writer.key("items")
		if token.Items == nil {
			builder.WriteString("null")
		} else {
			builder.WriteByte('[')
			for index, item := range token.Items {
				if index > 0 {
					builder.WriteByte(',')
				}
				writeItem(builder, item)
			}
			builder.WriteByte(']')
		}
	}
	if token.Type == "error" {
		writer.key("message")
		writeString(builder, sourceUnits(token.Message))
	}
	writer.key("offset")
	builder.WriteString(strconv.Itoa(token.Offset))
	if token.Type == "block-scalar" || token.Properties != nil {
		writer.key("props")
		writeTokenList(builder, token.Properties)
	}
	if token.HasSource() {
		writer.key("source")
		writeString(builder, token.Source)
	}
	if token.Type == "document" {
		writer.key("start")
		writeTokenList(builder, token.Start)
	} else if token.Type == "flow-collection" || token.FlowStart != nil {
		writer.key("start")
		writeToken(builder, token.FlowStart)
	}
	writer.key("type")
	writeString(builder, sourceUnits(token.Type))
	if token.Value != nil {
		writer.key("value")
		writeToken(builder, token.Value)
	}
	builder.WriteByte('}')
}

func writeItem(builder *strings.Builder, item *CollectionItem) {
	builder.WriteByte('{')
	writer := &objectWriter{builder: builder, first: true}
	if item.ExplicitKey {
		writer.key("explicitKey")
		builder.WriteString("true")
	}
	if item.HasKey() {
		writer.key("key")
		writeToken(builder, item.Key)
	} else if item.Key != nil {
		// A key the port holds without upstream's field: shown so the comparison fails.
		writer.key("key!")
		writeToken(builder, item.Key)
	}
	if item.Sep != nil {
		writer.key("sep")
		writeTokenList(builder, item.Sep)
	}
	writer.key("start")
	writeTokenList(builder, item.Start)
	if item.Value != nil {
		writer.key("value")
		writeToken(builder, item.Value)
	}
	builder.WriteByte('}')
}

// writeString is JSON.stringify of a string: the short escapes, other controls as \u00xx, lone
// surrogates as \udxxx, everything else as itself.
func writeString(builder *strings.Builder, units []uint16) {
	builder.WriteByte('"')
	for index := 0; index < len(units); index++ {
		unit := units[index]
		switch {
		case unit == '"':
			builder.WriteString(`\"`)
		case unit == '\\':
			builder.WriteString(`\\`)
		case unit == '\b':
			builder.WriteString(`\b`)
		case unit == '\f':
			builder.WriteString(`\f`)
		case unit == '\n':
			builder.WriteString(`\n`)
		case unit == '\r':
			builder.WriteString(`\r`)
		case unit == '\t':
			builder.WriteString(`\t`)
		case unit < 0x20:
			fmt.Fprintf(builder, `\u%04x`, unit)
		case isHighSurrogate(unit) && index+1 < len(units) && isLowSurrogate(units[index+1]):
			builder.WriteRune(utf16.DecodeRune(rune(unit), rune(units[index+1])))
			index++
		case isHighSurrogate(unit) || isLowSurrogate(unit):
			fmt.Fprintf(builder, `\u%04x`, unit)
		default:
			builder.WriteRune(rune(unit))
		}
	}
	builder.WriteByte('"')
}

// compareOutputs reports each parse whose port tree differs from upstream's recorded one, up to limit of them,
// each naming the input and showing differential.Beside's account of the two, one value a line: the first line
// where they part, the lines around it on each side, and both whole. A port that threw ("throw") is not JSON,
// and its side says so.
func compareOutputs(test *testing.T, label string, answersPath string, parses []oracleInput, limit int) (failures int) {
	test.Helper()
	expected, source := recordedOutputs(test, answersPath, parses)
	errorTokens := 0
	for index, input := range parses {
		wantText := oracle_testing.TreeText(expected[index])
		gotText := oracle_testing.TreeText(json.RawMessage(portOutput(input)))
		if gotText != wantText {
			failures++
			if failures <= limit {
				test.Errorf("%s %s %q (chunk %d): upstream's tokens (want) and the port's (got) part at %s", label,
					input.Name, truncateInput(input.Text), input.Chunk,
					differential.Beside("upstream's", wantText, "the port's", gotText))
			}
		}
		if strings.Contains(string(expected[index]), `"type":"error"`) {
			errorTokens++
		}
	}
	test.Logf("%s: upstream (%s) yielded error tokens on %d of %d", label, source, errorTokens, len(parses))
	return failures
}

func truncateInput(input string) string {
	if len(input) > 80 {
		return input[:80] + "…"
	}
	return input
}

// TestTokensMatchUpstream runs every fixture through both sides, whole.
func TestTokensMatchUpstream(test *testing.T) {
	test.Parallel()
	parses := fixtureParses(test, nil, 0)
	failures := compareOutputs(test, "fixture", answersPath("fixture"), parses, 60)
	test.Logf("%d of %d fixtures match upstream", len(parses)-failures, len(parses))
}

// chunkedFixtures are the fixtures TestChunkedTokensMatchUpstream feeds in chunks. It fed every fixture in
// chunks of 1, 2, 3, 5 and 8 code units until mutants planted in the lexer's incomplete-input paths and
// across the package (#1mcvp3r) found no size catching anything the others all missed, and 1 and 5 together
// catching every one: 1 (with 2 and 3) an \r at a chunk's end in a scalar's continuation, which 5 and
// 8 miss, and 5 (with 8) a flow collection's end marker refused at its own indent, which 1, 2 and 3 miss.
// These fixtures are a greedy pick of two catches for every mutant the chunked parses caught (one where a
// single fixture caught it), and 57, on which a lexer that keeps a stale line end through setNext never
// ends. 587 was written for the one lexer mutant no fixture reached (#3jkxxs1): a block scalar that opens on
// an empty CRLF line, so a chunk of 1 ends on its \r while the lexer still counts the indentation, where the
// lexer has to wait for the next chunk to know whether a \n follows. Mutants planted again (#fje72wc), six of them
// in the incomplete-input paths, found every mutant 224 and 527 catch caught by two others too, so they left.
var chunkedFixtures = []string{
	"13", "56", "57", "72", "73", "96", "175", "238", "239", "243",
	"319", "355", "395", "523", "578", "580", "584", "586", "587",
}

// TestChunkedTokensMatchUpstream feeds the chunkedFixtures in chunks of 1 and 5 code units, which splits
// lines, tokens and surrogate pairs at the points the lexer has to buffer across.
func TestChunkedTokensMatchUpstream(test *testing.T) {
	test.Parallel()
	parses := fixtureParses(test, chunkedFixtures, 1, 5)
	failures := compareOutputs(test, "fixture", answersPath("chunked"), parses, 60)
	test.Logf("%d of %d chunked parses match upstream", len(parses)-failures, len(parses))
}

// generatedCount is how many inputs of generatedInputs' sequence TestGeneratedTokensMatchUpstream compares
// from the start. It compared 500 until mutants planted in this package (#1mcvp3r) found every catch of the
// 500 within the first 82 but for five, kept in generatedKeptInputs, and 130 until mutants planted again
// (#fje72wc) found every catch within the first 22 but for 46, 50, 85, 120 and 126. 96 is as many as the
// answers hold within 50 KB, which leaves 120 and 126 to keep by number.
const generatedCount = 96

// generatedKeptInputs are the inputs past generatedCount the test compares as well, by their number in the
// sequence: the first of the 500 to catch a flow sequence item made a value despite its : (167), a line
// counter that skips a block scalar's later lines (195), a plain scalar's continuation read one unit late,
// past a comment after it (269), a block scalar given indent 0 rather than its parent's (341), and an
// anchor or tag at a sequence's own indent taken into its item (454); and the only ones to catch a block
// scalar's indentation indicator read one too many (120) and a byte order mark at a line's start not taken
// for one (126), as the mutants planted again found (#fje72wc).
var generatedKeptInputs = []int{120, 126, 167, 195, 269, 341, 454}

// generatedInputs draws inputs from an alphabet weighted toward the characters the lexer branches on, from a
// fixed seed so every run compares the inputs upstream answered: the first count of the sequence, then the
// kept ones past it. Each is 1 to 24 of the pieces, named by its number in the sequence from 1.
func generatedInputs(count int, kept []int) []recorded.Input {
	random := rand.New(rand.NewPCG(1, 2))
	pieces := []string{
		" ", " ", " ", "  ", "\n", "\n", "\n", "\n  ", "\n    ", "\t", "\r\n", "\r",
		"-", "- ", "? ", ": ", ":", "?", "#", " #", "[", "]", "{", "}", ",", ", ",
		"'", "\"", "\\", "|", ">", "|-", ">+", "|2", "&a", "&", "!", "!t", "!!", "!<x>", "*a", "*",
		"%YAML 1.2", "%", "---", "...", "--- ", "... ",
		"a", "b", "ab", "x y", "1", "😀", "é", "\uFEFF",
	}
	var inputs []recorded.Input
	// Every input up to the last kept is drawn, since each draws from the one sequence after the last.
	for number := 1; number <= max(count, slices.Max(kept)); number++ {
		length := 1 + random.IntN(24)
		var builder strings.Builder
		for range length {
			builder.WriteString(pieces[random.IntN(len(pieces))])
		}
		if number <= count || slices.Contains(kept, number) {
			inputs = append(inputs, recorded.Input{Name: strconv.Itoa(number), Text: builder.String()})
		}
	}
	return inputs
}

// TestGeneratedTokensMatchUpstream compares inputs drawn from YAML's indicator characters, spaces,
// tabs, line breaks and a few letters, where the hand-written fixtures cannot reach every combination:
// generatedCount of one fixed seed's, and generatedKeptInputs. Each answer records its input's text, so a
// change to generatedInputs fails as answers recorded for other inputs.
func TestGeneratedTokensMatchUpstream(test *testing.T) {
	test.Parallel()
	var parses []oracleInput
	for _, input := range generatedInputs(generatedCount, generatedKeptInputs) {
		recordedFor := input.Text
		if len(input.Text) > digestedTextLength {
			recordedFor = recorded.Digest([]byte(input.Text))
		}
		parses = append(parses, oracleInput{Name: input.Name, Text: input.Text, Recorded: recordedFor})
	}
	failures := compareOutputs(test, "generated", answersPath("generated"), parses, 40)
	test.Logf("%d of %d generated inputs match upstream", len(parses)-failures, len(parses))
}

// TestOracleCanFail proves the comparison sees a difference: the tokens of one input compared against
// upstream's for another must differ.
func TestOracleCanFail(test *testing.T) {
	test.Parallel()
	parses := fixtureParses(test, nil, 0)
	outputs, _ := recordedOutputs(test, answersPath("fixture"), parses)
	byText := map[string]json.RawMessage{}
	for index, parse := range parses {
		byText[parse.Text] = outputs[index]
	}
	for _, each := range []struct{ mine, theirs string }{{"a:  b", "a: b"}, {"a: [b,]", "a: [b]"}} {
		expected, answered := byText[each.theirs]
		if !answered {
			test.Fatalf("fixture_inputs.json no longer holds %q", each.theirs)
		}
		mine := oracle_testing.TreeText(json.RawMessage(portOutput(oracleInput{Text: each.mine})))
		if mine == oracle_testing.TreeText(expected) {
			test.Errorf("the comparison found no difference between the tokens of %s and %s", each.theirs, each.mine)
		}
	}
}

// TestYamlTestSuiteMatchesUpstream compares every case suiteDirectory keeps, whole, every part of the cases
// against the one answers file. It compared each in chunks of 3 too, until mutants planted in the lexer
// (#1mcvp3r) found the chunked fixtures catching every one of those parses caught.
func TestYamlTestSuiteMatchesUpstream(test *testing.T) {
	test.Parallel()
	// The cases' yaml alone, as the deleted test compared; the dumps are the unist and format tests'.
	parses := inputParts(test, suiteDirectory, "cases_")
	failures := compareOutputs(test, "suite", answersPath("suite"), parses, 40)
	test.Logf("%d of %d yaml-test-suite cases match upstream", len(parses)-failures, len(parses))
}

// TestCorpusMatchesUpstream compares every YAML file corpusDirectory keeps, whole: Prettier's own YAML format
// fixtures but the spec examples the yaml-test-suite holds, both halves of the inputs against the one answers
// file.
func TestCorpusMatchesUpstream(test *testing.T) {
	test.Parallel()
	parses := inputParts(test, corpusDirectory, "yaml_inputs_")
	failures := compareOutputs(test, "corpus", answersPath("corpus"), parses, 40)
	test.Logf("%d of %d files match upstream's tokens", len(parses)-failures, len(parses))
}
