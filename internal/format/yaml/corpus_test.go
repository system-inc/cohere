package yaml

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/doc"
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/markdown/mdast"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
	"github.com/system-inc/cohere/internal/format/printing"
	"github.com/system-inc/cohere/internal/format/yaml/unist"
	"github.com/system-inc/cohere/internal/testing/format_testing"
	"github.com/system-inc/cohere/internal/testing/recorded"
)

// formatParsed prints a parsed input the way Prettier's core wraps the printer: the byte order mark comes
// back on the output.
func formatParsed(
	fileName string,
	tree parsed,
	text string,
	hasByteOrderMark bool,
	options format_options.Options,
	proseWrap string,
	textToDoc printing.TextToDoc,
) (string, error) {
	if tree.parseFailure != "" {
		return "", fmt.Errorf("the parser failed: %s", tree.parseFailure)
	}
	if tree.difference != "" {
		return "", errors.New("the Go parser's tree is not yaml-unist-parser's, so there is no tree to load")
	}
	formatted, printFileError := printFile(fileName, tree.root, text, options, proseWrap, textToDoc, 0)
	if printFileError != nil {
		return "", printFileError
	}
	if hasByteOrderMark {
		formatted = "\ufeff" + formatted
	}
	return formatted, nil
}

// embedFrontMatter embeds the port's doc for a front matter value the way markdown's front matter embed
// does (src/main/front-matter/embed.js): the value printed as front matter through textToDoc, which strips
// the trailing hardline, between the delimiters. The doc is the Go parser's tree printed (FormatFrontMatterDoc)
// when fullStack, else the loaded tree's, each keeping every quoted value's quote as written (#ztfxyw0).
func embedFrontMatter(
	frontMatter *mdast.FrontMatter,
	value string,
	tree parsed,
	fullStack bool,
	options format_options.Options,
) (string, error) {
	var embedded doc.Doc
	var formatError error
	if fullStack {
		embedded, formatError = FormatFrontMatterDoc(value, options, nil)
	} else {
		if tree.parseFailure != "" {
			return "", fmt.Errorf("the parser failed: %s", tree.parseFailure)
		}
		if tree.difference != "" {
			return "", errors.New("the Go parser's tree is not yaml-unist-parser's, so there is no tree to load")
		}
		embedded, formatError = printDocFile("", tree.root, value, options, "preserve", true, nil, 0)
	}
	if formatError != nil {
		return "", formatError
	}
	explicitLanguage := ""
	if frontMatter.ExplicitLanguage != nil {
		explicitLanguage = *frontMatter.ExplicitLanguage
	}
	printed := doc.Print(doc.MarkAsRoot(doc.Concat{
		doc.Text(frontMatter.StartDelimiter),
		doc.Text(explicitLanguage),
		doc.Hardline,
		doc.StripTrailingHardline(embedded),
		doc.Hardline,
		doc.Text(frontMatter.EndDelimiter),
	}), doc.Options{
		PrintWidth: options.PrintWidth,
		TabWidth:   options.TabWidth,
		UseTabs:    options.UseTabs,
	})
	// The markdown printer follows the front matter with a newline whatever comes after it.
	return printed + "\n", nil
}

// corpusFilesKeptByTheFork are the corpus's yaml files whose fork answer keeps a node as written after a
// prettier-ignore, which cohere reads as an ordinary comment and so formats (#ft27ahs): each is compared, both
// ways, with the fork's answer with the nodes named here put as ours prints them
// (oracle_testing.Answer.WithKeptNodesFormatted), and everything else must match it byte for byte.
var corpusFilesKeptByTheFork = map[string][]oracle_testing.KeptNode{
	"yaml/comment/flow-sequence-mapping.yml": {
		{
			Kept: "[\n        check-format, check-lint,\n        check-spelling,\n        # coverage,\n" +
				"        # install-and-run-from-git,\n      ]",
			Formatted: "[\n        check-format,\n        check-lint,\n        check-spelling,\n        # coverage,\n" +
				"        # install-and-run-from-git,\n    ]",
		},
		{
			Kept: "{\n        a: check-format, b: check-lint,\n        c: check-spelling,\n        # d: coverage,\n" +
				"        # e: install-and-run-from-git,\n      }",
			Formatted: "{\n        a: check-format,\n        b: check-lint,\n        c: check-spelling,\n" +
				"        # d: coverage,\n        # e: install-and-run-from-git,\n    }",
		},
	},
}

// frontMatterQuotesKept names the corpus's markdown files whose front matter ours prints apart from the fork's
// recorded answer on purpose (#ztfxyw0): ours keeps every quoted value in the quote it was written with, where
// Prettier picks the quote from singleQuote and the content. A listed file is held to differing only there
// (frontMatterQuotesKeptProblem). One that prints as the fork's answer, or is not in the corpus, fails as stale; an
// unlisted file that differs fails as any difference does.
var frontMatterQuotesKept = map[string]bool{
	// title: "ABC 漢字 🇯🇵" is double-quoted, which Prettier turns single under the standard singleQuote.
	"markdown/front-matter/unicode.md": true,
}

// frontMatterQuotesKeptProblem says how ours differs from the fork's answer other than by keeping quotes, or "" when
// it differs only there: the text around the front matter block is the fork's, every quoted value of ours is the
// source's byte for byte, its quote characters and all, each holds the value the fork's holds, and the fork's block
// with each of its quoted values swapped for ours is ours. source is the front matter value as written; forks and
// ours are printed text that opens with the front matter block.
func frontMatterQuotesKeptProblem(source string, forks string, ours string) string {
	forksOpening, forksBlock, forksClosing, forksCut := cutFrontMatterBlock(forks)
	oursOpening, oursBlock, oursClosing, oursCut := cutFrontMatterBlock(ours)
	if !forksCut || !oursCut {
		return "a front matter block was not found in both the fork's text and ours"
	}
	if forksOpening != oursOpening || forksClosing != oursClosing {
		return "ours differs from the fork's outside the front matter block"
	}
	sourceQuoted, sourceProblem := quotedScalars(source)
	forksQuoted, forksProblem := quotedScalars(forksBlock)
	oursQuoted, oursProblem := quotedScalars(oursBlock)
	for _, problem := range []string{sourceProblem, forksProblem, oursProblem} {
		if problem != "" {
			return problem
		}
	}
	if len(oursQuoted) != len(sourceQuoted) || len(oursQuoted) != len(forksQuoted) {
		return fmt.Sprintf("the source holds %d quoted values, the fork's block %d and ours %d",
			len(sourceQuoted), len(forksQuoted), len(oursQuoted))
	}
	swapped := forksBlock
	for index := len(forksQuoted) - 1; index >= 0; index-- {
		sourceText := source[sourceQuoted[index].Position.Start.Offset:sourceQuoted[index].Position.End.Offset]
		oursText := oursBlock[oursQuoted[index].Position.Start.Offset:oursQuoted[index].Position.End.Offset]
		if oursText != sourceText {
			return fmt.Sprintf("ours prints the quoted value %s, which the source wrote %s", oursText, sourceText)
		}
		if oursQuoted[index].Value != forksQuoted[index].Value {
			return fmt.Sprintf("ours holds the value %q, where the fork's holds %q", oursQuoted[index].Value,
				forksQuoted[index].Value)
		}
		swapped = swapped[:forksQuoted[index].Position.Start.Offset] + oursText +
			swapped[forksQuoted[index].Position.End.Offset:]
	}
	if swapped != oursBlock {
		return "ours differs from the fork's inside the front matter block other than in its quoted values"
	}
	return ""
}

// cutFrontMatterBlock cuts text that opens with a front matter block into the opening delimiter's line, the block
// between the delimiters, and the rest from the end delimiter's line on ("---", or "..." as pandoc allows).
func cutFrontMatterBlock(text string) (opening string, block string, closing string, cut bool) {
	openingLine, rest, found := strings.Cut(text, "\n")
	if !found || !strings.HasPrefix(openingLine, "---") {
		return "", "", "", false
	}
	for offset := 0; offset <= len(rest); {
		line, _, _ := strings.Cut(rest[offset:], "\n")
		if line == "---" || line == "..." {
			return openingLine + "\n", rest[:offset], rest[offset:], true
		}
		offset += len(line) + 1
	}
	return "", "", "", false
}

// quotedScalars parses text as yaml and returns its quoted scalars in document order, or why it could not.
func quotedScalars(text string) ([]*unist.Node, string) {
	root, parseError := parse(text, nil)
	if parseError != nil {
		return nil, fmt.Sprintf("%q does not parse: %v", text, parseError)
	}
	var quoted []*unist.Node
	var walk func(node *unist.Node)
	walk = func(node *unist.Node) {
		if node.NodeType == "quoteDouble" || node.NodeType == "quoteSingle" {
			quoted = append(quoted, node)
		}
		for _, child := range node.Children {
			// An item, key or value with no content holds nil in its place, as upstream's holds null.
			if child != nil {
				walk(child)
			}
		}
	}
	walk(root)
	return quoted, ""
}

// TestCorpusFormatMatchesOracle is the printer's acceptance test over the corpus: Prettier's own YAML
// format fixtures but its spec examples, which the yaml-test-suite holds, and the YAML front matter of its
// markdown fixtures, recorded from the fork under testdata/prettier_tests. Each is formatted under the
// default options, as a repository with no config of its own is, by the port two ways: the full stack
// (Format: the Go parser and the printer, from the text) and the printer alone on the tree
// yaml-unist-parser built (the tree loader: the Go parser's tree, loaded as the recording carried one, once
// its dump is the one recorded for upstream's). Both are compared with what the
// embedded Prettier printed, recorded in a golden (see oracle_testing). A front matter value is embedded
// as markdown's front matter embed does and compared with the front matter block of Prettier's markdown
// output: the golden keeps that block alone, the output's first line through the first later line that is
// the end delimiter ("---", or "..." as pandoc allows), cut from the output before it was kept, since the port
// prints only the block. Where Prettier fails, both parsers must refuse the
// file too. The front matter in frontMatterQuotesKept differs from the fork's answer only in keeping its quotes as
// written (#ztfxyw0).
//
// The deleted test measured the corpora under COHERE_YAML_CORPUS, other repositories, and only logged
// its tallies; this one reads only this repository, and every difference fails it.
func TestCorpusFormatMatchesOracle(test *testing.T) {
	test.Parallel()
	options := format_testing.StandardForPrinterTests()
	formatter := oracle_testing.Open(test, test.Name()).Formatter(options)
	compared, oracleFailures, syntaxErrors, failures := 0, 0, 0, 0
	fail := func(format string, arguments ...any) {
		failures++
		test.Errorf(format, arguments...)
	}
	compare := func(label string, name string, expected oracle_testing.Answer, actual string, actualError error) {
		switch {
		case actualError != nil:
			fail("%s, %s: %v", label, name, actualError)
		case !expected.Is(actual):
			fail("%s, %s: %s", label, name, expected.Against(actual))
		}
	}
	// compareFrontMatter is compare for front matter, whose listed files differ from the fork's answer by keeping
	// their quotes as written (#ztfxyw0).
	quotesKeptSeen := map[string]bool{}
	compareFrontMatter := func(
		label string,
		each frontMatterFile,
		expected oracle_testing.Answer,
		actual string,
		actualError error,
	) {
		name := each.file.Name
		if !frontMatterQuotesKept[name] || actualError != nil {
			compare(label, name, expected, actual, actualError)
			return
		}
		quotesKeptSeen[name] = true
		switch {
		case expected.Is(actual):
			fail("%s, %s: listed in frontMatterQuotesKept but prints as the fork's answer, so the listing is stale",
				label, name)
		case expected.Output == nil:
			fail("%s, %s: %s", label, name, expected.Against(actual))
		default:
			if problem := frontMatterQuotesKeptProblem(each.value, *expected.Output, actual); problem != "" {
				fail("%s, %s: %s: %s", label, name, problem, expected.Against(actual))
			}
		}
	}

	// The YAML files, both halves of the inputs answered by the one answers file.
	halves, partsError := recorded.Parts(corpusDirectory, "yaml_inputs_")
	if partsError != nil {
		test.Fatal(partsError)
	}
	inputs, entries := readInputs(test, halves...)
	corpusAnswers := filepath.Join(yamlUnistParserDirectory, "corpus_answers.json")
	corpusTrees := recordedTrees(test, corpusAnswers, inputs, entries)
	for index, input := range inputs {
		expected := formatter.Format(input.Name, input.Text)
		fullStack, fullStackError := formatFullStack(input.Name, input.Text, options, "preserve", nil)
		if expected.Refused() {
			// Prettier cannot format it; both parsers must refuse it too.
			oracleFailures++
			if corpusTrees[index].parseFailure == "" {
				fail("%s: the oracle failed (%v) but yaml-unist-parser did not", input.Name, expected)
			}
			if fullStackError == nil || !printing.IsSyntax(fullStackError) {
				fail(
					"%s: the oracle failed (%v) but Format gave %q, %v",
					input.Name,
					expected,
					fullStack,
					fullStackError,
				)
			}
			continue
		}
		compared++
		if keptNodes, isKept := corpusFilesKeptByTheFork[input.Name]; isKept {
			var keptError error
			if expected, keptError = expected.WithKeptNodesFormatted(keptNodes); keptError != nil {
				fail("%s: %v", input.Name, keptError)
				continue
			}
		}
		compare("yaml files, full stack", input.Name, expected, fullStack, fullStackError)
		// The corpus's texts are normalized already, so there is no byte order mark to restore.
		loaded, loadedError := formatParsed(input.Name, corpusTrees[index], input.Text, false, options, "preserve", nil)
		compare("yaml files, tree loader", input.Name, expected, loaded, loadedError)
	}

	// The front matter of the markdown files, each value's tree from the loader's recording.
	// Each value's tree is matched by its digest (loaderInputs), so mdast reads the value Prettier's front
	// matter parser read, or the embed is fed another text and the match fails.
	loaderTexts, loaderEntries := loaderInputs(test)
	trees := map[string]parsed{}
	loaderAnswers := filepath.Join(yamlUnistParserDirectory, "loader_answers.json")
	for index, tree := range recordedTrees(test, loaderAnswers, loaderTexts, loaderEntries) {
		trees[loaderTexts[index].Name] = tree
	}
	for _, each := range readFrontMatter(test) {
		input, frontMatter := each.file, each.frontMatter
		tree, answered := trees[input.Name+" (front matter)"]
		if !answered {
			test.Fatalf("loader_answers.json has no tree for %s's front matter", input.Name)
		}
		// The Go parser must refuse exactly the values the real one refuses.
		if _, parseError := parse(each.value, nil); (parseError != nil) != (tree.parseFailure != "") {
			fail(
				"front matter, %s: the Go parser disagrees (real: %q, Go: %v)",
				input.Name,
				tree.parseFailure,
				parseError,
			)
		}
		if tree.parseFailure != "" {
			// Prettier prints such front matter as written, since the embed fails; there is no YAML output
			// to compare.
			syntaxErrors++
			continue
		}
		expected := formatter.Format(input.Name, input.Text)
		if expected.Refused() {
			fail("front matter, %s: the oracle failed: %v", input.Name, expected)
			continue
		}
		compared++
		fullStack, fullStackError := embedFrontMatter(frontMatter, each.value, tree, true, options)
		compareFrontMatter("front matter, full stack", each, expected, fullStack, fullStackError)
		loaded, loadedError := embedFrontMatter(frontMatter, each.value, tree, false, options)
		compareFrontMatter("front matter, tree loader", each, expected, loaded, loadedError)
	}
	for name := range frontMatterQuotesKept {
		if !quotesKeptSeen[name] {
			fail("front matter, %s: listed in frontMatterQuotesKept but not compared, so the listing is stale", name)
		}
	}
	test.Logf(
		"%d files and front matters compared two ways: %d differences; %d oracle failures (syntax errors), %d front matters not measured (a YAML syntax error)",
		compared,
		failures,
		oracleFailures,
		syntaxErrors,
	)
}
