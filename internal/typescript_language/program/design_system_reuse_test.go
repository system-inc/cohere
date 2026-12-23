package program_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// designSystemRule reads the design system the way the Tailwind rules do, through DesignSystemFileSystem: it flags
// every declaration when theme.css says "flag", or when a candidate stylesheet it looked for and missed exists.
func designSystemRule(root string) rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name:         "fixture/design-system",
		ProgramReads: rule.ReadsDesignSystem,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
				fileSystem := ruleContext.Program.DesignSystemFileSystem()
				theme, _ := fileSystem.ReadFile(tspath.RootedFilePath(filepath.Join(root, "theme.css")))
				// Asked every time, not after the theme in an ||: a question never asked is not in the read set.
				candidate := fileSystem.FileExists(tspath.RootedFilePath(filepath.Join(root, "candidate.css")))
				if strings.Contains(theme, "flag") || candidate {
					ruleContext.ReportNode(
						node,
						rule.Message{Id: "flagged", Description: "the design system flags this"},
					)
				}
			}}
		},
	}
}

// The design-system rules replay on an unchanged file while every path the design system read is as it was,
// and run again on every file when one is not: a stylesheet edited, a candidate it missed created, or one
// removed (#35nqkwc). A Tailwind rule's finding on an unchanged .tsx moves with the stylesheets, so a replay
// over any of those would be a stale verdict on a file nobody touched.
//
// Each step is checked against an uncached walk of the same tree, and the count of re-runs is checked both
// ways: re-running when nothing it read changed costs the saving, and replaying when something did is the
// failure this cache must never have.
func TestDesignSystemRulesReplayUntilWhatTheDesignSystemReadChanges(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"theme.css":     "flag\n",
		"a.ts":          "export const a = 1;\n",
		"b.ts":          "export const b = 2;\n",
	})
	rules := rule_testing.EntriesOf(test, designSystemRule(root))
	write := func(name string, contents string) func() {
		return func() {
			if writeError := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		}
	}

	first, recorded := walkAndRecord(test, root, rules, nil)
	if len(first.Diagnostics) != 2 {
		test.Fatalf(
			"the fixture flagged %d declarations, not 2, so what follows proves nothing",
			len(first.Diagnostics),
		)
	}
	if recorded.DesignSystem == nil {
		test.Fatal("the first walk recorded no design system")
	}
	reads := map[string]bool{}
	for _, read := range recorded.DesignSystem.Reads {
		reads[filepath.Base(read.Path)] = read.Present
	}
	if present, seen := reads["theme.css"]; !seen || !present {
		test.Fatalf("theme.css is not in the recorded reads as present: %v", reads)
	}
	if present, seen := reads["candidate.css"]; !seen || present {
		test.Fatalf("candidate.css is not in the recorded reads as absent: %v", reads)
	}

	steps := []struct {
		name      string
		edit      func()
		wantRerun bool
	}{
		{"nothing changed", func() { /* Edits nothing, so the run reuses. */ }, false},
		{"a .ts file edited", write("a.ts", "export const a = 3;\n"), false},
		{"the stylesheet edited", write("theme.css", "plain\n"), true},
		{"nothing changed after the stylesheet edit", func() { /* Edits nothing, so the run reuses. */ }, false},
		{"a candidate it missed created", write("candidate.css", ""), true},
		{"that candidate removed", func() {
			if removeError := os.Remove(filepath.Join(root, "candidate.css")); removeError != nil {
				test.Fatal(removeError)
			}
		}, true},
	}
	for _, step := range steps {
		step.edit()
		result, next := walkAndRecord(test, root, rules, recorded)
		truth := plainWalk(test, root, rules)
		if !reflect.DeepEqual(diagnosticKeys(result.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
			test.Errorf("%s: the cached walk differs from an uncached one:\n cached %v\n truth  %v",
				step.name, diagnosticKeys(result.Diagnostics), diagnosticKeys(truth.Diagnostics))
		}
		if !reflect.DeepEqual(foldedCoverage(result.Coverage), foldedCoverage(truth.Coverage)) {
			test.Errorf("%s: coverage differs from an uncached walk", step.name)
		}
		if result.FilesReplayed == 0 {
			test.Fatalf("%s: no file was replayed, so whether the design-system rules were cannot be told", step.name)
		}
		switch {
		case step.wantRerun && result.DesignSystemRerun != result.FilesReplayed:
			test.Errorf(
				"%s: the design-system rules ran again on %d of %d replayed files; something they read changed, so all must",
				step.name,
				result.DesignSystemRerun,
				result.FilesReplayed,
			)
		case !step.wantRerun && result.DesignSystemRerun != 0:
			test.Errorf("%s: the design-system rules ran again on %d replayed files though nothing they read changed",
				step.name, result.DesignSystemRerun)
		}
		recorded = next
	}
}

// Another program loading its design system in the middle of this walk does not make this walk's read as
// never loaded. If it did, this run's design-system findings would be recorded as independent of every
// stylesheet, and the edit below would replay them stale (#35nqkwc, @system_cohere_lint's review).
func TestAnotherProgramsDesignSystemDoesNotHideThisWalks(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"theme.css":     "flag\n",
		"a.ts":          "export const a = 1;\n",
		"b.ts":          "export const b = 2;\n",
	})
	elsewhere := writeProject(
		test,
		map[string]string{"tsconfig.json": minimalConfiguration, "c.ts": "export const c = 3;\n"},
	)
	other, buildError := program.Build(
		program.Options{ConfigurationFileName: filepath.Join(elsewhere, "tsconfig.json"), CurrentDirectory: elsewhere},
	)
	if buildError != nil {
		test.Fatal(buildError)
	}
	inner := designSystemRule(root)
	innerTraits := rule_testing.EntryOf(test, inner).Traits
	interleaved := inner
	interleaved.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		// A concurrent graph asking for its own design system after each time this walk asks for its own, so
		// the last program to ask before the walk ends is never this one.
		listeners := rule.Listeners{}
		for kind, listener := range inner.Run(ruleContext, options) {
			listeners[kind] = func(node *ast.Node) {
				listener(node)
				rule.ViewProgram(other.Program, nil, innerTraits).DesignSystemFileSystem()
			}
		}
		return listeners
	}
	rules := rule_testing.EntriesOf(test, interleaved)

	_, recorded := walkAndRecord(test, root, rules, nil)
	if recorded.DesignSystem == nil || len(recorded.DesignSystem.Reads) == 0 {
		test.Fatalf("this walk's design system was recorded as never loaded: %+v", recorded.DesignSystem)
	}
	if writeError := os.WriteFile(filepath.Join(root, "theme.css"), []byte("plain\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	result, _ := walkAndRecord(test, root, rules, recorded)
	truth := plainWalk(test, root, rules)
	if !reflect.DeepEqual(diagnosticKeys(result.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
		test.Errorf("a stylesheet edit replayed stale design-system findings:\n cached %v\n truth  %v",
			diagnosticKeys(result.Diagnostics), diagnosticKeys(truth.Diagnostics))
	}
	if result.FilesReplayed == 0 || result.DesignSystemRerun != result.FilesReplayed {
		test.Errorf("the design-system rules ran again on %d of %d replayed files after the stylesheet edit",
			result.DesignSystemRerun, result.FilesReplayed)
	}
}

// typedDesignSystemRule reads the design system and the type checker, as the Tailwind rules do since a theme's class
// strings are told from plain strings by their contextual type (#x8nwggv): it flags a declaration of type string while
// theme.css says "flag".
func typedDesignSystemRule(root string) rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name:             "fixture/typed-design-system",
		ProgramReads:     rule.ReadsDesignSystem,
		NeedsTypeChecker: true,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
				theme, _ := ruleContext.Program.DesignSystemFileSystem().ReadFile(
					tspath.RootedFilePath(filepath.Join(root, "theme.css")))
				typed := ruleContext.TypeChecker.TypeToString(ruleContext.TypeChecker.GetTypeAtLocation(node.Name()))
				if strings.Contains(theme, "flag") && typed == "string" {
					ruleContext.ReportNode(node, rule.Message{Id: "flagged", Description: "a string the theme flags"})
				}
			}}
		},
	}
}

// A rule that reads the design system and the types is cached, and its findings replay only while both hold
// (#x8nwggv): an edit to what an importer's types come from runs it again on that importer, which here stops being a
// string and so stops being flagged, and a stylesheet edit runs it again everywhere. Every step agrees with an uncached
// walk, and the re-run count is checked both ways.
func TestADesignSystemRuleThatReadsTypesReplaysUntilEitherChanges(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"theme.css":     "flag\n",
		"value.ts":      "export const value: string = 'x';\n",
		"uses.ts":       "import { value } from './value';\nexport const used = value;\n",
		"other.ts":      "export const other = 'y';\n",
	})
	rules := rule_testing.EntriesOf(test, typedDesignSystemRule(root))
	if _, _, design, _, never := program.CacheClasses(rules); len(design) != 1 || len(never) != 0 {
		test.Fatalf("a rule reading the design system and types is not in the design-system class: %v, never %v",
			design, never)
	}
	write := func(name string, contents string) func() {
		return func() {
			if writeError := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		}
	}
	_, recorded := walkAndRecord(test, root, rules, nil)
	for _, step := range []struct {
		name      string
		edit      func()
		wantRerun func(program.Result) bool
	}{
		{"nothing changed", func() { /* Edits nothing, so the run replays. */ },
			func(result program.Result) bool { return result.DesignSystemRerun == 0 }},
		{"an imported value's type changed", write("value.ts", "export const value: number = 1;\n"),
			func(result program.Result) bool { return result.DesignSystemRerun >= 1 }},
		{"nothing changed after the type edit", func() { /* Edits nothing, so the run replays. */ },
			func(result program.Result) bool { return result.DesignSystemRerun == 0 }},
		{"the stylesheet edited", write("theme.css", "plain\n"),
			func(result program.Result) bool { return result.DesignSystemRerun == result.FilesReplayed }},
	} {
		step.edit()
		result, next := walkAndRecord(test, root, rules, recorded)
		truth := plainWalk(test, root, rules)
		if !reflect.DeepEqual(diagnosticKeys(result.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
			test.Errorf("%s: the cached walk differs from an uncached one:\n cached %v\n truth  %v",
				step.name, diagnosticKeys(result.Diagnostics), diagnosticKeys(truth.Diagnostics))
		}
		if result.FilesReplayed == 0 {
			test.Fatalf("%s: no file was replayed, so whether the rule was cannot be told", step.name)
		}
		if !step.wantRerun(result) {
			test.Errorf("%s: the rule ran again on %d of %d replayed files", step.name, result.DesignSystemRerun,
				result.FilesReplayed)
		}
		recorded = next
	}
}

// twoStylesheetsRule is a design-system rule with a stylesheet for each file, as Tailwind's rules have when an override
// or a nested repository names another: a.ts reads a.css and b.ts reads b.css. A stylesheet that says "slow" makes the
// rule run out of time on a pattern in its file, and no entry is made from such a judging. beforeReading is called with
// the stylesheet's name before each read of one.
func twoStylesheetsRule(root string, beforeReading func(name string)) rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name:         "fixture/two-stylesheets",
		ProgramReads: rule.ReadsDesignSystem,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
				name := strings.TrimSuffix(filepath.Base(ruleContext.SourceFile.FileName().AsString()), ".ts")
				beforeReading(name + ".css")
				stylesheet, _ := ruleContext.Program.DesignSystemFileSystem().ReadFile(
					tspath.RootedFilePath(filepath.Join(root, name+".css")),
				)
				message := rule.Message{Id: "says", Description: "the stylesheet says " + strings.TrimSpace(stylesheet)}
				if strings.Contains(stylesheet, "slow") {
					ruleContext.PatternTimedOut("(a+)+$")
				}
				ruleContext.ReportNode(node, message)
			}}
		},
	}
}

// A file whose finding was made under a design system the run can no longer name keeps nothing of it. b's stylesheet is
// saved while the first run is judging b, after it found that both still held and replayed a, so the design system it
// ends with isn't the one a's finding was made under. After the second a pattern runs
// out of time on a, so the entry in hand stays, and it must not be taken for one judged that run and named after the
// new stylesheet, or the third edit, to b, replays what the old one said (#0rat3hy).
func TestAFindingOfAnUntoldDesignSystemIsNeverNamedAfterTheNextOne(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"a.css":         "plain\n",
		"b.css":         "plain\n",
		"a.ts":          "export const a = 1;\n",
		"b.ts":          "export const b = 2;\n",
	})
	var savesDuringTheRun atomic.Bool
	rules := rule_testing.EntriesOf(test, twoStylesheetsRule(root, func(name string) {
		if name == "b.css" && savesDuringTheRun.CompareAndSwap(true, false) {
			if writeError := os.WriteFile(filepath.Join(root, name), []byte("saved\n"), 0o644); writeError != nil {
				test.Error(writeError)
			}
		}
	}))
	_, recorded := walkAndRecord(test, root, rules, nil)
	savesDuringTheRun.Store(true)
	for _, step := range []struct{ name, contents string }{
		{"b.ts", "export const b = 3;\n"},
		{"a.css", "slow this\n"},
		{"b.ts", "export const b = 4;\n"},
	} {
		if writeError := os.WriteFile(filepath.Join(root, step.name), []byte(step.contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		result, next := walkAndRecord(test, root, rules, recorded)
		truth := plainWalk(test, root, rules)
		if !reflect.DeepEqual(diagnosticKeys(result.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
			test.Errorf("after %s became %q the cached walk differs from an uncached one:\n cached %v\n truth  %v",
				step.name, step.contents, diagnosticKeys(result.Diagnostics), diagnosticKeys(truth.Diagnostics))
		}
		if result.FilesReplayed == 0 {
			test.Fatalf("after %s nothing was replayed, so this step shows nothing", step.name)
		}
		recorded = next
	}
	if savesDuringTheRun.Load() {
		test.Fatal("no run read b.css, so none was saved under it and this shows nothing")
	}
}

// A run that judges one file, and so reads one of two stylesheets, leaves the other file's finding to replay. Keyed on
// what it read alone, its record dropped every finding it had replayed, so every second run on a project with two
// stylesheets judged every file by the design-system rules again (#p6en9km). b.ts starts with nothing to judge, so the
// first run reads a.css alone and the second adds b.css to what a's finding is kept under. An edit to either still runs
// the rule on every file, whichever of the two the run before it read.
func TestARunThatReadsOneOfTwoStylesheetsKeepsTheOthersFindings(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"a.css":         "plain\n",
		"b.css":         "plain\n",
		"a.ts":          "export const a = 1;\n",
		"b.ts":          "export {};\n",
	})
	rules := rule_testing.EntriesOf(test, twoStylesheetsRule(root, func(string) { /* Nothing is saved meanwhile. */ }))
	_, recorded := walkAndRecord(test, root, rules, nil)
	for _, step := range []struct {
		name, contents string
		rerun          int
	}{
		{"b.ts", "export const b = 3;\n", 0},
		{"b.ts", "export const b = 4;\n", 0},
		{"a.ts", "export const a = 5;\n", 0},
		{"a.css", "changed\n", 2},
		{"b.ts", "export const b = 6;\n", 0},
		{"a.css", "changed again\n", 2},
		{"a.ts", "export const a = 7;\n", 0},
		{"b.css", "changed\n", 2},
	} {
		if writeError := os.WriteFile(filepath.Join(root, step.name), []byte(step.contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		result, next := walkAndRecord(test, root, rules, recorded)
		truth := plainWalk(test, root, rules)
		if !reflect.DeepEqual(diagnosticKeys(result.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
			test.Errorf("after %s became %q the cached walk differs from an uncached one:\n cached %v\n truth  %v",
				step.name, step.contents, diagnosticKeys(result.Diagnostics), diagnosticKeys(truth.Diagnostics))
		}
		if result.FilesReplayed == 0 || result.DesignSystemRerun != step.rerun {
			test.Errorf("after %s became %q the rule ran again on %d of %d replayed files, want %d",
				step.name, step.contents, result.DesignSystemRerun, result.FilesReplayed, step.rerun)
		}
		recorded = next
	}
}

// Each of these leaves an entry in hand that isn't what the run's key describes, and the runs after it say what an
// uncached one does (#p6en9km). In the first, a's judging runs out of time, so its entry stays under the key before
// last and must not take the new one's name. In the second, a's stylesheet is saved as the run reads it and then put
// back, so a run must record what it read and never what the run before it had.
func TestAnEntryIsNeverNamedAfterStylesheetsItsFindingWasNotMadeUnder(test *testing.T) {
	test.Parallel()
	type edit struct {
		name, contents string
		// meanwhile is what a.css is saved as when the run first reads it, nothing when empty.
		meanwhile string
	}
	for name, edits := range map[string][]edit{
		"a judging that ran out of time": {
			{name: "a.css", contents: "slow this\n"},
			{name: "b.ts", contents: "export const b = 3;\n"},
			{name: "b.ts", contents: "export const b = 4;\n"},
		},
		"a stylesheet saved during the run and put back": {
			{name: "a.ts", contents: "export const a = 5;\n", meanwhile: "saved meanwhile\n"},
			{name: "a.css", contents: "plain\n"},
			{name: "b.ts", contents: "export const b = 3;\n"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := writeProject(test, map[string]string{
				"tsconfig.json": minimalConfiguration,
				"a.css":         "plain\n",
				"b.css":         "plain\n",
				"a.ts":          "export const a = 1;\n",
				"b.ts":          "export const b = 2;\n",
			})
			write := func(name string, contents string) {
				if writeError := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o644); writeError != nil {
					test.Error(writeError)
				}
			}
			var meanwhile atomic.Pointer[string]
			rules := rule_testing.EntriesOf(test, twoStylesheetsRule(root, func(name string) {
				if name != "a.css" {
					return
				}
				if contents := meanwhile.Swap(nil); contents != nil {
					write(name, *contents)
				}
			}))
			_, recorded := walkAndRecord(test, root, rules, nil)
			for _, step := range edits {
				write(step.name, step.contents)
				if step.meanwhile != "" {
					meanwhile.Store(&step.meanwhile)
				}
				result, next := walkAndRecord(test, root, rules, recorded)
				if meanwhile.Load() != nil {
					test.Fatal("the run never read a.css, so nothing was saved during it and this shows nothing")
				}
				truth := plainWalk(test, root, rules)
				if !reflect.DeepEqual(diagnosticKeys(result.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
					test.Errorf("after %s became %q cached and uncached walks differ:\n cached %v\n truth  %v",
						step.name, step.contents, diagnosticKeys(result.Diagnostics), diagnosticKeys(truth.Diagnostics))
				}
				recorded = next
			}
		})
	}
}

// A run that may replay findings made under a design system says it rests on every path that design system read, there
// or missing, though it loads none of them. One whose stylesheets moved replays nothing under it and says nothing.
func TestARunDeclaresTheStylesheetsItsReplaysRestOn(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"theme.css":     "flag\n",
		"a.ts":          "export const a = 1;\n",
	})
	_, recorded := walkAndRecord(test, root, rule_testing.EntriesOf(test, designSystemRule(root)), nil)
	declared := func() (present []string, absent []string) {
		recorder := program.NewInputRecorder()
		program.NewFindingsReuse(program.HashRuleSet([]string{"fixture"}), recorded, program.PathAnchor{}).
			DeclareDesignSystem(recorder)
		present, absent, _ = recorder.Inputs()
		return present, absent
	}
	theme, candidate := filepath.Join(root, "theme.css"), filepath.Join(root, "candidate.css")
	if present, absent := declared(); !slices.Equal(present, []string{theme}) ||
		!slices.Equal(absent, []string{candidate}) {
		test.Errorf("the run says it rests on %v and on the absence of %v, want %s and %s",
			present, absent, theme, candidate)
	}
	if writeError := os.WriteFile(theme, []byte("plain\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if present, absent := declared(); len(present)+len(absent) != 0 {
		test.Errorf("a run whose stylesheet moved says it rests on %v and %v, and it replays nothing under them",
			present, absent)
	}
}

// A plain comment in an imported file leaves the design-system rules' findings on its importers replayed when every one
// of them claims the shapes of what a file imports, and one that claims nothing holds the class to contents, wherever
// it is listed, so all of it runs again. An exported type that changes runs it again either way, and every step agrees
// with an uncached walk.
func TestDesignSystemRulesOnShapesReplayACommentInAnImportedFile(test *testing.T) {
	test.Parallel()
	for name, reaches := range map[string][]rule.TypeReach{
		"every rule on shapes":       {rule.TypeReachShapes, rule.TypeReachShapes},
		"the last rule on contents":  {rule.TypeReachShapes, rule.TypeReachContents},
		"the first rule on contents": {rule.TypeReachContents, rule.TypeReachShapes},
	} {
		wantRerunOnComment := 0
		if slices.Contains(reaches, rule.TypeReachContents) {
			wantRerunOnComment = 1
		}
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := writeProject(test, map[string]string{
				"tsconfig.json": minimalConfiguration,
				"theme.css":     "flag\n",
				"value.ts":      "export const value: string = 'x';\n",
				"uses.ts":       "import { value } from './value';\nexport const used = value;\n",
				"other.ts":      "export const other = 'y';\n",
			})
			first, second := typedDesignSystemRule(root), typedDesignSystemRule(root)
			second.Name = "fixture/second-typed-design-system"
			first.TypeReach, second.TypeReach = reaches[0], reaches[1]
			rules := rule_testing.EntriesOf(test, first, second)

			before, recorded, shapes := shapeWalk(test, root, rules, nil, nil)
			if len(before.Diagnostics) != 4 {
				test.Fatalf("the two rules made %d findings, not two each, so what follows proves nothing",
					len(before.Diagnostics))
			}
			for _, step := range []struct {
				name      string
				value     string
				wantRerun int
			}{
				{"a comment added", "// A note.\nexport const value: string = 'x';\n", wantRerunOnComment},
				{"the exported type changed", "// A note.\nexport const value: number = 1;\n", 1},
				// The entry the step before refreshed has to hold the shape it was refreshed under, not the older one.
				{"the exported type changed back", "// A note.\nexport const value: string = 'x';\n", 1},
			} {
				if writeError := os.WriteFile(
					filepath.Join(root, "value.ts"),
					[]byte(step.value),
					0o644,
				); writeError != nil {
					test.Fatal(writeError)
				}
				result, next, nextShapes := shapeWalk(test, root, rules, recorded, shapes)
				truth := plainWalk(test, root, rules)
				if !reflect.DeepEqual(diagnosticKeys(result.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
					test.Errorf("%s: the cached walk differs from an uncached one:\n cached %v\n truth  %v",
						step.name, diagnosticKeys(result.Diagnostics), diagnosticKeys(truth.Diagnostics))
				}
				// value.ts is walked whole, and uses.ts and other.ts are the replayed files. Only uses.ts imports it.
				if result.FilesReplayed != 2 || result.DesignSystemRerun != step.wantRerun {
					test.Errorf("%s: the design-system rules ran again on %d of %d replayed files, want %d of 2",
						step.name, result.DesignSystemRerun, result.FilesReplayed, step.wantRerun)
				}
				recorded, shapes = next, nextShapes
			}
		})
	}
}
