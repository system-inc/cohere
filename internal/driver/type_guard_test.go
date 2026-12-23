package driver

import (
	"bufio"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A held file's fixes from rules that found nothing in it at first, since they come once other fixes or the formatting
// are in, are said on the file by name, with why they were held, and fail the run. A rule some finding of the walk is
// of is named there instead.
func TestAHoldNoFindingNamesIsSaidOnItsFile(test *testing.T) {
	test.Parallel()
	holds := map[string]typeHold{
		"/b.ts":     {leaves: "TS1: no", rules: []string{"first", "later", "last"}},
		"/a.ts":     {leaves: "TS2: no", rules: []string{"later"}, in: "c.ts"},
		"/named.ts": {leaves: "TS3: no", rules: []string{"first"}},
	}
	proposed := map[string][]rule.Diagnostic{
		"/b.ts": {{RuleName: "first"}}, "/named.ts": {{RuleName: "first"}, {RuleName: "first"}},
	}
	unnamed := holdsNoFindingNames(holds, proposed)
	if len(unnamed) != 2 || unnamed[0].fileName != "/a.ts" || unnamed[1].fileName != "/b.ts" ||
		!slices.Equal(unnamed[0].rules, []string{"later"}) ||
		!slices.Equal(unnamed[1].rules, []string{"later", "last"}) {
		test.Fatalf("the holds no finding names are %+v, want /a.ts's later and /b.ts's later and last", unnamed)
	}

	for _, lints := range []bool{false, true} {
		invocation := &cohereInvocation{streams: newRunStreams(nil, nil, nil)}
		var written strings.Builder
		out := bufio.NewWriter(&written)
		guard := &typeGuard{invocation: invocation, unnamed: unnamed}
		if failing := guard.reportHeld(out, nil, nil, lints); failing != 2 {
			test.Errorf("linting %t: %d holds fail the run, want 2", lints, failing)
		}
		flushStream(test, out)
		for _, said := range []string{
			"/a.ts:1:1 error fix this file has more to fix once its other fixes are in, by later, and none of them",
			"· not fixed: the rewrite leaves TS2: no, in c.ts",
			"/b.ts:1:1 error fix this file has more to fix once its other fixes are in, by later, last, and none",
			"· not fixed: this file's fixes (first, later, last) together leave TS1: no",
		} {
			if !strings.Contains(written.String(), said) {
				test.Errorf("linting %t: the run doesn't say %q\n%s", lints, said, written.String())
			}
		}
		if invocation.summary.Findings != 2 || invocation.summary.WarningFindings != 0 || !invocation.summary.failed() {
			test.Errorf("linting %t: the summary counts %d findings, %d of them warnings, want 2 that fail it",
				lints, invocation.summary.Findings, invocation.summary.WarningFindings)
		}
	}
}

// A hold no finding names is a warning when every rule it is from is one in the file, and an error when any isn't.
func TestAHoldFromWarningsAloneIsAWarning(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"extends":[],"rules":{"no-debugger":"warn","prefer-const":"error"}}`),
	})
	configuration, loadError := settings.Load(filepath.Join(root, "Cohere.ts"))
	if loadError != nil {
		test.Fatal(loadError)
	}
	for _, testCase := range []struct {
		rules []string
		want  string
	}{
		{[]string{"no-debugger"}, "warn"},
		{[]string{"no-debugger", "prefer-const"}, "error"},
		{[]string{"unnamed"}, "error"},
	} {
		held := unnamedHold{fileName: filepath.Join(root, "a.ts"), rules: testCase.rules}
		finding := unnamedHoldFinding(held, configuration)
		if finding.Severity != testCase.want {
			test.Errorf("a hold by %v is a %s, want %s", testCase.rules, finding.Severity, testCase.want)
		}
	}
}
