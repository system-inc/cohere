package yaml

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/doc"
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/javascript"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
	"github.com/system-inc/cohere/internal/format/printing"
	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// The oracle for what the fork's formatter could not be asked through Options: proseWrap, which
// format_options.Options does not carry and every repository leaves at "preserve", and a file path the
// formatter does not route (.prettierrc). Its answers are the fork bundle's prettier.format on the text at the
// file path with the parser, the proseWrap and the options' printWidth, tabWidth, useTabs, singleQuote,
// bracketSpacing, trailingComma and endOfLine, recorded (see oracle_testing).
type optionsOracle struct {
	golden *oracle_testing.Golden
}

func newOptionsOracle(test *testing.T) *optionsOracle {
	test.Helper()
	return &optionsOracle{golden: oracle_testing.Open(test, test.Name())}
}

func (oracle *optionsOracle) format(
	text string,
	filePath string,
	parser string,
	options format_options.Options,
	proseWrap string,
) oracle_testing.Answer {
	return oracle.golden.Answer(
		oracle_testing.Key("options", text, filePath, parser, fmt.Sprintf("%+v", options), proseWrap),
	)
}

// proseWrapFixtures are the inputs whose words the always and never branches join and split: multi-line
// plain and quoted scalars, folded blocks, trailing backslashes, and long lines at a narrow width.
var proseWrapFixtures = []string{
	"a: b\n  c\n\n  d",
	"a: \"b\n  c\"",
	"a: 'b\n\n  c'",
	"a: \"b \\\n  c\"",
	"a: \"b\\\n  c\"",
	"a: \"b c \\\n  d\\\n  e\"",
	"a: >\n  x\n  y\n\n  z\n",
	"a: >\n  x\n    y\n  z\n",
	"a: >\n  x  \n  y\n",
	"a: >\n   x\n  y\n",
	"a: >-\n  x y  z\n",
	"a: >\n  word word word word word word word word word word word word word word word word word word\n",
	"a: word word word word word word word word word word word word word word word word word word word",
	"a: 'word word word word word word word word word word word word word word word word word word word'",
	"? word word word word word word word word word word word word word word word word\n: b",
	"word word word word word word word: word word word word word word word word word word",
	"a: b c\nd: \"e\n  f\"",
	"- a b\n  c d\n- \"e\n  f\"",
	"a: |\n  x y\n  z\n",
	"a: b  c\n  d",
	"a: \"b\\\n\n  c\"",
	"a: >\n  x\n\n\n  y\n\nb: c",
	"key: 'it''s a long line of single quoted text that wraps'",
	"a: word  word  word  word  word  word  word  word  word  word  word  word  word  word  word",
	"a: 'word  word  word  word  word  word  word  word  word  word  word  word  word  word  word'",
	"a: >\n  word  word  word  word  word  word  word  word  word  word  word  word  word  word\n",
	"a: >\n  \u00a0x\n  y\n",
	"a: >\n  x\u00a0\n  y\n",
	"a: plain\u00a0 b\n  c",
}

// proseWrapUnsettledFixtures are format fixtures whose fork output only a proseWrap other than preserve leaves
// unsettled: under proseWrap never, the trailing lines a `>+` scalar keeps print once more, so each pass adds one.
var proseWrapUnsettledFixtures = []string{
	"a: >+\n  x\n\n",
	"a:\n  - |-\n    x\n  - >+\n    y\n\nb: c",
}

// unsettledProseWrapFixtures are unsettledFixtures and proseWrapUnsettledFixtures, held to the fork's recorded
// second pass as unsettledFixtures are.
var unsettledProseWrapFixtures = func() map[string]bool {
	union := maps.Clone(unsettledFixtures)
	for _, input := range proseWrapUnsettledFixtures {
		union[input] = true
	}
	return union
}()

// TestProseWrapMatchesOracle formats the proseWrap fixtures under always and never, and the format fixtures
// only proseWrap leaves unsettled, so their second pass is held to the fork's. The rest of the format fixtures are
// TestFormatFixturesMatchOracle's alone: run here under always and never, every planted mutant they caught sat in
// printing that preserve shares, which that test catches, and each mutant in the always and never paths was caught
// by the proseWrap fixtures as well (#1mcvp3r).
func TestProseWrapMatchesOracle(test *testing.T) {
	test.Parallel()
	oracle := newOptionsOracle(test)
	forkAgain := &optionsOracle{golden: oracle_testing.Open(test, test.Name()+"SecondPass")}
	inputs := append(append([]string{}, proseWrapFixtures...), proseWrapUnsettledFixtures...)
	failures, compared := 0, 0
	unsettled := map[string]bool{}
	for _, proseWrap := range []string{"always", "never"} {
		for variantIndex, options := range formatVariants[:3] {
			for _, input := range inputs {
				expected := oracle.format(input, "fixture.yaml", "yaml", options, proseWrap)
				if expected.Refused() {
					continue
				}
				compared++
				fullStack, formatFullStackError := formatFullStack("fixture.yaml", input, options, proseWrap, nil)
				if formatFullStackError != nil {
					failures++
					test.Errorf("%s, variant %d, %q: Format: %v", proseWrap, variantIndex, input, formatFullStackError)
				} else if !expected.Is(fullStack) {
					failures++
					test.Errorf("%s, variant %d, %q: Format: %s", proseWrap, variantIndex, input,
						expected.Against(fullStack))
				} else if wrong, unsettledAsListed := secondPass(
					unsettledProseWrapFixtures,
					input,
					fullStack,
					options,
					proseWrap,
					func() oracle_testing.Answer {
						return forkAgain.format(fullStack, "fixture.yaml", "yaml", options, proseWrap)
					},
				); wrong != "" {
					failures++
					test.Errorf("%s, variant %d, %q: %s", proseWrap, variantIndex, input, wrong)
				} else if unsettledAsListed {
					unsettled[input] = true
				}
			}
		}
	}
	requireUnsettled(test, unsettledProseWrapFixtures, inputs, unsettled)
	test.Logf("%d proseWrap comparisons: %d differ", compared, failures)
}

// jsonTextToDoc is the textToDoc the YAML printer embeds JSON through: the JSON printer, javascript.FormatJson,
// held to the oracle's recorded answer for the same text, so the YAML printer lays out the JSON the fork printed.
// The text comes back as a doc with its trailing newline stripped, as textToDoc strips the trailing hardline, and
// a refusal on both sides as the JSON printer's error, after which the core prints the file as YAML.
func jsonTextToDoc(test *testing.T, oracle *optionsOracle, options format_options.Options) printing.TextToDoc {
	return func(text string, parser string) (doc.Doc, error) {
		if parser != "json" {
			test.Errorf("the YAML printer asked for parser %q", parser)
		}
		expected := oracle.format(text, "embedded.json", "json", options, "preserve")
		formatted, formatJsonError := javascript.FormatJson("embedded.json", text, options)
		switch {
		case expected.Refused() && formatJsonError != nil:
			return nil, formatJsonError
		case expected.Refused():
			test.Errorf("%q as JSON: the oracle refused it (%v) and the JSON printer printed %q", text, expected,
				formatted)
			return nil, fmt.Errorf("the oracle refused %q as JSON", text)
		case formatJsonError != nil:
			test.Errorf("%q as JSON: the oracle printed %v and the JSON printer refused: %v", text, expected,
				formatJsonError)
			return nil, formatJsonError
		case !expected.Is(formatted):
			test.Errorf("%q as JSON: %s", text, expected.Against(formatted))
		}
		return doc.Text(strings.TrimSuffix(formatted, "\n")), nil
	}
}

// TestPrettierRcEmbedsJson covers embed.js: a .prettierrc, .stylelintrc or .lintstagedrc that is JSON
// prints as JSON, and one that is YAML falls back to the YAML printer; any other name never embeds.
func TestPrettierRcEmbedsJson(test *testing.T) {
	test.Parallel()
	oracle := newOptionsOracle(test)
	inputs := []string{
		`{"semi":false,"singleQuote":true}`, "{\n  \"a\": [1,2,3]\n}\n", "semi: false\nsingleQuote:   true\n",
		"# c\nsemi: false", "[1,  2]", "{a: 1}", "", "\"a\"",
	}
	fileNames := []string{
		".prettierrc",
		"a/.stylelintrc",
		"a\\.lintstagedrc",
		"prettierrc",
		".prettierrc.yaml",
		"x.yaml",
	}
	for _, options := range formatVariants[:2] {
		textToDoc := jsonTextToDoc(test, oracle, options)
		for _, fileName := range fileNames {
			for _, input := range inputs {
				expected := oracle.format(input, fileName, "yaml", options, "preserve")
				if expected.Refused() {
					if _, fullStackError := formatFullStack(
						fileName,
						input,
						options,
						"preserve",
						textToDoc,
					); !printing.IsSyntax(fullStackError) {
						test.Errorf(
							"%s, %q: the oracle failed (%v) but Format gave %v",
							fileName,
							input,
							expected,
							fullStackError,
						)
					}
					continue
				}
				if fullStack, formatFullStackError := formatFullStack(
					fileName,
					input,
					options,
					"preserve",
					textToDoc,
				); formatFullStackError != nil {
					test.Errorf("%s, %q: Format: %v", fileName, input, formatFullStackError)
				} else if !expected.Is(fullStack) {
					test.Errorf("%s, %q: Format: %s", fileName, input, expected.Against(fullStack))
				}
			}
		}
	}
}

// TestPrettierRcWithoutTextToDocPrintsYaml: with no textToDoc the embed fails, and the core prints the
// file as YAML, as upstream does when the JSON format throws.
func TestPrettierRcWithoutTextToDocPrintsYaml(test *testing.T) {
	test.Parallel()
	text := `{"a":1}`
	actual, printFileError := PrintFile(".prettierrc", parseFixture(test, text), text,
		format_testing.StandardForPrinterTests(), nil)
	if printFileError != nil {
		test.Fatal(printFileError)
	}
	if actual != "{ 'a': 1 }\n" {
		test.Fatalf("got %q", actual)
	}
}

func docString(document doc.Doc) string {
	return doc.Print(document, doc.Options{PrintWidth: 120, TabWidth: 4})
}

func stripTrailingHardline(document doc.Doc) doc.Doc { return doc.StripTrailingHardline(document) }
