package compose

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
	"github.com/system-inc/cohere/internal/format/yaml/cst"
	"github.com/system-inc/cohere/internal/testing/recorded"
)

// The composer oracle: the fork's own eemeli/yaml, 2.9.0, parsing each input with
// `new Parser(lineCounter.addNewLine).parse(text)` and composing the tokens with
// `new Composer({ keepSourceTokens: true, uniqueKeys: false, lineCounter, merge: true })
// .compose(tokens, true, text.length)`, exactly as yaml-unist-parser does. Every document is serialized
// whole, node by node at every depth: the node's kind and class, range, srcToken, anchor, tag, flow,
// scalar type, format, minFractionDigits, source and value, comments, spaceBefore, items, and a pair's
// key and value; the document's contents, range, comments, directives, and every error and warning with
// its name, code, message and position. The Go port composes the same text and serializes to the same
// JSON, field for field, and the two must be the same tree.
//
// A srcToken is compared by identity: both sides number every token and collection item of the CST in
// the same depth-first order, and a node's srcToken is written as that number with its type and offset.
// A number is written as its IEEE 754 bits, so -0, the infinities and every last bit compare exactly.
//
// Upstream's strings are recorded (see package recorded), so no node runs here: each answers set under
// testdata/eemeli_yaml, one plain JSON file, holds, per input, the tree upstream wrote as oracle_testing.Tree
// writes it, keys sorted, on its answer's one line, beside what it was recorded for: a fixture's name alone,
// its text read from fixture_inputs.json (readFixtures); a vendored file's Digest. Both sides are compared as
// oracle_testing.TreeText writes them, one value a line, so a red's line lands on the node that moved, beside
// upstream's. Keys sorted, the order the serializers write fields in is not compared, and a lone surrogate
// (fixtures 320, 321 and 330 hold one) reads as U+FFFD on both sides, as encoding/json decodes it. The answers
// can never be recorded again, so a mismatch is a regression of ours. They were kept as fingerprints for a
// while (#mjecaaw), and each was written back (#fje72wc) from the strings as recorded, or for the litmus's
// fixtures 736 and 737, recorded after them, from the port's string, only where its fingerprint was the one
// kept. The recorder is record-yaml.mjs, attached to #jddr94a, usage in its header.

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

// composeAnswer is one recorded answer: the input it was recorded for, and the tree upstream's serializer
// wrote for it, its documents. Upstream threw on none of the inputs, so an answer is always a tree.
type composeAnswer struct {
	recorded.RecordedFor
	Tree json.RawMessage `json:"tree"`
}

// digestedTextLength is the length in bytes past which an answer records its input's Digest rather than its
// text: a digest is 64 bytes, so a shorter text repeated beside its name costs less and reads in review.
const digestedTextLength = 200

// readInputs reads inputs files, with the entries their answers are matched by: a text past
// digestedTextLength by its Digest, as a vendored file's text already is, and a shorter one by itself.
func readInputs(test *testing.T, paths ...string) ([]recorded.Input, []recorded.Entry) {
	test.Helper()
	inputs, entries, readInputsError := recorded.ReadInputs(paths...)
	if readInputsError != nil {
		test.Fatal(readInputsError)
	}
	for index, input := range inputs {
		if len(input.Text) > digestedTextLength {
			entries[index].Input = recorded.Digest([]byte(input.Text))
		}
	}
	return inputs, entries
}

// fixtureInputs is fixture_inputs.json: the hand-written fixtures of the deleted fixtures_test.go, then those
// written for the gaps a litmus found (#3jkxxs1), then the controls TestOracleCanFail compares against: the
// 96 of 738 that mutants planted across the composer and resolvers need (#fje72wc), a catch of each and a
// second where the size budget leaves room, and those a comment here names.
var fixtureInputs = filepath.Join(eemeliYamlDirectory, "fixture_inputs.json")

// readFixtures reads fixture_inputs.json, with entries that match each fixture's answer by its name alone,
// since its text is in the file. An edited fixture is then held to the answer upstream gave its old text,
// which the documents' ranges, sources and values tell apart: fixture 10 with one letter changed fails as
// a mismatch (#1mcvp3r).
func readFixtures(test *testing.T) ([]recorded.Input, []recorded.Entry) {
	test.Helper()
	inputs, entries := readInputs(test, fixtureInputs)
	for index := range entries {
		entries[index].Input = ""
	}
	return inputs, entries
}

// answersPath is the answers file of eemeliYamlDirectory named set, set_answers.json.
func answersPath(set string) string {
	return filepath.Join(eemeliYamlDirectory, set+"_answers.json")
}

// recordedOutputs reads the answers file at path, one answer per input, and pairs it with the inputs'
// entries, returning upstream's tree for each input, in the inputs' order, and the file's source and date.
// An answer missing for an input, or recorded for another text, fails, with the port's tree for every input
// no answer is recorded for.
func recordedOutputs(
	test *testing.T,
	path string,
	inputs []recorded.Input,
	entries []recorded.Entry,
) ([]json.RawMessage, string) {
	test.Helper()
	file, readJsonError := recorded.ReadJson[recorded.Answers[composeAnswer]](path)
	if readJsonError != nil {
		test.Fatal(readJsonError)
	}
	answerEntries := make([]recorded.Entry, len(file.Answers))
	for index, answer := range file.Answers {
		answerEntries[index] = answer.Entry()
	}
	indexes, matchError := recorded.Match(entries, answerEntries)
	if matchError != nil {
		test.Fatalf("%s: %v: record them again with record-yaml.mjs, attached to #jddr94a%s", path, matchError,
			portUnanswered(inputs, file.Answers))
	}
	outputs := make([]json.RawMessage, len(entries))
	for position, index := range indexes {
		outputs[position] = file.Answers[index].Tree
	}
	return outputs, file.Source + ", recorded " + file.Recorded
}

// portUnanswered is the port's tree for each input no answer is recorded under the name of, so the red for an
// answer deleted, or an input added, shows the port's side whole beside the answer that is not there.
func portUnanswered(inputs []recorded.Input, answers []composeAnswer) string {
	answered := make(map[string]bool, len(answers))
	for _, answer := range answers {
		answered[answer.Name] = true
	}
	var account strings.Builder
	for _, input := range inputs {
		if answered[input.Name] {
			continue
		}
		fmt.Fprintf(&account, "\n%s %q has no recorded answer, and the port's documents are\n%s", input.Name,
			truncateInput(input.Text), oracle_testing.TreeText(json.RawMessage(portOutput(input.Text))))
	}
	return account.String()
}

// inputParts reads the numbered inputs files of directory named prefix (recorded.Parts) together, so one
// answers file answers every part.
func inputParts(test *testing.T, directory string, prefix string) ([]recorded.Input, []recorded.Entry) {
	test.Helper()
	paths, partsError := recorded.Parts(directory, prefix)
	if partsError != nil {
		test.Fatal(partsError)
	}
	return readInputs(test, paths...)
}

// composeText parses and composes text as yaml-unist-parser does, returning the tokens too.
func composeText(text string) ([]*cst.Token, []*Document) {
	units := utf16.Encode([]rune(text))
	lineCounter := cst.NewLineCounter()
	tokens := slices.Collect(cst.NewParser(lineCounter.AddNewLine).Parse(units, false))
	documents := slices.Collect(NewComposer(UnistParserOptions()).Compose(tokens, true, len(units)))
	return tokens, documents
}

// portOutput composes like the oracle and serializes like it.
func portOutput(text string) (output string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			output = fmt.Sprintf("throw %v", recovered)
		}
	}()
	tokens, documents := composeText(text)
	writer := &jsonWriter{
		tokenIdentifiers: map[*cst.Token]int{},
		itemIdentifiers:  map[*cst.CollectionItem]int{},
	}
	for _, token := range tokens {
		writer.number(token)
	}
	writer.builder.WriteByte('[')
	for index, document := range documents {
		if index > 0 {
			writer.builder.WriteByte(',')
		}
		writer.document(document)
	}
	writer.builder.WriteByte(']')
	return writer.builder.String()
}

// jsonWriter numbers tokens and collection items in one sequence, as the oracle's one Map does: each one's
// number is the count of both maps before it.
type jsonWriter struct {
	builder          strings.Builder
	tokenIdentifiers map[*cst.Token]int
	itemIdentifiers  map[*cst.CollectionItem]int
}

// nextIdentifier is the oracle's `ids.size`.
func (writer *jsonWriter) nextIdentifier() int {
	return len(writer.tokenIdentifiers) + len(writer.itemIdentifiers)
}

// number numbers a token and its descendants in the oracle's order: start, value, items (each item,
// then its start, key, sep and value), props, end.
func (writer *jsonWriter) number(token *cst.Token) {
	if token == nil {
		return
	}
	writer.tokenIdentifiers[token] = writer.nextIdentifier()
	for _, each := range token.Start {
		writer.number(each)
	}
	writer.number(token.FlowStart)
	writer.number(token.Value)
	for _, item := range token.Items {
		writer.itemIdentifiers[item] = writer.nextIdentifier()
		for _, each := range item.Start {
			writer.number(each)
		}
		writer.number(item.Key)
		for _, each := range item.Sep {
			writer.number(each)
		}
		writer.number(item.Value)
	}
	for _, each := range token.Properties {
		writer.number(each)
	}
	for _, each := range token.End {
		writer.number(each)
	}
}

func (writer *jsonWriter) raw(text string) { writer.builder.WriteString(text) }

// key writes a field's name, with the comma every field but an object's first is preceded by.
//
// Mutates: first the object's own flag, cleared at its first key so every later key writes its comma
func (writer *jsonWriter) key(first *bool, name string) {
	if !*first {
		writer.builder.WriteByte(',')
	}
	*first = false
	writer.builder.WriteString(`"` + name + `":`)
}

func (writer *jsonWriter) text(text string) { writeJsonString(&writer.builder, stringToUnits(text)) }

func (writer *jsonWriter) integers(values []int) {
	if values == nil {
		writer.raw("null")
		return
	}
	writer.builder.WriteByte('[')
	for index, value := range values {
		if index > 0 {
			writer.builder.WriteByte(',')
		}
		writer.raw(strconv.Itoa(value))
	}
	writer.builder.WriteByte(']')
}

func numberBits(value float64) string {
	if math.IsNaN(value) {
		return `"NaN"`
	}
	return `"` + strconv.FormatUint(math.Float64bits(value), 16) + `"`
}

func (writer *jsonWriter) value(value ScalarValue) {
	switch typed := value.(type) {
	case nil:
		writer.raw("null")
	case ScalarString:
		writer.text(string(typed))
	case ScalarBoolean:
		writer.raw(strconv.FormatBool(bool(typed)))
	case ScalarNumber:
		writer.raw(`{"number":` + numberBits(float64(typed)) + `}`)
	case *MergeKey:
		writer.raw(`{"symbol":"<<"}`)
	case Date:
		writer.raw(`{"date":` + numberBits(float64(typed)) + `}`)
	case Binary:
		writer.raw(fmt.Sprintf(`{"bytes":"%x"}`, []byte(typed)))
	default:
		writer.raw(fmt.Sprintf(`{"other":"%T"}`, typed))
	}
}

func (writer *jsonWriter) sourceToken(token *cst.Token) {
	id, found := writer.tokenIdentifiers[token]
	if !found {
		writer.text(fmt.Sprintf("foreign %s@%d", token.Type, token.Offset))
		return
	}
	writer.text(fmt.Sprintf("#%d %s@%d", id, token.Type, token.Offset))
}

func (writer *jsonWriter) node(node *Node) {
	if node == nil {
		writer.raw("null")
		return
	}
	first := true
	writer.builder.WriteByte('{')
	writer.key(&first, "kind")
	writer.text(string(node.Kind))
	writer.key(&first, "class")
	writer.text(node.Class)
	if node.Range != nil {
		writer.key(&first, "range")
		writer.integers(node.Range)
	}
	if node.SourceToken != nil {
		writer.key(&first, "srcToken")
		writer.sourceToken(node.SourceToken)
	} else if node.SourceItem != nil {
		writer.key(&first, "srcToken")
		if id, found := writer.itemIdentifiers[node.SourceItem]; found {
			writer.text(fmt.Sprintf("#%d item", id))
		} else {
			writer.text("foreign item")
		}
	}
	if node.HasAnchor() {
		writer.key(&first, "anchor")
		writer.text(node.Anchor)
	}
	if node.Tag != "" {
		writer.key(&first, "tag")
		writer.text(node.Tag)
	}
	if node.Flow {
		writer.key(&first, "flow")
		writer.raw("true")
	}
	if node.Type != "" {
		writer.key(&first, "type")
		writer.text(node.Type)
	}
	if node.Format != "" {
		writer.key(&first, "format")
		writer.text(node.Format)
	}
	if node.MinimumFractionDigits != 0 {
		writer.key(&first, "minFractionDigits")
		writer.raw(strconv.Itoa(node.MinimumFractionDigits))
	}
	if node.HasSource() {
		writer.key(&first, "source")
		writer.text(node.Source)
	}
	if node.Kind == KindScalar {
		writer.key(&first, "value")
		writer.value(node.ScalarValue)
	}
	if node.Comment != "" {
		writer.key(&first, "comment")
		writer.text(node.Comment)
	}
	if node.CommentBefore != "" {
		writer.key(&first, "commentBefore")
		writer.text(node.CommentBefore)
	}
	if node.SpaceBefore {
		writer.key(&first, "spaceBefore")
		writer.raw("true")
	}
	if node.Kind == KindMap || node.Kind == KindSequence {
		writer.key(&first, "items")
		writer.builder.WriteByte('[')
		for index, item := range node.Items {
			if index > 0 {
				writer.builder.WriteByte(',')
			}
			writer.node(item)
		}
		writer.builder.WriteByte(']')
	}
	if node.Kind == KindPair {
		writer.key(&first, "key")
		writer.node(node.Key)
		writer.key(&first, "value")
		writer.node(node.Value)
	}
	writer.builder.WriteByte('}')
}

func (writer *jsonWriter) nullableText(text string) {
	if text == "" {
		writer.raw("null")
		return
	}
	writer.text(text)
}

func (writer *jsonWriter) errors(errors []*YamlError) {
	writer.builder.WriteByte('[')
	for index, yamlError := range errors {
		if index > 0 {
			writer.builder.WriteByte(',')
		}
		first := true
		writer.builder.WriteByte('{')
		writer.key(&first, "name")
		writer.text(yamlError.Name)
		writer.key(&first, "code")
		writer.text(yamlError.Code)
		writer.key(&first, "message")
		writer.text(yamlError.Message)
		writer.key(&first, "pos")
		writer.integers(yamlError.Position[:])
		writer.builder.WriteByte('}')
	}
	writer.builder.WriteByte(']')
}

func (writer *jsonWriter) document(document *Document) {
	first := true
	writer.builder.WriteByte('{')
	writer.key(&first, "contents")
	writer.node(document.Contents)
	writer.key(&first, "range")
	writer.integers(document.Range)
	writer.key(&first, "comment")
	writer.nullableText(document.Comment)
	writer.key(&first, "commentBefore")
	writer.nullableText(document.CommentBefore)
	writer.key(&first, "directives")
	directives := document.Directives
	inner := true
	writer.builder.WriteByte('{')
	writer.key(&inner, "docStart")
	if directives.DocStart {
		writer.raw("true")
	} else {
		writer.raw("null")
	}
	writer.key(&inner, "docEnd")
	writer.raw(strconv.FormatBool(directives.DocEnd))
	writer.key(&inner, "yaml")
	writer.raw(`{"explicit":` + strconv.FormatBool(directives.Yaml.Explicit) + `,"version":`)
	writer.text(directives.Yaml.Version)
	writer.raw("}")
	writer.key(&inner, "tags")
	handles := make([]string, 0, len(directives.Tags))
	for handle := range directives.Tags {
		handles = append(handles, handle)
	}
	slices.SortFunc(handles, func(left string, right string) int {
		return slices.Compare(stringToUnits(left), stringToUnits(right))
	})
	writer.builder.WriteByte('[')
	for index, handle := range handles {
		if index > 0 {
			writer.builder.WriteByte(',')
		}
		writer.builder.WriteByte('[')
		writer.text(handle)
		writer.builder.WriteByte(',')
		writer.text(directives.Tags[handle])
		writer.builder.WriteByte(']')
	}
	writer.builder.WriteByte(']')
	writer.builder.WriteByte('}')
	writer.key(&first, "errors")
	writer.errors(document.Errors)
	writer.key(&first, "warnings")
	writer.errors(document.Warnings)
	writer.builder.WriteByte('}')
}

// compareOutputs reports each input whose port tree differs from upstream's recorded one, up to limit of them,
// each naming the input and showing differential.Beside's account of the two, one value a line: the first line
// where they part, the lines around it on each side, and both whole. A port that threw ("throw " and the
// error) is not JSON, and its side says so. What threw, and what reported errors and warnings, is counted in
// the port's output: wherever it matched, that is upstream's too.
func compareOutputs(
	test *testing.T,
	label string,
	answersPath string,
	inputs []recorded.Input,
	entries []recorded.Entry,
	limit int,
) (failures int) {
	test.Helper()
	expected, source := recordedOutputs(test, answersPath, inputs, entries)
	threw, withErrors, withWarnings := 0, 0, 0
	for index, input := range inputs {
		actual := portOutput(input.Text)
		wantText, gotText := oracle_testing.TreeText(expected[index]), oracle_testing.TreeText(json.RawMessage(actual))
		if gotText != wantText {
			failures++
			if failures <= limit {
				test.Errorf("%s %s %q: upstream's documents (want) and the port's (got) part at %s", label,
					input.Name, truncateInput(input.Text),
					differential.Beside("upstream's", wantText, "the port's", gotText))
			}
		}
		switch {
		case strings.HasPrefix(actual, "throw"):
			threw++
		case strings.Contains(actual, `"name":"YAMLParseError"`):
			withErrors++
		}
		if strings.Contains(actual, `"name":"YAMLWarning"`) {
			withWarnings++
		}
	}
	test.Logf("%s: of %d inputs, %d matching upstream (%s), the port threw on %d, reported errors on %d "+
		"and warnings on %d", label, len(inputs), len(inputs)-failures, source, threw, withErrors, withWarnings)
	return failures
}

func truncateInput(input string) string {
	if len(input) > 80 {
		return input[:80] + "…"
	}
	return input
}

// TestDocumentsMatchUpstream runs every fixture through both sides: the hand-written fixtures of the
// deleted fixtures_test.go, grouped there by the compose or resolve function they mostly drive.
func TestDocumentsMatchUpstream(test *testing.T) {
	test.Parallel()
	inputs, entries := readFixtures(test)
	failures := compareOutputs(test, "fixture", answersPath("fixture"), inputs, entries, 60)
	test.Logf("%d of %d fixtures match upstream", len(inputs)-failures, len(inputs))
}

// TestOracleCanFail proves the comparison sees a difference: the documents composed from one input compared
// against upstream's for another must differ.
func TestOracleCanFail(test *testing.T) {
	test.Parallel()
	inputs, entries := readFixtures(test)
	outputs, _ := recordedOutputs(test, answersPath("fixture"), inputs, entries)
	byText := map[string]json.RawMessage{}
	for index, input := range inputs {
		byText[input.Text] = outputs[index]
	}
	for _, each := range []struct{ mine, theirs, what string }{
		{"a:  b", "a: b", "a: b and a:  b"},
		{"a: 1.0", "a: 1", "the values of a: 1 and a: 1.0"},
		{"[a ]", "[a]", "[a] and [a ]"},
	} {
		expected, answered := byText[each.theirs]
		if !answered {
			test.Fatalf("fixture_inputs.json no longer holds %q", each.theirs)
		}
		if oracle_testing.TreeText(json.RawMessage(portOutput(each.mine))) == oracle_testing.TreeText(expected) {
			test.Errorf("the comparison found no difference between %s", each.what)
		}
	}
}

// TestYamlTestSuiteMatchesUpstream compares every case suiteDirectory keeps, every part of the cases against
// the one answers file.
func TestYamlTestSuiteMatchesUpstream(test *testing.T) {
	test.Parallel()
	// The cases' yaml alone, as the deleted test compared; the dumps are the unist and format tests'.
	inputs, entries := inputParts(test, suiteDirectory, "cases_")
	failures := compareOutputs(test, "suite", answersPath("suite"), inputs, entries, 40)
	test.Logf("%d of %d yaml-test-suite cases match upstream", len(inputs)-failures, len(inputs))
}

// TestCorpusMatchesUpstream compares every YAML file corpusDirectory keeps: Prettier's own YAML format fixtures
// but the spec examples the yaml-test-suite holds, both halves of the inputs against the one answers file.
func TestCorpusMatchesUpstream(test *testing.T) {
	test.Parallel()
	inputs, entries := inputParts(test, corpusDirectory, "yaml_inputs_")
	failures := compareOutputs(test, "corpus", answersPath("corpus"), inputs, entries, 40)
	test.Logf("%d of %d files match upstream's documents", len(inputs)-failures, len(inputs))
}
