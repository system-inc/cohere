package program_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	esregexp "github.com/system-inc/cohere/internal/typescript_language/ecmascript/regexp"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// findingsReuseRules is a small rule set with both kinds in it: pure rules a cache may replay, and a type-aware one
// keyed on its import closure's contents, which the tests here count in each entry. Nearly every registered rule rests
// on shapes, so this is one of them claiming contents, the wider key, under which it finds what it always does.
func findingsReuseRules(test *testing.T) []rule.Entry {
	test.Helper()
	wanted := map[string]bool{
		"no-self-compare":                    true,
		"no-duplicate-case":                  true,
		"no-empty":                           true,
		"no-debugger":                        true,
		"@typescript-eslint/prefer-includes": true,
	}
	var rules []rule.Entry
	typeAware := 0
	for _, registered := range registry.All() {
		if !wanted[registered.Name] {
			continue
		}
		subject := registered
		if subject.NeedsTypeChecker {
			subject.TypeReach = rule.TypeReachContents
			typeAware++
		}
		rules = append(rules, subject)
	}
	if len(rules) != len(wanted) || typeAware != 1 {
		test.Fatalf("the fixture's rules are not all registered (%d of %d, %d type-aware), so this proves nothing",
			len(rules), len(wanted), typeAware)
	}
	return rules
}

// diagnosticKeys is what each finding says and every edit it proposes or offers, without the pointers that tie it to
// one graph.
func diagnosticKeys(diagnostics []rule.Diagnostic) []string {
	keys := make([]string, len(diagnostics))
	for index, diagnostic := range diagnostics {
		keys[index] = fmt.Sprintf(
			"%s|%s|%d-%d|%s|%s%s",
			filepath.Base(diagnostic.SourceFile.FileName().AsString()),
			diagnostic.RuleName,
			diagnostic.Range.Pos(),
			diagnostic.Range.End(),
			diagnostic.Message.Id,
			diagnostic.Message.Description,
			editsText(diagnostic),
		)
	}
	return keys
}

// editsText is a finding's fixes and suggestions written out, empty for one with neither.
func editsText(diagnostic rule.Diagnostic) string {
	text := ""
	for _, fix := range diagnostic.Fixes {
		text += fmt.Sprintf("|fix %d-%d %q", fix.Range.Pos(), fix.Range.End(), fix.Text)
	}
	for _, suggestion := range diagnostic.Suggestions {
		text += fmt.Sprintf("|offers %s %s", suggestion.Message.Id, suggestion.Message.Description)
		for _, fix := range suggestion.Fixes {
			text += fmt.Sprintf(" %d-%d %q", fix.Range.Pos(), fix.Range.End(), fix.Text)
		}
	}
	return text
}

// offersConst is a rule whose finding offers a suggestion of two edits and proposes nothing: a variable named
// `offered`.
var offersConst = rule.Rule[rule.NoOptions]{
	Name: "test-offers-const",
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
			if node.Name().Text() != "offered" {
				return
			}
			ruleContext.ReportNodeWithSuggestions(node, rule.Message{Id: "offer", Description: "Could be another."},
				rule.Suggestion{
					Message: rule.Message{Id: "rename", Description: "Name it taken."},
					Fixes: []rule.Fix{
						{Range: node.Name().Loc, Text: " taken"},
						{Range: core.NewTextRange(node.End(), node.End()), Text: " /* taken */"},
					},
				})
		}}
	},
}

// A walk that replays files from the findings cache reports exactly what a walk without one reports:
// the same findings, and the same coverage in every field. And it does replay, or the equality above
// would hold vacuously.
//
// The fixture is built so each path is exercised. a.ts has findings with no fix, so it is cached with
// those findings and replayed; b.ts is clean; c.ts carries a suppression directive that silences a finding,
// so it is cached with the finding its directive withheld, and its replay counts the directive applied, as the
// coverage comparison below proves (#kdee854); d.ts has a finding with a fix and e.ts one with a suggestion, and
// each is cached with its edits and replays them, since a file left out for having one was judged again on every
// run (#t6f0tha). Each premise is checked rather than assumed, since a fixture whose rules happened not to fire
// would pass everything here for nothing.
func TestAReplayingWalkReportsWhatAPlainWalkReports(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"a.ts":          "export function f(x: number): number {\n  if (x === x) {\n    return 1;\n  }\n  switch (x) {\n    case 1:\n      break;\n    case 1:\n      break;\n  }\n  return 0;\n}\n",
		"b.ts":          "export const b = 1;\n",
		"c.ts":          "export function g(y: number): boolean {\n  // cohere-disable-next-line no-self-compare\n  return y === y;\n}\n",
		"d.ts":          "export function h(): void {\n  debugger;\n}\n",
		"e.ts":          "export const offered = 1;\n",
	})
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatalf("build: %v", buildError)
	}
	files := graph.ProjectFiles()
	rules := append(findingsReuseRules(test), rule_testing.EntriesOf(test, offersConst)...)
	backgroundContext := context.Background()
	key := program.HashRuleSet([]string{"fixture"})

	plain, walkError := graph.Walk(backgroundContext, files, rules)
	if walkError != nil {
		test.Fatalf("plain walk: %v", walkError)
	}

	recording := program.NewFindingsReuse(key, nil, program.PathAnchor{})
	graph.FindingsReuse = recording
	if _, walkError := graph.Walk(backgroundContext, files, rules); walkError != nil {
		test.Fatalf("recording walk: %v", walkError)
	}
	recorded := recording.Recorded()

	graph.FindingsReuse = program.NewFindingsReuse(key, recorded, program.PathAnchor{})
	replayed, walkError := graph.Walk(backgroundContext, files, rules)
	if walkError != nil {
		test.Fatalf("replaying walk: %v", walkError)
	}

	byFile := map[string]program.LintCacheEntry{}
	for _, entry := range recorded.Entries {
		byFile[filepath.Base(entry.Path)] = entry
	}
	if len(byFile["a.ts"].Findings) == 0 {
		test.Fatal("a.ts was not recorded with findings, so findings replay is untested here")
	}
	if entry, cached := byFile["c.ts"]; !cached || !entry.Directives || len(entry.Withheld) != 1 {
		test.Errorf(
			"c.ts's directive silenced one finding, so it should be cached with that finding withheld: %+v",
			entry,
		)
	}
	proposed, offered := 0, 0
	for _, diagnostic := range plain.Diagnostics {
		switch filepath.Base(diagnostic.SourceFile.FileName().AsString()) {
		case "d.ts":
			proposed += len(diagnostic.Fixes)
		case "e.ts":
			offered += len(diagnostic.Suggestions)
		}
	}
	if proposed == 0 || offered == 0 {
		test.Fatalf("d.ts proposed %d fixes and e.ts offered %d suggestions, so one kind of edit is untested here",
			proposed, offered)
	}
	for _, name := range []string{"d.ts", "e.ts"} {
		if entry, cached := byFile[name]; !cached || len(entry.Findings) == 0 {
			test.Errorf("%s has a finding with an edit and wasn't cached with it, so every run judges it again", name)
		}
	}
	if replayed.FilesReplayed != len(files) {
		test.Errorf("%d of %d files replayed", replayed.FilesReplayed, len(files))
	}

	if replayed.FilesReplayed == 0 {
		test.Fatal("nothing was replayed, so the equality below would hold for nothing")
	}
	if !reflect.DeepEqual(diagnosticKeys(plain.Diagnostics), diagnosticKeys(replayed.Diagnostics)) {
		test.Errorf(
			"findings differ:\n plain    %v\n replayed %v",
			diagnosticKeys(plain.Diagnostics),
			diagnosticKeys(replayed.Diagnostics),
		)
	}
	if !reflect.DeepEqual(foldedCoverage(plain.Coverage), foldedCoverage(replayed.Coverage)) {
		test.Errorf("coverage differs:\n plain    %+v\n replayed %+v", plain.Coverage, replayed.Coverage)
	}
}

// An edited file is walked, not replayed, and reports what its new bytes say.
func TestAnEditedFileIsWalkedNotReplayed(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"a.ts":          "export function f(x: number): boolean {\n  return x === x;\n}\n",
		"b.ts":          "export const b = 1;\n",
	})
	build := func() *program.Graph {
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
	rules := findingsReuseRules(test)
	backgroundContext := context.Background()
	key := program.HashRuleSet([]string{"fixture"})

	first := build()
	recording := program.NewFindingsReuse(key, nil, program.PathAnchor{})
	first.FindingsReuse = recording
	before, walkError := first.Walk(backgroundContext, first.ProjectFiles(), rules)
	if walkError != nil {
		test.Fatal(walkError)
	}
	if len(before.Diagnostics) == 0 {
		test.Fatal("a.ts produced no finding before the edit, so its disappearance would prove nothing")
	}

	// The edit removes the finding. A cache keyed on path would replay it; keyed on bytes it cannot.
	if writeError := os.WriteFile(
		filepath.Join(root, "a.ts"),
		[]byte("export function f(x: number): boolean {\n  return x === 1;\n}\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	second := build()
	second.FindingsReuse = program.NewFindingsReuse(key, recording.Recorded(), program.PathAnchor{})
	after, walkError := second.Walk(backgroundContext, second.ProjectFiles(), rules)
	if walkError != nil {
		test.Fatal(walkError)
	}
	if len(after.Diagnostics) != 0 {
		test.Errorf("the edited file's old finding was replayed: %v", diagnosticKeys(after.Diagnostics))
	}
	if after.FilesReplayed != 1 {
		test.Errorf("replayed %d files, want exactly the unchanged b.ts", after.FilesReplayed)
	}
}

// A cache recorded under another key serves nothing: a new binary, config or rule set invalidates
// every entry at once.
func TestAFindingsCacheUnderAnotherKeyServesNothing(test *testing.T) {
	test.Parallel()
	root := writeProject(
		test,
		map[string]string{"tsconfig.json": minimalConfiguration, "b.ts": "export const b = 1;\n"},
	)
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	rules := findingsReuseRules(test)
	recording := program.NewFindingsReuse(program.HashRuleSet([]string{"old"}), nil, program.PathAnchor{})
	graph.FindingsReuse = recording
	if _, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules); walkError != nil {
		test.Fatal(walkError)
	}
	if len(recording.Recorded().Entries) == 0 {
		test.Fatal("nothing was recorded, so a miss below would prove nothing")
	}
	graph.FindingsReuse = program.NewFindingsReuse(
		program.HashRuleSet([]string{"new"}),
		recording.Recorded(),
		program.PathAnchor{},
	)
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules)
	if walkError != nil {
		test.Fatal(walkError)
	}
	if result.FilesReplayed != 0 {
		test.Errorf("replayed %d files from a cache recorded under another key", result.FilesReplayed)
	}
}

// foldedCoverage is a walk's coverage with its node split folded into one total, the form a cached walk and an
// uncached one must agree on: the cached one walked fewer nodes and replayed the rest (#kdee854).
func foldedCoverage(coverage program.Coverage) program.Coverage {
	coverage.NodesVisited, coverage.NodesReplayed = coverage.NodesCovered(), 0
	return coverage
}

// With only pure rules, a replayed file has nothing left to walk at all, and its coverage still matches.
//
// This is the path the mixed rule set above never reaches: no uncacheable rule applies, so the walk is
// skipped and the file's node count comes from its entry, as covered by replay. Counted as zero, the
// coverage line would lose every such file; counted as visited, it claimed a walk that never happened.
func TestAFileWithNothingLeftToWalkKeepsItsCoverage(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"a.ts":          "export function f(x: number): boolean {\n  return x === x;\n}\n",
		"b.ts":          "export const b = 1;\n",
	})
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	var pure []rule.Entry
	for _, subject := range findingsReuseRules(test) {
		if !subject.NeedsTypeChecker && subject.ProgramReads&(rule.ReadsModuleResolution|rule.ReadsOtherFiles) == 0 {
			pure = append(pure, subject)
		}
	}
	backgroundContext := context.Background()
	key := program.HashRuleSet([]string{"fixture"})
	files := graph.ProjectFiles()

	plain, walkError := graph.Walk(backgroundContext, files, pure)
	if walkError != nil {
		test.Fatal(walkError)
	}
	recording := program.NewFindingsReuse(key, nil, program.PathAnchor{})
	graph.FindingsReuse = recording
	if _, walkError := graph.Walk(backgroundContext, files, pure); walkError != nil {
		test.Fatal(walkError)
	}
	graph.FindingsReuse = program.NewFindingsReuse(key, recording.Recorded(), program.PathAnchor{})
	replayed, walkError := graph.Walk(backgroundContext, files, pure)
	if walkError != nil {
		test.Fatal(walkError)
	}
	if replayed.FilesReplayed != len(files) {
		test.Fatalf(
			"replayed %d of %d files, so the nothing-left-to-walk path is not what ran",
			replayed.FilesReplayed,
			len(files),
		)
	}
	if plain.Coverage.NodesVisited == 0 {
		test.Fatal("the plain walk visited no nodes, so a zero below would match for nothing")
	}
	// The replayed walk touched nothing, and says so: every node is covered by replay, and the total is the
	// plain walk's (#kdee854). Everything else in the coverage is the same.
	if replayed.Coverage.NodesVisited != 0 || replayed.Coverage.NodesReplayed != plain.Coverage.NodesVisited {
		test.Errorf("the replayed walk says it visited %d nodes and replayed %d, want 0 and the plain walk's %d",
			replayed.Coverage.NodesVisited, replayed.Coverage.NodesReplayed, plain.Coverage.NodesVisited)
	}
	if !reflect.DeepEqual(foldedCoverage(plain.Coverage), foldedCoverage(replayed.Coverage)) {
		test.Errorf(
			"coverage differs beyond the node split:\n plain    %+v\n replayed %+v",
			plain.Coverage,
			replayed.Coverage,
		)
	}
	if !reflect.DeepEqual(diagnosticKeys(plain.Diagnostics), diagnosticKeys(replayed.Diagnostics)) {
		test.Errorf(
			"findings differ:\n plain    %v\n replayed %v",
			diagnosticKeys(plain.Diagnostics),
			diagnosticKeys(replayed.Diagnostics),
		)
	}
}

// A file a rule crashed on is not recorded, so the next run walks it again and names the crash again.
//
// A rule's crash is contained to the rule, and the file's other verdicts are real (#qa9nttp). Recorded,
// the file would replay those verdicts on the next run with the crash gone, and a cached run would
// read as one where every rule finished the file.
func TestAFileARuleCrashedOnIsWalkedAgainNotReplayed(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"a.ts":          "export const a = 1;\n",
	})
	panicking := rule.Rule[rule.NoOptions]{
		Name: "test-panics-on-every-declaration",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) { panic("simulated") }}
		},
	}
	rules := rule_testing.EntriesOf(test, panicking)

	first, recorded := walkAndRecord(test, root, rules, nil)
	if len(first.Coverage.RulesCrashed) != 1 {
		test.Fatalf(
			"the first run named %d rule crashes, want 1, so the replay below proves nothing",
			len(first.Coverage.RulesCrashed),
		)
	}
	second, _ := walkAndRecord(test, root, rules, recorded)
	if second.FilesReplayed != 0 || len(second.Coverage.RulesCrashed) != 1 {
		test.Errorf(
			"the second run replayed %d files and named %d rule crashes, want 0 and 1",
			second.FilesReplayed,
			len(second.Coverage.RulesCrashed),
		)
	}
}

// A file a rule's pattern ran out of time on is not recorded, so the next run walks it and gives its true verdict
// rather than replaying the stand-in (#s4dy4e0). The rule restricts: a match is the finding, and the overrun reads
// as no match, so the first run misses the finding and notes the gap. A negative bound hands regexp2 a deadline
// already past, so the pattern overruns on its first step whatever it is; the second run restores the real bound.
func TestAFileAPatternTimedOutOnIsWalkedAgainNotReplayed(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"a.ts":          "export const forbidden = 1;\n",
	})
	pattern := esregexp.MustCompile("^forbidden$", "u")
	restricting := rule.Rule[rule.NoOptions]{
		Name: "test-restricts-a-name-by-pattern",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindIdentifier: func(node *ast.Node) {
				if pattern.Test(node.Text(), ruleContext.PatternTimedOut) {
					ruleContext.ReportNode(node, rule.Message{Id: "restricted", Description: "A restricted name."})
				}
			}}
		},
	}
	rules := rule_testing.EntriesOf(test, restricting)

	pattern.Unwrap().MatchTimeout = -time.Second
	first, recorded := walkAndRecord(test, root, rules, nil)
	if len(first.Diagnostics) != 0 {
		test.Fatalf("the overrunning run reported %d findings, want 0, so the replay below proves nothing",
			len(first.Diagnostics))
	}
	if len(recorded.Entries) != 0 {
		test.Errorf("the overrunning run recorded %d entries, want 0", len(recorded.Entries))
	}

	pattern.Unwrap().MatchTimeout = esregexp.MatchTimeout
	second, _ := walkAndRecord(test, root, rules, recorded)
	if second.FilesReplayed != 0 || len(second.Diagnostics) != 1 {
		test.Errorf(
			"the run with the bound restored replayed %d files and reported %d findings, want 0 and 1",
			second.FilesReplayed,
			len(second.Diagnostics),
		)
	}
}

// typeAwareRule is a type-aware rule the findings cache now caches: it reads the checker and not the
// program, and its finding on `-value` depends on value's type, which can come from another file.
func typeAwareRule(test *testing.T) rule.Entry {
	test.Helper()
	for _, registered := range registry.All() {
		if registered.Name == "@typescript-eslint/no-unsafe-unary-minus" {
			if !registered.NeedsTypeChecker || registered.ProgramReads&rule.ReadsOtherFiles != 0 {
				test.Fatalf(
					"%s is not a cacheable type-aware rule any more, so this test proves nothing",
					registered.Name,
				)
			}
			return registered
		}
	}
	test.Fatal("no-unsafe-unary-minus is not registered, so this test proves nothing")
	return rule.Entry{}
}

// walkAndRecord walks a freshly built graph with the given previous cache and returns the result and
// what it recorded.
func walkAndRecord(
	test *testing.T,
	root string,
	rules []rule.Entry,
	previous *program.LintCache,
) (program.Result, *program.LintCache) {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatalf("build: %v", buildError)
	}
	reuse := program.NewFindingsReuse(program.HashRuleSet([]string{"fixture"}), previous, program.PathAnchor{})
	graph.FindingsReuse = reuse
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules)
	if walkError != nil {
		test.Fatalf("walk: %v", walkError)
	}
	return result, reuse.Recorded()
}

func plainWalk(test *testing.T, root string, rules []rule.Entry) program.Result {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatalf("build: %v", buildError)
	}
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules)
	if walkError != nil {
		test.Fatalf("walk: %v", walkError)
	}
	return result
}

// An edit to a file reaches the type-aware findings of every file that imports it, though their bytes
// did not change.
//
// This is the property that let type-aware rules be cached at all. consumer.ts reads `-value`, and
// whether that is a finding depends on value's type in lib.ts. Only lib.ts is edited, so consumer.ts
// has the same bytes and its pure rules still replay; its type fingerprint changes, so its type-aware
// rule runs again and its finding goes away. A cache keyed on consumer's bytes alone would replay the
// finding over a tree where it is no longer true.
func TestAnEditToADependencyReachesItsImportersTypeAwareFindings(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"lib.ts":        "export const value: string = \"1\";\n",
		"consumer.ts":   "import { value } from \"./lib\";\nexport const negated = -value;\n",
	})
	rules := append(findingsReuseRules(test), typeAwareRule(test))

	before, recorded := walkAndRecord(test, root, rules, nil)
	if len(before.Diagnostics) == 0 {
		test.Fatal("consumer.ts produced no finding before the edit, so its disappearance would prove nothing")
	}
	consumerEntry := false
	for _, entry := range recorded.Entries {
		if filepath.Base(entry.Path) == "consumer.ts" && len(entry.TypedRules) > 0 && len(entry.Findings) > 0 {
			consumerEntry = true
		}
	}
	if !consumerEntry {
		test.Fatal("consumer.ts was not recorded with a type-aware finding, so its replay is untested here")
	}

	if writeError := os.WriteFile(
		filepath.Join(root, "lib.ts"),
		[]byte("export const value: number = 1;\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	after, refreshed := walkAndRecord(test, root, rules, recorded)
	truth := plainWalk(test, root, rules)

	if len(truth.Diagnostics) != 0 {
		test.Fatalf(
			"the edit did not remove the finding even uncached, so the fixture proves nothing: %v",
			diagnosticKeys(truth.Diagnostics),
		)
	}

	// The walk after that, with nothing changed, reads the entry the post-edit walk refreshed. A refresh
	// that kept the old type-aware finding beside the fresh ones would bring a finding the edit removed
	// back to life one run later, which only this third walk can see.
	again, _ := walkAndRecord(test, root, rules, refreshed)
	if !reflect.DeepEqual(diagnosticKeys(again.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
		test.Errorf("the run after the refresh replayed a finding the edit removed:\n cached %v\n truth  %v",
			diagnosticKeys(again.Diagnostics), diagnosticKeys(truth.Diagnostics))
	}
	if !reflect.DeepEqual(foldedCoverage(again.Coverage), foldedCoverage(truth.Coverage)) {
		test.Errorf("coverage differs from an uncached walk on the run after the refresh")
	}
	if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
		test.Errorf("a type-aware finding was replayed over the edit to its dependency:\n cached %v\n truth  %v",
			diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics))
	}
	if !reflect.DeepEqual(foldedCoverage(after.Coverage), foldedCoverage(truth.Coverage)) {
		test.Errorf(
			"coverage differs from an uncached walk after the edit:\n cached %+v\n truth  %+v",
			after.Coverage,
			truth.Coverage,
		)
	}
	if after.FilesReplayed == 0 {
		test.Error("consumer.ts's pure rules were not replayed, so an importer of an edited file lost its whole saving")
	}
}

// An edit to an ambient declaration reaches a file that imports nothing.
//
// A global declaration changes every file's types without being imported by any of them, so the import
// closure cannot see it. That is what the global component of the fingerprint is for: globals.d.ts is a
// declaration file, so it is in every fingerprint.
func TestAnEditToAGlobalDeclarationReachesEveryTypeAwareFinding(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"globals.d.ts":  "declare const ambient: string;\n",
		"consumer.ts":   "export const negated = -ambient;\n",
	})
	rules := append(findingsReuseRules(test), typeAwareRule(test))

	before, recorded := walkAndRecord(test, root, rules, nil)
	if len(before.Diagnostics) == 0 {
		test.Fatal("consumer.ts produced no finding before the edit, so this proves nothing")
	}
	if writeError := os.WriteFile(
		filepath.Join(root, "globals.d.ts"),
		[]byte("declare const ambient: number;\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	after, _ := walkAndRecord(test, root, rules, recorded)
	truth := plainWalk(test, root, rules)
	if len(truth.Diagnostics) != 0 {
		test.Fatalf(
			"the edit did not remove the finding even uncached, so the fixture proves nothing: %v",
			diagnosticKeys(truth.Diagnostics),
		)
	}
	if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
		test.Errorf("a type-aware finding was replayed over an edit to a global declaration:\n cached %v\n truth  %v",
			diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics))
	}
}

// CacheClasses puts each rule in exactly one class by what it reads (#b8k3bp6). Reading other files
// keeps a rule out of the cache even when it also reads the checker. Reading this file's module
// resolution makes a rule type-aware without a checker, since the type fingerprint is what covers it.
// Compiler options and the default library leave a rule where its checker puts it, since the key
// covers both. Reading the design system makes a rule a design-system rule (#35nqkwc), types or not, its
// findings then held to the type fingerprint as well (#x8nwggv). Reading other files with a declared program
// fingerprint makes a rule derived, types or not (#kdee854); without one, or beside the design system, it
// stays uncacheable. Declaring a fingerprint with no other read makes a rule derived too, keyed on what it
// declared. Reading where a file sits makes a rule derived with or without a fingerprint of its own, since its
// key takes the root (#cqzwpnc), and uncacheable beside the design system or other files read with no
// fingerprint.
func TestCacheClassesSplitsFiveWays(test *testing.T) {
	test.Parallel()
	fingerprint := func(rule.Program, rule.Given[rule.NoOptions]) [sha256.Size]byte { return [sha256.Size]byte{1} }
	classified := rule_testing.EntriesOf(test, []rule.Rule[rule.NoOptions]{
		{Name: "pure"},
		{Name: "options", ProgramReads: rule.ReadsCompilerOptions},
		{Name: "typed", NeedsTypeChecker: true},
		{
			Name:             "typed-library",
			NeedsTypeChecker: true,
			ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary,
		},
		{Name: "resolution", ProgramReads: rule.ReadsModuleResolution},
		{Name: "program", ProgramReads: rule.ReadsOtherFiles},
		{Name: "design-system", ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDesignSystem},
		{Name: "both", ProgramReads: rule.ReadsOtherFiles | rule.ReadsModuleResolution, NeedsTypeChecker: true},
		{Name: "design-and-types", ProgramReads: rule.ReadsDesignSystem, NeedsTypeChecker: true},
		{Name: "design-and-program", ProgramReads: rule.ReadsDesignSystem | rule.ReadsOtherFiles},
		{Name: "program-fingerprinted", ProgramReads: rule.ReadsOtherFiles, ProgramFingerprint: fingerprint},
		{
			Name:               "typed-program-fingerprinted",
			ProgramReads:       rule.ReadsOtherFiles | rule.ReadsModuleResolution,
			NeedsTypeChecker:   true,
			ProgramFingerprint: fingerprint,
		},
		{
			Name:               "design-program-fingerprinted",
			ProgramReads:       rule.ReadsDesignSystem | rule.ReadsOtherFiles,
			ProgramFingerprint: fingerprint,
		},
		{Name: "fingerprint-alone", ProgramFingerprint: fingerprint},
		{Name: "location", ProgramReads: rule.ReadsFileLocation},
		{Name: "typed-location", ProgramReads: rule.ReadsFileLocation, NeedsTypeChecker: true},
		{Name: "design-location", ProgramReads: rule.ReadsFileLocation | rule.ReadsDesignSystem},
		{Name: "program-location", ProgramReads: rule.ReadsFileLocation | rule.ReadsOtherFiles},
	}...)
	pure, typeAware, design, derived, never := program.CacheClasses(classified)
	names := func(rules []rule.Entry) string {
		joined := ""
		for _, subject := range rules {
			joined += subject.Name + " "
		}
		return joined
	}
	if names(pure) != "pure options " || names(typeAware) != "typed typed-library resolution " ||
		names(design) != "design-system design-and-types " ||
		names(derived) != "program-fingerprinted typed-program-fingerprinted fingerprint-alone location "+
			"typed-location " ||
		names(never) != "program both design-and-program design-program-fingerprinted "+
			"design-location program-location " {
		test.Errorf(
			"pure [%s] typed [%s] design [%s] derived [%s] never [%s]",
			names(pure),
			names(typeAware),
			names(design),
			names(derived),
			names(never),
		)
	}
}

// A walk that replays from the findings cache counts each rule's notes exactly as a walk without one does
// (#dz42gce), so --coverage reports the same number warm and cold.
//
// Three noting rules, one per way a replay can treat a rule: a pure one replayed while the file's bytes hold,
// a type-aware one replayed while its type fingerprint holds, and one that reads other files and is walked
// every time. The cache goes through the table's encoding between runs, as it does on disk. Then lib.ts
// changes its type, so consumer.ts replays its pure rule and walks its type-aware one again: its notes are
// the old pure notes and no typed ones, and the run after that replays the refreshed entry.
func TestAReplayingWalkCountsTheNotesAPlainWalkCounts(test *testing.T) {
	test.Parallel()
	noting := func(
		name string,
		needsTypeChecker bool,
		reads rule.ProgramRead,
		key func(ruleContext rule.Context, declaration *ast.Node) string,
	) rule.Rule[rule.NoOptions] {
		return rule.Rule[rule.NoOptions]{
			Name:             name,
			NeedsTypeChecker: needsTypeChecker,
			ProgramReads:     reads,
			Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
				return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
					if noted := key(ruleContext, node); noted != "" {
						ruleContext.Note(noted)
					}
				}}
			},
		}
	}
	// The type-aware rule notes only strings, so after lib.ts turns its value into a number it notes nothing
	// in consumer.ts, and a refresh that kept its old notes would show.
	rules := rule_testing.EntriesOf(test,
		noting(
			"test-notes-pure",
			false,
			0,
			func(ruleContext rule.Context, declaration *ast.Node) string { return "declared" },
		),
		noting("test-notes-typed", true, 0, func(ruleContext rule.Context, declaration *ast.Node) string {
			if rendered := ruleContext.TypeChecker.TypeToString(
				ruleContext.TypeChecker.GetTypeAtLocation(declaration.Name()),
			); rendered == "string" {
				return "a string"
			}
			return ""
		}),
		noting(
			"test-notes-uncacheable",
			false,
			rule.ReadsOtherFiles,
			func(ruleContext rule.Context, declaration *ast.Node) string { return "walked" },
		),
	)
	if pure, typeAware, _, _, uncacheable := program.CacheClasses(
		rules,
	); len(pure) != 1 || len(typeAware) != 1 || len(uncacheable) != 1 {
		test.Fatalf(
			"the noting rules are not one per class (%d pure, %d type-aware, %d uncacheable), so this proves nothing",
			len(pure),
			len(typeAware),
			len(uncacheable),
		)
	}
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"lib.ts":        "export const value: string = \"1\";\n",
		"consumer.ts":   "import { value } from \"./lib\";\nexport const copy = value;\nexport const other = copy;\n",
	})
	throughTheTable := func(cache *program.LintCache) *program.LintCache {
		test.Helper()
		table := program.NewCacheTable()
		table.Findings = cache
		directory := test.TempDir()
		if writeCacheTableError := program.WriteCacheTable(
			directory,
			table,
			testIdentity,
			program.CacheTableSections{Findings: true},
			program.PathAnchor{},
		); writeCacheTableError != nil {
			test.Fatalf("writing: %v", writeCacheTableError)
		}
		read, readCacheTableError := program.ReadCacheTable(
			directory,
			testIdentity,
			program.CacheTableSections{Findings: true},
			program.PathAnchor{},
		)
		if readCacheTableError != nil {
			test.Fatalf("reading: %v", readCacheTableError)
		}
		return read.Findings
	}
	sameNotes := func(when string, cached program.Result) {
		test.Helper()
		truth := plainWalk(test, root, rules)
		if len(truth.Notes) == 0 {
			test.Fatalf("%s: an uncached walk noted nothing, so this proves nothing", when)
		}
		if cached.FilesReplayed == 0 {
			test.Fatalf("%s: nothing replayed, so the equality below holds for nothing", when)
		}
		if !reflect.DeepEqual(cached.Notes, truth.Notes) {
			test.Errorf(
				"%s: a replaying walk counted other notes than an uncached one:\n cached %v\n truth  %v",
				when,
				cached.Notes,
				truth.Notes,
			)
		}
	}

	_, recorded := walkAndRecord(test, root, rules, nil)
	warm, recorded := walkAndRecord(test, root, rules, throughTheTable(recorded))
	sameNotes("unchanged", warm)

	if writeError := os.WriteFile(
		filepath.Join(root, "lib.ts"),
		[]byte("export const value: number = 1;\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	refreshing, recorded := walkAndRecord(test, root, rules, throughTheTable(recorded))
	if refreshing.TypeAwareRerun == 0 {
		test.Fatal("consumer.ts did not walk its type-aware rule again, so the refresh is untested here")
	}
	sameNotes("after the edit", refreshing)
	again, _ := walkAndRecord(test, root, rules, throughTheTable(recorded))
	sameNotes("the run after the refresh", again)
}
