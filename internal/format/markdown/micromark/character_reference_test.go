package micromark

import "testing"

// characterReferenceFixtures hold no attention, autolink, code (fenced or text), definition, html,
// label end, list, setext, strikethrough, math, liquid or wiki-link syntax, and no URLs or emails:
// those constructs are not ported yet, so a fixture leaning on them would differ for reasons that are
// not characterReference's. CommonMark examples 31 to 35, 37, 38 and 41 are left out for that reason.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var characterReferenceFixtures = []string{
	// CommonMark examples, the ones that stay inside ported constructs.
	"&nbsp; &amp; &copy; &AElig; &Dcaron;\n&frac34; &HilbertSpace; &DifferentialD;\n&ClockwiseContourIntegral; &ngE;\n",
	"&#X22; &#XD06; &#xcab;\n",
	"&nbsp &x; &#; &#x;\n&#87654321;\n&#abcdef0;\n&ThisIsNotDefined; &hi?;\n",

	// Named values: known, unknown, case, digits, the 31 limit and one past.
	"&1;",

	// numeric: `#`, then `x`, `X`, digit, or anything else.
	"&#;",
	"&#99999999;",

	// Hexadecimals: the 6 limit and one past, case, non-hex digits.
	"&#X1;",
	"&#xAbCdEf;",
	"&#x10FFFF;",

	// Around it: other text, escapes, breaks, non-ASCII, astral, flow.
	"\t&amp;",
	"# &amp; #",
	"# &#35;",
	"    &amp;",
}

func TestCharacterReferenceEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, characterReferenceFixtures)
}
