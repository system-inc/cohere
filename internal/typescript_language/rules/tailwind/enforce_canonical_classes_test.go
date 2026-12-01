package tailwind

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/vendored"
)

// The fixture corpus is the one the migration earned, and every entry in it was a real finding at
// some point. Several are the specific finding a cheaper approach silently lost.
//
// # Why every fixture here runs through a program
//
// Same reason `enforce_consistent_class_order_test.go` and `no_unknown_classes_test.go` give. The
// rule now reads the live design system to split a class into root and value, so it declares
// `ProgramReads` and returns nil listeners when the Program is nil. `rule_testing.Run` hands it exactly
// that, so a fixture left on it would exercise the nil-Program branch: the reporting half fails
// loudly and the silent half passes while proving nothing.
//
// `TestCanonicalFixturesActuallyRan` is what stops the converted file from going green on nothing in
// the other direction, where the walk for an installed tailwindcss finds none and every fixture
// skips while `go test` prints ok.

// runCanonicalFixture runs the rule against a one-file program that has a real design system.
//
// The fixture stylesheet declares no tokens of its own. Unlike `no-unknown-classes`, whose whole
// subject is what a repository adds, this rule's subject is the collapse families, and those are
// framework facts: 44 on ahra and 44 on www-connected-app, with none on either side alone.
func runCanonicalFixture(test *testing.T, fileName string, source string) rule_testing.Result {
	test.Helper()
	return runCanonicalFixtureWithOptions(test, fileName, source, nil)
}

// runCanonicalFixtureWithOptions is runCanonicalFixture for the cases that configure the ignore list.
func runCanonicalFixtureWithOptions(
	test *testing.T,
	fileName string,
	source string,
	options *EnforceCanonicalClassesOptions,
) rule_testing.Result {
	test.Helper()
	return runCanonicalFixtureWithStylesheet(test, fileName, source, `@import "tailwindcss";`, options)
}

// runCanonicalFixtureWithStylesheet is runCanonicalFixtureWithOptions over a stylesheet the case writes,
// for the cases whose subject is what a repository declares on top of the framework.
func runCanonicalFixtureWithStylesheet(
	test *testing.T,
	fileName string,
	source string,
	stylesheet string,
	options *EnforceCanonicalClassesOptions,
) rule_testing.Result {
	test.Helper()
	return runCanonicalFixtureWithStylesheets(
		test, fileName, source, map[string]string{unknownFixtureStylesheetPath: stylesheet}, options)
}

// runCanonicalFixtureWithStylesheets is runCanonicalFixtureWithStylesheet over several stylesheets, each
// at its path in the fixture, for a theme split across files that import one another.
func runCanonicalFixtureWithStylesheets(
	test *testing.T,
	fileName string,
	source string,
	stylesheets map[string]string,
	options *EnforceCanonicalClassesOptions,
) rule_testing.Result {
	test.Helper()

	packageRoot := unknownFixturePackageRoot(test)
	if packageRoot == "" {
		test.Skip("no installed tailwindcss on this machine, so the rule's design system cannot be " +
			"built and these fixtures would measure a decline rather than a collapse")
	}

	files := map[string]string{fileName: source}
	for path, stylesheet := range stylesheets {
		files[path] = stylesheet
	}
	plantPackage := func(root string) {
		modules := filepath.Join(root, "node_modules")
		if createDirectoryError := os.MkdirAll(modules, 0o755); createDirectoryError != nil {
			test.Fatalf("creating the fixture node_modules: %v", createDirectoryError)
		}
		if symlinkError := os.Symlink(packageRoot, filepath.Join(modules, "tailwindcss")); symlinkError != nil {
			test.Fatalf("linking the installed tailwindcss into the fixture: %v", symlinkError)
		}
	}

	if options == nil {
		return rule_testing.RunTypedFilesWithSetup(test, EnforceCanonicalClasses, files, fileName, plantPackage)
	}
	return rule_testing.RunTypedFilesWithSetupAndOptions(
		test, EnforceCanonicalClasses, files, fileName, *options, plantPackage)
}

func TestEnforceCanonicalClassesReportsCollapses(test *testing.T) {
	test.Parallel()
	testCases := []struct {
		name     string
		fileName string
		source   string
		wantIds  []string
	}{
		{
			name:     "padding axes",
			fileName: "Component.tsx",
			source:   `const element = <div className="px-4 py-4" />;`,
			wantIds:  []string{"canonicalCollapse"},
		},
		{
			// Different CSS properties merging into a shorthand. Filtering pairs by declared property
			// family measured fifteen times faster and silently stopped reporting this.
			name:     "width and height into size",
			fileName: "Component.tsx",
			source:   `const element = <div className="w-8 h-8" />;`,
			wantIds:  []string{"canonicalCollapse"},
		},
		{
			// Roots with no value at all. A dash-splitter reads `border-l` as root `border` value
			// `l` and stops reporting this.
			name:     "border edges",
			fileName: "Component.tsx",
			source:   `const element = <div className="border-l border-r" />;`,
			wantIds:  []string{"canonicalCollapse"},
		},
		{
			// A named scale rather than a numeric one, which the generator's first probe could not
			// reach at all.
			name:     "rounded corners",
			fileName: "Component.tsx",
			source:   `const element = <div className="rounded-tl-md rounded-tr-md" />;`,
			wantIds:  []string{"canonicalCollapse"},
		},
		{
			name:     "gap axes",
			fileName: "Component.tsx",
			source:   `const element = <div className="gap-x-2 gap-y-2" />;`,
			wantIds:  []string{"canonicalCollapse"},
		},
		{
			// Variants match on both sides, so the merge is allowed and carries the variant through.
			name:     "collapse under a shared variant",
			fileName: "Component.tsx",
			source:   `const element = <div className="sm:px-4 sm:py-4" />;`,
			wantIds:  []string{"canonicalCollapse"},
		},
		{
			// Negative roots are their own roots rather than a sign flag on a positive one.
			name:     "negative margins",
			fileName: "Component.tsx",
			source:   `const element = <div className="-mt-1 -mb-1" />;`,
			wantIds:  []string{"canonicalCollapse"},
		},
		{
			// Arbitrary values merge like named ones, as long as both sides carry the same value.
			name:     "arbitrary values",
			fileName: "Component.tsx",
			source:   `const element = <div className="px-[3px] py-[3px]" />;`,
			wantIds:  []string{"canonicalCollapse"},
		},
		{
			// Recursion: three merges to reach `m-1`, reported as three steps. Tailwind reports one
			// finding for the whole set; reporting each step is more actionable and does not change
			// what the author has to do.
			name:     "four margins collapse through three steps",
			fileName: "Component.tsx",
			source:   `const element = <div className="mt-1 mb-1 ml-1 mr-1" />;`,
			wantIds:  []string{"canonicalCollapse", "canonicalCollapse", "canonicalCollapse"},
		},
		{
			name:     "on a callee surface",
			fileName: "Component.tsx",
			source:   `const merged = cn('px-4 py-4');`,
			wantIds:  []string{"canonicalCollapse"},
		},
		{
			name:     "on a variable surface",
			fileName: "Styles.ts",
			source:   `const className = 'w-8 h-8';`,
			wantIds:  []string{"canonicalCollapse"},
		},
		{
			// Unrelated neighbours must not prevent the merge or join it.
			name:     "collapse among other classes",
			fileName: "Component.tsx",
			source:   `const element = <div className="flex px-4 items-center py-4 gap-2" />;`,
			wantIds:  []string{"canonicalCollapse"},
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runCanonicalFixture(test, testCase.fileName, testCase.source)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// TestCanonicalCollapsesReportAtTheFirstClass pins where a plain literal's collapse finding sits: on the
// first written class the collapse stands for, where it used to cover the whole literal (classFindingCase
// says how upstream 4.11.0 was measured). Upstream reports one finding per class taking part, `w-4 h-4`
// at `w-4` and at `h-4`, the first carrying the fix; this reports one per collapse, where upstream's
// first sits, and the count is #spttmkt's.
func TestCanonicalCollapsesReportAtTheFirstClass(test *testing.T) {
	test.Parallel()
	testCases := []classFindingCase{
		{
			name:    "a pair after another class",
			source:  `const element = <div className="px-2 w-4 h-4" />;`,
			covered: []string{"w-4"},
		},
		{
			// The first written, not the first the family names: upstream reports `h-4` first here.
			name:    "a pair written in the other order",
			source:  `const element = <div className="h-4 w-4" />;`,
			covered: []string{"h-4"},
		},
		{
			// Three steps, each at the first written class it stands for, so the last, `my-1` and `mx-1`
			// into `m-1`, sits on `mt-1`. Upstream reports `mt-1`, `mb-1`, `ml-1` and `mr-1`.
			name:    "a collapse through three steps",
			source:  `const element = <div className="mt-1 mb-1 ml-1 mr-1" />;`,
			covered: []string{"mt-1", "ml-1", "mt-1"},
		},
		{
			name:    "a template without holes across two lines",
			source:  "const element = <div className={`px-2\n    w-4 h-4`} />;",
			covered: []string{"w-4"},
		},
		{
			// The fallback: upstream reports `w-4` and `h-4` here, each at its raw columns.
			name:    "a literal with an escape",
			source:  `const element = <div className={"w-4 h-4 \u0020px-2"} />;`,
			covered: []string{`w-4 h-4 \u0020px-2`},
		},
	}
	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			expectFindingsCover(test, runCanonicalFixture(test, "Component.tsx", testCase.source), testCase.covered)
		})
	}
}

// The clean half. The near-misses are the load-bearing ones: each differs from a real collapse in
// exactly one of the three preconditions, and relaxing any of them reports correct code.
func TestEnforceCanonicalClassesStaysSilent(test *testing.T) {
	test.Parallel()
	testCases := []struct {
		name     string
		fileName string
		source   string
	}{
		{
			// Values differ, so nothing merges.
			name:     "different values",
			fileName: "Component.tsx",
			source:   `const element = <div className="px-4 py-2" />;`,
		},
		{
			name:     "different values on width and height",
			fileName: "Component.tsx",
			source:   `const element = <div className="w-8 h-4" />;`,
		},
		{
			// Variants differ, so the two apply in different states and cannot merge.
			name:     "one side carries a variant",
			fileName: "Component.tsx",
			source:   `const element = <div className="px-4 sm:py-4" />;`,
		},
		{
			// Importance differs.
			name:     "one side is important",
			fileName: "Component.tsx",
			source:   `const element = <div className="px-4 py-4!" />;`,
		},
		{
			// Roots that are not a family, however similar they look.
			name:     "unrelated roots",
			fileName: "Component.tsx",
			source:   `const element = <div className="ml-2 pt-2" />;`,
		},
		{
			name:     "single class",
			fileName: "Component.tsx",
			source:   `const element = <div className="ml-2" />;`,
		},
		{
			name:     "statics",
			fileName: "Component.tsx",
			source:   `const element = <div className="flex items-center truncate" />;`,
		},
		{
			// A collapse is not a duplicate: `space-x-2` alone has nothing to merge with.
			name:     "no pair present",
			fileName: "Component.tsx",
			source:   `const element = <div className="space-x-2 text-left" />;`,
		},
		{
			name:     "unrelated attribute",
			fileName: "Component.tsx",
			source:   `const element = <div title="px-4 py-4" />;`,
		},
		{
			name:     "unrelated callee",
			fileName: "Component.tsx",
			source:   `const value = someOtherFunction('px-4 py-4');`,
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runCanonicalFixture(test, testCase.fileName, testCase.source)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestCanonicalMessageNamesTheShorterSpelling checks the part an author acts on.
//
// A finding that says only "these collapse" leaves the reader to work out into what, which for
// `w-8 h-8` is `size-8` and is not guessable from the class names.
func TestCanonicalMessageNamesTheShorterSpelling(test *testing.T) {
	test.Parallel()
	testCases := []struct {
		source string
		want   string
	}{
		{source: `const element = <div className="px-4 py-4" />;`, want: "p-4"},
		{source: `const element = <div className="w-8 h-8" />;`, want: "size-8"},
		{source: `const element = <div className="border-l border-r" />;`, want: "border-x"},
		{source: `const element = <div className="sm:px-4 sm:py-4" />;`, want: "sm:p-4"},
		{source: `const element = <div className="px-[3px] py-[3px]" />;`, want: "p-[3px]"},
		{source: `const element = <div className="rounded-tl-md rounded-tr-md" />;`, want: "rounded-t-md"},
	}

	for _, testCase := range testCases {
		test.Run(testCase.want, func(test *testing.T) {
			test.Parallel()
			result := runCanonicalFixture(test, "Component.tsx", testCase.source)
			if len(result.Diagnostics) == 0 {
				test.Fatal("expected a finding, got none")
			}
			description := result.Diagnostics[0].Message.Description
			if !strings.Contains(description, "\""+testCase.want+"\"") {
				test.Errorf("message does not name %q: %s", testCase.want, description)
			}
		})
	}
}

// TestCanonicalProposesNoFix guards a deliberate absence.
//
// The collapse is mechanical; splicing the replacement into a class list is not, because the
// resulting order is `enforce-consistent-class-order`'s concern and a rewrite that also reordered
// would fight it.
func TestCanonicalProposesNoFix(test *testing.T) {
	test.Parallel()
	result := runCanonicalFixture(test, "Component.tsx",
		`const element = <div className="px-4 py-4" />;`)

	if len(result.Diagnostics) != 1 {
		test.Fatalf("expected one finding, got %d", len(result.Diagnostics))
	}
	if len(result.Diagnostics[0].Fixes) != 0 || len(result.Diagnostics[0].Suggestions) != 0 {
		test.Fatal("this rule reports the shorter spelling and leaves the rewrite to the author, because " +
			"splicing it in decides an ordering another rule owns")
	}
}

// TestPreconditionsAreCheckedNotAssumed is the known-dirty control.
//
// The tempting implementation looks up the two roots in the table and stops there. It passes every
// violation fixture above and reports `px-4 py-2`, `px-4 sm:py-4` and `px-4 py-4!`, all of which are
// correct code. A rule that fires on correct code is one somebody turns off, so the preconditions
// are the rule rather than a detail of it.
func TestPreconditionsAreCheckedNotAssumed(test *testing.T) {
	test.Parallel()
	correctCode := []struct {
		name   string
		source string
	}{
		{name: "values differ", source: `const element = <div className="px-4 py-2" />;`},
		{name: "variants differ", source: `const element = <div className="px-4 sm:py-4" />;`},
		{name: "importance differs", source: `const element = <div className="px-4 py-4!" />;`},
	}

	for _, testCase := range correctCode {
		result := runCanonicalFixture(test, "Component.tsx", testCase.source)
		if len(result.Diagnostics) != 0 {
			test.Errorf("%s: reported %d findings on correct code, so a precondition is not being checked",
				testCase.name, len(result.Diagnostics))
		}

		// And the control has to be able to fail: the same roots with everything matching must
		// report, or the silence above proves only that the table lookup is broken.
		matching := runCanonicalFixture(test, "Component.tsx",
			`const element = <div className="px-4 py-4" />;`)
		if len(matching.Diagnostics) == 0 {
			test.Fatal("the rule stayed silent on a real collapse, so the silent cases above prove nothing")
		}
	}
}

// TestLongestRootWinsInCollapse pins the root resolution that has been wrong three times.
//
// `border-l` is a root in its own right, not `border` with value `l`. Taking the shorter match
// makes `border-l` and `border-r` look like the same root with different values, which fails the
// merge-key test and silently stops reporting `border-x`.
//
// The boundary is now `parseCandidate`'s rather than a prefix walk over a generated table, which is
// the correction the migration carries: the walk re-derived where a root ends, and re-deriving it is
// what lost `border-x` in the first place. `bg-linear-to-b` is the case that shows the difference on
// real code: the walk read it as root `bg` with value `linear-to-b`, and `bg-linear` is a root.
func TestLongestRootWinsInCollapse(test *testing.T) {
	test.Parallel()
	forEachTailwindSystem(test, func(test *testing.T, designSystem DesignSystemResult) {
		system := designSystem.System

		parts, canParse := splitCandidateIn("border-l", system)
		if !canParse {
			test.Fatal("border-l did not resolve to a root at all")
		}
		if parts.Root != "border-l" {
			test.Errorf("border-l resolved to root %q with value %q, want root border-l and no value. "+
				"Taking the shorter match is what silently stopped border-x being reported.",
				parts.Root, parts.Value)
		}
		if parts.Value != "" {
			test.Errorf("border-l carries value %q, want none", parts.Value)
		}

		// And the value boundary: `p` must not claim `px-4`.
		pxParts, canParsePx := splitCandidateIn("px-4", system)
		if !canParsePx {
			test.Fatal("px-4 did not resolve to a root")
		}
		if pxParts.Root != "px" {
			test.Errorf("px-4 resolved to root %q, want px. A root matching across a value boundary would "+
				"conflate padding with padding-inline.", pxParts.Root)
		}

		// A root the shipped prefix walk could not find, because it is longer than the one it settled on.
		linearParts, canParseLinear := splitCandidateIn("bg-linear-to-b", system)
		if !canParseLinear {
			test.Fatal("bg-linear-to-b did not resolve to a root")
		}
		if linearParts.Root != "bg-linear" {
			test.Errorf("bg-linear-to-b resolved to root %q, want bg-linear. The prefix walk read this as "+
				"root bg with value linear-to-b, which buckets it with every other bg utility.",
				linearParts.Root)
		}
	})
}

// TestSplitValueCarriesEverythingAfterTheRoot pins the two pieces a parsed value does not include.
//
// Both were found by differencing the live split against the shipped prefix walk over the corpus,
// and both are the permissive direction: a value missing a piece makes two different classes compare
// equal on the merge precondition, which reports correct code.
//
// Measured before the fix: 88 of the corpus's classes split differently, 84 of them because the
// modifier was dropped.
func TestSplitValueCarriesEverythingAfterTheRoot(test *testing.T) {
	test.Parallel()
	forEachTailwindSystem(test, func(test *testing.T, designSystem DesignSystemResult) {
		system := designSystem.System

		testCases := []struct {
			className string
			wantRoot  string
			wantValue string
			why       string
		}{
			{
				className: "bg-black/20",
				wantRoot:  "bg",
				wantValue: "black/20",
				why: "the modifier is a sibling field of the value, so dropping it makes bg-black/20 " +
					"and bg-black/60 compare equal",
			},
			{
				className: "-translate-x-1/2",
				wantRoot:  "-translate-x",
				wantValue: "1/2",
				why: "a fraction is carried beside the value rather than inside it, because the slash " +
					"is ambiguous and the parser refuses to guess",
			},
			{
				className: "bg-emerald-500/[0.07]",
				wantRoot:  "bg",
				wantValue: "emerald-500/[0.07]",
				why: "an ARBITRARY modifier is the only shape the modifier branch is reachable for, " +
					"because a named one is mirrored into Fraction and taken by the branch above it",
			},
			{
				className: "border-l",
				wantRoot:  "border-l",
				wantValue: "",
				why:       "a root with nothing after it, which rebuildClass must not append a dash for",
			},
		}

		for _, testCase := range testCases {
			parts, canParse := splitCandidateIn(testCase.className, system)
			if !canParse {
				test.Errorf("%s did not resolve to a root", testCase.className)
				continue
			}
			if parts.Root != testCase.wantRoot || parts.Value != testCase.wantValue {
				test.Errorf("%s split to root %q value %q, want root %q value %q: %s",
					testCase.className, parts.Root, parts.Value,
					testCase.wantRoot, testCase.wantValue, testCase.why)
			}
		}
	})
}

// TestRebuiltClassIsWritable pins that a suggested class can actually be typed into a class list.
//
// `parseCandidate` decodes arbitrary values: `grid-cols-[1fr_auto]` becomes `1fr auto` and
// `ring-(--x)` becomes `[var(--x)]`. Those decodings are correct and are what the merge precondition
// must compare, and printing either back would name a class nobody can write: the first has a space
// in it, and a class attribute is split on whitespace.
//
// So the parts carry both forms. Measured on the corpus: 16 classes decode to something different
// from what was written, every one an arbitrary value carrying `_` or the `(--x)` shorthand.
func TestRebuiltClassIsWritable(test *testing.T) {
	test.Parallel()
	forEachTailwindSystem(test, func(test *testing.T, designSystem DesignSystemResult) {
		system := designSystem.System

		for _, className := range []string{
			"grid-cols-[1fr_auto]",
			"ring-(--color-ring-tone)",
			"hover:bg-(--surface-tone)",
			"px-4",
			"bg-black/20",
			"-translate-x-1/2",
			"px-[3px]",
			"px-4!",
		} {
			parts, canParse := splitCandidateIn(className, system)
			if !canParse {
				test.Errorf("%s did not resolve to a root", className)
				continue
			}
			// Rebuilt around its own root, so the only thing that can differ is the spelling.
			if rebuilt := rebuildClass(parts, parts.Root); rebuilt != className {
				test.Errorf("%s rebuilds as %q, which is not the class the author wrote. A suggestion "+
					"spelled this way cannot be pasted into a class attribute.", className, rebuilt)
			}
		}
	})
}

// TestCanonicalFixturesActuallyRan is what stops this file from going green on nothing.
//
// Every fixture above skips when no installed tailwindcss can be found, and `go test` prints ok for
// a package whose every case skipped, so a mistake in where the walk starts looks identical to a
// machine that lacks the package. That was not hypothetical for the class-order fixtures and this
// file uses the same helper shape.
func TestCanonicalFixturesActuallyRan(test *testing.T) {
	test.Parallel()
	packageRoot := unknownFixturePackageRoot(test)
	if packageRoot == "" {
		test.Fatalf(
			"the vendored tailwindcss at %s is missing, so every fixture in this file would skip and the "+
				"package still report ok; restore it (internal/typescript_language/rules/tailwind/vendored)",
			vendored.TailwindPackageRootForTest(test),
		)
	}

	result := runCanonicalFixture(test, "Component.tsx",
		`const element = <div className="px-4 py-4" />;`)
	rule_testing.ExpectFindings(test, result, "canonicalCollapse")
}

// TestIgnoredClassesAreExempt covers the option the oxlint configuration actually supplies.
//
// A rule declaring no options at all made oxlint refuse the whole plugin with "does not accept
// options", which failed as a silent zero-finding run rather than a crash.
func TestIgnoredClassesAreExempt(test *testing.T) {
	test.Parallel()
	options := &EnforceCanonicalClassesOptions{Ignore: []string{`^px-4$`}}

	result := runCanonicalFixtureWithOptions(test, "Component.tsx",
		`const element = <div className="px-4 py-4" />;`, options)
	if len(result.Diagnostics) != 0 {
		test.Errorf("an ignored class should not participate in a collapse, got %d findings",
			len(result.Diagnostics))
	}

	// Without the exemption the same source reports, so the test above is not passing because the
	// rule is broken.
	unignored := runCanonicalFixture(test, "Component.tsx",
		`const element = <div className="px-4 py-4" />;`)
	if len(unignored.Diagnostics) == 0 {
		test.Fatal("the rule stayed silent without any ignore option, so the exemption proves nothing")
	}
}

// TestIgnorePatternsReadAsJavaScript is #7mztrdd: an ignore pattern is upstream's `new RegExp(pattern)`
// with no flags, read as JavaScript reads it. RE2 refuses a lookahead and a lookbehind, so under it
// these patterns were skipped as uncompilable and exempted nothing.
func TestIgnorePatternsReadAsJavaScript(test *testing.T) {
	test.Parallel()

	// In Node `/^px-(?=4$)/.test("px-4")` and `/(?<=^p)x-4$/.test("px-4")` are both true, so px-4
	// is exempt and py-4 has nothing to collapse with.
	for _, pattern := range []string{`^px-(?=4$)`, `(?<=^p)x-4$`} {
		result := runCanonicalFixtureWithOptions(test, "Component.tsx",
			`const element = <div className="px-4 py-4" />;`,
			&EnforceCanonicalClassesOptions{Ignore: []string{pattern}})
		if len(result.Diagnostics) != 0 {
			test.Errorf("ignore %q should exempt px-4, got %d findings", pattern, len(result.Diagnostics))
		}
	}

	// The control: in Node `/^px-(?=4$)/.test("px-2")` and `.test("py-2")` are both false, so the
	// same pattern exempts neither class here and the pair still collapses. Without this the case
	// above could pass because the pattern excused everything.
	control := runCanonicalFixtureWithOptions(test, "Component.tsx",
		`const element = <div className="px-2 py-2" />;`,
		&EnforceCanonicalClassesOptions{Ignore: []string{`^px-(?=4$)`}})
	if len(control.Diagnostics) != 1 {
		test.Errorf("a lookahead that matches neither class should exempt neither, got %d findings",
			len(control.Diagnostics))
	}
}

// TestCanonicalCollapseOption is upstream's `collapse`, each way, on upstream's own case: on by default
// `w-10 h-10` is `size-10`, and off nothing this rule reports remains.
func TestCanonicalCollapseOption(test *testing.T) {
	test.Parallel()
	const source = `const element = <img className="w-10 h-10 flex" />;`
	off, on := false, true

	if result := runCanonicalFixture(test, "Component.tsx", source); len(result.Diagnostics) != 1 {
		test.Fatalf("by default the pair should collapse, got %d findings", len(result.Diagnostics))
	}
	if result := runCanonicalFixtureWithOptions(test, "Component.tsx", source,
		&EnforceCanonicalClassesOptions{Collapse: &on}); len(result.Diagnostics) != 1 {
		test.Fatalf("collapse: true is the default and should collapse too, got %d findings", len(result.Diagnostics))
	}
	if result := runCanonicalFixtureWithOptions(test, "Component.tsx", source,
		&EnforceCanonicalClassesOptions{Collapse: &off}); len(result.Diagnostics) != 0 {
		test.Fatalf("collapse: false should report no collapse, got %d findings", len(result.Diagnostics))
	}
}

// TestCanonicalLogicalOption is upstream's `logical`, each way. `mr-2 ml-2` is upstream's own case for
// it: `mx` declares `margin-inline`, which matches `margin-right` and `margin-left` only while the
// canonicalizer reads logical properties as physical ones. `w-8 h-8` merges into `size-8` through a
// utility relationship rather than a logical property, which the generator measured
// (RequiresLogicalToPhysical false), and is the control that `logical: false` silences only the
// families that need it.
func TestCanonicalLogicalOption(test *testing.T) {
	test.Parallel()
	const logicalPair = `const element = <img className="mr-2 ml-2" />;`
	const physicalPair = `const element = <img className="w-8 h-8" />;`
	off := false

	if result := runCanonicalFixture(test, "Component.tsx", logicalPair); len(result.Diagnostics) != 1 {
		test.Fatalf("by default mr-2 ml-2 should collapse to mx-2, got %d findings", len(result.Diagnostics))
	}
	if result := runCanonicalFixtureWithOptions(test, "Component.tsx", logicalPair,
		&EnforceCanonicalClassesOptions{Logical: &off}); len(result.Diagnostics) != 0 {
		test.Fatalf("logical: false should leave mr-2 ml-2 alone, got %d findings", len(result.Diagnostics))
	}
	if result := runCanonicalFixtureWithOptions(test, "Component.tsx", physicalPair,
		&EnforceCanonicalClassesOptions{Logical: &off}); len(result.Diagnostics) != 1 {
		test.Fatalf("logical: false should still collapse w-8 h-8, got %d findings", len(result.Diagnostics))
	}
}
