package nexus

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// callerDataMutationCircle is a file of helpers that each change a list and a set, and hand both on to the helpers that
// next names, by their numbers.
func callerDataMutationCircle(size int, next func(index int) []int) string {
	text := &strings.Builder{}
	for index := range size {
		fmt.Fprintf(text, "function step%d(items: number[], seen: Set<number>): number {", index)
		text.WriteString(" items.push(0); seen.add(0);")
		for _, other := range next(index) {
			fmt.Fprintf(text, " step%d(items, seen);", other)
		}
		text.WriteString(" return items.length; }\n")
	}
	text.WriteString("export function run(items: number[]): number { return step0(items, new Set<number>()); }\n")
	return text.String()
}

// Whether a recursion owns what it hands on is worked out for a whole cycle of calls at once. The calls on it are gone
// through once for each parameter of one function, and not again for each parameter that is asked about, of which a
// file has as many as it has calls.
func TestTheCallsOfACircleAreFollowedOnceForEachParameter(test *testing.T) {
	test.Parallel()

	const parameters = 2
	for _, row := range []struct {
		name  string
		size  int
		calls int
		next  func(index int) []int
	}{
		{"a ring", 200, 200, func(index int) []int { return []int{(index + 1) % 200} }},
		{"each calls all the others", 30, 30 * 29, func(index int) []int {
			var others []int
			for other := range 30 {
				if other != index {
					others = append(others, other)
				}
			}
			return others
		}},
		{"each calls four", 100, 400, func(index int) []int {
			return []int{(index + 1) % 100, (index + 9) % 100, (index + 31) % 100, (index + 67) % 100}
		}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			source := callerDataMutationCircle(row.size, row.next)
			correctnessNoCallerDataMutationExpect(test,
				correctnessNoCallerDataMutationRun(test, source), "call step0(items, new Set<number>())")

			// counted runs the rule and then says how many calls were followed.
			counted := CorrectnessNoCallerDataMutation
			counted.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
				listeners := CorrectnessNoCallerDataMutation.Run(ruleContext, options)
				report := listeners[ast.KindEndOfFile]
				listeners[ast.KindEndOfFile] = func(node *ast.Node) {
					report(node)
					graph := callerDataMutationCallGraphOf(ruleContext, ruleContext.Program)
					ruleContext.ReportNode(node, rule.Message{Id: strconv.Itoa(graph.followed)})
				}
				return listeners
			}
			result := rule_testing.RunTyped(test, counted, correctnessNoCallerDataMutationFile, source)
			ids := result.MessageIds()
			followed, wrong := strconv.Atoi(ids[len(ids)-1])
			if wrong != nil || followed == 0 || followed > parameters*row.calls {
				test.Errorf("%s calls were followed, want at most %d of each parameter's %d",
					ids[len(ids)-1], parameters, row.calls)
			}
		})
	}
}
