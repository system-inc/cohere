package react

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/lint/rule"
	"github.com/system-inc/cohere/internal/lint/testing"
)

// exhaustiveDepsFile is where the fixtures pretend to live.
//
// A real path with a real extension matters more here than for a syntactic rule: this rule reads
// the checker, so the harness builds an actual program, and the corpus mixes TypeScript and JSX
// into the same cases.
const exhaustiveDepsFile = "/repository/source/ExhaustiveDeps.tsx"

// The eight corpus cases this port does not carry, named rather than deleted.
//
// Step 5 of the porting standard says to copy every case verbatim, and a case that is dropped
// silently looks identical to a case nobody noticed. These are dropped for scope rather than for
// disagreement: each asserts only the two diagnostic kinds this port leaves out, or mixes one of
// those with a kind it does carry so no expectation over the whole input would be honest.
//
// The test asserts they still parse and that the rule survives them, which is the part that can
// regress: an unported kind's input must not crash the walk or produce a finding of a different
// kind, and only running them says so.
func TestExhaustiveDepsScopeIsStated(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		reason     string
	}{
		{
			"function MyComponent(props) {\n          let value;\n          let value2;\n          let value3;\n          let value4;\n          let asyncValue;\n          useEffect(() => {\n            if (value4) {\n              value = {};\n            }\n            value2 = 100;\n            value = 43;\n            value4 = true;\n            console.log(value2);\n            console.log(value3);\n            setTimeout(() => {\n              asyncValue = 100;\n            });\n          }, []);\n        }",
			"asserts only unported kinds",
		},
		{
			"function MyComponent(props) {\n          let value;\n          let value2;\n          let value3;\n          let asyncValue;\n          useEffect(() => {\n            value = {};\n            value2 = 100;\n            value = 43;\n            console.log(value2);\n            console.log(value3);\n            setTimeout(() => {\n              asyncValue = 100;\n            });\n          }, [value, value2, value3]);\n        }",
			"asserts only unported kinds",
		},
		{
			"function MyComponent() {\n          const myRef = useRef();\n          useEffect(() => {\n            const handleMove = () => {};\n            myRef.current.addEventListener('mousemove', handleMove);\n            return () => myRef.current.removeEventListener('mousemove', handleMove);\n          }, []);\n          return <div ref={myRef} />;\n        }",
			"asserts only unported kinds",
		},
		{
			"function MyComponent() {\n          const myRef = useRef();\n          useEffect(() => {\n            const handleMove = () => {};\n            myRef?.current?.addEventListener('mousemove', handleMove);\n            return () => myRef?.current?.removeEventListener('mousemove', handleMove);\n          }, []);\n          return <div ref={myRef} />;\n        }",
			"asserts only unported kinds",
		},
		{
			"function MyComponent() {\n          const myRef = useRef();\n          useEffect(() => {\n            const handleMove = () => {};\n            myRef.current.addEventListener('mousemove', handleMove);\n            return () => myRef.current.removeEventListener('mousemove', handleMove);\n          });\n          return <div ref={myRef} />;\n        }",
			"asserts only unported kinds",
		},
		{
			"function useMyThing(myRef) {\n          useEffect(() => {\n            const handleMove = () => {};\n            myRef.current.addEventListener('mousemove', handleMove);\n            return () => myRef.current.removeEventListener('mousemove', handleMove);\n          }, [myRef]);\n        }",
			"asserts only unported kinds",
		},
		{
			"function useMyThing(myRef) {\n          useEffect(() => {\n            const handleMouse = () => {};\n            myRef.current.addEventListener('mousemove', handleMouse);\n            myRef.current.addEventListener('mousein', handleMouse);\n            return function() {\n              setTimeout(() => {\n                myRef.current.removeEventListener('mousemove', handleMouse);\n                myRef.current.removeEventListener('mousein', handleMouse);\n              });\n            }\n          }, [myRef]);\n        }",
			"asserts only unported kinds",
		},
		{
			"function useMyThing(myRef, active) {\n          useEffect(() => {\n            const handleMove = () => {};\n            if (active) {\n              myRef.current.addEventListener('mousemove', handleMove);\n              return function() {\n                setTimeout(() => {\n                  myRef.current.removeEventListener('mousemove', handleMove);\n                });\n              }\n            }\n          }, [myRef, active]);\n        }",
			"asserts only unported kinds",
		},
	}

	for index, testCase := range cases {
		test.Run(exhaustiveDepsCaseName(index, testCase.sourceText), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, ExhaustiveDeps, exhaustiveDepsFile, testCase.sourceText)
			for _, diagnostic := range result.Diagnostics {
				if diagnostic.Message.Id == "exhaustiveDepsRefCleanup" ||
					diagnostic.Message.Id == "exhaustiveDepsStaleAssignment" {
					test.Errorf("this port does not carry %s, so nothing should report it (%s)",
						diagnostic.Message.Id, testCase.reason)
				}
			}
		})
	}
}

// exhaustiveDepsCaseName gives a subtest a stable, readable name without putting a whole
// multi-line component into it.
func exhaustiveDepsCaseName(index int, sourceText string) string {
	first := sourceText
	if cut := strings.IndexByte(first, '\n'); cut >= 0 {
		first = first[:cut]
	}
	if len(first) > 60 {
		first = first[:60]
	}
	return exhaustiveDepsIndexLabel(index) + " " + first
}

func exhaustiveDepsIndexLabel(value int) string {
	if value == 0 {
		return "0"
	}
	digits := []byte{}
	remaining := value
	for remaining > 0 {
		digits = append([]byte{byte('0' + remaining%10)}, digits...)
		remaining /= 10
	}
	return string(digits)
}

// A rule declaring the checker must be handed one, and the plain harness hands it nil.
//
// The failure this guards is silence rather than a crash: `GetSymbolAtLocation` on a nil checker
// returns nil rather than panicking, so every reference would look unresolved, every dependency
// would look external, and the rule would go completely quiet while every case in
// TestExhaustiveDepsStaysSilent passed vacuously. A later revert to `rule_testing.Run` would look
// like a green suite.
func TestExhaustiveDepsRequiresTheTypedHarness(test *testing.T) {
	test.Parallel()

	if !ExhaustiveDeps.NeedsTypeChecker {
		test.Fatal("this rule resolves every identifier through the checker and must declare it")
	}
	source := "function C(props) { useEffect(() => { console.log(props.foo); }, []); }"
	if findings := rule_testing.Run(test, ExhaustiveDeps, exhaustiveDepsFile, source); len(findings.Diagnostics) != 0 {
		test.Fatalf("the untyped harness produced %d findings, so this test is not measuring what it claims",
			len(findings.Diagnostics))
	}
	if findings := rule_testing.RunTyped(
		test,
		ExhaustiveDeps,
		exhaustiveDepsFile,
		source,
	); len(findings.Diagnostics) != 1 {
		test.Fatalf("the typed harness produced %d findings, want 1", len(findings.Diagnostics))
	}
}

// The `additionalHooks` option, and the effect-name boundary it exposes.
//
// The inventory says this rule takes no options. It is wrong: oxc declares `additionalHooks` and
// React's `meta.schema` declares that plus three more. Every case here goes through the rule's own
// exported decoder rather than through a hand-built struct, so the JSON tag and the empty-string
// case are under test rather than assumed.
//
// The last two rows are the reason this test exists rather than only the first three. A mutation
// replacing the effect-name pattern `Effect($|[^a-z])` with a plain `Effect` substring test survived
// the entire 325-case corpus, because neither upstream corpus writes a hook name where the two
// disagree. The axis is observable and was measured against React before either row was written:
// an effect keeps a declared dependency it never reads, and a non-effect calls that dependency
// unnecessary. So `useEffective` reports and `useMyEffect2` is silent, and a substring test gets
// both backwards.
func TestExhaustiveDepsAdditionalHooks(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name        string
		optionsJson string
		sourceText  string
		wantIds     []string
	}{
		{"an unnamed hook is not checked at all", `{}`,
			"function C() { const a = someFunc(); useCustomEffect(() => { console.log(a); }, []); }",
			nil},
		{"a named hook is checked", `{"additionalHooks": "useCustomEffect"}`,
			"function C() { const a = someFunc(); useCustomEffect(() => { console.log(a); }, []); }",
			[]string{"exhaustiveDepsMissing"}},
		{"an empty pattern names nothing", `{"additionalHooks": ""}`,
			"function C() { const a = someFunc(); useCustomEffect(() => { console.log(a); }, []); }",
			nil},
		// #7mztrdd: the pattern is read as JavaScript reads it, `new RegExp(additionalHooks)`. RE2
		// refuses a lookahead and a lookbehind, so these disabled the extension. In Node
		// /^use(?=Custom)/ and /(?<=use)Custom/ both test true on useCustomEffect.
		{"a lookahead pattern names a hook", `{"additionalHooks": "^use(?=Custom)"}`,
			"function C() { const a = someFunc(); useCustomEffect(() => { console.log(a); }, []); }",
			[]string{"exhaustiveDepsMissing"}},
		{"a lookbehind pattern names a hook", `{"additionalHooks": "(?<=use)Custom"}`,
			"function C() { const a = someFunc(); useCustomEffect(() => { console.log(a); }, []); }",
			[]string{"exhaustiveDepsMissing"}},
		// The control: in Node /^use(?=Other)/ tests false on useCustomEffect, so the hook is not
		// checked and the pattern is proven to be tested rather than naming everything.
		{"a lookahead pattern that does not match names nothing", `{"additionalHooks": "^use(?=Other)"}`,
			"function C() { const a = someFunc(); useCustomEffect(() => { console.log(a); }, []); }",
			nil},
		{"a malformed pattern disables the extension rather than failing the run",
			`{"additionalHooks": "["}`,
			"function C() { const a = someFunc(); useCustomEffect(() => { console.log(a); }, []); }",
			nil},
		// `Effect` followed by a lowercase letter is not an effect, so an unread declared
		// dependency is unnecessary rather than kept.
		{"Effect followed by a lowercase letter is not an effect",
			`{"additionalHooks": "useEffective"}`,
			"function C() { const a = someFunc(); useEffective(() => {}, [a]); }",
			[]string{"exhaustiveDepsUnnecessary"}},
		// `Effect` followed by a digit is an effect, so the same dependency is kept.
		{"Effect followed by a digit is an effect",
			`{"additionalHooks": "useMyEffect2"}`,
			"function C() { const a = someFunc(); useMyEffect2(() => {}, [a]); }",
			nil},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			decoded, decodeOptionsError := rule.DecodeOptionsInto[ExhaustiveDepsOptions]()(
				json.RawMessage(testCase.optionsJson))
			if decodeOptionsError != nil {
				test.Fatalf("the decoder refused %s: %v", testCase.optionsJson, decodeOptionsError)
			}
			result := rule_testing.RunTypedWithOptions(test, ExhaustiveDeps, exhaustiveDepsFile,
				testCase.sourceText, decoded)
			if len(testCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// The suggested dependency array, asserted as text.
//
// This is the assertion that separates this rule from every other one in the catalog, and it is not
// optional here. `ExpectFindings` compares message ids and a count and nothing else, so a rule that
// names the right problem and then advises the wrong array passes a complete fixture pair. That is
// not a hypothetical: a mutation stopping optional chaining from being recorded survived all 325
// corpus cases, because every one of them asserts which finding fired and none asserts what it
// offered. The array is the whole product of this rule, so it gets its own test.
//
// Every expected string below was taken from React 7.1.1's own suggestion on the same input, and
// the same comparison was run over seventeen real components from this repository, where all
// seventeen suggested arrays matched character for character.
func TestExhaustiveDepsSuggestsTheCorrectedArray(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantAdvice string
	}{
		{"a plain missing dependency",
			"function C(props) { useEffect(() => { console.log(props.foo); }, []); }",
			"Update the dependency array to [props.foo]."},
		{"a property path is kept whole",
			"function C(props) { useEffect(() => { console.log(props.foo.bar.baz); }, []); }",
			"Update the dependency array to [props.foo.bar.baz]."},
		// The mutant M10 exists for: an optional step has to be written back as `?.`, because
		// `props.foo.bar` throws where `props.foo?.bar` did not. No id assertion can see this.
		{"an optional step is written back as an optional step",
			"function C(props) { useEffect(() => { console.log(props.foo?.bar); }, []); }",
			"Update the dependency array to [props.foo?.bar]."},
		{"a deeper optional chain keeps the marker where it was written",
			"function C(props) { useEffect(() => { console.log(props.foo?.bar.baz); }, []); }",
			"Update the dependency array to [props.foo?.bar.baz]."},
		// An author who already sorted gets a sorted answer; one who did not keeps their order.
		// The two rows have identical ids and identical counts and differ only here.
		{"an already sorted array stays sorted",
			"function C(props) { useEffect(() => { console.log(props.a, props.b, props.c); }, [props.a, props.b]); }",
			"Update the dependency array to [props.a, props.b, props.c]."},
		{"a deliberately unsorted array keeps its order",
			"function C(props) { useEffect(() => { console.log(props.a, props.b, props.c); }, [props.b, props.a]); }",
			"Update the dependency array to [props.b, props.a, props.c]."},
		// A non-effect recomputes the whole array, so fixing the missing one drops the unnecessary
		// one. An effect would keep it. This row is the only thing that pins that asymmetry.
		{"a non-effect drops an unnecessary dependency while fixing a missing one",
			"function C(props) { const unused = someFunc(); useMemo(() => { console.log(props.a); }, [unused]); }",
			"Update the dependency array to [props.a]."},
		{"a stable value is never suggested",
			"function C(props) { const [s, setS] = useState(0); useEffect(() => { setS(props.a); }, []); }",
			"Update the dependency array to [props.a]."},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, ExhaustiveDeps, exhaustiveDepsFile, testCase.sourceText)
			if len(result.Diagnostics) != 1 {
				test.Fatalf("want exactly one finding to read the advice from, got %d",
					len(result.Diagnostics))
			}
			if len(result.Diagnostics[0].Suggestions) != 1 {
				test.Fatalf("want exactly one suggestion, got %d",
					len(result.Diagnostics[0].Suggestions))
			}
			// Equality on the rendered text, not `strings.Contains`. A predicate weaker than the
			// property it guards is not a guard, and `[props.foo]` is a substring of
			// `[props.foo, wrong]`.
			if advice := result.Diagnostics[0].Suggestions[0].Message.Description; advice != testCase.wantAdvice {
				test.Errorf("advice was %q, want %q", advice, testCase.wantAdvice)
			}
		})
	}
}

// The corrected array is offered as a suggestion and never as a fix.
//
// Both upstreams already say this rewrite must not be applied unattended: React promotes it to a fix
// only under an option named `enableDangerousAutofixThisMayCauseInfiniteLoops`, and oxc classifies
// its own version as a dangerous suggestion in five of its six dependency-array fix vectors. The
// reason is the asymmetry in the rule's doc comment: an array naming a value rebuilt every render
// re-runs the effect every render, and an effect that sets state then never stops.
//
// `internal/fix.ProposalsFrom` collects `Fixes` and ignores `Suggestions`, so this is the mechanical
// difference between advice a person reads and an edit that lands in their file unattended. A later
// change moving the rewrite into `Fixes` would be invisible to every other test here.
func TestExhaustiveDepsProposesNoAutomaticFix(test *testing.T) {
	test.Parallel()

	source := "function C(props) { useEffect(() => { console.log(props.foo); }, []); }"
	result := rule_testing.RunTyped(test, ExhaustiveDeps, exhaustiveDepsFile, source)
	if len(result.Diagnostics) != 1 {
		test.Fatalf("want one finding, got %d", len(result.Diagnostics))
	}
	if fixes := len(result.Diagnostics[0].Fixes); fixes != 0 {
		test.Errorf(
			"this rule proposes %d automatic fixes and must propose none: a wrong dependency array applied unattended is an infinite render loop",
			fixes,
		)
	}
	if suggestions := len(result.Diagnostics[0].Suggestions); suggestions != 1 {
		test.Errorf("the corrected array must still be offered as a suggestion, got %d", suggestions)
	}
}

// The every-render construction check, on shapes the imported corpus does not separate.
//
// `getConstructionExpressionType` recurses through a ternary and through the logical operators, so
// a value built in either branch makes the whole expression a construction. A mutation looking only
// at a ternary's first branch survived all 325 corpus cases: every conditional it writes happens to
// construct on the left. The rows below were measured against React 7.1.1 before they were written,
// which is what separates a fixture from a guess about a survivor.
//
// The third row is the one that makes the other two mean something. Without a ternary that
// constructs in neither branch, a rule answering "any ternary is a construction" would pass the
// first two and be wrong about ordinary code.
func TestExhaustiveDepsConstructionRecursesThroughBranches(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		reports    bool
	}{
		{"a ternary constructing in its first branch",
			"function C() { const o = cond ? {} : other; useEffect(() => { console.log(o); }, [o]); }",
			true},
		{"a ternary constructing in its second branch",
			"function C() { const o = cond ? other : {}; useEffect(() => { console.log(o); }, [o]); }",
			true},
		{"a ternary constructing in neither branch",
			"function C() { const o = cond ? a : b; useEffect(() => { console.log(o); }, [o]); }",
			false},
		{"a logical operator constructing on its right",
			"function C() { const o = a || {}; useEffect(() => { console.log(o); }, [o]); }",
			true},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, ExhaustiveDeps, exhaustiveDepsFile, testCase.sourceText)
			if testCase.reports {
				rule_testing.ExpectFindings(test, result, "exhaustiveDepsConstruction")
				return
			}
			rule_testing.ExpectClean(test, result)
		})
	}
}

// Where the finding points, which no message-id assertion can see.
//
// Three of this rule's findings point at three different things and the choice is upstream's rather
// than convenient: the array as a whole for a list problem, the offending entry for an entry
// problem, and the declaration for a construction, because the fix is at the declaration and not at
// the Hook. A rule pointing all three at the Hook call would pass every other ExhaustiveDeps test.
func TestExhaustiveDepsPointsAtTheRightNode(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantText   string
	}{
		{"a list problem points at the whole array",
			"function C(props) { useEffect(() => { console.log(props.foo); }, []); }",
			"[]"},
		{"an entry problem points at the entry",
			"function C(props) { useEffect(() => { console.log(props.foo); }, [props.foo, 'x']); }",
			"'x'"},
		{"a construction points at the declaration, where the repair goes",
			"function C() { const o = {}; useEffect(() => { console.log(o); }, [o]); }",
			"o = {}"},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, ExhaustiveDeps, exhaustiveDepsFile, testCase.sourceText)
			if len(result.Diagnostics) == 0 {
				test.Fatal("no finding to read a span from")
			}
			last := result.Diagnostics[len(result.Diagnostics)-1]
			reported := result.SourceFile.Text()[last.Range.Pos():last.Range.End()]
			if reported != testCase.wantText {
				test.Errorf("the finding covers %q, want %q", reported, testCase.wantText)
			}
		})
	}
}

// The non-effect recompute, and the bug a surviving mutant found.
//
// `useMemo` and `useCallback` rebuild the whole suggested array from the reads rather than adding
// the missing entries to what was declared, so fixing a missing dependency also drops the entries
// that were never read. An effect keeps them. The corpus never separates the two, because a case
// needs a satisfying entry and a missing one and an author order that is not the sorted order, and
// no upstream case has all three.
//
// This test exists because a mutation disabling the recompute survived all 325 corpus cases, and
// then a direct comparison of the two code paths showed the mutant matching React on three shapes
// while the original did not. The survivor was right about the code: the missing paths were being
// sorted at gather time to make a Go map deterministic, which quietly sorted every suggestion. That
// is the sixth survivor category and this brief's list does not name it: a mutant that survives
// because the original is wrong.
//
// Every expectation below was read off React 7.1.1 before it was written.
func TestExhaustiveDepsNonEffectRebuildsTheArray(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantAdvice string
	}{
		{"a non-effect keeps the author's order for what it re-adds",
			"function C(props) { useMemo(() => { console.log(props.c, props.b, props.a); }, [props.c, props.b]); }",
			"Update the dependency array to [props.c, props.b, props.a]."},
		{"a non-effect drops an outer-scope entry it never reads",
			"const o = 1; function C(props) { useMemo(() => { console.log(props.b, props.a); }, [props.b, o]); }",
			"Update the dependency array to [props.b, props.a]."},
		// The one pair that separates the two code paths, and it took three wrong guesses to find.
		//
		// It needs all four of: a missing dependency, at least two satisfying entries, a declared
		// order that differs from the read order, and a declared array that is not already sorted so
		// no re-sort masks the difference. The callback reads b then c; the array declares c then b.
		// A non-effect rebuilds from the reads and answers in read order; an effect adds to what was
		// declared and answers in declared order. Both were read off React 7.1.1.
		//
		// A mutation disabling the recompute survived the 325-case corpus and then survived three
		// fixtures written for it, each from a hypothesis that was wrong about which input could
		// see it. The rule this brief already states is what got here: when a fixture written for a
		// survivor does not kill it, the hypothesis is what needs replacing, not the fixture count.
		{"a non-effect answers in read order where an effect answers in declared order",
			"function C(props) { useMemo(() => { console.log(props.b, props.c, props.a); }, [props.c, props.b]); }",
			"Update the dependency array to [props.b, props.c, props.a]."},
		{"the same input as an effect keeps the declared order",
			"function C(props) { useEffect(() => { console.log(props.b, props.c, props.a); }, [props.c, props.b]); }",
			"Update the dependency array to [props.c, props.b, props.a]."},
		{"a non-effect drops an unread local while keeping read order",
			"function C(props) { const u = someFunc(); useCallback(() => { console.log(props.b, props.a); }, [u, props.b]); }",
			"Update the dependency array to [props.b, props.a]."},
		// The effect side, so the asymmetry is pinned from both directions rather than only from
		// the branch that changes. The distinguishing entry has to be a local that is never read:
		// an outer-scope entry is dropped by both, which is a wrong guess this test made first and
		// React corrected. The two rows below are the same input under two hook names.
		{"an effect keeps an unread local",
			"function C(props) { const u = someFunc(); useEffect(() => { console.log(props.b, props.a); }, [props.b, u]); }",
			"Update the dependency array to [props.a, props.b, u]."},
		{"a non-effect drops the same unread local",
			"function C(props) { const u = someFunc(); useMemo(() => { console.log(props.b, props.a); }, [props.b, u]); }",
			"Update the dependency array to [props.a, props.b]."},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, ExhaustiveDeps, exhaustiveDepsFile, testCase.sourceText)
			if len(result.Diagnostics) != 1 || len(result.Diagnostics[0].Suggestions) != 1 {
				test.Fatalf("want one finding carrying one suggestion, got %d findings",
					len(result.Diagnostics))
			}
			if advice := result.Diagnostics[0].Suggestions[0].Message.Description; advice != testCase.wantAdvice {
				test.Errorf("advice was %q, want %q", advice, testCase.wantAdvice)
			}
		})
	}
}

// exhaustiveDepsWithOptions runs a fixture through the registered decoder with the given options.
func exhaustiveDepsWithOptions(test *testing.T, optionsJson string, sourceText string) rule_testing.Result {
	test.Helper()
	decoded, decodeOptionsError := rule.DecodeOptionsInto[ExhaustiveDepsOptions]()(json.RawMessage(optionsJson))
	if decodeOptionsError != nil {
		test.Fatalf("the decoder refused %s: %v", optionsJson, decodeOptionsError)
	}
	return rule_testing.RunTypedWithOptions(test, ExhaustiveDeps, exhaustiveDepsFile, sourceText, decoded)
}

// requireExplicitEffectDeps, from React's row and its controls: an effect with no second argument
// reports, an explicit `undefined` is an answer, and the option is what turns it on.
func TestExhaustiveDepsRequireExplicitEffectDeps(test *testing.T) {
	test.Parallel()

	const required = `{"requireExplicitEffectDeps": true}`
	cases := []struct {
		name        string
		optionsJson string
		sourceText  string
		wantIds     []string
	}{
		{"React's row: an effect with no array", required,
			"function MyComponent(props) { useEffect(() => { console.log(props.foo); }); }",
			[]string{"exhaustiveDepsRequireExplicitEffectDeps"}},
		{"an explicit undefined answers it", required,
			"function MyComponent(props) { useEffect(() => { console.log(props.foo); }, undefined); }",
			nil},
		{"without the option the same effect is clean", `{}`,
			"function MyComponent(props) { useEffect(() => { console.log(props.foo); }); }",
			nil},
		{"a Hook that is not an effect is not asked", required,
			"function MyComponent(props) { useMemo(() => props.foo); }",
			[]string{"exhaustiveDepsUselessWithoutDependencies"}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := exhaustiveDepsWithOptions(test, testCase.optionsJson, testCase.sourceText)
			if len(testCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// experimental_autoDependenciesHooks, from React's three rows: a literal `null` array is no array to
// check, the absent array is not the setState loop, and a real array is still checked.
func TestExhaustiveDepsAutoDependenciesHooks(test *testing.T) {
	test.Parallel()

	const auto = `{"additionalHooks": "useSpecialEffect", "experimental_autoDependenciesHooks": ["useSpecialEffect"]}`
	const additionalOnly = `{"additionalHooks": "useSpecialEffect"}`
	const setStateWithoutArray = "function MyComponent() { const [state, setState] = React.useState<number>(0); " +
		"useSpecialEffect(() => { const someNumber: typeof state = 2; setState(prevState => prevState + someNumber); }) }"
	cases := []struct {
		name        string
		optionsJson string
		sourceText  string
		wantIds     []string
	}{
		{"a null array behaves like no array", auto,
			"function MyComponent(props) { useSpecialEffect(() => { console.log(props.foo); }, null); }",
			nil},
		{"the absent array is not the setState loop", auto, setStateWithoutArray, nil},
		{"the same Hook not named auto is the setState loop", additionalOnly, setStateWithoutArray,
			[]string{"exhaustiveDepsSetStateNoDependencies"}},
		{"a real array is still checked", auto,
			"function MyComponent() { const [state, setState] = React.useState<number>(0); " +
				"useSpecialEffect(() => { const someNumber: typeof state = 2; setState(prevState => prevState + someNumber + state); }, []) }",
			[]string{"exhaustiveDepsMissing"}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := exhaustiveDepsWithOptions(test, testCase.optionsJson, testCase.sourceText)
			if len(testCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// enableDangerousAutofixThisMayCauseInfiniteLoops, at each of the five places React offers a repair,
// with the source React's own fixer produces, measured through ESLint's verifyAndFix on the installed
// build. Without the option none of them is applied, which the last row pins.
func TestExhaustiveDepsDangerousAutofix(test *testing.T) {
	test.Parallel()

	const dangerous = `{"enableDangerousAutofixThisMayCauseInfiniteLoops": true}`
	cases := []struct {
		name       string
		sourceText string
		wantId     string
		wantSource string
	}{
		{"React's row: the corrected array",
			"function MyComponent() { const local = {}; useEffect(() => { console.log(local); }, []); }",
			"exhaustiveDepsMissing",
			"function MyComponent() { const local = {}; useEffect(() => { console.log(local); }, [local]); }"},
		{"a callback that is not a function written here",
			"function MyComponent() { const myEffect = debounce(() => {}, 1); useEffect(myEffect, []); }",
			"exhaustiveDepsMissing",
			"function MyComponent() { const myEffect = debounce(() => {}, 1); useEffect(myEffect, [myEffect]); }"},
		{"an array added to an effect that sets state",
			"function MyComponent() { const [data, setData] = useState(0); useEffect(() => { setData(1); }); }",
			"exhaustiveDepsSetStateNoDependencies",
			"function MyComponent() { const [data, setData] = useState(0); useEffect(() => { setData(1); }, []); }"},
		{"a useEffectEvent function removed from the array",
			"function MyComponent() { const onEvent = useEffectEvent(() => {}); useEffect(() => { onEvent(); }, [onEvent]); }",
			"exhaustiveDepsEffectEvent",
			"function MyComponent() { const onEvent = useEffectEvent(() => {}); useEffect(() => { onEvent(); }, []); }"},
		{"a function used outside the Hook wrapped in useCallback",
			"function MyComponent() { const handle = () => {}; useEffect(() => { handle(); }, [handle]); return handle; }",
			"exhaustiveDepsConstruction",
			"function MyComponent() { const handle = useCallback(() => {}); useEffect(() => { handle(); }, [handle]); return handle; }"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := exhaustiveDepsWithOptions(test, dangerous, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, testCase.wantId)
			rule_testing.ExpectFixedSource(test, result, testCase.wantSource+"\n")

			// The control: without the option the finding stands and carries no fix.
			unconfigured := exhaustiveDepsWithOptions(test, `{}`, testCase.sourceText)
			rule_testing.ExpectFindings(test, unconfigured, testCase.wantId)
			for _, diagnostic := range unconfigured.Diagnostics {
				if len(diagnostic.Fixes) > 0 {
					test.Errorf("without the option %s carries a fix", diagnostic.Message.Id)
				}
			}
		})
	}
}
