package typescript

import (
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestAPlaceIsHeardOnce: strict-void-return judges every function in a place each time it hears the place, so a table
// of handlers that each give back an `any` is heard once, and not once for each of them (#gz30c3q). What was said of
// one place is not said of another.
func TestAPlaceIsHeardOnce(test *testing.T) {
	test.Parallel()
	heard, answers := map[ast.Kind]int{}, []bool{}
	probe := rule.Rule[rule.NoOptions]{
		Name:             "probe",
		NeedsTypeChecker: true,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			unwanted := newUnwantedReturns(ruleContext)
			listen := func(node *ast.Node) {
				heard[node.Kind]++
				// Reports the first function of the table, and it alone.
				if node.Kind == ast.KindObjectLiteralExpression {
					first := node.AsObjectLiteralExpression().Properties.Nodes[0].AsPropertyAssignment().Initializer
					at := rule.TokenRange(ruleContext.SourceFile, first.AsArrowFunction().Body).Pos()
					unwanted.reported[unwantedReturn{place: unwanted.hearing, start: at}] = true
				}
			}
			unwanted.listeners = func() rule.Listeners {
				return rule.Listeners{ast.KindObjectLiteralExpression: listen, ast.KindCallExpression: listen}
			}
			return rule.Listeners{
				ast.KindArrowFunction: func(node *ast.Node) {
					body := node.AsArrowFunction().Body
					answers = append(answers, unwanted.isReported(node, body))
				},
			}
		},
	}
	rule_testing.RunTyped(test, probe, "file.ts", `declare function later(...runs: (() => void)[]): void;
declare const order: any;
export const table = { a: () => order.a, b: () => order.b, c: () => order.c };
later(() => order.d, () => order.e);
later(() => order.f);
`)
	if heard[ast.KindObjectLiteralExpression] != 1 || heard[ast.KindCallExpression] != 2 {
		test.Errorf("the table was heard %d times and the two calls %d, want 1 and 2",
			heard[ast.KindObjectLiteralExpression], heard[ast.KindCallExpression])
	}
	if want := []bool{true, false, false, false, false, false}; !slices.Equal(answers, want) {
		test.Errorf("reported: %v, want %v", answers, want)
	}
}
