package program_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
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
