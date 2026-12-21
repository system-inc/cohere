package program_test

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rules/adamic"
)

// adamic/single-spread trusts a spread of an exact const only while adamic/no-optional-widening,
// adamic/no-hidden-key-write and adamic/invariant-mutable are on for every linted file
// (Adamic.md#shapes.exact-const-spread), and judges the const on its initializer in the file that declares it. So a
// cached verdict on the spread's file has to move when either of those changes with that file's bytes unchanged: an
// edit to the const's file, which its content-keyed reach carries, and a guard turned off in some other file, which
// the findings cache's key carries.

// spreadProject is consumer.ts spreading lib.ts's exact const after another value, and other.ts, where an override
// can turn a guard off.
func spreadProject(test *testing.T) string {
	test.Helper()
	return writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"lib.ts":        "export const Second = { b: 2 };\n",
		"consumer.ts": "import { Second } from \"./lib\";\n" +
			"declare const base: { z: number };\n" +
			"export const both = { ...base, ...Second };\n",
		"other.ts": "export const other = 1;\n",
	})
}

// spreadConfiguration turns single-spread and its exact-const guards on, and no-hidden-key-write off for other.ts
// when otherOff is set.
func spreadConfiguration(root string, otherOff bool) *settings.Configuration {
	on := settings.RuleSetting{Severity: settings.SeverityError}
	configuration := &settings.Configuration{
		Root: root,
		Rules: map[string]settings.RuleSetting{
			adamic.SingleSpread.Name:       on,
			adamic.NoOptionalWidening.Name: on,
			adamic.NoHiddenKeyWrite.Name:   on,
			adamic.InvariantMutable.Name:   on,
		},
	}
	if otherOff {
		configuration.Overrides = []settings.Override{{
			Files: []string{"other.ts"},
			Rules: map[string]settings.RuleSetting{adamic.NoHiddenKeyWrite.Name: {Severity: settings.SeverityOff}},
		}}
	}
	return configuration
}

// spreadRule is the registered adamic/single-spread, counted, so a test can tell a replayed verdict from a
// recomputed one.
func spreadRule(test *testing.T, counter *countingRule) []rule.Entry {
	test.Helper()
	for _, registered := range registry.All() {
		if registered.Name == adamic.SingleSpread.Name {
			return []rule.Entry{counter.wrap(registered)}
		}
	}
	test.Fatal("adamic/single-spread is not registered, so this proves nothing")
	return nil
}

// spreadWalk walks a freshly built graph under configuration, with the registry's names, shapes computed against
// the previous run's as the command does, and findings replayed from previous under key. It returns the result,
// what it recorded, and the shapes it used.
func spreadWalk(
	test *testing.T,
	root string,
	rules []rule.Entry,
	configuration *settings.Configuration,
	key [sha256.Size]byte,
	previous *program.LintCache,
	previousShapes map[string]program.SignatureEntry,
) (program.Result, *program.LintCache, map[string]program.SignatureEntry) {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatalf("build: %v", buildError)
	}
	graph.LintConfiguration = configuration
	for _, registered := range registry.All() {
		graph.RegisteredRuleNames = append(graph.RegisteredRuleNames, registered.Name)
	}
	baselineShapes := previousShapes
	if baselineShapes == nil {
		baselineShapes = program.RecordedRealSignatures(graph)
	}
	shapes, _ := graph.Signatures(context.Background(), baselineShapes)
	graph.Shapes = shapes
	reuse := program.NewFindingsReuse(key, previous, program.PathAnchor{})
	graph.FindingsReuse = reuse
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules)
	if walkError != nil {
		test.Fatalf("walk: %v", walkError)
	}
	return result, reuse.Recorded(), shapes
}

// reportsTheSpread is whether the walk reported consumer.ts's spread of the const.
func reportsTheSpread(result program.Result) bool {
	for _, diagnostic := range result.Diagnostics {
		if filepath.Base(diagnostic.SourceFile.FileName().AsString()) == "consumer.ts" &&
			diagnostic.Message.Id == "laterSpread" {
			return true
		}
	}
	return false
}

// TestAnImportedConstsEditReachesASpreadsVerdict: lib.ts's Second is exact until its key is computed from a name
// typed `string`, with every guard on everywhere throughout. The warm run, keyed on the run before, must report
// exactly what a cold run reports: the spread's finding appears, and the rule runs on consumer.ts again.
func TestAnImportedConstsEditReachesASpreadsVerdict(test *testing.T) {
	test.Parallel()
	root := spreadProject(test)
	counter := &countingRule{ran: map[string]int{}}
	rules := spreadRule(test, counter)
	key := program.HashRuleSet([]string{"fixture"})

	before, recorded, shapes := spreadWalk(test, root, rules, spreadConfiguration(root, false), key, nil, nil)
	if reportsTheSpread(before) {
		test.Fatalf("the exact const's spread reported before the edit, so its finding after proves nothing: %v",
			diagnosticKeys(before.Diagnostics))
	}

	edited := "declare const key: string;\nexport const Second = { [key]: 2 };\n"
	if writeError := os.WriteFile(filepath.Join(root, "lib.ts"), []byte(edited), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	counter.ran = map[string]int{}
	after, _, _ := spreadWalk(test, root, rules, spreadConfiguration(root, false), key, recorded, shapes)
	ran := counter.snapshot()
	truth, _, _ := spreadWalk(test, root, rules, spreadConfiguration(root, false), key, nil, nil)

	if !reportsTheSpread(truth) {
		test.Fatalf("a cold run after the edit doesn't report the spread, so the fixture proves nothing: %v",
			diagnosticKeys(truth.Diagnostics))
	}
	if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
		test.Errorf("a warm run after an edit to an imported const differs from a cold run:\n warm %v\n cold %v",
			diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics))
	}
	if ran["consumer.ts"] == 0 {
		test.Error("the rule replayed on the spread's file after the const it spreads changed")
	}
}

// TestAGuardTurnedOffElsewhereReRunsSingleSpread: every guard is on everywhere in the recorded run, and an
// override then turns no-hidden-key-write off for other.ts, a file consumer.ts never imports. Under the recorded
// key consumer.ts replays its clean verdict, the control: nothing in its own entry says the guard moved. Under a key
// that moved with the settings, as findingsCacheKey's does, the warm walk runs the rule on consumer.ts again and
// reports the spread as a cold walk does.
func TestAGuardTurnedOffElsewhereReRunsSingleSpread(test *testing.T) {
	test.Parallel()
	root := spreadProject(test)
	counter := &countingRule{ran: map[string]int{}}
	rules := spreadRule(test, counter)
	recordedKey := program.HashRuleSet([]string{"settings before"})
	movedKey := program.HashRuleSet([]string{"settings after"})

	before, recorded, shapes := spreadWalk(test, root, rules, spreadConfiguration(root, false), recordedKey, nil, nil)
	if reportsTheSpread(before) {
		test.Fatalf("the exact const's spread reported with every guard on, so its finding after proves nothing: %v",
			diagnosticKeys(before.Diagnostics))
	}

	cold, _, _ := spreadWalk(test, root, rules, spreadConfiguration(root, true), movedKey, nil, nil)
	if !reportsTheSpread(cold) {
		test.Fatalf("a cold walk with the guard off for other.ts doesn't report the spread: %v",
			diagnosticKeys(cold.Diagnostics))
	}

	stale, _, _ := spreadWalk(test, root, rules, spreadConfiguration(root, true), recordedKey, recorded, shapes)
	if stale.FilesReplayed == 0 || reportsTheSpread(stale) {
		test.Fatalf("under the recorded key consumer.ts was not replayed stale (%d files replayed, %v), so its "+
			"entry carries the guard after all and this test pins the wrong thing",
			stale.FilesReplayed, diagnosticKeys(stale.Diagnostics))
	}

	counter.ran = map[string]int{}
	warm, _, _ := spreadWalk(test, root, rules, spreadConfiguration(root, true), movedKey, recorded, shapes)
	ran := counter.snapshot()
	if !reflect.DeepEqual(diagnosticKeys(warm.Diagnostics), diagnosticKeys(cold.Diagnostics)) {
		test.Errorf("under a moved key the warm walk differs from a cold one:\n warm %v\n cold %v",
			diagnosticKeys(warm.Diagnostics), diagnosticKeys(cold.Diagnostics))
	}
	if ran["consumer.ts"] == 0 {
		test.Error("under a moved key the rule replayed on the spread's file")
	}
}
