package driver

import (
	"bufio"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// renderLintReport writes a lint report to a string, in the default mode unless the report asks for
// details.
func renderLintReport(report lintReport) string {
	var out strings.Builder
	stream := bufio.NewWriter(&out)
	writeLintReport(testInvocation, stream, report)
	// Ignored: a stream over a strings.Builder cannot fail to flush, since the builder's writes never do.
	_ = stream.Flush()
	return out.String()
}

// countedLineTerms parses the counted line back into its total and its terms, so a test can check the
// arithmetic the reader is asked to check rather than the struct behind it.
func countedLineTerms(test *testing.T, output string) (int, map[string]int) {
	test.Helper()
	for _, line := range strings.Split(output, "\n") {
		if !strings.HasPrefix(line, "coverage: ") {
			continue
		}
		head, tail, _ := strings.Cut(strings.TrimPrefix(line, "coverage: "), " = ")
		total, parseError := strconv.Atoi(strings.TrimSuffix(head, " rules"))
		if parseError != nil {
			test.Fatalf("the counted line does not start with a rule total: %q", line)
		}
		terms := map[string]int{}
		if tail == "" {
			return total, terms
		}
		for _, term := range strings.Split(tail, " + ") {
			count, label, _ := strings.Cut(term, " ")
			value, parseError := strconv.Atoi(count)
			if parseError != nil {
				test.Fatalf("a term with no count: %q in %q", term, line)
			}
			terms[label] = value
		}
		return total, terms
	}
	test.Fatalf("no counted line in:\n%s", output)
	return 0, nil
}

// The counts add up to the rule total, for every shape a rule's coverage can take.
//
// Every combination of the five per-rule numbers is a rule here, plus rules the config asks for that
// the binary lacks, so a rule whose shape no case of the classifier names would fall out of the sum and
// fail this rather than vanish from the line silently. The arithmetic is read back off the printed
// line, because that line is what a reader checks.
// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
func TestCoverageCountsAddUpToTheRuleTotal(test *testing.T) {
	restorePackageStateAfter(test)
	rules := []rule.Entry{}
	coverage := program.Coverage{
		RulesOffered:      map[string]int{},
		RulesListening:    map[string]int{},
		RulesReporting:    map[string]int{},
		RulesScopedOff:    map[string]int{},
		RulesUnconfigured: map[string]int{},
	}
	for shape := range 32 {
		name := fmt.Sprintf("rule-%02d", shape)
		rules = append(rules, rule_testing.EntryOf(test, rule.Rule[rule.NoOptions]{Name: name}))
		for bit, counts := range []map[string]int{
			coverage.RulesReporting, coverage.RulesListening, coverage.RulesOffered,
			coverage.RulesScopedOff, coverage.RulesUnconfigured,
		} {
			if shape&(1<<bit) != 0 {
				counts[name] = 7 + bit
			}
		}
	}
	lintConfiguration := &settings.Configuration{Rules: map[string]settings.RuleSetting{
		"rule-00":         {Severity: settings.SeverityError},
		"unported-one":    {Severity: settings.SeverityError},
		"plugin/unported": {Severity: settings.SeverityWarn},
		"unported-off":    {Severity: settings.SeverityOff},
	}}

	summary := classifyTypeScriptCoverage(rules, coverage, lintConfiguration)
	if summary.total() != len(rules)+2 {
		test.Fatalf(
			"the summary accounts for %d rules, want %d registered plus 2 not ported",
			summary.total(),
			len(rules),
		)
	}
	sum := 0
	for _, entry := range summary.Entries {
		if _, known := coverageCategoryTerms[entry.Category]; !known {
			test.Fatalf(
				"rule %s landed in category %q, which the counted line has no term for",
				entry.Name,
				entry.Category,
			)
		}
	}
	for _, category := range coverageCategoryOrder {
		sum += summary.count(category)
	}
	if sum != summary.total() {
		test.Fatalf("the categories sum to %d and the total is %d", sum, summary.total())
	}

	output := renderLintReport(
		lintReport{
			Result:            program.Result{Coverage: coverage},
			Rules:             rules,
			LintConfiguration: lintConfiguration,
			WalkCost:          "in 1s",
		},
	)
	total, terms := countedLineTerms(test, output)
	printedSum := 0
	for _, value := range terms {
		printedSum += value
	}
	if total != len(rules)+2 || printedSum != total {
		test.Fatalf(
			"the counted line says %d rules and its terms sum to %d, want %d both:\n%s",
			total,
			printedSum,
			len(rules)+2,
			output,
		)
	}

	// The Swift record's parts add up to its whole the same way.
	swift, classifyContractCoverageError := classifyContractCoverage(&contractLintRecord{
		RulesRun: 9, RulesWatchedAndQuiet: 3, RulesSilent: []string{"a", "b", "c"},
		RulesNotConfigured: []string{"a"}, RulesScopedOff: map[string]int{"b": 2, "quiet-but-partly-off": 1},
	}, swiftLanguage)
	if classifyContractCoverageError != nil {
		test.Fatal(classifyContractCoverageError)
	}
	if swift.total() != 9 || swift.count(coverageFoundSomething) != 3 {
		test.Fatalf(
			"the Swift summary accounts for %d rules with %d found something, want 9 and 3",
			swift.total(),
			swift.count(coverageFoundSomething),
		)
	}
}

// A Swift record whose parts add up to more than its whole is refused rather than printed, because the
// counted line would state arithmetic nobody can vouch for.
func TestSwiftCoverageRefusesPartsLargerThanTheWhole(test *testing.T) {
	test.Parallel()
	_, classifyContractCoverageError := classifyContractCoverage(
		&contractLintRecord{RulesRun: 2, RulesWatchedAndQuiet: 2, RulesSilent: []string{"a"}},
		swiftLanguage,
	)
	if classifyContractCoverageError == nil ||
		!strings.Contains(classifyContractCoverageError.Error(), "more than that") {
		test.Fatalf("a record counting 3 rules among 2 was accepted: %v", classifyContractCoverageError)
	}
}

// The coverage categories distinguish a rule nobody wired from a rule that was offered files and
// registered nothing.
//
// Both states produce zero findings and both used to print "listened to no files", so a passing rule
// read exactly like a dead one. They are opposite defects: one was handed files and declined them, the
// other was never handed anything. The pair was once separable only because a second line about missing
// config happened to print for one of them, which is why this asserts the categories themselves.
// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
func TestCoverageSeparatesUnwiredFromOfferedAndSilent(test *testing.T) {
	restorePackageStateAfter(test)
	rules := rule_testing.EntriesOf(test, []rule.Rule[rule.NoOptions]{
		{Name: "satisfied-rule", NoListener: rule.NoListenerDeclinesIrrelevantFiles},
		{Name: "unwired-rule"},
	}...)
	coverage := program.Coverage{
		RulesOffered:   map[string]int{"satisfied-rule": 3407},
		RulesListening: map[string]int{},
	}

	output := renderLintReport(
		lintReport{Result: program.Result{Coverage: coverage}, Rules: rules, WalkCost: "in 1s", Details: true},
	)
	requireLines(test, output,
		"coverage: 2 rules = 1 registered no listener + 1 offered no files\n",
		"  registered no listener (1): offered files and registered no listener on any",
		"    satisfied-rule (offered 3407 files, declines files it is not about)\n",
		"  offered no files (1): nothing wired it",
		"    unwired-rule\n",
	)
}

// A rule that ran is counted on the default line and not named there.
//
// Naming every rule that ran and found nothing is the wall this replaced: 370 of them on ahra, which
// buried the lines a reader must act on. The count is the honest summary, and the names are one flag
// away.
// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
func TestARuleThatRanIsCountedAndNotNamedByDefault(test *testing.T) {
	restorePackageStateAfter(test)
	rules := rule_testing.EntriesOf(test, []rule.Rule[rule.NoOptions]{
		{Name: "quiet-rule"},
		{Name: "working-rule"},
		{Name: "eager-rule", NoListener: rule.NoListenerAnswersInRun},
		{Name: "unconfigured-rule"},
	}...)
	coverage := program.Coverage{
		RulesOffered:      map[string]int{"quiet-rule": 3407, "working-rule": 3407, "eager-rule": 3407},
		RulesListening:    map[string]int{"quiet-rule": 3407, "working-rule": 412},
		RulesReporting:    map[string]int{"working-rule": 7},
		RulesUnconfigured: map[string]int{"unconfigured-rule": 3407},
	}

	output := renderLintReport(lintReport{Result: program.Result{Coverage: coverage}, Rules: rules, WalkCost: "in 1s"})
	requireLines(test, output,
		"coverage: 4 rules = 1 found something + 1 ran and found nothing + 1 registered no listener + 1 nobody has configured\n",
		"details: cohere --coverage",
	)
	forbidLines(test, output, "quiet-rule", "working-rule", "eager-rule", "unconfigured-rule", "coverage details")
}

// Under --coverage every rule is named exactly once, and no rule appears in two categories.
//
// The duplicates this replaced were per-rule: a rule nobody configured printed as "offered no files"
// and again as "not in the config", and a rule the config turned off printed as "offered no files" and
// again as "scoped off". The shapes here are the ones that used to print twice, plus the partial ones
// whose second fact now rides beside the name.
// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
func TestCoverageDetailsNameEachRuleOnce(test *testing.T) {
	restorePackageStateAfter(test)
	rules := rule_testing.EntriesOf(test, []rule.Rule[rule.NoOptions]{
		{Name: "off-everywhere"},
		{Name: "nobody-configured"},
		{Name: "partly-off"},
		{Name: "override-only"},
		{Name: "off-and-unconfigured"},
		{Name: "quiet"},
		{Name: "eager", NoListener: rule.NoListenerAnswersInRun},
	}...)
	coverage := program.Coverage{
		RulesOffered:   map[string]int{"partly-off": 3779, "override-only": 40, "quiet": 3785, "eager": 3785},
		RulesListening: map[string]int{"partly-off": 3779, "override-only": 40, "quiet": 3785},
		RulesReporting: map[string]int{"override-only": 2},
		RulesScopedOff: map[string]int{"off-everywhere": 3785, "partly-off": 6, "off-and-unconfigured": 3000},
		RulesUnconfigured: map[string]int{
			"nobody-configured":    3785,
			"override-only":        3745,
			"off-and-unconfigured": 785,
		},
	}
	lintConfiguration := &settings.Configuration{
		Rules: map[string]settings.RuleSetting{"not-ported": {Severity: settings.SeverityError}},
	}

	output := renderLintReport(lintReport{
		Result:            program.Result{Coverage: coverage},
		Rules:             rules,
		LintConfiguration: lintConfiguration,
		WalkCost:          "in 1s",
		Details:           true,
	})
	lines := strings.Split(output, "\n")
	for _, name := range []string{
		"off-everywhere",
		"nobody-configured",
		"partly-off",
		"override-only",
		"off-and-unconfigured",
		"quiet",
		"eager",
		"not-ported",
	} {
		named := 0
		for _, line := range lines {
			if line == "    "+name || strings.HasPrefix(line, "    "+name+" (") {
				named++
			}
		}
		if named != 1 {
			test.Errorf("rule %s is named on %d lines under --coverage, want exactly 1:\n%s", name, named, output)
		}
	}
	requireLines(test, output,
		"    partly-off (ran on 3779 of 3785 files, off by the config on 6)\n",
		"    override-only (2 findings, not in the config for 3745 files)\n",
		"    off-and-unconfigured (3000 files, not in the config for 785 more)\n",
	)
	// The pointer is for the default mode; with details it would point at itself.
	forbidLines(test, output, "details: cohere --coverage")
}

// A rule on at the top level and off by an override for most files is counted apart from a rule that
// ran everywhere, and named with where it ran and where it did not.
//
// This is phi_api's shape (#7n4zxrb): core rules on in the base `rules`, an override turning them off
// for `**/*.ts`, and a `.cjs` file still linted. They ran on 12 of 3,242 files and coverage counted
// them with the rules that ran on all of them. The control is a rule that ran on every file, which
// stays where it was; a rule that found something keeps that category and says where it did not run.
// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
func TestARuleOffByAnOverrideForMostFilesIsCountedApart(test *testing.T) {
	restorePackageStateAfter(test)
	rules := rule_testing.EntriesOf(test, []rule.Rule[rule.NoOptions]{
		{Name: "eqeqeq"},
		{Name: "no-var"},
		{Name: "everywhere"},
		{Name: "override-only"},
	}...)
	coverage := program.Coverage{
		RulesOffered:      map[string]int{"eqeqeq": 12, "no-var": 12, "everywhere": 3242, "override-only": 40},
		RulesListening:    map[string]int{"eqeqeq": 12, "no-var": 9, "everywhere": 3242, "override-only": 40},
		RulesReporting:    map[string]int{},
		RulesScopedOff:    map[string]int{"eqeqeq": 3230, "no-var": 3230},
		RulesUnconfigured: map[string]int{"override-only": 3202},
	}

	report := lintReport{Result: program.Result{Coverage: coverage}, Rules: rules, WalkCost: "in 1s"}
	requireLines(test, renderLintReport(report),
		"coverage: 4 rules = 3 ran on part of the tree + 1 ran and found nothing\n",
	)

	report.Details = true
	output := renderLintReport(report)
	requireLines(test, output,
		"  ran on part of the tree (3): ",
		"    eqeqeq (ran on 12 of 3242 files, off by the config on 3230)\n",
		// A rule offered files it declined says so, so the terms still add up to the files it could
		// have run on.
		"    no-var (ran on 9 of 3242 files, declined 3, off by the config on 3230)\n",
		// A rule enabled only inside an override is the same fact with the other reason.
		"    override-only (ran on 40 of 3242 files, not in the config for 3202)\n",
		"  ran and found nothing (1): ",
		"    everywhere\n",
	)
}

// Every category that needs action prints in full on a default run, whatever else moved behind
// --coverage. One subtest per category in the design, so dropping any of them from the default output
// fails by name.
// Not parallel: its subtests render through writeLintReport and the Swift record stream, which set testInvocation's
// summary
func TestActionableCoverageAlwaysPrintsByDefault(test *testing.T) {
	restorePackageStateAfter(test)
	cleanCoverage := func() program.Coverage {
		return program.Coverage{
			RulesOffered:   map[string]int{"quiet-rule": 10},
			RulesListening: map[string]int{"quiet-rule": 10},
		}
	}
	rules := rule_testing.EntriesOf(test, []rule.Rule[rule.NoOptions]{{Name: "quiet-rule"}}...)

	// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
	test.Run("findings", func(test *testing.T) {
		coverage := cleanCoverage()
		coverage.RulesReporting = map[string]int{"quiet-rule": 1}
		output := renderLintReport(lintReport{
			Result: program.Result{
				Diagnostics: []rule.Diagnostic{
					{RuleName: "quiet-rule", Message: rule.Message{Id: "m", Description: "this is wrong"}},
				},
				Coverage: coverage,
			},
			Rules: rules, WalkCost: "in 1s",
		})
		requireLines(test, output, "error quiet-rule: this is wrong\n", "lint: 1 findings", "1 found something")
	})

	// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
	test.Run("crashed files", func(test *testing.T) {
		coverage := cleanCoverage()
		coverage.FilesCrashed = []program.FileCrash{
			{FileName: "/project/Broken.ts", Cause: fmt.Errorf("Node.Text on a kind it does not handle")},
		}
		output := renderLintReport(
			lintReport{Result: program.Result{Coverage: coverage}, Rules: rules, WalkCost: "in 1s"},
		)
		requireLines(test, output,
			"  1 files crashed",
			"  crashed: /project/Broken.ts: cohere crashed on this file (Node.Text on a kind it does not handle). This is a bug in cohere, not in your code: nothing in this file was checked.",
		)
	})

	// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
	test.Run("a rule that could not finish a file", func(test *testing.T) {
		coverage := cleanCoverage()
		coverage.RulesCrashed = []program.RuleCrash{{
			RuleName: "prefer-arrow-callback",
			FileName: "/project/Broken.ts",
			Cause:    fmt.Errorf("interface conversion"),
		}}
		output := renderLintReport(
			lintReport{Result: program.Result{Coverage: coverage}, Rules: rules, WalkCost: "in 1s"},
		)
		requireLines(test, output,
			"  0 files crashed · 1 rule crashes, each costing one rule one file",
			"  crashed: /project/Broken.ts: cohere's rule prefer-arrow-callback crashed on this file (interface conversion). This is a bug in cohere, not in your code: the rule's verdict on this file is missing, and the file's other rules ran.",
		)
	})

	// Not parallel: it drives the Swift record stream through renderRecords, whose acceptors set testInvocation's
	// summary
	test.Run("unreadable files", func(test *testing.T) {
		output, _, renderError := renderRecords(test, contractModeCheck, contractFixture(test, "Unreadable.jsonl"), 1)
		if renderError != nil {
			test.Fatal(renderError)
		}
		requireLines(test, output, "  not checked: /project/Sources/Example/Latin1.swift (could not be read:")
	})

	// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
	test.Run("a rule offered files that registered nothing when it should have", func(test *testing.T) {
		// Three rules with the same numbers: offered 40 files, listened to none, reported nothing. Only
		// the one declaring no reason is dead, and only it prints by default (#j69gvka). Before the
		// declaration every such rule was presumed eager, so the inert one printed nothing.
		coverage := cleanCoverage()
		for _, name := range []string{"inert-rule", "eager-rule", "declining-rule"} {
			coverage.RulesOffered[name] = 40
		}
		silentRules := append(rule_testing.EntriesOf(test, []rule.Rule[rule.NoOptions]{
			{Name: "inert-rule"},
			{Name: "eager-rule", NoListener: rule.NoListenerAnswersInRun},
			{Name: "declining-rule", NoListener: rule.NoListenerDeclinesIrrelevantFiles},
		}...), rules...)
		output := renderLintReport(
			lintReport{Result: program.Result{Coverage: coverage}, Rules: silentRules, WalkCost: "in 1s"},
		)
		requireLines(
			test,
			output,
			"  no listener: rule inert-rule was offered 40 files and registered no listener on any, and it declares no reason it may (answering in Run, or declining files it is not about), so it checked nothing\n",
		)
		forbidLines(test, output, "eager-rule", "declining-rule")

		// And with details each is named once, under its category, with what it declared.
		detailed := renderLintReport(lintReport{
			Result:   program.Result{Coverage: coverage},
			Rules:    silentRules,
			WalkCost: "in 1s",
			Details:  true,
		})
		if strings.Count(detailed, "inert-rule") != 1 {
			test.Errorf(
				"a rule needing action is named %d times under --coverage, want 1:\n%s",
				strings.Count(detailed, "inert-rule"),
				detailed,
			)
		}
		requireLines(test, detailed,
			"    declining-rule (offered 40 files, declines files it is not about)\n",
			"    eager-rule (offered 40 files, answers in Run)\n",
			"    inert-rule (offered 40 files, declares no reason to register none, so it checked nothing)\n",
		)
	})

	// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
	test.Run("suppressions without a reason", func(test *testing.T) {
		coverage := cleanCoverage()
		coverage.Suppressed, coverage.SuppressedWithoutReason = 5, 2
		output := renderLintReport(
			lintReport{Result: program.Result{Coverage: coverage}, Rules: rules, WalkCost: "in 1s"},
		)
		requireLines(test, output, "5 findings suppressed, 2 without a reason")
	})

	// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
	test.Run("disable comments that silenced nothing where their rule ran or is off", func(test *testing.T) {
		coverage := cleanCoverage()
		coverage.UnusedSuppressions, coverage.UnusedSuppressionsForUnrunRules = 16, 13
		output := renderLintReport(
			lintReport{Result: program.Result{Coverage: coverage}, Rules: rules, WalkCost: "in 1s"},
		)
		requireLines(test, output, "3 disable comments silenced nothing where their rule ran or is off")
		// The load-bearing ones are a detail, not an action.
		forbidLines(test, output, "13 unused disable comments")
	})

	// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
	test.Run("dead disable comments are named under --coverage", func(test *testing.T) {
		coverage := cleanCoverage()
		coverage.UnusedSuppressions = 3
		// Out of order, so the listing's sort is under test, and one blanket directive naming no rule.
		coverage.DeadSuppressions = []program.DeadSuppression{
			{File: "/repository/source/Zebra.ts", Line: 4, Rules: []string{"no-console"}},
			{File: "/repository/source/Alpha.ts", Line: 40, Rules: []string{"eqeqeq", "no-var"}},
			{File: "/repository/source/Alpha.ts", Line: 2},
		}
		detailed := renderLintReport(
			lintReport{Result: program.Result{Coverage: coverage}, Rules: rules, WalkCost: "in 1s", Details: true},
		)
		requireLines(test, detailed,
			"  dead disable comments (3): each silenced nothing, and a rule it names ran "+
				"or the config turns off every rule it names\n"+
				"    /repository/source/Alpha.ts:3 every rule\n"+
				"    /repository/source/Alpha.ts:41 eqeqeq, no-var\n"+
				"    /repository/source/Zebra.ts:5 no-console\n",
		)

		// The default report keeps the count and names no site: the sites are a detail.
		output := renderLintReport(
			lintReport{Result: program.Result{Coverage: coverage}, Rules: rules, WalkCost: "in 1s"},
		)
		requireLines(test, output, "3 disable comments silenced nothing where their rule ran or is off")
		forbidLines(test, output, "Alpha.ts", "dead disable comments (")
	})

	// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
	test.Run("parity", func(test *testing.T) {
		lintConfiguration := &settings.Configuration{Rules: map[string]settings.RuleSetting{
			"quiet-rule":    {Severity: settings.SeverityError},
			"not-yet-here":  {Severity: settings.SeverityError},
			"turned-off-be": {Severity: settings.SeverityOff},
		}}
		output := renderLintReport(lintReport{
			Result:            program.Result{Coverage: cleanCoverage()},
			Rules:             rules,
			LintConfiguration: lintConfiguration,
			WalkCost:          "in 1s",
		})
		requireLines(test, output,
			"  parity: 1 of 2 rules the config asks for, so 1 were not checked by anything here\n",
			"1 not ported",
		)
	})

	test.Run("the modified-tree warning", func(test *testing.T) {
		test.Parallel()
		ownInvocation := isolatedInvocation()
		var out strings.Builder
		stream := bufio.NewWriter(&out)
		(&pipelineReport{invocation: ownInvocation}).writeProvenanceWarning(stream, true)
		flushStream(test, stream)
		requireLines(test, out.String(), "this binary was built from a modified tree")
	})

	test.Run("this run did not check everything", func(test *testing.T) {
		test.Parallel()
		ownInvocation := isolatedInvocation()
		for name, report := range map[string]*pipelineReport{
			"a phase cut off": func() *pipelineReport {
				report := &pipelineReport{invocation: ownInvocation}
				report.record(phaseFix, outcomeSkipped, 0, "--no-fix")
				report.record(phaseTypes, outcomeRan, 0, "")
				report.markRemainingNotReached(phaseTypes, "a type diagnostic")
				return report
			}(),
			"a file a rule crashed on": func() *pipelineReport {
				report := &pipelineReport{invocation: ownInvocation, incompleteBeyondPhases: namedGapsSentence}
				report.record(phaseFix, outcomeSkipped, 0, "--no-fix")
				report.record(phaseTypes, outcomeRan, 0, "")
				report.record(phaseLint, outcomeRan, 0, "")
				report.record(phaseUnused, outcomeSkipped, 0, "not requested")
				return report
			}(),
		} {
			var out strings.Builder
			stream := bufio.NewWriter(&out)
			report.Write(stream)
			flushStream(test, stream)
			if !strings.Contains(out.String(), "this run did not check everything") {
				test.Errorf("%s: no warning:\n%s", name, out.String())
			}
		}
	})
}

// A clean run prints the counts and nothing per rule: the shape of the default output, held so a
// later printer that adds a per-rule line to every run has to change this test to do it.
// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
func TestACleanRunPrintsTwoCoverageLines(test *testing.T) {
	restorePackageStateAfter(test)
	rules := rule_testing.EntriesOf(test, []rule.Rule[rule.NoOptions]{
		{Name: "quiet-rule"},
		{Name: "off-rule"},
		{Name: "unconfigured-rule"},
		{Name: "eager-rule", NoListener: rule.NoListenerAnswersInRun},
	}...)
	coverage := program.Coverage{
		RulesOffered:      map[string]int{"quiet-rule": 10, "eager-rule": 10},
		RulesListening:    map[string]int{"quiet-rule": 10},
		RulesScopedOff:    map[string]int{"off-rule": 10},
		RulesUnconfigured: map[string]int{"unconfigured-rule": 10},
		Suppressed:        4,
	}
	output := renderLintReport(lintReport{Result: program.Result{Coverage: coverage}, Rules: rules, WalkCost: "in 1s"})
	want := "lint: 0 findings \u2014 0 rules over 0 files, 0 nodes visited, in 1s\n" +
		"coverage: 4 rules = 1 ran and found nothing + 1 registered no listener + 1 off by the config + " +
		"1 nobody has configured\n" +
		"  0 files crashed · 4 findings suppressed, 0 without a reason · details: cohere --coverage\n"
	if output != want {
		test.Errorf("a clean run printed:\n%s\nwant:\n%s", output, want)
	}
}

// A departure from a house ruling prints on every run, with the file and the reason, so a reasoned one
// can never become a quiet allowance (#rkm5a31). The control is a config with none, which prints no
// departure line at all.
// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
func TestADepartureFromAHouseRulingPrintsByDefault(test *testing.T) {
	restorePackageStateAfter(test)
	root := "/repository"
	withDeparture := &settings.Configuration{
		Rules: map[string]settings.RuleSetting{"guard-for-in": {Severity: settings.SeverityError}},
		Root:  root,
		Departures: map[string]settings.Departure{
			"guard-for-in": {File: root + "/Cohere.ts", Reason: "no for-in replacement here yet"},
		},
	}
	output := renderLintReport(lintReport{LintConfiguration: withDeparture})
	want := "  departure: guard-for-in is set differently from the house ruling in Cohere.ts: no for-in replacement here yet"
	if !strings.Contains(output, want+"\n") {
		test.Errorf("the departure did not print as\n%s\nin:\n%s", want, output)
	}

	without := &settings.Configuration{
		Rules: map[string]settings.RuleSetting{"guard-for-in": {Severity: settings.SeverityError}},
		Root:  root,
	}
	if output := renderLintReport(lintReport{LintConfiguration: without}); strings.Contains(output, "departure:") {
		test.Errorf("a config with no departures printed one:\n%s", output)
	}
}

// An override that gives a reason prints it on every run, with its files, its file and the rules it
// sets, so an override standing in for unfinished work stays in front of every reader until it goes.
// The control is an override with no reason beside it, which prints nothing: a scoped override needs
// no reason, and printing every one would bury the few that carry one.
// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
func TestAnOverrideWithAReasonPrintsByDefault(test *testing.T) {
	restorePackageStateAfter(test)
	root := "/repository"
	lintConfiguration := &settings.Configuration{
		Root: root,
		Overrides: []settings.Override{
			{
				Files: []string{"**/*.test.ts"},
				Rules: map[string]settings.RuleSetting{"max-lines": {Severity: settings.SeverityOff}},
				File:  root + "/Cohere.ts",
			},
			{
				Files: []string{"**/api/graphql/*.generated.ts"},
				Rules: map[string]settings.RuleSetting{
					"nexus/consistency-no-abbreviated-identifier": {Severity: settings.SeverityOff},
					"@typescript-eslint/no-explicit-any":          {Severity: settings.SeverityOff},
				},
				Reason: "until the generator emits real scalar types",
				File:   root + "/structure/StructureCohere.jsonc",
			},
		},
	}
	output := renderLintReport(lintReport{LintConfiguration: lintConfiguration})
	want := "  override: **/api/graphql/*.generated.ts in structure/StructureCohere.jsonc sets " +
		"@typescript-eslint/no-explicit-any off, nexus/consistency-no-abbreviated-identifier off: " +
		"until the generator emits real scalar types"
	if !strings.Contains(output, want+"\n") {
		test.Errorf("the override did not print as\n%s\nin:\n%s", want, output)
	}
	if strings.Count(output, "override:") != 1 {
		test.Errorf("only the override with a reason should print, got:\n%s", output)
	}
}

// An off says why beside the rule wherever coverage names it, so whoever reads `--coverage` judges the
// decision with its reason in front of them (#2qq4yr7). An off no file explains loads only outside our
// tiers, where it is the project's choice (#bfxz13m): a default run counts it, and `--coverage` names it.
// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
func TestAnOffPrintsItsReasonAndAnUnreasonedOffIsCountedByDefault(test *testing.T) {
	restorePackageStateAfter(test)
	root := "/repository"
	rules := rule_testing.EntriesOf(test, []rule.Rule[rule.NoOptions]{
		{Name: "prefer-arrow-callback"},
		{Name: "no-continue"},
	}...)
	coverage := program.Coverage{
		RulesOffered:      map[string]int{},
		RulesListening:    map[string]int{},
		RulesReporting:    map[string]int{},
		RulesScopedOff:    map[string]int{"prefer-arrow-callback": 40, "no-continue": 40},
		RulesUnconfigured: map[string]int{},
	}
	lintConfiguration := &settings.Configuration{
		Root: root,
		Rules: map[string]settings.RuleSetting{
			"prefer-arrow-callback": {Severity: settings.SeverityOff},
			"no-continue":           {Severity: settings.SeverityOff},
		},
		OffReasons: map[string]settings.OffReason{
			"prefer-arrow-callback": {
				File:   root + "/Cohere.ts",
				Reason: "we write function callbacks on purpose",
			},
		},
	}
	report := lintReport{
		Result:            program.Result{Coverage: coverage},
		Rules:             rules,
		LintConfiguration: lintConfiguration,
		WalkCost:          "in 1s",
	}

	output := renderLintReport(report)
	requireLines(test, output,
		"  off with no reason: 1 rule your settings turn off without saying why; cohere --coverage names them\n",
	)
	forbidLines(test, output, "prefer-arrow-callback", "no-continue")

	report.Details = true
	requireLines(test, renderLintReport(report),
		"    prefer-arrow-callback (40 files, off because we write function callbacks on purpose)\n",
		"    no-continue (40 files, off with no reason given)\n",
	)
}

// What rules counted rather than reported is listed under `--coverage`, summed across files and sorted
// by rule and key, so a `@processState` tag reads as its type and how many writes it exempted (#dz42gce).
// A default run counts and names nothing of it: it is a fact to read, not an action.
// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
func TestCoverageListsWhatRulesNoted(test *testing.T) {
	restorePackageStateAfter(test)
	coverage := program.Coverage{
		RulesOffered:   map[string]int{"nexus/correctness-no-caller-data-mutation": 2},
		RulesListening: map[string]int{"nexus/correctness-no-caller-data-mutation": 2},
	}
	result := program.Result{
		Coverage: coverage,
		Notes: map[string]program.RuleNotes{
			"/project/Hub.ts": {"nexus/correctness-no-caller-data-mutation": {"HubInterface in /project/Hub.ts": 3}},
			"/project/Helper.ts": {"nexus/correctness-no-caller-data-mutation": {
				"HubInterface in /project/Hub.ts":            2,
				"AnotherHubInterface in /project/Another.ts": 1,
			}},
		},
	}
	rules := rule_testing.EntriesOf(test, []rule.Rule[rule.NoOptions]{
		{Name: "nexus/correctness-no-caller-data-mutation"},
	}...)

	detailed := renderLintReport(lintReport{Result: result, Rules: rules, WalkCost: "in 1s", Details: true})
	requireLines(test, detailed,
		"  notes (6): what rules counted rather than reported\n"+
			"    nexus/correctness-no-caller-data-mutation\n"+
			"      AnotherHubInterface in /project/Another.ts: 1\n"+
			"      HubInterface in /project/Hub.ts: 5\n",
	)

	plain := renderLintReport(lintReport{Result: result, Rules: rules, WalkCost: "in 1s"})
	if strings.Contains(plain, "notes (") {
		test.Errorf("a default run listed notes:\n%s", plain)
	}
}

// A skip is listed apart from what rules noted, by rule and reason with its count of files, under
// `--coverage`, and named by default too, since a rule that declined every file still counts as having
// run and no other line would show it (#pa7k7zv). A rule's other notes stay under notes.
// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
func TestCoverageNamesWhatRulesSkipped(test *testing.T) {
	restorePackageStateAfter(test)
	ruleName := "@typescript-eslint/no-useless-default-assignment"
	skip := rule.SkippedNotePrefix + "strictNullChecks is off"
	result := program.Result{
		Coverage: program.Coverage{
			RulesOffered:   map[string]int{ruleName: 3, "nexus/correctness-no-caller-data-mutation": 1},
			RulesListening: map[string]int{"nexus/correctness-no-caller-data-mutation": 1},
		},
		Notes: map[string]program.RuleNotes{
			"/project/a.ts": {ruleName: {skip: 1}},
			"/project/b.ts": {ruleName: {skip: 1}},
			"/project/c.ts": {
				ruleName: {skip: 1},
				"nexus/correctness-no-caller-data-mutation": {"HubInterface in /project/Hub.ts": 2},
			},
		},
	}
	rules := rule_testing.EntriesOf(test, []rule.Rule[rule.NoOptions]{
		{Name: ruleName},
		{Name: "nexus/correctness-no-caller-data-mutation"},
	}...)

	detailed := renderLintReport(lintReport{Result: result, Rules: rules, WalkCost: "in 1s", Details: true})
	requireLines(test, detailed,
		"  skipped (1): rules that declined files on a compiler option or a missing precondition, "+
			"so they checked nothing there\n"+
			"    "+ruleName+": skipped on 3 files, strictNullChecks is off\n"+
			"  notes (2): what rules counted rather than reported\n"+
			"    nexus/correctness-no-caller-data-mutation\n"+
			"      HubInterface in /project/Hub.ts: 2\n",
	)
	if strings.Contains(detailed, "      "+skip) {
		test.Errorf("a skip was listed among the notes as well:\n%s", detailed)
	}

	plain := renderLintReport(lintReport{Result: result, Rules: rules, WalkCost: "in 1s"})
	requireLines(test, plain, "  skipped: "+ruleName+": skipped on 3 files, strictNullChecks is off\n")

	// The skip is the reason it registered nothing, so it is not also named as a rule that checked
	// nothing for no reason (#yj96emr)
	forbidLines(test, plain, "no listener:")
	requireLines(test, detailed, "    "+ruleName+" (offered 3 files, skipped every file it was offered)\n")
	if strings.Contains(detailed, "declares no reason to register none") {
		test.Errorf("a rule that skipped every file it was offered reads as dead:\n%s", detailed)
	}
}

// A pattern a rule noted as running out of time is the run's gap: named by file, rule and pattern in the account,
// counted in the footer and carried in --json's gaps, never read as a clean answer. A rule's other notes on the same
// file stay notes (#s4dy4e0).
// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
func TestAPatternThatTimedOutIsNamedAsAGap(test *testing.T) {
	restorePackageStateAfter(test)
	testInvocation.runCache = &runCacheSession{invocation: testInvocation}
	ruleName := "no-restricted-exports"
	timedOut := rule.PatternTimedOutNotePrefix + "/(a|aa)+$/u"
	result := program.Result{
		Coverage: program.Coverage{
			RulesOffered:   map[string]int{ruleName: 2},
			RulesListening: map[string]int{ruleName: 2},
		},
		Notes: map[string]program.RuleNotes{
			"/project/b.ts": {ruleName: {timedOut: 2}},
			"/project/a.ts": {ruleName: {timedOut: 1, "an exemption": 1}},
		},
	}
	rules := rule_testing.EntriesOf(test, rule.Rule[rule.NoOptions]{Name: ruleName})

	output := renderLintReport(lintReport{Result: result, Rules: rules, WalkCost: "in 1s"})
	requireLines(test, output,
		"  pattern timed out: /project/a.ts: no-restricted-exports's /(a|aa)+$/u ran past 10s 1 time, "+
			"so the rule acted on a stand-in for its answer\n"+
			"  pattern timed out: /project/b.ts: no-restricted-exports's /(a|aa)+$/u ran past 10s 2 times, "+
			"so the rule acted on a stand-in for its answer\n",
	)
	want := []patternTimeout{
		{Rule: ruleName, Pattern: "/(a|aa)+$/u", Path: "/project/a.ts", Count: 1},
		{Rule: ruleName, Pattern: "/(a|aa)+$/u", Path: "/project/b.ts", Count: 2},
	}
	if !slices.Equal(testInvocation.summary.Gaps.PatternTimeouts, want) {
		test.Errorf("the gap holds %v, want %v", testInvocation.summary.Gaps.PatternTimeouts, want)
	}
	if markers := uncheckedMarkers(runSummary{Gaps: testInvocation.summary.Gaps}); !slices.Contains(
		markers,
		"⚠ 2 patterns timed out",
	) {
		test.Errorf("the footer's markers are %v", markers)
	}
	// Never replayed: the stand-in is one run's accident, not the tree's verdict.
	if testInvocation.runCache.declined != "a pattern ran out of time" {
		test.Errorf("the run cache was declined for %q, want the pattern timeout", testInvocation.runCache.declined)
	}
}

// Each brand mint a rule admitted is named in the account, one line each by file, line and column in a reader's
// order, so a program that means to mint a brand once can count its mints (#gvecn08). A rule's other notes on the
// same file stay notes.
// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
func TestEachBrandMintIsNamedInTheAccount(test *testing.T) {
	restorePackageStateAfter(test)
	ruleName := "adamic/no-unchecked-cast"
	minted := func(brand string, position string) string {
		return rule.BrandMintedNotePrefix + brand + rule.BrandMintedPositionSeparator + position
	}
	result := program.Result{
		Coverage: program.Coverage{
			RulesOffered:   map[string]int{ruleName: 2},
			RulesListening: map[string]int{ruleName: 2},
		},
		Notes: map[string]program.RuleNotes{
			"/project/Slug.ts": {ruleName: {minted("SlugType", "3:9"): 1}},
			"/project/EmailAddress.ts": {ruleName: {
				minted("EmailAddressType", "12:30"): 1,
				minted("EmailAddressType", "9:30"):  1,
				"checked downcast":                  4,
			}},
		},
	}
	rules := rule_testing.EntriesOf(test, rule.Rule[rule.NoOptions]{Name: ruleName})

	output := renderLintReport(lintReport{Result: result, Rules: rules, WalkCost: "in 1s"})
	requireLines(test, output,
		"  brand minted: /project/EmailAddress.ts:9:30 mints EmailAddressType, which adamic/no-unchecked-cast "+
			"admits in the module that declares it\n"+
			"  brand minted: /project/EmailAddress.ts:12:30 mints EmailAddressType, which adamic/no-unchecked-cast "+
			"admits in the module that declares it\n"+
			"  brand minted: /project/Slug.ts:3:9 mints SlugType, which adamic/no-unchecked-cast "+
			"admits in the module that declares it\n",
	)
	if count := strings.Count(output, "  brand minted: "); count != 3 {
		test.Errorf("the account named %d mints, want 3, so a note that is no mint was named as one:\n%s",
			count, output)
	}
}

// Each site a rule left unjudged for an undecided compilation is named in the account and in the --json gaps, one by
// file, line and column in a reader's order, with its reason, which may hold any text (#7c2y6ad). A rule's other
// notes stay notes.
// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
func TestEachUndecidedCompilationIsNamed(test *testing.T) {
	restorePackageStateAfter(test)
	ruleName := "structure/react-component-no-compiler-bailout"
	undecided := func(position string, reason string) string {
		return rule.CompilationUndecidedNotePrefix + position + " " + reason
	}
	result := program.Result{
		Coverage: program.Coverage{
			RulesOffered:   map[string]int{ruleName: 2},
			RulesListening: map[string]int{ruleName: 2},
		},
		Notes: map[string]program.RuleNotes{
			"/project/Receipt.tsx": {ruleName: {
				undecided("14:3", "upstream raises an Invariant: Unexpected terminal in optional"): 1,
				undecided("9:17", "a callback handed to `memo` or `forwardRef` at 9:17"):           1,
				"compiled": 3,
			}},
			"/project/Ledger.tsx": {ruleName: {undecided("2:1", "compilationMode `all`"): 1}},
		},
	}
	rules := rule_testing.EntriesOf(test, rule.Rule[rule.NoOptions]{Name: ruleName})

	output := renderLintReport(lintReport{Result: result, Rules: rules, WalkCost: "in 1s"})
	requireLines(test, output,
		"  compilation undecided: /project/Ledger.tsx:2:1 left unjudged by "+ruleName+": compilationMode `all`\n"+
			"  compilation undecided: /project/Receipt.tsx:9:17 left unjudged by "+ruleName+
			": a callback handed to `memo` or `forwardRef` at 9:17\n"+
			"  compilation undecided: /project/Receipt.tsx:14:3 left unjudged by "+ruleName+
			": upstream raises an Invariant: Unexpected terminal in optional\n",
	)
	if count := strings.Count(output, "  compilation undecided: "); count != 3 {
		test.Errorf("the account named %d sites, want 3, so a note that is no site was named as one:\n%s",
			count, output)
	}
	want := []compilationUndecidedSite{
		{Rule: ruleName, Path: "/project/Ledger.tsx", Line: 2, Column: 1, Reason: "compilationMode `all`"},
		{
			Rule: ruleName, Path: "/project/Receipt.tsx", Line: 9, Column: 17,
			Reason: "a callback handed to `memo` or `forwardRef` at 9:17",
		},
		{
			Rule: ruleName, Path: "/project/Receipt.tsx", Line: 14, Column: 3,
			Reason: "upstream raises an Invariant: Unexpected terminal in optional",
		},
	}
	if !slices.Equal(testInvocation.summary.Gaps.CompilationUndecided, want) {
		test.Errorf("the gaps hold %+v, want %+v", testInvocation.summary.Gaps.CompilationUndecided, want)
	}
}

// A rule that skipped some of the files it was offered and registered nothing on the rest gave no reason
// for the rest, so it still prints as having checked nothing there
// Not parallel: it renders through writeLintReport, which sets testInvocation's summary
func TestARuleThatSkippedSomeFilesStillNeedsActionForTheRest(test *testing.T) {
	restorePackageStateAfter(test)
	ruleName := "@typescript-eslint/no-useless-default-assignment"
	result := program.Result{
		Coverage: program.Coverage{RulesOffered: map[string]int{ruleName: 3}},
		Notes: map[string]program.RuleNotes{
			"/project/a.ts": {ruleName: {rule.SkippedNotePrefix + "strictNullChecks is off": 1}},
		},
	}
	rules := rule_testing.EntriesOf(test, []rule.Rule[rule.NoOptions]{{Name: ruleName}}...)

	plain := renderLintReport(lintReport{Result: result, Rules: rules, WalkCost: "in 1s"})
	requireLines(test, plain,
		"  skipped: "+ruleName+": skipped on 1 file, strictNullChecks is off\n",
		"  no listener: rule "+ruleName+" was offered 3 files and registered no listener on any",
	)
}

// TestAGoOffReadsItsReasonInCoverage: a rule the Go settings turn off reads in coverage with the reason its go block
// gave, as a TypeScript off does, and one turned off with no reason is marked so, which only a project outside our
// tiers can have (#v11k0g2). A record with no offReasons, cohere-swift's, marks neither: it never explains its offs.
func TestAGoOffReadsItsReasonInCoverage(test *testing.T) {
	test.Parallel()
	entryOf := func(record *contractLintRecord, name string) ruleCoverageEntry {
		test.Helper()
		summary, classifyError := classifyContractCoverage(record, goLanguage("module"))
		if classifyError != nil {
			test.Fatal(classifyError)
		}
		for _, entry := range summary.Entries {
			if entry.Name == name {
				return entry
			}
		}
		test.Fatalf("no coverage entry for %s in %+v", name, summary.Entries)
		return ruleCoverageEntry{}
	}
	offRecord := func(offReasons map[string]string) *contractLintRecord {
		return &contractLintRecord{
			RulesRun: 2, RulesSilent: []string{"reasoned", "unreasoned"},
			RulesScopedOff: map[string]int{"reasoned": 4, "unreasoned": 4}, OffReasons: offReasons,
		}
	}

	explained := offRecord(map[string]string{"reasoned": "The parser tables are one unit."})
	reasoned := entryOf(explained, "reasoned")
	if !slices.Contains(reasoned.Details, "off because The parser tables are one unit.") || reasoned.OffWithoutReason {
		test.Errorf("the reasoned off reads %+v, want its reason beside it", reasoned)
	}
	if unreasoned := entryOf(explained, "unreasoned"); !unreasoned.OffWithoutReason {
		test.Errorf("an off with no reason from a child that explains its offs is not marked: %+v", unreasoned)
	}
	if swift := entryOf(offRecord(nil), "unreasoned"); swift.OffWithoutReason {
		test.Errorf("an off from a child that never explains its offs is marked as having no reason: %+v", swift)
	}
}
