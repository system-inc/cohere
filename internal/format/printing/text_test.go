package printing

import (
	"encoding/json"
	"math/rand"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/format/oracle_testing"
)

/*
 * The text utilities against upstream's, across the offset conversion.
 *
 * Upstream's run on UTF-16 indices and these on byte offsets, so the comparison maps every start index
 * from bytes to UTF-16 before asking upstream, and upstream's answers were mapped back to bytes before the
 * golden kept them. The alphabet is chosen for where
 * the two can disagree: U+2028 and U+2029, which skipNewline treats as newlines and which are three bytes
 * in UTF-8; the non-ASCII whitespace JavaScript's \s matches; a wide character and an astral emoji, which
 * are not whitespace but change where offsets land; and CRLF. The core's toy-language differential is
 * pure ASCII, so it never reached any of this.
 */

var textAlphabet = []string{
	" ",
	"\t",
	"\n",
	"\r",
	"\r\n",
	" ",
	" ",
	" ",
	"　",
	"\ufeff",
	"a",
	"中",
	"😀",
	"/",
	"*",
	",",
	";",
	"//",
	"/*",
	"*/",
}

// unitOffsets maps every byte offset at a rune boundary, and len, to its UTF-16 index. -1 and -2 map to
// themselves.
func unitOffsets(text string) map[int]int {
	byteToUnit := map[int]int{}
	unit := 0
	for offset, character := range text {
		byteToUnit[offset] = unit
		unit += len(utf16.Encode([]rune{character}))
	}
	byteToUnit[len(text)] = unit
	for _, special := range []int{-1, -2} {
		byteToUnit[special] = special
	}
	return byteToUnit
}

type textAnswers struct {
	SkipWhitespaceForward, SkipWhitespaceBackward int
	SkipSpacesForward, SkipSpacesBackward         int
	SkipToLineEnd, SkipEverythingButNewLine       int
	SkipNewlineForward, SkipNewlineBackward       int
	HasNewlineForward, HasNewlineBackward         bool
	IsPreviousLineEmpty                           bool
	SkipInlineComment, SkipTrailingComment        int
}

// textCaseCount is how many generated cases TestTextAgreesWithUpstream holds, the first of seed 20261003.
// The live differential ran 20,000 and the golden then 700, until mutants planted in this package
// (#1mcvp3r) found every catch of the 700 in the first 108; 200 leave a margin over that.
const textCaseCount = 200

// TestTextAgreesWithUpstream is the differential, against upstream's answers recorded (see oracle_testing): the
// fork bundle's prettier.util text utilities, the ones the fork's src/utilities export, asked about each text at
// its UTF-16 start, each answer one textAnswers as JSON, with false spelled -2 as the Go side spells it.
//
// The golden keeps each answer with its offsets mapped from UTF-16 back to bytes, as a tree on one line
// (oracle_testing.Tree), so Go's answers written alike must be the same bytes, and a failure shows both indented,
// one field a line, where the line diff lands on the field that differs. An index maps to the byte offset where
// its rune starts. Where upstream stepped one UTF-16 unit back into an astral character and stopped on its low
// surrogate, a position with no byte offset, the index maps to that character's first byte,
// where the byte version stops. Every caller only tests which character sits at the position, and neither a lone
// surrogate nor an astral rune's first byte equals any character these functions look for, so the two are
// equivalent. That is a claim, so the comparison holds it exactly: Go must answer the start of the very rune
// upstream's unit sits inside. An index that maps to neither became -100, which no Go answer is.
func TestTextAgreesWithUpstream(test *testing.T) {
	test.Parallel()
	random := rand.New(rand.NewSource(20261003))
	type pending struct {
		text      string
		byteStart int
		unitStart int
	}
	var originals []pending
	for len(originals) < textCaseCount {
		var builder strings.Builder
		for count := 1 + random.Intn(10); count > 0; count-- {
			builder.WriteString(textAlphabet[random.Intn(len(textAlphabet))])
		}
		text := builder.String()
		byteToUnit := unitOffsets(text)
		// Starts at every rune boundary and both ends, since edges are where off-by-one lives.
		var starts []int
		for offset := range text {
			starts = append(starts, offset)
		}
		starts = append(starts, len(text), -1)
		start := starts[random.Intn(len(starts))]
		originals = append(originals, pending{text: text, byteStart: start, unitStart: byteToUnit[start]})
	}

	golden := oracle_testing.Open(test, test.Name())
	mismatches, nonAscii := 0, 0
	for index, original := range originals {
		text, start := original.text, original.byteStart
		if !isAsciiOnly(text) {
			nonAscii++
		}
		input, marshalError := json.Marshal(struct {
			Text  string `json:"text"`
			Start int    `json:"start"`
		}{text, original.unitStart})
		if marshalError != nil {
			test.Fatalf("encoding case %d: %v", index, marshalError)
		}
		answer := golden.Answer(oracle_testing.Key("textUtilities", string(input)))
		if answer.Refused() {
			test.Fatalf("the oracle failed on %q at %d: %v", text, start, answer)
		}
		got := textAnswers{
			SkipWhitespaceForward:    SkipWhitespace(text, start, false),
			SkipWhitespaceBackward:   SkipWhitespace(text, start, true),
			SkipSpacesForward:        SkipSpaces(text, start, false),
			SkipSpacesBackward:       SkipSpaces(text, start, true),
			SkipToLineEnd:            SkipToLineEnd(text, start, false),
			SkipEverythingButNewLine: SkipEverythingButNewLine(text, start, false),
			SkipNewlineForward:       SkipNewline(text, start, false),
			SkipNewlineBackward:      SkipNewline(text, start, true),
			HasNewlineForward:        HasNewlinePastSpaces(text, start, false),
			HasNewlineBackward:       HasNewlinePastSpaces(text, start, true),
			IsPreviousLineEmpty:      isPreviousLineEmptyPast(SkipSpaces, text, start),
			SkipInlineComment:        SkipInlineComment(text, start),
			SkipTrailingComment:      SkipTrailingComment(text, start),
		}
		tree, treeError := oracle_testing.Tree(got)
		if treeError != nil {
			test.Fatalf("encoding the answers for case %d: %v", index, treeError)
		}
		if !answer.IsTree(tree) {
			mismatches++
			if mismatches <= 5 {
				test.Errorf("text %q start %d\ngot %+v, and %s", text, start, got, answer.AgainstTree(tree))
			}
		}
	}
	test.Logf("%d cases, %d with non-ASCII, %d mismatches", len(originals), nonAscii, mismatches)
	if nonAscii < len(originals)/2 {
		test.Errorf(
			"only %d of %d cases contain non-ASCII text, which is the population this test exists for",
			nonAscii,
			len(originals),
		)
	}
}

func isAsciiOnly(text string) bool {
	for index := 0; index < len(text); index++ {
		if text[index] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// The questions about lines step every blank that ends no line, where upstream's, held to its answers above, step a
// space and a tab.
func TestTheQuestionsAboutLinesStepEveryBlank(test *testing.T) {
	test.Parallel()
	for _, blank := range []string{" ", "\t", "\u00a0", "\u0085", "\u200b", "\u3000", "\ufeff"} {
		text := "a" + blank + "\n" + blank + "\n" + blank + "b"
		last := len(text) - 1
		if !HasNewline(text, 1, false) || !HasNewline(text, last, true) || !IsPreviousLineEmpty(text, last) {
			test.Errorf("%q: a line break past the blank isn't found", text)
		}
		if isAscii := blank == " " || blank == "\t"; HasNewlinePastSpaces(text, 1, false) != isAscii {
			test.Errorf("%q: HasNewlinePastSpaces answers %t", text, !isAscii)
		}
	}
	for _, character := range []string{"\n", "\r", "\u2028", "\u2029", "a"} {
		if at := SkipBlanks(character, 0, false); at != 0 {
			test.Errorf("%q is stepped as a blank", character)
		}
	}
}
