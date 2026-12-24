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
// Naming every rule that ran and found nothing is the wall this replaced: 370 of them on a large project, which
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
