package core

import (
	"sort"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// extraBooleanCastFile is where the fixtures pretend to live.
const extraBooleanCastFile = "/repository/source/ExtraBooleanCast.ts"

// What this file holds is what ESLint's corpus does not.
//
// internal/typescript_language/registry replays ESLint 10.8.1's own rows for this rule and holds each
// one to ESLint's verdict: the place of every finding, its message id, and the source after one pass
// of fixes. That covers every `Boolean(...)` finding and its Fix, the spread and multiple-argument
// findings that carry no repair, and every `!!` finding, whose repair is a Suggestion here and a Fix
// in ESLint, so those rows are held as known gaps where cohere's fix pass leaves the `!!` in place. A
// row moving between those verdicts fails the corpus, which is what keeps the Fix and Suggestion
// split honest.
//
// The corpus does not hold the rows ESLint never had: oxc's, written against TypeScript syntax or
// shapes ESLint's tester does not run. It does not apply suggestions at all, so the `!!` repair's text
// is asserted only here. And no row of it writes both option spellings at once, puts `&&` or `||`
// under `??`, or ends a collapsed `!Boolean()` against an operator keyword, so mutants of those
// survive it and each has its own test below.

// oxc's findings that ESLint's corpus has no row for: a TypeScript cast, a logical right side of
// `??`, a sequence as a `for` test, and a `yield` in a ternary branch.
func TestNoExtraBooleanCastFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		options    rule.Given[NoExtraBooleanCastOptions]
		messageIds []string
	}{
		{"if (!Boolean(a as any)) { }", rule.Given[NoExtraBooleanCastOptions]{}, []string{"redundantBooleanCall"}},
		{
			"if (a ?? Boolean(b || c)) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
			[]string{"redundantBooleanCall"},
		},
		{
			"for (let i = 0; (console.log(i), Boolean(i < 10)); i++) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
			[]string{"redundantBooleanCall"},
		},
		{
			"\n\tfunction * generator() {\n\t    if (a ? Boolean(yield y) : x) {\n\t        return a;\n\t    };\n\t}\n\t",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
			[]string{"redundantBooleanCall"},
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test,
				rule_testing.RunGiven(test, NoExtraBooleanCast, extraBooleanCastFile,
					testCase.sourceText, testCase.options), testCase.messageIds...)
		})
	}
}

// The clean cases that discriminate most sharply, which the corpus also holds.
//
// `if (new Boolean(foo)) {}` is the sharpest: a construction is a coercing *context* for whatever it
// wraps, and is never itself a redundant cast, so a rule that treated the two symmetrically reports
// it. `if ((Boolean(1), 2)) {}` is next: the call is in a sequence but not its last element, so its
// value is discarded rather than tested. `var foo = bar || !!baz` pins the recursion terminating: the
// `||` is not itself in a coercing position, so nothing inside it is either. And the left of `??` is
// tested for nullishness, not truthiness. They stay here because every rule's own test asserts that
// it can stay quiet, which registry's fixture-pair guard holds.
func TestNoExtraBooleanCastStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		options    rule.Given[NoExtraBooleanCastOptions]
	}{
		{"if (new Boolean(foo)) {}", rule.Given[NoExtraBooleanCastOptions]{}},
		{"if ((Boolean(1), 2)) {}", rule.Given[NoExtraBooleanCastOptions]{}},
		{"var foo = bar || !!baz", rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true})},
		{"if (!!foo ?? bar) {}", rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true})},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test,
				rule_testing.RunGiven(test, NoExtraBooleanCast, extraBooleanCastFile,
					testCase.sourceText, testCase.options))
		})
	}
}

// The deprecated option spelling reaches the same field, and the current one wins when both are written.
//
// ESLint's corpus decodes each spelling on its own, so it notices a decoder that drops
// `enforceForLogicalOperands`. No row writes both, so this is the only check that the canonical name
// takes precedence rather than whichever the decoder happens to read last.
func TestNoExtraBooleanCastAcceptsTheDeprecatedOptionSpelling(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name    string
		rawJson string
		want    bool
	}{
		{"the current spelling", `{"enforceForInnerExpressions": true}`, true},
		{"the deprecated spelling", `{"enforceForLogicalOperands": true}`, true},
		{"neither spelling", `{}`, false},
		{"the current spelling off", `{"enforceForInnerExpressions": false}`, false},
		{"the deprecated spelling off", `{"enforceForLogicalOperands": false}`, false},
		// serde resolves an alias only when the canonical name is absent, so the canonical name
		// wins rather than whichever was written last.
		{"both spellings, canonical wins",
			`{"enforceForInnerExpressions": false, "enforceForLogicalOperands": true}`, false},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			decoded, decodeOptionsError := rule.DecodeOptionsInto[NoExtraBooleanCastOptions]()([]byte(testCase.rawJson))
			if decodeOptionsError != nil {
				test.Fatalf("decoding %s: %v", testCase.rawJson, decodeOptionsError)
			}
			if decoded.EnforceForInnerExpressions != testCase.want {
				test.Fatalf("EnforceForInnerExpressions was %v, wanted %v",
					decoded.EnforceForInnerExpressions, testCase.want)
			}
		})
	}
}

// A case written because a mutation survived both upstreams' corpora, not because either has it.
//
// `??` cannot sit beside `&&` or `||` without parentheses. That is a grammar restriction rather than
// a precedence one, and in this tree it cannot be expressed as a precedence comparison at all:
// `ast.GetBinaryOperatorPrecedence` gives `??` and `||` the same value, 5, so the ordinary
// comparisons see them as equal and let both through. oxc's own precedence table separates them,
// which is why its version of this check reads as one more comparison and this one has to name the
// operators.
//
// oxc's corpus reaches the guard only through `if (a ?? Boolean(b || c)) {}`, where the replacement
// is on the right at equal precedence, so the left-associativity branch above already returns true
// and the guard is never the reason. ESLint's corpus puts a `??` under `||` but never `&&` or `||`
// under `??`, so it never reaches this half of the guard either.
//
// `&&` distinguishes them: it is precedence 6 against `??`'s 5, so neither earlier branch fires, and
// without the guard the repair emits `a ?? b && c`. That does not merely mean something different,
// it does not parse, which is the one failure an unattended fixer structurally cannot refuse.
func TestNoExtraBooleanCastParenthesisesLogicalOperandsUnderCoalescing(test *testing.T) {
	test.Parallel()

	const sourceText = "if (a ?? Boolean(b && c)) {}"

	result := rule_testing.RunWithOptions(test, NoExtraBooleanCast, extraBooleanCastFile, sourceText,
		NoExtraBooleanCastOptions{EnforceForInnerExpressions: true})
	rule_testing.ExpectFixedSource(test, result, "if (a ?? (b && c)) {}")
}

// A second case written for a survivor, covering the other half of the token-boundary padding.
//
// Both upstreams' corpora exercise the *leading* half thoroughly, through the `yield!!a`,
// `void!Boolean()` and `typeof!Boolean()` family, where the cast being removed was the only thing
// separating a keyword from its operand. Neither exercises the trailing half, so deleting that
// branch changes nothing either corpus compares.
//
// `!Boolean()in x` reaches it. The whole `!Boolean()` collapses to the literal `true`, and the next
// character begins the `in` operator with no space in front of it, so without the trailing pad the
// repair writes `truein x`. That parses, as a reference to an identifier named `truein`, and then
// fails to compile against a name that does not exist. A fix producing source that parses and does
// not compile is the one failure the fix pass structurally cannot refuse, which is what makes
// this worth a fixture rather than a comment.
func TestNoExtraBooleanCastPadsTheTrailingTokenBoundary(test *testing.T) {
	test.Parallel()

	const sourceText = "!Boolean()in x"

	result := rule_testing.Run(test, NoExtraBooleanCast, extraBooleanCastFile, sourceText)
	rule_testing.ExpectFixedSource(test, result, "true in x")
}

// The Boolean-call repairs the corpus does not compare, asserted through the shared harness.
//
// oxc's rows that ESLint has no counterpart for, and the parenthesised operands that are not one
// parenthesised expression. `rule_testing.ExpectFixedSource` refuses overlapping fixes rather than
// guessing which wins, which is stricter than anything written here would be.
func TestNoExtraBooleanCastFixesBooleanCalls(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		wantSource string
		options    rule.Given[NoExtraBooleanCastOptions]
	}{
		{"if (!Boolean(a as any)) { }", "if (!(a as any)) { }", rule.Given[NoExtraBooleanCastOptions]{}},
		{
			"if (a ?? Boolean(b || c)) {}",
			"if (a ?? (b || c)) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"for (let i = 0; (console.log(i), Boolean(i < 10)); i++) {}",
			"for (let i = 0; (console.log(i), i < 10); i++) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"\n\tfunction * generator() {\n\t    if (a ? Boolean(yield y) : x) {\n\t        return a;\n\t    };\n\t}\n\t",
			"\n\tfunction * generator() {\n\t    if (a ? yield y : x) {\n\t        return a;\n\t    };\n\t}\n\t",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		// Not upstream's. `(a) + (b)` starts with `(` and ends with `)` without being one parenthesised
		// expression, and a repair that judged grouping by the text's two ends wrote `!(a) + (b)`, which
		// negates `a` alone. The expected output is ESLint's: its `needsParens` wraps the argument's own
		// text, which never includes the argument's outer parentheses, so the third keeps a single pair.
		{"!Boolean((a) + (b))", "!((a) + (b))", rule.Given[NoExtraBooleanCastOptions]{}},
		{"if (!Boolean((a) || (b))) {}", "if (!((a) || (b))) {}", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!Boolean(((a) + (b)))", "!((a) + (b))", rule.Given[NoExtraBooleanCastOptions]{}},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFixedSource(test,
				rule_testing.RunGiven(test, NoExtraBooleanCast, extraBooleanCastFile,
					testCase.sourceText, testCase.options), testCase.wantSource)
		})
	}
}

// A comment the repair would delete holds it back, and the finding still comes.
//
// The corpus holds ESLint's rows for a comment before the call's parentheses and beside its argument. A comment behind
// the `!!` of the argument, or in parentheses around it, and a `//` comment have no row there.
func TestNoExtraBooleanCastKeepsACommentTheRepairWouldDelete(test *testing.T) {
	test.Parallel()

	sourceTexts := []string{
		"if (Boolean(/* why */ a)) {}",
		"if (Boolean(a /* why */)) {}",
		"if (Boolean /* why */ (a)) {}",
		"if (Boolean(\n    // why\n    a,\n)) {}",
		"if (Boolean(!!/* why */ a)) {}",
		"if (Boolean((/* why */ a))) {}",
		"if (Boolean(/* why */)) {}",
		"if (!/* why */ Boolean()) {}",
		"if (!(/* why */ Boolean())) {}",
	}

	for _, sourceText := range sourceTexts {
		test.Run(sourceText, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, NoExtraBooleanCast, extraBooleanCastFile, sourceText,
				rule.Given[NoExtraBooleanCastOptions]{})
			calls := []rule.Diagnostic{}
			for _, finding := range result.Diagnostics {
				if finding.Message.Id == messageRedundantBooleanCall.Id {
					calls = append(calls, finding)
				}
			}
			if len(calls) != 1 {
				test.Fatalf("%d findings about the call, wanted 1", len(calls))
			}
			rule_testing.ExpectNoRewrite(test, calls)
		})
	}
}

// A comment the repair keeps doesn't hold it back: one beside the call, or inside the argument's own text, where ESLint
// makes no fix.
func TestNoExtraBooleanCastFixesPastACommentItKeeps(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		wantSource string
	}{
		{"if (Boolean(a /* why */ && b)) {}", "if (a /* why */ && b) {}"},
		{"if (Boolean(f(/* why */ a))) {}", "if (f(/* why */ a)) {}"},
		{"if (/* why */ Boolean(a) /* not */) {}", "if (/* why */ a /* not */) {}"},
		{"if (/* why */ !Boolean()) {}", "if (/* why */ true) {}"},
		{"if (Boolean('/* no comment */' + a)) {}", "if ('/* no comment */' + a) {}"},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFixedSource(test,
				rule_testing.RunGiven(test, NoExtraBooleanCast, extraBooleanCastFile, testCase.sourceText,
					rule.Given[NoExtraBooleanCastOptions]{}), testCase.wantSource)
		})
	}
}

// The repairs that involve a double negation, one row for each shape the `!!` repair reaches.
//
// The corpus never applies a suggestion, so these are the only check of what the `!!` repair writes:
// its parentheses by precedence against each parent it can land under, the parentheses it skips, the
// padding against `yield`, comments beside it, and `!!!!a` chains. `rule_testing.ExpectFixedSource`
// reads Fixes only, and correctly so, since the fix pass never applies a Suggestion, so they are
// applied here instead.
//
// The expected output is upstream's, from testers that apply the `!!` repair as a fix, for all but the
// last row. Comparing against it is still the right assertion: it says what the offered repair would
// produce if a human took it, which is exactly what a suggestion promises.
func TestNoExtraBooleanCastSuggestsTheRightRepairs(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		wantSource string
		options    rule.Given[NoExtraBooleanCastOptions]
	}{
		{"if (!!foo) {}", "if (foo) {}", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!!foo ? bar : baz", "foo ? bar : baz", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!!!foo", "!foo", rule.Given[NoExtraBooleanCastOptions]{}},
		{"Boolean(!!foo)", "Boolean(foo)", rule.Given[NoExtraBooleanCastOptions]{}},
		{"new Boolean(!!foo)", "new Boolean(foo)", rule.Given[NoExtraBooleanCastOptions]{}},
		{"Boolean(!!foo, bar)", "Boolean(foo, bar)", rule.Given[NoExtraBooleanCastOptions]{}},
		{
			"function *foo() { yield!!a ? b : c }",
			"function *foo() { yield a ? b : c }",
			rule.Given[NoExtraBooleanCastOptions]{},
		},
		{
			"function *foo() { yield!! a ? b : c }",
			"function *foo() { yield a ? b : c }",
			rule.Given[NoExtraBooleanCastOptions]{},
		},
		{
			"function *foo() { yield! !a ? b : c }",
			"function *foo() { yield a ? b : c }",
			rule.Given[NoExtraBooleanCastOptions]{},
		},
		{
			"function *foo() { yield(!!a) ? b : c }",
			"function *foo() { yield(a) ? b : c }",
			rule.Given[NoExtraBooleanCastOptions]{},
		},
		{
			"function *foo() { yield/**/!!a ? b : c }",
			"function *foo() { yield/**/a ? b : c }",
			rule.Given[NoExtraBooleanCastOptions]{},
		},
		{"x=!!a ? b : c ", "x=a ? b : c ", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!/**/!!foo", "!/**/foo", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!!!foo/**/", "!foo/**/", rule.Given[NoExtraBooleanCastOptions]{}},
		{
			"if (!!foo || bar) {}",
			"if (foo || bar) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"if ((!!foo || bar) && bat) {}",
			"if ((foo || bar) && bat) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"if (foo && !!bar) {}",
			"if (foo && bar) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{"!!!foo || bar", "!foo || bar", rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true})},
		{
			"Boolean(!!foo || bar)",
			"Boolean(foo || bar)",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"function *foo() { yield(!!a || d) ? b : c }",
			"function *foo() { yield(a || d) ? b : c }",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"!/**/(!!foo || bar)",
			"!/**/(foo || bar)",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"if (a && !!(b ? c : d)){}",
			"if (a && (b ? c : d)){}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"function *foo() { yield!!a || d ? b : c }",
			"function *foo() { yield a || d ? b : c }",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{"Boolean(!!(a, b))", "Boolean((a, b))", rule.Given[NoExtraBooleanCastOptions]{}},
		{"Boolean((!!(a, b)))", "Boolean((a, b))", rule.Given[NoExtraBooleanCastOptions]{}},
		{"Boolean(!(!(a, b)))", "Boolean((a, b))", rule.Given[NoExtraBooleanCastOptions]{}},
		{"Boolean(!!(a = b))", "Boolean(a = b)", rule.Given[NoExtraBooleanCastOptions]{}},
		{"Boolean((!!(a = b)))", "Boolean((a = b))", rule.Given[NoExtraBooleanCastOptions]{}},
		{"Boolean(!!((a !== b)))", "Boolean(a !== b)", rule.Given[NoExtraBooleanCastOptions]{}},
		{"Boolean((!!(a)))", "Boolean((a))", rule.Given[NoExtraBooleanCastOptions]{}},
		{"new Boolean(!!(a, b))", "new Boolean((a, b))", rule.Given[NoExtraBooleanCastOptions]{}},
		{"if (!!(a, b));", "if (a, b);", rule.Given[NoExtraBooleanCastOptions]{}},
		{"if (!(!(a, b)));", "if (a, b);", rule.Given[NoExtraBooleanCastOptions]{}},
		{"if (!!f(a));", "if (f(a));", rule.Given[NoExtraBooleanCastOptions]{}},
		{"if (!!(f(a)));", "if (f(a));", rule.Given[NoExtraBooleanCastOptions]{}},
		{"if ((!!f(a)));", "if ((f(a)));", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!!(a, b) ? c : d", "(a, b) ? c : d", rule.Given[NoExtraBooleanCastOptions]{}},
		{"(!!(a, b)) ? c : d", "(a, b) ? c : d", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!!(a ? b : c) ? d : e", "(a ? b : c) ? d : e", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!!(a || b) ? c : d", "a || b ? c : d", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!!((a !== b)) ? c : d", "a !== b ? c : d", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!!+a ? b : c", "+a ? b : c", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!!+(a) ? b : c", "+(a) ? b : c", rule.Given[NoExtraBooleanCastOptions]{}},
		{"(!!f(a)) ? b : c", "(f(a)) ? b : c", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!!!(a, b)", "!(a, b)", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!!(!(a += b))", "!(a += b)", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!(!!(a += b))", "!(a += b)", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!!!(a || b)", "!(a || b)", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!!!(a ** b)", "!(a ** b)", rule.Given[NoExtraBooleanCastOptions]{}},
		{
			"async function f() { !!!(await a) }",
			"async function f() { !await a }",
			rule.Given[NoExtraBooleanCastOptions]{},
		},
		{"!!!!a", "!!a", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!!(!(!a))", "!!a", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!!!+a", "!+a", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!!(!+a)", "!+a", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!(!!+a)", "!(+a)", rule.Given[NoExtraBooleanCastOptions]{}},
		{"!!!(f(a))", "!f(a)", rule.Given[NoExtraBooleanCastOptions]{}},
		{
			"if (!!(a, b) || !!(c, d)) {}",
			"if ((a, b) || (c, d)) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"if ((!!((a, b))) || (!!((c, d)))) {}",
			"if ((a, b) || (c, d)) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"if (!!(a = b) || !!(c = d)) {}",
			"if ((a = b) || (c = d)) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"if (!!(a ? b : c) || !!(d ? e : f)) {}",
			"if ((a ? b : c) || (d ? e : f)) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"if (!!(a || b) || !!(c || d)) {}",
			"if (a || b || (c || d)) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"if (!!(a || b) && !!(c || d)) {}",
			"if ((a || b) && (c || d)) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"if (!!(a && b) || !!(c && d)) {}",
			"if (a && b || c && d) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"if (!!(a && b) && !!(c && d)) {}",
			"if (a && b && (c && d)) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"if (Boolean(a) || !!b) {}",
			"if (a || b) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"if (!!a && Boolean(b)) {}",
			"if (a && b) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"if ((!!a) || (Boolean(b))) {}",
			"if ((a) || (b)) {}",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"const ternary = Boolean(bar ? !!baz : bat);",
			"const ternary = Boolean(bar ? baz : bat);",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		{
			"const commaOperator = Boolean((bar, baz, !!bat));",
			"const commaOperator = Boolean((bar, baz, bat));",
			rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		},
		// Not upstream's: the `!!` repair builds the same replacement text, so the same `(a) || (b)`
		// shape, which is not one parenthesised expression, has to keep its grouping here too.
		{"!!!((a) || (b))", "!((a) || (b))", rule.Given[NoExtraBooleanCastOptions]{}},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, NoExtraBooleanCast, extraBooleanCastFile,
				testCase.sourceText, testCase.options)
			if got := applyEveryRepair(testCase.sourceText, result); got != testCase.wantSource {
				test.Fatalf("applying the repairs gave %q, wanted %q", got, testCase.wantSource)
			}
			// The only rows that assert a `!!` finding, so the docs learn its message id and its
			// suggestion from them.
			rule_testing.RecordAssertedCase(test, result)
		})
	}
}

// applyEveryRepair rewrites source with every repair a run proposed, back to front.
//
// Both kinds, because the upstream expected output was produced by testers that apply the `!!`
// removal as a fix, so comparing against it with fixes only would fail on every row whose only
// repair is that removal.
//
// Back to front so no surviving edit is measured against text that moved under it, which is the same
// ordering `internal/fix` uses. Overlapping repairs are skipped rather than applied: a nested cast
// such as `Boolean(Boolean(a))` reports twice with the outer repair spanning the inner one, and
// upstream's fixer lands one pass too.
func applyEveryRepair(sourceText string, result rule_testing.Result) string {
	type edit struct {
		start int
		end   int
		text  string
	}

	edits := []edit{}
	for _, diagnostic := range result.Diagnostics {
		for _, repair := range diagnostic.Fixes {
			edits = append(edits, edit{repair.Range.Pos(), repair.Range.End(), repair.Text})
		}
		for _, suggestion := range diagnostic.Suggestions {
			for _, repair := range suggestion.Fixes {
				edits = append(edits, edit{repair.Range.Pos(), repair.Range.End(), repair.Text})
			}
		}
	}
	sort.Slice(edits, func(first int, second int) bool {
		if edits[first].start != edits[second].start {
			return edits[first].start < edits[second].start
		}
		return edits[first].end > edits[second].end
	})

	// Keep the first of any overlapping group, which after the sort above is the outermost.
	kept := []edit{}
	lastEnd := -1
	for _, candidate := range edits {
		if candidate.start < lastEnd {
			continue
		}
		kept = append(kept, candidate)
		lastEnd = candidate.end
	}

	rewritten := sourceText
	for index := len(kept) - 1; index >= 0; index-- {
		rewritten = rewritten[:kept[index].start] + kept[index].text + rewritten[kept[index].end:]
	}
	return rewritten
}
