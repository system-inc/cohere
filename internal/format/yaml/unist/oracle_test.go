package unist

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
	"github.com/system-inc/cohere/internal/testing/recorded"
)

// The parse oracle: yaml-unist-parser 3.2.0's parse(text, { uniqueKeys: false }), from the fork's
// node_modules, with the whole tree written as JSON, root.comments included, every object under its
// identity: an id per object (a comment reached from root.comments and from the node it is attached to
// is one object, one id), its _parent's id, and the keys it has. Where upstream throws, the error's name,
// message and position were written instead.
//
// Upstream's trees are recorded (see package recorded), so no node runs here, and each answer keeps upstream's
// tree as parseTree writes it, or its error as errorDump does: every field of every node (type, position with
// offsets in UTF-16 units, value, chomping, indent, markers, name, parameters, every child list with null and
// [] told apart, and the comment slots), each node's identity numbered in the order the walk first reaches it,
// its parent by that number, and which of the fields upstream's keys say the node's type has. The test writes
// Parse's tree the same way and compares the two, so the two are the same graph field for field: the same
// node reached twice on one side is the same node reached twice on the other, and every Parent is the node
// upstream's _parent is. Where upstream throws, Parse must fail with the same name and message, and for a
// YAMLSyntaxError the same position. An answer can never be recorded again, so a mismatch is a regression of
// ours, and the failure shows differential.Beside's account of the two trees as oracle_testing.TreeText writes
// them, one value a line: the first line where they part, a node or a list, the lines around it on each side,
// and both whole.
//
// Each answers set under testdata/yaml_unist_parser, one plain JSON file, holds, per input, upstream's tree as
// oracle_testing.Tree writes it, on its answer's one line, or its error's line, beside what it was recorded
// for: a fixture's name alone, its text read from fixture_inputs.json (readFixtures); a generated input's
// text, since the test generates the input again from its seed; a vendored input's digest. The recorder is
// record-yaml.mjs, attached to #jddr94a, usage in its header; its trees were walked once, when the answers
// became plain JSON, each offset upstream gave inside a surrogate pair (one error's end, in the generated
// inputs) read as the pair's start, as unitOffsets.byteOffset reads it. They were kept for a while (#mjecaaw)
// as the fingerprint of a text dump, every node on an indented line of its own, and each was written back
// (#fje72wc) by walking upstream's tree as recorded into a dumpNode, only where that tree, written out as the
// dump was, had the fingerprint kept.

// yamlUnistParserDirectory holds the inputs and upstream's recorded answers for them.
var yamlUnistParserDirectory = filepath.Join("testdata", "yaml_unist_parser")

// suiteDirectory holds the yaml-test-suite's cases, shared with the other YAML packages: the 69 of its 402 that
// mutants planted across the three parsers and the printer need (#fje72wc), a catch of each and a second where
// the size budget leaves room, and M5DY, which the printer's unsettled list names.
var suiteDirectory = filepath.Join("..", "testdata", "yaml_test_suite")

// parseAnswer is one recorded answer: the input it was recorded for, and upstream's tree as parseTree writes it,
// or its error as errorDump does.
type parseAnswer struct {
	recorded.RecordedFor
	Root  json.RawMessage `json:"root,omitempty"`
	Error string          `json:"error,omitempty"`
}

// readInputs reads inputs files, with the entries their answers are matched by.
func readInputs(test *testing.T, paths ...string) ([]recorded.Input, []recorded.Entry) {
	test.Helper()
	inputs, entries, readInputsError := recorded.ReadInputs(paths...)
	if readInputsError != nil {
		test.Fatal(readInputsError)
	}
	return inputs, entries
}

// recordedParses reads the answers file at path and pairs it with the inputs' entries, returning upstream's
// answer for each input, in the inputs' order, and the file's source and date. An answer missing for an
// input, or recorded for another text, fails, with Parse's dump for every input no answer is recorded for.
func recordedParses(
	test *testing.T,
	path string,
	inputs []recorded.Input,
	entries []recorded.Entry,
) ([]parseAnswer, string) {
	test.Helper()
	answers, readJsonError := recorded.ReadJson[recorded.Answers[parseAnswer]](path)
	if readJsonError != nil {
		test.Fatal(readJsonError)
	}
	answerEntries := make([]recorded.Entry, len(answers.Answers))
	for index, answer := range answers.Answers {
		answerEntries[index] = answer.Entry()
	}
	indexes, matchError := recorded.Match(entries, answerEntries)
	if matchError != nil {
		test.Fatalf("%s: %v: record them again with record-yaml.mjs, attached to #jddr94a%s", path, matchError,
			portUnanswered(inputs, answers.Answers))
	}
	results := make([]parseAnswer, len(entries))
	for position, index := range indexes {
		answer := answers.Answers[index]
		if (answer.Root == nil) == (answer.Error == "") {
			test.Fatalf("%s: %q holds neither a tree nor an error, or both", path, answer.Name)
		}
		results[position] = answer
	}
	return results, answers.Source + ", recorded " + answers.Recorded
}

// portUnanswered is Parse's tree or error for each input no answer is recorded under the name of, so the red
// for an answer deleted, or an input added, shows the port's side whole beside the answer that is not there.
func portUnanswered(inputs []recorded.Input, answers []parseAnswer) string {
	answered := make(map[string]bool, len(answers))
	for _, answer := range answers {
		answered[answer.Name] = true
	}
	var account strings.Builder
	for _, input := range inputs {
		if answered[input.Name] {
			continue
		}
		root, parseError := Parse(input.Text, nil)
		if parseError != nil {
			fmt.Fprintf(&account, "\n%s has no recorded answer, and the port fails: %s", input.Name,
				errorDump(input.Text, parseError))
			continue
		}
		fmt.Fprintf(&account, "\n%s has no recorded answer, and the port's tree is\n%s", input.Name,
			oracle_testing.TreeText(json.RawMessage(parseTree(input.Text, root))))
	}
	return account.String()
}

// answersPath is the answers file of yamlUnistParserDirectory named set, set_answers.json.
func answersPath(set string) string {
	return filepath.Join(yamlUnistParserDirectory, set+"_answers.json")
}

// fixtureInputs is fixture_inputs.json: the hand-written fixtures of the deleted parse_test.go, then the
// texts TestOracleCanFail and TestComparisonSeesEveryField compare against: the 77 of 447 that mutants planted
// across the transforms, factories and attach need (#fje72wc), a catch of each and a second where the size
// budget leaves room, and those a comment here names.
var fixtureInputs = filepath.Join(yamlUnistParserDirectory, "fixture_inputs.json")

// fixtureAnswers is upstream's answer for each of fixtureInputs.
var fixtureAnswers = answersPath("fixture")

// readFixtures reads fixtureInputs, with entries that match each fixture's answer by its name alone, since
// its text is in the file. An edited fixture is then held to the answer upstream gave its old text, which
// the tree's positions and values tell apart: fixture 100 with one letter changed fails as a mismatch
// (#1mcvp3r).
func readFixtures(test *testing.T) ([]recorded.Input, []recorded.Entry) {
	test.Helper()
	inputs, entries := readInputs(test, fixtureInputs)
	for index := range entries {
		entries[index].Input = ""
	}
	return inputs, entries
}

// recordedFixtures is upstream's recorded answer for each fixture's text.
func recordedFixtures(test *testing.T) map[string]parseAnswer {
	test.Helper()
	inputs, entries := readFixtures(test)
	results, _ := recordedParses(test, fixtureAnswers, inputs, entries)
	byText := make(map[string]parseAnswer, len(inputs))
	for index, input := range inputs {
		byText[input.Text] = results[index]
	}
	return byText
}

// recordedFixture is upstream's recorded answer for text, which must be one of the fixtures.
func recordedFixture(test *testing.T, byText map[string]parseAnswer, text string) parseAnswer {
	test.Helper()
	result, answered := byText[text]
	if !answered {
		test.Fatalf("fixture_inputs.json no longer holds %q", text)
	}
	return result
}

// jsonString is the port's string as the oracle's arrived: JSON.stringify escapes a lone surrogate,
// which encoding/json decodes as U+FFFD. The port's strings hold one as WTF-8 (three bytes, ED then A0
// to BF), so those become U+FFFD too; any other invalid byte is left for the comparison to catch.
func jsonString(text string) string {
	if utf8.ValidString(text) {
		return text
	}
	var builder strings.Builder
	for index := 0; index < len(text); {
		if index+2 < len(text) && text[index] == 0xED && text[index+1] >= 0xA0 && text[index+1] <= 0xBF {
			builder.WriteRune(utf8.RuneError)
			index += 3
			continue
		}
		builder.WriteByte(text[index])
		index++
	}
	return builder.String()
}

// unitsOf maps each byte offset of text to the UTF-16 unit upstream counts there: the inverse of
// unitOffsets.byteOffset, which the recorded offsets went through when the tree was compared whole. A byte
// inside a character has no unit, and is -1. An invalid byte is one unit, as newUnitOffsets counts it.
func unitsOf(text string) []int {
	units := make([]int, len(text)+1)
	for index := range units {
		units[index] = -1
	}
	unit := 0
	for index, character := range text {
		units[index] = unit
		unit += utf16.RuneLen(character)
	}
	units[len(text)] = unit
	return units
}

// dumper writes a tree as parseTree does, or an error as errorDump does.
type dumper struct {
	text  string
	units []int
	// ids number the nodes in the order the walk first reaches them.
	ids map[*Node]int
}

// unit is the byte offset in UTF-16 units: past either end of the text a unit is a byte, as byteOffset
// counts there, and a byte inside a character is written b<offset>, which no unit upstream records reads as.
func (dumper *dumper) unit(offset int) string {
	switch {
	case offset < 0:
		return strconv.Itoa(offset)
	case offset > len(dumper.text):
		return strconv.Itoa(dumper.units[len(dumper.text)] + offset - len(dumper.text))
	case dumper.units[offset] < 0:
		return "b" + strconv.Itoa(offset)
	}
	return strconv.Itoa(dumper.units[offset])
}

func (dumper *dumper) position(position Position) string {
	return fmt.Sprintf(
		"%d:%d@%s-%d:%d@%s",
		position.Start.Line,
		position.Start.Column,
		dumper.unit(position.Start.Offset),
		position.End.Line,
		position.End.Column,
		dumper.unit(position.End.Offset),
	)
}

// walked are the node's fields the walk reaches, in its order.
func walked(node *Node) [][]*Node {
	return [][]*Node{
		node.Children,
		{node.Tag},
		{node.Anchor},
		node.MiddleComments,
		node.LeadingComments,
		{node.IndicatorComment},
		{node.TrailingComment},
		node.EndComments,
		node.Comments,
	}
}

// number gives every node the walk reaches its id, before any is written, so a parent reached later than its
// child is written by its number too.
func (dumper *dumper) number(node *Node) {
	if node == nil {
		return
	}
	if _, seen := dumper.ids[node]; !seen {
		dumper.ids[node] = len(dumper.ids)
	}
	for _, nodes := range walked(node) {
		for _, each := range nodes {
			dumper.number(each)
		}
	}
}

// dumpNode is one node as an answer keeps it and the test compares it: Node, a line of its type, its id, its
// parent's, which fields it has, its position and the fields it holds, and beside it each child list and slot
// it holds. A list that is null or no such field is absent, [] is an empty one, a null in a list is null, and
// a slot holding null is absent.
type dumpNode struct {
	Node             string       `json:"node"`
	Children         *[]*dumpNode `json:"children,omitempty"`
	Tag              *dumpNode    `json:"tag,omitempty"`
	Anchor           *dumpNode    `json:"anchor,omitempty"`
	MiddleComments   *[]*dumpNode `json:"middleComments,omitempty"`
	LeadingComments  *[]*dumpNode `json:"leadingComments,omitempty"`
	IndicatorComment *dumpNode    `json:"indicatorComment,omitempty"`
	TrailingComment  *dumpNode    `json:"trailingComment,omitempty"`
	EndComments      *[]*dumpNode `json:"endComments,omitempty"`
	Comments         *[]*dumpNode `json:"comments,omitempty"`
}

// list is a child list: nil for null or no such field, else each node.
func (dumper *dumper) list(nodes []*Node) *[]*dumpNode {
	if nodes == nil {
		return nil
	}
	written := make([]*dumpNode, len(nodes))
	for index, each := range nodes {
		written[index] = dumper.node(each)
	}
	return &written
}

// node is the node's line, with its lists and slots beside it. The fields flags say which of
// leadingComments, trailingComment and children the node's type has, as upstream's keys say.
func (dumper *dumper) node(node *Node) *dumpNode {
	if node == nil {
		return nil
	}
	parent := "-"
	if node.Parent != nil {
		parent = "?"
		if id, reached := dumper.ids[node.Parent]; reached {
			parent = strconv.Itoa(id)
		}
	}
	fields := []byte("---")
	if hasLeadingCommentsField(node.NodeType) {
		fields[0] = 'l'
	}
	if hasTrailingCommentField(node.NodeType) {
		fields[1] = 't'
	}
	if hasChildrenField(node.NodeType) {
		fields[2] = 'c'
	}
	text := fmt.Sprintf(
		"%s #%d parent=%s fields=%s %s",
		node.NodeType,
		dumper.ids[node],
		parent,
		fields,
		dumper.position(node.Position),
	)
	for _, field := range []struct{ name, value string }{
		{"value", node.Value},
		{"chomping", node.Chomping},
		{"name", node.Name},
	} {
		if field.value != "" {
			text += " " + field.name + "=" + strconv.Quote(jsonString(field.value))
		}
	}
	if node.Indent != nil {
		text += fmt.Sprintf(" indent=%d", *node.Indent)
	}
	if node.DirectivesEndMarker {
		text += " directivesEndMarker"
	}
	if node.DocumentEndMarker {
		text += " documentEndMarker"
	}
	if node.Parameters != nil {
		quoted := make([]string, len(node.Parameters))
		for index, parameter := range node.Parameters {
			quoted[index] = strconv.Quote(parameter)
		}
		text += " parameters=[" + strings.Join(quoted, " ") + "]"
	}
	return &dumpNode{
		Node:             text,
		Children:         dumper.list(node.Children),
		Tag:              dumper.node(node.Tag),
		Anchor:           dumper.node(node.Anchor),
		MiddleComments:   dumper.list(node.MiddleComments),
		LeadingComments:  dumper.list(node.LeadingComments),
		IndicatorComment: dumper.node(node.IndicatorComment),
		TrailingComment:  dumper.node(node.TrailingComment),
		EndComments:      dumper.list(node.EndComments),
		Comments:         dumper.list(node.Comments),
	}
}

// parseTree is a parse of text as it is compared, as oracle_testing.Tree writes it: the root's dumpNode, every
// node's line with its lists and slots beside it. Offsets are in UTF-16 units, as upstream recorded them, so
// a recorded tree was walked as it came.
func parseTree(text string, root *Node) string {
	dumper := &dumper{text: text, units: unitsOf(text), ids: map[*Node]int{}}
	dumper.number(root)
	tree, treeError := oracle_testing.Tree(dumper.node(root))
	if treeError != nil {
		// No dumpNode fails to encode: it holds only strings and nodes.
		return fmt.Sprintf("a tree that does not encode as JSON: %v", treeError)
	}
	return tree
}

// errorDump is a failed parse of text as it is compared: the error's name and message, and for a
// YAMLSyntaxError its position, on one line.
func errorDump(text string, parseError error) string {
	dumper := &dumper{text: text, units: unitsOf(text)}
	var syntaxError *SyntaxError
	var thrown *ThrownError
	switch {
	case errors.As(parseError, &syntaxError):
		return fmt.Sprintf(
			"error YAMLSyntaxError %s %s\n",
			strconv.Quote(syntaxError.Message),
			dumper.position(syntaxError.Position),
		)
	case errors.As(parseError, &thrown):
		return fmt.Sprintf("error %s %s\n", thrown.Name, strconv.Quote(thrown.Message))
	}
	return "error  " + strconv.Quote(parseError.Error()) + "\n"
}

// compareParse compares Parse's result for the text with upstream's recorded answer and returns the
// difference, or "" when there is none.
func compareParse(text string, expected parseAnswer) string {
	root, parseError := Parse(text, nil)
	return compareDump(text, root, parseError, expected)
}

// compareDump compares the port's tree for text, or its error when parseError is not nil, with upstream's
// recorded answer, and returns the difference, or "" when there is none: differential.Beside's account of
// upstream's and the port's, trees as oracle_testing.TreeText writes them, the first line where they part, the
// lines around it on each side, and both whole.
func compareDump(text string, root *Node, parseError error, expected parseAnswer) string {
	if parseError != nil {
		dump := errorDump(text, parseError)
		switch {
		case expected.Error == "":
			return fmt.Sprintf(
				"the port fails, %s, and upstream parses it to\n%s",
				strings.TrimSuffix(dump, "\n"),
				oracle_testing.TreeText(expected.Root),
			)
		case dump != expected.Error:
			return "both fail, differently: upstream's error (want) and the port's (got) part at " +
				differential.Beside("upstream's", expected.Error, "the port's", dump)
		}
		return ""
	}
	got := oracle_testing.TreeText(json.RawMessage(parseTree(text, root)))
	if expected.Error != "" {
		return fmt.Sprintf(
			"upstream throws, %s, and the port parses it to\n%s",
			strings.TrimSuffix(expected.Error, "\n"),
			got,
		)
	}
	if want := oracle_testing.TreeText(expected.Root); got != want {
		return "upstream's tree (want) and the port's (got) part at " +
			differential.Beside("upstream's", want, "the port's", got)
	}
	return ""
}

// compareAll compares Parse with upstream's recorded answer for every input and reports the first few
// that differ.
func compareAll(
	test *testing.T,
	label string,
	answersPath string,
	inputs []recorded.Input,
	entries []recorded.Entry,
	maximumReported int,
) (failures int, errored int) {
	test.Helper()
	expected, source := recordedParses(test, answersPath, inputs, entries)
	for index, input := range inputs {
		if expected[index].Error != "" {
			errored++
		}
		difference := compareParse(input.Text, expected[index])
		if difference == "" {
			continue
		}
		failures++
		if failures <= maximumReported {
			text := fmt.Sprintf("%q", input.Text)
			if len(text) > 200 {
				text = text[:200] + "..."
			}
			test.Errorf("%s %s %s: %s", label, input.Name, text, difference)
		}
	}
	test.Logf("%s: %d inputs against %s", label, len(inputs), source)
	return failures, errored
}
