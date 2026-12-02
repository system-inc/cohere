package selector

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/format/css/postcss"
	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/format/estree"
	"github.com/system-inc/cohere/internal/format/markdown/mdast"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
	"github.com/system-inc/cohere/internal/json_value"
	"github.com/system-inc/cohere/internal/testing/recorded"
	"github.com/system-inc/cohere/internal/text"
)

// libraryDirectory holds the comparisons' inputs and postcss-selector-parser's recorded answers.
var libraryDirectory = filepath.Join("testdata", "postcss_selector_parser")

// vendoredCssDirectory is Prettier's own css fixtures, vendored for the css package's tests.
var vendoredCssDirectory = filepath.Join("..", "testdata", "prettier", "css")

// recorder names the script that records every answer here, for the message that asks for it again.
const recorder = "record-postcss-selector-parser.mjs, attached to #yah3d69"

// selectorInput is one selector to compare: its name, its text, and malformed, which says the library
// refuses it, so a recording that refuses a valid fixture, or accepts a malformed one, fails the test
// rather than quietly agreeing. The random inputs carry no malformed; their test holds them to nothing but
// agreement.
type selectorInput struct {
	Name      string `json:"name"`
	Text      string `json:"text"`
	Malformed bool   `json:"malformed"`
}

// selectorInputs is an inputs file, parse_inputs.json.
type selectorInputs struct {
	About  string          `json:"about"`
	Inputs []selectorInput `json:"inputs"`
}

// selectorAnswer is the library's answer for one input, with what it was recorded for: the input's name,
// and its text where no inputs file holds it (see inlineEntries). Ast is the tree, as oracle_testing.Tree writes
// it with every sourceIndex in bytes, on its answer's one line, and Error the message it refused with. The
// recorder printed sourceIndex in UTF-16; it was converted to the byte offset Parse promises (the start of the
// character the index falls in, the middle of a surrogate pair included, which splitWord can produce, and past
// the end by the same distance), by code written apart from Parse's conversion so that a bug there cannot hide
// here. The answers can never be recorded again, so a mismatch is a regression of ours, and the failure shows
// the library's side beside Go's, so a person sees what moved. They were kept as fingerprints for a while
// (#mjecaaw), and each was written back (#fje72wc) from the answers as recorded, converted again, only where
// its fingerprint was the one kept.
type selectorAnswer struct {
	recorded.RecordedFor
	Ast   json.RawMessage `json:"ast,omitempty"`
	Error string          `json:"error,omitempty"`
}

// vendoredFile is one answer of vendored_answers.json: for a vendored stylesheet, by its path there and its
// digest, the selectors Prettier's parse hands parseSelector with the library's answer for each, as a
// selectorAnswer keeps it (a selector an earlier file already gave is left out), or the reason Prettier's
// parse refuses the file, which no Go code here answers. A selector's text is the only copy of it.
type vendoredFile struct {
	recorded.RecordedFor
	CssError  string `json:"cssError,omitempty"`
	Selectors []struct {
		Text  string          `json:"text"`
		Ast   json.RawMessage `json:"ast,omitempty"`
		Error string          `json:"error,omitempty"`
	} `json:"selectors,omitempty"`
}

// readSelectorAnswers reads the answers file at path and returns its answers paired with entries, entry by
// entry, and the answers' source. An entry with no answer, or one recorded for another text or digest, fails
// the test, showing Go's answer for each of inputs no answer is recorded under the name of (none for the
// vendored files, whose selectors only the recorder finds).
func readSelectorAnswers[Answer interface{ Entry() recorded.Entry }](
	test *testing.T,
	path string,
	inputs []selectorInput,
	entries []recorded.Entry,
) ([]Answer, string) {
	test.Helper()
	file, readAnswersError := recorded.ReadJson[recorded.Answers[Answer]](path)
	if readAnswersError != nil {
		test.Fatal(readAnswersError)
	}
	answerEntries := make([]recorded.Entry, len(file.Answers))
	for index, answer := range file.Answers {
		answerEntries[index] = answer.Entry()
	}
	indexes, matchError := recorded.Match(entries, answerEntries)
	if matchError != nil {
		test.Fatalf(
			"%s: %v: record them again with %s%s",
			path,
			matchError,
			recorder,
			oursUnanswered(inputs, answerEntries),
		)
	}
	paired := make([]Answer, len(indexes))
	for position, index := range indexes {
		paired[position] = file.Answers[index]
	}
	return paired, file.Source + ", recorded " + file.Recorded
}

// oursUnanswered is Go's answer for each of inputs no answer is recorded under the name of, so the red for an
// answer deleted, or an input added, shows our side whole beside the answer that is not there.
func oursUnanswered(inputs []selectorInput, answerEntries []recorded.Entry) string {
	answered := make(map[string]bool, len(answerEntries))
	for _, entry := range answerEntries {
		answered[entry.Name] = true
	}
	var account strings.Builder
	for _, input := range inputs {
		if answered[input.Name] {
			continue
		}
		got, dumpSelectorError := dumpSelector(input.Text)
		if dumpSelectorError != nil {
			fmt.Fprintf(&account, "\n%s (%q) has no recorded answer, and Go refuses it: %v", input.Name, input.Text,
				dumpSelectorError)
			continue
		}
		fmt.Fprintf(&account, "\n%s (%q) has no recorded answer, and Go parses it to\n%s", input.Name, input.Text,
			oracle_testing.TreeText(got))
	}
	return account.String()
}

// inlineEntries are parse_inputs.json's inputs as recorded.Match pairs them, by name alone: their answers
// keep no copy of the text, which parse_inputs.json holds, so an edited input reads as a difference from
// the answer recorded for the text it had, and is recorded again.
func inlineEntries(inputs []selectorInput) []recorded.Entry {
	entries := make([]recorded.Entry, len(inputs))
	for index, input := range inputs {
		entries[index] = recorded.Entry{Name: input.Name}
	}
	return entries
}

// selectorEntries are inputs as recorded.Match pairs them, by name and text.
func selectorEntries(inputs []selectorInput) []recorded.Entry {
	entries := make([]recorded.Entry, len(inputs))
	for index, input := range inputs {
		entries[index] = recorded.Entry{Name: input.Name, Input: input.Text}
	}
	return entries
}

// compareSelector parses text and compares it with the library's answer, its tree, wantAst, or its refusal,
// wantError: Go's tree, as oracle_testing.TreeText writes it, must be the library's, so the same tree, property
// for property with sourceIndex in bytes, or Go's message the library's, so the same refusal. It says whether
// the library refused, Go's message when Go refused, and any difference, which shows the library's side
// beside Go's through differential.Beside, a tree one value a line, so its first line apart is the node that
// moved.
func compareSelector(text string, wantAst json.RawMessage, wantError string) (bool, string, string) {
	got, dumpSelectorError := dumpSelector(text)
	switch {
	case wantError != "" && dumpSelectorError != nil:
		if gotMessage := dumpSelectorError.Error(); gotMessage != wantError {
			return true, gotMessage, fmt.Sprintf(
				"both refuse, differently: the library's message (want) and Go's (got) part at %s",
				differential.Beside("the library's", wantError, "Go's", gotMessage),
			)
		}
		return true, dumpSelectorError.Error(), ""
	case wantError != "":
		return true, "", fmt.Sprintf(
			"the library refuses it with the message %q and Go parsed it to\n%s",
			wantError,
			oracle_testing.TreeText(got),
		)
	case dumpSelectorError != nil:
		return false, dumpSelectorError.Error(), fmt.Sprintf(
			"Go refused it, %v, and the library parses it to\n%s",
			dumpSelectorError,
			oracle_testing.TreeText(wantAst),
		)
	}
	wantText, gotText := oracle_testing.TreeText(wantAst), oracle_testing.TreeText(got)
	if gotText != wantText {
		return false, "", fmt.Sprintf(
			"the library's tree (want) and Go's (got) part at %s",
			differential.Beside("the library's", wantText, "Go's", gotText),
		)
	}
	return false, "", ""
}

// describeSelectorAnswer is a recorded answer as a failure message shows it.
func describeSelectorAnswer(answer selectorAnswer) string {
	if answer.Error != "" {
		return "it refuses it with the message " + answer.Error
	}
	return "it parses it to the tree\n" + oracle_testing.TreeText(answer.Ast)
}

// prettierRefusedFixtures are the vendored fixtures Prettier's own parse refuses, front matter stripped as
// parser-postcss.js strips it, so they hold no selectors to compare: the path under testdata/prettier/css,
// and why. @system_adamic_integration's guard on the same fixtures names the same three (#cr45gcp).
var prettierRefusedFixtures = map[string]string{
	"_errors_/less-syntax.css": "an error fixture by design: a Less mixin call, which the css parser refuses",
	"_errors_/scss-syntax.css": "an error fixture by design: Sass interpolation, which the css parser refuses",
	"range/issue2267.css":      "a range fixture: its <<<PRETTIER_RANGE_END>>> marker is stripped by Prettier's test harness, never by Prettier",
}

// javaScriptSpace is the character class JavaScript's \s matches, as text.IsWhitespace holds it, since Go's \s
// is ASCII alone.
const javaScriptSpace = `[\t\v\f \x{a0}\x{feff}\x{1680}\x{2000}-\x{200a}\x{202f}\x{205f}\x{3000}` +
	`\n\r\x{2028}\x{2029}]`

// atRootWithPattern is the recorder's test for an at-root whose params are a with or without query, which
// Prettier parses as a value rather than a selector: /^\(\s*(?:without|with)\s*:.+\)$/s.
var atRootWithPattern = regexp.MustCompile(
	`(?s)^\(` + javaScriptSpace + `*(?:without|with)` + javaScriptSpace + `*:.+\)$`,
)

// selectorsOf is every selector the recorder hands the library from a vendored stylesheet, found as
// record-postcss-selector-parser.mjs (attached to #yah3d69) finds them, and written apart from the css
// package's parseNestedCss, as the recorder was: front matter blanked as the fork's parseFrontMatter blanks
// it, the stylesheet parsed with postcss, and in postcss's walk order, a rule's raw selector and the params of
// custom-selector, extend, nest and at-root. A stylesheet postcss refuses gives its CssSyntaxError's reason
// instead, and an error of any other kind, which the recorder would have thrown on, is returned.
func selectorsOf(contents string) ([]string, string, error) {
	_, content := mdast.ParseFrontMatter(contents)
	root, parseError := postcss.Parse(content)
	if parseError != nil {
		var syntaxError *postcss.CssSyntaxError
		if !errors.As(parseError, &syntaxError) {
			return nil, "", parseError
		}
		return nil, syntaxError.Reason, nil
	}
	var finder selectorFinder
	finder.walk(root)
	return finder.found, "", nil
}

// selectorFinder gathers a stylesheet's selectors, in the order postcss's walk visits its nodes.
type selectorFinder struct {
	found []string
}

// walk visits every node under node as postcss's walk does: each child, then what is under it, and keeps
// every selector found, in order, in finder.found.
func (finder *selectorFinder) walk(node *estree.Node) {
	for _, child := range node.List("nodes") {
		if child == nil {
			continue
		}
		finder.visit(child)
		finder.walk(child)
	}
}

// visit keeps in finder.found the selectors node itself holds: a rule's selector, as its raw text with a
// between that is more than whitespace, and an at-rule's params, as the recorder reads them.
func (finder *selectorFinder) visit(node *estree.Node) {
	raws, _ := node.Get("raws").(estree.Record)
	if selector, isString := node.Get("selector").(estree.String); isString {
		written := rawOr(raws, "selector", string(selector)) + spacedRaw(raws, "between")
		if text.TrimWhitespace(written) != "" {
			finder.found = append(finder.found, written)
		}
	}
	if node.Type() != "atrule" {
		return
	}
	parameters := text.TrimWhitespace(
		spacedRaw(raws, "afterName") + rawOr(raws, "params", node.String("params")) + spacedRaw(raws, "between"),
	)
	name := node.String("name")
	switch {
	case name == "custom-selector":
		if selector, matched := customSelectorOf(node.String("params")); matched {
			finder.found = append(finder.found, selector)
		}
	case parameters != "" &&
		(name == "extend" || name == "nest" || name == "at-root" && !atRootWithPattern.MatchString(parameters)):
		finder.found = append(finder.found, parameters)
	}
}

// rawOr is `raws[key] ? (raws[key].scss ?? raws[key].raw) : value`: the text postcss kept as written for a
// selector or params, where it kept one apart from the clean value.
func rawOr(raws estree.Record, key string, value string) string {
	pair, isPair := raws[key].(estree.Record)
	if !isPair {
		return value
	}
	if scss, hasScss := pair["scss"].(estree.String); hasScss {
		return string(scss)
	}
	raw, _ := pair["raw"].(estree.String)
	return string(raw)
}

// spacedRaw is raws[key] where it holds more than whitespace, and nothing otherwise.
func spacedRaw(raws estree.Record, key string) string {
	raw, _ := raws[key].(estree.String)
	if text.TrimWhitespace(string(raw)) == "" {
		return ""
	}
	return string(raw)
}

// customSelectorOf is the selector the recorder takes from a custom-selector's params: where
// /:--\S+\s+/ first matches, the params from as many UTF-16 units into them as the match, trimmed, is long,
// trimmed. It counts from the start of the params, not from the match, as the recorder does.
func customSelectorOf(parameters string) (string, bool) {
	for index := range len(parameters) {
		if !strings.HasPrefix(parameters[index:], ":--") {
			continue
		}
		// \S+ needs a character before the whitespace, and \s+ one whitespace after it.
		word := strings.IndexFunc(parameters[index+3:], text.IsWhitespace)
		if word <= 0 {
			continue
		}
		matchedUnits := len(utf16.Encode([]rune(parameters[index : index+3+word])))
		units := utf16.Encode([]rune(parameters))
		return text.TrimWhitespace(string(utf16.Decode(units[matchedUnits:]))), true
	}
	return "", false
}

// selectorLines is selectors as a failure compares them, one quoted selector a line, so a selector's own
// newlines cannot be read as two.
func selectorLines(selectors []string) string {
	lines := make([]string, len(selectors))
	for index, selector := range selectors {
		lines[index] = strconv.Quote(selector)
	}
	return strings.Join(lines, "\n")
}

// TestParseAgreesWithPostcssSelectorParser is the parser's acceptance test: for every selector Prettier
// would parse in its own css fixtures, vendored in ../testdata/prettier/css, and every inline input in
// parse_inputs.json, the Go tree must equal postcss-selector-parser 2.2.3's, property for property, and a
// refusal must be a refusal on both sides with the same message.
//
// The library's answers are recorded, so the test runs no node and reads nothing outside this repository.
// They are postcss-selector-parser 2.2.3's, the version the Prettier fork pins, called the way Prettier's
// parse-selector.js calls it. A vendored stylesheet's selectors are found as Prettier finds them, front
// matter replaced by the fork's parseFrontMatter and the stylesheet parsed with postcss 8.5.16: a rule's raw
// selector, and the params of custom-selector, extend, nest and at-root. Each answer for a vendored file
// carries its SHA-256, so a changed file fails until it is recorded again. Every own key but parent dumps,
// sorted, "<undefined>" against absent. The answers keep each tree and each message (see selectorAnswer),
// parse_answers.json for the inline inputs and vendored_answers.json for the vendored files.
//
// Each vendored file's answer list is held to the selectors selectorsOf finds in the file, a selector an
// earlier file (in path order) gave left out as the recorder leaves it: each selector found has exactly one
// answer, in order, so an answer deleted from a file, or one left over, fails, naming the file and showing
// both lists. A file postcss refuses must be recorded refused, with the same reason.
//
// A stylesheet Prettier itself refuses gives no selectors to compare. The vendored ones that do are named
// in prettierRefusedFixtures, and a vendored stylesheet refused but not named there, or named there and
// parsed, fails the test. A corpus selector the library cannot parse is counted, and the test fails if that
// count passes a tenth of them: a recording that rejects everything would otherwise read as agreement.
//
// To add or change an input, or after the vendored fixtures change, record the answers again with
// record-postcss-selector-parser.mjs, attached to #yah3d69, its usage in its header, writing them as the
// answers files hold them.
func TestParseAgreesWithPostcssSelectorParser(test *testing.T) {
	test.Parallel()
	inputs, readInputsError := recorded.ReadJson[selectorInputs](filepath.Join(libraryDirectory, "parse_inputs.json"))
	if readInputsError != nil {
		test.Fatal(readInputsError)
	}
	if len(inputs.Inputs) == 0 {
		test.Fatal("parse_inputs.json holds no inputs")
	}
	answers, source := readSelectorAnswers[selectorAnswer](
		test,
		filepath.Join(libraryDirectory, "parse_answers.json"),
		inputs.Inputs,
		inlineEntries(inputs.Inputs),
	)

	identical, refusedByBoth, different := 0, 0, 0
	fail := func(format string, arguments ...any) {
		different++
		if different <= 20 {
			test.Errorf(format, arguments...)
		}
	}
	tally := func(name string, text string, wantAst json.RawMessage, wantError string) bool {
		refused, _, difference := compareSelector(text, wantAst, wantError)
		if difference != "" {
			fail("%s %q: %s", name, text, difference)
			return refused
		}
		if refused {
			refusedByBoth++
		} else {
			identical++
		}
		return refused
	}
	for position, input := range inputs.Inputs {
		want := answers[position]
		if input.Malformed != (want.Error != "") {
			fail("%s: the input says malformed=%v and the library says %s", input.Name, input.Malformed,
				describeSelectorAnswer(want))
			continue
		}
		tally(input.Name, input.Text, want.Ast, want.Error)
	}

	var vendoredEntries []recorded.Entry
	vendoredTexts := map[string]string{}
	walkError := filepath.WalkDir(vendoredCssDirectory, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || entry.IsDir() || filepath.Ext(path) != ".css" {
			return pathError
		}
		contents, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		if !utf8.Valid(contents) {
			test.Fatalf("%s is not UTF-8, which the library's answers cannot be compared with", path)
		}
		relative, relativeError := filepath.Rel(vendoredCssDirectory, path)
		if relativeError != nil {
			return relativeError
		}
		vendoredEntries = append(
			vendoredEntries,
			recorded.Entry{Name: filepath.ToSlash(relative), Input: recorded.Digest(contents)},
		)
		vendoredTexts[filepath.ToSlash(relative)] = string(contents)
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	if len(vendoredEntries) == 0 {
		test.Fatalf("no .css files under %s", vendoredCssDirectory)
	}
	vendored, _ := readSelectorAnswers[vendoredFile](
		test,
		filepath.Join(libraryDirectory, "vendored_answers.json"),
		nil,
		vendoredEntries,
	)

	holdVendoredSelectors(test, vendored, vendoredTexts)

	corpusSelectors, corpusRefused := 0, 0
	refusedFiles := map[string]string{}
	for _, file := range vendored {
		if file.CssError != "" {
			refusedFiles[file.Name] = file.CssError
			continue
		}
		for _, want := range file.Selectors {
			corpusSelectors++
			if tally(file.Name, want.Text, want.Ast, want.Error) {
				corpusRefused++
			}
		}
	}
	for name, cssError := range refusedFiles {
		if _, named := prettierRefusedFixtures[name]; !named {
			test.Errorf("%s: Prettier's parse refuses it (%s), and it isn't named in prettierRefusedFixtures", name,
				cssError)
		}
	}
	for name, reason := range prettierRefusedFixtures {
		if _, refused := refusedFiles[name]; !refused {
			test.Errorf(
				"%s is named as refused by Prettier (%s), and Prettier's parse now accepts it: take it off the list",
				name,
				reason,
			)
		}
	}
	test.Logf(
		"%d vendored files (%d refused whole by Prettier's parse) gave %d distinct selectors; with %d inputs, "+
			"against %s: %d identical, %d refused by both with the same message, %d different; %d corpus "+
			"selectors refused",
		len(vendored),
		len(refusedFiles),
		corpusSelectors,
		len(inputs.Inputs),
		source,
		identical,
		refusedByBoth,
		different,
		corpusRefused,
	)
	if corpusSelectors == 0 {
		test.Errorf("the vendored fixtures gave no selectors")
	}
	if corpusRefused > corpusSelectors/10 {
		test.Errorf(
			"the library refused %d of %d corpus selectors; the comparison is thinner than it looks",
			corpusRefused,
			corpusSelectors,
		)
	}
}

// holdVendoredSelectors holds each vendored file's answer to what selectorsOf finds in its text, texts by
// name: the same refusal, or the same selectors in the same order, each once, a selector an earlier file gave
// left out. The files are taken in the recorder's order, their slash-separated paths sorted, so a repeat is
// left out of the same file it was.
func holdVendoredSelectors(test *testing.T, vendored []vendoredFile, texts map[string]string) {
	test.Helper()
	sorted := slices.Clone(vendored)
	slices.SortFunc(sorted, func(left vendoredFile, right vendoredFile) int {
		return strings.Compare(left.Name, right.Name)
	})
	seen := map[string]bool{}
	for _, file := range sorted {
		found, cssError, foundError := selectorsOf(texts[file.Name])
		if foundError != nil {
			test.Errorf("%s: postcss fails on it with %v, where the recorder would have thrown", file.Name, foundError)
			continue
		}
		if cssError != "" || file.CssError != "" {
			if cssError != file.CssError {
				test.Errorf("%s: the recorder records postcss's refusal as %q, and Go's postcss gives %q", file.Name,
					file.CssError, cssError)
			}
			continue
		}
		var fresh []string
		for _, selector := range found {
			if !seen[selector] {
				seen[selector] = true
				fresh = append(fresh, selector)
			}
		}
		answered := make([]string, len(file.Selectors))
		for index, selector := range file.Selectors {
			answered[index] = selector.Text
		}
		if wantLines, gotLines := selectorLines(answered), selectorLines(fresh); wantLines != gotLines {
			test.Errorf(
				"%s: the selectors answered for it (want) and the ones Go finds in it (got) part at %s",
				file.Name,
				differential.Beside("the answers'", wantLines, "Go's", gotLines),
			)
		}
	}
}

// randomSelectorPieces are the fragments randomSelectors strings together: every character the tokenizer
// and parser branch on, plus words, escapes and non-ASCII text.
var randomSelectorPieces = []string{
	"a", "b", "div", "i", "n", "1", "-", "_", ".", "#", ":", "::", "(", ")", "[", "]", "=", "~=", "|=",
	"^=", "$=", "*=", "|", "*", "&", ",", " ", "  ", "\n", "\t", "\f", "\r\n", ">", "+", "~", "\\", "\\:",
	"\\ ", "'", "\"", "'x'", "\"y z\"", "/*", "*/", "/* c */", "/", "@", "@m", ";", "{", "}", "#{", "!", "%",
	"\xc3\xa9", "\xf0\x9f\x98\x80", "\xc2\xa0", ":not(", ":is(", ":nth-child(", " of ", "2n+1",
}

// randomSelectorsDrawn is how many random selectors randomSelectors draws, the first tenth of the 20,000 the
// old live test ran, which the answers were recorded for: drawing them all keeps every selector's name, its
// place among them, whichever of them the test compares.
const randomSelectorsDrawn = 2000

// randomSelectorCount is how many of the drawn selectors, from the first, the test compares. It compared all
// 2,000 until mutants planted in the tokenizer, the parser and the offsets (#1mcvp3r) found every catch the
// 2,000 made, but for the far ones kept in randomKeptSelectors, within the first 193; 250 leave a margin.
const randomSelectorCount = 250

// randomKeptSelectors are the selectors past randomSelectorCount the test compares as well, by name: the
// first of the 2,000 to catch a mutant the first 250 miss. Selector 289 caught an index past the end of the
// text clamped to its end; 487, a backslash escaping a form feed, which no other row of the package caught;
// 824, a comment's last line one column off; 1238, a parenthesis after a tag left out of its value.
var randomKeptSelectors = []int{289, 487, 824, 1238}

// randomSelectorsLeftOut are the places, counted from 0 among the distinct selectors randomSelectors draws,
// of the 33 the old live test left out because Go refuses them with ErrLoopsForever and the library never
// returns on them. That test found them by parsing each; they are named here so the inputs stay where the
// answers were recorded for them whatever the parser does, and the test holds Go to ErrLoopsForever on them.
var randomSelectorsLeftOut = []int{
	183, 214, 248, 313, 362, 514, 554, 641, 659, 736, 837, 880, 990, 1002, 1089, 1128, 1132, 1149, 1160, 1233,
	1261, 1319, 1398, 1427, 1455, 1469, 1585, 1615, 1773, 1947, 1973, 1991, 1995,
}

// randomSelectors are TestParseAgreesOnRandomSelectors' inputs, drawn as the old live test drew them, from
// its generator at its fixed seed, rand.NewPCG(2, 3): 1 to 10 of randomSelectorPieces strung together, each
// selector drawn before left out, and the first randomSelectorsDrawn that remain, named by their place
// among them. math/rand/v2 pins the streams of a Rand over a seeded PCG in its own regression test, so every
// Go release draws the same. It returns the inputs the test compares, the first randomSelectorCount and
// randomKeptSelectors, and the selectors left out at randomSelectorsLeftOut.
func randomSelectors() ([]selectorInput, []string) {
	random := rand.New(rand.NewPCG(2, 3))
	leftOutPlaces := map[int]bool{}
	for _, place := range randomSelectorsLeftOut {
		leftOutPlaces[place] = true
	}
	seen := map[string]bool{}
	var inputs []selectorInput
	var leftOut []string
	drawn := 0
	for drawn < randomSelectorsDrawn {
		var text strings.Builder
		for range 1 + random.IntN(10) {
			text.WriteString(randomSelectorPieces[random.IntN(len(randomSelectorPieces))])
		}
		if seen[text.String()] {
			continue
		}
		place := len(seen)
		seen[text.String()] = true
		if leftOutPlaces[place] {
			leftOut = append(leftOut, text.String())
			continue
		}
		if drawn < randomSelectorCount || slices.Contains(randomKeptSelectors, drawn) {
			inputs = append(inputs, selectorInput{Name: strconv.Itoa(drawn), Text: text.String()})
		}
		drawn++
	}
	return inputs, leftOut
}

// TestParseAgreesOnRandomSelectors holds the parser to the library on random selectors, most of them
// malformed in some way: the same tree or the same error on each. They are the old live test's, drawn again
// by randomSelectors from its generator at its fixed seed (the generator is attached to #yah3d69 as
// generate-random-selectors.go too). A selector Go refuses with ErrLoopsForever was left out, since the
// library never returns on it, and each left out must still be refused so.
//
// The answers are recorded in random_answers.json, as TestParseAgreesWithPostcssSelectorParser's are,
// each with its selector's text, so a draw that moves fails as answers recorded for other texts.
func TestParseAgreesOnRandomSelectors(test *testing.T) {
	test.Parallel()
	inputs, leftOut := randomSelectors()
	if len(leftOut) != len(randomSelectorsLeftOut) {
		test.Fatalf("%d selectors were left out, and randomSelectorsLeftOut names %d", len(leftOut),
			len(randomSelectorsLeftOut))
	}
	for _, text := range leftOut {
		if _, parseError := Parse(text); !errors.Is(parseError, ErrLoopsForever) {
			test.Errorf(
				"%q is left out of the random selectors because Go refused it with ErrLoopsForever, and Go now gives "+
					"%v: the library never returns on it, so it cannot be recorded",
				text,
				parseError,
			)
		}
	}
	answers, source := readSelectorAnswers[selectorAnswer](
		test,
		filepath.Join(libraryDirectory, "random_answers.json"),
		inputs,
		selectorEntries(inputs),
	)
	parsed, refused, different := 0, 0, 0
	messages := map[string]int{}
	for position, input := range inputs {
		libraryRefused, message, difference := compareSelector(
			input.Text,
			answers[position].Ast,
			answers[position].Error,
		)
		if difference != "" {
			different++
			if different <= 20 {
				test.Errorf("%s %q: %s", input.Name, input.Text, difference)
			}
			continue
		}
		if libraryRefused {
			refused++
			// Go's message, which is the library's.
			messages[message]++
		} else {
			parsed++
		}
	}
	test.Logf(
		"%d random selectors against %s: %d parsed alike, %d refused alike, %d different",
		len(inputs),
		source,
		parsed,
		refused,
		different,
	)
	for message, times := range messages {
		test.Logf("  %5d refused with %q", times, message)
	}
	if parsed < len(inputs)/10 {
		test.Errorf("only %d of %d random selectors parsed; the comparison is mostly of refusals", parsed,
			len(inputs))
	}
}

// dumpSelector parses one selector and renders it the way the oracle script does, as the JSON value the
// script prints. sourceIndex stays in bytes; the library's side was converted when its answers were written
// (see selectorAnswer).
func dumpSelector(text string) (json_value.Value, error) {
	root, parseError := Parse(text)
	if parseError != nil {
		return nil, parseError
	}
	return dumpSelectorValue(root), nil
}

// dumpSelectorValue is one value of the tree as JSON. Every string on the finished tree is well-formed
// UTF-8 (see wellFormedTree), so it reads in JSON as it is. A float64 JSON cannot carry, which
// json.Marshal would refuse, becomes a description no oracle prints, so the comparison still fails on it.
func dumpSelectorValue(value estree.Value) json_value.Value {
	switch typed := value.(type) {
	case nil:
		return json_value.String("<undefined>")
	case *estree.Node:
		if typed.Range != [2]int{} {
			return json_value.String(fmt.Sprintf("a %s with a Range, which the parser never sets", typed.Type()))
		}
		result := json_value.Object{"type": json_value.String(typed.Type())}
		for _, key := range typed.Keys() {
			result[key] = dumpSelectorValue(typed.Get(key))
		}
		return result
	case estree.Nodes:
		if typed == nil {
			return json_value.String("a nil list, which no library field holds")
		}
		result := make(json_value.Array, len(typed))
		for index, child := range typed {
			result[index] = dumpSelectorValue(child)
		}
		return result
	case estree.Record:
		result := json_value.Object{}
		for key, each := range typed {
			result[key] = dumpSelectorValue(each)
		}
		return result
	case estree.Number:
		if math.IsNaN(float64(typed)) {
			return json_value.Null{} // NaN, which JSON.stringify writes as null
		}
		if math.IsInf(float64(typed), 0) {
			return json_value.String(fmt.Sprintf("a float64 of %v, which JSON cannot carry", float64(typed)))
		}
		return json_value.Number(strconv.FormatFloat(float64(typed), 'g', -1, 64))
	case estree.String:
		return json_value.String(typed)
	case estree.Boolean:
		return json_value.Boolean(typed)
	case estree.Integer:
		return json_value.Number(strconv.Itoa(int(typed)))
	default:
		return json_value.String(fmt.Sprintf("an unexpected %T", typed))
	}
}
