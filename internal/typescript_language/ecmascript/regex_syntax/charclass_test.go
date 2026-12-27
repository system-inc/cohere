package regex_syntax

import (
	"reflect"
	"testing"
)

// ---------------------------------------------------------------------------
// Layer 1: pattern scanner
// ---------------------------------------------------------------------------

func TestIterateRegexCharacterClassesBasic(test *testing.T) {
	test.Parallel()
	cases := []struct {
		pattern string
		flags   RegexFlags
		want    [][2]int // (start, end) pairs
	}{
		// Single class
		{"[abc]", RegexFlags{}, [][2]int{{0, 5}}},
		// Multiple classes
		{"[a][b]", RegexFlags{}, [][2]int{{0, 3}, {3, 6}}},
		// Class with content
		{"foo[abc]bar", RegexFlags{}, [][2]int{{3, 8}}},
		// Negated
		{"[^abc]", RegexFlags{}, [][2]int{{0, 6}}},
		// Empty class
		{"[]", RegexFlags{}, [][2]int{{0, 2}}},
		// Negated empty
		{"[^]", RegexFlags{}, [][2]int{{0, 3}}},
		// `\]` inside class: does not close
		{`[\]]`, RegexFlags{}, [][2]int{{0, 4}}},
		// `[` inside class is literal in non-v mode
		{"[[]", RegexFlags{}, [][2]int{{0, 3}}},
		// `\\` is escaped backslash
		{`[\\]`, RegexFlags{}, [][2]int{{0, 4}}},
		// Class outside escape paren
		{`(\[abc\])`, RegexFlags{}, nil},
		// Escaped `[` outside class
		{`\[abc\]`, RegexFlags{}, nil},
	}
	for _, testCase := range cases {
		test.Run(testCase.pattern, func(test *testing.T) {
			test.Parallel()
			var got [][2]int
			ok := IterateRegexCharacterClasses(testCase.pattern, testCase.flags, func(start, end int) {
				got = append(got, [2]int{start, end})
			})
			if !ok {
				test.Fatalf("scan failed for %q", testCase.pattern)
			}
			if !reflect.DeepEqual(got, testCase.want) {
				test.Errorf("%q: got %v, want %v", testCase.pattern, got, testCase.want)
			}
		})
	}
}

func TestIterateRegexCharacterClassesEscapedBracketsInVFlag(test *testing.T) {
	test.Parallel()
	// v flag + `\]` inside nested class: the escape must not close the outer
	// class prematurely.
	var got [][2]int
	ok := IterateRegexCharacterClasses(`[[\]]]`, RegexFlags{UnicodeSets: true}, func(start, end int) {
		got = append(got, [2]int{start, end})
	})
	if !ok {
		test.Fatal("scan failed")
	}
	want := [][2]int{{1, 5}, {0, 6}}
	if !reflect.DeepEqual(got, want) {
		test.Errorf("got %v, want %v", got, want)
	}
}

func TestIterateRegexCharacterClassesDeepNesting(test *testing.T) {
	test.Parallel()
	// Five levels of nesting under v flag.
	var got [][2]int
	ok := IterateRegexCharacterClasses(`[[[[[x]]]]]`, RegexFlags{UnicodeSets: true}, func(start, end int) {
		got = append(got, [2]int{start, end})
	})
	if !ok {
		test.Fatal("scan failed")
	}
	// Innermost first: 4..7, then 3..8, 2..9, 1..10, 0..11.
	want := [][2]int{{4, 7}, {3, 8}, {2, 9}, {1, 10}, {0, 11}}
	if !reflect.DeepEqual(got, want) {
		test.Errorf("got %v, want %v", got, want)
	}
}

func TestIterateRegexCharacterClassesQBraceContainsBracket(test *testing.T) {
	test.Parallel()
	// `\q{ab|c]d}` inside v class: the `]` inside `\q{}` is literal and
	// must not close the outer class.
	var got [][2]int
	ok := IterateRegexCharacterClasses(`[\q{ab|c]d}]`, RegexFlags{UnicodeSets: true}, func(start, end int) {
		got = append(got, [2]int{start, end})
	})
	if !ok {
		test.Fatal("scan failed")
	}
	want := [][2]int{{0, 12}}
	if !reflect.DeepEqual(got, want) {
		test.Errorf("got %v, want %v", got, want)
	}
}

func TestIterateRegexCharacterClassesPropertyEscapeContainsBracket(test *testing.T) {
	test.Parallel()
	// `\p{...}` can't contain `]` in practice (property names don't), but
	// exercise the general skip behavior with an adjacent class.
	var got [][2]int
	ok := IterateRegexCharacterClasses(`\p{Letter}[a]`, RegexFlags{Unicode: true}, func(start, end int) {
		got = append(got, [2]int{start, end})
	})
	if !ok {
		test.Fatal("scan failed")
	}
	want := [][2]int{{10, 13}}
	if !reflect.DeepEqual(got, want) {
		test.Errorf("got %v, want %v", got, want)
	}
}

func TestParseRegexCharacterClassSetDifferenceWithClass(test *testing.T) {
	test.Parallel()
	els := parseClass(test, `[a--[b]]`, RegexFlags{UnicodeSets: true})
	// Elements: 'a', breaker(--), breaker(nested [b])
	if len(els) != 3 {
		test.Fatalf("len=%d (got %+v)", len(els), els)
	}
	if els[0].Kind != RegexCharacterSingle || els[0].Value != 'a' {
		test.Errorf("[0] = %+v", els[0])
	}
	if els[1].Kind != RegexCharacterBreaker {
		test.Errorf("[1] (--) = %+v", els[1])
	}
	if els[2].Kind != RegexCharacterBreaker {
		test.Errorf("[2] (nested [b]) = %+v", els[2])
	}
}

func TestParseRegexCharacterClassMultipleRangesAndSets(test *testing.T) {
	test.Parallel()
	// `[\dA-Z\sa-z]`: alternating sets and ranges.
	els := parseClass(test, `[\dA-Z\sa-z]`, RegexFlags{})
	wantKinds := []RegexCharacterElementKind{
		RegexCharacterBreaker, // \d
		RegexCharacterRange,   // A-Z
		RegexCharacterBreaker, // \s
		RegexCharacterRange,   // a-z
	}
	if len(els) != len(wantKinds) {
		test.Fatalf("len=%d, want %d (got %+v)", len(els), len(wantKinds), els)
	}
	for index, wantKind := range wantKinds {
		if els[index].Kind != wantKind {
			test.Errorf("[%d].Kind = %v, want %v", index, els[index].Kind, wantKind)
		}
	}
}

func TestIterateRegexCharacterClassesVFlagNested(test *testing.T) {
	test.Parallel()
	// v-flag enables nested classes; we expect the callback to fire for
	// each nesting level (innermost first thanks to recursion).
	cases := []struct {
		pattern string
		want    [][2]int
	}{
		// Single level nesting
		{"[[a]]", [][2]int{{1, 4}, {0, 5}}},
		// Two-level nesting
		{"[[[x]]]", [][2]int{{2, 5}, {1, 6}, {0, 7}}},
		// Sibling nested classes
		{"[[a][b]]", [][2]int{{1, 4}, {4, 7}, {0, 8}}},
		// With set op
		{"[a--[b]]", [][2]int{{4, 7}, {0, 8}}},
		// With \q{}
		{`[a\q{xy}]`, [][2]int{{0, 9}}},
	}
	for _, testCase := range cases {
		test.Run(testCase.pattern, func(test *testing.T) {
			test.Parallel()
			var got [][2]int
			ok := IterateRegexCharacterClasses(testCase.pattern, RegexFlags{UnicodeSets: true}, func(start, end int) {
				got = append(got, [2]int{start, end})
			})
			if !ok {
				test.Fatalf("scan failed for %q", testCase.pattern)
			}
			if !reflect.DeepEqual(got, testCase.want) {
				test.Errorf("%q: got %v, want %v", testCase.pattern, got, testCase.want)
			}
		})
	}
}

func TestIterateRegexCharacterClassesEscapeBoundaries(test *testing.T) {
	test.Parallel()
	// Escapes that span > 2 bytes must be skipped correctly so subsequent
	// `[` is recognized.
	cases := []struct {
		pattern string
		flags   RegexFlags
		want    [][2]int
	}{
		// `\xHH` followed by class
		{`\x41[ab]`, RegexFlags{}, [][2]int{{4, 8}}},
		// `\uHHHH` followed by class
		{`\u0041[ab]`, RegexFlags{}, [][2]int{{6, 10}}},
		// `\u{H}` under u flag
		{`\u{41}[ab]`, RegexFlags{Unicode: true}, [][2]int{{6, 10}}},
		// `\u{H}` under non-u: only `\u` consumed → `{41}` then `[ab]`
		{`\u{41}[ab]`, RegexFlags{}, [][2]int{{6, 10}}},
		// `\p{Letter}` under u flag
		{`\p{Letter}[ab]`, RegexFlags{Unicode: true}, [][2]int{{10, 14}}},
		// `\cX`
		{`\cI[ab]`, RegexFlags{}, [][2]int{{3, 7}}},
		// `\d` inside group then class
		{`(\d)[ab]`, RegexFlags{}, [][2]int{{4, 8}}},
	}
	for _, testCase := range cases {
		test.Run(testCase.pattern, func(test *testing.T) {
			test.Parallel()
			var got [][2]int
			ok := IterateRegexCharacterClasses(testCase.pattern, testCase.flags, func(start, end int) {
				got = append(got, [2]int{start, end})
			})
			if !ok {
				test.Fatalf("scan failed for %q", testCase.pattern)
			}
			if !reflect.DeepEqual(got, testCase.want) {
				test.Errorf("%q: got %v, want %v", testCase.pattern, got, testCase.want)
			}
		})
	}
}

func TestIterateRegexCharacterClassesMalformed(test *testing.T) {
	test.Parallel()
	// Unterminated class at EOF
	for _, pattern := range []string{"[abc", "[", `[\`, `\`} {
		ok := IterateRegexCharacterClasses(pattern, RegexFlags{}, func(start, end int) {
			// Only the verdict is asked about here, not the classes found.
		})
		if ok {
			test.Errorf("expected ok=false for %q", pattern)
		}
	}
}

// ---------------------------------------------------------------------------
// Layer 2: character class element parser
// ---------------------------------------------------------------------------

func parseClass(test *testing.T, pattern string, flags RegexFlags) []RegexCharacterElement {
	test.Helper()
	els, _, ok := ParseRegexCharacterClass(pattern, 0, flags)
	if !ok {
		test.Fatalf("ParseRegexCharacterClass(%q) failed", pattern)
	}
	return els
}

func TestParseRegexCharacterClassBasicChars(test *testing.T) {
	test.Parallel()
	els := parseClass(test, "[abc]", RegexFlags{})
	if len(els) != 3 {
		test.Fatalf("len=%d, want 3", len(els))
	}
	for index, want := range []uint32{'a', 'b', 'c'} {
		if els[index].Kind != RegexCharacterSingle || els[index].Value != want {
			test.Errorf("[%d] = %+v", index, els[index])
		}
	}
}

func TestParseRegexCharacterClassNegated(test *testing.T) {
	test.Parallel()
	// `[^abc]`: the `^` is consumed but does not appear as an element.
	els := parseClass(test, "[^abc]", RegexFlags{})
	if len(els) != 3 {
		test.Fatalf("len=%d, want 3", len(els))
	}
	if els[0].Value != 'a' || els[0].Start != 2 {
		test.Errorf("[0] = %+v", els[0])
	}
}

func TestParseRegexCharacterClassEmpty(test *testing.T) {
	test.Parallel()
	els := parseClass(test, "[]", RegexFlags{})
	if len(els) != 0 {
		test.Errorf("got %v, want empty", els)
	}
}

func TestParseRegexCharacterClassRange(test *testing.T) {
	test.Parallel()
	els := parseClass(test, "[a-z]", RegexFlags{})
	if len(els) != 1 {
		test.Fatalf("len=%d, want 1", len(els))
	}
	element := els[0]
	if element.Kind != RegexCharacterRange || element.Value != 'a' || element.Maximum != 'z' {
		test.Errorf("range = %+v", element)
	}
	if element.Start != 1 || element.End != 4 {
		test.Errorf("source span = %d..%d, want 1..4", element.Start, element.End)
	}
}

func TestParseRegexCharacterClassRangeWithEscape(test *testing.T) {
	test.Parallel()
	// `[\u0041-\u005A]`: range from A to Z via \uHHHH
	els := parseClass(test, `[\u0041-\u005A]`, RegexFlags{})
	if len(els) != 1 {
		test.Fatalf("len=%d, want 1", len(els))
	}
	if els[0].Kind != RegexCharacterRange || els[0].Value != 0x41 || els[0].Maximum != 0x5A {
		test.Errorf("got %+v", els[0])
	}
}

func TestParseRegexCharacterClassDashAtBoundary(test *testing.T) {
	test.Parallel()
	// `[-a]`: leading `-` is literal
	els := parseClass(test, "[-a]", RegexFlags{})
	if len(els) != 2 || els[0].Value != '-' || els[1].Value != 'a' {
		test.Errorf("got %+v", els)
	}
	// `[a-]`: trailing `-` is literal
	els = parseClass(test, "[a-]", RegexFlags{})
	if len(els) != 2 || els[0].Value != 'a' || els[1].Value != '-' {
		test.Errorf("got %+v", els)
	}
}

func TestParseRegexCharacterClassHexEscapes(test *testing.T) {
	test.Parallel()
	els := parseClass(test, `[\x41\u0042\cI\n\t\\]`, RegexFlags{})
	wants := []uint32{0x41, 0x42, 0x09, '\n', '\t', '\\'}
	if len(els) != len(wants) {
		test.Fatalf("len=%d, want %d (got %+v)", len(els), len(wants), els)
	}
	for index, want := range wants {
		if els[index].Value != want {
			test.Errorf("[%d] value=%x want %x", index, els[index].Value, want)
		}
	}
}

func TestParseRegexCharacterClassUBraceUnderUFlag(test *testing.T) {
	test.Parallel()
	els := parseClass(test, `[\u{41}\u{1F44D}]`, RegexFlags{Unicode: true})
	if len(els) != 2 {
		test.Fatalf("len=%d, want 2", len(els))
	}
	if !els[0].IsUBrace || els[0].Value != 0x41 {
		test.Errorf("[0] = %+v", els[0])
	}
	if !els[1].IsUBrace || els[1].Value != 0x1F44D {
		test.Errorf("[1] = %+v", els[1])
	}
}

func TestParseRegexCharacterClassUBraceUnderNonUFlag(test *testing.T) {
	test.Parallel()
	// Non-u mode: `\u{41}` is treated as identity `u` then literal `{41}`.
	els := parseClass(test, `[\u{41}]`, RegexFlags{})
	if len(els) < 4 {
		test.Fatalf("len=%d, want >=4 (got %+v)", len(els), els)
	}
	if els[0].Value != 'u' {
		test.Errorf("[0] = %+v, want value='u'", els[0])
	}
}

func TestParseRegexCharacterClassSurrogatePairCollapse(test *testing.T) {
	test.Parallel()
	// Under u/v flag, `\uD83D\uDC4D` collapses to one element with astral value.
	els := parseClass(test, `[\uD83D\uDC4D]`, RegexFlags{Unicode: true})
	if len(els) != 1 {
		test.Fatalf("len=%d, want 1 (got %+v)", len(els), els)
	}
	if els[0].Value != 0x1F44D {
		test.Errorf("collapsed value = %x, want 1F44D", els[0].Value)
	}

	// Under non-u, they remain two units.
	els = parseClass(test, `[\uD83D\uDC4D]`, RegexFlags{})
	if len(els) != 2 {
		test.Fatalf("len=%d, want 2 (got %+v)", len(els), els)
	}
	if els[0].Value != 0xD83D || els[1].Value != 0xDC4D {
		test.Errorf("got %v", els)
	}
}

func TestParseRegexCharacterClassCharacterSetBreaker(test *testing.T) {
	test.Parallel()
	els := parseClass(test, `[a\db]`, RegexFlags{})
	wantKinds := []RegexCharacterElementKind{
		RegexCharacterSingle, RegexCharacterBreaker, RegexCharacterSingle,
	}
	if len(els) != len(wantKinds) {
		test.Fatalf("len=%d, want %d", len(els), len(wantKinds))
	}
	for index, wantKind := range wantKinds {
		if els[index].Kind != wantKind {
			test.Errorf("[%d].Kind = %v, want %v", index, els[index].Kind, wantKind)
		}
	}
}

func TestParseRegexCharacterClassPropertyEscape(test *testing.T) {
	test.Parallel()
	els := parseClass(test, `[\p{Letter}a]`, RegexFlags{Unicode: true})
	if len(els) != 2 || els[0].Kind != RegexCharacterBreaker || els[1].Value != 'a' {
		test.Errorf("got %+v", els)
	}
	if els[0].Start != 1 || els[0].End != 11 {
		test.Errorf("breaker span = %d..%d, want 1..11", els[0].Start, els[0].End)
	}
}

func TestParseRegexCharacterClassQuotedDisjunction(test *testing.T) {
	test.Parallel()
	els := parseClass(test, `[\q{abc}]`, RegexFlags{UnicodeSets: true})
	if len(els) != 1 || els[0].Kind != RegexCharacterBreaker {
		test.Errorf("got %+v", els)
	}
}

func TestParseRegexCharacterClassVFlagSetOperator(test *testing.T) {
	test.Parallel()
	els := parseClass(test, `[a--b]`, RegexFlags{UnicodeSets: true})
	wantKinds := []RegexCharacterElementKind{
		RegexCharacterSingle, RegexCharacterBreaker, RegexCharacterSingle,
	}
	if len(els) != len(wantKinds) {
		test.Fatalf("len=%d, want %d (got %+v)", len(els), len(wantKinds), els)
	}
	for index, wantKind := range wantKinds {
		if els[index].Kind != wantKind {
			test.Errorf("[%d].Kind = %v want %v", index, els[index].Kind, wantKind)
		}
	}

	els = parseClass(test, `[a&&b]`, RegexFlags{UnicodeSets: true})
	if len(els) != 3 || els[1].Kind != RegexCharacterBreaker {
		test.Errorf("&& got %+v", els)
	}
}

func TestParseRegexCharacterClassVFlagNestedAsBreaker(test *testing.T) {
	test.Parallel()
	// `[a[b]c]` under v flag: nested `[b]` appears as a breaker
	els := parseClass(test, "[a[b]c]", RegexFlags{UnicodeSets: true})
	if len(els) != 3 {
		test.Fatalf("len=%d (got %+v)", len(els), els)
	}
	if els[1].Kind != RegexCharacterBreaker {
		test.Errorf("[1] should be breaker: %+v", els[1])
	}
}

func TestParseRegexCharacterClassBackspaceBInClass(test *testing.T) {
	test.Parallel()
	// Inside class, `\b` is U+0008.
	els := parseClass(test, `[\b]`, RegexFlags{})
	if len(els) != 1 || els[0].Value != 0x08 {
		test.Errorf("got %+v", els)
	}
}

func TestParseRegexCharacterClassRawAstral(test *testing.T) {
	test.Parallel()
	// Raw 👍 in a class. Under non-u, this is a single-element single-rune
	// pattern (4 UTF-8 bytes); a JavaScript runtime's matcher would see it as 2
	// surrogate code units, but we leave that responsibility to the caller
	// (e.g. the misleading-character-class rule passes string-literal data
	// already split into surrogates by ParseJSStringLiteralSource).
	els := parseClass(test, "[\U0001F44D]", RegexFlags{})
	if len(els) != 1 {
		test.Fatalf("len=%d", len(els))
	}
	if els[0].Value != 0x1F44D {
		test.Errorf("value=%x", els[0].Value)
	}
}

func TestParseRegexCharacterClassPosition(test *testing.T) {
	test.Parallel()
	// Cohere Start/End are byte offsets within the original pattern.
	els, end, ok := ParseRegexCharacterClass("foo[ab]bar", 3, RegexFlags{})
	if !ok {
		test.Fatal("parse failed")
	}
	if end != 7 {
		test.Errorf("end=%d, want 7", end)
	}
	if len(els) != 2 {
		test.Fatalf("len=%d, want 2", len(els))
	}
	if els[0].Start != 4 || els[0].End != 5 {
		test.Errorf("[0] span = %d..%d, want 4..5", els[0].Start, els[0].End)
	}
	if els[1].Start != 5 || els[1].End != 6 {
		test.Errorf("[1] span = %d..%d, want 5..6", els[1].Start, els[1].End)
	}
}

func TestParseRegexCharacterClassWithEnd(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name    string
		pattern string
		flags   RegexFlags
	}{
		{name: "prefixed class", pattern: "before[ab\\u0043]after"},
		{name: "empty", pattern: "[]"},
		{name: "negated empty", pattern: "[^]", flags: RegexFlags{Unicode: true}},
		{name: "negated", pattern: "[^a-z\\d]"},
		{name: "escaped bracket", pattern: `[a\]b]`},
		{name: "raw astral", pattern: "[A👍B]"},
		{name: "unicode code point", pattern: `[\u{1F44D}A]`, flags: RegexFlags{Unicode: true}},
		{name: "unicode property", pattern: `[\p{Letter}A]`, flags: RegexFlags{Unicode: true}},
		{name: "unicode sets nested", pattern: `[[a-z]--[\q{x|y}]]`, flags: RegexFlags{UnicodeSets: true}},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			assertKnownEndParserParity(test, testCase.pattern, testCase.flags)
		})
	}

	pattern := "[a]x]"
	if _, _, ok := ParseRegexCharacterClassWithEnd(pattern, -1, 3, RegexFlags{}); ok {
		test.Fatal("negative start unexpectedly succeeded")
	}
	if _, _, ok := ParseRegexCharacterClassWithEnd(pattern, 0, len(pattern)+1, RegexFlags{}); ok {
		test.Fatal("out-of-range end unexpectedly succeeded")
	}
	if _, _, ok := ParseRegexCharacterClassWithEnd(pattern, 0, 2, RegexFlags{}); ok {
		test.Fatal("end before closing bracket unexpectedly succeeded")
	}
	if _, _, ok := ParseRegexCharacterClassWithEnd(pattern, 0, len(pattern), RegexFlags{}); ok {
		test.Fatal("a later unrelated closing bracket unexpectedly matched")
	}
}

func FuzzParseRegexCharacterClassWithEndParity(fuzz *testing.F) {
	for _, seed := range []string{
		"",
		"[]",
		"[^]",
		"before[abc]after",
		`[\]\-\u0041]`,
		`[\uD83D\uDC4D]`,
		`[[a-z]--[\q{x|y}]]`,
		`[0-[]]`,
		`[unterminated`,
		string([]byte{'[', 0xff, ']'}),
	} {
		for mode := range uint8(3) {
			fuzz.Add(seed, mode)
		}
	}

	fuzz.Fuzz(func(test *testing.T, pattern string, mode uint8) {
		if len(pattern) > 4<<10 {
			test.Skip()
		}
		var flags RegexFlags
		switch mode % 3 {
		case 1:
			flags.Unicode = true
		case 2:
			flags.UnicodeSets = true
		}
		assertKnownEndParserParity(test, pattern, flags)
	})
}

func assertKnownEndParserParity(test *testing.T, pattern string, flags RegexFlags) {
	test.Helper()
	IterateRegexCharacterClasses(pattern, flags, func(start, end int) {
		got, gotEnd, gotOk := ParseRegexCharacterClassWithEnd(pattern, start, end, flags)
		want, wantEnd, wantOk := ParseRegexCharacterClass(pattern, start, flags)
		// The old entry point can accept a prefix ending at an inner `]`
		// even though the boundary scanner correctly found a later matching
		// bracket (for example `[0-[]]` in v mode). The known-end entry point
		// intentionally rejects that inconsistent parse.
		if wantOk && wantEnd != end {
			if gotOk {
				test.Fatalf(
					"known-end parse accepted mismatched end for pattern %q, flags %+v, range [%d,%d): got (%+v, %d)",
					pattern, flags, start, end, got, gotEnd,
				)
			}
			return
		}
		if gotOk != wantOk || gotEnd != wantEnd || !reflect.DeepEqual(got, want) {
			test.Fatalf(
				"known-end parse mismatch for pattern %q, flags %+v, range [%d,%d): got (%+v, %d, %v), want (%+v, %d, %v)",
				pattern, flags, start, end, got, gotEnd, gotOk, want, wantEnd, wantOk,
			)
		}
	})
}

func TestParseRegexCharacterClassRangeWithDashChain(test *testing.T) {
	test.Parallel()
	// `[a-b-c]`: `a-b` range, then `-`, then `c`
	els := parseClass(test, "[a-b-c]", RegexFlags{})
	if len(els) != 3 {
		test.Fatalf("len=%d (got %+v)", len(els), els)
	}
	if els[0].Kind != RegexCharacterRange || els[0].Value != 'a' || els[0].Maximum != 'b' {
		test.Errorf("[0] = %+v", els[0])
	}
	if els[1].Kind != RegexCharacterSingle || els[1].Value != '-' {
		test.Errorf("[1] = %+v", els[1])
	}
	if els[2].Kind != RegexCharacterSingle || els[2].Value != 'c' {
		test.Errorf("[2] = %+v", els[2])
	}
}
