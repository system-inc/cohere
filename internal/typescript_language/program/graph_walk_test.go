package program_test

import (
	"context"
	"fmt"
	"maps"
	"path"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// nestedFiles is a project whose holder.ts works a type out only since it worked out half of it first, and twelve files
// that use it. A checker that never saw the half is asked for one deeper than it goes.
func nestedFiles() map[string]string {
	files := map[string]string{
		"grow.ts": "type Less<Size extends number, Held extends 0[] = []> =\n" +
			"    [...Held, 0]['length'] extends Size ? Held['length'] : Less<Size, [...Held, 0]>;\n" +
			"export type Nest<Size extends number> = Size extends 1 ? { end: 1 } :\n" +
			"    { next: Nest<Less<Size>> }['next'] & { size: Size };\n",
		"holder.ts": "import type { Nest } from './grow';\n\nexport type Half = Nest<30>;\n" +
			"export interface Holder {\n    readonly held: Nest<60>;\n}\n",
	}
	for index := range 12 {
		files[fmt.Sprintf("uses%02d.ts", index)] = "import type { Holder } from './holder';\n" +
			"export function uses(holder: Holder): string {\n    return typeof holder;\n}\n"
	}
	return files
}

// askNested asks each file that uses the nested type for it, and reports the file where it was answered `any`.
func askNested(ruleContext rule.Context) {
	if !strings.HasPrefix(path.Base(ruleContext.SourceFile.FileName().AsString()), "uses") {
		return
	}
	parameter := ruleContext.SourceFile.Statements.Nodes[1].AsFunctionDeclaration().Parameters.Nodes[0]
	for _, property := range ruleContext.TypeChecker.GetPropertiesOfType(
		ruleContext.TypeChecker.GetTypeAtLocation(parameter.Name()),
	) {
		if ruleContext.TypeChecker.GetTypeOfSymbol(property).Flags()&checker.TypeFlagsAny != 0 {
			ruleContext.ReportNode(parameter, rule.Message{Id: "any", Description: "the type is any"})
		}
	}
}

// A rule stopped for a type that a check of the project in order works out is asked again on a checker that made one,
// with every other file, so neither the rule nor a file judged after it is left with `any`. A later walk of the graph
// is judged there from the start, since its own checkers answer `any` with no word. Nothing of either walk is kept, and
// the graph's own checkers are still known to have given up.
func TestARuleStoppedOnOneOfManyCheckersIsAskedAgainInOrder(test *testing.T) {
	test.Parallel()
	for _, isChecked := range []bool{true, false} {
		graph := expectingBuild(test, nestedFiles(), 4)
		if !isChecked {
			graph.FusedCheck = nil
		}
		walking := checkersWalking{wants: 2}
		var walked []*program.Graph
		for _, when := range []string{"first", "second"} {
			result, stopped := walkOnce(test, graph, graph.ProjectFiles(), func(ruleContext rule.Context) {
				walking.await(ruleContext.TypeChecker)
				askNested(ruleContext)
			})
			if stopped != 0 || len(result.Diagnostics) != 0 {
				test.Errorf("checked: %t, the %s walk stopped %v and was answered `any` in %d files", isChecked, when,
					result.Coverage.RulesCrashed, len(result.Diagnostics))
			}
			walked = append(walked, graph.Judge())
		}
		judge := walked[0]
		if judge == graph || walked[1] != judge || graph.JudgedInOrderFor() <= 0 {
			test.Fatalf("checked: %t, the walks weren't judged in order, so this shows nothing", isChecked)
		}
		if named := judge.GaveUpIn(context.Background()); len(named) != 0 {
			test.Errorf("checked: %t, the checker that judged gave up in %v", isChecked, named)
		}
		if !graph.GaveUp(context.Background()) {
			test.Errorf("checked: %t, the graph's own checkers are taken for ones that answered in full", isChecked)
		}
		graph.LetGo()
		if !judge.IsLetGo() || graph.Judge() != graph {
			test.Errorf("checked: %t, the graph let go of its program and not of the one that judged", isChecked)
		}
	}
}

// A graph that judges once, as an editor's save does, leaves the rule stopped.
func TestAGraphThatJudgesOnceLeavesTheRuleStopped(test *testing.T) {
	test.Parallel()
	graph := expectingBuild(test, nestedFiles(), 4)
	graph.JudgesOnce = true
	walking := checkersWalking{wants: 2}
	if _, stopped := walkOnce(test, graph, graph.ProjectFiles(), func(ruleContext rule.Context) {
		walking.await(ruleContext.TypeChecker)
		askNested(ruleContext)
	}); stopped == 0 || graph.Judge() != graph {
		test.Errorf("the rule was stopped on %d files, and judged in order: %t", stopped, graph.Judge() != graph)
	}
}

// Where the project itself holds a type TypeScript gives up on and expects no error, a check in order would hand every
// rule the answer it made up. A run that checks no types says nothing of that error, so there the rule stays stopped on
// every walk. A run that checks them says it, and so does one of a project that expects it, and neither stops a rule.
func TestARuleStoppedForAnErrorOfTheProjectStaysStopped(test *testing.T) {
	test.Parallel()
	held := "import type { Deep } from './base';\nexport interface Holder {\n"
	uses := nestedFiles()
	delete(uses, "grow.ts")
	const directive = "    // @ts-expect-error: deeper than the checker goes\n"
	for name, row := range map[string]struct {
		expects      string
		reportsTypes bool
		wantsStopped bool
	}{
		"no word of it":          {"", false, true},
		"the run says it":        {"", true, false},
		"the project expects it": {directive, false, false},
	} {
		files := maps.Clone(uses)
		files["base.ts"], files["holder.ts"] = deepType, held+row.expects+"    readonly held: Deep<5000>;\n}\n"
		graph := expectingBuild(test, files, 4)
		if graph.ReportsTypes = row.reportsTypes; !row.reportsTypes {
			graph.FusedCheck = nil
		}
		walking := checkersWalking{wants: 2}
		for _, when := range []string{"first", "second"} {
			result, stopped := walkOnce(test, graph, graph.ProjectFiles(), func(ruleContext rule.Context) {
				walking.await(ruleContext.TypeChecker)
				askNested(ruleContext)
			})
			if (stopped > 0) != row.wantsStopped {
				test.Errorf("%s: the %s walk stopped %v", name, when, result.Coverage.RulesCrashed)
			}
		}
		if (graph.Judge() != graph) != row.reportsTypes {
			test.Errorf("%s: the graph was judged in order: %t", name, !row.reportsTypes)
		}
		if named := graph.Judge().GaveUpIn(context.Background()); len(named) == 0 {
			test.Errorf("%s: the walk names no file whose types ran out", name)
		}
	}
}
