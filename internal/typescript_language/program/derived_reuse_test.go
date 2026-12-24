package program_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	// The react-hooks rules hand their validators to hir.Compilation, which the bailout rule asks.
	_ "github.com/system-inc/cohere/internal/typescript_language/rules/react"
	"github.com/system-inc/cohere/internal/typescript_language/rules/structure"
)

// markerRule is a rule that reads another file: it reports every variable declaration with the text of
// marker.ts, which it finds through the program's file list. fingerprint is its ProgramFingerprint, nil for
// none. runs counts the files it was run on, by base name.
func markerRule(
	name string,
	fingerprint func(rule.Program, rule.Given[rule.NoOptions]) [sha256.Size]byte,
	runs *sync.Map,
) rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name:               name,
		ProgramReads:       rule.ReadsOtherFiles,
		ProgramFingerprint: fingerprint,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			if filepath.Base(ruleContext.SourceFile.FileName().AsString()) == "marker.ts" {
				return nil
			}
			*runCount(runs, filepath.Base(ruleContext.SourceFile.FileName().AsString()))++
			marker := markerText(ruleContext.Program)
			return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
				ruleContext.ReportNode(node, rule.Message{Id: "marker", Description: "the marker says " + marker})
			}}
		},
	}
}

// markerText is marker.ts's text, trimmed, read through the program's file list.
func markerText(program rule.Program) string {
	for _, sourceFile := range program.SourceFiles() {
		if filepath.Base(sourceFile.FileName().AsString()) == "marker.ts" {
			return strings.TrimSpace(sourceFile.Text())
		}
	}
	return ""
}

// markerFingerprint is markerRule's complete fingerprint: marker.ts's text is all it reads beyond its file.
func markerFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return sha256.Sum256([]byte(markerText(program)))
}

// runCount is the count of runs on the file with that base name, stored as zero on its first run.
func runCount(runs *sync.Map, name string) *int {
	stored, _ := runs.LoadOrStore(name, new(int))
	return countOf(stored)
}

// countOf is a value read from a runs map as the count it is.
func countOf(stored any) *int {
	count, isCount := stored.(*int)
	if !isCount {
		// Invariant: runCount is the only writer to a runs map, and it stores nothing but an *int.
		panic("a runs map holds something other than an *int")
	}
	return count
}

// runsOf is how many files a markerRule was run on, the marker excluded.
func runsOf(runs *sync.Map) int {
	total := 0
	runs.Range(func(_, stored any) bool {
		total += *countOf(stored)
		return true
	})
	return total
}

// A derived rule replays on every file whose bytes are unchanged while its program fingerprint is too, runs
// again on every file once the data its fingerprint covers changes, and always agrees with a walk with no
// cache (#kdee854). The control is a fingerprint that misses the data the rule reads: it replays the old marker
// after the marker changed, so the comparison with an uncached walk is shown able to fail.
func TestADerivedRuleReplaysWhileItsProgramFingerprintHolds(test *testing.T) {
	test.Parallel()
	for _, scenario := range []struct {
		name        string
		fingerprint func(rule.Program, rule.Given[rule.NoOptions]) [sha256.Size]byte
		wantStale   bool
	}{
		{"complete fingerprint", markerFingerprint, false},
		{
			"control: a fingerprint that misses the marker",
			func(rule.Program, rule.Given[rule.NoOptions]) [sha256.Size]byte { return [sha256.Size]byte{7} },
			true,
		},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			test.Parallel()
			root := writeProject(test, map[string]string{
				"tsconfig.json": minimalConfiguration,
				"marker.ts":     "// red\n",
				"a.ts":          "export const a = 1;\n",
				"b.ts":          "export const b = 2;\n",
			})
			backgroundContext := context.Background()
			key := program.HashRuleSet([]string{"derived"})
			var recorded *program.LintCache
			walk := func(cached bool) (program.Result, *sync.Map) {
				test.Helper()
				graph, buildError := program.Build(
					program.Options{
						ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
						CurrentDirectory:      root,
					},
				)
				if buildError != nil {
					test.Fatal(buildError)
				}
				runs := &sync.Map{}
				rules := []rule.Rule[rule.NoOptions]{markerRule("test-derived", scenario.fingerprint, runs)}
				var reuse *program.FindingsReuse
				if cached {
					reuse = program.NewFindingsReuse(key, recorded, program.PathAnchor{})
					graph.FindingsReuse = reuse
				}
				result, walkError := graph.Walk(
					backgroundContext,
					graph.ProjectFiles(),
					rule_testing.EntriesOf(test, rules...),
				)
				if walkError != nil {
					test.Fatal(walkError)
				}
				if cached {
					recorded = roundTripLintCache(test, reuse.Recorded())
				}
				return result, runs
			}
			agrees := func(stage string, warm program.Result) bool {
				test.Helper()
				cold, _ := walk(false)
				return reflect.DeepEqual(diagnosticKeys(warm.Diagnostics), diagnosticKeys(cold.Diagnostics))
			}

			walk(true)
			warm, runs := walk(true)
			if runsOf(runs) != 0 || warm.FilesReplayed != 3 {
				test.Errorf(
					"nothing changed, and the rule ran on %d files with %d replayed; want 0 and all 3",
					runsOf(runs),
					warm.FilesReplayed,
				)
			}
			if !agrees("unchanged", warm) {
				test.Errorf("an unchanged tree's replay differs from an uncached walk")
			}

			// An edit outside what the fingerprint covers: the edited file runs, the other replays.
			if writeError := os.WriteFile(
				filepath.Join(root, "a.ts"),
				[]byte("export const a = 1;\nexport const more = 3;\n"),
				0o644,
			); writeError != nil {
				test.Fatal(writeError)
			}
			warm, runs = walk(true)
			if runsOf(runs) != 1 {
				test.Errorf("after an edit to a.ts the rule ran on %d files, want a.ts alone", runsOf(runs))
			}
			if !agrees("a.ts edited", warm) {
				test.Errorf("after an edit to a.ts the replay differs from an uncached walk")
			}

			// The data the rule reads changes, and no file it reports in does.
			if writeError := os.WriteFile(
				filepath.Join(root, "marker.ts"),
				[]byte("// blue\n"),
				0o644,
			); writeError != nil {
				test.Fatal(writeError)
			}
			warm, runs = walk(true)
			stale := !agrees("marker edited", warm)
			if stale != scenario.wantStale {
				test.Errorf(
					"after the marker changed the replay is stale: %v, want %v (the rule ran on %d files)",
					stale,
					scenario.wantStale,
					runsOf(runs),
				)
			}
			if !scenario.wantStale && runsOf(runs) != 2 {
				test.Errorf("after the marker changed the rule ran on %d files, want both", runsOf(runs))
			}
		})
	}
}

// A rule that reads other files without a program fingerprint is walked on every file, every run, as before:
// the default is the sound one. A fingerprint that panics leaves its rule unkeyed for the run, walked
// everywhere and recorded nowhere, and the walk goes on.
func TestARuleWithNoUsableProgramFingerprintIsWalkedEveryRun(test *testing.T) {
	test.Parallel()
	for _, scenario := range []struct {
		name        string
		fingerprint func(rule.Program, rule.Given[rule.NoOptions]) [sha256.Size]byte
	}{
		{"none declared", nil},
		{"one that panics", func(rule.Program, rule.Given[rule.NoOptions]) [sha256.Size]byte {
			panic("a fingerprint that fails")
		}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			test.Parallel()
			root := writeProject(test, map[string]string{
				"tsconfig.json": minimalConfiguration,
				"marker.ts":     "// red\n",
				"a.ts":          "export const a = 1;\n",
			})
			backgroundContext := context.Background()
			key := program.HashRuleSet([]string{"uncacheable"})
			var recorded *program.LintCache
			for run := 1; run <= 2; run++ {
				graph, buildError := program.Build(
					program.Options{
						ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
						CurrentDirectory:      root,
					},
				)
				if buildError != nil {
					test.Fatal(buildError)
				}
				runs := &sync.Map{}
				reuse := program.NewFindingsReuse(key, recorded, program.PathAnchor{})
				graph.FindingsReuse = reuse
				result, walkError := graph.Walk(
					backgroundContext,
					graph.ProjectFiles(),
					rule_testing.EntriesOf(test, markerRule("test-reads-other-files", scenario.fingerprint, runs)),
				)
				if walkError != nil {
					test.Fatal(walkError)
				}
				if runsOf(runs) != 1 {
					test.Errorf("run %d: the rule ran on %d files, want a.ts every run", run, runsOf(runs))
				}
				if len(result.Diagnostics) != 1 {
					test.Errorf("run %d: %d findings, want a.ts's one", run, len(result.Diagnostics))
				}
				recorded = roundTripLintCache(test, reuse.Recorded())
			}
		})
	}
}

// optionMarkerRule is a derived rule whose option names the marker file it reads: it reports every variable
// declaration with that file's text. fingerprint is its ProgramFingerprint. runs counts the files it was run
// on, by base name, the markers excluded.
func optionMarkerRule(
	fingerprint func(rule.Program, rule.Given[string]) [sha256.Size]byte,
	runs *sync.Map,
) rule.Rule[string] {
	return rule.Rule[string]{
		Name:               "test-derived-options",
		ProgramReads:       rule.ReadsOtherFiles,
		ProgramFingerprint: fingerprint,
		Run: func(ruleContext rule.Context, options rule.Given[string]) rule.Listeners {
			if strings.HasSuffix(filepath.Base(ruleContext.SourceFile.FileName().AsString()), "-marker.ts") {
				return nil
			}
			*runCount(runs, filepath.Base(ruleContext.SourceFile.FileName().AsString()))++
			marker := namedMarkerText(ruleContext.Program, markerOption(options))
			return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
				ruleContext.ReportNode(node, rule.Message{Id: "marker", Description: "the marker says " + marker})
			}}
		},
	}
}

// namedMarkerText is the text of the file with that base name, trimmed, read through the program's file list.
func namedMarkerText(program rule.Program, name string) string {
	for _, sourceFile := range program.SourceFiles() {
		if filepath.Base(sourceFile.FileName().AsString()) == name {
			return strings.TrimSpace(sourceFile.Text())
		}
	}
	return ""
}

// markerOption is optionMarkerRule's decoded option: the base name of the marker file it reads.
func markerOption(options rule.Given[string]) string {
	name, configured := options.Read()
	if !configured {
		// Invariant: every selection optionMarkerRule runs under configures it with an option, and the only registry
		// it runs under binds it to that option.
		panic("optionMarkerRule ran with no marker name")
	}
	return name
}

// A derived rule whose option chooses what it reads is fingerprinted under each selection's own options
// (#s9k38p3): files configured to read red-marker.ts replay while only blue-marker.ts changes, files
// configured to read blue-marker.ts run again, and every walk agrees with one with no cache. The control
// fingerprints every selection under the top-level option, as a fingerprint with no options in hand must, and
// replays the blue files' old marker after it changed, so the comparison is shown able to fail.
func TestADerivedRuleIsFingerprintedUnderEachSelectionsOptions(test *testing.T) {
	test.Parallel()
	for _, scenario := range []struct {
		name        string
		fingerprint func(rule.Program, rule.Given[string]) [sha256.Size]byte
		wantStale   bool
	}{
		{"the options' marker", func(program rule.Program, options rule.Given[string]) [sha256.Size]byte {
			return sha256.Sum256([]byte(namedMarkerText(program, markerOption(options))))
		}, false},
		{
			"control: the top-level option's marker, whatever the selection",
			func(program rule.Program, _ rule.Given[string]) [sha256.Size]byte {
				return sha256.Sum256([]byte(namedMarkerText(program, "red-marker.ts")))
			},
			true,
		},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			test.Parallel()
			root := writeProject(test, map[string]string{
				"tsconfig.json": `{"compilerOptions":{"target":"ES2022","module":"esnext",` +
					`"moduleResolution":"bundler","strict":true,"noEmit":true},` +
					`"include":["**/*.ts"]}`,
				"red-marker.ts":  "// red\n",
				"blue-marker.ts": "// blue\n",
				"reds/a.ts":      "export const a = 1;\n",
				"blues/b.ts":     "export const b = 2;\n",
			})
			setting := func(marker string) settings.RuleSetting {
				return settings.RuleSetting{
					Severity: settings.SeverityError,
					Options:  []json.RawMessage{json.RawMessage(`"` + marker + `"`)},
				}
			}
			lintConfiguration := &settings.Configuration{
				Root:  root,
				Rules: map[string]settings.RuleSetting{"test-derived-options": setting("red-marker.ts")},
				Overrides: []settings.Override{{Files: []string{"blues/**"},
					Rules: map[string]settings.RuleSetting{"test-derived-options": setting("blue-marker.ts")}}},
			}
			// The registry binds the rule a walk hands it, so the Run that counts that walk's runs is the one bound to
			// each selection's marker.
			registryFor := func(subject rule.Rule[string]) settings.OptionsRegistry {
				return settings.OptionsRegistry{
					"test-derived-options": {Decode: func(raw json.RawMessage) (rule.Bound, error) {
						var marker string
						if decodeError := json.Unmarshal(raw, &marker); decodeError != nil {
							return rule.Bound{}, decodeError
						}
						return rule.Bind(subject, rule.Configured(marker)), nil
					}},
				}
			}
			backgroundContext := context.Background()
			key := program.HashRuleSet([]string{"derived-options"})
			var recorded *program.LintCache
			walk := func(cached bool) (program.Result, *sync.Map) {
				test.Helper()
				// Four checkers, so the walk runs on several workers and each takes its selections' fingerprints at
				// once, which is the case -race has to see.
				graph, buildError := program.Build(
					program.Options{
						ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
						CurrentDirectory:      root,
						Checkers:              4,
					},
				)
				if buildError != nil {
					test.Fatal(buildError)
				}
				if graph.Workers() < 2 {
					test.Fatalf(
						"the walk runs on %d worker, so no two fingerprints are ever taken at once",
						graph.Workers(),
					)
				}
				runs := &sync.Map{}
				subject := optionMarkerRule(scenario.fingerprint, runs)
				graph.LintConfiguration, graph.RuleOptions = lintConfiguration, registryFor(subject)
				var reuse *program.FindingsReuse
				if cached {
					reuse = program.NewFindingsReuse(key, recorded, program.PathAnchor{})
					graph.FindingsReuse = reuse
				}
				result, walkError := graph.Walk(
					backgroundContext,
					graph.ProjectFiles(),
					[]rule.Entry{rule_testing.EntryOf(test, subject)},
				)
				if walkError != nil {
					test.Fatal(walkError)
				}
				if cached {
					recorded = roundTripLintCache(test, reuse.Recorded())
				}
				return result, runs
			}
			agrees := func(warm program.Result) bool {
				test.Helper()
				cold, _ := walk(false)
				if len(cold.Diagnostics) != 2 {
					test.Fatalf("an uncached walk reports %d findings, want a.ts's and b.ts's", len(cold.Diagnostics))
				}
				return reflect.DeepEqual(diagnosticKeys(warm.Diagnostics), diagnosticKeys(cold.Diagnostics))
			}
			ran := func(runs *sync.Map, name string) bool {
				_, found := runs.Load(name)
				return found
			}

			walk(true)
			warm, runs := walk(true)
			if runsOf(runs) != 0 || warm.FilesReplayed != 4 {
				test.Errorf(
					"nothing changed, and the rule ran on %d files with %d replayed; want 0 and all 4",
					runsOf(runs),
					warm.FilesReplayed,
				)
			}

			// Only the blue files' data changes: they run again, and the red files replay.
			if writeError := os.WriteFile(
				filepath.Join(root, "blue-marker.ts"),
				[]byte("// navy\n"),
				0o644,
			); writeError != nil {
				test.Fatal(writeError)
			}
			warm, runs = walk(true)
			stale := !agrees(warm)
			if stale != scenario.wantStale {
				test.Errorf(
					"after the blue marker changed the replay is stale: %v, want %v (the rule ran on %d files)",
					stale,
					scenario.wantStale,
					runsOf(runs),
				)
			}
			if !scenario.wantStale && (!ran(runs, "b.ts") || ran(runs, "a.ts")) {
				test.Errorf(
					"after the blue marker changed the rule ran on b.ts: %v and a.ts: %v, want b.ts alone",
					ran(runs, "b.ts"),
					ran(runs, "a.ts"),
				)
			}

			// And the red files' data: they run again, and the blue files replay.
			if writeError := os.WriteFile(
				filepath.Join(root, "red-marker.ts"),
				[]byte("// crimson\n"),
				0o644,
			); writeError != nil {
				test.Fatal(writeError)
			}
			warm, runs = walk(true)
			if !scenario.wantStale && (!agrees(warm) || !ran(runs, "a.ts") || ran(runs, "b.ts")) {
				test.Errorf(
					"after the red marker changed the rule ran on a.ts: %v and b.ts: %v, want a.ts alone, agreeing with an uncached walk",
					ran(runs, "a.ts"),
					ran(runs, "b.ts"),
				)
			}
		})
	}
}

// A walk computes its rules' program fingerprints side by side: each of the two here ends only once the other has
// begun, so computed one after another the first gives up and says so. Every worker asks for them in one order, and
// one at a time they were most of a replayed walk.
func TestAWalkComputesItsProgramFingerprintsSideBySide(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"target":"ES2022","module":"esnext","strict":true,"noEmit":true},` +
			`"include":["**/*.ts"]}`,
		"one.ts":   "export const one = 1;\n",
		"two.ts":   "export const two = 2;\n",
		"three.ts": "export const three = 3;\n",
	})
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
		Checkers:              2,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	graph.FindingsReuse = program.NewFindingsReuse(
		program.HashRuleSet([]string{"side-by-side"}),
		nil,
		program.PathAnchor{},
	)
	begun := map[string]chan struct{}{"test-first": make(chan struct{}), "test-second": make(chan struct{})}
	var waitedInVain atomic.Int32
	meets := func(name string, other string) rule.Rule[rule.NoOptions] {
		return rule.Rule[rule.NoOptions]{
			Name:         name,
			ProgramReads: rule.ReadsOtherFiles,
			ProgramFingerprint: func(rule.Program, rule.Given[rule.NoOptions]) [sha256.Size]byte {
				close(begun[name])
				select {
				case <-begun[other]:
				case <-time.After(10 * time.Second):
					waitedInVain.Add(1)
				}
				return sha256.Sum256([]byte(name))
			},
			Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners { return nil },
		}
	}
	if _, walkError := graph.Walk(
		context.Background(),
		graph.ProjectFiles(),
		rule_testing.EntriesOf(test, meets("test-first", "test-second"), meets("test-second", "test-first")),
	); walkError != nil {
		test.Fatal(walkError)
	}
	for name, channel := range begun {
		select {
		case <-channel:
		default:
			test.Errorf("%s's fingerprint was never computed, so this proved nothing", name)
		}
	}
	if waitedInVain.Load() != 0 {
		test.Error("a fingerprint ended before the next began, so a walk waits for them one at a time")
	}
}

// A walk computes each derived rule's program fingerprint once for each set of options it gives the rule,
// however many selections and workers ask (#s9k38p3). Six derived rules, no options, over three resolutions on
// several workers: six computations. One per selection on each worker was 330 on an edit run of a large project instead
// of 6, about 1.85 GB of allocation (#f96cnry's profile).
func TestAWalkComputesEachProgramFingerprintOnce(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"tsconfig.json": `{"compilerOptions":{"target":"ES2022","module":"esnext",` +
			`"moduleResolution":"bundler","strict":true,"noEmit":true},` +
			`"include":["**/*.ts"]}`,
	}
	for _, directory := range []string{"a", "b", "c"} {
		for _, name := range []string{"one", "two", "three"} {
			files[directory+"/"+name+".ts"] = "export const " + name + " = 1;\n"
		}
	}
	root := writeProject(test, files)
	graph, buildError := program.Build(
		program.Options{
			ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
			CurrentDirectory:      root,
			Checkers:              4,
		},
	)
	if buildError != nil {
		test.Fatal(buildError)
	}
	if graph.Workers() < 2 {
		test.Fatalf("the walk runs on %d worker, so no two workers ever ask for one fingerprint", graph.Workers())
	}

	var computations atomic.Int32
	var rules []rule.Rule[rule.NoOptions]
	ruleSettings := map[string]settings.RuleSetting{}
	for index := range 6 {
		name := "test-derived-" + string(rune('a'+index))
		rules = append(rules, rule.Rule[rule.NoOptions]{
			Name:         name,
			ProgramReads: rule.ReadsOtherFiles,
			ProgramFingerprint: func(rule.Program, rule.Given[rule.NoOptions]) [sha256.Size]byte {
				computations.Add(1)
				return sha256.Sum256([]byte(name))
			},
			Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners { return nil },
		})
		ruleSettings[name] = settings.RuleSetting{Severity: settings.SeverityError}
	}
	// Two overrides that change nothing but which resolution a file lands in, so the walk makes three
	// selections on each worker that sees all three directories.
	graph.LintConfiguration = &settings.Configuration{
		Root:  root,
		Rules: ruleSettings,
		Overrides: []settings.Override{
			{
				Files: []string{"b/**"},
				Rules: map[string]settings.RuleSetting{"test-derived-a": {Severity: settings.SeverityError}},
			},
			{
				Files: []string{"c/**"},
				Rules: map[string]settings.RuleSetting{"test-derived-b": {Severity: settings.SeverityError}},
			},
		},
	}
	graph.FindingsReuse = program.NewFindingsReuse(
		program.HashRuleSet([]string{"computed-once"}),
		nil,
		program.PathAnchor{},
	)
	if _, walkError := graph.Walk(
		context.Background(),
		graph.ProjectFiles(),
		rule_testing.EntriesOf(test, rules...),
	); walkError != nil {
		test.Fatal(walkError)
	}
	if computations.Load() != 6 {
		test.Fatalf(
			"a walk of six derived rules over three resolutions on %d workers computed %d program fingerprints, want 6",
			graph.Workers(),
			computations.Load(),
		)
	}
}

// locationProbeRule reports each variable declaration and counts the files it runs on, by base name. reads is
// what it declares.
func locationProbeRule(name string, reads rule.ProgramRead, runs *sync.Map) rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name:         name,
		ProgramReads: reads,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			*runCount(runs, filepath.Base(ruleContext.SourceFile.FileName().AsString()))++
			return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
				ruleContext.ReportNode(node, rule.Message{Id: "counted", Description: "a declaration"})
			}}
		},
	}
}

// A rule that reads where its files sit (rule.ReadsFileLocation) replays where its findings were recorded and is
// walked again in a copy of the tree at another path, carried with its table, while a rule that reads no location
// replays in both (#cqzwpnc). The findings key holds no root, so the root its fingerprint folds in is what tells
// the copy apart.
func TestALocationRuleWalksAgainInACopyWhereOtherRulesReplay(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"tsconfig.json": minimalConfiguration,
		"a.ts":          "export const a = 1;\n",
		"b.ts":          "export const b = 2;\n",
	}
	original := writeProject(test, files)
	copied := writeProject(test, files)
	key := program.HashRuleSet([]string{"location"})
	walk := func(root string, previous *program.LintCache) (*program.LintCache, int, int) {
		test.Helper()
		graph, buildError := program.Build(program.Options{
			ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
			CurrentDirectory:      root,
		})
		if buildError != nil {
			test.Fatal(buildError)
		}
		located, anywhere := &sync.Map{}, &sync.Map{}
		reuse := program.NewFindingsReuse(key, previous, program.NewPathAnchor(root))
		graph.FindingsReuse = reuse
		if _, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rule_testing.EntriesOf(test,
			locationProbeRule("test-location", rule.ReadsFileLocation, located),
			locationProbeRule("test-anywhere", 0, anywhere),
		)); walkError != nil {
			test.Fatal(walkError)
		}
		return reuse.Recorded(), runsOf(located), runsOf(anywhere)
	}
	// carry writes cache's table as recorded at from, and reads it back as a run at to does.
	carry := func(cache *program.LintCache, from string, to string) *program.LintCache {
		test.Helper()
		table := program.NewCacheTable()
		table.Findings = cache
		directory := test.TempDir()
		sections := program.CacheTableSections{Findings: true}
		if writeError := program.WriteCacheTable(directory, table, testIdentity, sections,
			program.NewPathAnchor(from)); writeError != nil {
			test.Fatal(writeError)
		}
		read, readError := program.ReadCacheTable(directory, testIdentity, sections, program.NewPathAnchor(to))
		if readError != nil || read.Findings == nil {
			test.Fatalf("reading the table back: %v", readError)
		}
		return read.Findings
	}

	recorded, _, _ := walk(original, nil)
	if _, located, anywhere := walk(original, carry(recorded, original, original)); located != 0 || anywhere != 0 {
		test.Errorf("where it was recorded, the location rule ran on %d files and the other on %d, want 0 and 0",
			located, anywhere)
	}
	if _, located, anywhere := walk(copied, carry(recorded, original, copied)); located != 2 || anywhere != 0 {
		test.Errorf("in a copy, the location rule ran on %d files and the other on %d, want 2 and 0", located,
			anywhere)
	}
}

// bailoutReuseFiles is a Next project whose next.config turns React Compiler on with configuration, the object
// after `reactCompiler:`, and whose one component bails on a try without a catch, which
// structure/react-component-no-compiler-bailout reports.
func bailoutReuseFiles(configuration string) map[string]string {
	return map[string]string{
		"tsconfig.json": `{
    "compilerOptions": {"target": "ES2022", "module": "esnext", "moduleResolution": "bundler", "jsx": "preserve",
        "noEmit": true},
    "include": ["./*.ts", "./widgets/*.tsx"]
}`,
		"next.config.ts": "export default { reactCompiler: " + configuration + " };\n",
		"widgets/Receipt.tsx": `export function Receipt(props: {compute: () => number; done: () => void}) {
  let total = 0;
  try {
    total = props.compute();
  } finally {
    props.done();
  }
  return <p>{total}</p>;
}
`,
	}
}

// bailoutReuseWalk walks root with structure/react-component-no-compiler-bailout over previous, a table carried
// from where it was recorded, and returns what it recorded, how many files the rule ran on and how many findings
// it gave.
func bailoutReuseWalk(test *testing.T, root string, previous *program.LintCache) (*program.LintCache, int, int) {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	runs := &sync.Map{}
	counted := structure.ReactComponentNoCompilerBailout
	run := counted.Run
	counted.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		*runCount(runs, filepath.Base(ruleContext.SourceFile.FileName().AsString()))++
		return run(ruleContext, options)
	}
	reuse := program.NewFindingsReuse(program.HashRuleSet([]string{counted.Name}), previous,
		program.NewPathAnchor(root))
	graph.FindingsReuse = reuse
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rule_testing.EntriesOf(test, counted))
	if walkError != nil {
		test.Fatal(walkError)
	}
	return reuse.Recorded(), runsOf(runs), len(result.Diagnostics)
}

// bailoutReuseCarry writes cache's table as recorded at from, and reads it back as a run at to does.
func bailoutReuseCarry(test *testing.T, cache *program.LintCache, from string, to string) *program.LintCache {
	test.Helper()
	table := program.NewCacheTable()
	table.Findings = cache
	directory := test.TempDir()
	sections := program.CacheTableSections{Findings: true}
	if writeError := program.WriteCacheTable(directory, table, testIdentity, sections,
		program.NewPathAnchor(from)); writeError != nil {
		test.Fatal(writeError)
	}
	read, readError := program.ReadCacheTable(directory, testIdentity, sections, program.NewPathAnchor(to))
	if readError != nil || read.Findings == nil {
		test.Fatalf("reading the table back: %v", readError)
	}
	return read.Findings
}

// structure/react-component-no-compiler-bailout matches the reactCompiler plugin's sources against a file's absolute
// name, so it reads where the project sits only when a source names part of the project's own path (#5esed6j). With
// sources absent or relative, a copy of the project at another path replays the rule's finding without walking it.
func TestTheBailoutRuleReplaysInACopyWhoseSourcesNameNoPath(test *testing.T) {
	test.Parallel()
	for _, configuration := range []string{"true", "{ sources: ['widgets/'] }"} {
		files := bailoutReuseFiles(configuration)
		original := writeProject(test, files)
		copied := writeProject(test, files)
		recorded, runs, findings := bailoutReuseWalk(test, original, nil)
		if runs == 0 || findings != 1 {
			test.Fatalf("reactCompiler %s: the first walk ran the rule on %d files and gave %d findings, want "+
				"some and 1", configuration, runs, findings)
		}
		if _, runs, findings := bailoutReuseWalk(test, copied,
			bailoutReuseCarry(test, recorded, original, copied)); runs != 0 || findings != 1 {
			test.Errorf("reactCompiler %s: in a copy the rule ran on %d files and gave %d findings, want 0 and the "+
				"1 replayed", configuration, runs, findings)
		}
	}
}

// An absolute source names where the project sits: a copy at another path is outside it, so the rule walks again
// there and gives the copy's own verdict, no finding, where a replay would give the original's.
func TestTheBailoutRuleWalksAgainInACopyWhoseSourceIsAbsolute(test *testing.T) {
	test.Parallel()
	files := bailoutReuseFiles("{}")
	original := writeProject(test, files)
	copied := writeProject(test, files)
	evaluated, evaluateError := filepath.EvalSymlinks(original)
	if evaluateError != nil {
		test.Fatal(evaluateError)
	}
	// Both spellings of the original's path, the temporary directory's and the one its links resolve to, since the
	// program may name a file by either.
	configuration := "export default { reactCompiler: { sources: [" +
		strconv.Quote(filepath.Join(evaluated, "widgets")) + ", " + strconv.Quote(filepath.Join(original, "widgets")) +
		"] } };\n"
	for _, root := range []string{original, copied} {
		writeError := os.WriteFile(filepath.Join(root, "next.config.ts"), []byte(configuration), 0o644)
		if writeError != nil {
			test.Fatal(writeError)
		}
	}
	recorded, runs, findings := bailoutReuseWalk(test, original, nil)
	if runs == 0 || findings != 1 {
		test.Fatalf("the first walk ran the rule on %d files and gave %d findings, want some and 1", runs, findings)
	}
	if _, runs, findings := bailoutReuseWalk(test, copied,
		bailoutReuseCarry(test, recorded, original, copied)); runs == 0 || findings != 0 {
		test.Errorf("in a copy the rule ran on %d files and gave %d findings, want some and 0: the copy is outside "+
			"the absolute source", runs, findings)
	}
}

// A build holding a file above the project root, here a sibling folder the tsconfig includes, matches the sources
// against paths that run through the project folder's own name, which the findings key, holding paths from the root,
// never names. A source naming that folder, `project/widgets`, reads where the project sits, so a copy whose project
// folder has another name walks again and reports nothing, being outside the source (#5esed6j).
func TestTheBailoutRuleWalksAgainInACopyWhoseProjectFolderIsRenamed(test *testing.T) {
	test.Parallel()
	files := bailoutReuseFiles("{ sources: ['project/widgets'] }")
	files["tsconfig.json"] = strings.Replace(files["tsconfig.json"], `"include": [`,
		`"include": ["../shared/*.ts", `, 1)
	write := func(project string) string {
		test.Helper()
		parent := test.TempDir()
		root := filepath.Join(parent, project)
		for name, contents := range files {
			path := filepath.Join(root, name)
			if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		}
		if makeError := os.MkdirAll(filepath.Join(parent, "shared"), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		helper := filepath.Join(parent, "shared", "helper.ts")
		if writeError := os.WriteFile(helper, []byte("export const helper = 1;\n"), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		return root
	}
	original := write("project")
	copied := write("renamed")
	recorded, runs, findings := bailoutReuseWalk(test, original, nil)
	if runs == 0 || findings != 1 {
		test.Fatalf("the first walk ran the rule on %d files and gave %d findings, want some and 1", runs, findings)
	}
	if _, runs, findings := bailoutReuseWalk(test, copied,
		bailoutReuseCarry(test, recorded, original, copied)); runs == 0 || findings != 0 {
		test.Errorf("in a copy named renamed the rule ran on %d files and gave %d findings, want some and 0: the "+
			"copy is outside the source", runs, findings)
	}
}

// With the plugin's default sources, a project under a folder named `node_modules-old` reads every file Off, since
// the plugin refuses any file whose absolute name holds `node_modules`, and a copy elsewhere reads them On. So the
// copy walks again and reports the bailout the original never could (#5esed6j).
func TestTheBailoutRuleWalksAgainInACopyOutOfAFolderNamedForNodeModules(test *testing.T) {
	test.Parallel()
	files := bailoutReuseFiles("true")
	write := func(project string) string {
		test.Helper()
		root := filepath.Join(test.TempDir(), project)
		for name, contents := range files {
			path := filepath.Join(root, name)
			if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		}
		return root
	}
	original := write(filepath.Join("node_modules-old", "project"))
	copied := write("project")
	recorded, runs, findings := bailoutReuseWalk(test, original, nil)
	if runs == 0 || findings != 0 {
		test.Fatalf("the first walk ran the rule on %d files and gave %d findings, want some and 0", runs, findings)
	}
	if _, runs, findings := bailoutReuseWalk(test, copied,
		bailoutReuseCarry(test, recorded, original, copied)); runs == 0 || findings != 1 {
		test.Errorf("in a copy out of node_modules-old the rule ran on %d files and gave %d findings, want some and "+
			"1", runs, findings)
	}
}
