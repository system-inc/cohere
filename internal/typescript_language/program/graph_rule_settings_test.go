package program_test

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The guard and the rule that asks about it, as one Cohere.ts would configure them. The guard reads the checker, so
// the findings cache holds it in another class than the asking rule, which reads nothing: an entry's rule list then
// never says the guard moved, and only the key can.
const (
	settingsGuardName    = "test-guard"
	settingsAskerName    = "test-asks-for-the-guard"
	settingsSweeperName  = "test-asks-for-the-guard-everywhere"
	settingsGuardOnId    = "GuardOn"
	settingsGuardOffId   = "GuardOff"
	settingsHeldPattern  = "held/**"
	settingsUnknownGuard = "test-guard-misspelled"
)

// ruleSettingsProject is a project of two files, one under held/, where an override can turn the guard off.
func ruleSettingsProject(test *testing.T) string {
	test.Helper()
	return writeProject(test, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"target":"ES2022","module":"esnext","moduleResolution":"bundler",` +
			`"strict":true,"noEmit":true},"include":["**/*.ts"]}`,
		"open.ts":      "export const open = 1;\n",
		"held/held.ts": "export const held = 1;\n",
	})
}

// ruleSettingsRules is the guard, which checks nothing, and two rules that report at the top of each file what they
// were told about it: one asks whether the guard is on for the file, the other whether it is on everywhere. guard is
// the name they ask about.
func ruleSettingsRules(test *testing.T, guard string) []rule.Entry {
	test.Helper()
	answer := func(ruleContext rule.Context, on bool) {
		messageId := settingsGuardOffId
		if on {
			messageId = settingsGuardOnId
		}
		ruleContext.ReportRange(core.NewTextRange(0, 0), rule.Message{Id: messageId, Description: messageId})
	}
	return rule_testing.EntriesOf(
		test,
		rule.Rule[rule.NoOptions]{
			Name:             settingsGuardName,
			NeedsTypeChecker: true,
			NoListener:       rule.NoListenerAnswersInRun,
			Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
				return nil
			},
		},
		rule.Rule[rule.NoOptions]{
			Name:       settingsAskerName,
			NoListener: rule.NoListenerAnswersInRun,
			Guards:     []string{guard},
			Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
				answer(ruleContext, ruleContext.RuleOnFor(guard))
				return nil
			},
		},
		rule.Rule[rule.NoOptions]{
			Name:       settingsSweeperName,
			NoListener: rule.NoListenerAnswersInRun,
			Guards:     []string{guard},
			Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
				answer(ruleContext, ruleContext.RuleOnEverywhere(guard))
				return nil
			},
		},
	)
}

// ruleSettingsConfiguration turns all three rules on, and the guard off under held/ when heldOff is set.
func ruleSettingsConfiguration(root string, heldOff bool) *settings.Configuration {
	on := settings.RuleSetting{Severity: settings.SeverityError}
	configuration := &settings.Configuration{
		Root: root,
		Rules: map[string]settings.RuleSetting{
			settingsGuardName:   on,
			settingsAskerName:   on,
			settingsSweeperName: on,
		},
	}
	if heldOff {
		configuration.Overrides = []settings.Override{{
			Files: []string{settingsHeldPattern},
			Rules: map[string]settings.RuleSetting{settingsGuardName: {Severity: settings.SeverityOff}},
		}}
	}
	return configuration
}

// ruleSettingsGraph builds the project's graph under the configuration, with the three rules registered.
func ruleSettingsGraph(test *testing.T, root string, configuration *settings.Configuration) *program.Graph {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	graph.LintConfiguration = configuration
	graph.RegisteredRuleNames = []string{settingsGuardName, settingsAskerName, settingsSweeperName}
	return graph
}

// answersByFile is what each asking rule reported on each file, as `file rule=answer`, sorted.
func answersByFile(result program.Result) []string {
	answers := []string{}
	for _, diagnostic := range result.Diagnostics {
		answers = append(answers, filepath.Base(diagnostic.SourceFile.FileName().AsString())+" "+
			diagnostic.RuleName+"="+diagnostic.Message.Id)
	}
	sort.Strings(answers)
	return answers
}

// RuleOnFor answers from the file's own settings, its overrides included: the guard is on for open.ts and off for
// held.ts, where an override turns it off. RuleOnEverywhere answers off on both, since one linted file has the guard
// off. Without the override, both answer on everywhere.
func TestARuleAsksWhetherAnotherIsOnForItsFile(test *testing.T) {
	test.Parallel()
	root := ruleSettingsProject(test)
	rules := ruleSettingsRules(test, settingsGuardName)
	for _, row := range []struct {
		name    string
		heldOff bool
		want    []string
	}{
		{
			name:    "the guard on for every file",
			heldOff: false,
			want: []string{
				"held.ts " + settingsSweeperName + "=" + settingsGuardOnId,
				"held.ts " + settingsAskerName + "=" + settingsGuardOnId,
				"open.ts " + settingsSweeperName + "=" + settingsGuardOnId,
				"open.ts " + settingsAskerName + "=" + settingsGuardOnId,
			},
		},
		{
			name:    "the guard off for held.ts by an override",
			heldOff: true,
			want: []string{
				"held.ts " + settingsSweeperName + "=" + settingsGuardOffId,
				"held.ts " + settingsAskerName + "=" + settingsGuardOffId,
				"open.ts " + settingsSweeperName + "=" + settingsGuardOffId,
				"open.ts " + settingsAskerName + "=" + settingsGuardOnId,
			},
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			graph := ruleSettingsGraph(test, root, ruleSettingsConfiguration(root, row.heldOff))
			result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules)
			if walkError != nil {
				test.Fatal(walkError)
			}
			if got := answersByFile(result); !reflect.DeepEqual(got, row.want) {
				test.Errorf("the asking rules were told\n%s\nwant\n%s", strings.Join(got, "\n"),
					strings.Join(row.want, "\n"))
			}
		})
	}
}

// RuleOnEverywhere answers from every file the program lints, never from the files a run walks: a walk of open.ts
// alone, where the guard is on, is still told the guard is off somewhere, and RulesOffSomewhere, what the findings
// cache's key holds of it, names the guard. A file an ignore pattern excludes is not linted, so ignoring held/ leaves
// the guard on everywhere.
func TestRuleOnEverywhereReadsEveryLintedFileNotTheWalkedOnes(test *testing.T) {
	test.Parallel()
	root := ruleSettingsProject(test)
	rules := ruleSettingsRules(test, settingsGuardName)

	graph := ruleSettingsGraph(test, root, ruleSettingsConfiguration(root, true))
	walked := graph.ProjectFiles()[:0:0]
	for _, sourceFile := range graph.ProjectFiles() {
		if filepath.Base(sourceFile.FileName().AsString()) == "open.ts" {
			walked = append(walked, sourceFile)
		}
	}
	if len(walked) != 1 {
		test.Fatalf("found %d open.ts in the program, want 1", len(walked))
	}
	result, walkError := graph.Walk(context.Background(), walked, rules)
	if walkError != nil {
		test.Fatal(walkError)
	}
	want := []string{
		"open.ts " + settingsSweeperName + "=" + settingsGuardOffId,
		"open.ts " + settingsAskerName + "=" + settingsGuardOnId,
	}
	if got := answersByFile(result); !reflect.DeepEqual(got, want) {
		test.Errorf("a walk of open.ts alone was told\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// The override was built by hand, so it names no file it was written in, and no nested repository decides.
	wantOff := strings.Join([]string{strconv.Quote(settingsGuardName), `"held/held.ts"`, `""`,
		`[` + strconv.Quote(settingsHeldPattern) + `]`, `""`}, "\t")
	if off := graph.RulesOffSomewhere(); !reflect.DeepEqual(off, []string{wantOff}) {
		test.Errorf("RulesOffSomewhere is %q, want the guard alone, with the file it is off for and the override's "+
			"patterns", off)
	}

	ignoring := ruleSettingsConfiguration(root, true)
	ignoring.IgnorePatterns = []string{settingsHeldPattern}
	ignored := ruleSettingsGraph(test, root, ignoring)
	result, walkError = ignored.Walk(context.Background(), ignored.ProjectFiles(), rules)
	if walkError != nil {
		test.Fatal(walkError)
	}
	want = []string{
		"open.ts " + settingsSweeperName + "=" + settingsGuardOnId,
		"open.ts " + settingsAskerName + "=" + settingsGuardOnId,
	}
	if got := answersByFile(result); !reflect.DeepEqual(got, want) {
		test.Errorf("with held/ ignored the asking rules were told\n%s\nwant\n%s", strings.Join(got, "\n"),
			strings.Join(want, "\n"))
	}
	if off := ignored.RulesOffSomewhere(); len(off) != 0 {
		test.Errorf("with held/ ignored RulesOffSomewhere is %v, want none", off)
	}
}

// A graph handed RuleSettingsFrom answers RuleOffSomewhere and RuleOnEverywhere from that graph's files, never its
// own: a program of open.ts alone, as a runtime's holding only what its roots reach, is told the guard is off
// somewhere, as the whole project's program is, since held.ts has it off, and its RulesOffSomewhere and
// WithdrawnTrusts are the whole program's. Without it, it reads the guard as on everywhere (#zbed9xx).
func TestAGraphAnswersRuleOffSomewhereFromTheGraphItIsHanded(test *testing.T) {
	test.Parallel()
	root := ruleSettingsProject(test)
	if writeError := os.WriteFile(filepath.Join(root, "open.json"), []byte(
		`{"compilerOptions":{"target":"ES2022","module":"esnext","moduleResolution":"bundler",`+
			`"strict":true,"noEmit":true},"files":["open.ts"]}`,
	), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	rules := ruleSettingsRules(test, settingsGuardName)
	configuration := ruleSettingsConfiguration(root, true)
	whole := ruleSettingsGraph(test, root, configuration)
	open, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "open.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	open.LintConfiguration = configuration
	open.RegisteredRuleNames = whole.RegisteredRuleNames
	if len(open.ProjectFiles()) != 1 {
		test.Fatalf("the open.ts program holds %d project files, want 1", len(open.ProjectFiles()))
	}
	walk := func(graph *program.Graph) []string {
		test.Helper()
		result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules)
		if walkError != nil {
			test.Fatal(walkError)
		}
		return answersByFile(result)
	}
	if got := walk(open); !slices.Contains(got, "open.ts "+settingsSweeperName+"="+settingsGuardOnId) {
		test.Fatalf("on its own, the open.ts program was told %q, want the guard on everywhere, so this proves "+
			"nothing", got)
	}

	handed, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "open.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	handed.LintConfiguration = configuration
	handed.RegisteredRuleNames = whole.RegisteredRuleNames
	handed.RuleSettingsFrom = whole
	if got := walk(handed); !slices.Contains(got, "open.ts "+settingsSweeperName+"="+settingsGuardOffId) {
		test.Errorf("handed the whole program, the open.ts program was told %q, want the guard off somewhere", got)
	}
	if got, want := handed.RulesOffSomewhere(), whole.RulesOffSomewhere(); !reflect.DeepEqual(got, want) {
		test.Errorf("RulesOffSomewhere is %q, want the whole program's %q", got, want)
	}
}

// A rule asking about a name the registry does not hold fails closed: under a test binary it panics, and the walk
// names the panic as the asking rule's crash, so a misspelled guard fails its rule's fixtures rather than reading as
// a guard that is never on.
func TestAskingAboutAnUnregisteredRuleCrashesTheAskingRule(test *testing.T) {
	test.Parallel()
	root := ruleSettingsProject(test)
	graph := ruleSettingsGraph(test, root, ruleSettingsConfiguration(root, false))
	result, walkError := graph.Walk(
		context.Background(),
		graph.ProjectFiles(),
		ruleSettingsRules(test, settingsUnknownGuard),
	)
	if walkError != nil {
		test.Fatal(walkError)
	}
	crashed := map[string]int{}
	for _, crash := range result.Coverage.RulesCrashed {
		if !strings.Contains(crash.Cause.Error(), settingsUnknownGuard) {
			test.Errorf("%s crashed on %s for another reason: %v", crash.RuleName, crash.FileName, crash.Cause)
		}
		crashed[crash.RuleName]++
	}
	if want := map[string]int{settingsAskerName: 2, settingsSweeperName: 2}; !reflect.DeepEqual(crashed, want) {
		test.Errorf("crashes by rule %v, want %v", crashed, want)
	}
	if len(result.Diagnostics) != 0 {
		test.Errorf("an unregistered guard answered: %v", answersByFile(result))
	}
}

// A crash while the settings of the program's files are read is named as the asking rule's, and the next rule to ask
// is told of every file, rather than of the ones read before it or of none, which would read as a guard on everywhere
// (#hx41vaa). The crash comes from resolving held.ts, whose nested repository has no configuration, so it is met first
// by the goroutines that resolve every file ahead of the read and must be met again by the read itself: one dropped
// there and answered from something kept would leave the rule unnamed. The walk is of open.ts alone, since resolving a
// walked file's own settings is the walk's crash and no rule's.
func TestACrashReadingTheLintedFilesIsTheAskingRulesAndTheNextAskReadsThemAll(test *testing.T) {
	test.Parallel()
	root := ruleSettingsProject(test)
	rules := ruleSettingsRules(test, settingsGuardName)
	graph := ruleSettingsGraph(test, root, ruleSettingsConfiguration(root, false))
	held := settings.NestedRepository{Directory: filepath.Join(root, "held")}
	graph.LintConfiguration.AttachNested([]settings.NestedRepository{held})
	walked := graph.ProjectFiles()[:0:0]
	for _, sourceFile := range graph.ProjectFiles() {
		if filepath.Base(sourceFile.FileName().AsString()) == "open.ts" {
			walked = append(walked, sourceFile)
		}
	}
	crashing, walkError := graph.Walk(context.Background(), walked, rules)
	if walkError != nil {
		test.Fatal(walkError)
	}
	crashed := []string{}
	for _, crash := range crashing.Coverage.RulesCrashed {
		crashed = append(crashed, filepath.Base(crash.FileName)+" "+crash.RuleName)
	}
	if want := []string{"open.ts " + settingsSweeperName}; !slices.Equal(crashed, want) {
		test.Fatalf("the rules named as crashed are %v, want %v, the one that asked about every file", crashed, want)
	}

	held.Configuration = ruleSettingsConfiguration(held.Directory, false)
	held.Configuration.Rules[settingsGuardName] = settings.RuleSetting{Severity: settings.SeverityOff}
	graph.LintConfiguration.AttachNested([]settings.NestedRepository{held})
	repaired, walkError := graph.Walk(context.Background(), walked, rules)
	if walkError != nil {
		test.Fatal(walkError)
	}
	want := []string{
		"open.ts " + settingsSweeperName + "=" + settingsGuardOffId,
		"open.ts " + settingsAskerName + "=" + settingsGuardOnId,
	}
	if got := answersByFile(repaired); !reflect.DeepEqual(got, want) {
		test.Errorf("after a read that crashed, the asking rules were told\n%s\nwant\n%s", strings.Join(got, "\n"),
			strings.Join(want, "\n"))
	}
}

// The findings cache's key is what carries another rule's settings into a cached verdict. The guard is on everywhere
// in the recorded run, and an override then turns it off for held.ts. The guard is type-aware and the asking rule is
// not, so held.ts's entry lists the asking rule unchanged and a lookup under the recorded key replays its stale
// answer: the control, which shows an entry's own rule list cannot carry it. Under a key that moved with the
// settings, as findingsCacheKey's does with every settings file's bytes, the warm walk tells the asking rule the
// guard is off for held.ts and reports what a walk with no cache reports.
func TestAMovedKeyReRunsARuleWhoseGuardWasTurnedOff(test *testing.T) {
	test.Parallel()
	root := ruleSettingsProject(test)
	rules := ruleSettingsRules(test, settingsGuardName)
	recordedKey := program.HashRuleSet([]string{"settings before"})
	movedKey := program.HashRuleSet([]string{"settings after"})

	before := ruleSettingsGraph(test, root, ruleSettingsConfiguration(root, false))
	recording := program.NewFindingsReuse(recordedKey, nil, program.PathAnchor{})
	before.FindingsReuse = recording
	if _, walkError := before.Walk(context.Background(), before.ProjectFiles(), rules); walkError != nil {
		test.Fatal(walkError)
	}
	recorded := recording.Recorded()
	if len(recorded.Entries) != 2 {
		test.Fatalf("recorded %d entries, want both files, so the replays below prove nothing", len(recorded.Entries))
	}

	walkAfter := func(key [sha256.Size]byte, previous *program.LintCache) program.Result {
		test.Helper()
		graph := ruleSettingsGraph(test, root, ruleSettingsConfiguration(root, true))
		if previous != nil {
			graph.FindingsReuse = program.NewFindingsReuse(key, previous, program.PathAnchor{})
		}
		result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules)
		if walkError != nil {
			test.Fatal(walkError)
		}
		return result
	}
	cold := walkAfter(movedKey, nil)
	heldOff := "held.ts " + settingsAskerName + "=" + settingsGuardOffId
	if !slices.Contains(answersByFile(cold), heldOff) {
		test.Fatalf("a cold walk after the override was not told the guard is off for held.ts: %v", answersByFile(cold))
	}

	stale := walkAfter(recordedKey, recorded)
	if stale.FilesReplayed == 0 || slices.Contains(answersByFile(stale), heldOff) {
		test.Fatalf(
			"under the recorded key the asking rule was not replayed stale (%d files replayed, told %v), so an "+
				"entry's rule list carries the guard after all and this test pins the wrong thing",
			stale.FilesReplayed,
			answersByFile(stale),
		)
	}

	warm := walkAfter(movedKey, recorded)
	if !reflect.DeepEqual(answersByFile(warm), answersByFile(cold)) {
		test.Errorf("under a moved key the warm walk was told\n%s\nand a cold one\n%s",
			strings.Join(answersByFile(warm), "\n"), strings.Join(answersByFile(cold), "\n"))
	}
	if warm.FilesReplayed != 0 {
		test.Errorf("under a moved key %d files were replayed, want none", warm.FilesReplayed)
	}
}
