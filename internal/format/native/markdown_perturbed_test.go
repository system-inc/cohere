package native

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/markdown/markdown_testing"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// The perturbed markdown documents. Markdown that is already formatted tests preservation far more than
// printing, so each of the markdown package's documents is also rewritten into something Prettier has to
// change, and both are formatted under three option sets, the native printers against the embedded
// Prettier's recorded answers. The documents hold embedded code, so the comparison reaches the embedded
// languages' printers through markdown's embed as well.

type markdownPerturbation struct {
	pattern     *regexp.Regexp
	replacement string
	rows        bool
}

var markdownPerturbations = []markdownPerturbation{
	// Bullets Prettier rewrites to `-`, or alternates by sibling list.
	{pattern: regexp.MustCompile(`(?m)^(\s*)- `), replacement: "$1* "},
	// Ordered lists all numbered one, which Prettier renumbers or keeps by its own rule.
	{pattern: regexp.MustCompile(`(?m)^(\s*)\d+\. `), replacement: "${1}1. "},
	// Strong with underscores, which Prettier prints with asterisks and ours keeps as written (#ztfxyw0).
	{pattern: regexp.MustCompile(`\*\*([^*\s][^*]*[^*\s])\*\*`), replacement: "__${1}__"},
	// Emphasis with asterisks, which Prettier prints with underscores where it may and ours keeps as written.
	{pattern: regexp.MustCompile(`(^|[\s(])_([^_\s][^_]*[^_\s])_([\s).,]|$)`), replacement: "$1*$2*$3"},
	// Table rows with their padding removed, which Prettier realigns.
	{pattern: regexp.MustCompile(`(?m)^\|.*\|$`), rows: true},
	// Closing sequences on headings, which Prettier drops.
	{pattern: regexp.MustCompile(`(?m)^(#{1,6}) (.+)$`), replacement: "$1   $2 $1"},
	// Tilde fences, which Prettier prints with backticks.
	{pattern: regexp.MustCompile("(?m)^```"), replacement: "~~~"},
}

var tableCellPadding = regexp.MustCompile(`[ \t]*\|[ \t]*`)

func perturbMarkdown(text string) string {
	perturbed := text
	for _, perturbation := range markdownPerturbations {
		if perturbation.rows {
			perturbed = perturbation.pattern.ReplaceAllStringFunc(perturbed, func(row string) string {
				return tableCellPadding.ReplaceAllString(row, "|")
			})
			continue
		}
		perturbed = perturbation.pattern.ReplaceAllString(perturbed, perturbation.replacement)
	}
	// Trailing spaces on every third line, which Prettier strips outside hard breaks.
	lines := strings.Split(perturbed, "\n")
	for index := range lines {
		if index%3 == 2 && strings.TrimSpace(lines[index]) != "" {
			lines[index] += " "
		}
	}
	return strings.Join(lines, "\n")
}

// markdownDocumentsDirectory is the markdown package's documents (see its documents_test.go): whole files
// built around tables, nested lists and embedded code.
var markdownDocumentsDirectory = filepath.Join("..", "markdown", "testdata", "documents")

// perturbedRowsKept are the rows TestPerturbedDocumentsMatchOracle compares, each a document, as written or
// perturbed, under one of its option sets: the ones a mutant needs (see the test).
var perturbedRowsKept = map[string]bool{
	"cjk.md as written defaults":        true,
	"cjk.md as written narrow":          true,
	"embeds.md as written narrow":       true,
	"embeds.md perturbed narrow":        true,
	"embeds.md perturbed tabs":          true,
	"nested_lists.md as written narrow": true,
	"nested_lists.md perturbed narrow":  true,
	"tables.md as written narrow":       true,
	"tables.md perturbed narrow":        true,
}

// perturbedRowsKeepingMarkers are the kept rows whose emphasis or strong markers the fork rewrites and ours keeps
// as written (#ztfxyw0): each differs from the fork's answer by markers alone, and keeps the input's (see
// markdown_testing.Compare).
var perturbedRowsKeepingMarkers = map[string]bool{
	"tables.md as written narrow": true,
	"tables.md perturbed narrow":  true,
}

// perturbedRowsKeepingCode are the kept rows whose code ours keeps as written where the fork rewrites it (#jpejr6y):
// the fork formats a fence as its language, and trims the spaces perturbMarkdown ends a code line with. Each holds the
// input's code where the fork's answer holds its own, and matches the answer everywhere else (see
// markdown_testing.Compare).
var perturbedRowsKeepingCode = map[string]bool{
	"embeds.md as written narrow":      true,
	"embeds.md perturbed narrow":       true,
	"embeds.md perturbed tabs":         true,
	"nested_lists.md perturbed narrow": true,
}

// TestPerturbedDocumentsMatchOracle formats the documents, as written and perturbed, with Formatter and
// compares them with the embedded Prettier's recorded answers. It replaces TestPerturbedMarkdownCorpus, which
// perturbed the markdown of whatever repositories a variable named and formatted it with the live oracle. That
// run attributed a miss to a missing printer when markdown matched with the oracle formatting the embeds; the
// documents' embeds are all in languages with a native printer, so every miss here is a miss.
//
// Every document, both ways, under three option sets was 36 rows, and they were cut (#zs1tjbq) to the 9 in
// perturbedRowsKept, the rows that catch mutants planted in native's routing, normalization and embedding and in
// the markdown printer behind it: 40 of them, each a flipped condition, an off-by-one, a dropped case or a wrong
// name or option behind a switch, every one run against every row. The set keeps, for each mutant it caught, two
// rows that catch it where the whole set had two, and its first row, its plainest case, and after the cut every
// mutant fails exactly the tests it failed before. The documents as written are markdown's own
// TestDocumentsMatchOracle's too, where they hold no embed.
func TestPerturbedDocumentsMatchOracle(test *testing.T) {
	test.Parallel()
	paths, globError := filepath.Glob(filepath.Join(markdownDocumentsDirectory, "*.md"))
	if globError != nil {
		test.Fatal(globError)
	}
	if len(paths) < 6 {
		test.Fatalf(
			"%s holds %d documents, fewer than the six it was written with",
			markdownDocumentsDirectory,
			len(paths),
		)
	}
	defaults := format_testing.StandardForPrinterTests()
	narrow := defaults
	narrow.PrintWidth, narrow.TabWidth = 40, 2
	tabs := defaults
	tabs.UseTabs, tabs.SingleQuote = true, !tabs.SingleQuote
	optionSets := []struct {
		name    string
		options format_options.Options
	}{{"defaults", defaults}, {"narrow", narrow}, {"tabs", tabs}}
	// The oracle's answers, recorded (see oracle_testing), so no JavaScript runs here.
	golden := oracle_testing.Open(test, test.Name())
	perturbedAny := false
	for _, path := range paths {
		contents, readError := os.ReadFile(path)
		if readError != nil {
			test.Fatal(readError)
		}
		name := filepath.Base(path)
		perturbed := perturbMarkdown(string(contents))
		perturbedAny = perturbedAny || perturbed != string(contents)
		inputs := []struct{ label, text string }{{"as written", string(contents)}, {"perturbed", perturbed}}
		for _, input := range inputs {
			for _, optionSet := range optionSets {
				row := name + " " + input.label + " " + optionSet.name
				if !perturbedRowsKept[row] {
					continue
				}
				expected := golden.Formatter(optionSet.options).Format(name, input.text)
				if expected.Refused() {
					test.Fatalf("the oracle failed on %s %s: %v", name, input.label, expected)
				}
				actual, formatError := (Formatter{Options: optionSet.options}).Format(name, input.text)
				if formatError != nil {
					test.Errorf("%s %s (%s): %v", name, input.label, optionSet.name, formatError)
					continue
				}
				departures := markdown_testing.Departures{
					KeepsMarkers: perturbedRowsKeepingMarkers[row],
					KeepsCode:    perturbedRowsKeepingCode[row],
				}
				compareError := markdown_testing.Compare(expected, input.text, actual, departures)
				if compareError != nil {
					test.Errorf("%s %s (%s): %v", name, input.label, optionSet.name, compareError)
				}
			}
		}
	}
	// A perturbation that changes nothing compares each document with itself twice.
	if !perturbedAny {
		test.Fatal("perturbMarkdown changed none of the documents")
	}
}
