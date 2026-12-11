package shouting

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// shoutsIn is each shouted word of text once, in order, read as a rule reads a comment: masked, with the acronyms the
// text spells out passing.
func shoutsIn(text string) []string {
	masked, definedAcronyms := MaskAndFindDefinedAcronyms(text)
	var words []string
	for _, shouted := range ShoutedTokensInMasked(masked, definedAcronyms) {
		if !slices.Contains(words, shouted.Text) {
			words = append(words, shouted.Text)
		}
	}
	return words
}

// definedIn is FindDefinedAcronyms's acronyms for text, sorted.
func definedIn(text string) []string {
	return slices.Sorted(maps.Keys(FindDefinedAcronyms(text)))
}

// shoutCase is a text and the shouts a reader is shown for it.
type shoutCase struct {
	name string
	text string
	want []string
}

// runShoutCases checks each case's shouts.
func runShoutCases(test *testing.T, cases []shoutCase) {
	test.Helper()
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := shoutsIn(testCase.text); !slices.Equal(got, testCase.want) {
				test.Errorf("shoutsIn(%q) = %q, want %q", testCase.text, got, testCase.want)
			}
		})
	}
}

// Nexus's tests of its parentheses and quote masks (Nexus 81002da), each with a positive baseline first: the same
// capitals bare shout, so a mask that passed them is what quieted them.
func TestShoutingMasksParenthesesAndQuotes(test *testing.T) {
	test.Parallel()
	runShoutCases(test, []shoutCase{
		{"capitals bare shout", "The bill came from the gas company, PACIFIC GAS today.", []string{"PACIFIC", "GAS"}},
		{"an aside in parentheses passes", "The bill came from the gas company (PACIFIC GAS AND ELECTRIC) today.", nil},
		{"nested parentheses pass", "Done (see the (FINAL) draft) here.", nil},
		{"a closed pair inside an unclosed one passes", "Done (see the (FINAL) draft here.", nil},
		{"a list marker's parenthesis blanks nothing", "1) We NEVER skip this.", []string{"NEVER"}},
		{"an aside that wraps a line blanks nothing", "We (NEVER skip\nthis) one.", []string{"NEVER"}},
		{"a double-quoted phrase passes", `The sign read "DO NOT DISTURB THE SLEEPING WORKERS" all week.`, nil},
		{"a single-quoted phrase passes", "The sign read 'DO NOT DISTURB the sleeping WORKERS' all week.", nil},
		{"a typographic double quote passes", "The sign read “DO NOT DISTURB THE SLEEPING WORKERS” all week.", nil},
		{"a typographic single quote passes", "The sign read ‘DO NOT DISTURB the sleeping WORKERS’ all week.", nil},
		{"backticks pass", "Run `NEVER_SKIP=1 DO IT` first.", nil},
		{"an apostrophe in a word opens nothing", "It's the caller's job and you must NEVER skip it'",
			[]string{"NEVER"}},
		{"a typographic apostrophe opens nothing", "It’s the caller’s job and you must NEVER skip it’",
			[]string{"NEVER"}},
		// Letters are Unicode's, so a quote glued to an accented letter is an apostrophe, as nexus's `\p{L}` reads it.
		{"a quote after an accented letter opens nothing", "The café'NEVER skip' sign.", []string{"NEVER"}},
		{"a quote before an accented letter closes nothing", "The 'NEVER skip'é sign.", []string{"NEVER"}},
		{"a quote with a space inside it opens nothing", "The ' NEVER skip' sign.", []string{"NEVER"}},
		{"a quote with a space before it closes nothing", "The 'NEVER skip ' sign.", []string{"NEVER"}},
		{"a phrase ends at its line", "The 'NEVER skip\nit' sign.", []string{"NEVER"}},
	})
}

// Nexus's findDefinedAcronyms tests, and the look-alikes that must still define nothing.
func TestFindDefinedAcronyms(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name string
		text string
		want []string
	}{
		{"a definition", "Retrieval Augmented Generation (RAG) is the method.", []string{"RAG"}},
		{"skipped small words and a hyphenated word",
			"The Bureau of Labor Statistics (BLS) and a ground-fault circuit interrupter (GFCI).",
			[]string{"BLS", "GFCI"}},
		{"a small word that gives a letter, and lowercase words", "the department of energy (DOE)", []string{"DOE"}},
		{"a slashed word", "the input/output (IO) port", []string{"IO"}},
		{"a plural in the parenthesis", "Large Language Models (LLMs) answer.", []string{"LLM"}},
		{"a definition wrapped across a comment gutter", " * Retrieval Augmented\n * Generation (RAG) here",
			[]string{"RAG"}},
		{"letters that are not the initials", "Retrieval Augmented Search (RAG) is the method.", nil},
		{"letters out of the words' order", "Generation Augmented Retrieval (RAG) is the method.", nil},
		{"a word that gives no letter between two that do", "Retrieval Fancy Augmented Generation (RAG).", nil},
		{"words before the sentence's break", "Retrieval Augmented. Generation (RAG) is the method.", nil},
		{"a definition inside backticks", "See `Retrieval Augmented Generation (RAG)`.", nil},
		{"a definition inside quotes", `See "Retrieval Augmented Generation (RAG)".`, nil},
		{"one capital is no acronym", "Retrieval (R) is the method.", nil},
		{"lowercase in the parenthesis", "Retrieval Augmented Generation (rag) is the method.", nil},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := definedIn(testCase.text); !slices.Equal(got, testCase.want) {
				test.Errorf("FindDefinedAcronyms(%q) = %q, want %q", testCase.text, got, testCase.want)
			}
		})
	}
}

// A defined acronym passes everywhere in its text, and nowhere else.
func TestShoutingPassesADefinedAcronym(test *testing.T) {
	test.Parallel()
	runShoutCases(test, []shoutCase{
		{"an acronym bare shouts", "RAG cites them.", []string{"RAG"}},
		{"before and after its definition",
			"RAG answers from notes.\nRetrieval Augmented Generation (RAG) is the method.\nRAG cites them.", nil},
		{"the definitions of a hyphenated word and skipped small words",
			"The Bureau of Labor Statistics (BLS) and a ground-fault circuit interrupter (GFCI). " +
				"The BLS said a GFCI trips.", nil},
		{"a near miss defines nothing", "Retrieval Augmented Search (RAG) is the method, and RAG cites them.",
			[]string{"RAG"}},
		{"a plural passes without a definition", "Two RAGs answered.", nil},
		{"a possessive shouts before a definition", "The RAG's answer was wrong.", []string{"RAG"}},
		{"a possessive passes once defined", "Retrieval Augmented Generation (RAG). The RAG's answer was wrong.",
			nil},
		{"a definition in backticks defines nothing",
			"See `Retrieval Augmented Generation (RAG)`, then RAG cites them.", []string{"RAG"}},
		{"a definition passes only its own acronym",
			"Retrieval Augmented Generation (RAG) is the method, and NEVER skip it.", []string{"NEVER"}},
	})
}

// Each answer of spellsOutAcronym is kept, so a sentence of small words before a long acronym is read once per letter
// and word. Every letter here but the first can be read from many choices of the words, and the first from none, so
// without the kept answers every choice is tried, some 10^16 of them, and the test never returns.
func TestSpellsOutAcronymReadsManySmallWords(test *testing.T) {
	test.Parallel()
	text := strings.Repeat("the ", 60) + "(X" + strings.Repeat("T", 30) + ")"
	if got := definedIn(text); got != nil {
		test.Errorf("FindDefinedAcronyms over small words with no x = %q, want none", got)
	}
}
