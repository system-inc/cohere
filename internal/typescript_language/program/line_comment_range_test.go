package program_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// lineCommentRangeFindings is the unused-disable findings a walk reported, each as its message id, the comment
// it sits on and its description.
func lineCommentRangeFindings(source string, diagnostics []rule.Diagnostic) []string {
	found := []string{}
	for _, diagnostic := range diagnostics {
		if diagnostic.RuleName != "unused-disable" {
			continue
		}
		found = append(found, diagnostic.Message.Id+"|"+source[diagnostic.Range.Pos():diagnostic.Range.End()]+"|"+
			diagnostic.Message.Description)
	}
	return found
}

// A range directive written as a line comment silences nothing, so unused-disable reports it with a message
// saying a range is a block comment, rather than letting it do nothing in silence (#4yvrfnk). The finding the
// disable was written for is still reported, the finding carries no fix, and a block range beside it is quiet.
func TestALineCommentRangeIsReportedUnused(test *testing.T) {
	test.Parallel()
	source := strings.Join([]string{
		"// cohere-disable test-live -- the range meant",
		"debugger;",
		"// cohere-enable",
		"/* eslint-disable test-live -- a real range */",
		"debugger;",
		"/* eslint-enable test-live */",
		"",
	}, "\n")
	result := walkDeadDirectiveFixture(
		test,
		deadDirectiveGraph(test, test.TempDir(), source),
		rule_testing.EntriesOf(test, deadDirectiveRules()...),
	)

	got := lineCommentRangeFindings(source, result.Diagnostics)
	want := []string{
		"lineCommentRange|// cohere-disable test-live -- the range meant|" +
			"`// cohere-disable test-live` is a line comment, so it silences nothing: a range opens and closes " +
			"only in a block comment. Write `/* cohere-disable test-live */` and close it with " +
			"`/* cohere-enable test-live */`, or write `// cohere-disable-next-line test-live` for the next line alone.",
		"lineCommentRange|// cohere-enable|" +
			"`// cohere-enable` is a line comment, so it closes nothing: a range opens and closes only in a block " +
			"comment. Write `/* cohere-enable */`.",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		test.Fatalf("unused-disable findings\n got: %q\nwant: %q", got, want)
	}
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.RuleName == "unused-disable" && len(diagnostic.Fixes) != 0 {
			test.Errorf("a line-comment range carries a fix: %+v", diagnostic.Fixes)
		}
	}

	// The debugger under the line comment is reported, and the one in the block range is withheld.
	reported := 0
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.RuleName == "test-live" {
			reported++
			if line := strings.Count(source[:diagnostic.Range.Pos()], "\n"); line != 1 {
				test.Errorf("test-live reported on zero-based line %d, want 1, under the line comment", line)
			}
		}
	}
	if reported != 1 || result.Coverage.Suppressed != 1 {
		test.Fatalf("test-live reported %d and withheld %d, want 1 and 1", reported, result.Coverage.Suppressed)
	}
}

// unused-disable at off turns this report off too, as it does every finding about a directive, and the same
// file at error reports it, so the quiet run is the severity's doing.
func TestALineCommentRangeFollowsUnusedDisableSeverity(test *testing.T) {
	test.Parallel()
	source := "// eslint-disable no-var\nconst a = 1;\n"
	quiet := rule.Rule[rule.NoOptions]{
		Name: "test-quiet",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindSourceFile: func(node *ast.Node) {
				// Listens and reports nothing, so the file is walked.
			}}
		},
	}
	for _, shape := range []struct {
		severity string
		want     int
	}{
		{"error", 1},
		{"off", 0},
	} {
		test.Run(shape.severity, func(test *testing.T) {
			test.Parallel()
			directory := writeProject(test, map[string]string{
				"tsconfig.json": minimalConfiguration,
				"Cohere.ts": settings_fixture.CohereTypeScript(
					`{"rules": {"test-quiet": "error", "unused-disable": "` + shape.severity + `"}}`,
				),
				"main.ts": source,
			})
			graph, buildError := program.Build(
				program.Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory},
			)
			if buildError != nil {
				test.Fatalf("building: %v", buildError)
			}
			var loadError error
			graph.LintConfiguration, loadError = settings.Load(filepath.Join(directory, "Cohere.ts"))
			if loadError != nil {
				test.Fatalf("loading the config: %v", loadError)
			}
			result, walkError := graph.Walk(
				context.Background(),
				graph.ProjectFiles(),
				rule_testing.EntriesOf(test, quiet),
			)
			if walkError != nil {
				test.Fatalf("walking: %v", walkError)
			}
			if got := lineCommentRangeFindings(source, result.Diagnostics); len(got) != shape.want {
				test.Fatalf("at %s: %d findings, want %d: %q", shape.severity, len(got), shape.want, got)
			}
		})
	}
}

// A file whose every rule the findings cache replays is still read for its line-comment ranges, since the
// report is rebuilt on each run rather than replayed: the cold walk and the warm replay report the same one.
func TestALineCommentRangeIsReportedOnReplay(test *testing.T) {
	test.Parallel()
	source := "// cohere-disable test-quiet\nconst a = 1;\n"
	graph := deadDirectiveGraph(test, test.TempDir(), source)
	rules := rule_testing.EntriesOf(test, deadDirectiveRules()...)
	key := program.HashRuleSet([]string{"line-comment-range-fixture"})
	recording := program.NewFindingsReuse(key, nil, program.PathAnchor{})
	graph.FindingsReuse = recording
	cold := walkDeadDirectiveFixture(test, graph, rules)
	graph.FindingsReuse = program.NewFindingsReuse(key, recording.Recorded(), program.PathAnchor{})
	warm := walkDeadDirectiveFixture(test, graph, rules)
	if warm.FilesReplayed != 1 {
		test.Fatalf("replayed %d files, want 1", warm.FilesReplayed)
	}
	for name, result := range map[string]program.Result{"cold": cold, "warm": warm} {
		if got := lineCommentRangeFindings(source, result.Diagnostics); len(got) != 1 {
			test.Errorf("the %s run reported %d line-comment ranges, want 1: %q", name, len(got), got)
		}
	}
}
