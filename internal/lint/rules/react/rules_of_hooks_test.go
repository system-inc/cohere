package react

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/lint/rule"
	"github.com/system-inc/cohere/internal/lint/testing"
)

// TestRulesOfHooksSpans pins where each arm points.
//
// Upstream points two different places and `ExpectFindings` cannot see the difference: the
// `notComponent` arm covers the callee alone while every other arm covers the whole call
// expression. Measured on the release oxlint binary with `--format=json` rather than read from the
// Rust, and then confirmed against `call.callee.span()` in `function_error` versus `call.span`
// elsewhere. A port that pointed at the call in every arm passes the whole 150-case fixture set in
// TestRulesOfHooksStaysSilent and TestRulesOfHooksFires.
func TestRulesOfHooksSpans(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name     string
		source   string
		reported string
		id       string
	}{
		{
			name:     "conditionalCoversTheWholeCall",
			source:   "function Component() {\n  if (cond) { useHook(1); }\n}\n",
			reported: "useHook(1)",
			id:       "rulesOfHooksConditional",
		},
		{
			name:     "notComponentCoversTheCalleeAlone",
			source:   "function notAComponent() {\n  useHook(1);\n}\n",
			reported: "useHook",
			id:       "rulesOfHooksNotComponent",
		},
		{
			name:     "topLevelCoversTheWholeCall",
			source:   "useHook(1);\n",
			reported: "useHook(1)",
			id:       "rulesOfHooksTopLevel",
		},
		{
			name:     "loopCoversTheWholeCall",
			source:   "function Component() {\n  while (cond) { useHook(1); }\n}\n",
			reported: "useHook(1)",
			id:       "rulesOfHooksLoop",
		},
		{
			name:     "classComponentCoversTheWholeCall",
			source:   "class C {\n  m() { useHook(1); }\n}\n",
			reported: "useHook(1)",
			id:       "rulesOfHooksClassComponent",
		},
		{
			name:     "asyncCoversTheWholeCall",
			source:   "async function Component() {\n  useHook(1);\n}\n",
			reported: "useHook(1)",
			id:       "rulesOfHooksAsync",
		},
		{
			name:     "callbackCoversTheWholeCall",
			source:   "function Component() {\n  useEffect(() => { useHook(1); });\n}\n",
			reported: "useHook(1)",
			id:       "rulesOfHooksCallback",
		},
		{
			name:     "tryCatchUseCoversTheWholeCall",
			source:   "function Component() {\n  try { use(promise); } catch (e) {}\n}\n",
			reported: "use(promise)",
			id:       "rulesOfHooksTryCatchUse",
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, RulesOfHooks, "component.jsx", testCase.source)
			if len(result.Diagnostics) != 1 {
				test.Fatalf("expected exactly one finding, got %d: %v", len(result.Diagnostics), result.MessageIds())
			}
			diagnostic := result.Diagnostics[0]
			// Asserted against a literal typed here rather than against the rule's own message
			// constant, so a mutation moving the id cannot move both sides together.
			if diagnostic.Message.Id != testCase.id {
				test.Errorf("expected id %q, got %q", testCase.id, diagnostic.Message.Id)
			}
			reported := testCase.source[diagnostic.Range.Pos():diagnostic.Range.End()]
			if reported != testCase.reported {
				test.Errorf("expected the finding to cover %q, got %q", testCase.reported, reported)
			}
		})
	}
}

// TestRulesOfHooksMessages pins the message identifiers and their descriptions.
//
// `rule.Message` carries no format verbs, so there is nothing rendered and nothing to interpolate;
// the guard is an equality check on the id and a prefix check on the sentence a reader sees. Both
// literals are typed here rather than read off the rule.
func TestRulesOfHooksMessages(test *testing.T) {
	test.Parallel()

	pairs := []struct {
		id         string
		startsWith string
		actualId   string
		actualText string
	}{
		{
			"rulesOfHooksConditional",
			"This Hook is not called on every render path",
			messageRulesOfHooksConditional.Id,
			messageRulesOfHooksConditional.Description,
		},
		{
			"rulesOfHooksLoop",
			"This Hook can run more than once in a single render",
			messageRulesOfHooksLoop.Id,
			messageRulesOfHooksLoop.Description,
		},
		{
			"rulesOfHooksTopLevel",
			"A Hook called at module scope",
			messageRulesOfHooksTopLevel.Id,
			messageRulesOfHooksTopLevel.Description,
		},
		{
			"rulesOfHooksClassComponent",
			"A class component does not render through the Hook dispatcher",
			messageRulesOfHooksClassComponent.Id,
			messageRulesOfHooksClassComponent.Description,
		},
		{
			"rulesOfHooksCallback",
			"This Hook is called inside a callback rather than during render",
			messageRulesOfHooksCallback.Id,
			messageRulesOfHooksCallback.Description,
		},
		{
			"rulesOfHooksNotComponent",
			"This Hook is called from a plain function",
			messageRulesOfHooksNotComponent.Id,
			messageRulesOfHooksNotComponent.Description,
		},
		{
			"rulesOfHooksAsync",
			"An async function body resumes after its awaits",
			messageRulesOfHooksAsync.Id,
			messageRulesOfHooksAsync.Description,
		},
		{
			"rulesOfHooksTryCatchUse",
			"`use` suspends by throwing a promise",
			messageRulesOfHooksTryCatchUse.Id,
			messageRulesOfHooksTryCatchUse.Description,
		},
		{
			"rulesOfHooksEffectEventEscape",
			"`useEffectEvent` returns a function",
			messageRulesOfHooksEffectEventEscape.Id,
			messageRulesOfHooksEffectEventEscape.Description,
		},
	}
	for _, pair := range pairs {
		if pair.actualId != pair.id {
			test.Errorf("expected id %q, got %q", pair.id, pair.actualId)
		}
		if !strings.HasPrefix(pair.actualText, pair.startsWith) {
			test.Errorf(
				"expected the description for %q to start with %q, got %q",
				pair.id,
				pair.startsWith,
				pair.actualText,
			)
		}
	}
}

// TestRulesOfHooksBeyondTheCorpus covers what upstream's corpus does not write, from reading the two
// implementations rather than from the fixtures.
//
// Each case says which reading produced it, because a case invented from the same belief as the code
// tests nothing.
func TestRulesOfHooksBeyondTheCorpus(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
		ids    []string
		reason string
	}{
		{
			name:   "hookInAFinallyThatCertainlyRuns",
			source: "function Component() {\n  try { f(); } finally { useHook(); }\n}\n",
			ids:    []string{"rulesOfHooksConditional"},
			reason: "Both upstream implementations report this, and the reason THIS rule reports " +
				"it is not the reason it first looks like. The graph lays a `finally` body out " +
				"twice with the same positions and the two copies disagree about whether the Hook " +
				"is on every final path, so which copy wins looks decisive. It is not: a `finally` " +
				"is syntactically inside a `TryStatement`, so the try arm answers above the graph " +
				"and neither copy is ever consulted. Recorded because a mutation flipping the copy " +
				"preference survived this fixture, which is what revealed the branch was subsumed.",
		},
		{
			name:   "bareUseIsAHook",
			source: "function notAComponent() {\n  use(promise);\n}\n",
			ids:    []string{"rulesOfHooksNotComponent"},
			reason: "`internal/utilities/react.IsHookName` answers false for a bare `use`, and both " +
				"upstream implementations answer true. No upstream case writes bare `use` inside a " +
				"badly-named function, so nothing in the imported corpus separates the shelf helper " +
				"from this rule's own predicate on this input.",
		},
		{
			name:   "digitAfterThePrefixIsAHook",
			source: "function notAComponent() {\n  use42();\n}\n",
			ids:    []string{"rulesOfHooksNotComponent"},
			reason: "Same predicate, the other half. The shelf helper tests `unicode.IsUpper` alone " +
				"and answers false for a digit. Upstream case 133 covers `Hook.use42()` through a " +
				"namespace; the bare spelling is not in the corpus.",
		},
		{
			name:   "objectLiteralMethodIsNotAClass",
			source: "({ g() { useState(); } });\n",
			ids:    []string{"rulesOfHooksNotComponent"},
			reason: "An object-literal method parses to the same KindMethodDeclaration a class " +
				"method does. This rule reported `classComponent` here on its first run. The " +
				"corpus does cover it, at case 101, and this case exists so a future edit to " +
				"`isClassMemberFunction` fails against the shape rather than against a nine-finding " +
				"multi-statement fixture where one wrong arm is hard to see.",
		},
		{
			name:   "unreachableHookIsNotThisRulesProblem",
			source: "function Component() {\n  return;\n  useHook();\n}\n",
			ids:    nil,
			reason: "Upstream's `useUnreachable` pass case says so, and this is the same shape " +
				"under a component name rather than a hook name so the silence cannot be coming " +
				"from the name test.",
		},
		{
			name:   "unreachableHookInsideATryStillReports",
			source: "function Component() {\n  try { throw err; useHook(); } catch {}\n}\n",
			ids:    []string{"rulesOfHooksConditional"},
			reason: "The pair to the case above, and the one that fixes their ordering. `try` is " +
				"answered before reachability, so these two shapes differ only in whether a `try` " +
				"wraps them and they reach opposite verdicts.",
		},
		{
			name:   "memoCallbackIsAComponent",
			source: "const C = memo(function () {\n  if (cond) { useHook(); }\n});\n",
			ids:    []string{"rulesOfHooksConditional"},
			reason: "A bare `memo` rather than `React.memo`, which the corpus writes. It must reach " +
				"the conditional arm rather than the callback arm, which is the only thing that " +
				"separates `isNonReactFunctionArgument` from a plain call-argument test.",
		},
		{
			name:   "destructuringAssignmentDefaultSuppliesNoName",
			source: "({k = () => { useState(); }} = {});\n",
			ids:    nil,
			reason: "The pair to the binding-declaration spelling below it. Upstream case 101 " +
				"writes both one line apart and reports only the declaration form, which is the " +
				"only statement in the whole corpus establishing it and is invisible inside a " +
				"nine-finding fixture. Our parser calls this a shorthand property assignment, " +
				"which is exactly the arm `declarationIdentifierOf` refuses to read.",
		},
		{
			name:   "destructuringDeclarationDefaultSuppliesAName",
			source: "const {j = () => { useState(); }} = {};\n",
			ids:    []string{"rulesOfHooksNotComponent"},
			reason: "The reporting half of the pair above, so a change collapsing the two shapes " +
				"into one answer fails whichever way it collapses them.",
		},
		{
			name:   "lowercaseNamespaceIsNotAHookCall",
			source: "function notAComponent() {\n  lowercase.useState();\n}\n",
			ids:    nil,
			reason: "The member spelling requires a component-named object. Upstream case 133 writes " +
				"only `Hook.` as the object, so nothing in the corpus shows what a lowercase " +
				"namespace does.",
		},
		{
			name:   "doWhileBodyIsALoopThoughTheGraphSaysOtherwise",
			source: "function Component() {\n  do { useHook(); } while (cond);\n}\n",
			ids:    []string{"rulesOfHooksLoop"},
			reason: "The graph answers cyclic=false and onEveryFinal=true for this body, both " +
				"correctly, because the back edge enters the test rather than the body. Only the " +
				"syntax says the body repeats. The corpus covers it at case 90; this duplicate " +
				"exists so the syntactic check has a fixture naming what it is for.",
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, RulesOfHooks, "component.jsx", testCase.source)
			if len(testCase.ids) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.ids...)
		})
	}
}

const rulesOfHooksOptionFile = "/repository/source/RulesOfHooksOption.tsx"

// TestRulesOfHooksAdditionalHooksChangesNothing pins upstream's inert option: the decoder accepts it,
// and the findings with it are the findings without it, which is what the installed build does.
func TestRulesOfHooksAdditionalHooksChangesNothing(test *testing.T) {
	test.Parallel()

	decoded, decodeOptionsError := rule.DecodeOptionsInto[RulesOfHooksOptions]()(
		[]byte(`{"additionalHooks": "useCustomEffect"}`),
	)
	if decodeOptionsError != nil {
		test.Fatalf("decoding additionalHooks: %v", decodeOptionsError)
	}
	const source = "function MyComponent(props) { if (props.on) { useCustomEffect(() => {}); useState(0); } }"
	with := rule_testing.RunWithOptions(test, RulesOfHooks, rulesOfHooksOptionFile, source, decoded)
	without := rule_testing.Run(test, RulesOfHooks, rulesOfHooksOptionFile, source)
	if strings.Join(with.MessageIds(), ",") != strings.Join(without.MessageIds(), ",") || len(with.Diagnostics) == 0 {
		test.Errorf("with the option %v, without %v; want the same, non-empty", with.MessageIds(), without.MessageIds())
	}

	if _, decodeOptionsError := rule.DecodeOptionsInto[RulesOfHooksOptions]()(
		[]byte(`{"additionalEffectHooks": "x"}`),
	); decodeOptionsError == nil {
		test.Error("the settings key decoded as an option; upstream's schema has only additionalHooks")
	}
}
