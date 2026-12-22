package program_test

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A derived rule whose program data moved runs again alone: a file's other derived rules replay, and every walk
// agrees with one that has no cache (#b9t0ryq). In one application a rule's fingerprint covered half the program's
// text, so a comment anywhere there moved it, and keyed together with the rest it ran all 44 derived rules again on
// every file. Here two rules each read their own marker file: editing one marker runs its rule again on both files
// and replays the other's.
func TestADerivedRuleWhoseDataMovedRunsAgainAlone(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"red.ts":        "export {}; // red one\n",
		"blue.ts":       "export {}; // blue one\n",
		"a.ts":          "export const a = 1;\n",
		"b.ts":          "export const b = 2;\n",
	})
	backgroundContext := context.Background()
	key := program.HashRuleSet([]string{"derived"})
	var recorded *program.LintCache
	walk := func(cached bool) (program.Result, *sync.Map, *sync.Map) {
		test.Helper()
		graph, buildError := program.Build(
			program.Options{ConfigurationFileName: filepath.Join(root, "tsconfig.json"), CurrentDirectory: root},
		)
		if buildError != nil {
			test.Fatal(buildError)
		}
		redRuns, blueRuns := &sync.Map{}, &sync.Map{}
		rules := []rule.Rule[rule.NoOptions]{
			ownMarkerRule("test-red", "red.ts", redRuns),
			ownMarkerRule("test-blue", "blue.ts", blueRuns),
		}
		var reuse *program.FindingsReuse
		if cached {
			reuse = program.NewFindingsReuse(key, recorded, program.PathAnchor{})
			graph.FindingsReuse = reuse
		}
		result, walkError := graph.Walk(backgroundContext, graph.ProjectFiles(), rule_testing.EntriesOf(test, rules...))
		if walkError != nil {
			test.Fatal(walkError)
		}
		if cached {
			recorded = roundTripLintCache(test, reuse.Recorded())
		}
		return result, redRuns, blueRuns
	}
	requireAgrees := func(stage string, warm program.Result) {
		test.Helper()
		cold, _, _ := walk(false)
		if !reflect.DeepEqual(diagnosticKeys(warm.Diagnostics), diagnosticKeys(cold.Diagnostics)) {
			test.Errorf("%s: the replay differs from an uncached walk\n--- warm\n%v\n--- cold\n%v", stage,
				diagnosticKeys(warm.Diagnostics), diagnosticKeys(cold.Diagnostics))
		}
	}
	edit := func(name string, text string) {
		test.Helper()
		if writeError := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}

	walk(true)
	warm, redRuns, blueRuns := walk(true)
	if runsOf(redRuns) != 0 || runsOf(blueRuns) != 0 {
		test.Fatalf("nothing changed, and the rules ran on %d and %d files, want none", runsOf(redRuns),
			runsOf(blueRuns))
	}
	if want := (program.RuleReplays{Replayed: 8}); warm.DerivedRules != want {
		test.Errorf("nothing changed, and the walk counted %+v, want both rules replayed on all four files",
			warm.DerivedRules)
	}
	requireAgrees("unchanged", warm)

	edit("red.ts", "export {}; // red two\n")
	warm, redRuns, blueRuns = walk(true)
	if runsOf(redRuns) != 2 {
		test.Errorf("after red.ts changed the red rule ran on %d files, want a.ts and b.ts", runsOf(redRuns))
	}
	if runsOf(blueRuns) != 0 {
		test.Errorf("after red.ts changed the blue rule, whose data did not move, ran on %d files, want none",
			runsOf(blueRuns))
	}
	// blue.ts too: the red rule applies there and runs again, registering nothing, while the blue rule replays.
	if warm.DerivedRerun != 3 {
		test.Errorf("the walk counted %d files running a derived rule again, want a.ts, b.ts and blue.ts",
			warm.DerivedRerun)
	}
	// red.ts itself was walked, so neither of its rules is a replay or a second run of one.
	if want := (program.RuleReplays{Replayed: 3, RanAgain: 3}); warm.DerivedRules != want {
		test.Errorf("the walk counted %+v, want the blue rule replayed and the red one run again on three files each",
			warm.DerivedRules)
	}
	requireAgrees("red.ts edited", warm)

	// Then the other, so a replay of the rule that just ran again is held as well as its first run.
	edit("blue.ts", "export {}; // blue two\n")
	warm, redRuns, blueRuns = walk(true)
	if runsOf(redRuns) != 0 || runsOf(blueRuns) != 2 {
		test.Errorf("after blue.ts changed the rules ran on %d and %d files, want 0 and 2", runsOf(redRuns),
			runsOf(blueRuns))
	}
	requireAgrees("blue.ts edited", warm)
}

// ownMarkerRule is a derived rule that reports every variable declaration with the text of its own marker file,
// which it finds through the program's file list, and fingerprints exactly that text. runs counts the files it was
// run on, the markers excluded.
func ownMarkerRule(name string, marker string, runs *sync.Map) rule.Rule[rule.NoOptions] {
	text := func(program rule.Program) string {
		for _, sourceFile := range program.SourceFiles() {
			if filepath.Base(sourceFile.FileName().AsString()) == marker {
				return strings.TrimSpace(sourceFile.Text())
			}
		}
		return ""
	}
	return rule.Rule[rule.NoOptions]{
		Name:         name,
		ProgramReads: rule.ReadsOtherFiles,
		ProgramFingerprint: func(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
			return sha256.Sum256([]byte(text(program)))
		},
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			base := filepath.Base(ruleContext.SourceFile.FileName().AsString())
			if base == "red.ts" || base == "blue.ts" {
				return nil
			}
			*runCount(runs, base)++
			said := text(ruleContext.Program)
			return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
				ruleContext.ReportNode(node, rule.Message{Id: "marker", Description: name + " says " + said})
			}}
		},
	}
}
