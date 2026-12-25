package documentation_data

import (
	"bytes"
	"encoding/json"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/bench_results"
	"github.com/system-inc/cohere/internal/documentation_data/capture"
	"github.com/system-inc/cohere/internal/documentation_data/paths"
	golanguagerules "github.com/system-inc/cohere/internal/go_language/rules"
	"github.com/system-inc/cohere/internal/rule_names"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/library_sets"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// moduleRoot is the directory the generated paths are relative to: go test runs in the package's own
// directory, two below it.
const moduleRoot = "../.."

func sourceInputs(test *testing.T) Inputs {
	test.Helper()
	inputs, sourceInputsError := SourceInputs(moduleRoot)
	if sourceInputsError != nil {
		test.Fatal(sourceInputsError)
	}
	return inputs
}

func built(test *testing.T, inputs Inputs) map[string][]byte {
	test.Helper()
	files, buildError := Build(inputs)
	if buildError != nil {
		test.Fatal(buildError)
	}
	return files
}

func staleAgainstCommitted(test *testing.T, files map[string][]byte) []string {
	test.Helper()
	stale, staleError := Stale(moduleRoot, files)
	if staleError != nil {
		test.Fatal(staleError)
	}
	return stale
}

// TestTheRenderedFilesAreCurrent: documentation/generated and what Build writes in internal/rule_names are what Build
// renders now from the committed examples, every file but cli.json, which needs the binary built. It is
// -check-rendering's depth: the examples themselves are recaptured only by the generator's -check, which takes minutes
// and runs in the release's module check.
func TestTheRenderedFilesAreCurrent(test *testing.T) {
	test.Parallel()
	if stale := staleAgainstCommitted(test, built(test, sourceInputs(test))); len(stale) > 0 {
		test.Errorf("stale: %v; run go run ./internal/documentation_data/tools/generate", stale)
	}
}

// TestTheRuleNamesPackageHoldsTheRenderedRuleNames: internal/rule_names is the Go file Build writes for
// cohere-go's file-name rule and the folder check, which read every language's rule names because cohere-go can't link
// the TypeScript registry (#2xt6v5r). TestTheRenderedFilesAreCurrent holds that file to what Build renders now, as it
// holds documentation/generated, and this holds the compiled names to the rows of rules.json, in its order, so the two
// renderings can never disagree.
func TestTheRuleNamesPackageHoldsTheRenderedRuleNames(test *testing.T) {
	test.Parallel()
	var rendered struct {
		Rules []struct {
			Name string `json:"name"`
		} `json:"rules"`
	}
	if decodeError := json.Unmarshal(built(test, sourceInputs(test))[paths.RulesPath], &rendered); decodeError != nil {
		test.Fatal(decodeError)
	}
	names := make([]string, 0, len(rendered.Rules))
	for _, entry := range rendered.Rules {
		names = append(names, entry.Name)
	}
	if compiled := rule_names.RuleNames(); !slices.Equal(compiled, names) {
		test.Errorf(
			"rule_names.RuleNames holds %d names and Build renders %d; run go run %s",
			len(compiled),
			len(names),
			"./internal/documentation_data/tools/generate",
		)
	}
}

// unregisteredEntry is a rule that takes no options, as the registry would hold it, for a test that adds it to
// the inputs without registering it in the process-wide catalog. Its Run is written here, so it reads as a rule
// of this package.
func unregisteredEntry(test *testing.T, name string) rule.Entry {
	test.Helper()
	entry, entryError := rule.EntryOf(rule.Registration[rule.NoOptions]{Rule: rule.Rule[rule.NoOptions]{
		Name: name,
		Run:  func(rule.Context, rule.Given[rule.NoOptions]) rule.Listeners { return nil },
	}})
	if entryError != nil {
		test.Fatalf("making the entry for %s: %v", name, entryError)
	}
	return entry
}

// TestCheckSeesARegistryChange is -check's contract for the registry, in both directions: the committed
// files pass as they are, and fail once a rule is removed or added.
func TestCheckSeesARegistryChange(test *testing.T) {
	test.Parallel()
	inputs := sourceInputs(test)
	if stale := staleAgainstCommitted(test, built(test, inputs)); len(stale) > 0 {
		test.Fatalf("the committed files are already stale (%v), so a change could not be told apart", stale)
	}

	removed := inputs
	removed.Registrations = inputs.Registrations[1:]
	if stale := staleAgainstCommitted(test, built(test, removed)); !slices.Contains(stale, paths.RulesPath) {
		test.Errorf(
			"removing %s from the registry left rules.json current: %v",
			inputs.Registrations[0].Name,
			stale,
		)
	}

	added := inputs
	added.Registrations = append(
		slices.Clone(inputs.Registrations),
		unregisteredEntry(test, "nexus/consistency-no-docs-data-test-rule"),
	)
	if stale := staleAgainstCommitted(test, built(test, added)); !slices.Contains(stale, paths.RulesPath) {
		test.Errorf("adding a rule to the registry left rules.json current: %v", stale)
	}
}

// TestCheckSeesATierChange: a rule set resolving differently makes sets.json and rules.json stale.
func TestCheckSeesATierChange(test *testing.T) {
	test.Parallel()
	inputs := sourceInputs(test)
	changedSet := inputs.SetNames[0]
	var changedRule string
	loadSet := inputs.LoadSet
	inputs.LoadSet = func(name string) (*settings.Configuration, error) {
		resolved, loadSetError := loadSet(name)
		if loadSetError != nil || name != changedSet {
			return resolved, loadSetError
		}
		names := make([]string, 0, len(resolved.Rules))
		for ruleName := range resolved.Rules {
			names = append(names, ruleName)
		}
		sort.Strings(names)
		changedRule = names[0]
		setting := resolved.Rules[changedRule]
		setting.Severity = settings.SeverityError
		if resolved.Rules[changedRule].Severity == settings.SeverityError {
			setting.Severity = settings.SeverityWarn
		}
		resolved.Rules[changedRule] = setting
		return resolved, nil
	}
	stale := staleAgainstCommitted(test, built(test, inputs))
	for _, path := range []string{paths.SetsPath, paths.RulesPath} {
		if !slices.Contains(stale, path) {
			test.Errorf("changing %s's severity in %s left %s current: %v", changedRule, changedSet, path, stale)
		}
	}
}

// TestEveryRegisteredRuleHasOneRow: rules.json names every rule each language registers exactly once, under
// that language's language, and nothing else. The Swift registry is read from swift_language/Rules.json, which a
// Swift test holds to cohere-swift's registry.
func TestEveryRegisteredRuleHasOneRow(test *testing.T) {
	test.Parallel()
	committed, readError := os.ReadFile(filepath.Join(moduleRoot, paths.RulesPath))
	if readError != nil {
		test.Fatal(readError)
	}
	var rules Rules
	if decodeError := json.Unmarshal(committed, &rules); decodeError != nil {
		test.Fatal(decodeError)
	}
	swiftRegistry, readError := os.ReadFile(filepath.Join(moduleRoot, "swift_language", "Rules.json"))
	if readError != nil {
		test.Fatal(readError)
	}
	var swiftEntries []struct {
		Name string `json:"name"`
	}
	if decodeError := json.Unmarshal(swiftRegistry, &swiftEntries); decodeError != nil {
		test.Fatal(decodeError)
	}
	registered := map[string][]string{"TypeScript": registry.Names(), "Go": {}}
	for _, entry := range swiftEntries {
		registered["Swift"] = append(registered["Swift"], entry.Name)
	}
	for _, goRule := range golanguagerules.All() {
		registered["Go"] = append(registered["Go"], goRule.Name)
	}

	rows := map[string]map[string]int{}
	for _, row := range rules.Rules {
		if rows[row.Language] == nil {
			rows[row.Language] = map[string]int{}
		}
		rows[row.Language][row.Name]++
	}
	// Go is held to its registry in both directions like the others, but is not refused when empty: its
	// rules arrive one unit at a time, and until the first does, zero Go rows is the true answer. The
	// vacuity guard stays on the two languages that have always registered rules.
	for _, language := range []string{"TypeScript", "Swift", "Go"} {
		if len(registered[language]) == 0 && language != "Go" {
			test.Fatalf("no %s rule is registered, so the rows were checked against nothing", language)
		}
		names := map[string]bool{}
		for _, name := range registered[language] {
			names[name] = true
			if rows[language][name] != 1 {
				test.Errorf(
					"%s is a registered %s rule and has %d %s rows in rules.json",
					name,
					language,
					rows[language][name],
					language,
				)
			}
		}
		for name := range rows[language] {
			if !names[name] {
				test.Errorf("rules.json has a %s row for %s, which that language does not register", language, name)
			}
		}
	}
	for language := range rows {
		if registered[language] == nil {
			test.Errorf("rules.json has rows in %s, which no language registers", language)
		}
	}
	if rules.Count != len(rules.Rules) {
		test.Errorf("rules.json says count %d over %d rows", rules.Count, len(rules.Rules))
	}
}

// swiftRegistryEntry is one rule in swift_language/Rules.json, every field Build reads and every field the file holds,
// since Build refuses one it does not know: so an entry decoded here and encoded again is the entry the file
// wrote.
type swiftRegistryEntry struct {
	Name         string `json:"name"`
	Origin       string `json:"origin"`
	UpstreamName string `json:"upstreamName,omitempty"`
	TypeAware    bool   `json:"typeAware"`
}

// TestCheckSeesASwiftRegistryChange: a Swift rule removed from swift_language/Rules.json makes rules.json stale, and
// a Swift rule with an unknown origin, a misnamed rule of our own, or a verdict naming a missing Swift rule
// refuses the build.
func TestCheckSeesASwiftRegistryChange(test *testing.T) {
	test.Parallel()
	inputs := sourceInputs(test)
	if stale := staleAgainstCommitted(test, built(test, inputs)); len(stale) > 0 {
		test.Fatalf("the committed files are already stale (%v), so a change could not be told apart", stale)
	}
	// Read as Build reads it, refusing a field the entry does not name, so a field added to the file fails
	// here rather than vanishing from every changed copy below.
	var entries []swiftRegistryEntry
	if decodeError := rule.UnmarshalOptions(inputs.SwiftRules, &entries); decodeError != nil {
		test.Fatal(decodeError)
	}
	withEntries := func(change func([]swiftRegistryEntry) []swiftRegistryEntry) Inputs {
		encoded, encodeError := json.Marshal(change(slices.Clone(entries)))
		if encodeError != nil {
			test.Fatal(encodeError)
		}
		changed := inputs
		changed.SwiftRules = encoded
		return changed
	}

	removed := withEntries(func(entries []swiftRegistryEntry) []swiftRegistryEntry {
		// The last row, so a rule no verdict needs is the likelier one removed; a verdict-carrying rule
		// would refuse the build instead, which is the case below.
		for index := len(entries) - 1; index >= 0; index-- {
			if entries[index].Origin != ownOrigin {
				return append(entries[:index], entries[index+1:]...)
			}
		}
		test.Fatal("no ported Swift rule to remove")
		return nil
	})
	if stale := staleAgainstCommitted(test, built(test, removed)); !slices.Contains(stale, paths.RulesPath) {
		test.Errorf("removing a Swift rule left rules.json current: %v", stale)
	}

	for name, change := range map[string]func([]swiftRegistryEntry) []swiftRegistryEntry{
		"an unknown origin": func(entries []swiftRegistryEntry) []swiftRegistryEntry {
			entries[0].Origin = "swiftlint-ish"
			return entries
		},
		"one of our own rules outside the scheme": func(entries []swiftRegistryEntry) []swiftRegistryEntry {
			return append(entries, swiftRegistryEntry{
				Name:      swiftNamespace + "/docs-data-test-rule",
				Origin:    ownOrigin,
				TypeAware: false,
			})
		},
		"a verdict naming a missing Swift rule": func(entries []swiftRegistryEntry) []swiftRegistryEntry {
			for index, entry := range entries {
				if entry.Name == swiftNamespace+"/consistency-no-bare-throw" {
					return append(entries[:index], entries[index+1:]...)
				}
			}
			test.Fatal("the bare-throw rule, which a verdict names, is not in swift_language/Rules.json")
			return nil
		},
	} {
		if _, buildError := Build(withEntries(change)); buildError == nil {
			test.Errorf("%s built", name)
		}
	}
}

// TestEveryOwnRuleFollowsTheNamingScheme: every rule of our own builds with a category and no port carries
// one, and one of our own rules registered under a name outside the scheme refuses the build.
func TestEveryOwnRuleFollowsTheNamingScheme(test *testing.T) {
	test.Parallel()
	inputs := sourceInputs(test)
	var rules Rules
	if decodeError := json.Unmarshal(built(test, inputs)[paths.RulesPath], &rules); decodeError != nil {
		test.Fatal(decodeError)
	}
	own := 0
	for _, row := range rules.Rules {
		switch {
		case row.Origin == ownOrigin && row.Category == "":
			test.Errorf("%s is one of our own rules, with no category", row.Name)
		case row.Origin != ownOrigin && row.Category != "":
			test.Errorf("%s is a port and carries the category %q", row.Name, row.Category)
		}
		if row.Origin == ownOrigin {
			own++
		}
	}
	if own == 0 {
		test.Fatal("none of our own rules was built, so the scheme was checked against nothing")
	}

	misnamed := inputs
	misnamed.Registrations = append(
		slices.Clone(inputs.Registrations),
		unregisteredEntry(test, "nexus/docs-data-test-rule"),
	)
	if _, buildError := Build(
		misnamed,
	); buildError == nil || !strings.Contains(buildError.Error(), "nexus/docs-data-test-rule") {
		test.Errorf("one of our own rules named outside the scheme built: %v", buildError)
	}
}

// TestBuildIsDeterministic: two builds give the same bytes, so a regeneration diffs to nothing.
func TestBuildIsDeterministic(test *testing.T) {
	test.Parallel()
	inputs := sourceInputs(test)
	first, second := built(test, inputs), built(test, inputs)
	if len(first) != len(second) {
		test.Fatalf("%d files, then %d", len(first), len(second))
	}
	for path, contents := range first {
		if !bytes.Equal(contents, second[path]) {
			test.Errorf("%s differs between two builds", path)
		}
	}
}

// TestEveryFieldHasASourceNote: rules.json says where each field of a row comes from, and names no field
// a row does not have.
func TestEveryFieldHasASourceNote(test *testing.T) {
	test.Parallel()
	encoded, encodeError := json.Marshal(
		RuleRow{Options: &RuleOptions{}, Swift: &SwiftVerdict{}, Sets: []RuleSetSeverity{{}}, MessageIds: []string{""},
			Namespace: "-", UpstreamName: "-", Aliases: []string{""}, Category: "-", FixKind: "-",
			TypeScriptRules: []string{""}},
	)
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	var fields map[string]json.RawMessage
	if decodeError := json.Unmarshal(encoded, &fields); decodeError != nil {
		test.Fatal(decodeError)
	}
	for field := range fields {
		if ruleSourceNotes[field] == "" {
			test.Errorf("rules.json rows carry %q and sourceNotes does not say where it comes from", field)
		}
	}
	for field := range ruleSourceNotes {
		if _, present := fields[field]; !present {
			test.Errorf("sourceNotes describes %q, which a row does not carry", field)
		}
	}
}

// TestTheHelpParserReadsWhatTheFlagPackageWrites: a flag set with every shape the binary uses, printed by
// the flag package itself, parses back to exactly what the set holds.
func TestTheHelpParserReadsWhatTheFlagPackageWrites(test *testing.T) {
	test.Parallel()
	set := flag.NewFlagSet("cohere", flag.ContinueOnError)
	set.String("tsconfig", "tsconfig.json", "the tsconfig, quoted \"here\"")
	set.String("directory", "", "the root (default: the nearest tsconfig.json)")
	set.Bool("fix", false, "apply fixes only")
	set.Bool("on", true, "a boolean that defaults on")
	set.Int("fix-passes", 10, "how many passes")
	set.Duration("wait", 2*time.Second, "how long")
	set.String("profile", "", "write a profile to `file`, for pprof")
	set.String("explain", "", "a usage that runs\nonto a second line")

	var printed bytes.Buffer
	set.SetOutput(&printed)
	set.PrintDefaults()
	_, parsed, parseFlagHelpError := parseFlagHelp(printed.Bytes())
	if parseFlagHelpError != nil {
		test.Fatalf("%v\n%s", parseFlagHelpError, printed.String())
	}

	var want []CommandLineInterfaceFlag
	set.VisitAll(func(each *flag.Flag) {
		argument, usage := flag.UnquoteUsage(each)
		entry := CommandLineInterfaceFlag{Name: each.Name, Argument: argument, Usage: usage}
		if !map[string]bool{"": true, "false": true, "0": true, "0s": true}[each.DefValue] {
			entry.Default = each.DefValue
		}
		want = append(want, entry)
	})
	if len(parsed) != len(want) {
		test.Fatalf("parsed %d flags, the set holds %d:\n%s", len(parsed), len(want), printed.String())
	}
	for index := range want {
		if parsed[index] != want[index] {
			test.Errorf("flag %d: parsed %+v, want %+v", index, parsed[index], want[index])
		}
	}
}

// TestTheVerbHelpKeepsItsSynopsis: a verb's usage lines and summary are told apart from its flags.
func TestTheVerbHelpKeepsItsSynopsis(test *testing.T) {
	test.Parallel()
	help := "usage: cohere rename <file>:<line>:<column> <newName>\n" +
		"       cohere rename <name> <newName>\n\n" +
		"Renames a symbol.\nNothing is written without --write.\n\n" +
		"  -write\n    \tapply the rename\n"
	cli, parseCommandLineInterfaceError := parseCommandLineInterface(
		[]byte("  -fix\n    \tapply fixes only\n"),
		map[string][]byte{"rename": []byte(help)},
	)
	if parseCommandLineInterfaceError != nil {
		test.Fatal(parseCommandLineInterfaceError)
	}
	verb := cli.Verbs[0]
	if strings.Join(
		verb.Usage,
		"|",
	) != "cohere rename <file>:<line>:<column> <newName>|cohere rename <name> <newName>" {
		test.Errorf("usage %q", verb.Usage)
	}
	if verb.Summary != "Renames a symbol. Nothing is written without --write." {
		test.Errorf("summary %q", verb.Summary)
	}
	if len(verb.Flags) != 1 || verb.Flags[0].Name != "write" {
		test.Errorf("flags %+v", verb.Flags)
	}
}

// TestTheChangelogParsesEveryRelease: every release heading in CHANGELOG.md becomes one entry, and a
// second-level heading that is not a release refuses the parse.
func TestTheChangelogParsesEveryRelease(test *testing.T) {
	test.Parallel()
	changelog, readError := os.ReadFile(filepath.Join(moduleRoot, "CHANGELOG.md"))
	if readError != nil {
		test.Fatal(readError)
	}
	entries, parseChangelogError := parseChangelog(changelog)
	if parseChangelogError != nil {
		test.Fatal(parseChangelogError)
	}
	if want := strings.Count("\n"+string(changelog), "\n## "); len(entries) != want {
		test.Errorf("%d entries for %d release headings", len(entries), want)
	}
	for _, entry := range entries {
		if strings.TrimSpace(strings.Join(entry.Lines, "\n")) == "" {
			test.Errorf("%s has an empty body", entry.Version)
		}
	}
	if headingAnchor("1.0.0 (unreleased)") != "100-unreleased" {
		test.Errorf("anchor %q", headingAnchor("1.0.0 (unreleased)"))
	}
	if _, parseChangelogError := parseChangelog([]byte("# Changelog\n\n## Notes\n")); parseChangelogError == nil {
		test.Error("a second-level heading that is not a release parsed")
	}
	_, crowdedError := parseChangelog([]byte("# Changelog\n\n## 0.2\n\nBuilt with go1.27.4.\n\n" +
		"A change (#aaaaaaa).\n\n## 0.1.1 (2026-11-03)\n\nNo rule set changed.\n"))
	if crowdedError == nil || !strings.Contains(crowdedError.Error(), "-aaaaaaa.md:\n\nA change (#aaaaaaa).") {
		test.Errorf("an entry in a series' section gave %v, want a refusal with its file and its words", crowdedError)
	}
	series, parseSeriesError := parseChangelog([]byte("# Changelog\n\n## 0.2\n\nBuilt with go1.27.4.\n\n" +
		"## 0.1.1 (2026-11-03)\n\nNo rule set changed.\n"))
	if parseSeriesError != nil {
		test.Fatal(parseSeriesError)
	}
	if len(series) != 2 || series[0].Version != "0.2" || !series[0].Series || series[0].Date != "" ||
		series[0].Unreleased || series[0].Anchor != "02" ||
		!slices.Equal(series[0].Lines, []string{"Built with go1.27.4.", ""}) ||
		series[1].Series || series[1].Version != "0.1.1" {
		test.Errorf("a series heading beside a release parsed as %+v", series)
	}
}

// TestPickExamplesPrefersWhatAReaderCanRun: the shortest case run without options and without other
// files wins, a rule with an asserted fix shows its fixed source, and the message ids and fix kind cover
// every asserted case, those run with options included.
func TestPickExamplesPrefersWhatAReaderCanRun(test *testing.T) {
	test.Parallel()
	finding := func(id string, fix bool) []capture.Finding {
		return []capture.Finding{{Line: 1, Column: 1, MessageId: id, Fix: fix}}
	}
	picked, _ := PickExamples([]capture.Record{
		{
			Rule:     "r",
			File:     "a.ts",
			Source:   "x",
			Options:  json.RawMessage(`{}`),
			Outcome:  capture.OutcomeFindings,
			Findings: finding("withOptions", false),
		},
		{
			Rule:       "r",
			File:       "a.ts",
			Source:     "xx",
			OtherFiles: 1,
			Outcome:    capture.OutcomeFindings,
			Findings:   finding("other", false),
		},
		{
			Rule:        "r",
			File:        "a.ts",
			Source:      "longer one",
			Outcome:     capture.OutcomeFixed,
			Findings:    finding("fixed", true),
			FixedSource: "fixed",
		},
		{Rule: "r", File: "a.ts", Source: "xyz", Outcome: capture.OutcomeFindings, Findings: finding("plain", false)},
		{Rule: "r", File: "b.ts", Source: "clean, longer", Outcome: capture.OutcomeClean},
		{Rule: "r", File: "a.ts", Source: "clean", Outcome: capture.OutcomeClean},
	})
	examples := picked["r"]
	if examples.Firing == nil || examples.Firing.FixedSource != "fixed" {
		test.Errorf("a rule with an asserted fix should show it: %+v", examples.Firing)
	}
	if examples.Clean == nil || examples.Clean.Source != "clean" {
		test.Errorf("clean %+v", examples.Clean)
	}
	if strings.Join(examples.MessageIds(), ",") != "fixed,other,plain,withOptions" || examples.FixKind() != "fix" {
		test.Errorf("ids %v, fix kind %q", examples.MessageIds(), examples.FixKind())
	}

	unfixed, _ := PickExamples([]capture.Record{
		{Rule: "r", File: "a.ts", Source: "x", Options: json.RawMessage(`{}`), Outcome: capture.OutcomeFindings},
		{Rule: "r", File: "a.ts", Source: "xx", OtherFiles: 1, Outcome: capture.OutcomeFindings},
		{Rule: "r", File: "a.ts", Source: "xyz", Outcome: capture.OutcomeFindings},
	})
	if unfixed["r"].Firing.Source != "xyz" {
		test.Errorf("the case a reader can run as shown should win: %+v", unfixed["r"].Firing)
	}
}

// TestACaseRunWithOptionsIsNeverShown: a rule whose only asserted cases ran with options has no example,
// and its message ids still count.
func TestACaseRunWithOptionsIsNeverShown(test *testing.T) {
	test.Parallel()
	picked, withOptions := PickExamples([]capture.Record{
		{
			Rule:     "r",
			File:     "a.ts",
			Source:   "x",
			Options:  json.RawMessage(`{"Mode": "TypeAnnotation"}`),
			Outcome:  capture.OutcomeFindings,
			Findings: []capture.Finding{{MessageId: "only"}},
		},
		{
			Rule:    "r",
			File:    "a.ts",
			Source:  "y",
			Options: json.RawMessage(`{"Mode": "TypeAnnotation"}`),
			Outcome: capture.OutcomeClean,
		},
	})
	examples := picked["r"]
	if examples.Firing != nil || examples.Clean != nil {
		test.Errorf("a case run with options was shown: %+v", examples)
	}
	if strings.Join(examples.MessageIds(), ",") != "only" || withOptions != 2 {
		test.Errorf("ids %v, %d with options", examples.MessageIds(), withOptions)
	}
}

// TestPickExamplesCountsACaseOnce: one case asserted twice, as findings and then as its fixed source, or
// as findings by two tests, is counted once per outcome, and the fixed record is the one shown.
func TestPickExamplesCountsACaseOnce(test *testing.T) {
	test.Parallel()
	findings := capture.Record{
		Rule:    "r",
		File:    "a.ts",
		Source:  "x",
		Options: json.RawMessage(`{"a":1}`),
		Outcome: capture.OutcomeFindings,
	}
	_, withOptions := PickExamples([]capture.Record{findings, findings})
	if withOptions != 1 {
		test.Errorf("one case asserted twice counted %d times", withOptions)
	}

	asserted := capture.Record{Rule: "r", File: "a.ts", Source: "debugger;", Outcome: capture.OutcomeFindings,
		Findings: []capture.Finding{{MessageId: "debugger", Fix: true}}}
	fixed := asserted
	fixed.Outcome, fixed.FixedSource = capture.OutcomeFixed, "\n"
	picked, _ := PickExamples([]capture.Record{asserted, fixed, asserted})
	if picked["r"].Firing == nil || picked["r"].Firing.FixedSource != "\n" {
		test.Errorf("the fixed record should be the one shown: %+v", picked["r"].Firing)
	}
}

// TestPickExamplesReadsNothingFromTheOrder: tests that assert one source against different programs record it with
// different findings, suggestions and fixed sources, and run in parallel, so their records come in any order. Every
// order of them says the same of the rule.
func TestPickExamplesReadsNothingFromTheOrder(test *testing.T) {
	test.Parallel()
	const source = "Math.random();"
	fixable := []capture.Finding{{Line: 1, Column: 1, MessageId: "fixable", Message: "Draw it.", Fix: true}}
	suggested := []capture.Finding{{Line: 1, Column: 1, MessageId: "suggested", Message: "Draw it.", Suggestions: 1}}
	bare := []capture.Finding{{Line: 1, Column: 1, MessageId: "bare", Message: "Nothing here draws it."}}
	for _, records := range [][]capture.Record{
		{
			{Outcome: capture.OutcomeFindings, OtherFiles: 5, Findings: bare},
			{Outcome: capture.OutcomeFindings, OtherFiles: 5, Findings: suggested},
			{Outcome: capture.OutcomeFindings, OtherFiles: 4, Findings: fixable},
		},
		{
			{Outcome: capture.OutcomeFixed, OtherFiles: 5, Findings: fixable, FixedSource: "Clock.now();"},
			{Outcome: capture.OutcomeFixed, OtherFiles: 5, Findings: fixable, FixedSource: "Clock.instant();"},
			{Outcome: capture.OutcomeFixed, OtherFiles: 5, Findings: suggested, FixedSource: "Clock.now();"},
			{Outcome: capture.OutcomeFindings, OtherFiles: 5, Findings: bare},
		},
	} {
		for index := range records {
			records[index].Rule, records[index].File, records[index].Source = "r", "a.ts", source
		}
		wanted, _ := PickExamples(records)
		for _, ordered := range everyOrder(records) {
			if picked, _ := PickExamples(ordered); !reflect.DeepEqual(picked, wanted) {
				test.Errorf("the order of the records moved the rule's examples:\n%s\nthen\n%s",
					encodedExamples(test, wanted), encodedExamples(test, picked))
			}
		}
	}
}

// everyOrder is each order of records.
func everyOrder(records []capture.Record) [][]capture.Record {
	if len(records) < 2 {
		return [][]capture.Record{records}
	}
	var orders [][]capture.Record
	for index, first := range records {
		others := slices.Concat(records[:index], records[index+1:])
		for _, following := range everyOrder(others) {
			orders = append(orders, append([]capture.Record{first}, following...))
		}
	}
	return orders
}

// encodedExamples is picked as its files hold it, for a failure to show.
func encodedExamples(test *testing.T, picked map[string]Examples) string {
	test.Helper()
	encoded, encodeError := json.Marshal(picked)
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	return string(encoded)
}

// TestBenchmarksHoldEveryRecordNewestFirst: benchmarks.json is every committed record, as recorded, newest
// first, with a later record placed ahead of the committed ones.
func TestBenchmarksHoldEveryRecordNewestFirst(test *testing.T) {
	test.Parallel()
	inputs := sourceInputs(test)
	committed, readError := bench_results.Read(filepath.Join(moduleRoot, bench_results.Directory))
	if readError != nil {
		test.Fatal(readError)
	}
	if len(committed) == 0 {
		test.Fatal("bench/results holds no record, so this test would compare nothing")
	}
	later := committed[0]
	later.RecordedAt = "2999-01-01T00:00:00Z"
	inputs.Benchmarks = append(slices.Clone(committed), later)

	var benchmarks Benchmarks
	if decodeError := json.Unmarshal(built(test, inputs)[paths.BenchmarksPath], &benchmarks); decodeError != nil {
		test.Fatal(decodeError)
	}
	if len(benchmarks.Records) != len(committed)+1 {
		test.Fatalf("%d records published for %d given", len(benchmarks.Records), len(committed)+1)
	}
	if benchmarks.Records[0].RecordedAt != later.RecordedAt {
		test.Errorf("the newest record is not first: %s", benchmarks.Records[0].RecordedAt)
	}
	for index := 1; index < len(benchmarks.Records); index++ {
		if benchmarks.Records[index-1].RecordedAt < benchmarks.Records[index].RecordedAt {
			test.Errorf("records %d and %d are oldest first", index-1, index)
		}
	}
	if benchmarks.SourceNote == "" {
		test.Error("benchmarks.json says nothing about where its numbers come from")
	}
}

// TestAFiringExampleWithNoFindingRefusesTheBuild: an example shown as firing that holds no finding is refused by Build,
// with its rule named, not published for a reader to try and see nothing.
func TestAFiringExampleWithNoFindingRefusesTheBuild(test *testing.T) {
	test.Parallel()
	inputs := sourceInputs(test)
	const ruleName = "no-debugger"
	examples, isHeld := inputs.Examples[ruleName]
	if !isHeld || examples.Firing == nil || len(examples.Firing.Findings) == 0 {
		test.Fatalf("%s has no firing example with a finding, so taking it out would plant nothing", ruleName)
	}
	silenced := *examples.Firing
	silenced.Findings = nil
	examples.Firing = &silenced
	inputs.Examples = maps.Clone(inputs.Examples)
	inputs.Examples[ruleName] = examples
	if _, buildError := Build(inputs); buildError == nil || !strings.Contains(buildError.Error(), ruleName) {
		test.Errorf("a firing example with no finding was not refused by name: %v", buildError)
	}
}

// TestAnUnearnedQuietNumberRefusesTheBuild: a record whose mode claims a quiet summary its runs did not earn
// is refused by Build, not published.
func TestAnUnearnedQuietNumberRefusesTheBuild(test *testing.T) {
	test.Parallel()
	inputs := sourceInputs(test)
	committed, readError := bench_results.Read(filepath.Join(moduleRoot, bench_results.Directory))
	if readError != nil {
		test.Fatal(readError)
	}
	if len(committed) == 0 {
		test.Fatal("bench/results holds no record, so this test would plant nothing")
	}
	tampered := committed[0]
	tampered.Modes = map[bench_results.Mode]bench_results.ModeSummary{}
	for mode, summary := range committed[0].Modes {
		tampered.Modes[mode] = summary
	}
	cold := tampered.Modes[bench_results.ModeCold]
	cold.Quiet = &bench_results.QuietSummary{Count: 1, Best: 0.1, Median: 0.1, Worst: 0.1}
	tampered.Modes[bench_results.ModeCold] = cold
	inputs.Benchmarks = []bench_results.Record{tampered}
	if _, buildError := Build(inputs); buildError == nil {
		test.Error("a quiet number the runs did not earn was published")
	}
}

// Every file under documentation/generated is one the generator builds, so a file there is generated whole and never
// edited by hand, and a conflict there is settled by running the generator again (#y84h1te). A hand-written file put
// there would be overwritten by the next run, and fails here first.
func TestEveryFileUnderDocumentationDataIsGenerated(test *testing.T) {
	test.Parallel()
	files := built(test, sourceInputs(test))
	// cli.json is built from the binary's help, which these inputs leave out (Inputs.Help), and the generator
	// adds whenever it runs.
	files[paths.CommandLineInterfacePath] = nil
	directory := filepath.Join(moduleRoot, "documentation", "generated")
	walkError := filepath.WalkDir(directory, func(path string, entry os.DirEntry, pathError error) error {
		if pathError != nil || entry.IsDir() {
			return pathError
		}
		relative, relativePathError := filepath.Rel(moduleRoot, path)
		if relativePathError != nil {
			return relativePathError
		}
		if _, generated := files[filepath.ToSlash(relative)]; !generated {
			test.Errorf(
				"%s is under documentation/generated and the generator does not build it",
				filepath.ToSlash(relative),
			)
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
}

// TestTheDocumentationGeneratorOwnsWhatBuildMakes holds paths.Owned, which steward's documentation generator owns, to
// the files Build makes from the module's sources, which the generator's program writes: paths.Directory whole, since
// every file under it is one Build makes (TestEveryFileUnderDocumentationDataIsGenerated holds that), and every file
// Build makes elsewhere by name. So a file Build starts making outside that directory is owned, and so checked, rather
// than written unseen. The inputs leave out the binary's help, so Build leaves out cli.json, which is under the
// directory.
func TestTheDocumentationGeneratorOwnsWhatBuildMakes(test *testing.T) {
	test.Parallel()
	owned := map[string]bool{}
	for path := range built(test, sourceInputs(test)) {
		if strings.HasPrefix(path, paths.Directory+"/") {
			owned[paths.Directory] = true
			continue
		}
		owned[path] = true
	}
	made := slices.Sorted(maps.Keys(owned))
	if owns := slices.Sorted(slices.Values(paths.Owned())); !slices.Equal(owns, made) {
		test.Errorf("the documentation generator owns %q, and its program writes %q", owns, made)
	}
}

// A generated set's rules are its consumers' rules again (internal/settings/library_sets), so rules.json leaves it out
// of every rule's sets, and sets.json shows it by its inputs, with no rule list. Read from the committed files and
// from a fresh build alike, so neither a stale file nor the builder can name one.
func TestTheDocumentationShowsAGeneratedSetByItsInputs(test *testing.T) {
	test.Parallel()
	generated := map[string]bool{}
	for _, library := range library_sets.Libraries {
		generated[library.SetName()] = true
	}
	files := built(test, sourceInputs(test))
	for _, source := range []string{"committed", "built"} {
		rulesFile, setsFile := files[paths.RulesPath], files[paths.SetsPath]
		if source == "committed" {
			var readError error
			if rulesFile, readError = os.ReadFile(filepath.Join(moduleRoot, paths.RulesPath)); readError != nil {
				test.Fatal(readError)
			}
			if setsFile, readError = os.ReadFile(filepath.Join(moduleRoot, paths.SetsPath)); readError != nil {
				test.Fatal(readError)
			}
		}
		var rules Rules
		if decodeError := json.Unmarshal(rulesFile, &rules); decodeError != nil {
			test.Fatal(decodeError)
		}
		for _, row := range rules.Rules {
			for _, set := range row.Sets {
				if generated[set.Set] {
					test.Errorf("%s rules.json names the generated set %s for %s", source, set.Set, row.Name)
				}
			}
		}
		var sets []RuleSet
		if decodeError := json.Unmarshal(setsFile, &sets); decodeError != nil {
			test.Fatal(decodeError)
		}
		shown := 0
		for _, set := range sets {
			if !generated[set.Name] {
				continue
			}
			shown++
			named := 0
			for range listedRules(set.Rules) {
				named++
			}
			if set.Generated == nil || named > 0 || len(set.Options) > 0 || len(set.Generated.Consumers) == 0 {
				test.Errorf("%s sets.json shows %s by its rules rather than its inputs", source, set.Name)
			}
		}
		if shown != len(generated) {
			test.Errorf("%s sets.json shows %d of the %d generated sets", source, shown, len(generated))
		}
	}
}

// sets.json writes a set's rules as name lists grouped by severity, with the options beside them by rule name, and
// that shape holds every fact the loader resolves: for each set and each of its overrides, every resolved rule is
// named once, in the list of the severity it resolves to, each list in name order, with its options and only its
// own. Read from the committed file and from a fresh build alike, so neither a stale file nor the builder can drop a
// rule, move one to another severity, or lose an option.
func TestTheSetsHoldEveryResolvedRule(test *testing.T) {
	test.Parallel()
	inputs := sourceInputs(test)
	committed, readError := os.ReadFile(filepath.Join(moduleRoot, paths.SetsPath))
	if readError != nil {
		test.Fatal(readError)
	}
	setsFiles := map[string][]byte{"committed": committed, "built": built(test, inputs)[paths.SetsPath]}
	for source, setsFile := range setsFiles {
		var sets []RuleSet
		if decodeError := json.Unmarshal(setsFile, &sets); decodeError != nil {
			test.Fatal(decodeError)
		}
		if len(sets) != len(inputs.SetNames) {
			test.Errorf("%s sets.json holds %d sets, and cohere carries %d", source, len(sets), len(inputs.SetNames))
		}
		compared := 0
		for _, set := range sets {
			// A generated set carries no rules, which TestTheDocumentationShowsAGeneratedSetByItsInputs holds.
			if set.Generated != nil {
				continue
			}
			resolved, loadSetError := inputs.LoadSet(set.Name)
			if loadSetError != nil {
				test.Fatal(loadSetError)
			}
			holdsTheResolvedRules(test, source+" "+set.Name, set.Rules, set.Options, resolved.Rules)
			if len(set.Overrides) != len(resolved.Overrides) {
				test.Errorf(
					"%s %s has %d overrides, and it resolves %d",
					source,
					set.Name,
					len(set.Overrides),
					len(resolved.Overrides),
				)
				continue
			}
			for index, override := range resolved.Overrides {
				holdsTheResolvedRules(
					test,
					source+" "+set.Name+"'s override from "+override.File,
					set.Overrides[index].Rules,
					set.Overrides[index].Options,
					override.Rules,
				)
			}
			compared++
		}
		if compared == 0 {
			test.Fatalf("%s sets.json holds no set with rules, so nothing was compared", source)
		}
	}
}

// holdsTheResolvedRules fails test unless rules and options, as sets.json writes them for where, say exactly what
// resolved holds: every rule once, at its severity, in name order within its list, with its own options.
func holdsTheResolvedRules(
	test *testing.T,
	where string,
	rules SetRules,
	options map[string][]json.RawMessage,
	resolved map[string]settings.RuleSetting,
) {
	test.Helper()
	for _, list := range [][]string{rules.Error, rules.Warn, rules.Off} {
		if !slices.IsSorted(list) {
			test.Errorf("%s lists %v out of name order", where, list)
		}
	}
	listed := map[string]bool{}
	for name, severity := range listedRules(rules) {
		if listed[name] {
			test.Errorf("%s names %s twice", where, name)
		}
		listed[name] = true
		if setting, present := resolved[name]; !present {
			test.Errorf("%s names %s, which it does not resolve", where, name)
		} else if severity != setting.Severity {
			test.Errorf("%s lists %s at %s, and it resolves to %s", where, name, severity, setting.Severity)
		}
	}
	for name, setting := range resolved {
		if !listed[name] {
			test.Errorf("%s leaves out %s, which it resolves to %s", where, name, setting.Severity)
		}
		if !sameOptions(test, setting.Options, options[name]) {
			test.Errorf("%s gives %s the options %s, and it resolves %s", where, name, options[name], setting.Options)
		}
	}
	for name := range options {
		if _, present := resolved[name]; !present {
			test.Errorf("%s gives options to %s, which it does not resolve", where, name)
		}
	}
}

// sameOptions is whether two option lists hold the same elements in the same order, whitespace aside, since the
// standard format lays an element out differently from the set file it was read from.
func sameOptions(test *testing.T, left []json.RawMessage, right []json.RawMessage) bool {
	test.Helper()
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		var compactLeft bytes.Buffer
		var compactRight bytes.Buffer
		if compactError := json.Compact(&compactLeft, left[index]); compactError != nil {
			test.Fatal(compactError)
		}
		if compactError := json.Compact(&compactRight, right[index]); compactError != nil {
			test.Fatal(compactError)
		}
		if !bytes.Equal(compactLeft.Bytes(), compactRight.Bytes()) {
			return false
		}
	}
	return true
}

// A retired rule is none cohere has, and one renamed names a rule it does.
func TestARetiredRuleIsGoneAndOneRenamedIsHere(test *testing.T) {
	test.Parallel()
	inputs := sourceInputs(test)
	registered := map[string]bool{}
	for _, registration := range inputs.Registrations {
		registered[registration.Name] = true
	}
	retired := settings.RetiredTypeScriptRules()
	if len(retired) == 0 {
		test.Fatal("no rule is listed as retired")
	}
	for _, name := range retired {
		if registered[name] {
			test.Errorf("%s is listed as retired, and the registry has it", name)
		}
		if renamedTo := settings.RenamedTo(name); renamedTo != "" && !registered[renamedTo] {
			test.Errorf("%s is said to be %s now, which the registry doesn't have", name, renamedTo)
		}
	}
}
