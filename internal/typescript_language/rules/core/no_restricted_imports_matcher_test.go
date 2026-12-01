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

// noRestrictedImportsGlobGroup is one `group` configuration from upstream's corpus, with every specifier the
// installed `ignore` package matched against it.
type noRestrictedImportsGlobGroup struct {
	group         []string
	caseSensitive bool
	matches       []string
}

// noRestrictedImportsCorpusSpecifiers is every module specifier in upstream's corpus.
var noRestrictedImportsCorpusSpecifiers = []string{
	"os", "fs", "path", "async", "foo", "foo/bar", "../foo", "/foo", "../../my/relative-module", "foo/baz", "bar",
	"mod", "react-native", "#foo/bar", "foo-bar-baz", "FOO", "@app/api", "@app/api/bar", "@app/api/baz",
	"@app/api/enums/foo", "@app/api/enums", "import-foo", "import1/private/bar", "./types", "import2/private/bar",
	"import/private/bar", "import1/private", "import1", "import1/private/foo", "import1/private-package",
	"@typescript-eslint/utils/dist/ts-eslint", "restricted-path",
}

// noRestrictedImportsAdversarialSpecifiers are the adversarial table's twenty specifiers, in the shapes upstream's
// corpus never tries.
var noRestrictedImportsAdversarialSpecifiers = []string{
	"./types", "./foo", "./foo/bar", "../foo", "../../foo", "foo/", "foo//bar", "a/b/c/foo", "FOO/BAR", "foo.bar",
	".foo", "foo.", "x/foo/y", "/foo/bar", ".", "..", "foo/bar/baz", "Foo", "#foo", "\\#foo",
}

// noRestrictedImportsGlobGroups is every `group` configuration in upstream's corpus, with what it matched.
//
// Measured by driving `ignore({allowRelativePaths: true, ignorecase: !caseSensitive}).add(group)` from the
// eslint 10.8.1 dependency tree over every specifier in noRestrictedImportsCorpusSpecifiers and
// noRestrictedImportsAdversarialSpecifiers, never by reading the package's documentation. `matches` names each
// specifier of either list the package answered true for, and it answered false for every other.
var noRestrictedImportsGlobGroups = []noRestrictedImportsGlobGroup{
	{[]string{"foo/c*"}, false, nil},
	{[]string{"../foo"}, false, []string{"../foo"}},
	{[]string{"notFoo"}, false, nil},
	{[]string{"foo/*", "!foo/bar"}, false, []string{"foo/baz"}},
	{[]string{"FOO"}, true, []string{"FOO", "FOO/BAR"}},
	{[]string{"**/my/relative-module"}, false, []string{"../../my/relative-module"}},
	{[]string{"foo"}, false, []string{
		"foo", "foo/bar", "../foo", "/foo", "foo/baz", "FOO", "@app/api/enums/foo", "import1/private/foo", "./foo",
		"./foo/bar", "../../foo", "foo/", "foo//bar", "a/b/c/foo", "FOO/BAR", "x/foo/y", "/foo/bar", "foo/bar/baz",
		"Foo",
	}},
	{[]string{"bar"}, false, []string{
		"foo/bar", "bar", "#foo/bar", "@app/api/bar", "import1/private/bar", "import2/private/bar",
		"import/private/bar", "./foo/bar", "foo//bar", "FOO/BAR", "/foo/bar", "foo/bar/baz",
	}},
	{[]string{"foo/bar", "foo/baz"}, false, []string{"foo/bar", "foo/baz", "FOO/BAR", "foo/bar/baz"}},
	{[]string{"foo/bar"}, false, []string{"foo/bar", "FOO/BAR", "foo/bar/baz"}},
	{[]string{"FOO"}, false, []string{
		"foo", "foo/bar", "../foo", "/foo", "foo/baz", "FOO", "@app/api/enums/foo", "import1/private/foo", "./foo",
		"./foo/bar", "../../foo", "foo/", "foo//bar", "a/b/c/foo", "FOO/BAR", "x/foo/y", "/foo/bar", "foo/bar/baz",
		"Foo",
	}},
	{[]string{"foo/*", "!foo/baz"}, false, []string{"foo/bar", "FOO/BAR", "foo/bar/baz"}},
	{[]string{"\\#foo"}, false, []string{"#foo/bar", "#foo"}},
	{[]string{"**"}, false, []string{
		"os", "fs", "path", "async", "foo", "foo/bar", "../foo", "/foo", "../../my/relative-module", "foo/baz",
		"bar", "mod", "react-native", "#foo/bar", "foo-bar-baz", "FOO", "@app/api", "@app/api/bar", "@app/api/baz",
		"@app/api/enums/foo", "@app/api/enums", "import-foo", "import1/private/bar", "./types",
		"import2/private/bar", "import/private/bar", "import1/private", "import1", "import1/private/foo",
		"import1/private-package", "@typescript-eslint/utils/dist/ts-eslint", "restricted-path", "./foo",
		"./foo/bar", "../../foo", "foo/", "foo//bar", "a/b/c/foo", "FOO/BAR", "foo.bar", ".foo", "foo.", "x/foo/y",
		"/foo/bar", ".", "..", "foo/bar/baz", "Foo", "#foo", "\\#foo",
	}},
	{[]string{"**/*-*-baz"}, false, []string{"foo-bar-baz"}},
	{[]string{"mod"}, false, []string{"mod"}},
	{[]string{"foo-bar-baz"}, false, []string{"foo-bar-baz"}},
	{[]string{"foo/*"}, false, []string{"foo/bar", "foo/baz", "FOO/BAR", "foo/bar/baz"}},
	{[]string{"*/bar"}, false, []string{"foo/bar", "#foo/bar", "FOO/BAR", "foo/bar/baz"}},
	{[]string{"import1/private/*", "import2/*", "!import2/good"}, false, []string{
		"import1/private/bar", "import2/private/bar", "import1/private/foo",
	}},
	{[]string{"import1/private/*"}, false, []string{"import1/private/bar", "import1/private/foo"}},
	{[]string{"import2/*", "!import2/good"}, false, []string{"import2/private/bar"}},
	{[]string{"fail"}, false, nil},
	{[]string{"import2/private/*"}, false, []string{"import2/private/bar"}},
	{[]string{"import/private/*"}, false, []string{"import/private/bar"}},
	{[]string{"f*"}, false, []string{
		"fs", "foo", "foo/bar", "../foo", "/foo", "foo/baz", "foo-bar-baz", "FOO", "@app/api/enums/foo",
		"import1/private/foo", "./foo", "./foo/bar", "../../foo", "foo/", "foo//bar", "a/b/c/foo", "FOO/BAR",
		"foo.bar", "foo.", "x/foo/y", "/foo/bar", "foo/bar/baz", "Foo",
	}},
	{[]string{"@typescript-eslint/utils/dist/*"}, false, []string{"@typescript-eslint/utils/dist/ts-eslint"}},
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

	cases, matching := noRestrictedImportsGlobCross(noRestrictedImportsCorpusSpecifiers)
	if len(cases) != 864 {
		test.Fatalf("expected 864 measured pairs from the corpus cross product, have %d", len(cases))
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
		// does. Measured false against the installed `ignore`, and true under a matcher that trimmed
		// `./` off the candidate. `["foo/bar"]` and `["foo/*"]` against `./foo/bar` answer the same
		// way, and the adversarial cross product asks them.
		noRestrictedImportsGlobCase{[]string{"a/b/c"}, false, "./a/b/c", false},
		noRestrictedImportsGlobCase{[]string{"**/x"}, false, "./a/x", true},

		// gitignore's comment and escape grammar. A bare `#` opens a comment, so `#foo` is not a
		// pattern at all and matches nothing; `\#` and `\!` escape a leading `#` and `!` into
		// literals. Upstream's corpus carries only `\#foo`, which a matcher can get right while
		// treating a bare `#foo` as a literal too -- and then a project that wrote a comment gets a
		// restriction it did not ask for. Measured against the installed `ignore`. `\#foo` itself is a
		// corpus group, so the cross products ask its pairs.
		noRestrictedImportsGlobCase{[]string{"#foo"}, false, "#foo", false},
		noRestrictedImportsGlobCase{[]string{"#foo"}, false, "foo", false},
		noRestrictedImportsGlobCase{[]string{"#foo"}, false, "#foo/bar", false},
		noRestrictedImportsGlobCase{[]string{`\!foo`}, false, "!foo", true},
		noRestrictedImportsGlobCase{[]string{`\!foo`}, false, "foo", false},

		// A blank entry carries no rule, and one beside a real pattern must not disable it.
		noRestrictedImportsGlobCase{[]string{"", "foo"}, false, "foo", true},
		noRestrictedImportsGlobCase{[]string{"   "}, false, "foo", false},
	)

	// A second, adversarial table: the same 27 group configurations crossed with twenty specifiers
	// upstream's corpus never contains -- `./foo`, `../../foo`, `foo/`, `foo//bar`, a bare `.`, a
	// leading `#`, a trailing dot, a case-flipped name. 540 more pairs, 76 of them matching.
	//
	// This exists because the corpus-derived table above cannot see an anchoring or prefix error:
	// every specifier in it is a well-formed module name, so a matcher can be wrong about `./foo`
	// and `foo/` while agreeing on all 868. It found three defects that the first table and all 263
	// rule rows had passed:
	//
	//	a `./` trim on the candidate      made ["foo/bar"] match "./foo/bar", which is false
	//	a `./` trim on the pattern        made ["./types"] match "types", which is false
	//	`*` allowed to match nothing      made ["foo/*"] match "foo/" and "foo//bar"
	//
	// The third is the subtle one: `*` genuinely is zero-or-more here -- `f*` matches bare `f` --
	// so the constraint that fixed it is on the segment rather than on the wildcard.
	adversarial, adversarialMatching := noRestrictedImportsGlobCross(noRestrictedImportsAdversarialSpecifiers)
	if len(adversarial) != 540 || adversarialMatching != 76 {
		test.Fatalf("expected 540 adversarial pairs, 76 of them matching, have %d and %d",
			len(adversarial), adversarialMatching)
	}
	cases = append(cases, adversarial...)

	// Every table's rows are counted after merging, so a block deleted or half-pasted fails here
	// rather than leaving a suite that passes on whatever survived.
	if len(cases) != 1419 {
		test.Fatalf("expected 1419 pairs across all three tables, have %d", len(cases))
	}
	merged := 0
	for _, testCase := range cases {
		if testCase.wantIgnores {
			merged++
		}
	}
	if merged != 172 {
		test.Fatalf("expected 172 matching pairs across all three tables, have %d", merged)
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

// noRestrictedImportsGlobCross crosses every group configuration with specifiers, in that order, wanting a match
// exactly where the group lists the specifier, and returns the pairs and how many of them match.
func noRestrictedImportsGlobCross(specifiers []string) ([]noRestrictedImportsGlobCase, int) {
	cases := make([]noRestrictedImportsGlobCase, 0, len(noRestrictedImportsGlobGroups)*len(specifiers))
	matching := 0
	for _, measured := range noRestrictedImportsGlobGroups {
		for _, specifier := range specifiers {
			wantIgnores := slices.Contains(measured.matches, specifier)
			if wantIgnores {
				matching++
			}
			cases = append(cases,
				noRestrictedImportsGlobCase{measured.group, measured.caseSensitive, specifier, wantIgnores})
		}
	}
	return cases, matching
}
