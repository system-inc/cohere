package program_test

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// fixtureFindingsKey is the key walkAndRecord keeps findings under.
var fixtureFindingsKey = program.HashRuleSet([]string{"fixture"})

// graphForTest is the program of the project at root as the disk holds it.
func graphForTest(test *testing.T, root string) *program.Graph {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatalf("build: %v", buildError)
	}
	return graph
}

// walkWith walks the files of graph called names, or every one when it names none, over reuse.
//
// Mutates: graph its walk reads and records findings through reuse
func walkWith(
	test *testing.T,
	graph *program.Graph,
	reuse *program.FindingsReuse,
	rules []rule.Entry,
	names ...string,
) program.Result {
	test.Helper()
	files := slices.DeleteFunc(slices.Clone(graph.ProjectFiles()), func(sourceFile *ast.SourceFile) bool {
		return len(names) > 0 && !slices.Contains(names, filepath.Base(sourceFile.FileName().AsString()))
	})
	graph.FindingsReuse = reuse
	result, walkError := graph.Walk(context.Background(), files, rules)
	if walkError != nil {
		test.Fatalf("walk: %v", walkError)
	}
	return result
}

// writeForTest writes contents to name under root.
func writeForTest(test *testing.T, root string, name string, contents string) {
	test.Helper()
	if writeError := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}

// baseNames is the names in files, a set of paths, without their folders, in order.
func baseNames(files map[string]bool) []string {
	names := []string{}
	for path := range files {
		names = append(names, filepath.Base(path))
	}
	slices.Sort(names)
	return names
}

// recordedNames is the names of the files cache holds an entry for, without their folders, in order.
func recordedNames(cache *program.LintCache) []string {
	files := map[string]bool{}
	for _, entry := range cache.Entries {
		files[entry.Path] = true
	}
	return baseNames(files)
}

// requireSameFindings fails when what a walk found isn't what a walk with no cache finds.
func requireSameFindings(test *testing.T, when string, found program.Result, truth program.Result) {
	test.Helper()
	if !reflect.DeepEqual(diagnosticKeys(found.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
		test.Errorf("%s the walk differs from one with no cache:\n found %v\n truth %v", when,
			diagnosticKeys(found.Diagnostics), diagnosticKeys(truth.Diagnostics))
	}
	if !reflect.DeepEqual(foldedCoverage(found.Coverage), foldedCoverage(truth.Coverage)) {
		test.Errorf("%s the walk's coverage differs from one with no cache", when)
	}
}

// The walks after a fix read what the ones before it found as they would what an earlier run saved. A file nothing
// changed isn't judged again, and an importer of the fixed one has the rules that see it asked again. Three rounds
// of a first run: the whole project, the one file the first round fixed, and the whole project again, which is where a
// file the small round never walked still has the entry of the round before. What the run saves is what a run that
// finds the project fixed saves.
func TestAWalkAfterAFixReadsWhatTheWalksBeforeItFound(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"value.ts":      "debugger;\nexport const value: string = '1';\n",
		"uses.ts":       "import { value } from './value';\nexport const negated = -value;\n",
		"apart.ts":      "export function apart(): void {\n    debugger;\n}\n",
	})
	rules := append(findingsReuseRules(test), typeAwareRule(test))

	first := program.NewFindingsReuse(fixtureFindingsKey, nil, program.PathAnchor{})
	before := walkWith(test, graphForTest(test, root), first, rules)
	requireSameFindings(test, "in the first round", before, plainWalk(test, root, rules))
	if len(before.Diagnostics) != 3 || len(before.KeptFiles) != 0 {
		test.Fatalf("the first round found %v and kept %v, want three findings and nothing kept",
			diagnosticKeys(before.Diagnostics), before.KeptFiles)
	}

	writeForTest(test, root, "value.ts", "export const value: number = 1;\n")
	fixed := graphForTest(test, root)
	second := first.After(fixtureFindingsKey, nil)
	if small := walkWith(test, fixed, second, rules, "value.ts"); len(small.KeptFiles) != 0 {
		test.Errorf("the round over the fixed file alone kept %v of the bytes before the fix", small.KeptFiles)
	}
	writeForTest(test, root, "value.ts", "export const value: number = 2;\n")
	third := second.After(fixtureFindingsKey, nil)
	last := walkWith(test, graphForTest(test, root), third, rules)

	requireSameFindings(test, "in the last round", last, plainWalk(test, root, rules))
	if kept := baseNames(last.KeptFiles); !slices.Equal(kept, []string{"apart.ts", "uses.ts"}) {
		test.Errorf("the last round kept %v, want the two files nothing changed", kept)
	}
	if last.TypeAwareRerun != 1 {
		test.Errorf("rules that see types ran again on %d kept files, want the importer alone", last.TypeAwareRerun)
	}
	if last.FilesReplayed != 0 {
		test.Errorf("%d files read as replayed from an earlier run, and there was none", last.FilesReplayed)
	}
	if _, clean := walkAndRecord(test, root, rules, nil); !reflect.DeepEqual(third.Recorded(), clean) {
		test.Errorf("the run saves\n%+v\nand one that finds the project fixed saves\n%+v", third.Recorded(), clean)
	}
}

// A run that makes its program again and walks nothing after it, as when type errors end it before it lints, still
// saves what its walks found, and nothing of a file none of them reached.
func TestARunThatEndsBeforeItsLastWalkSavesWhatItFound(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"stays.ts":      "export const stays = 1;\n",
		"edited.ts":     "export const edited = 1;\n",
		"removed.ts":    "export const removed = 1;\n",
	})
	rules := findingsReuseRules(test)
	_, saved := walkAndRecord(test, root, rules, nil)
	if removeError := os.Remove(filepath.Join(root, "removed.ts")); removeError != nil {
		test.Fatal(removeError)
	}
	writeForTest(test, root, "edited.ts", "export const edited = 2;\n")

	first := program.NewFindingsReuse(fixtureFindingsKey, saved, program.PathAnchor{})
	walkWith(test, graphForTest(test, root), first, rules)
	ended := first.After(fixtureFindingsKey, saved).After(fixtureFindingsKey, saved).Recorded()
	if names := recordedNames(ended); !slices.Equal(names, []string{"edited.ts", "stays.ts"}) {
		test.Fatalf("the run saved %v, want the two files it walked", names)
	}
	next, _ := walkAndRecord(test, root, rules, ended)
	if next.FilesReplayed != 2 {
		test.Errorf("the next run replays %d files, want both", next.FilesReplayed)
	}
	requireSameFindings(test, "in the next run", next, plainWalk(test, root, rules))
}

// When a fix moves the key findings are kept under, nothing the walks before it found is used, and what an earlier run
// saved under the new key is.
func TestNothingFoundUnderAnotherKeyOutlivesAFix(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"a.ts":          "export const a = 1;\n",
		"b.ts":          "export const b = 1;\n",
	})
	rules := findingsReuseRules(test)
	_, saved := walkAndRecord(test, root, rules, nil)
	moved := program.HashRuleSet([]string{"another"})
	for _, row := range []struct {
		name               string
		before             [sha256.Size]byte
		after              [sha256.Size]byte
		replayed, isWalked int
	}{
		{name: "nothing saved under the new key", before: fixtureFindingsKey, after: moved, isWalked: 2},
		{name: "saved under the new key", before: moved, after: fixtureFindingsKey, replayed: 2},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			first := program.NewFindingsReuse(row.before, saved, program.PathAnchor{})
			walkWith(test, graphForTest(test, root), first, rules)
			after := first.After(row.after, saved)
			result := walkWith(test, graphForTest(test, root), after, rules)
			if len(result.KeptFiles) != 0 || result.FilesReplayed != row.replayed {
				test.Errorf("%d files kept and %d replayed, want none and %d", len(result.KeptFiles),
					result.FilesReplayed, row.replayed)
			}
			if after.Recorded().Key != row.after {
				test.Error("what the run saves is under the key from before the fix")
			}
		})
	}
}

// orderRule is a rule whose answer depends on whether the run had checked the file's types when it was asked, which
// isChecked says. A real one could be told such a thing of a circular type, which the checker reports where it first
// meets it (#7wgses4), but none we have is known to turn on it.
func orderRule(isChecked func(fileName string) bool) rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name: "fixture/order",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
				if isChecked(filepath.Base(ruleContext.SourceFile.FileName().AsString())) {
					ruleContext.ReportNode(node, rule.Message{Id: "checked", Description: "asked after the check"})
				}
			}}
		},
	}
}

// What this run found of a file serves a later walk only where the file's types were checked before both or before
// neither, and otherwise the entry an earlier run saved serves, as it does on any run. The mark is each file's own: a
// check that reuses an earlier one asks only the files whose shape moved.
func TestAnAnswerServesOnlyAWalkOnTheSameGround(test *testing.T) {
	test.Parallel()
	all := []string{"a.ts", "b.ts", "c.ts"}
	for _, row := range []struct {
		name string
		// before and after are the files whose types are checked before each walk.
		before, after []string
		isSaved       bool
		kept          []string
		replayed      []string
	}{
		{name: "neither checked", kept: all},
		{name: "both checked", before: all, after: all, kept: all},
		{name: "checked after", after: all},
		{name: "checked before", before: all},
		{name: "one file checked after", after: []string{"b.ts"}, kept: []string{"a.ts", "c.ts"}},
		{name: "one file checked before both", before: []string{"b.ts"}, after: []string{"b.ts"}, kept: all},
		{name: "checked after, with an earlier run's", after: all, isSaved: true, replayed: all},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root := writeProject(test, map[string]string{
				"tsconfig.json": minimalConfiguration,
				"a.ts":          "export const a = 1;\n",
				"b.ts":          "export const b = 1;\n",
				"c.ts":          "export const c = 1;\n",
			})
			var checked atomic.Pointer[[]string]
			rules := rule_testing.EntriesOf(test, orderRule(func(fileName string) bool {
				return slices.Contains(*checked.Load(), fileName)
			}))
			walkOver := func(reuse *program.FindingsReuse, names []string) program.Result {
				graph := graphForTest(test, root)
				for _, sourceFile := range graph.ProjectFiles() {
					if slices.Contains(names, filepath.Base(sourceFile.FileName().AsString())) {
						graph.Diagnostics(context.Background(), sourceFile)
					}
				}
				checkedNames := slices.Clone(names)
				checked.Store(&checkedNames)
				return walkWith(test, graph, reuse, rules)
			}
			var saved *program.LintCache
			if row.isSaved {
				earlier := program.NewFindingsReuse(fixtureFindingsKey, nil, program.PathAnchor{})
				walkOver(earlier, row.after)
				saved = earlier.Recorded()
			}
			first := program.NewFindingsReuse(fixtureFindingsKey, saved, program.PathAnchor{})
			walkOver(first, row.before)
			result := walkOver(first.After(fixtureFindingsKey, saved), row.after)
			if kept := baseNames(result.KeptFiles); !slices.Equal(kept, append([]string{}, row.kept...)) {
				test.Errorf("the walk after kept %v, want %v", kept, row.kept)
			}
			replayed := baseNames(result.ReplayedFiles)
			if !slices.Equal(replayed, append([]string{}, row.replayed...)) {
				test.Errorf("the walk after replayed %v, want %v", replayed, row.replayed)
			}
			truth := walkOver(nil, row.after)
			requireSameFindings(test, "after the fix", result, truth)
		})
	}
}

// A file whose entry this run made can't serve a later walk is served what an earlier run saved of it: one a fix put
// back to the bytes that run saw, and an importer whose rules that see types ran again before its types were checked.
func TestWhatAnEarlierRunSavedServesWhereThisRunsOwnCant(test *testing.T) {
	test.Parallel()
	const settled = "export const settled = 1;\n"
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"settled.ts":    settled,
		"value.ts":      "export const value: string = '1';\n",
		"uses.ts":       "import { value } from './value';\nexport const negated = -value;\n",
	})
	rules := append(findingsReuseRules(test), typeAwareRule(test))
	_, saved := walkAndRecord(test, root, rules, nil)

	writeForTest(test, root, "settled.ts", "debugger;\n"+settled)
	writeForTest(test, root, "value.ts", "export const value: number = 1;\n")
	first := program.NewFindingsReuse(fixtureFindingsKey, saved, program.PathAnchor{})
	walkWith(test, graphForTest(test, root), first, rules)

	writeForTest(test, root, "settled.ts", settled)
	checked := graphForTest(test, root)
	checked.AllDiagnostics(context.Background())
	result := walkWith(test, checked, first.After(fixtureFindingsKey, saved), rules)
	if replayed := baseNames(result.ReplayedFiles); !slices.Equal(replayed, []string{"settled.ts", "uses.ts"}) {
		test.Errorf("the walk after replayed %v, want the file put back and the importer", replayed)
	}
	if len(result.KeptFiles) != 0 || result.TypeAwareRerun != 1 {
		test.Errorf("it kept %v and asked %d importers' rules again, want nothing and one", result.KeptFiles,
			result.TypeAwareRerun)
	}
	requireSameFindings(test, "after the fix", result, plainWalk(test, root, rules))
}

// A run judges two files, each by a stylesheet of its own, fixes the first, and walks it alone, which reads one
// stylesheet of the two. What it saves still rests on both: the next run replays the other file's finding, an edit to
// the other stylesheet judges it again, and the run after the fix declares both as what it read (#0rat3hy, #p6en9km).
func TestARoundThatReadsOneStylesheetStillRestsOnBoth(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"a.css":         "plain\n",
		"b.css":         "plain\n",
		"a.ts":          "export const a = 1;\n",
		"b.ts":          "export const b = 2;\n",
	})
	rules := rule_testing.EntriesOf(test, twoStylesheetsRule(root, func(string) { /* Every read is let through. */ }))
	first := program.NewFindingsReuse(fixtureFindingsKey, nil, program.PathAnchor{})
	walkWith(test, graphForTest(test, root), first, rules)
	writeForTest(test, root, "a.ts", "export const a = 3;\n")
	second := first.After(fixtureFindingsKey, nil)
	recorder := program.NewInputRecorder()
	second.DeclareDesignSystem(recorder)
	present, _, _ := recorder.Inputs()
	for _, name := range []string{"a.css", "b.css"} {
		if !slices.ContainsFunc(present, func(path string) bool { return strings.HasSuffix(path, name) }) {
			test.Errorf("the run after the fix rests on %v, want %s among them", present, name)
		}
	}
	walkWith(test, graphForTest(test, root), second, rules, "a.ts")
	recorded := second.Recorded()

	next, _ := walkAndRecord(test, root, rules, recorded)
	requireSameFindings(test, "in the next run", next, plainWalk(test, root, rules))
	if next.FilesReplayed != 2 || next.DesignSystemRerun != 0 {
		test.Errorf("the next run replays %d files and judges %d of them by the stylesheets again, want 2 and none",
			next.FilesReplayed, next.DesignSystemRerun)
	}
	writeForTest(test, root, "b.css", "flag\n")
	edited, _ := walkAndRecord(test, root, rules, recorded)
	requireSameFindings(test, "once the other stylesheet is edited", edited, plainWalk(test, root, rules))
}
