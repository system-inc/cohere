package core

import (
	"slices"
	"testing"
)

// noRestrictedImportsGlobCase is one (group, specifier) pair and what the installed `ignore` package
// answered for it.
type noRestrictedImportsGlobCase struct {
	group         []string
	caseSensitive bool
	source        string
	wantIgnores   bool
}

// TestNoRestrictedImportsGlobMatchesTheIgnorePackage is the differential this matcher exists to pass.
//
// The table is the cross product of every `group` configuration in upstream's corpus with every
// module specifier that appears in it, driven through the real `ignore` package at the version ESLint
// 10.8.1 depends on. That is deliberately wider than the corpus itself: the corpus pairs each group
// with the two or three specifiers its author was thinking about, and a matcher can pass all of those
// while being wrong about where a pattern anchors. Crossing them asks 864 questions instead of 27.
//
// 90 of the 864 pairs match. That ratio is the control: a matcher that answered false everywhere
// would fail 90 rows, and one that answered true everywhere would fail 774, so neither degenerate
// answer can pass.
func TestNoRestrictedImportsGlobMatchesTheIgnorePackage(test *testing.T) {
	test.Parallel()

	cases := noRestrictedImportsGlobCases()

	if len(cases) != 864 {
		test.Fatalf("expected 864 measured pairs from the corpus cross product, have %d", len(cases))
	}
	matching := 0
	for _, testCase := range cases {
		if testCase.wantIgnores {
			matching++
		}
	}
	if matching != 90 {
		test.Fatalf("expected 90 matching pairs, have %d", matching)
	}

	// Four pairs the cross product cannot supply, because the only `./`-prefixed specifier in
	// upstream's corpus is tested against `**`, which matches everything and therefore cannot tell a
	// matcher that normalises the prefix from one that does not.
	//
	// `ignore` strips a leading `./` before matching, measured directly at the version ESLint 10.8.1
	// depends on: `ignore().add(["types"]).ignores("./types")` is true. A mutation removing that trim
	// survived the whole 864-pair table and the whole 263-row rule corpus.
	cases = append(cases,
		noRestrictedImportsGlobCase{[]string{"types"}, false, "./types", true},
		noRestrictedImportsGlobCase{[]string{"types"}, false, "types", true},
		noRestrictedImportsGlobCase{[]string{"./types"}, false, "./types", true},
		// `./types` as a pattern contains a slash, so it anchors and does not match bare `types`.
		// Measured false. A trim on the pattern side made it true.
		noRestrictedImportsGlobCase{[]string{"./types"}, false, "types", false},
		noRestrictedImportsGlobCase{[]string{"./types"}, false, "a/types", false},
		noRestrictedImportsGlobCase{[]string{"other"}, false, "./types", false},
		// The asymmetry: an anchored pattern does not absorb a `./` prefix, where an unanchored one
		// does. All three of these were measured false against the installed `ignore`, and all three
		// were true under a matcher that trimmed `./` off the candidate.
		noRestrictedImportsGlobCase{[]string{"foo/bar"}, false, "./foo/bar", false},
		noRestrictedImportsGlobCase{[]string{"foo/*"}, false, "./foo/bar", false},
		noRestrictedImportsGlobCase{[]string{"a/b/c"}, false, "./a/b/c", false},
		noRestrictedImportsGlobCase{[]string{"**/x"}, false, "./a/x", true},

		// gitignore's comment and escape grammar. A bare `#` opens a comment, so `#foo` is not a
		// pattern at all and matches nothing; `\#` and `\!` escape a leading `#` and `!` into
		// literals. Upstream's corpus carries only `\#foo`, which a matcher can get right while
		// treating a bare `#foo` as a literal too -- and then a project that wrote a comment gets a
		// restriction it did not ask for. Measured against the installed `ignore`.
		noRestrictedImportsGlobCase{[]string{"#foo"}, false, "#foo", false},
		noRestrictedImportsGlobCase{[]string{"#foo"}, false, "foo", false},
		noRestrictedImportsGlobCase{[]string{"#foo"}, false, "#foo/bar", false},
		noRestrictedImportsGlobCase{[]string{`\#foo`}, false, "#foo", true},
		noRestrictedImportsGlobCase{[]string{`\#foo`}, false, "foo", false},
		noRestrictedImportsGlobCase{[]string{`\#foo`}, false, "#foo/bar", true},
		noRestrictedImportsGlobCase{[]string{`\!foo`}, false, "!foo", true},
		noRestrictedImportsGlobCase{[]string{`\!foo`}, false, "foo", false},

		// A blank entry carries no rule, and one beside a real pattern must not disable it.
		noRestrictedImportsGlobCase{[]string{"", "foo"}, false, "foo", true},
		noRestrictedImportsGlobCase{[]string{"   "}, false, "foo", false},
	)

	// A second, adversarial table, in the file beside this one with the note on why it exists.
	cases = append(cases, noRestrictedImportsAdversarialGlobCases()...)

	// Every table's rows are counted after merging, so a block deleted or half-pasted fails here
	// rather than leaving a suite that passes on whatever survived.
	if len(cases) != 1424 {
		test.Fatalf("expected 1424 pairs across all three tables, have %d", len(cases))
	}
	merged := 0
	for _, testCase := range cases {
		if testCase.wantIgnores {
			merged++
		}
	}
	if merged != 174 {
		test.Fatalf("expected 174 matching pairs across all three tables, have %d", merged)
	}

	for _, testCase := range cases {
		matcher, ok := noRestrictedImportsCompileGroup(testCase.group, testCase.caseSensitive)
		if !ok {
			test.Errorf("group %v did not compile", testCase.group)
			continue
		}
		if got := matcher.Ignores(testCase.source, nil); got != testCase.wantIgnores {
			test.Errorf("group %v (caseSensitive %v) against %q: got %v, want %v",
				testCase.group, testCase.caseSensitive, testCase.source, got, testCase.wantIgnores)
		}
	}
}

// noRestrictedImportsGlobCases is the measured table.
//
// Produced by driving `ignore({allowRelativePaths: true, ignorecase: !caseSensitive}).add(group)`
// from the eslint 10.8.1 dependency tree over every pair, never by reading the package's
// documentation.
func noRestrictedImportsGlobCases() []noRestrictedImportsGlobCase {
	// The rows live in the files beside this one, split by the rule tester whose rows first carry
	// each group configuration, and joined here in their original order.
	return slices.Concat(
		noRestrictedImportsJavaScriptGlobCases(),
		noRestrictedImportsTypeScriptGlobCases(),
	)
}
