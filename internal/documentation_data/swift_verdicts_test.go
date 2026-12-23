package documentation_data

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/schema"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// swiftVerdictsFile is the Swift verdict on each of our own TypeScript rules, from the module's root. It sits here and
// not in swift_language, whose every file keys the integrate job's Swift tests: a TypeScript rule brings a row, and no
// Swift test reads one (#554g9kj).
const swiftVerdictsFile = "internal/documentation_data/SwiftPortVerdicts.json"

// swiftVerdictNames are the verdicts swiftVerdictsFile may give.
var swiftVerdictNames = []string{"Ported", "Port", "Compiler", "Formatter", "NotApplicable"}

// swiftVerdictNamespaces are the namespaces whose rules each take one Swift verdict.
var swiftVerdictNamespaces = []string{"nexus/", "structure/", "base/"}

// takesSwiftVerdict reports whether a registered rule takes a Swift verdict.
func takesSwiftVerdict(name string) bool {
	return slices.ContainsFunc(swiftVerdictNamespaces, func(namespace string) bool {
		return strings.HasPrefix(name, namespace)
	})
}

// swiftVerdictProblems holds catalog, swiftVerdictsFile's contents, to the TypeScript rules registered and to
// swiftRules, the rules cohere-swift registers: every rule of our own has exactly one row, every row names one, the
// rows are sorted, and each verdict is one of the five; a row that names a Swift rule names one cohere-swift registers,
// a Ported row names one, and every other row says why. It returns each problem as a sentence naming its rule, none
// when the catalog holds.
func swiftVerdictProblems(registered []string, swiftRules []string, catalog []byte) ([]string, error) {
	var rows []struct {
		TypeScriptRule string `json:"typeScriptRule"`
		Verdict        string `json:"verdict"`
		SwiftRule      string `json:"swiftRule"`
		Reason         string `json:"reason"`
	}
	if decodeError := json.Unmarshal(catalog, &rows); decodeError != nil {
		return nil, fmt.Errorf("reading the Swift verdict catalog: %w", decodeError)
	}
	verdictRules := map[string]bool{}
	for _, name := range registered {
		if takesSwiftVerdict(name) {
			verdictRules[name] = true
		}
	}
	problems := []string{}
	rowsOf := map[string]int{}
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		rowsOf[row.TypeScriptRule]++
		names = append(names, row.TypeScriptRule)
		if !verdictRules[row.TypeScriptRule] {
			problems = append(problems, row.TypeScriptRule+" has a verdict but is not one of our own registered rules")
		}
		if !slices.Contains(swiftVerdictNames, row.Verdict) {
			problems = append(problems, fmt.Sprintf("%s has the verdict %q, not one of %s",
				row.TypeScriptRule, row.Verdict, strings.Join(swiftVerdictNames, ", ")))
		}
		if row.SwiftRule != "" && !slices.Contains(swiftRules, row.SwiftRule) {
			problems = append(problems, fmt.Sprintf("%s names %s, which cohere-swift does not register",
				row.TypeScriptRule, row.SwiftRule))
		}
		if row.Verdict == "Ported" {
			if row.SwiftRule == "" {
				problems = append(problems, row.TypeScriptRule+" is Ported but names no Swift rule")
			}
		} else if strings.TrimSpace(row.Reason) == "" {
			problems = append(problems, row.TypeScriptRule+" gives no reason for having no rule in Swift")
		}
	}
	for name, count := range rowsOf {
		if count > 1 {
			problems = append(problems, fmt.Sprintf("%s has %d verdicts", name, count))
		}
	}
	for name := range verdictRules {
		if rowsOf[name] == 0 {
			problems = append(problems, name+" is one of our own registered rules with no verdict: give it a row, "+
				"or say why it has none in Swift")
		}
	}
	if !slices.IsSorted(names) {
		problems = append(problems, "the rows are not sorted by typeScriptRule")
	}
	slices.Sort(problems)
	return problems, nil
}

// TestEveryRuleThatTakesASwiftVerdictHasOne holds the committed swiftVerdictsFile to both live registries in the Go
// gate every landing passes (#c1x3xrp), and it is the one test that does. cohere-swift's is read from
// swift_language/Rules.json, which Swift's RulesJsonTests holds to the registry itself, so a Swift rule renamed or
// removed is red there until that file says so, and red here while a verdict still names it.
func TestEveryRuleThatTakesASwiftVerdictHasOne(test *testing.T) {
	test.Parallel()
	catalog, readError := os.ReadFile(filepath.Join(moduleRoot, filepath.FromSlash(swiftVerdictsFile)))
	if readError != nil {
		test.Fatal(readError)
	}
	swiftRegistry, readError := os.ReadFile(filepath.Join(moduleRoot, "swift_language", "Rules.json"))
	if readError != nil {
		test.Fatal(readError)
	}
	swiftRules, swiftRulesError := schema.SwiftRuleNames(swiftRegistry)
	if swiftRulesError != nil {
		test.Fatal(swiftRulesError)
	}
	if len(swiftRules) == 0 {
		test.Fatal("swift_language/Rules.json holds no rule, so the verdicts were checked against nothing")
	}
	registered := registry.Names()
	verdictRuleCount := 0
	for _, name := range registered {
		if takesSwiftVerdict(name) {
			verdictRuleCount++
		}
	}
	if verdictRuleCount == 0 {
		test.Fatal("none of our own rules is registered, so the verdicts were checked against nothing")
	}
	problems, problemsError := swiftVerdictProblems(registered, swiftRules, catalog)
	if problemsError != nil {
		test.Fatal(problemsError)
	}
	for _, problem := range problems {
		test.Errorf("%s: %s", swiftVerdictsFile, problem)
	}
}

// Each way the catalog can drift from either registry is named by its rule, one fault a row, and a rule outside our
// namespaces needs no row.
func TestSwiftVerdictProblemsNameEachDrift(test *testing.T) {
	test.Parallel()
	registered := []string{"base/consistency-a", "nexus/correctness-b", "structure/react-c", "no-var"}
	swiftRules := []string{"cohere-swift/consistency-a"}
	const ported = `{"typeScriptRule":"base/consistency-a","verdict":"Ported",` +
		`"swiftRule":"cohere-swift/consistency-a"}`
	const port = `{"typeScriptRule":"nexus/correctness-b","verdict":"Port","swiftRule":null,"reason":"Not yet."}`
	const notApplicable = `{"typeScriptRule":"structure/react-c","verdict":"NotApplicable","reason":"No React."}`
	for name, row := range map[string]struct {
		rows []string
		want []string
	}{
		"a whole catalog": {[]string{ported, port, notApplicable}, []string{}},
		"a rule with no row": {
			[]string{ported, notApplicable},
			[]string{"nexus/correctness-b is one of our own registered rules with no verdict: give it a row, " +
				"or say why it has none in Swift"},
		},
		"a row for a rule not registered": {
			[]string{ported, port, strings.Replace(port, "correctness-b", "gone", 1), notApplicable},
			[]string{"nexus/gone has a verdict but is not one of our own registered rules"},
		},
		"a rule with two rows": {
			[]string{ported, port, port, notApplicable},
			[]string{"nexus/correctness-b has 2 verdicts"},
		},
		"rows out of order": {
			[]string{port, ported, notApplicable},
			[]string{"the rows are not sorted by typeScriptRule"},
		},
		"an unknown verdict": {
			[]string{ported, strings.Replace(port, `"Port"`, `"Maybe"`, 1), notApplicable},
			[]string{`nexus/correctness-b has the verdict "Maybe", not one of Ported, Port, Compiler, Formatter, ` +
				`NotApplicable`},
		},
		"a Swift rule cohere-swift does not register": {
			[]string{strings.Replace(ported, "cohere-swift/consistency-a", "cohere-swift/renamed", 1), port,
				notApplicable},
			[]string{"base/consistency-a names cohere-swift/renamed, which cohere-swift does not register"},
		},
		"a Ported row that names no Swift rule": {
			[]string{strings.Replace(ported, `"cohere-swift/consistency-a"`, "null", 1), port, notApplicable},
			[]string{"base/consistency-a is Ported but names no Swift rule"},
		},
		"another verdict with a blank reason": {
			[]string{ported, port, strings.Replace(notApplicable, "No React.", " ", 1)},
			[]string{"structure/react-c gives no reason for having no rule in Swift"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			problems, problemsError := swiftVerdictProblems(registered, swiftRules,
				[]byte("["+strings.Join(row.rows, ",")+"]"))
			if problemsError != nil {
				test.Fatal(problemsError)
			}
			if !slices.Equal(problems, row.want) {
				test.Errorf("gave %q, want %q", problems, row.want)
			}
		})
	}
}
