//go:build cohere_rules

package driver

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"weak"

	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/system-inc/cohere/internal/testing/collected_memory"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// walkedMixedTree is a graph of the mixed tree in directory, walked with rules and type-checked by the walk as a run's
// is, and what the walk found.
func walkedMixedTree(test *testing.T, directory string, rules []rule.Entry) (*program.Graph, program.Result) {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json",
		CurrentDirectory:      directory,
		Checkers:              2,
	})
	if buildError != nil {
		test.Fatalf("building the mixed tree: %v", buildError)
	}
	graph.FusedCheck = program.NewFusedCheck()
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules)
	if walkError != nil {
		test.Fatalf("walking the mixed tree: %v", walkError)
	}
	return graph, result
}

// heldAfterLettingGo walks the mixed tree with rules, lets go, and says what is then still in memory of the program and
// its checkers once each was collected for within limit. The graph and what the walk found are kept throughout, as a
// run keeps them.
func heldAfterLettingGo(test *testing.T, directory string, rules []rule.Entry, limit time.Duration) []string {
	test.Helper()
	graph, result := walkedMixedTree(test, directory, rules)
	walked, checkers := weakProgram(graph)
	graph.LetGo()
	held := []string{}
	if !collected_memory.IsLetGoWithin(limit, func() bool { return walked.Value() == nil }) {
		held = append(held, "the program")
	}
	if !collected_memory.IsLetGoWithin(limit, func() bool {
		return !slices.ContainsFunc(checkers, func(each weak.Pointer[checker.Checker]) bool {
			return each.Value() != nil
		})
	}) {
		held = append(held, "a checker")
	}
	runtime.KeepAlive(graph)
	runtime.KeepAlive(result)
	return held
}

// weakProgram is graph's program and every checker of its files, held weakly.
func weakProgram(graph *program.Graph) (weak.Pointer[compiler.Program], []weak.Pointer[checker.Checker]) {
	checkers := []weak.Pointer[checker.Checker]{}
	for _, sourceFile := range graph.ProjectFiles() {
		owner, release := graph.CheckerForFile(context.Background(), sourceFile)
		release()
		if each := weak.Make(owner); !slices.Contains(checkers, each) {
			checkers = append(checkers, each)
		}
	}
	return weak.Make(graph.Program), checkers
}

// rulesHolding is the names of the rules that keep the program or a checker once it is let go, found by halving rules
// until each half that holds is one rule. Two halves that hold nothing apart are named together. The rules together
// have limit to let go. Each half has five seconds, since a rule that holds is waited for at every halving, and at a
// minute each the search would outlast go's limit for a test and name nothing.
func rulesHolding(test *testing.T, directory string, rules []rule.Entry, limit time.Duration) []string {
	test.Helper()
	held := heldAfterLettingGo(test, directory, rules, limit)
	if len(held) == 0 {
		return nil
	}
	if len(rules) == 1 {
		return []string{rules[0].Name + " keeps " + strings.Join(held, " and ")}
	}
	half := len(rules) / 2
	holding := slices.Concat(
		rulesHolding(test, directory, rules[:half], 5*time.Second),
		rulesHolding(test, directory, rules[half:], 5*time.Second),
	)
	if len(holding) == 0 {
		return []string{"some of the " + rules[0].Name + " to " + rules[len(rules)-1].Name + " rules, only together"}
	}
	return holding
}

// No rule keeps the program it walked, or a checker of it, once the run lets go. Every registered rule walks a tree
// shaped to fill the caches the rules keep, and a cache that holds a program, a checker, or one of a checker's symbols
// or types is red here by its rule's name. Such a cache belongs in a rule.CheckerMemo. A cache the tree doesn't drive
// its rule to fill holds nothing here and goes unseen, so a new one needs a file in the tree that fills it.
//
// Not parallel: the caches are the process's, and a rule that keeps a program in a slot of its own would look clean if
// another test's walk had just taken the slot.
func TestNoRuleKeepsAProgramTheRunLetGo(test *testing.T) {
	directory := writeMixedTree(test)
	rules := rulesAtTree(test, directory)

	graph, _ := walkedMixedTree(test, directory, rules)
	want := []string{"defaultLibraryGlobals", "exactHolderAnswers"}
	if names := rule.LetGoOf(graph.Program); !slices.Equal(names, want) {
		test.Errorf("the walk filled the memos %q, want %q; one no rule fills here is never seen to be let go, so "+
			"grow the mixed tree until a rule asks it, and add a new memo to the list", names, want)
	}

	for _, holding := range rulesHolding(test, directory, rules, time.Minute) {
		test.Errorf("after the run let go, %s", holding)
	}
}

// One run letting go of its program leaves the rules of another run over another project what they need: a project
// walked again and again finds the same while others are walked and let go beside it, and under -race no cache is read
// and cleared at once. That a memo is cleared for one program alone is TestLettingGoOfAProgramLeavesAnotherPrograms'.
func TestLettingGoBesideAnotherWalkChangesNothingItFinds(test *testing.T) {
	test.Parallel()
	directory := writeMixedTree(test)
	rules := rulesAtTree(test, directory)
	alone, _ := walkMixedTree(test, directory, 2, false)
	if len(alone) == 0 {
		test.Fatal("the walk alone found nothing, so an equal one beside others proves nothing")
	}

	const rounds = 3
	var walks sync.WaitGroup
	found := make([][]string, rounds)
	for round := range rounds {
		walks.Go(func() {
			found[round], _ = walkMixedTree(test, directory, 2, false)
		})
		walks.Go(func() {
			graph, _ := walkedMixedTree(test, directory, rules)
			graph.LetGo()
		})
	}
	walks.Wait()
	for round, lines := range found {
		if !slices.Equal(alone, lines) {
			test.Errorf("walk %d, beside programs being let go, differs from the walk alone; only on one side:\n%s",
				round, onlyOneSide(alone, lines))
		}
	}
}

// A run that fixes a file lets go of the program it walked before it builds the next one, and nothing the run itself
// keeps holds it either: the early format pass, the caches it carries over, or what the walk found.
func TestARunThatFixesLetsGoOfTheWalkedProgram(test *testing.T) {
	test.Parallel()
	for name, arguments := range map[string][]string{
		"cached":    nil,
		"not":       {"--no-cache"},
		"no format": {"--no-format"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			for fileName, contents := range map[string]string{
				"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",` +
					`"module":"esnext","moduleResolution":"bundler"},"include":["source"]}`,
				"Cohere.ts":         settings_fixture.CohereTypeScript(`{"rules":{"prefer-const":"error"}}`),
				"package.json":      `{"name":"fixture","private":true,"type":"module"}`,
				".gitignore":        ".cache/\nnode_modules/\n",
				"source/fixable.ts": "export function fixable(): number {\n    let one = 1;\n    return one;\n}\n",
				"source/other.ts":   "export const other: number = 2;\n",
			} {
				path := filepath.Join(root, filepath.FromSlash(fileName))
				if createError := os.MkdirAll(filepath.Dir(path), 0o755); createError != nil {
					test.Fatal(createError)
				}
				if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			}
			output, exitCode := runCohereInProcessWithEnvironment(test, root,
				[]string{testLetGoVariable + "=1"}, arguments...)
			if exitCode != 0 {
				test.Fatalf("exit %d, want 0:\n%s", exitCode, output)
			}
			if !strings.Contains(output, "let go: the walked program is gone, collected by the test") {
				test.Errorf("the run still held the program it walked, or never let go:\n%s", output)
			}
			if !strings.Contains(output, "types: 0 diagnostics over 2 files") {
				test.Errorf("the rebuilt graph's two files were not checked:\n%s", output)
			}
		})
	}
}
