package core

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/lint/rule"
	"github.com/system-inc/cohere/internal/lint/testing"
)

// emptyFunctionFile is where the fixtures pretend to live.
const emptyFunctionFile = "/repository/source/EmptyFunction.ts"

// decodedEmptyFunctionOptions routes a fixture's options through the rule's own decoder.
//
// An empty string means the rule is configured as bare "error", which is what the live config
// does and what hands the rule no options.
func decodedEmptyFunctionOptions(test *testing.T, raw string) rule.Given[NoEmptyFunctionOptions] {
	test.Helper()
	if raw == "" {
		return rule.Given[NoEmptyFunctionOptions]{}
	}
	options, decodeNoEmptyFunctionOptionsError := DecodeNoEmptyFunctionOptions(json.RawMessage(raw))
	if decodeNoEmptyFunctionOptionsError != nil {
		test.Fatalf("the decoder refused %s: %v", raw, decodeNoEmptyFunctionOptionsError)
	}
	return rule.Configured(options)
}

// The corpus is ESLint's own, at `tests/lib/rules/no-empty-function.js`, extracted by loading
// that file with a stub rule tester rather than retyped.
//
// It is generated upstream rather than written by hand, and the shape is worth knowing before
// reading the counts. Each seed shape expands into four clean patterns (a body with a statement,
// a block comment, a line comment, and one per option that allows it) and fourteen reporting
// ones (the bare case plus one for every unrelated allow value, proving it has no effect).
// So 132 reporting seeds become 1740 cases, and that repetition is the point: it is the full
// cross product of every function kind against every allow value, which no hand-written fixture
// set would ever contain.
//
// Upstream splits these across two rule testers, one with its default parser and one with the
// TypeScript parser. Both are imported here as one set, because our parser reads TypeScript
// natively and the split is a fact about espree rather than about the rule.
func TestNoEmptyFunctionStaysSilent(test *testing.T) {
	test.Parallel()

	// The rows live in the files beside this one, a slice per rule tester, joined here in upstream's
	// order so every subtest keeps its name and its place.
	cases := slices.Concat(
		noEmptyFunctionStaysSilentJavaScriptCases,
		noEmptyFunctionStaysSilentTypeScriptCases,
	)

	for _, testCase := range cases {
		test.Run(testCase.sourceText+"|"+testCase.options, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunGiven(test, NoEmptyFunction,
				emptyFunctionFile, testCase.sourceText, decodedEmptyFunctionOptions(test, testCase.options)))
		})
	}
}

// noEmptyFunctionStaysSilentCase is one clean row of upstream's corpus: the source and the options
// it runs under.
type noEmptyFunctionStaysSilentCase struct {
	sourceText string
	options    string
}

// noEmptyFunctionFiresCase is one reporting row of upstream's corpus: the source, the options it
// runs under, the name upstream's message interpolates, and the source after its suggestion.
type noEmptyFunctionFiresCase struct {
	sourceText string
	options    string
	wantName   string
	wantOutput string
}

// Every reporting case, with the rendered message text and the suggestion output upstream
// asserts for each.
//
// The message interpolates a function name that has twenty distinct forms in this corpus, so a
// message-id assertion cannot see most of what the rule decides. The text in the rows is
// upstream's own `data` rendered through its own template.
func TestNoEmptyFunctionFires(test *testing.T) {
	test.Parallel()

	// The rows live in the files beside this one, a slice per kind of function, joined here in
	// upstream's order so every subtest keeps its name and its place.
	cases := slices.Concat(
		noEmptyFunctionFiresJavaScriptFunctionsAndMethodsCases,
		noEmptyFunctionFiresJavaScriptAccessorsConstructorsAndAsyncCases,
		noEmptyFunctionFiresTypeScriptFunctionsCases,
		noEmptyFunctionFiresTypeScriptMethodsCases,
		noEmptyFunctionFiresTypeScriptGeneratorMethodsCases,
		noEmptyFunctionFiresTypeScriptGettersCases,
		noEmptyFunctionFiresTypeScriptSettersCases,
		noEmptyFunctionFiresTypeScriptConstructorsAndAsyncCases,
		noEmptyFunctionFiresTypeScriptVisibilityAndDecoratorsCases,
		noEmptyFunctionFiresTypeScriptOverridesCases,
	)

	for _, testCase := range cases {
		test.Run(testCase.sourceText+"|"+testCase.options, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, NoEmptyFunction, emptyFunctionFile,
				testCase.sourceText, decodedEmptyFunctionOptions(test, testCase.options))
			rule_testing.ExpectFindings(test, result, "unexpected")

			// Equality on the rendered text, not a prefix: the interpolated name is most of what
			// this rule decides and a weaker predicate would not be a guard.
			wantText := "Unexpected empty " + testCase.wantName + "."
			if got := result.Diagnostics[0].Message.Description; got != wantText {
				test.Errorf("rendered:\n  %q\nwant:\n  %q", got, wantText)
			}

			// The harness applies a fix but not a suggestion, so the applier is hand-rolled. The
			// expectation is transformed the way `RunWithOptions` did not transform the input:
			// `Run` does not trim, so upstream's output is compared as written.
			suggestions := result.Diagnostics[0].Suggestions
			if len(suggestions) != 1 {
				test.Fatalf("offered %d suggestions, want 1", len(suggestions))
			}
			if suggestions[0].Message.Id != "suggestComment" {
				test.Errorf("suggestion is %q, want %q", suggestions[0].Message.Id, "suggestComment")
			}
			if got := applyEmptyFunctionSuggestion(
				test,
				result.SourceFile.Text(),
				suggestions[0],
			); got != testCase.wantOutput {
				test.Errorf("applying the suggestion produced:\n  %q\nwant:\n  %q", got, testCase.wantOutput)
			}
		})
	}
}

// applyEmptyFunctionSuggestion replays a suggestion's fixes into the source, back to front.
//
// Same ordering the fix pass and `rule_testing.ExpectFixedSource` use, and for the same reason.
// `rule_testing` has no suggestion support at all, so this lives here.
func applyEmptyFunctionSuggestion(test *testing.T, source string, suggestion rule.Suggestion) string {
	test.Helper()
	if len(suggestion.Fixes) == 0 {
		test.Fatalf("suggestion %q carries no fixes", suggestion.Message.Id)
	}
	ordered := make([]rule.Fix, len(suggestion.Fixes))
	copy(ordered, suggestion.Fixes)
	sort.Slice(ordered, func(first, second int) bool {
		return ordered[first].Range.Pos() > ordered[second].Range.Pos()
	})
	fixed := source
	for _, fix := range ordered {
		if fix.Range.Pos() < 0 || fix.Range.End() > len(fixed) || fix.Range.Pos() > fix.Range.End() {
			test.Fatalf("fix range [%d,%d) is outside the source, which is a defect in the rule",
				fix.Range.Pos(), fix.Range.End())
		}
		fixed = fixed[:fix.Range.Pos()] + fix.Text + fixed[fix.Range.End():]
	}
	return fixed
}

// The span upstream reports, measured against the installed eslint at 10.8.1.
//
// It is the body block rather than the function: `function a() {}` reports columns 14 to 16,
// which is the `{}`. Upstream reports the function node with an explicit `loc` of `node.body.loc`,
// so a port reporting the function itself would pass every message-id fixture while pointing at
// the wrong place on all 1740 of them.
//
// The multi-line row is the one that pins the end: a body spanning a newline reports through to
// the closing brace on the next line rather than stopping at the first.
func TestNoEmptyFunctionSpansTheBody(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText   string
		wantReported string
	}{
		{"function a() {}", "{}"},
		{"var a = function() {};", "{}"},
		{"var a = () => {};", "{}"},
		{"class A { constructor() {} }", "{}"},
		{"class A { get foo() {} }", "{}"},
		{"var obj = { foo() {} };", "{}"},
		{"function a() {\n}", "{\n}"},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, NoEmptyFunction, emptyFunctionFile,
				testCase.sourceText)
			if len(result.Diagnostics) != 1 {
				test.Fatalf("want one finding, got %d", len(result.Diagnostics))
			}
			source := result.SourceFile.Text()
			diagnostic := result.Diagnostics[0]
			if got := source[diagnostic.Range.Pos():diagnostic.Range.End()]; got != testCase.wantReported {
				test.Errorf("the finding points at %q, want %q", got, testCase.wantReported)
			}
		})
	}
}

// The decoder is the line with no upstream counterpart. `allow` defaults to an empty list, so
// the zero value happens to be right, and the fallback is written out anyway so a later default
// change cannot silently switch every kind off.
func TestDecodeNoEmptyFunctionOptions(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name string
		raw  string
		want []string
	}{
		{"empty input allows nothing", "", nil},
		{"an empty object allows nothing", "{}", nil},
		{"an explicit empty list", `{"allow": []}`, nil},
		{"one kind", `{"allow": ["functions"]}`, []string{"functions"}},
		{"several kinds", `{"allow": ["getters", "setters"]}`, []string{"getters", "setters"}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			decoded, decodeNoEmptyFunctionOptionsError := DecodeNoEmptyFunctionOptions(json.RawMessage(testCase.raw))
			if decodeNoEmptyFunctionOptionsError != nil {
				test.Fatalf("the decoder refused %q: %v", testCase.raw, decodeNoEmptyFunctionOptionsError)
			}
			if strings.Join(decoded.Allow, ",") != strings.Join(testCase.want, ",") {
				test.Errorf("allow decodes to %v, want %v", decoded.Allow, testCase.want)
			}
		})
	}
}

// A value outside upstream's enum is refused rather than ignored.
//
// Upstream gets that refusal from its schema before the rule runs; there is no schema layer here.
// The kebab spellings are the interesting rows: `private-constructors` and
// `protected-constructors` are what the typescript-eslint extension accepts, and core rejects
// both. Measured: eslint 10.8.1 refuses to load a config naming either. This port is the core
// rule, so it refuses them too, and the extension is where the kebab spellings belong.
func TestDecodeNoEmptyFunctionOptionsRefusesAnUnknownKind(test *testing.T) {
	test.Parallel()

	for _, raw := range []string{
		`{"allow": ["nonsense"]}`,
		`{"allow": ["private-constructors"]}`,
		`{"allow": ["protected-constructors"]}`,
		`{"allow": ["Functions"]}`,
	} {
		test.Run(raw, func(test *testing.T) {
			test.Parallel()
			if _, decodeNoEmptyFunctionOptionsError := DecodeNoEmptyFunctionOptions(
				json.RawMessage(raw),
			); decodeNoEmptyFunctionOptionsError == nil {
				test.Errorf("the decoder accepted %s, which is outside upstream's enum", raw)
			}
		})
	}
}

// A rule configured as bare "error" reaches Run unconfigured rather than with an options struct.
func TestNoEmptyFunctionWithNilOptionsAllowsNothing(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectFindings(test, rule_testing.Run(test, NoEmptyFunction,
		emptyFunctionFile, "function a() {}"), "unexpected")
	rule_testing.ExpectClean(test, rule_testing.Run(test, NoEmptyFunction,
		emptyFunctionFile, "function a() { /* empty */ }"))
}

// A constructor carrying `override`, which upstream's corpus never writes.
//
// A mutation widening the accessor-and-method gate to accept every kind survived all 2313 imported
// cases, because none of them puts a decorator or an `override` on anything but a getter, a setter
// or a method. This one does, and it separates them: upstream's regular expression over the kind
// string matches `getters`, `setters`, `methods`, `generatorMethods` and `asyncMethods`, and
// `constructors` is not in that set, so `overrideMethods` does not exempt a constructor.
//
// Measured against the installed eslint at 10.8.1 with the TypeScript parser: this reports, and the
// same class with `get foo()` in place of the constructor is clean.
func TestNoEmptyFunctionOverrideDoesNotExemptAConstructor(test *testing.T) {
	test.Parallel()

	allowOverride := decodedEmptyFunctionOptions(test, `{"allow": ["overrideMethods"]}`)

	rule_testing.ExpectFindings(test, rule_testing.RunGiven(test, NoEmptyFunction, emptyFunctionFile,
		"class A extends B { override constructor() {} }", allowOverride), "unexpected")

	// The control, and the reason the row above is about the gate rather than about `override`
	// itself: the same modifier on a getter does exempt.
	rule_testing.ExpectClean(test, rule_testing.RunGiven(test, NoEmptyFunction, emptyFunctionFile,
		"class A extends B { override get foo() {} }", allowOverride))
}
