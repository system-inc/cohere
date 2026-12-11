package go_language

// The Go adapter of the text rules' conformance corpus (#4b337jk), beside the TypeScript one
// (internal/typescript_language/rules/text_rules_conformance_test.go) and the Swift one. It lives in this package
// rather than in the rules tree because a case's settings and options must reach its rule the way a project's do,
// through settings.Load and configureRules, which this package keeps unexported.
//
// Each case runs as cohere-go runs a project: a module of its own on disk, loaded and type-checked by
// load.Packages, and linted by check.Run. So the adapter sees what cohere-go reports, cohere-go's drop of a
// house rule's findings in a file go/ast.IsGenerated accepts included (check.go, generatedFiles). Whether that
// drop is right is a separate cohere-go question, for @system_cohere_go (textrules-decisions.md, "Whole-file drop
// in Go"); this adapter measures it rather than ruling on it, and a case whose findings it drops fails its verdict,
// so the drop can't pass a case as clean.

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/mod/modfile"
	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/check"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules"
	"github.com/system-inc/cohere/internal/go_language/rules/concurrency_no_buffered_wait_delay"
	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_long_file"
	"github.com/system-inc/cohere/internal/go_language/settings"
	"github.com/system-inc/cohere/internal/text_rules/conformance"
)

// textRulesOwnAnalyzers builds an analyzer of its own for each rule whose package exports a constructor, the rules
// with options. configureRules sets options on an analyzer's flags, and every case runs in this one process in
// parallel, so a case setting them on the registry's analyzer would set them for whichever case ran that rule next.
var textRulesOwnAnalyzers = map[string]func() *analysis.Analyzer{
	consistency_no_long_file.Name:           consistency_no_long_file.NewAnalyzer,
	concurrency_no_buffered_wait_delay.Name: concurrency_no_buffered_wait_delay.NewAnalyzer,
}

// textRulesModuleName is the module each case's source is written into.
const textRulesModuleName = "example.com/text_rules"

// textRulesSettingsFileName is the file settings.Load reads beside go.mod when no path is named.
const textRulesSettingsFileName = "Cohere.ts"

// textRulesGoVersion is the go line of the repository's own go.mod, which each case's module declares, so a case
// is type-checked at the language version cohere-go's own code is.
func textRulesGoVersion(test *testing.T) string {
	test.Helper()
	// The test runs in its package's directory, internal/go_language, two below the module root.
	goModPath := filepath.Join("..", "..", "go.mod")
	contents, readError := os.ReadFile(goModPath)
	if readError != nil {
		test.Fatalf("reading the repository's go.mod: %v", readError)
	}
	parsed, parseError := modfile.ParseLax(goModPath, contents, nil)
	if parseError != nil {
		test.Fatalf("parsing the repository's go.mod: %v", parseError)
	}
	if parsed.Go == nil {
		test.Fatal("the repository's go.mod has no go line")
	}
	return parsed.Go.Version
}

// textRulesRules are the registered rules a family names for Go, found by their names in the registry, each with
// an analyzer of its own where its package can build one.
func textRulesRules(test *testing.T, corpus *conformance.Corpus, testCase conformance.Case) []rule.Rule {
	test.Helper()
	entry, found := corpus.RuleFor(testCase.Family, conformance.LanguageGo)
	if !found {
		test.Fatalf("the corpus has no family %s", testCase.Family)
	}
	if !entry.Runs() {
		test.Fatalf("family %s has no Go rule, and has a Go case", testCase.Family)
	}
	subjects := make([]rule.Rule, 0, len(entry.Rules))
	for _, name := range entry.Rules {
		subjects = append(subjects, textRulesRule(test, name, testCase))
	}
	return subjects
}

// textRulesRule is one registered rule by its name, with an analyzer of its own where its package can build one.
func textRulesRule(test *testing.T, name string, testCase conformance.Case) rule.Rule {
	test.Helper()
	for _, registered := range rules.All() {
		if registered.Name != name {
			continue
		}
		if newAnalyzer, hasConstructor := textRulesOwnAnalyzers[registered.Name]; hasConstructor {
			return withOwnAnalyzer(registered, newAnalyzer())
		}
		// A rule with no constructor keeps the registry's analyzer, which is safe while it has no flags to set.
		// One that grew flags without a constructor would have a case's options set where every case reads them.
		hasFlags := false
		registered.Analyzer.Flags.VisitAll(func(*flag.Flag) { hasFlags = true })
		if hasFlags && len(testCase.Options) > 0 {
			test.Fatalf("%s has options and no NewAnalyzer, so %s's options would be set on the analyzer every "+
				"case shares; give its package a constructor and add it to textRulesOwnAnalyzers",
				registered.Name, testCase.Id())
		}
		return registered
	}
	test.Fatalf("families.json names %s for Go in %s, and no rule is registered by that name", name,
		testCase.Family)
	return rule.Rule{}
}

// writeTextRulesFile writes contents to a file under directory, making the folders above it.
func writeTextRulesFile(test *testing.T, directory string, name string, contents []byte) string {
	test.Helper()
	path := filepath.Join(directory, filepath.FromSlash(name))
	if directoryError := os.MkdirAll(filepath.Dir(path), 0o755); directoryError != nil {
		test.Fatalf("making the folder for %s: %v", name, directoryError)
	}
	if writeError := os.WriteFile(path, contents, 0o600); writeError != nil {
		test.Fatalf("writing %s: %v", name, writeError)
	}
	return path
}

// textRulesDeparture is the reason a case's settings give for a rule its options loosen. The case's own options
// are the whole of its reason: a project states a departure for a looser rule, and so does a case.
const textRulesDeparture = "the conformance case's own loosening"

// textRulesLoosens is whether the case's options loosen the named rule, asked of each option's value as a
// rule.Loosening, as configureRules asks it, on an analyzer built for the question, so asking sets nothing an
// analyzer the case runs reads.
func textRulesLoosens(name string, testCase conformance.Case) bool {
	newAnalyzer, hasConstructor := textRulesOwnAnalyzers[name]
	// textRulesRule refuses a case's options on a rule with flags and no constructor, so a rule this reaches with
	// no constructor has no option that could loosen it.
	if !hasConstructor {
		return false
	}
	probe := newAnalyzer()
	for option, value := range testCase.Options {
		optionFlag := probe.Flags.Lookup(option)
		// An option the rule lacks, or a value it refuses, loosens nothing here: configureRules refuses the case's
		// options for it, which is the case's failure to report, not this question's.
		if optionFlag == nil || optionFlag.Value.Set(optionText(value)) != nil {
			continue
		}
		if loosening, isLoosening := optionFlag.Value.(rule.Loosening); isLoosening && loosening.Loosens() {
			return true
		}
	}
	return false
}

// textRulesSettings is a Cohere.ts whose go block runs each of the rules at error, with the case's
// options when it has any, and a departure for each rule those options loosen, as a project's settings must
// state one.
func textRulesSettings(test *testing.T, ruleNames []string, testCase conformance.Case) []byte {
	test.Helper()
	// A rule's entry is its severity alone, or `[severity, options]`, as settings.Load reads it.
	setting, severityError := json.Marshal(settings.SeverityError)
	if severityError != nil {
		test.Fatal(severityError)
	}
	if len(testCase.Options) > 0 {
		options, optionsError := json.Marshal(testCase.Options)
		if optionsError != nil {
			test.Fatal(optionsError)
		}
		var pairError error
		setting, pairError = json.Marshal([]json.RawMessage{setting, options})
		if pairError != nil {
			test.Fatal(pairError)
		}
	}
	file := textRulesSettingsFile{}
	file.Go.Rules = map[string]json.RawMessage{}
	for _, ruleName := range ruleNames {
		file.Go.Rules[ruleName] = setting
		if textRulesLoosens(ruleName, testCase) {
			if file.Go.Departures == nil {
				file.Go.Departures = map[string]string{}
			}
			file.Go.Departures[ruleName] = textRulesDeparture
		}
	}
	contents, encodeError := json.Marshal(file)
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	return []byte(settings_fixture.CohereTypeScript(string(contents)))
}

// textRulesSettingsFile is the part of Cohere.ts a case writes: the go block's rules, each a rule's
// entry as written, and its departures, left out when the case loosens nothing, since a departure excusing nothing
// is refused.
type textRulesSettingsFile struct {
	Go struct {
		Rules      map[string]json.RawMessage `json:"rules"`
		Departures map[string]string          `json:"departures,omitempty"`
	} `json:"go"`
}

// runTextRulesCase runs a case's rules over its Go source as cohere-go runs a project, and returns each finding of
// those rules in the case's file as a byte range of its source, the family's findings being the union of its
// rules', with how many of their findings cohere-go withheld as generated. A refusal is cohere-go refusing the case's
// options before anything ran, which is the case's failure rather than the adapter's. Anything that keeps the case from
// being measured at all, a load or type error or a crash, fails the test loudly, since it measures nothing.
func runTextRulesCase(
	test *testing.T,
	corpus *conformance.Corpus,
	goVersion string,
	testCase conformance.Case,
) (found []conformance.Range, withheldAsGenerated int, refusal error) {
	test.Helper()
	rulesForCase := textRulesRules(test, corpus, testCase)
	subjectNames := map[string]bool{}
	ruleNames := make([]string, 0, len(rulesForCase))
	for _, subject := range rulesForCase {
		subjectNames[subject.Name] = true
		ruleNames = append(ruleNames, subject.Name)
	}

	// Resolved, so the file names the load reports are the ones written here.
	directory, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatalf("resolving the temporary directory: %v", resolveError)
	}
	writeTextRulesFile(test, directory, "go.mod", fmt.Appendf(nil, "module %s\n\ngo %s\n", textRulesModuleName,
		goVersion))
	writeTextRulesFile(test, directory, textRulesSettingsFileName, textRulesSettings(test, ruleNames, testCase))
	source := testCase.Sources[conformance.LanguageGo]
	casePath := writeTextRulesFile(test, directory, testCase.FileName(conformance.LanguageGo), []byte(source))

	ruleSettings, settingsError := settings.Load(directory, "", knownRuleNames(rulesForCase), nil)
	if settingsError != nil {
		test.Fatalf("the adapter's own settings for %s are refused: %v", testCase.Id(), settingsError)
	}
	if optionsError := configureRules(ruleSettings, rulesForCase); optionsError != nil {
		return nil, 0, optionsError
	}

	loaded, loadError := load.Packages(directory, []string{"./..."}, []string{"GOWORK=off"}, nil)
	if loadError != nil {
		test.Fatalf("loading %s: %v", testCase.Id(), loadError)
	}
	for _, diagnostic := range loaded.Diagnostics {
		test.Errorf("%s does not compile, so it measures nothing: %s:%d:%d: %s", testCase.Id(), diagnostic.File,
			diagnostic.Line, diagnostic.Column, diagnostic.Message)
	}
	if len(loaded.Diagnostics) > 0 {
		test.FailNow()
	}
	// A file the build left out is a file no rule read, which would compare as clean.
	typeChecked := false
	for _, loadedPackage := range loaded.Packages {
		typeChecked = typeChecked || slices.Contains(loadedPackage.CompiledGoFiles, casePath)
	}
	if !typeChecked {
		test.Fatalf("the load never type-checked %s's file %s", testCase.Id(), casePath)
	}

	checked, runError := check.Run(loaded.Packages, rulesForCase, check.Options{})
	if runError != nil {
		test.Fatalf("running %s's rules on %s: %v", testCase.Family, testCase.Id(), runError)
	}
	for _, crash := range checked.Crashes {
		test.Errorf("a rule crashed on %s: %s", testCase.Id(), crash.Error)
	}
	if len(checked.Crashes) > 0 {
		test.FailNow()
	}

	lineStarts := conformance.LineStarts(source, conformance.LanguageGo)
	offsetOf := func(line int, column int) int {
		if line < 1 || line > len(lineStarts) || column < 1 {
			test.Fatalf("a rule reported %d:%d on %s, which is not in its %d lines", line, column,
				testCase.Id(), len(lineStarts))
		}
		return lineStarts[line-1] + column - 1
	}
	for _, finding := range checked.Findings {
		if !subjectNames[finding.Rule] || finding.File != casePath {
			continue
		}
		start := offsetOf(finding.Line, finding.Column)
		if finding.EndLine == 0 {
			found = append(found, conformance.Range{Start: start, NoEnd: true})
			continue
		}
		found = append(found, conformance.Range{Start: start, End: offsetOf(finding.EndLine, finding.EndColumn)})
	}
	for name := range subjectNames {
		withheldAsGenerated += checked.WithheldAsGenerated[name]
	}
	return found, withheldAsGenerated, nil
}

// judgeTextRulesCase is a case's comparison: its findings against its expectation, or, where cohere-go refused
// the case's options, a verdict failure, since the rule never gave the verdict the case asks for. A control so
// refused fails its count too, as a rule that never ran reported nothing. A finding cohere-go withheld as generated
// is a verdict failure as well: the rule reported it and cohere-go dropped it, so what the case compares is the
// checker's drop rather than the rule's verdict, and a case expecting nothing would otherwise pass on the drop.
func judgeTextRulesCase(
	test *testing.T,
	corpus *conformance.Corpus,
	goVersion string,
	testCase conformance.Case,
) conformance.Result {
	test.Helper()
	found, withheldAsGenerated, refusal := runTextRulesCase(test, corpus, goVersion, testCase)
	if refusal != nil {
		return conformance.Result{
			Failure: conformance.KindVerdict,
			Detail: fmt.Sprintf("cohere-go refuses the case's options, so the rule never ran: %v",
				refusal),
		}
	}
	if withheldAsGenerated > 0 {
		return conformance.Result{
			Failure: conformance.KindVerdict,
			Detail: fmt.Sprintf("cohere-go dropped %d finding(s) of the rule as generated, since go/ast.IsGenerated "+
				"accepts the file, so the rule's verdict never reached the comparison", withheldAsGenerated),
		}
	}
	return conformance.Compare(testCase, conformance.LanguageGo, found)
}

// Every Go case in the corpus, through the rule its family names, held to the case's expectation and the ledger: a
// failure needs a row of its kind, a pass must have none, and a control's count and start lines must hold whatever
// the ledger says.
func TestTextRulesConformanceGo(test *testing.T) {
	test.Parallel()

	corpus, loadError := conformance.Load()
	if loadError != nil {
		test.Fatal(loadError)
	}
	goVersion := textRulesGoVersion(test)
	cases := corpus.CasesFor(conformance.LanguageGo)
	if len(cases) == 0 {
		test.Fatal("the corpus has no Go cases, so this adapter would be green over nothing")
	}

	// Counted after every case's comparison, so a case that returned early, or never ran, is missed by count. Read
	// in a cleanup, which runs once every parallel subtest has finished.
	var compared atomic.Int64
	test.Cleanup(func() {
		if got := compared.Load(); got != int64(len(cases)) {
			test.Errorf("compared %d Go cases, and the corpus has %d", got, len(cases))
		}
	})
	for _, testCase := range cases {
		test.Run(testCase.Id(), func(test *testing.T) {
			test.Parallel()
			result := judgeTextRulesCase(test, corpus, goVersion, testCase)
			compared.Add(1)
			if judgeError := corpus.Judge(conformance.LanguageGo, testCase, result); judgeError != nil {
				test.Error(judgeError)
			}
		})
	}
}

// textRulesPlantedGeneratedSource is a case source go/ast.IsGenerated accepts, by its header above the package
// clause, holding a shouted word cohere-go/consistency-no-shouting reports in a file of any other kind.
const textRulesPlantedGeneratedSource = "// Code generated by hand. DO NOT EDIT.\n\npackage planted\n\n" +
	"// This is REALLY important.\nvar plantedValue = 1\n"

// A case cohere-go's drop of generated files reaches fails its verdict, rather than passing as clean: a planted
// case, not from the corpus, expects clean on a generated file whose shouted word the rule reports and cohere-go
// withholds. Under a drop that was only logged, the case compared nothing found against nothing expected and
// passed, so a corpus case expecting clean could pass on the drop instead of on the rule.
func TestTextRulesConformanceGoFailsAGeneratedDrop(test *testing.T) {
	test.Parallel()

	corpus, loadError := conformance.Load()
	if loadError != nil {
		test.Fatal(loadError)
	}
	planted := conformance.Case{
		Family:    "shouting",
		Name:      "planted-generated-drop",
		Why:       "a shouted word in a file go/ast.IsGenerated accepts, expected clean",
		Expect:    []conformance.Span{},
		Path:      "case",
		Root:      "/project",
		Languages: []conformance.Language{conformance.LanguageGo},
		Sources:   map[conformance.Language]string{conformance.LanguageGo: textRulesPlantedGeneratedSource},
	}
	result := judgeTextRulesCase(test, corpus, textRulesGoVersion(test), planted)
	if result.Failure != conformance.KindVerdict {
		test.Fatalf("the planted generated case was not a verdict failure (%q): %s", result.Failure, result.Detail)
	}
	if !strings.Contains(result.Detail, "dropped 1 finding(s) of the rule as generated") {
		test.Errorf("the planted generated case's detail does not name the drop: %s", result.Detail)
	}
}

// textRulesComparatorFamily is the family whose control the comparator's own test runs on.
const textRulesComparatorFamily = "warning-comments"

// The comparison can fail: the control's own findings, held to deliberately wrong expectations, fail with the kind
// each is wrong in, and held to exactly what the rule reported, pass. So a green run above is the comparator
// agreeing, not a comparator unable to disagree.
func TestTextRulesConformanceGoComparatorCanFail(test *testing.T) {
	test.Parallel()

	corpus, loadError := conformance.Load()
	if loadError != nil {
		test.Fatal(loadError)
	}
	// The warning-comments control, whose comment holds the word `fix`, a misplacement every language's finding
	// there differs from.
	var control conformance.Case
	for _, testCase := range corpus.CasesFor(conformance.LanguageGo) {
		if testCase.Control && testCase.Family == textRulesComparatorFamily {
			control = testCase
		}
	}
	if control.Name == "" {
		test.Fatalf("the corpus has no Go control in %s", textRulesComparatorFamily)
	}
	found, _, refusal := runTextRulesCase(test, corpus, textRulesGoVersion(test), control)
	if refusal != nil {
		test.Fatalf("cohere-go refuses the control %s's options: %v", control.Id(), refusal)
	}
	if len(found) == 0 {
		test.Fatalf("the rule reported nothing on the control %s", control.Id())
	}
	source := control.Sources[conformance.LanguageGo]

	asReported := control
	asReported.Expect = nil
	for _, finding := range found {
		// A finding with no end covers no text, so no expectation could name exactly what it reported.
		if finding.NoEnd || finding.End <= finding.Start {
			test.Fatalf("the control's finding at %d covers no text, so it can't be held to itself", finding.Start)
		}
		text := source[finding.Start:finding.End]
		asReported.Expect = append(asReported.Expect, conformance.Span{Covers: &text, Occurrence: 1})
	}
	if result := conformance.Compare(asReported, conformance.LanguageGo, found); !result.Passed() {
		test.Errorf("held to exactly what it reported, the control failed: %s", result.Detail)
	}

	clean := control
	clean.Expect = []conformance.Span{}
	if result := conformance.Compare(clean, conformance.LanguageGo, found); result.Failure != conformance.KindVerdict {
		test.Errorf("expecting the control clean was not a verdict failure (%q): %s", result.Failure, result.Detail)
	}

	wrongWord := "fix"
	misplaced := control
	misplaced.Expect = []conformance.Span{{Covers: &wrongWord, Occurrence: 1}}
	if result := conformance.Compare(misplaced, conformance.LanguageGo, found); result.Failure != conformance.KindSpan {
		test.Errorf("expecting the control over %q was not a span failure (%q): %s", wrongWord, result.Failure,
			result.Detail)
	}
}
