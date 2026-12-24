package program_test

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A rule whose trust a guard withdraws says where the guard is off or only warns (#pcdwwnr, #pkjhz78): the first
// linted file in path order that has its weakest severity, and the override that gives it that there. The program
// lists late.ts first, since tsconfig's `files` names it before `include` finds the rest, so the order is the paths'
// and not the program's.

// rulePlaceProject is a project whose program lists late/late.ts before early/early.ts.
func rulePlaceProject(test *testing.T) string {
	test.Helper()
	return writeProject(test, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"target":"ES2022","module":"esnext","moduleResolution":"bundler",` +
			`"strict":true,"noEmit":true},"files":["late/late.ts"],"include":["**/*.ts"]}`,
		"late/late.ts":   "export const late = 1;\n",
		"early/early.ts": "export const early = 1;\n",
		"open.ts":        "export const open = 1;\n",
	})
}

// ruleTrustingName is ruleTrusting's name, which an override sets it by.
const ruleTrustingName = "test-trusts-the-guard"

// rulePlaceTrusts is what ruleTrusting says while the guard is as severe everywhere as it is in the file.
const rulePlaceTrusts = "as severe everywhere"

// ruleTrusting reports at the top of each file what the settings do to the guard and where, as its message, and
// declares the guard.
var ruleTrusting = rule.Rule[rule.NoOptions]{
	Name:       ruleTrustingName,
	NoListener: rule.NoListenerAnswersInRun,
	Guards:     []string{settingsGuardName},
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		said := rulePlaceTrusts
		if weakened, isLess := ruleContext.RuleLessSevereSomewhere(settingsGuardName); isLess {
			said = weakened.Said("it")
		}
		ruleContext.ReportRange(core.NewTextRange(0, 0), rule.Message{Id: "Where", Description: said})
		return nil
	},
}

// rulePlaceOverride is one override of rulePlaceGraph's: ruleName at severity for the files pattern matches.
type rulePlaceOverride struct {
	pattern  string
	ruleName string
	severity settings.Severity
}

// guardOffIn is an override turning the guard off for the files pattern matches.
func guardOffIn(pattern string) rulePlaceOverride {
	return rulePlaceOverride{pattern: pattern, ruleName: settingsGuardName, severity: settings.SeverityOff}
}

// guardWarnsIn is an override having the guard only warn for the files pattern matches.
func guardWarnsIn(pattern string) rulePlaceOverride {
	return rulePlaceOverride{pattern: pattern, ruleName: settingsGuardName, severity: settings.SeverityWarn}
}

// askerWarnsIn is an override having the trusting rule only warn for the files pattern matches.
func askerWarnsIn(pattern string) rulePlaceOverride {
	return rulePlaceOverride{pattern: pattern, ruleName: ruleTrustingName, severity: settings.SeverityWarn}
}

// rulePlaceGraph builds the project under a configuration with the guard and the trusting rule at an error, and
// overrides, in that order.
func rulePlaceGraph(test *testing.T, root string, overrides ...rulePlaceOverride) *program.Graph {
	test.Helper()
	on := settings.RuleSetting{Severity: settings.SeverityError}
	configuration := &settings.Configuration{
		Root:  root,
		Rules: map[string]settings.RuleSetting{settingsGuardName: on, ruleTrusting.Name: on},
	}
	for _, override := range overrides {
		configuration.Overrides = append(configuration.Overrides, settings.Override{
			Files: []string{override.pattern},
			Rules: map[string]settings.RuleSetting{override.ruleName: {Severity: override.severity}},
			File:  filepath.Join(root, "Cohere.ts"),
		})
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	graph.LintConfiguration = configuration
	graph.RegisteredRuleNames = []string{settingsGuardName, ruleTrusting.Name}
	graph.RegisteredGuards = map[string][]string{ruleTrusting.Name: ruleTrusting.Guards}
	return graph
}

// rulePlaceSaid walks graph's every file and returns what the trusting rule said on each, by the file's base name.
func rulePlaceSaid(test *testing.T, graph *program.Graph, entries []rule.Entry) map[string]string {
	test.Helper()
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), entries)
	if walkError != nil {
		test.Fatal(walkError)
	}
	said := map[string]string{}
	for _, diagnostic := range result.Diagnostics {
		said[filepath.Base(diagnostic.SourceFile.FileName().AsString())] = diagnostic.Message.Description
	}
	return said
}

// TestAGuardsWeakestSeverityIsComparedWithTheAskersInItsFile: the guard's weakest severity over every linted file, off
// before a warning and then the first by path, is held against the trusting rule's own in the file being judged, never
// file by file (#pkjhz78). So a guard that warns in early.ts, where the trusting rule warns too, still withdraws the
// trust in late.ts, where the rule is an error. WithdrawnTrusts lists the guard whenever some file is told of it.
func TestAGuardsWeakestSeverityIsComparedWithTheAskersInItsFile(test *testing.T) {
	test.Parallel()
	root := rulePlaceProject(test)
	entries := rule_testing.EntriesOf(test, ruleTrusting)
	const earlyWarns = "only warn with it for `early/early.ts` by the override for `early/**` in `Cohere.ts`"
	const lateOff = "turn it off for `late/late.ts` by the override for `late/**` in `Cohere.ts`"
	for name, fixture := range map[string]struct {
		overrides []rulePlaceOverride
		early     string
		late      string
		open      string
		withdrawn string
	}{
		"every rule at an error": {
			early: rulePlaceTrusts, late: rulePlaceTrusts, open: rulePlaceTrusts,
		},
		"the guard warns in two files": {
			overrides: []rulePlaceOverride{guardWarnsIn("late/**"), guardWarnsIn("early/**")},
			early:     earlyWarns, late: earlyWarns, open: earlyWarns, withdrawn: earlyWarns,
		},
		"the guard warns in the first file and is off in a later one": {
			overrides: []rulePlaceOverride{guardWarnsIn("early/**"), guardOffIn("late/**")},
			early:     lateOff, late: lateOff, open: lateOff, withdrawn: lateOff,
		},
		"both warn in one file": {
			overrides: []rulePlaceOverride{guardWarnsIn("early/**"), askerWarnsIn("early/**")},
			early:     rulePlaceTrusts, late: earlyWarns, open: earlyWarns, withdrawn: earlyWarns,
		},
		"the guard warns in one file and the trusting rule in another": {
			overrides: []rulePlaceOverride{guardWarnsIn("early/**"), askerWarnsIn("late/**")},
			early:     earlyWarns, late: rulePlaceTrusts, open: earlyWarns, withdrawn: earlyWarns,
		},
		"the guard warns in one file and the trusting rule in every one": {
			overrides: []rulePlaceOverride{guardWarnsIn("early/**"), askerWarnsIn("**")},
			early:     rulePlaceTrusts, late: rulePlaceTrusts, open: rulePlaceTrusts,
		},
		"the guard is off in one file and the trusting rule warns in every one": {
			overrides: []rulePlaceOverride{guardOffIn("late/**"), askerWarnsIn("**")},
			early:     lateOff, late: lateOff, open: lateOff, withdrawn: lateOff,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			graph := rulePlaceGraph(test, root, fixture.overrides...)
			want := map[string]string{"early.ts": fixture.early, "late.ts": fixture.late, "open.ts": fixture.open}
			if said := rulePlaceSaid(test, graph, entries); !reflect.DeepEqual(said, want) {
				test.Errorf("the trusting rule was told %q, want %q", said, want)
			}
			withdrawn := ""
			for _, trust := range graph.WithdrawnTrusts(entries) {
				withdrawn += trust.Weakened.Said("it")
			}
			if withdrawn != fixture.withdrawn {
				test.Errorf("WithdrawnTrusts names %q, want %q", withdrawn, fixture.withdrawn)
			}
		})
	}
}

// TestAGuardOffSomewhereIsNeverAsSevere: a rule the settings have off can still run, to measure Adamic readiness, and
// it trusts a guard that is off no more than an error does, though neither is less severe than the other.
func TestAGuardOffSomewhereIsNeverAsSevere(test *testing.T) {
	test.Parallel()
	root := rulePlaceProject(test)
	graph := rulePlaceGraph(test, root, guardOffIn("late/**"),
		rulePlaceOverride{pattern: "**", ruleName: ruleTrustingName, severity: settings.SeverityOff})
	resolution := graph.LintConfiguration.Resolve(filepath.Join(root, "open.ts"))
	weakened, isLess := graph.RuleSettingsFor(resolution).RuleLessSevereSomewhere(settingsGuardName, ruleTrustingName)
	if !isLess || weakened.Warns || weakened.File != "late/late.ts" {
		test.Errorf("a rule that is off was told %+v, less severe: %t, want the guard off for late/late.ts", weakened,
			isLess)
	}
}

// TestTheKeyHoldsAWarningOnlyForAGuard:RulesWeakenedSomewhere has a line for a guard that warns in one file, and for
// any rule that is off in one. One no rule asks about that only warns has none, or raising its warning to an error
// would judge every file again for nothing (#pkjhz78).
func TestTheKeyHoldsAWarningOnlyForAGuard(test *testing.T) {
	test.Parallel()
	root := rulePlaceProject(test)
	line := func(name string, severity string, file string, pattern string) string {
		return `"` + name + `"` + "\t" + `"` + severity + `"` + "\t" + `"` + file + `"` + "\t" + `"Cohere.ts"` + "\t" +
			`["` + pattern + `"]` + "\t" + `""`
	}
	for name, fixture := range map[string]struct {
		override rulePlaceOverride
		want     []string
	}{
		"the guard warns": {
			guardWarnsIn("early/**"), []string{line(settingsGuardName, "warn", "early/early.ts", "early/**")},
		},
		"the guard is off": {
			guardOffIn("late/**"), []string{line(settingsGuardName, "off", "late/late.ts", "late/**")},
		},
		"a rule no rule asks about warns": {askerWarnsIn("early/**"), []string{}},
		"a rule no rule asks about is off": {
			rulePlaceOverride{pattern: "early/**", ruleName: ruleTrustingName, severity: settings.SeverityOff},
			[]string{line(ruleTrustingName, "off", "early/early.ts", "early/**")},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			graph := rulePlaceGraph(test, root, fixture.override)
			if weakened := graph.RulesWeakenedSomewhere(); !reflect.DeepEqual(weakened, fixture.want) {
				test.Errorf("RulesWeakenedSomewhere is %q, want %q", weakened, fixture.want)
			}
		})
	}
}

// TestRuleLessSevereSomewhereNamesTheFirstFileInPathOrder: the guard off in two files names early/early.ts, the first
// by path though the program lists late.ts first, with the override that turns it off there. Every file the rule runs
// on is told the same place, and WithdrawnTrusts, what `--verbose` lists, names it once for the trusting rule.
func TestRuleLessSevereSomewhereNamesTheFirstFileInPathOrder(test *testing.T) {
	test.Parallel()
	root := rulePlaceProject(test)
	graph := rulePlaceGraph(test, root, guardOffIn("late/**"), guardOffIn("early/**"))
	if first := filepath.ToSlash(graph.ProjectFiles()[0].FileName().AsString()); filepath.Base(first) != "late.ts" {
		test.Fatalf("the program lists %s first, not late.ts, so path order and program order agree and this "+
			"proves nothing", first)
	}
	entries := rule_testing.EntriesOf(test, ruleTrusting)
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), entries)
	if walkError != nil {
		test.Fatal(walkError)
	}
	want := "turn it off for `early/early.ts` by the override for `early/**` in `Cohere.ts`"
	if len(result.Diagnostics) != 3 {
		test.Fatalf("the rule reported %d times, want once on each of the 3 files", len(result.Diagnostics))
	}
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Message.Description != want {
			test.Errorf("%s was told the settings %s, want %s",
				filepath.Base(diagnostic.SourceFile.FileName().AsString()), diagnostic.Message.Description, want)
		}
	}
	wantWithdrawn := []program.WithdrawnTrust{{
		Rule:  ruleTrusting.Name,
		Guard: settingsGuardName,
		Weakened: rule.RuleWeakened{
			File: "early/early.ts", OverrideFiles: []string{"early/**"}, OverrideIn: "Cohere.ts",
		},
	}}
	if withdrawn := graph.WithdrawnTrusts(entries); !reflect.DeepEqual(withdrawn, wantWithdrawn) {
		test.Errorf("WithdrawnTrusts is %+v, want %+v", withdrawn, wantWithdrawn)
	}
}

// TestRuleLessSevereSomewhereNamesTheTopLevelSettings: a guard off at the top level and on again for some files has no
// override to name for the first file it is off for, so the top-level settings are named. With the guard on
// everywhere nothing is withdrawn.
func TestRuleLessSevereSomewhereNamesTheTopLevelSettings(test *testing.T) {
	test.Parallel()
	root := rulePlaceProject(test)
	entries := rule_testing.EntriesOf(test, ruleTrusting)

	topOff := rulePlaceGraph(test, root)
	topOff.LintConfiguration.Rules[settingsGuardName] = settings.RuleSetting{Severity: settings.SeverityOff}
	topOff.LintConfiguration.Overrides = []settings.Override{{
		Files: []string{"early/**"},
		Rules: map[string]settings.RuleSetting{settingsGuardName: {Severity: settings.SeverityError}},
		File:  filepath.Join(root, "Cohere.ts"),
	}}
	withdrawn := topOff.WithdrawnTrusts(entries)
	if len(withdrawn) != 1 || withdrawn[0].Weakened.Where() != "`late/late.ts` by the top-level settings" {
		test.Errorf("with the guard off at the top level WithdrawnTrusts is %+v, want late/late.ts by the top-level "+
			"settings", withdrawn)
	}

	if withdrawn := rulePlaceGraph(test, root).WithdrawnTrusts(entries); len(withdrawn) != 0 {
		test.Errorf("with the guard on everywhere WithdrawnTrusts is %+v, want none", withdrawn)
	}
}
