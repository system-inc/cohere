package differential

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A rule's key is its whole identity, and these are the four ways the old key lost it (#3yp57wc).
//
// testdata/cohere_verbose_findings.txt is the finding lines of `cohere -lint --no-fix -verbose`, run
// on 2026-11-29 by a local build of 42e5ced5ba9d over a two-file probe written for it, with its root
// respelled as probeRoot. The probe was configured so rules collide: core `dot-notation` and
// `@typescript-eslint/dot-notation` both report Probe.ts line 7, two single-word react-hooks rules
// report Clock.tsx, and `@typescript-eslint/consistent-type-assertions` set to angle brackets reports
// its hyphenated message id, `angle-bracket`.
//
// testdata/rules_collisions.txt is 32 lines of `cohere -rules` from the same build and the same
// day, in its order: every registered rule whose last segment another shares, the single-word
// react-hooks rules, and a few plugins whose names hold a slash or a hyphen.
//
// The gate's lines are composed, since no oxlint runs here: each is oxlint's finding shape as
// parse_test.go records it, with the plugin named as oxlint's `plugin_display_name` names it.

// Not a machine path: the root the recording's paths were respelled to, trimmed from them as text.
const probeRoot = "/work/probe"

// recordedCohereFindings parses the recording, refusing a line it cannot read.
func recordedCohereFindings(test *testing.T) []Finding {
	test.Helper()
	recording, readError := os.ReadFile(filepath.Join("testdata", "cohere_verbose_findings.txt"))
	if readError != nil {
		test.Fatal(readError)
	}
	parsed, parseCohereError := ParseCohere(string(recording), probeRoot)
	if parseCohereError != nil {
		test.Fatal(parseCohereError)
	}
	if len(parsed.UnparsedLines) != 0 {
		test.Fatalf("the recording holds lines the parse cannot read: %q", parsed.UnparsedLines)
	}
	return parsed.Findings
}

// A message id comes off a cohere finding by position, whatever either part looks like.
//
// The old split read a hyphen after the first slash as the config's `plugin/rule-name`, so a
// plugin-qualified finding kept its message id (`consistency-no-enum/noEnum`), and a hyphenated message
// id was taken for the rule (`consistent-type-assertions/angle-bracket`).
func TestAMessageIdComesOffACohereFindingByPosition(test *testing.T) {
	test.Parallel()
	var rules []string
	for _, finding := range recordedCohereFindings(test) {
		rules = append(rules, finding.Rule)
	}
	want := []string{
		"nexus/import-require-module-alias",
		"react-hooks/purity",
		"react-hooks/refs",
		"nexus/consistency-no-enum",
		"no-debugger",
		"@typescript-eslint/dot-notation",
		"dot-notation",
		"@typescript-eslint/consistent-type-assertions",
		"adamic/no-unchecked-cast",
	}
	if !slices.Equal(rules, want) {
		test.Fatalf("the recorded findings parse to the rules\n  %q\nwant\n  %q", rules, want)
	}
}

// A plugin's rule and the core rule of its name are two rules, and two findings on one line.
//
// Under the old key both were `dot-notation`: `-rules` named one rule where cohere has two, so a
// disagreement on either was counted against the one, and the old split left the message id on the
// typescript-eslint rule's finding (`dot-notation/useDot`), a rule cohere has none of.
func TestAPluginRuleBesideTheCoreRuleOfItsNameStaysTwoRules(test *testing.T) {
	test.Parallel()
	cohereRules, namesFromRuleLinesError := namesFromRuleLines("dot-notation\n@typescript-eslint/dot-notation\n")
	if namesFromRuleLinesError != nil {
		test.Fatal(namesFromRuleLinesError)
	}
	if len(cohereRules) != 2 {
		test.Fatalf("two registered rules parse to %d names: %v", len(cohereRules), cohereRules)
	}

	gate, parseGateError := ParseGate("source/Probe.ts:7:19: error eslint(dot-notation): use dot notation", probeRoot)
	if parseGateError != nil || len(gate.Findings) != 1 {
		test.Fatalf("the gate line did not parse: %v %+v", parseGateError, gate)
	}

	report := Compare(Inputs{
		CohereFindings:   recordedCohereFindings(test),
		GateFindings:     gate.Findings,
		CoherePopulation: Population{Findings: 9, FilesWalked: 2},
		GatePopulation:   Population{Findings: 1, FilesWalked: 2},
		CohereRules:      cohereRules,
	})

	shared := map[string]int{}
	onlyCohere := map[string]int{}
	classification := map[string]Classification{}
	for _, agreement := range report.Agreements {
		shared[agreement.Rule] = agreement.Shared
		onlyCohere[agreement.Rule] = agreement.OnlyCohere
		classification[agreement.Rule] = agreement.Classification
	}
	// cohere has the rule and no config was read, so its lone finding is a disagreement to look at,
	// not a rule cohere lacks.
	if classification["@typescript-eslint/dot-notation"] != ClassificationBothActive {
		test.Errorf(
			"@typescript-eslint/dot-notation is classified %q, want %q",
			classification["@typescript-eslint/dot-notation"], ClassificationBothActive,
		)
	}
	if shared["dot-notation"] != 1 {
		test.Errorf(
			"core dot-notation shares %d findings with the gate, want the 1 both reported",
			shared["dot-notation"],
		)
	}
	if onlyCohere["@typescript-eslint/dot-notation"] != 1 {
		test.Errorf(
			"@typescript-eslint/dot-notation has %d findings only cohere reported, want its 1 on the line the gate's core rule shared",
			onlyCohere["@typescript-eslint/dot-notation"],
		)
	}
}

// Two plugins' rules of one name are two rules, from either side.
//
// `react/no-deprecated` reports React's deprecated APIs and `@typescript-eslint/no-deprecated` any use
// of a `@deprecated` declaration; the old key named both `no-deprecated`. `@next/next/no-typos` and
// `react/no-typos` share a name too, and kept apart before only because the first split at the first
// slash left `next/no-typos`.
func TestTwoPluginsRulesOfOneNameStayTwoRules(test *testing.T) {
	test.Parallel()
	for _, pair := range [][2]string{
		{"react/no-deprecated", "@typescript-eslint/no-deprecated"},
		{"react(no-deprecated)", "typescript(no-deprecated)"},
		{"react/no-typos", "@next/next/no-typos"},
	} {
		if NormalizeRuleName(pair[0]) == NormalizeRuleName(pair[1]) {
			test.Errorf(
				"%s and %s are two rules and both normalize to %q",
				pair[0], pair[1], NormalizeRuleName(pair[0]),
			)
		}
	}

	// And each side's spelling of one of them still meets the other side's.
	for gateSpelling, cohereName := range map[string]string{
		"react(no-deprecated)":      "react/no-deprecated",
		"typescript(no-deprecated)": "@typescript-eslint/no-deprecated",
		"next(no-typos)":            "@next/next/no-typos",
	} {
		if got := NormalizeRuleName(gateSpelling); got != cohereName {
			test.Errorf("the gate's %s normalizes to %q, want cohere's %q", gateSpelling, got, cohereName)
		}
	}
}

// A single-word react-hooks rule is a rule, not a rule and a message id.
//
// The old key read `react-hooks/refs` as rule `react-hooks` with message id `refs`, so six react-hooks
// rules were one. The recording's purity and refs findings each keep their own rule, and oxlint, which
// files these rules under its react plugin, still meets cohere on them.
func TestASingleWordReactHooksRuleKeepsItsName(test *testing.T) {
	test.Parallel()
	byLine := map[int]string{}
	for _, finding := range recordedCohereFindings(test) {
		if finding.File == filepath.Join("source", "Clock.tsx") {
			byLine[finding.Line] = finding.Rule
		}
	}
	if byLine[5] != "react-hooks/purity" || byLine[6] != "react-hooks/refs" {
		test.Errorf("Clock.tsx's findings are %v, want react-hooks/purity on 5 and react-hooks/refs on 6", byLine)
	}

	for gateSpelling, cohereName := range map[string]string{
		"react(refs)":                "react-hooks/refs",
		"react/purity":               "react-hooks/purity",
		"react(exhaustive-deps)":     "react-hooks/exhaustive-deps",
		"react-hooks(config)":        "react-hooks/config",
		"react(jsx-key)":             "react/jsx-key",
		"react-hooks/rules-of-hooks": "react-hooks/rules-of-hooks",
	} {
		if got := NormalizeRuleName(gateSpelling); got != cohereName {
			test.Errorf("%s normalizes to %q, want cohere's %q", gateSpelling, got, cohereName)
		}
	}
}

// Every rule a recorded `-rules` list names keeps a name of its own, and that name is the line.
//
// The old key parsed these 32 lines to 18 names: the eight typescript-eslint rules onto core's, the two
// no-deprecated rules onto one, and the six react-hooks rules onto `react-hooks`. A rule missing from
// the parsed list is one the harness believes cohere lacks, so a real disagreement on it is excused as
// not-ported.
func TestARecordedRuleListKeepsEveryRule(test *testing.T) {
	test.Parallel()
	recording, readError := os.ReadFile(filepath.Join("testdata", "rules_collisions.txt"))
	if readError != nil {
		test.Fatal(readError)
	}
	names, namesFromRuleLinesError := namesFromRuleLines(string(recording))
	if namesFromRuleLinesError != nil {
		test.Fatalf("a rule list a real build printed does not parse: %v", namesFromRuleLinesError)
	}
	if len(names) != 32 {
		test.Errorf("the recorded rule list parses to %d names, want its 32", len(names))
	}
	for line := range strings.Lines(string(recording)) {
		registered := strings.TrimSpace(line)
		if got := NormalizeRuleName(registered); got != registered {
			test.Errorf("the registered rule %s normalizes to %q, want itself", registered, got)
		}
	}
}
