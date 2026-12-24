package driver

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// roundsRules are three rules a round of fixes uncovers work for: test/names-now renames `later` to `now` with no
// types, test/asks-how-deep asks for Depth of a file that says `now`, and test/no-pause takes `debugger` out of a
// project that says it, asked once a round as it says it reads types.
func roundsRules(test *testing.T, depthOf func(over *checker.Checker)) []rule.Entry {
	test.Helper()
	return rule_testing.EntriesOf(test,
		rule.Rule[rule.NoOptions]{
			Name: "test/names-now",
			Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
				return rule.Listeners{ast.KindIdentifier: func(node *ast.Node) {
					if node.Text() == "later" {
						ruleContext.ReportNodeWithFixes(node, rule.Message{Id: "now", Description: "now"},
							ruleContext.ReplaceNode(node, "now"))
					}
				}}
			},
		},
		rule.Rule[rule.NoOptions]{
			Name:             "test/asks-how-deep",
			NeedsTypeChecker: true,
			Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
				return rule.Listeners{ast.KindIdentifier: func(node *ast.Node) {
					if node.Text() == "now" {
						depthOf(ruleContext.TypeChecker)
					}
				}}
			},
		},
		rule.Rule[rule.NoOptions]{
			Name:             "test/no-pause",
			NeedsTypeChecker: true,
			Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
				return rule.Listeners{ast.KindDebuggerStatement: func(node *ast.Node) {
					if strings.Contains(ruleContext.SourceFile.Text(), "now") {
						ruleContext.ReportNodeWithFixes(node, rule.Message{Id: "pause", Description: "pause"},
							ruleContext.RemoveNode(node))
					}
				}}
			},
		})
}

// A rule whose types run out in a later round, over what the first round's fixes wrote, stops the fixing there. What
// the first round repaired stays, since it was judged and type-checked by a program that answered in full, and what is
// left isn't repaired, not even by the round after, whose walk of the same program the checker answers with no word.
// The rounds' last walk, lint's to reuse, names the rule, and nothing is kept. With the types worked out, the same
// rounds repair everything and keep it.
//
// Not parallel: it runs the fix phase on testInvocation, which other tests swap the output and summary of
func TestTypesThatRunOutInALaterRoundStopTheFixing(test *testing.T) {
	restorePackageStateAfter(test)
	for depth, isAnswered := range map[string]bool{"5000": false, "50": true} {
		directory := test.TempDir()
		writeTree(test, directory, map[string]string{
			"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"skipLibCheck":true,"target":"es2022",` +
				`"module":"esnext","moduleResolution":"bundler","types":[]},"include":["*.ts"]}`,
			"Depth.d.ts": "type Deep<Size extends number, Held extends unknown[] = []> =\n" +
				"    Held['length'] extends Size ? Held : Deep<Size, [...Held, 0]>;\n" +
				"export type Depth = Deep<" + depth + ">;\n",
			// No file uses Depth, or the type check would be the first to ask for it.
			"First.ts":  "export const later = 1;\n",
			"Paused.ts": "export function paused(): void {\n    const later = 1;\n    debugger;\n    void later;\n}\n",
		})
		build := func(overlay map[string]string) (*program.Graph, time.Duration, error) {
			graph, buildError := program.Build(program.Options{
				ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory, Checkers: 1, Overlay: overlay,
			})
			return graph, 0, buildError
		}
		graph, _, buildError := build(nil)
		if buildError != nil {
			test.Fatal(buildError)
		}
		location := projectLocation{Root: directory, ConfigurationFileName: filepath.Join(directory, "tsconfig.json")}
		// The run's slot and its program hold the same findings, as a run's do, and a fix hands them on by the slot.
		slot := &programCaches{
			directory: testInvocation.cacheDirectory(directory),
			anchor:    program.NewPathAnchor(directory),
			table:     program.NewCacheTable(),
		}
		slot.keepOptionsOf(graph, location)
		if !reuseFindings(testInvocation, graph, location, slot) {
			test.Fatal("the run has no key for its findings, so it would keep none whatever the checker answered")
		}
		testInvocation.pendingTypes = slot
		guardOf := func(over *program.Graph) *typeGuard {
			return newTypeGuard(testInvocation, context.Background(), location, over, build)
		}
		rebuilding := programRebuild{
			invocation: testInvocation, location: location, build: build, everything: true, guardOf: guardOf,
		}
		rounds, repaired := 0, []int{}
		var over *program.Graph
		rules := roundsRules(test, func(typeChecker *checker.Checker) {
			for _, sourceFile := range over.Program.GetSourceFiles() {
				if filepath.Base(sourceFile.FileName().AsString()) == "Depth.d.ts" {
					statements := sourceFile.Statements.Nodes
					checker.CheckerGetTypeFromTypeNode(typeChecker,
						statements[len(statements)-1].AsTypeAliasDeclaration().Type)
				}
			}
		})
		outcome, fixed, fixError := settleFixes(
			fixedProgram{graph: graph, files: graph.ProjectFiles(), guard: guardOf(graph)},
			true,
			func(round fixedProgram, number int) (fixOutcome, error) {
				rounds, over = number, round.graph
				done, applyError := applyProposedFixes(
					testInvocation, context.Background(), round.graph, round.toWalk(), rules,
					func() (edit.Transform, []string) { return nil, nil },
					wholeTreeScope(), graph.Anchor.Root(), writeRootOf(test, directory), 0, true, nil,
					func() (runtimeFixHold, error) { return runtimeFixHold{}, nil },
					round.guard,
					nil,
				)
				repaired = append(repaired, changedCount(done.results))
				return done, applyError
			},
			rebuilding.next,
		)
		if fixError != nil {
			test.Fatal(fixError)
		}
		first, firstError := os.ReadFile(filepath.Join(directory, "First.ts"))
		paused, pausedError := os.ReadFile(filepath.Join(directory, "Paused.ts"))
		if firstError != nil || pausedError != nil {
			test.Fatal(firstError, pausedError)
		}
		if rounds < 3 || !strings.Contains(string(first), "const now") {
			test.Fatalf("at a depth of %s, %d rounds repaired %v and left %q", depth, rounds, repaired, first)
		}
		if isPaused := strings.Contains(string(paused), "debugger"); isPaused == isAnswered {
			test.Errorf("at a depth of %s, rounds repaired %v and left the pause in: %t", depth, repaired, isPaused)
		}
		if didTypesRunOut(outcome.walk.Coverage) == isAnswered || len(outcome.crashes) != 0 {
			test.Errorf("at a depth of %s the last walk ended rules at %v, and the rounds call crashes: %v", depth,
				outcome.walk.Coverage.RulesCrashed, outcome.crashes)
		}
		if fixed.graph.FindingsReuse == nil || fixed.graph.FindingsReuse != slot.findings {
			test.Fatalf("at a depth of %s the last program doesn't hold the findings the run's slot does", depth)
		}
		if isAnswered && len(outcome.walk.KeptFiles) == 0 {
			test.Errorf("at a depth of %s the last walk was handed nothing of the walks before it", depth)
		}
		if isKept := fixed.graph.FindingsReuse.Recorded() != nil; isKept != isAnswered {
			test.Errorf("at a depth of %s the rounds left findings for the next run: %t", depth, isKept)
		}
	}
}
