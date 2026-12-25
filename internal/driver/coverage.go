package driver

import (
	"bufio"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	esregexp "github.com/system-inc/cohere/internal/typescript_language/ecmascript/regexp"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// Coverage, said as counts a reader can check rather than as a wall.
//
// Every printer that used to live here exists because a silent gap once shipped: four rules in the
// gate this replaces were dead for months under a green run, a rule turned off across a directory read
// exactly like a rule with nothing to report, and forty withheld findings printed the same green as
// none. The doctrine stands: a run that checked nothing must never look like a run that found nothing.
//
// What changed is the shape. A clean run on a large project printed about 170 notes, a rule nobody configured
// printed twice ("offered no files" and "not in the config"), and a rule the config turned off printed
// twice ("offered no files" and "scoped off for 3785 files"). A reader skims 170 lines and learns
// nothing, which is the same failure as printing nothing: the line that matters drowns. So every rule
// lands in exactly one category, the categories are counted on one line whose terms add up to the rule
// total, and each rule is named once, under its category, behind `--coverage`. What needs action
// prints in full by default whatever the mode: findings, crashed and unreadable files, config keys that
// match no rule, reasonless suppressions, the parity line, and a rule that registered nothing when it
// should have. See #psj5k5q.

// coverageCategory is the one coverage fact that describes a rule. Every rule lands in exactly one,
// which is what lets the counts add up and what keeps a rule from being described twice.
type coverageCategory string

const (
	coverageFoundSomething        coverageCategory = "FoundSomething"
	coverageRanOnPartOfTheTree    coverageCategory = "RanOnPartOfTheTree"
	coverageRanAndFoundNothing    coverageCategory = "RanAndFoundNothing"
	coverageNoListener            coverageCategory = "NoListener"
	coverageListenedToNothing     coverageCategory = "ListenedToNothing"
	coverageOffByTheConfiguration coverageCategory = "OffByTheConfig"
	coverageNotConfigured         coverageCategory = "NotConfigured"
	coverageOfferedNoFiles        coverageCategory = "OfferedNoFiles"
	coverageNotPorted             coverageCategory = "NotPorted"
)

// coverageCategoryOrder is the order the counts and the details print in: what ran first, then what
// did not and why.
var coverageCategoryOrder = []coverageCategory{
	coverageFoundSomething,
	coverageRanOnPartOfTheTree,
	coverageRanAndFoundNothing,
	coverageNoListener,
	coverageListenedToNothing,
	coverageOffByTheConfiguration,
	coverageNotConfigured,
	coverageOfferedNoFiles,
	coverageNotPorted,
}

// coverageCategoryTerms is each category as a term in the counted line.
var coverageCategoryTerms = map[coverageCategory]string{
	coverageFoundSomething:        "found something",
	coverageRanOnPartOfTheTree:    "ran on part of the tree",
	coverageRanAndFoundNothing:    "ran and found nothing",
	coverageNoListener:            "registered no listener",
	coverageListenedToNothing:     "listened to no files",
	coverageOffByTheConfiguration: "off by the config",
	coverageNotConfigured:         "nobody has configured",
	coverageOfferedNoFiles:        "offered no files",
	coverageNotPorted:             "not ported",
}

// coverageCategoryMeanings is what each category means, said once at its heading under `--coverage`
// rather than once per rule. The per-rule sentence was the wall: 52 copies of "nobody has said whether
// it should" carry one fact.
var coverageCategoryMeanings = map[coverageCategory]string{
	coverageFoundSomething: "its findings are printed above",
	// A rule that looked at real code and had nothing to say is either a clean tree or a rule that
	// cannot see. Two false positives shipped past a full fixture pair and were caught only by running
	// against the tree, which is why this is counted on every run rather than left to a habit.
	coverageRanAndFoundNothing: "a clean tree and a rule that cannot see look identical here",
	// A rule on at the top level and turned off by an override for most files read as "ran and found
	// nothing" if any file still ran it. A core rule that a whole-tree override keeps off for every .ts
	// and .tsx file runs on the .cjs files alone, and coverage would say it ran (#7n4zxrb). So a quiet
	// rule the config kept from some files is counted apart, with the files it ran on beside the files
	// it did not.
	coverageRanOnPartOfTheTree: "ran and found nothing on the files it ran on, and the config turned it off or never enabled it for the rest, so its silence covers only those files",
	// Three different rules look identical here by their numbers. A rule whose whole job is answered
	// from the file itself does its work in Run and returns no listener
	// (max-lines counts a file's lines and reports before returning). A rule
	// that declines files it is not about registers nothing on a tree with none of them. And a rule its
	// options leave inert (init-declarations with no mode) registers nothing anywhere. The first two
	// are working and the third is dead, so each rule declares which it is (rule.NoListenerKind), and a
	// rule declaring neither prints by default as having checked nothing.
	coverageNoListener:            "offered files and registered no listener on any; each says whether it answers in Run, declines files it is not about, or declares neither and checked nothing",
	coverageListenedToNothing:     "nothing gave it a file, or it declined every one, so its silence says nothing about the tree",
	coverageOffByTheConfiguration: "the config turns it off for every file it would have run on",
	// "Someone turned this rule off" and "nobody has said whether this rule should run" are different
	// facts, and a rule newly added to the registry is a decision waiting to be made rather than one
	// already made. Collapsing them would describe a brand-new rule as though it had been excluded.
	coverageNotConfigured: "not in the config, so it ran on no files; nobody has said whether it should",
	// A rule offered nothing was never wired, and its silence says nothing about the tree at all. With
	// the config's own two reasons counted apart above, what lands here is a rule every file it could
	// have run on was ignored for.
	coverageOfferedNoFiles: "nothing wired it, so its silence says nothing about the tree",
	coverageNotPorted:      "the config asks for it and this binary does not implement it, so nothing here checked it",
}

// ruleCoverageEntry is one rule's coverage fact: its category, and what else is true of it.
type ruleCoverageEntry struct {
	Name     string
	Category coverageCategory
	// Details are the rule's numbers and the partial facts that do not change its category: a rule
	// that ran on most files and is off by the config for six is a rule that ran, with "off by the
	// config for 6 files" beside its name rather than a second line in a second category.
	Details []string
	// NeedsAction marks a rule that was offered files, registered nothing, and declares no reason it may
	// (rule.NoListenerKind). That is the dead-rule signal these notes were invented for, so it prints in
	// full by default.
	NeedsAction bool
	// OffWithoutReason marks a rule the config turns off at top level with no file saying why. Inside our
	// tiers the loader refuses one, so this is a project outside them going its own way (#bfxz13m): it is
	// counted by default and named under `--coverage`, so the choice stays visible.
	OffWithoutReason bool
}

// coverageRuleCrash is one rule that panicked on one file while the file's other rules finished.
type coverageRuleCrash struct {
	Rule  string
	File  string
	Cause string
}

// suppressionCoverage is what disable comments withheld. Nil when the child reports none.
type suppressionCoverage struct {
	Suppressed              int
	SuppressedWithoutReason int
	// Dead is the directives that silenced nothing where their rule ran or is off; ForUnrunRules is the ones
	// naming only rules this run did not run. They ask for opposite actions: dead scaffolding is worth
	// deleting, and a directive for a rule cohere has not ported yet is load-bearing today. Measured at
	// 63 of 171 rules ported, 82 of 100 unused directives were the second kind, so one number told a
	// reader to delete comments the gate still needed.
	Dead          int
	ForUnrunRules int

	// DeadSites is where each dead directive sits, listed under `--coverage`, sorted by file and line.
	// Nil for a child that counts them without saying where.
	DeadSites []program.DeadSuppression
}

// noListenerReasons is how a declared reason reads beside a rule's name under `--coverage`.
var noListenerReasons = map[rule.NoListenerKind]string{
	rule.NoListenerAnswersInRun:            "answers in Run",
	rule.NoListenerDeclinesIrrelevantFiles: "declines files it is not about",
}

// classifyTypeScriptCoverage puts every registered rule, and every rule the config asks for that this
// binary lacks, into exactly one category.
//
// The order of the cases is the precedence, and it is what keeps one rule out of two categories. A
// rule that reported anything found something, whatever else is true of it. A rule that listened ran.
// A rule that was offered files and listened to none registered no listener. Only a rule offered
// nothing is described by why it was offered nothing, and the config's two reasons are told apart
// there: a rule turned off and a rule nobody configured are different decisions.
func classifyTypeScriptCoverage(
	rules []rule.Entry,
	coverage program.Coverage,
	lintConfiguration *settings.Configuration,
) coverageSummary {
	summary := coverageSummary{
		FilesIgnored:      coverage.FilesIgnored,
		FilesTypesOnly:    coverage.FilesTypesOnly,
		LintedByRulesFrom: rulesFromFilesOf(coverage.FilesNarrowed),
		Suppression: &suppressionCoverage{
			Suppressed:              coverage.Suppressed,
			SuppressedWithoutReason: coverage.SuppressedWithoutReason,
			Dead:                    coverage.UnusedSuppressions - coverage.UnusedSuppressionsForUnrunRules,
			ForUnrunRules:           coverage.UnusedSuppressionsForUnrunRules,
			DeadSites:               coverage.DeadSuppressions,
		},
	}

	for _, subject := range rules {
		name := subject.Name
		offered := coverage.RulesOffered[name]
		scopedOff := coverage.RulesScopedOff[name]
		unconfigured := coverage.RulesUnconfigured[name]
		entry := ruleCoverageEntry{Name: name}

		switch {
		case coverage.RulesReporting[name] > 0:
			entry.Category = coverageFoundSomething
			entry.Details = append(entry.Details, fmt.Sprintf("%d findings", coverage.RulesReporting[name]))
		case coverage.RulesListening[name] > 0 && scopedOff+unconfigured > 0:
			entry.Category = coverageRanOnPartOfTheTree
			entry.Details = append(
				entry.Details,
				partOfTheTreeDetail(coverage.RulesListening[name], offered, scopedOff, unconfigured),
			)
		case coverage.RulesListening[name] > 0:
			entry.Category = coverageRanAndFoundNothing
		case offered > 0:
			entry.Category = coverageNoListener
			entry.Details = append(entry.Details, fmt.Sprintf("offered %d files", offered))
			if reason, declared := noListenerReasons[subject.NoListener]; declared {
				entry.Details = append(entry.Details, reason)
			} else {
				entry.NeedsAction = true
			}
		case scopedOff > 0:
			entry.Category = coverageOffByTheConfiguration
			entry.Details = append(entry.Details, fmt.Sprintf("%d files", scopedOff))
		case unconfigured > 0:
			entry.Category = coverageNotConfigured
			entry.Details = append(entry.Details, fmt.Sprintf("%d files", unconfigured))
		default:
			entry.Category = coverageOfferedNoFiles
		}

		// The partial facts. A rule enabled only inside an override is unconfigured for every file the
		// override does not reach, and it once printed "ran on no files" while reporting thousands of
		// findings in the files the override does reach. Found on the boundaries dry run by
		// @system_cohere_base_rules. A rule that ran keeps its category and says where it did not run.
		if offered > 0 && entry.Category != coverageRanOnPartOfTheTree {
			if scopedOff > 0 {
				entry.Details = append(entry.Details, fmt.Sprintf("off by the config for %d files", scopedOff))
			}
			if unconfigured > 0 {
				entry.Details = append(entry.Details, fmt.Sprintf("not in the config for %d files", unconfigured))
			}
		} else if entry.Category == coverageOffByTheConfiguration && unconfigured > 0 {
			entry.Details = append(entry.Details, fmt.Sprintf("not in the config for %d more", unconfigured))
		}

		// Why it is off, from the file that said so, so a reader judging an off reads the decision
		// beside it rather than in a file the run never names.
		if entry.Category == coverageOffByTheConfiguration {
			if offReason, reasoned := lintConfiguration.OffReasonFor(name); reasoned {
				entry.Details = append(entry.Details, "off: "+offReason.Reason)
			} else if lintConfiguration.TurnsOffAtTopLevel(name) {
				entry.OffWithoutReason = true
			}
		}
		// A nested repository's reason says whose files it judges, since a set's sentence names the project it was
		// written for, and Nexus's files under cohere:system-inc/base are not a server's (#r1wsj43).
		if scopedOff > 0 {
			entry.Details = append(entry.Details, nestedOffReasons(lintConfiguration, name)...)
		}

		summary.Entries = append(summary.Entries, entry)
	}

	for _, name := range unportedConfiguredRules(rules, lintConfiguration) {
		summary.Entries = append(summary.Entries, ruleCoverageEntry{Name: name, Category: coverageNotPorted})
	}

	// A crashed file produced no findings, and a run that lost a file to a panic must not read as a run
	// that found nothing in it. Named rather than counted, because the panic message is the defect.
	for _, crash := range coverage.FilesCrashed {
		summary.Crashes = append(summary.Crashes,
			runCrash{Path: crash.FileName, Cause: fmt.Sprint(crash.Cause), InChecker: crash.InChecker})
	}
	for _, crash := range rulesThatCrashed(coverage) {
		summary.RuleCrashes = append(
			summary.RuleCrashes,
			coverageRuleCrash{Rule: crash.RuleName, File: crash.FileName, Cause: fmt.Sprint(crash.Cause)},
		)
	}
	sort.Slice(summary.RuleCrashes, func(first, second int) bool {
		if summary.RuleCrashes[first].Rule != summary.RuleCrashes[second].Rule {
			return summary.RuleCrashes[first].Rule < summary.RuleCrashes[second].Rule
		}
		return summary.RuleCrashes[first].File < summary.RuleCrashes[second].File
	})

	summary.sortEntries()
	return summary
}

// nestedOffReasons is why each nested repository's settings turn the rule named name off, each naming the repository
// whose files it judges and the file or set that said so: `off for libraries/nexus's files by cohere:system-inc/base:
// A server has no Next.js`. A reason is a sentence, so it follows a colon. One the run's own settings give word for
// word, from the same file, is said once, as the run's.
func nestedOffReasons(lintConfiguration *settings.Configuration, name string) []string {
	own, ownReasoned := lintConfiguration.OffReasonFor(name)
	var reasons []string
	for _, nested := range lintConfiguration.Nested() {
		offReason, reasoned := nested.Configuration.OffReasonFor(name)
		if !reasoned || (ownReasoned && offReason == own) {
			continue
		}
		reasons = append(reasons, "off for "+relativeWhereBelow(lintConfiguration.Root, nested.Directory)+
			"'s files by "+relativeWhereBelow(lintConfiguration.Root, offReason.File)+": "+offReason.Reason)
	}
	return reasons
}

// partOfTheTreeDetail says where a rule ran and where it did not, as terms that add up to every file it
// could have run on: `ran on 12 of 3242 files, off by the config on 3230`. The files it was offered and
// declined are a term of their own when there are any, so the sum still holds.
func partOfTheTreeDetail(listening, offered, scopedOff, unconfigured int) string {
	terms := []string{fmt.Sprintf("ran on %d of %d files", listening, offered+scopedOff+unconfigured)}
	if declined := offered - listening; declined > 0 {
		terms = append(terms, fmt.Sprintf("declined %d", declined))
	}
	if scopedOff > 0 {
		terms = append(terms, fmt.Sprintf("off by the config on %d", scopedOff))
	}
	if unconfigured > 0 {
		terms = append(terms, fmt.Sprintf("not in the config for %d", unconfigured))
	}
	return strings.Join(terms, ", ")
}

// writeCoverage prints the coverage block: the counted line, the files line, then everything that needs
// action in full, and with details the per-rule listing.
//
// Each per-rule fact prints exactly once in either mode. A rule that needs action prints as its own
// line by default and under its category with details, never both.
func writeCoverage(out *bufio.Writer, summary coverageSummary, details bool) {
	fmt.Fprintln(out, summary.coverageCountedLine())
	fmt.Fprintln(out, summary.coverageFilesLine(details))
	writeCoverageNotes(out, summary, details)
}

// writeCoverageDetails names every rule once, under the one category that describes it, with the
// category's meaning said once at its heading.
func writeCoverageDetails(out *bufio.Writer, summary coverageSummary) {
	fmt.Fprintln(out, "  coverage details, each rule once:")
	for _, category := range coverageCategoryOrder {
		count := summary.count(category)
		if count == 0 {
			continue
		}
		fmt.Fprintf(out, "  %s (%d): %s\n", coverageCategoryTerms[category], count, coverageCategoryMeanings[category])
		if unnamed := summary.Unnamed[category]; unnamed > 0 {
			fmt.Fprintf(out, "    %d the child's record counts and does not name\n", unnamed)
		}
		for _, entry := range summary.Entries {
			if entry.Category != category {
				continue
			}
			line := "    " + entry.Name
			details := entry.Details
			if entry.NeedsAction {
				details = append(
					append([]string(nil), details...),
					"declares no reason to register none, so it checked nothing",
				)
			}
			if entry.OffWithoutReason {
				details = append(append([]string(nil), details...), "off with no reason given")
			}
			if len(details) > 0 {
				line += " (" + strings.Join(details, ", ") + ")"
			}
			fmt.Fprintln(out, line)
		}
	}
	for _, fact := range summary.PartialFacts {
		fmt.Fprintf(out, "  partly: %s\n", fact)
	}
	if summary.Suppression != nil && summary.Suppression.ForUnrunRules > 0 {
		fmt.Fprintf(
			out,
			"  suppressions: %d unused disable comments name only rules cohere has not ported yet, so nothing looked and they are not dead\n",
			summary.Suppression.ForUnrunRules,
		)
	}
	if summary.Suppression != nil && len(summary.Suppression.DeadSites) > 0 {
		writeDeadSuppressions(out, summary.Suppression.DeadSites)
	}
	skips, notes := splitRuleSkips(summary.Notes)
	if len(skips) > 0 {
		writeRuleSkips(out, skips)
	}
	if len(notes) > 0 {
		writeRuleNotes(out, notes)
	}
}

// splitRuleSkips separates the notes rule.Context.Skip recorded, keyed by reason without the prefix, from
// every other note, so a skip is listed as a skip rather than as one more fact a rule counted.
func splitRuleSkips(notes map[string]map[string]int) (skips, others map[string]map[string]int) {
	skips = map[string]map[string]int{}
	others = map[string]map[string]int{}
	for ruleName, counts := range notes {
		for key, count := range counts {
			target, label := others, key
			if reason, isSkip := strings.CutPrefix(key, rule.SkippedNotePrefix); isSkip {
				target, label = skips, reason
			} else if rest, isCovered := strings.CutPrefix(key, rule.CoveredSkipNotePrefix); isCovered {
				cover, reason, _ := strings.Cut(rest, ": ")
				target, label = skips, reason+" (covered by "+cover+")"
			}
			if target[ruleName] == nil {
				target[ruleName] = map[string]int{}
			}
			target[ruleName][label] += count
		}
	}
	return skips, others
}

// rulesSkippingEveryFile is each rule that declined every file it was offered, with its reason and, for a
// covered skip, the check that covers it. A rule that declined only some files still checked the rest, so
// it is not here. Offered is the same measure excuseRulesThatSkippedEveryFile uses.
func rulesSkippingEveryFile(notes map[string]map[string]int, offered map[string]int) []ruleSkip {
	var skipping []ruleSkip
	for ruleName, counts := range notes {
		for key, count := range counts {
			if offered[ruleName] == 0 || count < offered[ruleName] {
				continue
			}
			if reason, isSkip := strings.CutPrefix(key, rule.SkippedNotePrefix); isSkip {
				skipping = append(skipping, ruleSkip{Rule: ruleName, Reason: reason})
			} else if rest, isCovered := strings.CutPrefix(key, rule.CoveredSkipNotePrefix); isCovered {
				cover, reason, _ := strings.Cut(rest, ": ")
				skipping = append(skipping, ruleSkip{Rule: ruleName, Reason: reason, CoveredBy: cover})
			}
		}
	}
	sort.Slice(skipping, func(left, right int) bool { return skipping[left].Rule < skipping[right].Rule })
	return skipping
}

// skipLines renders each rule's skips as `rule: skipped on N files, reason`, sorted by rule and reason. A
// skip is noted once per file the rule declined, so the count is a count of files.
func skipLines(skips map[string]map[string]int) []string {
	var lines []string
	for ruleName, reasons := range skips {
		for reason, count := range reasons {
			files := "files"
			if count == 1 {
				files = "file"
			}
			lines = append(lines, fmt.Sprintf("%s: skipped on %d %s, %s", ruleName, count, files, reason))
		}
	}
	sort.Strings(lines)
	return lines
}

// writeRuleSkips lists the rules that declined files because a compiler option or a missing precondition
// left them unable to judge, each with how many files and why. A rule that skips reads exactly like one
// that found nothing unless it is named here (#pa7k7zv).
func writeRuleSkips(out *bufio.Writer, skips map[string]map[string]int) {
	lines := skipLines(skips)
	fmt.Fprintf(
		out,
		"  skipped (%d): rules that declined files on a compiler option or a missing precondition, so they checked nothing there\n",
		len(lines),
	)
	for _, line := range lines {
		fmt.Fprintf(out, "    %s\n", line)
	}
}

// sumRuleNotes adds each file's notes together, by rule and key.
func sumRuleNotes(notes map[string]program.RuleNotes) map[string]map[string]int {
	summed := map[string]map[string]int{}
	for _, fileNotes := range notes {
		for ruleName, counts := range fileNotes {
			if summed[ruleName] == nil {
				summed[ruleName] = map[string]int{}
			}
			for key, count := range counts {
				summed[ruleName][key] += count
			}
		}
	}
	return summed
}

// writeRuleNotes lists what each rule counted rather than reported, by rule and then by key, each with
// its count over the run. A ProcessStateType marker lands here as the type and how many writes it exempted,
// so a marker on a widely used type shows up as a number someone reads rather than as a silence.
func writeRuleNotes(out *bufio.Writer, notes map[string]map[string]int) {
	ruleNames := make([]string, 0, len(notes))
	total := 0
	for ruleName, counts := range notes {
		ruleNames = append(ruleNames, ruleName)
		for _, count := range counts {
			total += count
		}
	}
	sort.Strings(ruleNames)
	fmt.Fprintf(out, "  notes (%d): what rules counted rather than reported\n", total)
	for _, ruleName := range ruleNames {
		fmt.Fprintf(out, "    %s\n", ruleName)
		keys := make([]string, 0, len(notes[ruleName]))
		for key := range notes[ruleName] {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			fmt.Fprintf(out, "      %s: %d\n", key, notes[ruleName][key])
		}
	}
}

// writeDeadSuppressions names each disable comment that silenced nothing where a rule it names ran, or
// where the config turns off every rule it names,
// one per line as file:line and the rules it names, so the count on the files line can be acted on
// from a whole-program run rather than hunted for one file at a time.
func writeDeadSuppressions(out *bufio.Writer, sites []program.DeadSuppression) {
	sorted := append([]program.DeadSuppression(nil), sites...)
	sort.Slice(sorted, func(left, right int) bool {
		if sorted[left].File != sorted[right].File {
			return sorted[left].File < sorted[right].File
		}
		return sorted[left].Line < sorted[right].Line
	})
	fmt.Fprintf(
		out,
		"  dead disable comments (%d): each silenced nothing, and a rule it names ran or the config turns off every rule it names\n",
		len(sorted),
	)
	for _, site := range sorted {
		named := "every rule"
		if len(site.Rules) > 0 {
			named = strings.Join(site.Rules, ", ")
		}
		// The directive's line is zero-based; a reader's editor counts from one.
		fmt.Fprintf(out, "    %s:%d %s\n", site.File, site.Line+1, named)
	}
}

// writeCrashedNote names one file a rule could not finish, or one rule's verdict on it. Printed in full under
// `--verbose` and before the details, because a file nothing checked needs action; the human view prints it
// for a crash no other file shares (writeCrashGroups).
func writeCrashedNote(out *bufio.Writer, crash runCrash) {
	fmt.Fprintf(out, "  crashed: %s: %s\n", crash.Path, crash.message())
}

// namedGapsSentence is what "this run did not check everything" says when every phase ran and a file
// still went unchecked, named in the notes above it. One sentence for both languages.
const namedGapsSentence = "the notes above name the files nothing checked"

// namedRuleGapsSentence is the same fact when what went unchecked is one rule's verdict on a file rather
// than the whole file: the file's other rules ran, and saying nothing checked it would be its own lie.
const namedRuleGapsSentence = "the notes above name the rules that could not finish a file"

// namedFormatGapsSentence is the same fact when what went unchecked is a file's formatting, since the formatter failed
// on it.
const namedFormatGapsSentence = "the notes above name the files the formatter could not finish"

// unportedConfiguredRules names the rules the config turns on that this binary does not implement.
//
// Names are compared on the `/` boundary the config resolver uses: plain suffix matching would let a
// config entry for `no-enum` claim `consistency-no-enum`, and the count would read better than the
// truth. A rule turned off ran over no files regardless, so it is not something this run failed to
// check.
//
// **The rules block is not the whole config.** Forty rules are enforced by the `plugins` declarations
// and named in no rules block; they are held in `configuration.PluginDefaultRules` and resolved into
// the config's rules on load, so a denominator taken from the block alone would understate by exactly
// the rules nobody wrote down.
func unportedConfiguredRules(rules []rule.Entry, lintConfiguration *settings.Configuration) []string {
	if lintConfiguration == nil {
		return nil
	}
	implemented := make(map[string]bool, len(rules))
	for _, registered := range rules {
		implemented[registered.Name] = true
	}
	missing := []string{}
	for name, setting := range lintConfiguration.Rules {
		if settings.IsLinterCheck(name) || setting.Severity == settings.SeverityOff {
			continue
		}
		if !implementsConfiguredRule(name, implemented) {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	return missing
}

// implementsConfiguredRule reports whether a config entry names a rule this binary contains.
func implementsConfiguredRule(configured string, implemented map[string]bool) bool {
	if implemented[configured] {
		return true
	}
	if slash := strings.LastIndexByte(configured, '/'); slash >= 0 {
		return implemented[configured[slash+1:]]
	}
	return false
}

// wantedConfiguredRules counts the rules the config turns on, the parity line's denominator.
func wantedConfiguredRules(lintConfiguration *settings.Configuration) int {
	wanted := 0
	for name, setting := range lintConfiguration.Rules {
		if !settings.IsLinterCheck(name) && setting.Severity != settings.SeverityOff {
			wanted++
		}
	}
	return wanted
}

// writeParityCoverage says how many of the rules the config asks for this binary can actually run.
//
// The lint line reports how many rules ran, which is what this binary contains. It says nothing about
// how many were wanted, and while a port is in progress those are different numbers. A reader seeing a
// rule count has no way to learn whether the config asked for more, and the whole argument of this
// tool is that a run which checked less than it appears to must say so. Printed in full by default.
//
// The gap this closes was once wide enough to quote, and quoting it is what made the comment wrong
// within weeks: the figures drift with every rule that lands, while the reason they matter does not.
// The live numbers belong in the line this prints, which is derived, and not in a comment. This is
// the same omission the differential harness carried until `7b590f6`.
func writeParityCoverage(out *bufio.Writer, rules []rule.Entry, lintConfiguration *settings.Configuration) {
	if lintConfiguration == nil {
		return
	}
	missing := len(unportedConfiguredRules(rules, lintConfiguration))
	if missing == 0 {
		return
	}
	wanted := wantedConfiguredRules(lintConfiguration)
	fmt.Fprintf(out, "  parity: %d of %d rules the config asks for, so %d were not checked by anything here\n",
		wanted-missing, wanted, missing)
}

// lintReport is what the lint phase prints, gathered so the whole report can be written to any writer
// and every category a reader must act on can be tested to print by default.
type lintReport struct {
	Result            program.Result
	Rules             []rule.Entry
	LintConfiguration *settings.Configuration
	// WalkCost says how the walk was paid for: `in 5.64s`, or which phase walked it.
	WalkCost string
	// Details is `--coverage`: name every rule once rather than only counting them.
	Details bool
	// TrustsWithdrawn is every rule in the run whose trust a guard turned off somewhere withdraws
	// (Graph.WithdrawnTrusts).
	TrustsWithdrawn []program.WithdrawnTrust
	// NestedOffs is what each nested repository's own settings turn off for its files (nestedOffsOf).
	NestedOffs []nestedOffs
	// FindingRuntimes is, beside each of Result's findings, the runtimes whose programs made it (mergeLint), none
	// for the project's own program's; nil names none for any.
	FindingRuntimes [][]string
	// RuntimeLints is each runtime's lint walk, for its own `--verbose` line, none for a project that names no
	// runtime.
	RuntimeLints []runtimeLint

	// BaseShareLint is the project's own program's walk of the rules that read other files over the files runtimes
	// lint, for its own `--verbose` line, nil when it walked none.
	BaseShareLint *runtimeLint
	// Counts is the summary's file, rule and node counts across every program's walk (lintFileCountsOf), nil when
	// the base walk is the only one, whose coverage then says them.
	Counts *lintFileCounts
	// RepairsHeld is the repairs the fix phase held for the runtimes, said beside each one's finding.
	RepairsHeld heldRepairs
}

// writeLintReport prints the findings, the lint line, and the coverage block.
//
// Coverage prints unconditionally, alongside the verdict rather than behind a flag. A run that checked
// nothing must not be able to look like a run that found nothing, and the only way to guarantee that is
// to make the population as visible as the findings. `--coverage` widens what is named; it never
// decides whether the counts print.
//
// Mutates: invocation the lint phase's counts and gaps are the run's summary
func writeLintReport(invocation *cohereInvocation, out *bufio.Writer, report lintReport) {
	// The repairs held are counted as the findings that say so: a repair held in a file a runtime lints, which that
	// runtime does not report, has no finding to say it beside, and is no repair a person is left to make.
	repairsHeld := 0
	for index, diagnostic := range report.Result.Diagnostics {
		var runtimes []string
		if index < len(report.FindingRuntimes) {
			runtimes = report.FindingRuntimes[index]
		}
		// A finding whose fix would delete a comment says so itself, so it takes no hold of the fix phase's.
		held := heldForComments(diagnostic.WouldDelete)
		if held == (fixHeld{}) {
			held = fixHeldFor(report.RepairsHeld, diagnostic)
		}
		if held != (fixHeld{}) {
			repairsHeld++
		}
		printRuleDiagnostic(invocation, out, diagnostic, report.LintConfiguration, runtimes, held)
	}
	invocation.summary.RepairsHeld = repairsHeld
	coverage := report.Result.Coverage
	crashes := crashesFrom(coverage)
	for _, crash := range crashes {
		printCrash(invocation, out, crash)
	}
	printCrashGroups(invocation, out, crashes)
	// The account below is `--verbose`'s; the footer carries what a reader needs of it in every view.
	account := accountOutput(invocation, out)
	// With runtimes the line counts every program's walk, as the summary does: the base walk alone may have walked
	// no file.
	rulesRun, filesWalked, nodesVisited := coverage.RulesRun, coverage.FilesWalked, coverage.NodesVisited
	if counts := report.Counts; counts != nil {
		rulesRun, filesWalked, nodesVisited = counts.rules, counts.inScope+counts.typesOnly, counts.nodes
	}
	// The dash is escaped, not changed: internal/differential finds this line by it, and
	// documentation/contract/Contract.md names it as the line both languages print.
	printInvocation(
		invocation,
		accountOutput(invocation, out),
		"lint: %d findings \u2014 %d rules over %d files, %d nodes visited%s, %s%s\n",
		len(report.Result.Diagnostics),
		rulesRun,
		filesWalked,
		nodesVisited,
		nodesReplayedClause(coverage),
		report.WalkCost,
		replayedFromCache(report.Result),
	)
	printRuntimeLintLines(invocation, report.RuntimeLints, report.BaseShareLint)

	summary := classifyTypeScriptCoverage(report.Rules, coverage, report.LintConfiguration)
	summary.Notes = sumRuleNotes(report.Result.Notes)
	summary.excuseRulesThatSkippedEveryFile(coverage)
	fmt.Fprintln(account, summary.coverageCountedLine())
	fmt.Fprintln(account, summary.coverageFilesLine(report.Details))
	writeParityCoverage(account, report.Rules, report.LintConfiguration)
	writeDepartures(account, report.LintConfiguration)
	writeOverrideReasons(account, report.LintConfiguration)
	writeWithdrawnTrusts(account, report.TrustsWithdrawn)
	writeBrandMints(account, brandMintsIn(report.Result.Notes))
	writeCoverageNotes(account, summary, report.Details)
	writeUnrunRuleReferences(account, coverage.UnrunRuleReferences)

	// What the footer says of lint: the rules that ran, the files it checked fresh against those the cache
	// answered for, the nodes it walked, and the two gaps a green run must still name.
	invocation.summary.Rules = coverage.RulesRun
	invocation.summary.FilesCached = report.Result.FilesReplayed
	// The --json summary's cache.filesReplayed said 0 on every run, since nothing set it, and read as a full
	// check on runs that replayed 3,891 files (#547dhjz).
	invocation.summary.Cache.FilesReplayed = report.Result.FilesReplayed
	invocation.summary.Cache.ProjectWideRules = report.Result.DerivedRules
	// An ignored file was handed to the walk and walked by no rule, so it is not checked: a plain ignore's is in
	// no count, and one an entry keeping the type check matched is counted as types-only (#cxeq6jw).
	invocation.summary.FilesChecked = coverage.FilesWalked - coverage.FilesIgnored - report.Result.FilesReplayed
	invocation.summary.FilesInScope = coverage.FilesWalked - coverage.FilesIgnored
	invocation.summary.FilesTypesOnly = coverage.FilesTypesOnly
	invocation.summary.LintedByRulesFrom = rulesFromFilesOf(coverage.FilesNarrowed)
	invocation.summary.NestedOffs = report.NestedOffs
	invocation.summary.Gaps.Held.countInScope(invocation.summary.FilesInScope)
	invocation.summary.Nodes = coverage.NodesVisited
	invocation.summary.Findings += len(report.Result.Diagnostics)
	invocation.summary.WarningFindings += lintWarningCount(report.Result.Diagnostics, report.LintConfiguration)
	invocation.summary.Gaps.CrashedFiles = len(summary.Crashes)
	invocation.summary.Gaps.RuleCrashes = len(summary.RuleCrashes)
	invocation.summary.Gaps.Crashes = crashes
	nameCacheCrashes(invocation, out, coverage)
	invocation.summary.Skips = rulesSkippingEveryFile(summary.Notes, coverage.RulesOffered)
	// With runtimes, no one walk's coverage says what lint judged, so the counts are over every program's files.
	if counts := report.Counts; counts != nil {
		invocation.summary.Skips = counts.skips
		invocation.summary.Rules = counts.rules
		invocation.summary.FilesCached = counts.replayed
		invocation.summary.Cache.FilesReplayed = counts.replayed
		invocation.summary.FilesChecked = counts.inScope - counts.replayed
		invocation.summary.FilesInScope = counts.inScope
		invocation.summary.FilesTypesOnly = counts.typesOnly
		invocation.summary.Gaps.Held.countInScope(invocation.summary.FilesInScope)
		invocation.summary.Nodes = counts.nodes
	}
	nameStoppedRules(invocation, out, report.Result.Coverage)
	invocation.summary.Gaps.PatternTimeouts = patternTimeoutsIn(report.Result.Notes)
	writePatternTimeouts(account, invocation.summary.Gaps.PatternTimeouts)
	declineRunCacheOnPatternTimeouts(invocation, invocation.summary.Gaps.PatternTimeouts)
	declineRunCacheOnTypesThatRanOut(invocation, report.Result.Coverage)
	invocation.summary.Gaps.CompilationUndecided = compilationUndecidedIn(report.Result.Notes)
	writeCompilationUndecided(account, invocation.summary.Gaps.CompilationUndecided)
}

// compilationUndecidedIn gathers, from every file's notes, each site a rule left unjudged because the port could
// not decide whether React Compiler compiles it (rule.Context.CompilationUndecided), sorted by file, position and
// rule so the account reads the same way every run.
func compilationUndecidedIn(notes map[string]program.RuleNotes) []compilationUndecidedSite {
	var sites []compilationUndecidedSite
	for fileName, fileNotes := range notes {
		for ruleName, counts := range fileNotes {
			for key := range counts {
				undecided, isUndecided := strings.CutPrefix(key, rule.CompilationUndecidedNotePrefix)
				if !isUndecided {
					continue
				}
				position, reason, _ := strings.Cut(undecided, " ")
				lineText, columnText, _ := strings.Cut(position, ":")
				// Ignored: the key is rule.Context.CompilationUndecided's own, `<line>:<column> <reason>`, so a
				// line that fails to parse reads as 0 rather than dropping the site from the account.
				line, _ := strconv.Atoi(lineText)
				// Ignored: as the line's, a column that fails to parse reads as 0 and the site is still named.
				column, _ := strconv.Atoi(columnText)
				sites = append(sites, compilationUndecidedSite{
					Rule:   ruleName,
					Path:   fileName,
					Line:   line,
					Column: column,
					Reason: reason,
				})
			}
		}
	}
	sort.Slice(sites, func(left, right int) bool {
		if sites[left].Path != sites[right].Path {
			return sites[left].Path < sites[right].Path
		}
		if sites[left].Line != sites[right].Line {
			return sites[left].Line < sites[right].Line
		}
		if sites[left].Column != sites[right].Column {
			return sites[left].Column < sites[right].Column
		}
		if sites[left].Rule != sites[right].Rule {
			return sites[left].Rule < sites[right].Rule
		}
		return sites[left].Reason < sites[right].Reason
	})
	return sites
}

// writeCompilationUndecided names each site a rule left unjudged for an undecided compilation, one line each with
// its file, line and column, the rule and the reason, so no such site passes as checked.
func writeCompilationUndecided(out *bufio.Writer, sites []compilationUndecidedSite) {
	for _, site := range sites {
		fmt.Fprintf(out, "  compilation undecided: %s:%d:%d left unjudged by %s: %s\n",
			site.Path, site.Line, site.Column, site.Rule, site.Reason)
	}
}

// declineRunCacheOnPatternTimeouts keeps a run any pattern ran out of time in out of the run cache, as the findings
// cache keeps the file out (program.patternTimedOut): the rule acted on a stand-in for the pattern's answer, and a
// match that ran past its bound is one run's accident. Replayed, the stand-in and its gap would read as the tree's
// verdict until something it reads changed (#s4dy4e0).
func declineRunCacheOnPatternTimeouts(invocation *cohereInvocation, timeouts []patternTimeout) {
	if len(timeouts) > 0 {
		declineRunCache(invocation, "a pattern ran out of time")
	}
}

// patternTimeoutsIn gathers, from every file's notes, each pattern a rule noted as running past esregexp.MatchTimeout
// there (rule.Context.PatternTimedOut), sorted by file, rule and pattern so the gap reads the same way every run.
func patternTimeoutsIn(notes map[string]program.RuleNotes) []patternTimeout {
	var timeouts []patternTimeout
	for fileName, fileNotes := range notes {
		for ruleName, counts := range fileNotes {
			for key, count := range counts {
				if pattern, timedOut := strings.CutPrefix(key, rule.PatternTimedOutNotePrefix); timedOut {
					timeouts = append(
						timeouts,
						patternTimeout{Rule: ruleName, Pattern: pattern, Path: fileName, Count: count},
					)
				}
			}
		}
	}
	sort.Slice(timeouts, func(left, right int) bool {
		if timeouts[left].Path != timeouts[right].Path {
			return timeouts[left].Path < timeouts[right].Path
		}
		if timeouts[left].Rule != timeouts[right].Rule {
			return timeouts[left].Rule < timeouts[right].Rule
		}
		return timeouts[left].Pattern < timeouts[right].Pattern
	})
	return timeouts
}

// writePatternTimeouts names each pattern that ran out of time, with its rule, its file and how often, so the
// footer's count can be acted on: a pattern its user wrote that backtracks without end is the usual cause, and the
// rule's answer there stood in for the pattern's.
func writePatternTimeouts(out *bufio.Writer, timeouts []patternTimeout) {
	for _, timeout := range timeouts {
		fmt.Fprintf(
			out,
			"  pattern timed out: %s: %s's %s ran past %s %s, so the rule acted on a stand-in for its answer\n",
			timeout.Path,
			timeout.Rule,
			timeout.Pattern,
			esregexp.MatchTimeout,
			counted(timeout.Count, "time", "times"),
		)
	}
}

// writeUnrunRuleReferences notes the rules disable comments named that cohere doesn't run, under
// --verbose. They are real rules, a core rule cohere hasn't ported or another plugin's, so a directive
// naming one is a note rather than a finding (#v1ah2qq): it silences nothing here, and a repository
// written for ESLint carries many. Most named first, each with how many comments named it.
func writeUnrunRuleReferences(out *bufio.Writer, references map[string]int) {
	if len(references) == 0 {
		return
	}
	names := make([]string, 0, len(references))
	total := 0
	for name, count := range references {
		names = append(names, name)
		total += count
	}
	sort.Slice(names, func(first, second int) bool {
		if references[names[first]] != references[names[second]] {
			return references[names[first]] > references[names[second]]
		}
		return names[first] < names[second]
	})
	named := make([]string, 0, len(names))
	for _, name := range names {
		named = append(named, fmt.Sprintf("%s %d", name, references[name]))
	}
	fmt.Fprintf(out, "  directives: %s cohere doesn't run, which silences nothing here: %s\n",
		counted(total, "disable comment names a rule", "disable comments name rules"), strings.Join(named, ", "))
}

// writeDepartures names every rule a config sets differently from a file it extends, with the reason it
// gave, on every run and by default.
//
// A departure is a project choosing to differ from the ruling it extends (#rkm5a31). Loading already refuses
// one with no reason; printing it is what stops a reasoned one becoming a quiet allowance, because a
// reader of any run can see each place the project and the file it extends disagree and judge whether the reason
// still holds.
//
// Each nested repository's departures follow the run's, named by the repository whose files they judge (#r1wsj43),
// but for a set's the run's own lines already say word for word.
func writeDepartures(out *bufio.Writer, lintConfiguration *settings.Configuration) {
	if lintConfiguration == nil {
		return
	}
	said := map[string]bool{}
	writeDeparturesOf(out, lintConfiguration, lintConfiguration.Root, "", said)
	for _, nested := range lintConfiguration.Nested() {
		writeDeparturesOf(out, nested.Configuration, lintConfiguration.Root,
			" in "+relativeWhereBelow(lintConfiguration.Root, nested.Directory), said)
	}
}

// writeDeparturesOf is writeDepartures for one configuration, its files named from root, each line's label followed
// by where, which names a nested repository and is empty for the run's own. said is what the run's own lines said,
// filled by the run's and read by each nested repository's, which leaves out a set's departure said there already.
//
// Mutates: said the run's own lines fill it, so each nested repository's leaves out what they said
func writeDeparturesOf(
	out *bufio.Writer,
	configuration *settings.Configuration,
	root string,
	where string,
	said map[string]bool,
) {
	names := make([]string, 0, len(configuration.Departures))
	for name := range configuration.Departures {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		departure := configuration.Departures[name]
		file := departure.File
		if relative, relativePathError := filepath.Rel(root, departure.File); relativePathError == nil {
			file = relative
		}
		body := fmt.Sprintf("%s is set differently in %s from the ruling it extends: %s", name, file, departure.Reason)
		if where == "" {
			said[body] = true
		} else if settings_file.IsSet(departure.File) && said[body] {
			continue
		}
		fmt.Fprintf(out, "  departure%s: %s\n", where, body)
	}
}

// writeOverrideReasons names every override that gave a reason, with the rules it sets and the reason,
// on every run and by default. A scoped override needs no reason, so one that gives a reason is usually
// standing in for unfinished work, and printing it keeps that work in front of whoever reads a run until
// the override can go.
//
// Each nested repository's follow the run's, named by the repository whose files they judge (#r1wsj43), but for a
// set's the run's own lines already say word for word, and then its own chain's reasons for each rule it turns off at
// top level, which no override line says.
func writeOverrideReasons(out *bufio.Writer, lintConfiguration *settings.Configuration) {
	if lintConfiguration == nil {
		return
	}
	said := map[string]bool{}
	writeOverrideReasonsOf(out, lintConfiguration, lintConfiguration.Root, "", said)
	for _, nested := range lintConfiguration.Nested() {
		where := relativeWhereBelow(lintConfiguration.Root, nested.Directory)
		writeOverrideReasonsOf(out, nested.Configuration, lintConfiguration.Root, " in "+where, said)
		writeOwnOffReasons(out, nested.Configuration, lintConfiguration.Root, where)
	}
}

// writeOwnOffReasons names each rule configuration turns off at top level by a file of its own chain, never a set,
// with the reason that file gave: `off in libraries/base: adamic/no-type-predicate by libraries/base/Cohere.ts: ...`.
func writeOwnOffReasons(out *bufio.Writer, configuration *settings.Configuration, root string, where string) {
	names := make([]string, 0, len(configuration.OffReasons))
	for name, offReason := range configuration.OffReasons {
		if !settings_file.IsSet(offReason.File) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		offReason := configuration.OffReasons[name]
		fmt.Fprintf(out, "  off in %s: %s by %s: %s\n", where, name, relativeWhereBelow(root, offReason.File),
			offReason.Reason)
	}
}

// writeOverrideReasonsOf is writeOverrideReasons for one configuration, its files named from root, each line's label
// followed by where, which names a nested repository and is empty for the run's own. said is as writeDeparturesOf
// reads it.
//
// Mutates: said the run's own lines fill it, so each nested repository's leaves out what they said
func writeOverrideReasonsOf(
	out *bufio.Writer,
	configuration *settings.Configuration,
	root string,
	where string,
	said map[string]bool,
) {
	for _, override := range configuration.Overrides {
		if override.Reason == "" {
			continue
		}
		file := override.File
		if relative, relativePathError := filepath.Rel(root, override.File); relativePathError == nil {
			file = relative
		}
		names := make([]string, 0, len(override.Rules))
		for name, setting := range override.Rules {
			names = append(names, name+" "+setting.Severity.String())
		}
		sort.Strings(names)
		// A narrowing says what it narrows to first, since that is what turns every other rule off.
		var says []string
		if override.RulesFrom != nil {
			says = append(says, "narrows lint to "+strings.Join(override.RulesFrom, ", ")+" alone")
		}
		if len(names) > 0 || override.RulesFrom == nil {
			says = append(says, "sets "+strings.Join(names, ", "))
		}
		body := fmt.Sprintf("%s in %s %s: %s", strings.Join(override.Files, ", "), file, strings.Join(says, " and "),
			override.Reason)
		if where == "" {
			said[body] = true
		} else if settings_file.IsSet(override.File) && said[body] {
			continue
		}
		fmt.Fprintf(out, "  override%s: %s\n", where, body)
	}
}

// writeWithdrawnTrusts names each trust a guard withdraws, once, with the first linted file the settings turn the
// guard off for and the override that does it (#pcdwwnr). One override for one file withdraws a trust in every file,
// so a count that grew after it would otherwise read as the settings failing to merge.
func writeWithdrawnTrusts(out *bufio.Writer, withdrawn []program.WithdrawnTrust) {
	for _, trust := range withdrawn {
		fmt.Fprintf(out, "  trust withdrawn: %s trusts %s to be on for every linted file, and the settings turn it "+
			"off for %s\n", trust.Rule, trust.Guard, trust.Off.Where())
	}
}

// brandMint is one cast a rule admitted as a brand's mint (rule.Context.BrandMinted): where it is and what it mints.
type brandMint struct {
	Rule   string
	Path   string
	Line   int
	Column int
	Brand  string
}

// brandMintsIn gathers, from every file's notes, each mint a rule admitted, sorted by file, position and rule so the
// account reads the same way every run.
func brandMintsIn(notes map[string]program.RuleNotes) []brandMint {
	var mints []brandMint
	for fileName, fileNotes := range notes {
		for ruleName, counts := range fileNotes {
			for key := range counts {
				minted, isMint := strings.CutPrefix(key, rule.BrandMintedNotePrefix)
				if !isMint {
					continue
				}
				separator := strings.LastIndex(minted, rule.BrandMintedPositionSeparator)
				if separator < 0 {
					continue
				}
				lineText, columnText, _ := strings.Cut(minted[separator+len(rule.BrandMintedPositionSeparator):], ":")
				// Ignored: the key is rule.Context.BrandMinted's own, `<brand> at <line>:<column>`, so a line that
				// fails to parse reads as 0 rather than dropping the mint from the account.
				line, _ := strconv.Atoi(lineText)
				// Ignored: as the line's, a column that fails to parse reads as 0 and the mint is still named.
				column, _ := strconv.Atoi(columnText)
				mints = append(mints, brandMint{
					Rule:   ruleName,
					Path:   fileName,
					Line:   line,
					Column: column,
					Brand:  minted[:separator],
				})
			}
		}
	}
	sort.Slice(mints, func(left, right int) bool {
		if mints[left].Path != mints[right].Path {
			return mints[left].Path < mints[right].Path
		}
		if mints[left].Line != mints[right].Line {
			return mints[left].Line < mints[right].Line
		}
		if mints[left].Column != mints[right].Column {
			return mints[left].Column < mints[right].Column
		}
		return mints[left].Rule < mints[right].Rule
	})
	return mints
}

// writeBrandMints names each mint a rule admitted, one line each with its file, line and column, so a program that
// means to mint a brand in one place can count its mints from the account (#gvecn08). A mint is the one claim about a
// branded value no check holds, and the one module that makes it is the seal, so a second line is the thing to read.
func writeBrandMints(out *bufio.Writer, mints []brandMint) {
	for _, mint := range mints {
		fmt.Fprintf(out, "  brand minted: %s:%d:%d mints %s, which %s admits in the module that declares it\n",
			mint.Path, mint.Line, mint.Column, mint.Brand, mint.Rule)
	}
}

// writeCoverageNotes is the part of the coverage block after the two counted lines: crashed files in
// full, then the rules that need action by default or every rule once with details.
func writeCoverageNotes(out *bufio.Writer, summary coverageSummary, details bool) {
	for _, crash := range summary.Crashes {
		writeCrashedNote(out, crash)
	}
	for _, crash := range summary.RuleCrashes {
		writeCrashedNote(out, runCrash{Path: crash.File, Rule: crash.Rule, Cause: crash.Cause})
	}
	if details {
		writeCoverageDetails(out, summary)
		return
	}
	// A skip is named by default, not only under --coverage: a rule that declined every file is the case
	// no other line shows, since it still counts as having run (#pa7k7zv).
	skips, _ := splitRuleSkips(summary.Notes)
	for _, line := range skipLines(skips) {
		fmt.Fprintf(out, "  skipped: %s\n", line)
	}
	if offWithoutReason := summary.offWithoutReasonCount(); offWithoutReason > 0 {
		fmt.Fprintf(
			out,
			"  off with no reason: %d rule%s your settings turn off without saying why; cohere --coverage names them\n",
			offWithoutReason,
			plural(offWithoutReason),
		)
	}
	for _, entry := range summary.Entries {
		if !entry.NeedsAction {
			continue
		}
		fmt.Fprintf(
			out,
			"  no listener: rule %s was %s and registered no listener on any, and it declares no reason it may (answering in Run, or declining files it is not about), so it checked nothing\n",
			entry.Name,
			strings.Join(entry.Details, ", "),
		)
	}
}

// nodesReplayedClause is the lint line's account of the nodes the cache answered for, which this run did not
// walk: ", 2,360,633 more covered by replay". Empty when the walk covered every node itself.
func nodesReplayedClause(coverage program.Coverage) string {
	if coverage.NodesReplayed == 0 {
		return ""
	}
	return fmt.Sprintf(", %d more covered by replay", coverage.NodesReplayed)
}

// replayedFromCache says how much of a verdict was remembered rather than walked, so a reader can always
// tell the two apart, and how many replayed files ran type-aware rules again because something they import
// changed: content-keyed rules on every importer of a changed file, shape-keyed ones only where a shape
// changed. The design-system rules are counted apart, since a stylesheet re-runs them too, and so are the derived
// ones, re-run by the program-wide data their fingerprint covers. The files an earlier walk of this very run judged,
// before a fix, are named apart, since no cache remembered those. Empty when nothing was replayed.
func replayedFromCache(result program.Result) string {
	var from []string
	if result.FilesReplayed > 0 {
		from = append(from, fmt.Sprintf("%d of %d files replayed from cache", result.FilesReplayed,
			result.Coverage.FilesWalked))
	}
	if len(result.KeptFiles) > 0 {
		from = append(from, fmt.Sprintf("%d of %d files kept as this run judged them before its fixes",
			len(result.KeptFiles), result.Coverage.FilesWalked))
	}
	if len(from) == 0 {
		return ""
	}
	replayed := "; " + strings.Join(from, " and ")
	if result.TypeAwareRerun > 0 || result.ShapeKeyedRerun > 0 {
		replayed += fmt.Sprintf(
			" (type-aware rules ran again on %d of them, shape-keyed on %d)",
			result.TypeAwareRerun,
			result.ShapeKeyedRerun,
		)
	}
	if result.DesignSystemRerun > 0 {
		replayed += fmt.Sprintf(" (design-system rules ran again on %d of them)", result.DesignSystemRerun)
	}
	if result.DerivedRerun > 0 {
		replayed += fmt.Sprintf(" (derived rules ran again on %d of them)", result.DerivedRerun)
	}
	return replayed
}
