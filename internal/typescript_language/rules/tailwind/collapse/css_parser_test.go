package tailwind

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The fixture is what the shipped Tailwind 4.3.3 parser built for every stylesheet in the corpus,
// captured by internal/typescript_language/rules/tailwind/tools/generate_css_parser and checked in next to this test.
//
// Measured rather than transcribed, because the two are different claims and the custom-property
// branch is where they part. Reading `css-parser.ts` suggests a `--foo` declaration is normalized
// like any other; asking Tailwind says its value keeps the literal newlines and indentation of
// the source, because that branch slices the input directly instead of routing bytes through the
// whitespace-collapsing buffer. A hand-written expectation set would have encoded the plausible
// version and agreed with Tailwind on every single-line theme entry, which is most of them.

type cssParserCorpus struct {
	TailwindVersion string `json:"tailwindVersion"`
	// ParseExportName records the minified name the parser was found under, so a fixture
	// regenerated against a different Tailwind build is visible in the diff.
	ParseExportName string `json:"parseExportName"`
	// ParseResolvedByIdentity records that the generator located the parser by behavior rather than
	// by name. A false here would mean the corpus was captured from something unverified.
	ParseResolvedByIdentity bool `json:"parseResolvedByIdentity"`

	// The counts the exit criterion asks to be reported, measured by Tailwind over the whole
	// stylesheets in testdata/cssparser_corpus rather than by this port.
	StylesheetCount    int `json:"stylesheetCount"`
	ThemeEntryCount    int `json:"themeEntryCount"`
	UtilityBlockCount  int `json:"utilityBlockCount"`
	CustomVariantCount int `json:"customVariantCount"`

	Cases      []cssParserCase      `json:"cases"`
	ErrorCases []cssParserErrorCase `json:"errorCases"`
}

// cssParserCase is one stylesheet and the tree Tailwind built from it.
type cssParserCase struct {
	Name   string            `json:"name"`
	Source string            `json:"source"`
	Input  string            `json:"input"`
	Nodes  []*cssFixtureNode `json:"nodes"`
}

// cssParserErrorCase is a stylesheet Tailwind rejected. A parser that accepts these is not
// more permissive, it is wrong: any tree it invented is one Tailwind never produces.
//
// Message is null when Tailwind unexpectedly accepted the input, in which case
// UnexpectedlyParsed holds what it built. That combination is a finding about the corpus rather
// than about the port, so the test reports it rather than asserting on it.
type cssParserErrorCase struct {
	Name               string            `json:"name"`
	Source             string            `json:"source"`
	Input              string            `json:"input"`
	Message            *string           `json:"message"`
	UnexpectedlyParsed []*cssFixtureNode `json:"unexpectedlyParsed"`
}

// cssFixtureNode mirrors Tailwind's node shape as JSON, so converting it to a Node is an explicit
// step this test controls rather than something struct tags do invisibly.
type cssFixtureNode struct {
	Kind         string            `json:"kind"`
	Selector     string            `json:"selector"`
	Name         string            `json:"name"`
	Parameters   string            `json:"params"`
	Property     string            `json:"property"`
	Value        *string           `json:"value"`
	ValuePresent bool              `json:"valuePresent"`
	Important    bool              `json:"important"`
	Nodes        []*cssFixtureNode `json:"nodes"`
}

func loadCssParserCorpus(test *testing.T) cssParserCorpus {
	test.Helper()

	path := filepath.Join("testdata", "cssparser_fixtures.json")
	contents, readError := os.ReadFile(path)
	if readError != nil {
		test.Fatalf("read %s: %v", path, readError)
	}

	var corpus cssParserCorpus
	if decodeError := json.Unmarshal(contents, &corpus); decodeError != nil {
		test.Fatalf("parse %s: %v", path, decodeError)
	}
	if len(corpus.Cases) == 0 {
		test.Fatalf("%s holds no cases", path)
	}
	if !corpus.ParseResolvedByIdentity {
		test.Fatalf("%s was captured without resolving parse() by identity", path)
	}
	return corpus
}

// describeNodes renders a tree as indented text, so a mismatch reports the shape that differed
// rather than a pointer address. Values are quoted because the differences that matter here are
// whitespace, and an unquoted diff of two strings that differ by a newline is unreadable.
func describeNodes(nodes []*Node, indent string) string {
	var builder strings.Builder
	for _, node := range nodes {
		builder.WriteString(indent)
		switch node.Kind {
		case KindRule:
			builder.WriteString("rule " + quoteForDiff(node.Selector) + "\n")
		case KindAtRule:
			builder.WriteString(
				"at-rule " + quoteForDiff(node.Name) + " params=" + quoteForDiff(node.Parameters) + "\n",
			)
		case KindDeclaration:
			value := "<absent>"
			if node.ValuePresent {
				value = quoteForDiff(node.Value)
			}
			important := ""
			if node.Important {
				important = " !important"
			}
			builder.WriteString("declaration " + quoteForDiff(node.Property) + " = " + value + important + "\n")
		case KindComment:
			builder.WriteString("comment " + quoteForDiff(node.Value) + "\n")
		default:
			builder.WriteString(string(node.Kind) + "\n")
		}
		if len(node.Nodes) > 0 {
			builder.WriteString(describeNodes(node.Nodes, indent+"  "))
		}
	}
	return builder.String()
}

// quoteForDiff quotes a string so whitespace differences are visible in a failure message.
func quoteForDiff(value string) string {
	quoted := "\""
	for _, character := range value {
		switch character {
		case '\n':
			quoted += "\\n"
		case '\t':
			quoted += "\\t"
		case '\r':
			quoted += "\\r"
		case '"':
			quoted += "\\\""
		default:
			quoted += string(character)
		}
	}
	return quoted + "\""
}

// nodesFromFixture converts Tailwind's serialized tree into the port's Node type.
func nodesFromFixture(fixtures []*cssFixtureNode) []*Node {
	if fixtures == nil {
		return nil
	}
	nodes := make([]*Node, 0, len(fixtures))
	for _, fixture := range fixtures {
		node := &Node{
			Kind:         NodeKind(fixture.Kind),
			Selector:     fixture.Selector,
			Name:         fixture.Name,
			Parameters:   fixture.Parameters,
			Property:     fixture.Property,
			ValuePresent: fixture.ValuePresent,
			Important:    fixture.Important,
			Nodes:        nodesFromFixture(fixture.Nodes),
		}
		if fixture.Value != nil {
			node.Value = *fixture.Value
		}
		nodes = append(nodes, node)
	}
	return nodes
}

// TestParseCssMatchesTailwind is the whole contract: for every stylesheet in the corpus, the tree
// this port builds is the tree Tailwind built.
//
// The count is printed on success rather than only on failure, because a suite that ran six cases
// and a suite that ran ninety are indistinguishable from a green line.
func TestParseCssMatchesTailwind(test *testing.T) {
	test.Parallel()
	corpus := loadCssParserCorpus(test)

	comparedNodes := 0
	var countNodes func(nodes []*Node)
	countNodes = func(nodes []*Node) {
		for _, node := range nodes {
			comparedNodes++
			countNodes(node.Nodes)
		}
	}

	for _, testCase := range corpus.Cases {
		test.Run(testCase.Name, func(test *testing.T) {
			test.Parallel()
			parsed, parseCssError := ParseCss(testCase.Input)
			if parseCssError != nil {
				test.Fatalf("ParseCSS returned %v; Tailwind parsed this input successfully", parseCssError)
			}

			expected := nodesFromFixture(testCase.Nodes)
			got := describeNodes(parsed, "")
			want := describeNodes(expected, "")
			if got != want {
				test.Errorf("tree mismatch for %q\n--- input ---\n%s\n--- got ---\n%s\n--- want (tailwind) ---\n%s",
					testCase.Name, testCase.Input, got, want)
			}
			countNodes(parsed)
		})
	}

	test.Logf(
		"tailwind %s: compared %d stylesheets and %d nodes against Tailwind's parser (found by identity as %s)",
		corpus.TailwindVersion, len(corpus.Cases), comparedNodes, corpus.ParseExportName,
	)
}

// TestParseCssRejectsWhatTailwindRejects pins the error behaviour.
//
// A parser that quietly accepts malformed input is the failure mode that hides: it builds a
// plausible tree from a stylesheet Tailwind refuses, and every reading taken from that tree is
// invented. Only the fact of rejection is asserted, not the message text, because the messages
// carry a source location upstream that this port deliberately does not reproduce.
func TestParseCssRejectsWhatTailwindRejects(test *testing.T) {
	test.Parallel()
	corpus := loadCssParserCorpus(test)

	rejected := 0
	for _, testCase := range corpus.ErrorCases {
		// Not parallel: its subtests add to totals the test checks after them, and a parallel subtest would run
		// only after the test had returned, so the check would pass on nothing.
		test.Run(testCase.Name, func(test *testing.T) {
			if testCase.Message == nil {
				test.Skipf("Tailwind accepted this input, so it pins nothing about rejection")
			}

			_, parseCssError := ParseCss(testCase.Input)
			if parseCssError == nil {
				test.Fatalf("ParseCSS accepted %q; Tailwind rejected it with %q", testCase.Input, *testCase.Message)
			}

			var syntaxError *CssSyntaxError
			if !errors.As(parseCssError, &syntaxError) {
				test.Fatalf("ParseCSS returned %T, want *CSSSyntaxError", parseCssError)
			}
			rejected++
		})
	}

	test.Logf("rejected %d malformed stylesheets that Tailwind also rejects", rejected)
}

// TestParseCssCustomPropertyWhitespaceIsRaw states, on its own, the behaviour this component exists
// to get right.
//
// It is covered by the corpus above, but a mismatch there reads as one of ninety trees differing.
// Here it reads as what it is: a custom property's value is sliced from the source and keeps its
// interior whitespace, while an ordinary declaration's value is collapsed. A port that treats
// `--foo` as an ordinary declaration passes every other test in this file.
func TestParseCssCustomPropertyWhitespaceIsRaw(test *testing.T) {
	test.Parallel()
	input := ":root {\n  --font-sans:\n        var(--f), -apple-system,\n        sans-serif;\n  font-family:\n        var(--f),\n        sans-serif;\n}"

	nodes, parseCssError := ParseCss(input)
	if parseCssError != nil {
		test.Fatalf("ParseCSS: %v", parseCssError)
	}
	if len(nodes) != 1 || len(nodes[0].Nodes) != 2 {
		test.Fatalf("expected one rule holding two declarations, got:\n%s", describeNodes(nodes, ""))
	}

	custom, ordinary := nodes[0].Nodes[0], nodes[0].Nodes[1]

	// The custom property keeps the newline and the indentation that followed it.
	if !strings.Contains(custom.Value, "\n        sans-serif") {
		test.Errorf("custom property value lost its raw whitespace: %s", quoteForDiff(custom.Value))
	}

	// The ordinary declaration does not, which is what makes the difference above load-bearing
	// rather than incidental.
	if strings.Contains(ordinary.Value, "\n") {
		test.Errorf(
			"ordinary declaration value kept a newline it should have collapsed: %s",
			quoteForDiff(ordinary.Value),
		)
	}
}

// TestParseCssReadsWholeStylesheets states the exit criterion as a test: the port reproduces what
// Tailwind sees across a project's theme and its whole @import graph, here the made-up product
// whose stylesheets are written in testdata/cssparser_corpus.
//
// The counts are Tailwind's, recorded at generation time, and are recomputed here from this
// port's own trees. Asserting they agree is what makes "it parsed without erroring" mean something.
// They are also pinned to what the corpus holds (four files: 65 @theme entries in tokens.css and
// 4 in motion.css, 10 @utility blocks in utilities.css and 4 in motion.css, 2 @custom-variant
// rules in app.css), because a fixture regenerated without `-stylesheets` records zeros, and zeros
// agree with an empty walk.
func TestParseCssReadsWholeStylesheets(test *testing.T) {
	test.Parallel()
	corpus := loadCssParserCorpus(test)

	const corpusStylesheets = 4
	const corpusThemeEntries = 69
	const corpusUtilityBlocks = 14
	const corpusCustomVariants = 2
	if corpus.StylesheetCount != corpusStylesheets || corpus.ThemeEntryCount != corpusThemeEntries ||
		corpus.UtilityBlockCount != corpusUtilityBlocks || corpus.CustomVariantCount != corpusCustomVariants {
		test.Errorf(
			"fixture records %d stylesheets, %d @theme entries, %d @utility blocks, %d @custom-variant rules; "+
				"the corpus holds %d, %d, %d, %d",
			corpus.StylesheetCount, corpus.ThemeEntryCount, corpus.UtilityBlockCount, corpus.CustomVariantCount,
			corpusStylesheets, corpusThemeEntries, corpusUtilityBlocks, corpusCustomVariants,
		)
	}

	stylesheets, themeEntries, utilityBlocks, customVariants := 0, 0, 0, 0

	for _, testCase := range corpus.Cases {
		if testCase.Source != "stylesheet" {
			continue
		}
		stylesheets++

		// The fixture carries its own copy of each input; reading the file as well keeps an edit to
		// a corpus stylesheet from passing against a tree captured before the edit.
		path := filepath.Join("testdata", testCase.Name)
		onDisk, readError := os.ReadFile(path)
		if readError != nil {
			test.Fatalf("read %s: %v", path, readError)
		}
		if string(onDisk) != testCase.Input {
			test.Errorf("%s differs from the input the fixture recorded; regenerate the fixture", path)
		}

		nodes, parseCssError := ParseCss(testCase.Input)
		if parseCssError != nil {
			test.Fatalf("ParseCSS(%s): %v", testCase.Name, parseCssError)
		}

		Walk(nodes, func(node *Node) WalkAction {
			if node.Kind != KindAtRule {
				return WalkContinue
			}
			switch node.Name {
			case "@theme":
				for _, child := range node.Nodes {
					if child.Kind == KindDeclaration && strings.HasPrefix(child.Property, "--") {
						themeEntries++
					}
				}
			case "@utility":
				utilityBlocks++
			case "@custom-variant":
				customVariants++
			}
			return WalkContinue
		})
	}

	if stylesheets != corpus.StylesheetCount {
		test.Errorf("read %d stylesheets, corpus holds %d", stylesheets, corpus.StylesheetCount)
	}
	if themeEntries != corpus.ThemeEntryCount {
		test.Errorf("found %d @theme entries, Tailwind found %d", themeEntries, corpus.ThemeEntryCount)
	}
	if utilityBlocks != corpus.UtilityBlockCount {
		test.Errorf("found %d @utility blocks, Tailwind found %d", utilityBlocks, corpus.UtilityBlockCount)
	}
	if customVariants != corpus.CustomVariantCount {
		test.Errorf("found %d @custom-variant rules, Tailwind found %d", customVariants, corpus.CustomVariantCount)
	}

	test.Logf(
		"across %d whole stylesheets: %d @theme entries, %d @utility blocks, %d @custom-variant rules, each matching Tailwind",
		stylesheets, themeEntries, utilityBlocks, customVariants,
	)
}
