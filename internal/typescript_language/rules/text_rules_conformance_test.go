// Package rules holds the TypeScript adapter of the text rules' conformance corpus (#4b337jk). It sits above
// the rule packages rather than in one, because it runs a rule of any of them, found by its registered name.
package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/text_rules/conformance"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// textRulesSetNames are the sets the TypeScript adapter reads each rule's status and options from: the ones
// the confirmation probe extended (textrules-confirmation.md, "How it was run"), so a rule runs with what the
// carried sets give it, read through the configuration layer rather than copied by hand.
var textRulesSetNames = []string{settings.TypeScriptSetName, settings_file.SetPrefix + "style"}

// textRulesProbeRules are the rules the probe turned on in its own settings, beside the sets, because the
// sets leave them off: `nexus/consistency-no-abbreviated-identifier` and
// `nexus/consistency-require-identifier-casing` live in `cohere:system-inc/base` and
// `cohere:system-inc/structure`, and `base/consistency-no-console` in `cohere:system-inc/base` alone. The
// adapter turns them on the same way, with a bare severity. The two file-name rules are off in
// `cohere:style` until their census is routed (#2xt6v5r), and run here as they will once turned on.
// `nexus/consistency-no-replaced-word` lives in the system-inc sets alone, as the abbreviation rule does.
var textRulesProbeRules = map[string]string{
	"nexus/consistency-no-abbreviated-identifier": "error",
	"nexus/consistency-require-identifier-casing": "error",
	"base/consistency-no-console":                 "error",
	"nexus/consistency-no-utils-file-name":        "error",
	"nexus/consistency-no-abbreviated-file-name":  "error",
	"nexus/consistency-no-replaced-word":          "error",
}

// textRulesConfiguration is the carried sets' configuration loaded once per test, which each case's own file resolves
// through.
type textRulesConfiguration struct {
	loaded *settings.Configuration
	// directory is where the settings file sits, which a case's project-relative file name resolves under, so
	// the carried sets' overrides (`**/*.generated.*` under max-lines) reach it as they reach a project's file.
	directory string
}

// loadTextRulesConfiguration loads the carried sets, and the probe's rules, through a settings file that extends them.
func loadTextRulesConfiguration(test *testing.T) textRulesConfiguration {
	test.Helper()
	directory := test.TempDir()
	settingsJson, encodeError := json.Marshal(
		map[string]any{"extends": textRulesSetNames, "rules": textRulesProbeRules},
	)
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	settingsPath := filepath.Join(directory, "Cohere.ts")
	if writeError := os.WriteFile(
		settingsPath,
		[]byte(settings_fixture.CohereTypeScript(string(settingsJson))),
		0o600,
	); writeError != nil {
		test.Fatal(writeError)
	}
	loaded, loadForError := settings.LoadFor(settingsPath, "", "", registry.Names())
	if loadForError != nil {
		test.Fatalf("loading the carried sets %v: %v", textRulesSetNames, loadForError)
	}
	return textRulesConfiguration{loaded: loaded, directory: directory}
}

// optionsFor resolves a rule for a case's own file, and decodes its options as the carried sets give them there,
// with the case's own options laid over them key by key, through the registry's decoder, exactly as a lint
// run decodes them. It reports false where the rule resolves off for the file, so the rule does not run.
func (configuration textRulesConfiguration) optionsFor(
	test *testing.T,
	ruleName string,
	testCase conformance.Case,
) (rule.Bound, bool) {
	test.Helper()
	resolved := configuration.loaded.Resolve(
		filepath.Join(configuration.directory, filepath.FromSlash(testCase.FileName(conformance.LanguageTypeScript))),
	)
	switch status, _ := resolved.StatusOf(ruleName); status {
	case settings.StatusUnconfigured:
		test.Fatalf("the carried sets %v never configure %s, so there is nothing to run it with", textRulesSetNames,
			ruleName)
	case settings.StatusScopedOff, settings.StatusFileIgnored:
		return rule.Bound{}, false
	}
	elements := resolved.RawOptionsFor(ruleName)
	if len(testCase.Options) > 0 {
		if len(elements) > 1 {
			test.Fatalf("%s takes %d option elements, and a case's options are one object laid over one",
				ruleName, len(elements))
		}
		merged := map[string]json.RawMessage{}
		if len(elements) == 1 {
			if decodeError := json.Unmarshal(elements[0], &merged); decodeError != nil {
				test.Fatalf(
					"%s's options in the carried sets are not an object a case's options can be laid over: %v",
					ruleName,
					decodeError,
				)
			}
		}
		for key, value := range testCase.Options {
			merged[key] = value
		}
		element, encodeError := json.Marshal(merged)
		if encodeError != nil {
			test.Fatal(encodeError)
		}
		elements = []json.RawMessage{element}
	}
	// Decoded at the case's Root, as a lint run decodes at the root it discovered, so a rule that judges
	// only what is inside the project learns where the project starts.
	base := rule.OptionsBase{ConfigurationDirectory: configuration.directory, ProjectRoot: testCase.Root}
	decoded, decodeError := registry.OptionsAt(base).Decode(ruleName, elements)
	if decodeError != nil {
		test.Fatalf("decoding %s's options: %v", ruleName, decodeError)
	}
	return decoded, true
}

// textRulesRules are the registered rules a family names for TypeScript, in the order families.json lists
// them.
func textRulesRules(test *testing.T, corpus *conformance.Corpus, family string) []rule.Entry {
	test.Helper()
	entry, found := corpus.RuleFor(family, conformance.LanguageTypeScript)
	if !found {
		test.Fatalf("the corpus has no family %s", family)
	}
	if entry.None != "" {
		test.Fatalf("family %s has no TypeScript rule (%s), and has a TypeScript case", family, entry.None)
	}
	registeredByName := map[string]rule.Entry{}
	for _, registered := range registry.All() {
		registeredByName[registered.Name] = registered
	}
	subjects := make([]rule.Entry, 0, len(entry.Rules))
	for _, name := range entry.Rules {
		registered, isRegistered := registeredByName[name]
		if !isRegistered {
			test.Fatalf("families.json names %s for TypeScript in %s, and no rule is registered by that name", name,
				family)
		}
		subjects = append(subjects, registered)
	}
	return subjects
}

// runTextRulesCase runs each of a case's rules over its TypeScript source, and returns every finding of
// them all as a byte range: the family's findings are the union of its rules'. A rule the carried sets turn off
// for the case's file does not run, and finds nothing, as in a lint run.
func runTextRulesCase(
	test *testing.T,
	corpus *conformance.Corpus,
	configuration textRulesConfiguration,
	testCase conformance.Case,
) []conformance.Range {
	test.Helper()
	fileName := testCase.AbsoluteFileName(conformance.LanguageTypeScript)
	found := []conformance.Range{}
	for _, subject := range textRulesRules(test, corpus, testCase.Family) {
		bound, runs := configuration.optionsFor(test, subject.Name, testCase)
		if !runs {
			continue
		}
		result := rule_testing.RunBound(test, bound, fileName, testCase.Sources[conformance.LanguageTypeScript])
		for _, diagnostic := range result.Diagnostics {
			found = append(found, conformance.Range{Start: diagnostic.Range.Pos(), End: diagnostic.Range.End()})
		}
	}
	return found
}

// Every TypeScript case in the corpus, through the rule its family names, held to the case's expectation and
// the ledger: a failure needs a row of its kind, a pass must have none, and a control's count and start
// lines must hold whatever the ledger says.
func TestTextRulesConformanceTypeScript(test *testing.T) {
	test.Parallel()

	corpus, loadError := conformance.Load()
	if loadError != nil {
		test.Fatal(loadError)
	}
	configuration := loadTextRulesConfiguration(test)
	cases := corpus.CasesFor(conformance.LanguageTypeScript)
	if len(cases) == 0 {
		test.Fatal("the corpus has no TypeScript cases, so this adapter would be green over nothing")
	}

	// Counted after every case's comparison, so a case that returned early, or never ran, is missed by
	// count. Read in a cleanup, which runs once every parallel subtest has finished.
	var ran atomic.Int64
	test.Cleanup(func() {
		if got := ran.Load(); got != int64(len(cases)) {
			test.Errorf("compared %d TypeScript cases, and the corpus has %d", got, len(cases))
		}
	})
	for _, testCase := range cases {
		test.Run(testCase.Id(), func(test *testing.T) {
			test.Parallel()
			found := runTextRulesCase(test, corpus, configuration, testCase)
			result := conformance.Compare(testCase, conformance.LanguageTypeScript, found)
			ran.Add(1)
			if judgeError := corpus.Judge(conformance.LanguageTypeScript, testCase, result); judgeError != nil {
				test.Error(judgeError)
			}
		})
	}
}

// textRulesComparatorFamily is the family whose control the comparator's own test runs on.
const textRulesComparatorFamily = "warning-comments"

// The comparison can fail: the control's own findings, held to deliberately wrong expectations, fail with
// the kind each is wrong in, and held to exactly what the rule reported, pass. So a green run above is the
// comparator agreeing, not a comparator unable to disagree.
func TestTextRulesConformanceTypeScriptComparatorCanFail(test *testing.T) {
	test.Parallel()

	corpus, loadError := conformance.Load()
	if loadError != nil {
		test.Fatal(loadError)
	}
	configuration := loadTextRulesConfiguration(test)
	// The warning-comments control, whose comment holds the word `fix`, a misplacement every language's
	// finding there differs from.
	var control conformance.Case
	for _, testCase := range corpus.CasesFor(conformance.LanguageTypeScript) {
		if testCase.Control && testCase.Family == textRulesComparatorFamily {
			control = testCase
		}
	}
	if control.Name == "" {
		test.Fatalf("the corpus has no TypeScript control in %s", textRulesComparatorFamily)
	}
	found := runTextRulesCase(test, corpus, configuration, control)
	if len(found) == 0 {
		test.Fatalf("the rule reported nothing on the control %s", control.Id())
	}
	source := control.Sources[conformance.LanguageTypeScript]

	asReported := control
	asReported.Expect = nil
	for _, finding := range found {
		text := source[finding.Start:finding.End]
		asReported.Expect = append(asReported.Expect, conformance.Span{Covers: &text, Occurrence: 1})
	}
	if result := conformance.Compare(asReported, conformance.LanguageTypeScript, found); !result.Passed() {
		test.Errorf("held to exactly what it reported, the control failed: %s", result.Detail)
	}

	clean := control
	clean.Expect = []conformance.Span{}
	if result := conformance.Compare(
		clean,
		conformance.LanguageTypeScript,
		found,
	); result.Failure != conformance.KindVerdict {
		test.Errorf("expecting the control clean was not a verdict failure (%q): %s", result.Failure, result.Detail)
	}

	wrongWord := "fix"
	misplaced := control
	misplaced.Expect = []conformance.Span{{Covers: &wrongWord, Occurrence: 1}}
	if result := conformance.Compare(
		misplaced,
		conformance.LanguageTypeScript,
		found,
	); result.Failure != conformance.KindSpan {
		test.Errorf(
			"expecting the control over %q was not a span failure (%q): %s",
			wrongWord,
			result.Failure,
			result.Detail,
		)
	}
}
