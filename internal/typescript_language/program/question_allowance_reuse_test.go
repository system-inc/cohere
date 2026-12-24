package program_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// spentFiles is a project whose a.ts and b.ts name one type, deeper than the checker goes, that only a rule asks for.
func spentFiles() map[string]string {
	return map[string]string{
		"tsconfig.json": strings.Replace(minimalConfiguration, `"noEmit": true`,
			`"noEmit": true, "skipLibCheck": true`, 1),
		"deep.d.ts": "type Deep<Size extends number, Held extends unknown[] = []> =\n" +
			"    Held['length'] extends Size ? Held : Deep<Size, [...Held, 0]>;\nexport type TooDeep = Deep<5000>;\n",
		"a.ts": "import type { TooDeep } from './deep';\nexport interface FirstInterface { readonly held: TooDeep }\n",
		"b.ts": "import type { TooDeep } from './deep';\nexport interface SecondInterface { readonly held: TooDeep }\n",
		"c.ts": "export const plain = 1;\n",
	}
}

// sharedDeepTypeRule asks each file that imports deep.d.ts for the type it takes from there, and says so of the file
// when it was given one that is not `any`. So a file it was given `any` for reads as clean.
func sharedDeepTypeRule(graph *program.Graph) rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name:             "test/asks-for-the-deep-type",
		NeedsTypeChecker: true,
		Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindImportDeclaration: func(node *ast.Node) {
				for _, sourceFile := range graph.Program.GetSourceFiles() {
					if path.Base(sourceFile.FileName().AsString()) != "deep.d.ts" {
						continue
					}
					statements := sourceFile.Statements.Nodes
					deep := statements[len(statements)-1].AsTypeAliasDeclaration().Type
					if !isAny(ruleContext.TypeChecker, deep) {
						ruleContext.ReportNode(node, rule.Message{Id: "known", Description: "the type is known"})
					}
				}
			}}
		},
	}
}

// spentGraph is the project at root on one checker, so a.ts and b.ts are judged on the same one, in that order.
func spentGraph(test *testing.T, root string) *program.Graph {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json", CurrentDirectory: root, Checkers: 1,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	return graph
}

// walkSpent walks files of graph with a findings cache that holds what previous left, and says which files the rule
// ended on, how many replayed, and what the walk leaves.
//
// Mutates: graph is given the findings cache
func walkSpent(
	test *testing.T,
	graph *program.Graph,
	files []*ast.SourceFile,
	previous *program.LintCache,
) (ended []string, replayed int, recorded *program.LintCache) {
	test.Helper()
	graph.FindingsReuse = program.NewFindingsReuse(sha256.Sum256([]byte("options")), previous, program.PathAnchor{})
	result, walkError := graph.Walk(context.Background(), files,
		rule_testing.EntriesOf(test, sharedDeepTypeRule(graph)))
	if walkError != nil {
		test.Fatal(walkError)
	}
	for _, crash := range result.Coverage.RulesCrashed {
		ended = append(ended, path.Base(crash.FileName))
	}
	return ended, result.FilesReplayed, graph.FindingsReuse.Recorded()
}

// The checker gives up on a type for a.ts and hands b.ts the `any` it made up, with no word, so b.ts reads as clean.
// That run names the rule, and leaves nothing: with a.ts mended alone, the next judges b.ts again and is told.
func TestAFileJudgedAfterTheCheckerGaveUpIsJudgedAgain(test *testing.T) {
	test.Parallel()
	root := writeProject(test, spentFiles())
	graph := spentGraph(test, root)
	ended, _, recorded := walkSpent(test, graph, graph.ProjectFiles(), nil)
	if fmt.Sprint(ended) != "[a.ts]" {
		test.Fatalf("the rule ended on %v, not on a.ts alone, so b.ts was told and shows nothing", ended)
	}
	if recorded != nil {
		test.Errorf("a run the checker gave up in left %d files' findings", len(recorded.Entries))
	}

	mended := "export interface FirstInterface { readonly held: string }\n"
	if writeError := os.WriteFile(filepath.Join(root, "a.ts"), []byte(mended), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	graph = spentGraph(test, root)
	if ended, _, _ = walkSpent(test, graph, graph.ProjectFiles(), recorded); fmt.Sprint(ended) != "[b.ts]" {
		test.Errorf("with a.ts mended the rule ended on %v, want b.ts, which it was never answered about", ended)
	}
}

// A fix hands on nothing of a walk the checker gave up in. The program after it judges b.ts again and is told, as with
// no cache, and what an earlier run saved still serves c.ts. The run leaves nothing, whether or not a walk follows the
// fix.
func TestAWalkAfterAFixIsHandedNothingOfOneTheCheckerGaveUpIn(test *testing.T) {
	test.Parallel()
	const plain = "export interface FirstInterface { readonly held: string }\n"
	files := spentFiles()
	deep := files["deep.d.ts"]
	files["deep.d.ts"] = strings.Replace(deep, "Deep<5000>", "Deep<50>", 1)
	root := writeProject(test, files)
	earlier := spentGraph(test, root)
	_, _, saved := walkSpent(test, earlier, earlier.ProjectFiles(), nil)
	writeForTest(test, root, "deep.d.ts", deep)

	graph := spentGraph(test, root)
	if ended, _, _ := walkSpent(test, graph, graph.ProjectFiles(), saved); fmt.Sprint(ended) != "[a.ts]" {
		test.Fatalf("the rule ended on %v, not on a.ts alone, so b.ts was told and shows nothing", ended)
	}
	writeForTest(test, root, "a.ts", plain)
	after := graph.FindingsReuse.After(sha256.Sum256([]byte("options")), saved)
	if after.Recorded() != nil {
		test.Error("a run that ends after the fix leaves findings of a walk the checker gave up in")
	}
	fixed := spentGraph(test, root)
	fixed.FindingsReuse = after
	result, walkError := fixed.Walk(context.Background(), fixed.ProjectFiles(),
		rule_testing.EntriesOf(test, sharedDeepTypeRule(fixed)))
	if walkError != nil {
		test.Fatal(walkError)
	}
	if crashes := result.Coverage.RulesCrashed; len(crashes) != 1 || path.Base(crashes[0].FileName) != "b.ts" {
		test.Errorf("after the fix the rule ended on %v, want b.ts, which it was never answered about", crashes)
	}
	if len(result.KeptFiles) != 0 || !result.ReplayedFiles[filepath.ToSlash(filepath.Join(root, "c.ts"))] {
		test.Errorf("it kept %v and replayed %v, want nothing kept and the earlier run's c.ts", result.KeptFiles,
			result.ReplayedFiles)
	}
}

// What a walk leaves rests on the checkers it asked, so a later walk of one graph leaves nothing either, whichever
// cache it has. The checker tells it nothing, over a file the rule isn't ended on, so it names the rule the first walk
// ended, or it would read as whole.
func TestALaterWalkOfAGraphThatGaveUpLeavesNothing(test *testing.T) {
	test.Parallel()
	graph := spentGraph(test, writeProject(test, spentFiles()))
	walkSpent(test, graph, []*ast.SourceFile{allowanceFile(test, graph, "a.ts")}, nil)
	ended, _, recorded := walkSpent(test, graph, []*ast.SourceFile{allowanceFile(test, graph, "b.ts")}, nil)
	if fmt.Sprint(ended) != "[a.ts]" || recorded != nil {
		test.Errorf("the second walk names the rule on %v and left %v, want a.ts and nothing", ended, recorded)
	}
}

// A run in which the checker gave up on nothing leaves every file it judged, and the next replays them all.
func TestARunTheCheckerAnsweredInFullLeavesEveryFile(test *testing.T) {
	test.Parallel()
	files := spentFiles()
	files["deep.d.ts"] = strings.Replace(files["deep.d.ts"], "Deep<5000>", "Deep<50>", 1)
	root := writeProject(test, files)
	graph := spentGraph(test, root)
	ended, _, recorded := walkSpent(test, graph, graph.ProjectFiles(), nil)
	if len(ended) != 0 || recorded == nil || len(recorded.Entries) != len(graph.ProjectFiles()) {
		test.Fatalf("the rule ended on %v and the run left %v, want every file's findings", ended, recorded)
	}
	graph = spentGraph(test, root)
	if _, replayed, _ := walkSpent(test, graph, graph.ProjectFiles(), recorded); replayed != len(recorded.Entries) {
		test.Errorf("%d of %d files replayed", replayed, len(recorded.Entries))
	}
}

// A part read once its file's types ran out holds `any` where a type should be, so the next run may not have it: every
// rule that waited on the read ended on its file, and it must end there again, with nothing changed.
func TestAPartReadOnSpentTypesIsNotKept(test *testing.T) {
	test.Parallel()
	var costly strings.Builder
	costly.WriteString("import type { Grown, Size } from './Grown';\n")
	for index := range allowanceTypes {
		fmt.Fprintf(&costly, "export interface Tag%d { readonly held: string }\n", index)
		fmt.Fprintf(&costly, "export declare const costly%d: Grown<Size, Tag%d>;\n", index, index)
	}
	project := newKeptProject(test, map[string]string{
		"Asks.ts":   fmt.Sprintf("export const ask = 'costly%d';\n", allowanceTypes-1),
		"Costly.ts": costly.String(),
		"Grown.ts": "export type Grown<Size extends number, Of, Held extends unknown[] = []> = " +
			"Held['length'] extends Size ? Held : " +
			"Grown<Size, Of, [...{ [Index in keyof Held]: Held[Index] }, Of]>;\n" +
			"export type Size = 700;\n",
	})
	for _, step := range []string{"the first walk", "a walk with nothing changed"} {
		// No file is called this. It has the harness hand back a walk a rule ended in.
		result, _ := project.walk(&exportsRun{panics: "no file"}, true)
		ranOut := 0
		for _, crash := range result.Coverage.RulesCrashed {
			if crash.Cause.Error() == rule.ErrorTypesRanOut.Error() {
				ranOut++
			}
		}
		if ranOut == 0 {
			test.Errorf("%s: the rule ended on no file, so it was answered as if the types were known", step)
		}
	}
}

// The part for the files outside the project is made of what a checker had already given up on when another walk of the
// run asked it, and it says nothing the second time. So the part isn't kept, and the next run is told. Each graph
// judges once, since a judgment in order keeps nothing whatever the first walk made of the part.
func TestAnOutsidePartOfATypeAlreadyGivenUpIsNotKept(test *testing.T) {
	test.Parallel()
	project := newKeptProject(test, map[string]string{
		"Asks.ts": "import type { color } from 'shelf';\nexport type Painted = typeof color;\n" +
			"export const ask = 'color';\n",
		"node_modules/shelf/package.json": "{ \"name\": \"shelf\", \"types\": \"index.d.ts\" }\n",
		"node_modules/shelf/index.d.ts": "type Deep<Size extends number, Held extends unknown[] = []> =\n" +
			"    Held['length'] extends Size ? Held : Deep<Size, [...Held, 0]>;\n" +
			"export declare const color: Deep<5000>;\n",
	})
	project.isSingle = true
	project.before = func(graph *program.Graph) {
		graph.JudgesOnce = true
		result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rule_testing.EntriesOf(test,
			rule.Rule[rule.NoOptions]{
				Name:             "test/asks-for-the-color",
				NeedsTypeChecker: true,
				Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
					color := constantsOf(allowanceFile(test, graph, "index.d.ts"))[0]
					ruleContext.TypeChecker.GetTypeAtLocation(color.Name())
					return nil
				},
			}))
		if walkError != nil || len(result.Coverage.RulesCrashed) != 1 {
			test.Fatalf("the first walk ended %v: %v, so nothing was given up on", result.Coverage.RulesCrashed,
				walkError)
		}
	}
	// Each walk may hand back a rule that ended, as the last must.
	first, _ := project.walk(&exportsRun{panics: "no file"}, true)
	if crashes := first.Coverage.RulesCrashed; len(crashes) != 1 || crashes[0].RuleName != "test/asks-for-the-color" {
		test.Fatalf("the read was told: %v, so this shows nothing", crashes)
	}
	project.before = func(graph *program.Graph) { graph.JudgesOnce = true }
	if next, _ := project.walk(&exportsRun{panics: "no file"}, true); len(next.Coverage.RulesCrashed) != 1 {
		test.Errorf("the next run was answered from a part made of a type nobody worked out: %v",
			diagnosticKeys(next.Diagnostics))
	}
}

// typesRun is a project type-checked and walked again and again, with what each run keeps of types and findings.
type typesRun struct {
	test     *testing.T
	root     string
	types    *program.TypesSection
	findings *program.LintCache
	// isReused is whether the last run replayed some files' type errors.
	isReused bool
}

// run is one run: its type errors, each by its file and code, and the files the rule ended on.
func (project *typesRun) run() (errors []string, ended []string) {
	project.test.Helper()
	graph := spentGraph(project.test, project.root)
	graph.Shapes, _ = graph.FileShapes(nil)
	reuse := program.NewTypeDiagnosticsReuse(project.types, sha256.Sum256([]byte("options")))
	graph.FusedCheck = program.NewFusedCheckReusing(graph, reuse)
	project.isReused = graph.FusedCheck.Reused()
	ended, _, project.findings = walkSpent(project.test, graph, graph.ProjectFiles(), project.findings)
	parts := graph.FusedCheck.DiagnosticParts(context.Background(), graph)
	if !project.isReused {
		graph.RecordFull(context.Background(), reuse, parts)
	}
	reuse.FinishGlobals(len(parts.Global) == 0)
	project.types = reuse.Recorded()
	for _, diagnostic := range parts.All() {
		name := "no file"
		if diagnostic.File() != nil {
			name = path.Base(diagnostic.File().FileName().AsString())
		}
		errors = append(errors, fmt.Sprintf("%s TS%d", name, diagnostic.Code()))
	}
	return errors, ended
}

// write puts text in the project's file called name.
func (project *typesRun) write(name string, text string) {
	project.test.Helper()
	if writeError := os.WriteFile(filepath.Join(project.root, name), []byte(text), 0o644); writeError != nil {
		project.test.Fatal(writeError)
	}
}

// The type check gives up on a type for a.ts, whose error it is, and hands b.ts what it made up. With a.ts mended alone
// the error is b.ts's, so neither the type errors kept for b.ts nor its findings may stand, whether that run checked
// every file or only the two that were new to it.
func TestAFileCheckedAfterTheCheckGaveUpIsCheckedAgain(test *testing.T) {
	test.Parallel()
	const plain = "export interface FirstInterface { readonly held: string }\n"
	for name, isReusing := range map[string]bool{"a check of every file": false, "a check of what moved": true} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := spentFiles()
			for index := range 6 {
				files[fmt.Sprintf("plain%d.ts", index)] = fmt.Sprintf("export const plain%d = %d;\n", index, index)
			}
			project := &typesRun{test: test, root: writeProject(test, files)}
			if isReusing {
				project.write("a.ts", plain)
				project.write("b.ts", strings.Replace(plain, "First", "Second", 1))
				if errors, _ := project.run(); len(errors) != 0 || project.types == nil {
					test.Fatalf("a run with nothing given up raised %v and left %v", errors, project.types)
				}
				project.write("a.ts", files["a.ts"])
				project.write("b.ts", files["b.ts"])
			}
			before := project.types
			errors, ended := project.run()
			if fmt.Sprint(errors) != "[a.ts TS2589]" || len(ended) != 0 || project.isReused != isReusing {
				test.Fatalf("the check raised %v, replaying: %t, and the rule ended on %v, want a.ts's error alone",
					errors, project.isReused, ended)
			}
			if project.types != nil || project.findings != nil {
				test.Errorf("a run the check gave up in left types %v and findings %v", project.types, project.findings)
			}
			// What the last good run left is still on disk, so it is what the next one reads.
			if project.types == nil {
				project.types = before
			}
			project.write("a.ts", plain)
			if errors, _ := project.run(); fmt.Sprint(errors) != "[b.ts TS2589]" {
				test.Errorf("with a.ts mended the check raised %v, want b.ts's error, as with no cache", errors)
			}
		})
	}
}
