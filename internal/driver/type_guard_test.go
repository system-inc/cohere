package driver

import (
	"bufio"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A held file's fixes from rules that found nothing in it at first, since they come once other fixes or the formatting
// are in, are said on the file by name, with why they were held, and fail the run. A rule some finding of the walk is
// of is named there instead.
func TestAHoldNoFindingNamesIsSaidOnItsFile(test *testing.T) {
	test.Parallel()
	holds := map[string][]*typeHold{
		"/b.ts":     {{leaves: "TS1: no", rules: []string{"first", "later", "last"}}},
		"/a.ts":     {{leaves: "TS2: no", rules: []string{"later"}, in: "c.ts"}},
		"/named.ts": {{leaves: "TS3: no", rules: []string{"first"}}},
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

// A whole check and a check of each file alone count a file's errors alike, a binder's among them, which the whole
// check says twice. Counted apart, a file that starts with one could take a new one like it for the old.
func TestAWholeCheckCountsAsEachFilesDoes(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"types":[]},"include":["*.ts"]}`,
		"twice.ts":      "export const one = 1;\nexport const one = 2;\nexport const wrong: string = 3;\n",
	})
	build := func() *program.Graph {
		graph, buildError := program.Build(
			program.Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: root},
		)
		if buildError != nil {
			test.Fatal(buildError)
		}
		return graph
	}
	parts := build().AllDiagnosticParts(test.Context())
	if len(parts.Bind) == 0 || len(parts.All()) == len(parts.Semantic) {
		test.Fatalf("the whole check says no binder's error twice, so this proves nothing: %d and %d",
			len(parts.Bind), len(parts.Semantic))
	}
	alone := build()
	whole := countedByFile(parts.All())
	each := countedByFile(alone.DiagnosticsOf(test.Context(), alone.ProjectFiles()))
	if !reflect.DeepEqual(whole, each) || len(whole) != 1 {
		test.Errorf("a whole check counts %v, and each file alone %v", whole, each)
	}
}
