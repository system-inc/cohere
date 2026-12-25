package nexus

import (
	"maps"
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// ownershipCalls are generic calls whose type parameter is read from the object handed to them, one of which hands it
// on to a function.
const ownershipCalls = `export declare function hold<Value>(value: Value): Value;
export declare function pipe<Value>(value: Value, read: (value: Value) => unknown): void;
`

// ownershipBeforeBooleans is asking and nexus/consistency-require-boolean-name as one rule, asking hearing each node
// first, so a row can show what asking whose a name is leaves for a rule that reads types.
func ownershipBeforeBooleans[Options any](asking rule.Rule[Options]) rule.Rule[rule.NoOptions] {
	both := ConsistencyRequireBooleanName
	both.TypeReach = rule.TypeReachContents
	both.ProgramReads |= asking.ProgramReads
	both.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		listeners := maps.Clone(asking.Run(ruleContext, rule.Given[Options]{}))
		for kind, second := range ConsistencyRequireBooleanName.Run(ruleContext, options) {
			first := listeners[kind]
			listeners[kind] = func(node *ast.Node) {
				if first != nil {
					first(node)
				}
				second(node)
			}
		}
		return listeners
	}
	return both
}

// askedOfEachKey is a rule that reports nothing and puts ask to each key of an object literal it hears.
func askedOfEachKey(ask func(ruleContext rule.Context, member *ast.Node)) rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindIdentifier: func(node *ast.Node) {
				if node.Parent.Kind == ast.KindPropertyAssignment && node.Parent.Name() == node {
					ask(ruleContext, node.Parent)
				}
			}}
		},
	}
}

// Asking whose a literal's key is leaves the call around the literal with the types it really has. The checker types a
// function's parameters once, so were the call first resolved without the literal, `held` would be unknown for every
// later question, and the same rule would miss the name in the function.
func TestDeclaredNameOwnershipLeavesACallsTypesToTheRuleThatAsked(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "a boolean's",
			source: ownershipCalls + `pipe({ count: 1, open: true }, (held) => ({ ready: held.open }));
pipe(hold({ count: 1, closed: true }), (held) => ({ live: held.closed }));`,
			want: []string{
				"stateQuestion open", "stateQuestion ready", "stateQuestion closed", "stateQuestion live",
			},
		},
	})
	runFieldNameCases(test, ConsistencyRequireTimeUnit, []fieldNameCase{
		{
			name: "a time's",
			source: ownershipCalls + `pipe({ startedAt: 'now', delay: 5 }, (held) => ({ timeout: held.delay }));
pipe(hold({ endedAt: 'now', delay: 5 }), (held) => ({ timeout: held.delay }));`,
			want: []string{"duration delay", "duration timeout", "duration delay", "duration timeout"},
		},
	})
	runDurationAtNameCases(test, durationAtNameDuration, []durationAtNameCase{
		{
			"a Duration's",
			ownershipCalls + `const span = Duration.fromSeconds(1);
pipe({ startedAt: 'now', span }, (held) => ({ endsAt: held.span }));
`,
			[]string{"endsAt"},
		},
	})
	runAnswerNameCases(test, []answerNameCase{
		{
			name: "an outcome's",
			source: "import { serve } from './outcomes';\n" + ownershipCalls +
				`pipe({ answerCount: 1, response: serve('/') }, (held) => ({ answer: held.response }));`,
			want: []string{answerNameText.Id + " answer"},
		},
	})
}

// The rules that judge a name by its words alone never read its type, so what they leave behind shows in another rule:
// a boolean in the function is still found by the rule that reads types, though it hears the key after them. The last
// rows ask each question about a literal's surroundings first and alone, so none of them is safe only because another
// came before it. Each row's source is its own: rows with the same files share a program and its checker, where the
// first to ask decides for the rest. The last two ask about the inner literal from the outer key, before the rule
// that reads types hears that key and resolves the call by asking for its type.
func TestDeclaredNameOwnershipLeavesACallsTypesToTheRulesAfterIt(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name   string
		asking rule.Rule[rule.NoOptions]
		source string
		want   []string
	}{
		{
			"an abbreviation", ownershipBeforeBooleans(ConsistencyNoAbbreviatedIdentifier),
			"pipe({ hasCfg: true }, (held) => ({ ready: held.hasCfg }));", []string{"hasCfg", "ready"},
		},
		{
			"a replaced word", ownershipBeforeBooleans(ConsistencyNoReplacedWord),
			"pipe({ hasFetched: true }, (held) => ({ ready: held.hasFetched }));", []string{"hasFetched", "ready"},
		},
		{
			"whether a key follows its context", ownershipBeforeBooleans(askedOfEachKey(
				func(ruleContext rule.Context, member *ast.Node) {
					keyFollowsContextualType(ruleContext, member, member.Name())
				})),
			"pipe({ isOpen: true }, (held) => ({ ready: held.isOpen }));", []string{"ready"},
		},
		{
			"whether a key names a record's entry", ownershipBeforeBooleans(askedOfEachKey(
				func(ruleContext rule.Context, member *ast.Node) { namesRecordEntry(ruleContext, member.Name()) })),
			"pipe({ isShown: true }, (held) => ({ ready: held.isShown }));", []string{"ready"},
		},
		{
			"whether a literal in another is under a missing type", ownershipBeforeBooleans(askedOfEachKey(
				func(ruleContext rule.Context, member *ast.Node) {
					if value := member.Initializer(); value.Kind == ast.KindObjectLiteralExpression {
						abbreviatedUnderUnresolvedContract(ruleContext, value)
					}
				})),
			"pipe({ page: { isOpen: true } }, (held) => ({ ready: held.page.isOpen }));", []string{"ready"},
		},
		{
			"whether a literal in a list is under a missing type", ownershipBeforeBooleans(askedOfEachKey(
				func(ruleContext rule.Context, member *ast.Node) {
					if value := member.Initializer(); value.Kind == ast.KindArrayLiteralExpression {
						abbreviatedUnderUnresolvedContract(ruleContext, value.Elements()[0])
					}
				})),
			"pipe({ rows: [{ isOpen: true }] }, (held) => ({ ready: held.rows[0]!.isOpen }));", []string{"ready"},
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{
				"subject.ts":    ownershipCalls + row.source,
				"tsconfig.json": `{ "compilerOptions": { "strict": true, "types": [] }, "include": ["**/*.ts"] }`,
			}
			result := rule_testing.RunTypedFilesGuarded(
				test, row.asking, files, "subject.ts", rule.Given[rule.NoOptions]{}, rule_testing.Guards{},
			)
			reported := []string{}
			for _, finding := range result.Diagnostics {
				reported = append(reported, result.SourceFile.Text()[finding.Range.Pos():finding.Range.End()])
			}
			if !slices.Equal(reported, row.want) {
				test.Fatalf("reported %q, want %q", reported, row.want)
			}
		})
	}
}
