package yaml

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/format/markdown/mdast"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
	"github.com/system-inc/cohere/internal/format/yaml/unist"
	"github.com/system-inc/cohere/internal/testing/recorded"
)

// The tree loader: trees yaml-unist-parser 3.2.0 built, loaded for the printer, so the printer is measured
// on the tree upstream's parser built. Each tree was recorded (see package recorded): parse(text, {
// uniqueKeys: false }) with root.comments deleted as parser-yaml.js deletes them, written as JSON. _parent is
// non-enumerable, so JSON left it out and the loader set Parent the way defineParents does. Offsets came in
// UTF-16 units.
//
// Each answer keeps the tree as loadedTree writes it, on its answer's one line, so the tree loaded is the Go
// parser's, loaded as the recording carried a tree (loadTree), once it is the one recorded for upstream's: the
// same tree, field for field, so the printer reads what it read from upstream's. A tree that is not fails the
// test, naming the input and showing differential.Beside's account of the two as oracle_testing.TreeText
// writes them, one value a line: the first line where they part, the lines around it on each side, and both
// whole. Where the parser threw, the answer keeps its message, which no test compares, only prints. The trees
// were kept for a while (#mjecaaw) as the fingerprint of a text dump, every node on an indented line of its
// own, and each was written back (#fje72wc) by loading upstream's tree as recorded into a loadedNode, only
// where that tree, written out as the dump was, had the fingerprint kept.

// yamlUnistParserDirectory holds the loader's inputs and yaml-unist-parser's recorded trees for them.
var yamlUnistParserDirectory = filepath.Join("testdata", "yaml_unist_parser")

// corpusDirectory holds the corpus, Prettier's own format fixtures, shared with the parser packages: the 38 of
// its 181 files that mutants planted across the parsers, the tree loader and the printer need (#fje72wc).
var corpusDirectory = filepath.Join("testdata", "prettier_tests")

// loaderAnswer is one recorded tree: the input's name, its text or, for a vendored input, the text's
// digest, and the tree as loadedTree writes it, or the parser's message when it threw.
type loaderAnswer struct {
	recorded.RecordedFor
	Root  json.RawMessage `json:"root,omitempty"`
	Error *string         `json:"error,omitempty"`
}

// parsed is one input's tree, or the parser's error, or, when the Go parser's tree is not upstream's, the
// difference.
type parsed struct {
	root         *unist.Node
	parseFailure string
	difference   string
}

// frontMatterFile is one of the corpus's markdown files with YAML front matter: the file, its front matter
// as mdast reads it, and the value the front matter embed formats, trimmed as the embed trims it.
type frontMatterFile struct {
	file        recorded.Input
	frontMatter *mdast.FrontMatter
	value       string
}

// readInputs reads inputs files, with the entries their answers are matched by.
func readInputs(test testing.TB, paths ...string) ([]recorded.Input, []recorded.Entry) {
	test.Helper()
	inputs, entries, readInputsError := recorded.ReadInputs(paths...)
	if readInputsError != nil {
		test.Fatal(readInputsError)
	}
	return inputs, entries
}

// readFrontMatter reads the corpus's markdown files and their front matter. Every one must hold yaml
// front matter for mdast, as it did for Prettier's own parser when the corpus was recorded.
func readFrontMatter(test testing.TB) []frontMatterFile {
	test.Helper()
	files, _ := readInputs(test, filepath.Join(corpusDirectory, "front_matter_inputs.json"))
	frontMatters := make([]frontMatterFile, len(files))
	for index, file := range files {
		frontMatter, _ := mdast.ParseFrontMatter(file.Text)
		if frontMatter == nil || frontMatter.Language != "yaml" {
			test.Fatalf("%s holds no yaml front matter for mdast", file.Name)
		}
		frontMatters[index] = frontMatterFile{file: file, frontMatter: frontMatter, value: trim(frontMatter.Value)}
	}
	return frontMatters
}

// loaderInputs are the inputs loader_answers.json was recorded for, with their entries:
// TestTreeOffsetsSliceTheText's text, then the corpus's front matter values, each under its file's name and
// " (front matter)". The corpus is vendored, so a value's answer records its digest, which also holds
// mdast to reading the value Prettier's own front matter parser read.
func loaderInputs(test testing.TB) ([]recorded.Input, []recorded.Entry) {
	test.Helper()
	inputs, entries := readInputs(test, filepath.Join(yamlUnistParserDirectory, "loader_inputs.json"))
	for _, frontMatter := range readFrontMatter(test) {
		input := recorded.Input{Name: frontMatter.file.Name + " (front matter)", Text: frontMatter.value}
		inputs = append(inputs, input)
		entries = append(entries, recorded.Entry{Name: input.Name, Input: recorded.Digest([]byte(input.Text))})
	}
	return inputs, entries
}

// recordedTrees reads the answers file at path, pairs it with the inputs' entries, and loads the Go parser's
// tree for every input upstream's parser parsed, once it is upstream's, in the inputs' order. An input
// whose tree differs fails the test here, naming it and showing the two trees beside each other. An answer
// missing for an input, or recorded for another text, fails, with the Go parser's tree for every input no
// answer is recorded for.
func recordedTrees(test testing.TB, path string, inputs []recorded.Input, entries []recorded.Entry) []parsed {
	test.Helper()
	answers, readJsonError := recorded.ReadJson[recorded.Answers[loaderAnswer]](path)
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
			parserUnanswered(inputs, answers.Answers))
	}
	results := make([]parsed, len(inputs))
	for index, input := range inputs {
		answer := answers.Answers[indexes[index]]
		switch {
		case (answer.Root == nil) == (answer.Error == nil):
			test.Fatalf("%s: %q holds neither a tree nor an error, or both", path, input.Name)
		case answer.Error != nil:
			results[index] = parsed{parseFailure: *answer.Error}
			continue
		}
		root, parseError := unist.Parse(input.Text, nil)
		if parseError != nil {
			results[index] = parsed{difference: fmt.Sprintf(
				"the Go parser fails, %v, and yaml-unist-parser parses it to\n%s",
				parseError,
				oracle_testing.TreeText(answer.Root),
			)}
			test.Errorf("%s: %s: %s", path, input.Name, results[index].difference)
			continue
		}
		loaded := loadTree(root, nil)
		want := oracle_testing.TreeText(answer.Root)
		if got := oracle_testing.TreeText(json.RawMessage(loadedTree(input.Text, loaded))); got != want {
			results[index] = parsed{difference: "yaml-unist-parser's tree (want) and the Go parser's (got) part at " +
				differential.Beside("yaml-unist-parser's", want, "the Go parser's", got)}
			test.Errorf("%s: %s: %s", path, input.Name, results[index].difference)
			continue
		}
		results[index] = parsed{root: loaded}
	}
	return results
}

// parserUnanswered is the Go parser's tree for each input no answer is recorded under the name of, so the red
// for an answer deleted, or an input added, shows the Go side whole beside the answer that is not there.
func parserUnanswered(inputs []recorded.Input, answers []loaderAnswer) string {
	answered := make(map[string]bool, len(answers))
	for _, answer := range answers {
		answered[answer.Name] = true
	}
	var account strings.Builder
	for _, input := range inputs {
		if answered[input.Name] {
			continue
		}
		root, parseError := unist.Parse(input.Text, nil)
		if parseError != nil {
			fmt.Fprintf(&account, "\n%s has no recorded answer, and the Go parser fails: %v", input.Name, parseError)
			continue
		}
		fmt.Fprintf(&account, "\n%s has no recorded answer, and the Go parser's tree is\n%s", input.Name,
			oracle_testing.TreeText(json.RawMessage(loadedTree(input.Text, loadTree(root, nil)))))
	}
	return account.String()
}

// loadTree is the tree as the recording carried one: the fields the JSON held, with Parent set as
// defineParents does and the root's comments left out, as parser-yaml.js deletes them.
func loadTree(node *unist.Node, parent *unist.Node) *unist.Node {
	if node == nil {
		return nil
	}
	loaded := &unist.Node{
		NodeType:            node.NodeType,
		Position:            node.Position,
		Parent:              parent,
		Value:               node.Value,
		Chomping:            node.Chomping,
		Indent:              node.Indent,
		DirectivesEndMarker: node.DirectivesEndMarker,
		DocumentEndMarker:   node.DocumentEndMarker,
		Name:                node.Name,
		Parameters:          node.Parameters,
	}
	list := func(nodes []*unist.Node) []*unist.Node {
		if nodes == nil {
			return nil
		}
		loadedNodes := make([]*unist.Node, len(nodes))
		for index, child := range nodes {
			loadedNodes[index] = loadTree(child, loaded)
		}
		return loadedNodes
	}
	loaded.Children = list(node.Children)
	loaded.Anchor = loadTree(node.Anchor, loaded)
	loaded.Tag = loadTree(node.Tag, loaded)
	loaded.LeadingComments = list(node.LeadingComments)
	loaded.MiddleComments = list(node.MiddleComments)
	loaded.IndicatorComment = loadTree(node.IndicatorComment, loaded)
	loaded.TrailingComment = loadTree(node.TrailingComment, loaded)
	loaded.EndComments = list(node.EndComments)
	return loaded
}

// unitsOf maps each byte offset of text to the UTF-16 unit upstream counts there, the inverse of the
// conversion the loader made from units to bytes. A byte inside a character has no unit, and is -1. When the
// trees were written, an offset upstream gave inside a surrogate pair was read as the pair's start, as that
// conversion read it; none of these trees holds one.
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

// treeDumper writes a loaded tree as loadedTree does.
type treeDumper struct {
	text  string
	units []int
}

// unit is the byte offset in UTF-16 units, or b<offset> for one inside a character or outside the text,
// which no unit upstream recorded reads as.
func (dumper *treeDumper) unit(offset int) string {
	if offset < 0 || offset > len(dumper.text) || dumper.units[offset] < 0 {
		return "b" + strconv.Itoa(offset)
	}
	return strconv.Itoa(dumper.units[offset])
}

// loadedNode is one loaded node as an answer keeps it and the test compares it: Node, a line of its type,
// position and the fields loadTree carries, and beside it each child list and slot it holds. A list that is
// null is absent, [] is an empty one, a null in a list is null, and a slot holding null is absent.
type loadedNode struct {
	Node             string         `json:"node"`
	Children         *[]*loadedNode `json:"children,omitempty"`
	Anchor           *loadedNode    `json:"anchor,omitempty"`
	Tag              *loadedNode    `json:"tag,omitempty"`
	LeadingComments  *[]*loadedNode `json:"leadingComments,omitempty"`
	MiddleComments   *[]*loadedNode `json:"middleComments,omitempty"`
	IndicatorComment *loadedNode    `json:"indicatorComment,omitempty"`
	TrailingComment  *loadedNode    `json:"trailingComment,omitempty"`
	EndComments      *[]*loadedNode `json:"endComments,omitempty"`
}

// list is a child list: nil for null or no such field, else each node.
func (dumper *treeDumper) list(nodes []*unist.Node) *[]*loadedNode {
	if nodes == nil {
		return nil
	}
	written := make([]*loadedNode, len(nodes))
	for index, each := range nodes {
		written[index] = dumper.node(each)
	}
	return &written
}

// node is the node's line, with its lists and slots beside it, in loadTree's order.
func (dumper *treeDumper) node(node *unist.Node) *loadedNode {
	if node == nil {
		return nil
	}
	text := fmt.Sprintf(
		"%s %d:%d@%s-%d:%d@%s",
		node.NodeType,
		node.Position.Start.Line,
		node.Position.Start.Column,
		dumper.unit(node.Position.Start.Offset),
		node.Position.End.Line,
		node.Position.End.Column,
		dumper.unit(node.Position.End.Offset),
	)
	for _, field := range []struct{ name, value string }{
		{"value", node.Value},
		{"chomping", node.Chomping},
		{"name", node.Name},
	} {
		if field.value != "" {
			text += " " + field.name + "=" + strconv.Quote(field.value)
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
	return &loadedNode{
		Node:             text,
		Children:         dumper.list(node.Children),
		Anchor:           dumper.node(node.Anchor),
		Tag:              dumper.node(node.Tag),
		LeadingComments:  dumper.list(node.LeadingComments),
		MiddleComments:   dumper.list(node.MiddleComments),
		IndicatorComment: dumper.node(node.IndicatorComment),
		TrailingComment:  dumper.node(node.TrailingComment),
		EndComments:      dumper.list(node.EndComments),
	}
}

// loadedTree is a loaded tree of text as it is compared, as oracle_testing.Tree writes it: the root's
// loadedNode, every node's line with its type, position and the fields loadTree carries, its lists and slots
// beside it, null told apart from an empty list. Offsets are in UTF-16 units, as upstream recorded them, so a
// recorded tree was written as it came.
func loadedTree(text string, root *unist.Node) string {
	dumper := &treeDumper{text: text, units: unitsOf(text)}
	tree, treeError := oracle_testing.Tree(dumper.node(root))
	if treeError != nil {
		// No loadedNode fails to encode: it holds only strings and nodes.
		return fmt.Sprintf("a tree that does not encode as JSON: %v", treeError)
	}
	return tree
}

// TestTreeOffsetsSliceTheText checks the loaded tree's offsets on astral and multi-byte text, since every
// position the printer slices by is one: its tree, offsets in UTF-16 units, is upstream's, and
// its byte offsets slice each scalar out of the text.
func TestTreeOffsetsSliceTheText(test *testing.T) {
	test.Parallel()
	inputs, entries := loaderInputs(test)
	trees := recordedTrees(test, filepath.Join(yamlUnistParserDirectory, "loader_answers.json"), inputs, entries)
	text := inputs[0].Text
	if text != "é: 🍐\n'中': \"x\"\n" {
		test.Fatalf("loader_inputs.json's first text is %q, not the astral and multi-byte one", text)
	}
	if trees[0].parseFailure != "" || trees[0].difference != "" {
		test.Fatal(trees[0].parseFailure, trees[0].difference)
	}
	var values []string
	var walk func(node *unist.Node)
	walk = func(node *unist.Node) {
		switch node.NodeType {
		case "plain", "quoteSingle", "quoteDouble":
			values = append(values, text[node.Position.Start.Offset:node.Position.End.Offset])
		}
		for _, child := range node.Children {
			if child.Parent != node {
				test.Errorf("%s's parent is not set", child.NodeType)
			}
			walk(child)
		}
	}
	walk(trees[0].root)
	expected := []string{"é", "🍐", "'中'", "\"x\""}
	if strings.Join(values, "|") != strings.Join(expected, "|") {
		test.Errorf("scalars sliced by the loaded positions are %q, want %q", values, expected)
	}
	if !utf8.ValidString(text) {
		test.Fatal("the fixture is not UTF-8")
	}
}
