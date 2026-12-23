package edit

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rules/nexus"
)

// proposeFromRules runs real rules over the current text and collects their fixes.
//
// Every synthetic test in this package hands the fix pass proposals a test author wrote, which proves
// the fix pass's arithmetic and proves nothing about whether a real rule's ranges line up with it.
// This closes that: the offsets come from the parser, through a shipped rule, into the fix pass, and
// the assertion is on the resulting file.
//
// Driving real rules this way is what surfaced the trivia defect these tests now pin. Reasoning
// about ranges would not have found it, because every range involved was individually defensible.
//
// The rules come bound, so one call can hand rules of different options types.
func proposeFromRules(rules ...rule.Bound) Propose {
	return func(fileName string, text string) ([]Proposal, error) {
		diagnostics, diagnosticsError := diagnosticsFromRules(fileName, text, rules...)
		return ProposalsFrom(diagnostics), diagnosticsError
	}
}

// diagnosticsFromRules is what rules report on one file, each handed a real program that holds it, as a run hands
// them one: a rule that asks its program where an import leads offers no fix without it.
//
// The program is built from memory, at the file's own path, anew for the text each pass leaves. It has no library and
// no types, which no rule driven here needs, so a build is cheap. rule_testing builds the same for a rule's own tests,
// and imports this package.
func diagnosticsFromRules(fileName string, text string, rules ...rule.Bound) ([]rule.Diagnostic, error) {
	rooted := fileName
	if !tspath.IsRootedDiskPath(rooted) {
		rooted = "/repository/" + rooted
	}
	rooted = tspath.NormalizePath(rooted)
	directory, base := path.Split(rooted)
	configurationFileName := path.Join(directory, "tsconfig.json")

	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: configurationFileName,
		CurrentDirectory:      path.Clean(directory),
		SingleThreaded:        true,
		Overlay: map[string]string{
			configurationFileName: `{ "compilerOptions": { "noLib": true, "types": [], "module": "esnext", ` +
				`"moduleResolution": "bundler", "jsx": "preserve", "noEmit": true }, "files": ["` + base + `"] }`,
			rooted: text,
		},
	})
	if buildError != nil {
		return nil, buildError
	}
	sourceFile := graph.Program.GetSourceFile(tspath.RootedFilePath(rooted))
	if sourceFile == nil {
		return nil, fmt.Errorf("the program built for %s doesn't hold it", rooted)
	}

	var diagnostics []rule.Diagnostic
	for _, subject := range rules {
		listeners := subject.Run(rule.Context{
			SourceFile: sourceFile,
			Program:    rule.ViewProgram(graph.Program, sourceFile, subject.Traits),
			Report: func(diagnostic rule.Diagnostic) {
				diagnostic.RuleName = subject.Name
				diagnostics = append(diagnostics, diagnostic)
			},
		})
		walkForRules(sourceFile.AsNode(), listeners)
	}
	return diagnostics, nil
}

// unconfigured is subject bound to the zero Given, as a bare severity runs it and as nil options used to.
func unconfigured[Options any](subject rule.Rule[Options]) rule.Bound {
	return rule.Bind(subject, rule.Given[Options]{})
}

func walkForRules(node *ast.Node, listeners rule.Listeners) {
	if node == nil {
		return
	}
	if listener, isListening := listeners[node.Kind]; isListening {
		listener(node)
	}
	node.ForEachChild(func(child *ast.Node) bool {
		walkForRules(child, listeners)
		return false
	})
}

// A real rule's fix must land at the right bytes and produce a file that still parses. This is the
// end-to-end proof: the rule computes ranges against a real parse, and the fix pass applies them.
func TestARealRuleFixLandsCorrectly(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	fileName := filepath.Join(directory, "imports.ts")
	source := "import * as NodeFileSystem from 'fs';\n" +
		"import * as NodePath from 'path';\n" +
		"import * as NodeOperatingSystem from 'os';\n" +
		"\n" +
		"export const roots = [NodeFileSystem, NodePath, NodeOperatingSystem];\n"

	if writeError := os.WriteFile(fileName, []byte(source), 0o644); writeError != nil {
		test.Fatal(writeError)
	}

	result, fixFileError := FixFile(
		rootOf(test, fileName),
		fileName,
		proposeFromRules(unconfigured(nexus.ImportRequireNodeNamespace)),
		DefaultMaximumPasses,
	)
	if fixFileError != nil {
		test.Fatalf("unexpected error: %v", fixFileError)
	}

	if !result.Changed {
		test.Fatalf("the rule proposes fixes for three bare specifiers and none landed: %+v", result)
	}

	written, readError := os.ReadFile(fileName)
	if readError != nil {
		test.Fatal(readError)
	}
	got := string(written)

	want := "import * as NodeFileSystem from 'node:fs';\n" +
		"import * as NodePath from 'node:path';\n" +
		"import * as NodeOperatingSystem from 'node:os';\n" +
		"\n" +
		"export const roots = [NodeFileSystem, NodePath, NodeOperatingSystem];\n"

	if got != want {
		test.Fatalf("the rewrite is wrong:\n  want %q\n  got  %q", want, got)
	}

	// Three fixes to one file, and every one measured against text the earlier ones moved. This is
	// the offset case in its real form rather than its synthetic one.
	if len(result.Applied) != 3 {
		test.Fatalf("expected 3 fixes applied, got %d", len(result.Applied))
	}

	if parses, reason := Parses(fileName, got); !parses {
		test.Fatalf("the rewritten file does not parse: %s", reason)
	}
}

// The same rule must reach a fixpoint: after its fixes land, re-running proposes nothing.
//
// A rule whose fix does not actually silence its own finding would loop to the pass ceiling, and
// that is worth catching here rather than discovering it on a whole tree.
func TestARealRuleConvergesInTwoPasses(test *testing.T) {
	test.Parallel()
	source := "import * as NodeFileSystem from 'fs';\n"

	result, fixTextError := FixText(
		"imports.ts",
		source,
		proposeFromRules(unconfigured(nexus.ImportRequireNodeNamespace)),
		DefaultMaximumPasses,
	)
	if fixTextError != nil {
		test.Fatalf("unexpected error: %v", fixTextError)
	}

	if !result.Converged {
		test.Fatalf("a real rule did not converge: %+v", result)
	}
	// One pass to apply, one to confirm nothing is left.
	if result.Passes != 2 {
		test.Fatalf("expected 2 passes, got %d", result.Passes)
	}
	if result.Text != "import * as NodeFileSystem from 'node:fs';\n" {
		test.Fatalf("unexpected result: %q", result.Text)
	}
}

// A rule's fix must replace a node's own text and leave the trivia before it alone.
//
// This fixture found a live defect rather than confirming a known-good behavior, and it is kept
// because the defect is easy to reintroduce. `node.Loc.Pos()` in typescript-go is the position
// before leading trivia, so the range for the specifier in `import * as X from 'fs'` spans
// `" 'fs'"`, the space included. The original `rule.ReplaceNode` used `node.Loc` directly, so a
// rule replacing that node also deleted the whitespace, producing `from'node:fs'`.
//
// The reason it matters more than its cosmetics, and the reason it belongs in this package's tests
// rather than only in the rule package's: the corrupted output still parses. The refusal guard here
// catches a rewrite that breaks syntax, and this one does not break syntax: it silently ate a
// space, a newline, or an entire comment, and every downstream check stayed green. A helper handing
// the fix pass a range wider than the rule meant is damage no validation downstream can detect. The
// parse guard is necessary and not sufficient, and this fixture is the standing proof of that gap.
//
// Fixed in internal/rule/rule.go, which now trims through `TokenRange`. The three shapes below are
// the ones measured as broken before the fix.
func TestReplaceNodeMustNotEatLeadingTrivia(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name   string
		source string
		want   string
	}{
		{
			name:   "space before the specifier",
			source: "import * as NodeFileSystem from 'fs';\n",
			want:   "import * as NodeFileSystem from 'node:fs';\n",
		},
		{
			name:   "newline before the specifier",
			source: "import * as NodeFileSystem from\n\t'fs';\n",
			want:   "import * as NodeFileSystem from\n\t'node:fs';\n",
		},
		{
			name:   "comment before the specifier",
			source: "import * as NodeFileSystem from /* pinned */ 'fs';\n",
			want:   "import * as NodeFileSystem from /* pinned */ 'node:fs';\n",
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result, fixTextError := FixText(
				"imports.ts",
				testCase.source,
				proposeFromRules(unconfigured(nexus.ImportRequireNodeNamespace)),
				DefaultMaximumPasses,
			)
			if fixTextError != nil {
				test.Fatalf("unexpected error: %v", fixTextError)
			}
			if result.Text != testCase.want {
				test.Fatalf("trivia was consumed by the fix:\n  want %q\n  got  %q", testCase.want, result.Text)
			}
		})
	}
}

// A rule that reports without a fix must leave the file alone. Most rules are in this shape
// deliberately: the namespace case in this very rule declines to fix because rewriting the import
// without re-rooting its references through scope would leave the file uncompilable.
func TestAFindingWithNoFixChangesNothing(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	fileName := filepath.Join(directory, "named.ts")
	// A named import of a builtin: reported, and deliberately not fixed.
	source := "import { readFileSync } from 'node:fs';\n\nexport const read = readFileSync;\n"

	if writeError := os.WriteFile(fileName, []byte(source), 0o644); writeError != nil {
		test.Fatal(writeError)
	}

	// A rule that reported nothing would leave the file alone as well, and prove nothing of a finding.
	reported, reportedError := diagnosticsFromRules(fileName, source, unconfigured(nexus.ImportRequireNodeNamespace))
	if reportedError != nil {
		test.Fatal(reportedError)
	}
	if len(reported) != 1 || len(reported[0].Fixes) != 0 {
		test.Fatalf("the rule reports %+v, want one finding with no fix", reported)
	}

	result, fixFileError := FixFile(
		rootOf(test, fileName),
		fileName,
		proposeFromRules(unconfigured(nexus.ImportRequireNodeNamespace)),
		DefaultMaximumPasses,
	)
	if fixFileError != nil {
		test.Fatalf("unexpected error: %v", fixFileError)
	}
	if result.Changed {
		test.Fatalf("a finding with no fix caused a rewrite")
	}

	onDisk, readError := os.ReadFile(fileName)
	if readError != nil {
		test.Fatal(readError)
	}
	if string(onDisk) != source {
		test.Fatalf("the file changed:\n  want %q\n  got  %q", source, onDisk)
	}
}

// A rule whose proposed fix breaks syntax must be refused, with the file left untouched.
//
// The synthetic tests in this package prove the guard works on ranges a test author wrote. This
// proves it fires on a proposal that arrived through the real rule interface, which is the path a
// genuinely wrong rule would take. A rule cannot damage a file it has no way to write to, and this
// is what that sentence actually means in practice.
var breakingRule = rule.Rule[rule.NoOptions]{
	Name: "probe-break-syntax",
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindFunctionDeclaration: func(node *ast.Node) {
				body := node.AsFunctionDeclaration().Body
				if body == nil {
					return
				}
				ruleContext.Report(rule.Diagnostic{
					Range:      node.Loc,
					Message:    rule.Message{Id: "break"},
					SourceFile: ruleContext.SourceFile,
					Fixes:      []rule.Fix{ruleContext.ReplaceNode(body, "{ return (1; }")},
				})
			},
		}
	},
}

func TestARuleProposingBrokenSyntaxIsRefused(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	fileName := filepath.Join(directory, "probe.ts")
	source := "export function alpha() { return 1; }\n"

	if writeError := os.WriteFile(fileName, []byte(source), 0o644); writeError != nil {
		test.Fatal(writeError)
	}

	result, fixFileError := FixFile(
		rootOf(test, fileName),
		fileName,
		proposeFromRules(unconfigured(breakingRule)),
		DefaultMaximumPasses,
	)
	if fixFileError != nil {
		test.Fatalf("unexpected error: %v", fixFileError)
	}
	if result.Changed {
		test.Fatalf("a syntax-breaking fix from a real rule was written")
	}

	onDisk, readError := os.ReadFile(fileName)
	if readError != nil {
		test.Fatal(readError)
	}
	if string(onDisk) != source {
		test.Fatalf("the file was modified:\n  want %q\n  got  %q", source, onDisk)
	}

	refused := false
	for _, rejection := range result.Rejected {
		if strings.HasPrefix(rejection.Reason, ReasonParseFailure) {
			refused = true
		}
	}
	if !refused {
		test.Fatalf("no parse-failure refusal was recorded: %+v", result.Rejected)
	}
}

// nonSilencingRule wraps a case clause's statements in braces and never stops proposing it.
//
// This is the shape a real rule takes when its fix does not silence its own finding: the finding is
// re-reported against the rewritten text every pass, so the fix lands again, and again, until the
// budget runs out. It is written as a probe rather than found in the catalog because no shipped rule
// does this today: every ReportNodeWithFixes site emits one fix that removes its own trigger. The
// guard is worth having precisely because it is unreachable now: it costs nothing today and the
// first rule to get this wrong will be caught by the fix pass rather than by a developer reading a
// file full of nested braces.
var nonSilencingRule = rule.Rule[rule.NoOptions]{
	Name: "probe-never-silences",
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindCaseBlock: func(node *ast.Node) {
				caseBlock := node.AsCaseBlock()
				if caseBlock == nil || caseBlock.Clauses == nil {
					return
				}
				for _, clauseNode := range caseBlock.Clauses.Nodes {
					clause := clauseNode.CaseOrDefaultClauseData()
					if clause == nil || clause.Statements == nil {
						continue
					}
					statements := clause.Statements.Nodes
					if len(statements) == 0 {
						continue
					}
					ruleContext.Report(rule.Diagnostic{
						Range:      clauseNode.Loc,
						Message:    rule.Message{Id: "wrap"},
						SourceFile: ruleContext.SourceFile,
						Fixes: []rule.Fix{
							ruleContext.InsertBefore(statements[0], "{ "),
							ruleContext.InsertAfter(statements[len(statements)-1], " }"),
						},
					})
				}
			},
		}
	},
}

// A file that exhausts the pass budget is left exactly as it was found.
//
// The fix pass used to keep the last pass that parsed, reasoning that it was a valid file. It is: ten
// passes of this rule produce `{ { { ... } } }`, which parses and is nobody's code. Parsing and
// being finished are different properties, and only the first one was ever checked.
func TestAFileThatDoesNotConvergeIsNotWritten(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	fileName := filepath.Join(directory, "switch.ts")
	source := "switch (x) {\n\tcase 1:\n\t\tconst a = 1;\n\t\tbreak;\n}\n"

	if writeError := os.WriteFile(fileName, []byte(source), 0o644); writeError != nil {
		test.Fatal(writeError)
	}

	result, fixFileError := FixFile(
		rootOf(test, fileName),
		fileName,
		proposeFromRules(unconfigured(nonSilencingRule)),
		DefaultMaximumPasses,
	)
	if fixFileError != nil {
		test.Fatalf("unexpected error: %v", fixFileError)
	}

	if result.Converged {
		test.Fatalf("the probe rule cannot converge; the test proves nothing if it did")
	}
	if result.Changed {
		test.Fatalf("a file that never reached a fixpoint was reported as changed")
	}
	if len(result.Applied) != 0 {
		test.Fatalf("fixes from a discarded run were reported as applied: %d", len(result.Applied))
	}

	onDisk, readError := os.ReadFile(fileName)
	if readError != nil {
		test.Fatal(readError)
	}
	if string(onDisk) != source {
		test.Fatalf("the file was rewritten:\n  want %q\n  got  %q", source, string(onDisk))
	}
	if result.Text != source {
		test.Fatalf("the result text is not the original:\n  want %q\n  got  %q", source, result.Text)
	}
}

// The refusal names the rule that would not settle, not only the file it landed on.
//
// A reader handed a filename goes and reads code that is not the problem. The rule is the defect.
func TestNonConvergenceNamesTheRule(test *testing.T) {
	test.Parallel()
	source := "switch (x) {\n\tcase 1:\n\t\tconst a = 1;\n\t\tbreak;\n}\n"

	result, fixTextError := FixText(
		"switch.ts",
		source,
		proposeFromRules(unconfigured(nonSilencingRule)),
		DefaultMaximumPasses,
	)
	if fixTextError != nil {
		test.Fatalf("unexpected error: %v", fixTextError)
	}

	if len(result.UnconvergedRules) != 1 || result.UnconvergedRules[0] != "probe-never-silences" {
		test.Fatalf("expected the rule named, got %v", result.UnconvergedRules)
	}

	// The rejection survives the refusal rather than being replaced by it.
	found := false
	for _, rejection := range result.Rejected {
		if strings.Contains(rejection.Reason, ReasonPassesReached) {
			found = true
		}
	}
	if !found {
		test.Fatalf("the pass-budget rejection was dropped: %+v", result.Rejected)
	}

	summary := Summarize([]FileResult{result})
	if len(summary.UnconvergedRules) != 1 || summary.UnconvergedRules[0] != "probe-never-silences" {
		test.Fatalf("the summary does not name the rule: %v", summary.UnconvergedRules)
	}
	if len(summary.FilesNotConverged) != 1 {
		test.Fatalf("the summary does not name the file: %v", summary.FilesNotConverged)
	}
}

// siblingOverlapRule reports one diagnostic whose two fixes overlap each other, a repair no pass can write whole.
var siblingOverlapRule = rule.Rule[rule.NoOptions]{
	Name: "probe-sibling-overlap",
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindStringLiteral: func(node *ast.Node) {
				start, end := node.Loc.Pos(), node.Loc.End()
				ruleContext.Report(rule.Diagnostic{
					Range:      node.Loc,
					Message:    rule.Message{Id: "sib"},
					SourceFile: ruleContext.SourceFile,
					Fixes: []rule.Fix{
						rule.ReplaceRange(ruleContext.SourceFile.Loc.WithPos(start).WithEnd(end), `"A"`),
						rule.ReplaceRange(ruleContext.SourceFile.Loc.WithPos(start+1).WithEnd(end), `B"`),
					},
				})
			},
		}
	},
}

// A finding whose own two fixes overlap lands neither (#q9r5b28). With each judged alone the first landed without the
// second, and the half parsed, so no guard after it could tell the file held an edit nobody proposed.
func TestAFindingWhoseOwnFixesOverlapLandsNeither(test *testing.T) {
	test.Parallel()
	source := "const a = \"xy\";\n"

	result, fixTextError := FixText(
		"p.ts",
		source,
		proposeFromRules(unconfigured(siblingOverlapRule)),
		DefaultMaximumPasses,
	)
	if fixTextError != nil {
		test.Fatalf("unexpected error: %v", fixTextError)
	}
	if result.Text != source || result.Changed || len(result.Applied) != 0 || !result.Converged {
		test.Fatalf("the file ends as %q with %d repairs applied, want it left as it was",
			result.Text, len(result.Applied))
	}
	if len(result.Rejected) != 1 || result.Rejected[0].Reason != ReasonOverlap ||
		result.Rejected[0].ConflictsWith != siblingOverlapRule.Name {
		test.Fatalf("refused %+v, want one overlap, with the rule itself", result.Rejected)
	}
}
