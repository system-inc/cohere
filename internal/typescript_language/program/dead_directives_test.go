package program_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/nexus"
)

func deadDirectiveRules() []rule.Rule[rule.NoOptions] {
	return []rule.Rule[rule.NoOptions]{
		{Name: "test-quiet", Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindSourceFile: func(node *ast.Node) {
				// Listens and reports nothing, so a directive naming this rule withholds nothing.
			}}
		}},
		{Name: "test-live", Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindDebuggerStatement: func(node *ast.Node) {
				ruleContext.ReportNode(node, rule.Message{Id: "debugger", Description: "debugger"})
			}}
		}},
	}
}

func deadDirectiveGraph(test *testing.T, root, source string) *program.Graph {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json", CurrentDirectory: root,
		FileSystem: program.NewMemoryFileSystem(map[string]string{
			filepath.Join(root, "tsconfig.json"): minimalConfiguration,
			filepath.Join(root, "main.ts"):       source,
		}),
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	return graph
}

func walkDeadDirectiveFixture(
	test *testing.T,
	graph *program.Graph,
	rules []rule.Entry,
) program.Result {
	test.Helper()
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules)
	if walkError != nil {
		test.Fatal(walkError)
	}
	return result
}

// Each shape checks the finding's own comment range and the fix pass's exact output. The
// filtered and live shapes share the dead fixture's rule set; mutants removing either eligibility
// or usage checks must turn those negative fixtures red. Fixes are re-walked to prove convergence.
func TestDeadDisableFindingsAndFixes(test *testing.T) {
	test.Parallel()
	for _, fixture := range []struct {
		name, source, fixed string
		filtered            bool
		want                int
	}{
		{
			"dead full run",
			"// eslint-disable-next-line test-quiet -- stale\nconst a = 1;\n",
			"const a = 1;\n",
			false,
			1,
		},
		{
			"same directive filtered run",
			"// eslint-disable-next-line test-quiet -- stale\nconst a = 1;\n",
			"// eslint-disable-next-line test-quiet -- stale\nconst a = 1;\n",
			true,
			0,
		},
		{
			"live",
			"// eslint-disable-next-line test-live -- needed\ndebugger;\n",
			"// eslint-disable-next-line test-live -- needed\ndebugger;\n",
			false,
			0,
		},
		{
			"dead beside live",
			"// eslint-disable-next-line test-quiet, test-live -- needed\ndebugger;\n",
			"// eslint-disable-next-line test-live -- needed\ndebugger;\n",
			false,
			1,
		},
		{
			"live beside dead",
			"// eslint-disable-next-line test-live, test-quiet -- needed\ndebugger;\n",
			"// eslint-disable-next-line test-live -- needed\ndebugger;\n",
			false,
			1,
		},
		{
			"dead beside unselected",
			"// eslint-disable-next-line test-quiet, plugin/not-selected -- keep\nconst a = 1;\n",
			"// eslint-disable-next-line plugin/not-selected -- keep\nconst a = 1;\n",
			false,
			1,
		},
		{
			"unselected beside dead",
			"/* cohere-disable plugin/not-selected, test-quiet -- keep */\nconst a = 1;\n",
			"/* cohere-disable plugin/not-selected -- keep */\nconst a = 1;\n",
			false,
			1,
		},
		{
			"all names dead",
			"// cohere-disable-next-line test-live, test-quiet\nconst a = 1;\n",
			"const a = 1;\n",
			false,
			1,
		},
		{"same line", "const a = 1; // cohere-disable-line test-quiet\n", "const a = 1; \n", false, 1},
		{"block between tokens", "const/* cohere-disable test-quiet */a = 1;\n", "const a = 1;\n", false, 1},
		{
			"multiline block",
			"/* eslint-disable\n test-quiet\n -- stale */\nconst a = 1;\n",
			"const a = 1;\n",
			false,
			1,
		},
		{
			"multiline partial keeps line breaks",
			"/* cohere-disable test-quiet,\n plugin/not-selected\n -- keep */\nconst a = 1;\n",
			"/* cohere-disable plugin/not-selected\n\n -- keep */\nconst a = 1;\n",
			false,
			1,
		},
		{"blanket dead", "/* eslint-disable */\nconst a = 1;\n", "const a = 1;\n", false, 1},
		{"blanket live", "/* eslint-disable */\ndebugger;\n", "/* eslint-disable */\ndebugger;\n", false, 0},
		{
			"unicode whitespace",
			"/* cohere-disable\u00a0test-quiet,\uFEFFplugin/not-selected -- keep */\nconst a = 1;\n",
			"/* cohere-disable\u00a0plugin/not-selected -- keep */\nconst a = 1;\n",
			false,
			1,
		},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			rules := rule_testing.EntriesOf(test, deadDirectiveRules()...)
			if fixture.filtered {
				rules = rules[1:]
			}
			lint := func(source string) []rule.Diagnostic {
				return walkDeadDirectiveFixture(test, deadDirectiveGraph(test, root, source), rules).Diagnostics
			}
			findings := lint(fixture.source)
			if len(findings) != fixture.want {
				test.Fatalf("got %d findings, want %d: %v", len(findings), fixture.want, diagnosticKeys(findings))
			}
			for _, finding := range findings {
				if finding.RuleName != "unused-disable" ||
					finding.Message.Id != "unusedDisable" ||
					len(finding.Fixes) != 1 {
					test.Fatalf("want one fixable unused-disable finding, got %+v", finding)
				}
				comment := fixture.source[finding.Range.Pos():finding.Range.End()]
				if !strings.HasPrefix(comment, "//") && !strings.HasPrefix(comment, "/*") {
					test.Fatalf("range is not the comment: %q", comment)
				}
			}
			fixed, fixTextError := edit.FixText(
				filepath.Join(root, "main.ts"),
				fixture.source,
				func(fileName, text string) ([]edit.Proposal, error) {
					return edit.ProposalsFrom(lint(text)), nil
				},
				2,
			)
			if fixTextError != nil {
				test.Fatal(fixTextError)
			}
			if fixed.Text != fixture.fixed {
				test.Fatalf("fixed text\n got %q\nwant %q", fixed.Text, fixture.fixed)
			}
			if after := lint(fixed.Text); len(after) != 0 {
				test.Fatalf("%d findings after fix, want 0", len(after))
			}
		})
	}
}

// The fix finds the reason where the parser does, whitespace, two or more dashes, whitespace (#w2ytm3q).
// A dash pair touching a name is part of it, so `test-quiet --why` is one name, and a quiet rule is
// registered under that spelling so the name can be proven dead. Cutting at the first `--` anywhere kept
// ` --why` as a reason and wrote `test-live --why`, one name that silences nothing, and the `debugger;`
// that `test-live` was suppressing came back. A search of the raw comment rather than the joined lines
// the parser reads dropped a star-continued reason, which require-description then reports. Each fix is
// relinted: no finding after it means `test-live` still suppresses.
func TestDeadDisableFixFindsTheReasonWhereTheParserDoes(test *testing.T) {
	test.Parallel()
	gluedName := rule.Rule[rule.NoOptions]{
		Name: "test-quiet --why",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindSourceFile: func(node *ast.Node) {
				// Listens and reports nothing, so a directive naming this rule withholds nothing.
			}}
		},
	}
	for _, fixture := range []struct{ name, source, fixed string }{
		{
			"a glued reason on a dead name",
			"// eslint-disable-next-line test-live, test-quiet --why\ndebugger;\n",
			"// eslint-disable-next-line test-live\ndebugger;\n",
		},
		{
			"a real reason",
			"// eslint-disable-next-line test-live, test-quiet -- why\ndebugger;\n",
			"// eslint-disable-next-line test-live -- why\ndebugger;\n",
		},
		{
			"a glued name kept beside a dead one",
			"// eslint-disable-next-line test-quiet, test-live, plugin/not-selected--why\ndebugger;\n",
			"// eslint-disable-next-line test-live, plugin/not-selected--why\ndebugger;\n",
		},
		// The parser reads a star-continued block with its lines joined, so `\n *-- why` is ` -- why`.
		{
			"a star-continued reason",
			"/* eslint-disable test-live, test-quiet\n *-- why */\ndebugger;\n",
			"/* eslint-disable test-live\n *-- why */\ndebugger;\n",
		},
		{
			"a star block whose reason is on its first line",
			"/* eslint-disable test-live, test-quiet -- why\n * more */\ndebugger;\n",
			"/* eslint-disable test-live -- why\n * more */\ndebugger;\n",
		},
		// Only the names are rewritten, so every star that opens a line stays (#1wj7gna).
		{
			"a star before a reason on a later line",
			"/* eslint-disable test-live, test-quiet\n   * -- why\n */\ndebugger;\n",
			"/* eslint-disable test-live\n   * -- why\n */\ndebugger;\n",
		},
		{
			"a star before a reason on a later CRLF line",
			"/* eslint-disable test-live, test-quiet\r\n * -- why\r\n */\r\ndebugger;\r\n",
			"/* eslint-disable test-live\r\n * -- why\r\n */\r\ndebugger;\r\n",
		},
		{
			"a star closing a block with no reason",
			"/* eslint-disable test-live, test-quiet\n *\n */\ndebugger;\n",
			"/* eslint-disable test-live\n *\n */\ndebugger;\n",
		},
		{
			"names on lines of their own",
			"/* eslint-disable test-quiet,\n * test-live\n * -- why */\ndebugger;\n",
			"/* eslint-disable test-live\n *\n * -- why */\ndebugger;\n",
		},
		{
			"a directive that starts on the block's second line",
			"/*\n * eslint-disable test-live, test-quiet\n * -- why\n */\ndebugger;\n",
			"/*\n * eslint-disable test-live\n * -- why\n */\ndebugger;\n",
		},
		{
			"a directive on a doc comment's second line, with no reason",
			"/**\n * eslint-disable test-live, test-quiet\n */\ndebugger;\n",
			"/**\n * eslint-disable test-live\n */\ndebugger;\n",
		},
		{
			"a comma after the last name",
			"// eslint-disable-next-line test-live, test-quiet, -- why\ndebugger;\n",
			"// eslint-disable-next-line test-live -- why\ndebugger;\n",
		},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			rules := rule_testing.EntriesOf(test, append(deadDirectiveRules(), gluedName)...)
			lint := func(source string) program.Result {
				return walkDeadDirectiveFixture(test, deadDirectiveGraph(test, root, source), rules)
			}
			if findings := lint(fixture.source).Diagnostics; len(findings) != 1 ||
				findings[0].RuleName != "unused-disable" {
				test.Fatalf("want one unused-disable finding, got %v", diagnosticKeys(findings))
			}
			fixed, fixTextError := edit.FixText(
				filepath.Join(root, "main.ts"),
				fixture.source,
				func(fileName, text string) ([]edit.Proposal, error) {
					return edit.ProposalsFrom(lint(text).Diagnostics), nil
				},
				2,
			)
			if fixTextError != nil {
				test.Fatal(fixTextError)
			}
			if fixed.Text != fixture.fixed {
				test.Fatalf("fixed text\n got %q\nwant %q", fixed.Text, fixture.fixed)
			}
			if after := lint(fixed.Text); len(after.Diagnostics) != 0 || after.Coverage.Suppressed != 1 {
				test.Fatalf(
					"after the fix: %v findings and %d withheld, want none and test-live's one",
					diagnosticKeys(after.Diagnostics),
					after.Coverage.Suppressed,
				)
			}
		})
	}
}

// A cached live name remains live when the same comment has a dead name. The cold run plants
// a withheld finding, and the warm run must replay it by rule, not merely mark the whole comment used.
func TestDeadDisableFindingsSurviveReplay(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	source := "// cohere-disable-next-line test-quiet, test-live -- needed\ndebugger;\n"
	graph := deadDirectiveGraph(test, root, source)
	rules := rule_testing.EntriesOf(test, deadDirectiveRules()...)
	key := program.HashRuleSet([]string{"dead-directive-fixture"})
	recording := program.NewFindingsReuse(key, nil, program.PathAnchor{})
	graph.FindingsReuse = recording
	cold := walkDeadDirectiveFixture(test, graph, rules)
	cache := recording.Recorded()
	if len(cache.Entries) != 1 || len(cache.Entries[0].Withheld) != 1 {
		test.Fatalf("want 1 cached file with 1 withheld finding, got %+v", cache.Entries)
	}
	graph.FindingsReuse = program.NewFindingsReuse(key, cache, program.PathAnchor{})
	warm := walkDeadDirectiveFixture(test, graph, rules)
	if warm.FilesReplayed != 1 {
		test.Fatalf("replayed %d files, want 1", warm.FilesReplayed)
	}
	for _, result := range []program.Result{cold, warm} {
		if result.Coverage.Suppressed != 1 || len(result.Diagnostics) != 1 {
			test.Fatalf("want 1 withheld and 1 dead finding, got %+v", result)
		}
		fixed, fixTextError := edit.FixText(
			filepath.Join(root, "main.ts"),
			source,
			func(fileName, text string) ([]edit.Proposal, error) {
				if text != source {
					return nil, nil
				}
				return edit.ProposalsFrom(result.Diagnostics), nil
			},
			2,
		)
		if fixTextError != nil {
			test.Fatal(fixTextError)
		}
		if want := "// cohere-disable-next-line test-live -- needed\ndebugger;\n"; fixed.Text != want {
			test.Fatalf("replay fixed %q, want %q", fixed.Text, want)
		}
	}
}

// These are the wire keys from the adjudication. The real abbreviation rule exempts them, so
// their directives are dead, while a planted abbreviated binding proves the selected rule fires.
func TestDeadDisableWireKeysUseTheRealAbbreviationRule(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	// The rule judges a property name where its declaration is ours (#nweav21): at the interface, where
	// the two directives below are live, and never again at a literal key filling that declaration, where
	// all three are dead. last_modified carries no directive at the interface, since snake case isn't this
	// rule's to report.
	source := "interface Payload {\nlast_modified: number;\n" +
		"// cohere-disable-next-line nexus/consistency-no-abbreviated-identifier -- wire spelling\n" +
		"durationMs: number;\n" +
		"// cohere-disable-next-line nexus/consistency-no-abbreviated-identifier -- wire spelling\nmax: number;\n}\n" +
		"export const payload: Payload = {\n" +
		"// cohere-disable-next-line nexus/consistency-no-abbreviated-identifier -- wire spelling\n" +
		"last_modified: 1,\n" +
		"// cohere-disable-next-line nexus/consistency-no-abbreviated-identifier -- wire spelling\ndurationMs: 2,\n" +
		"// cohere-disable-next-line nexus/consistency-no-abbreviated-identifier -- wire spelling\nmax: 3,\n};\n"
	subject := nexus.ConsistencyNoAbbreviatedIdentifier
	full := walkDeadDirectiveFixture(
		test,
		deadDirectiveGraph(test, root, source),
		[]rule.Entry{rule_testing.EntryOf(test, subject)},
	)
	if len(full.Diagnostics) != 3 || full.Coverage.Suppressed != 2 {
		test.Fatalf(
			"got %d wire-key findings and %d withheld, want 3 dead at the literal and 2 live at the interface",
			len(full.Diagnostics),
			full.Coverage.Suppressed,
		)
	}
	for _, finding := range full.Diagnostics {
		if finding.RuleName != "unused-disable" || len(finding.Fixes) != 1 {
			test.Fatalf("want a fixable dead directive, got %+v", finding)
		}
	}
	filtered := walkDeadDirectiveFixture(
		test,
		deadDirectiveGraph(test, root, source),
		rule_testing.EntriesOf(test, deadDirectiveRules()[:1]...),
	)
	if len(filtered.Diagnostics) != 0 {
		test.Fatalf("filtered run reported %d findings, want 0", len(filtered.Diagnostics))
	}
	live := "// cohere-disable-next-line nexus/consistency-no-abbreviated-identifier -- needed\nconst max = 1;\n"
	suppressed := walkDeadDirectiveFixture(
		test,
		deadDirectiveGraph(test, root, live),
		[]rule.Entry{rule_testing.EntryOf(test, subject)},
	)
	if len(suppressed.Diagnostics) != 0 || suppressed.Coverage.Suppressed != 1 {
		test.Fatalf(
			"live directive: %d findings, %d withheld; want 0 and 1",
			len(suppressed.Diagnostics),
			suppressed.Coverage.Suppressed,
		)
	}
	control := walkDeadDirectiveFixture(
		test,
		deadDirectiveGraph(test, root, "const max = 1;\n"),
		[]rule.Entry{rule_testing.EntryOf(test, subject)},
	)
	if len(control.Diagnostics) != 1 || control.Diagnostics[0].RuleName != subject.Name {
		test.Fatalf("stripped binding control: want 1 abbreviation finding, got %+v", control.Diagnostics)
	}
}
