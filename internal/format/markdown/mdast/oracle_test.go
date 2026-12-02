package mdast

import (
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/format/oracle_testing"
)

// The tree oracle: the fork's markdown bundle's own parser, the exact code the format oracle ran. Every node of
// the Go tree must carry the same type, the same fields with the same values (null distinct from absent), and
// the same positions, the Go tree's offsets converted from bytes to UTF-16.
//
// The trees were recorded (see oracle_testing) as the JSON text upstream's parser gave:
// prettierPlugins.markdown.parsers.markdown.parse on the text, serialized by JSON.stringify with every `data`
// key (hast hints for HTML output) dropped. The golden keeps that tree as oracle_testing.Tree writes it, on one
// line, with a front matter node's own start and end dropped first, parser bookkeeping its position restates;
// the Go tree is described in the same shape and written alike, and a failure shows both indented.

type treeOracle struct {
	golden *oracle_testing.Golden
}

// newTreeOracle answers from the test's golden.
func newTreeOracle(test *testing.T) *treeOracle {
	test.Helper()
	return &treeOracle{golden: oracle_testing.Open(test, test.Name())}
}

// treeValue is one value of the port's tree as JSON carries it: an object, a list, a string, a number or a
// boolean, and null as a nil treeValue. Sealed by isTreeValue, so a type switch over it sees every kind.
type treeValue interface{ isTreeValue() }

type (
	treeObject  map[string]treeValue
	treeList    []treeValue
	treeString  string
	treeNumber  float64
	treeBoolean bool
)

func (treeObject) isTreeValue()  {}
func (treeList) isTreeValue()    {}
func (treeString) isTreeValue()  {}
func (treeNumber) isTreeValue()  {}
func (treeBoolean) isTreeValue() {}

// convertOffsets rewrites every position offset in the port's tree through offsets, from bytes to UTF-16 units.
//
// Mutates: tree its offsets are rewritten in place, so the comparison reads the same tree in UTF-16.
func convertOffsets(tree treeValue, offsets []int) {
	switch typed := tree.(type) {
	case treeObject:
		for key, value := range typed {
			if key == "offset" {
				if number, isNumber := value.(treeNumber); isNumber {
					typed[key] = treeNumber(offsets[int(number)])
				}
				continue
			}
			convertOffsets(value, offsets)
		}
	case treeList:
		for _, value := range typed {
			convertOffsets(value, offsets)
		}
	case treeString, treeNumber, treeBoolean:
		// A string, a number or a boolean holds no offset to convert, and null is a nil treeValue no case reaches.
	}
}

// describe renders a Go node with exactly the keys upstream's node of that type has. A null is a nil
// treeValue, which json.Marshal writes as null.
func describe(node *Node) treeObject {
	description := treeObject{"type": treeString(node.NodeType)}
	if node.Position != nil {
		description["position"] = treeObject{
			"start": describePoint(node.Position.Start),
			"end":   describePoint(node.Position.End),
		}
	}
	if node.IsParent {
		children := make(treeList, len(node.Children))
		for index, child := range node.Children {
			children[index] = describe(child)
		}
		description["children"] = children
	}
	if node.IsLiteral {
		if node.ValueNull {
			description["value"] = nil
		} else {
			description["value"] = treeString(node.Value)
		}
	}
	optional := func(key string, value *string) {
		if value == nil {
			description[key] = nil
		} else {
			description[key] = treeString(*value)
		}
	}
	switch node.NodeType {
	case "heading":
		description["depth"] = treeNumber(node.Depth)
	case "code":
		optional("lang", node.Lang)
		optional("meta", node.Meta)
	case "math":
		optional("meta", node.Meta)
	case "definition":
		description["identifier"] = treeString(node.Identifier)
		optional("label", node.Label)
		optional("title", node.Title)
		description["url"] = treeString(node.Url)
	case "link":
		optional("title", node.Title)
		description["url"] = treeString(node.Url)
	case "image":
		optional("title", node.Title)
		description["url"] = treeString(node.Url)
		optional("alt", node.Alt)
	case "linkReference":
		description["identifier"] = treeString(node.Identifier)
		optional("label", node.Label)
		description["referenceType"] = treeString(node.ReferenceType)
	case "imageReference":
		optional("alt", node.Alt)
		description["identifier"] = treeString(node.Identifier)
		optional("label", node.Label)
		description["referenceType"] = treeString(node.ReferenceType)
	case "list":
		description["ordered"] = treeBoolean(node.Ordered)
		if node.Start == nil {
			description["start"] = nil
		} else {
			description["start"] = treeNumber(*node.Start)
		}
		description["spread"] = treeBoolean(node.Spread)
	case "listItem":
		description["spread"] = treeBoolean(node.Spread)
		if node.Checked == nil {
			description["checked"] = nil
		} else {
			description["checked"] = treeBoolean(*node.Checked)
		}
	case "footnoteReference", "footnoteDefinition":
		description["identifier"] = treeString(node.Identifier)
		optional("label", node.Label)
	case "table":
		align := make(treeList, len(node.Align))
		for index, value := range node.Align {
			if value != "" {
				align[index] = treeString(value)
			}
		}
		description["align"] = align
	case "frontMatter":
		frontMatter := node.FrontMatter
		description["language"] = treeString(frontMatter.Language)
		optional("explicitLanguage", frontMatter.ExplicitLanguage)
		description["value"] = treeString(frontMatter.Value)
		description["startDelimiter"] = treeString(frontMatter.StartDelimiter)
		description["endDelimiter"] = treeString(frontMatter.EndDelimiter)
		description["raw"] = treeString(frontMatter.Raw)
	}
	return description
}

func describePoint(point Point) treeObject {
	return treeObject{
		"line":   treeNumber(point.Line),
		"column": treeNumber(point.Column),
		"offset": treeNumber(point.Offset),
	}
}

// answer is upstream's recorded tree for text.
func (oracle *treeOracle) answer(text string) oracle_testing.Answer {
	return oracle.golden.Answer(oracle_testing.Key("tree", text))
}

// serializeTree is the port's tree for text as the golden keeps upstream's: described, its offsets converted
// from bytes to UTF-16 units, and written by oracle_testing.Tree.
func serializeTree(text string) (string, error) {
	root, parseMarkdownError := ParseMarkdown(text, nil)
	if parseMarkdownError != nil {
		return "", parseMarkdownError
	}
	description := describe(root)
	convertOffsets(description, utf16Offsets(text))
	return oracle_testing.Tree(description)
}

// utf16Offsets maps every byte offset of text, and its end, to its UTF-16 index; a byte inside a character
// maps to that character's.
func utf16Offsets(text string) []int {
	offsets := make([]int, len(text)+1)
	unit := 0
	for position := 0; position < len(text); {
		// A byte that is not UTF-8 decodes as U+FFFD, one unit wide, as byteOffsets counts it.
		character, size := utf8.DecodeRuneInString(text[position:])
		for index := position; index < position+size; index++ {
			offsets[index] = unit
		}
		unit += len(utf16.Encode([]rune{character}))
		position += size
	}
	offsets[len(text)] = unit
	return offsets
}

// compareTree is upstream's answer beside the port's tree for text when the two differ, or "".
func compareTree(oracle *treeOracle, text string) string {
	answer := oracle.answer(text)
	if answer.Refused() {
		return "upstream failed: " + answer.String()
	}
	serialized, serializeError := serializeTree(text)
	if serializeError != nil {
		return "the port failed: " + serializeError.Error()
	}
	if !answer.IsTree(serialized) {
		return answer.AgainstTree(serialized)
	}
	return ""
}

// treeFixtures were cut from ten to five by 32 mutants planted in this package (#zs1tjbq): for each mutant they
// caught, two fixtures that catch it where all ten had two, plus the empty document as the plain case. Only they
// hold an astral character inside front matter, which blanking must turn into two spaces.
var treeFixtures = []string{
	"",
	"---\nt: é😀\n---\n\nbody é😀 x",
	"+++\na = 1\n+++\n",
	"é😀 a\n\nb",
	"a  \nb\\\nc",
}

func TestTreesMatchUpstream(test *testing.T) {
	test.Parallel()
	oracle := newTreeOracle(test)
	for _, text := range treeFixtures {
		if difference := compareTree(oracle, text); difference != "" {
			test.Errorf("%q: %s", text, difference)
		}
	}
}

// TestTreeOracleCanFail: the comparison must see a wrong node and a wrong offset, and agree with the right tree.
func TestTreeOracleCanFail(test *testing.T) {
	test.Parallel()
	oracle := newTreeOracle(test)
	expected := oracle.answer("*a*")
	if expected.Refused() {
		test.Fatalf("upstream failed: %v", expected)
	}
	strong, strongError := serializeTree("**a**")
	if strongError != nil {
		test.Fatal(strongError)
	}
	if expected.IsTree(strong) {
		test.Fatal("no difference found between the trees of *a* and **a**")
	}
	if difference := compareTree(oracle, "*a*"); difference != "" {
		test.Fatalf("the tree of *a* differs from its own: %s", difference)
	}
}

// documentsDirectory is the markdown package's documents (see its documents_test.go): whole files built around
// tables, nested lists and embedded code, the constructs the corpus harness reported most.
var documentsDirectory = filepath.Join("..", "testdata", "documents")

// treeDocuments are the documents whose trees are compared, five of the six (#zs1tjbq). Of 32 mutants planted in
// this package, each of these five is the only document that catches at least one: embeds.md a fence's info read
// as its meta, mixed.md TOML front matter, nested_lists.md a task's check and its paragraph's start, prose.md
// references, footnotes, entities, autolinks, math and wiki links, tables.md an escaped pipe in code and an
// astral character's offsets. cjk.md left: every mutant it caught, two of the others catch. The five are still
// past 50 KB, and the size is the point: each tree carries every node's start and end, which is what this
// compares, and the trees can never be recorded again.
var treeDocuments = []string{"embeds.md", "mixed.md", "nested_lists.md", "prose.md", "tables.md"}

// TestDocumentTreesMatchUpstream compares the tree of each of treeDocuments with upstream's recorded tree. It
// replaces TestCorpusTreesMatchUpstream, which walked whatever directory a variable named with the live oracle;
// these documents are in the repository, so every default run checks them.
func TestDocumentTreesMatchUpstream(test *testing.T) {
	test.Parallel()
	oracle := newTreeOracle(test)
	for _, name := range treeDocuments {
		contents, readError := os.ReadFile(filepath.Join(documentsDirectory, name))
		if readError != nil {
			test.Fatal(readError)
		}
		if difference := compareTree(oracle, string(contents)); difference != "" {
			test.Errorf("%s: %s", name, difference)
		}
	}
}
