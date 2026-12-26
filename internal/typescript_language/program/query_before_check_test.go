package program_test

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A rule whose question writes a diagnostic into a checker never changes the type verdict (#hd4yar8).
//
// The planted rule asks `GetTypeFromTypeNode` of an instantiation expression, `Field<'a'>`, which is a value, so the
// checker raises TS2749 and keeps it in the same per-file list a check reads. It asks in the file that holds the
// expression and, through an import, from a file walked before it on the same checker, which is how a rule following
// a symbol into its declaration reaches another file. Each order the run can take reports what a check with no rules
// reports: a check of every file, a check that replays through the types section and checks only the files whose
// shape moved, and a read long after the walk, when the rule's question has already landed in the live list.
//
// The control says the question does write the diagnostic: a walk whose check comes after its rules reports TS2749,
// as the run did before each worker checked first.
func TestARuleQuestionThatRaisesAnErrorNeverReachesTheTypeVerdict(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"tsconfig.json": minimalConfiguration,
		"field.ts":      "export function Field<T>(props: { name: T }): T {\n    return props.name;\n}\n",
		"target.ts":     "import { Field } from './field';\nexport const bound = { Field: Field<'a'> };\n",
		"reader.ts":     "import { bound } from './target';\nexport const read = bound;\n",
		"wrong.ts":      "export const wrong: number = 'text';\n",
	}
	backgroundContext := context.Background()
	rules := rule_testing.EntriesOf(test, instantiationQuestionRule())
	key := sha256.Sum256([]byte("compiler options"))

	root := writeProject(test, files)
	build := func() *program.Graph {
		test.Helper()
		graph, buildError := program.Build(
			// One checker, so every file is walked, and checked, in the order the walk is handed them.
			program.Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: root, Checkers: 1},
		)
		if buildError != nil {
			test.Fatalf("building: %v", buildError)
		}
		graph.Shapes, _ = graph.FileShapes(nil)
		return graph
	}
	// The reader first, so its question reaches the target before the target's own walk on the one checker.
	ordered := func(graph *program.Graph) []*ast.SourceFile {
		test.Helper()
		projectFiles := slices.Clone(graph.ProjectFiles())
		slices.SortFunc(projectFiles, func(left, right *ast.SourceFile) int {
			return strings.Compare(fileOrder(left), fileOrder(right))
		})
		return projectFiles
	}
	walk := func(graph *program.Graph) {
		test.Helper()
		if _, walkError := graph.Walk(backgroundContext, ordered(graph), rules); walkError != nil {
			test.Fatalf("walk: %v", walkError)
		}
	}
	requireVerdict := func(name string, expected program.TypeDiagnosticParts, actual program.TypeDiagnosticParts) {
		test.Helper()
		if !slices.Equal(renderedFully(expected.All()), renderedFully(actual.All())) {
			test.Errorf("%s: the type verdict moved with the rule's question\n--- no rules\n%v\n--- with the rule\n%v",
				name, renderedFully(expected.All()), renderedFully(actual.All()))
		}
	}

	noRules := build().AllDiagnosticParts(backgroundContext)
	if len(noRules.Semantic) == 0 || containsCode(noRules.All(), 2749) {
		test.Fatalf("the fixture's own verdict should be one TS2322 and no TS2749, got %v",
			renderedFully(noRules.All()))
	}

	// The control: rules first, then the check, which is what reading a checker the rules asked does.
	afterRules := build()
	walk(afterRules)
	if !containsCode(afterRules.Program.GetSemanticDiagnostics(backgroundContext, nil), 2749) {
		test.Fatal("control: the rule's question wrote no TS2749 into a check after it, so the cases below prove " +
			"nothing")
	}

	// A check of every file, done by the walk.
	fused := build()
	fused.FusedCheck = program.NewFusedCheck()
	walk(fused)
	requireVerdict("a check of every file", noRules, fused.FusedCheck.DiagnosticParts(backgroundContext, fused))

	// A read long after the walk: the rule asks again, and the live list holds its TS2749, while the check reads what
	// it captured before any rule ran.
	late := build()
	late.FusedCheck = program.NewFusedCheck()
	walk(late)
	target := fileNamed(test, late, "target.ts")
	askInstantiation(late, target)
	if !containsCode(late.Program.GetSemanticDiagnostics(backgroundContext, target), 2749) {
		test.Fatal("control: a question after the check left no TS2749 in the live list, so the late read proves " +
			"nothing")
	}
	requireVerdict("a read after a later question", noRules, late.FusedCheck.DiagnosticParts(backgroundContext, late))

	// A check that replays: the section is recorded with no rules, then the target's shape moves, so the target and its
	// reader are checked by the walk and the rest replay.
	recording := build()
	reuse := program.NewTypeDiagnosticsReuse(nil, key)
	recording.RecordFull(backgroundContext, reuse, recording.AllDiagnosticParts(backgroundContext))
	reuse.FinishGlobals(true)
	recorded := reuse.Recorded()
	if recorded == nil {
		test.Fatal("control: nothing was recorded to replay")
	}
	edited := "import { Field } from './field';\nexport const bound = { Field: Field<'a'> };\nexport const extra = 1;\n"
	if writeError := os.WriteFile(filepath.Join(root, "target.ts"), []byte(edited), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	editedNoRules := build().AllDiagnosticParts(backgroundContext)
	replaying := build()
	replayingReuse := program.NewTypeDiagnosticsReuse(recorded, key)
	replaying.FusedCheck = program.NewFusedCheckReusing(replaying, replayingReuse)
	if !replaying.FusedCheck.Reused() {
		test.Fatal("the edited tree did not replay through its section, so this case checks every file")
	}
	walk(replaying)
	replayed := replaying.FusedCheck.DiagnosticParts(backgroundContext, replaying)
	requireVerdict("a check that replays", editedNoRules, replayed)
	if replayingReuse.Replayed() == 0 {
		test.Error("nothing replayed, so the reusing check checked every file after all")
	}
}

// A rule's question that raises an error with no file, TS5114 in a declaration file nothing checks, never reaches the
// verdict or stops the next run's replay, and a project's own errors with no file are reported with rules or without
// (#cwa99jn). Each is the same on one checker and on several, and in a walk of one file, which leaves checkers no
// worker walks on.
func TestARuleQuestionThatRaisesAnErrorWithNoFileNeverReachesTheTypeVerdict(test *testing.T) {
	test.Parallel()
	backgroundContext := context.Background()
	deep := map[string]string{
		"tsconfig.json": strings.Replace(
			minimalConfiguration, `"noEmit": true`, `"noEmit": true, "skipLibCheck": true`, 1),
		"deep.d.ts": deepType + "export declare const deep: Deep<5000>;\n",
		"main.ts":   "import type { Deep } from './deep';\nexport const main: Deep<0> = [];\n",
		"wide.ts":   "export const wide = 1;\n",
		"more.ts":   "export const more = 1;\n",
	}
	missing := map[string]string{
		"tsconfig.json": strings.Replace(minimalConfiguration, `"lib": ["ES2022"]`, `"noLib": true`, 1),
		"deep.d.ts":     deep["deep.d.ts"],
		"main.ts":       deep["main.ts"],
		"wide.ts":       deep["wide.ts"],
		"more.ts":       deep["more.ts"],
	}
	// Every global type but the generators', which only the checker of the one file with a generator asks for.
	generator := map[string]string{
		"tsconfig.json": missing["tsconfig.json"],
		"library.d.ts": "interface Array<Element> { length: number; [index: number]: Element }\n" +
			"interface Boolean {}\ninterface Function {}\ninterface CallableFunction {}\n" +
			"interface NewableFunction {}\ninterface IArguments {}\ninterface Number {}\n" +
			"interface Object {}\ninterface RegExp {}\ninterface String {}\n",
		"wide.ts": "export function* wide() { yield 1; }\n",
		"main.ts": "export const main = 1;\n",
		"more.ts": "export const more = 1;\n",
		"last.ts": "export const last = 1;\n",
	}
	for _, row := range []struct {
		name     string
		files    map[string]string
		checkers int
		walks    int
		own      int32
	}{
		{"a global type missed only on a checker no rule asks", generator, 4, 1, 2318},
		{"a global type missed only once a file is checked", generator, 1, 4, 2318},
		{"a clean project on one checker", deep, 1, 3, 0},
		{"a clean project on several", deep, 4, 3, 0},
		{"a clean project, one file walked", deep, 4, 1, 0},
		{"a project missing its global types", missing, 1, 3, 2318},
		{"a project missing its global types, one file walked", missing, 4, 1, 2318},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root := writeProject(test, row.files)
			build := func() *program.Graph {
				test.Helper()
				graph, buildError := program.Build(program.Options{
					ConfigurationFileName: "tsconfig.json", CurrentDirectory: root, Checkers: row.checkers,
				})
				if buildError != nil {
					test.Fatalf("building: %v", buildError)
				}
				return graph
			}
			noRules := build().AllDiagnosticParts(backgroundContext)
			if containsCode(noRules.Global, 5114) || (row.own != 0) != containsCode(noRules.Global, row.own) {
				test.Fatalf("the fixture's own errors with no file should be TS%d alone, got %v", row.own,
					renderedFully(noRules.Global))
			}
			fused := build()
			fused.FusedCheck = program.NewFusedCheck()
			// Beside wide.ts's checker, so that where one file is walked, wide.ts sits on a checker no worker walks on.
			wide := ownerOf(fused, fileNamed(test, fused, "wide.ts"))
			var walked []*ast.SourceFile
			for _, sourceFile := range fused.ProjectFiles() {
				if len(walked) < row.walks && (row.walks > 1 || ownerOf(fused, sourceFile) != wide) {
					walked = append(walked, sourceFile)
				}
			}
			if len(walked) != row.walks {
				test.Fatalf("%d files to walk, not %d: every file shares wide.ts's checker", len(walked), row.walks)
			}
			// Each file's question is put to its own checker, and not by one worker that takes every file.
			owners := map[*checker.Checker]bool{}
			for _, sourceFile := range walked {
				owners[ownerOf(fused, sourceFile)] = true
			}
			walking := &checkersWalking{wants: int64(len(owners))}
			rules := rule_testing.EntriesOf(test, deepQuestionRule(walking))
			if _, walkError := fused.Walk(backgroundContext, walked, rules); walkError != nil {
				test.Fatalf("walk: %v", walkError)
			}
			if row.own == 0 && !fused.GaveUp(backgroundContext) {
				test.Fatal("control: the rule's question left no TS5114 in a checker, so nothing below is proven")
			}
			parts := fused.FusedCheck.DiagnosticParts(backgroundContext, fused)
			// The question's error has the place of the file the rule asked about, so none may move there either.
			if !slices.Equal(renderedFully(noRules.All()), renderedFully(parts.All())) {
				test.Errorf("the errors moved with the rule's question\n--- no rules\n%v\n--- with the rule\n%v",
					renderedFully(noRules.All()), renderedFully(parts.All()))
			}
			if !slices.Equal(renderedFully(noRules.Global), renderedFully(parts.Global)) {
				test.Errorf("the errors with no file moved with the rule's question\n--- no rules\n%v\n"+
					"--- with the rule\n%v", renderedFully(noRules.Global), renderedFully(parts.Global))
			}
			if parts.GlobalsClean() != (row.own == 0) {
				test.Errorf("the check says its errors with no file are clean: %v", parts.GlobalsClean())
			}
		})
	}
}

// A check made after a graph's rules ran is refused, so a phase put in that order fails its first test.
func TestACheckAfterTheRulesIsRefused(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration, "main.ts": "export const main = 1;\n",
	})
	graph, buildError := program.Build(program.Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: root})
	if buildError != nil {
		test.Fatal(buildError)
	}
	rules := rule_testing.EntriesOf(test, deepQuestionRule(&checkersWalking{}))
	if _, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules); walkError != nil {
		test.Fatal(walkError)
	}
	for name, check := range map[string]func(){
		"every file": func() { graph.AllDiagnosticParts(context.Background()) },
		"one file":   func() { graph.Diagnostics(context.Background(), graph.ProjectFiles()[0]) },
	} {
		refused := func() (refused bool) {
			defer func() { refused = recover() != nil }()
			check()
			return false
		}()
		if !refused {
			test.Errorf("a check of %s after the rules was not refused", name)
		}
	}
}

// deepQuestionRule asks the checker for the type of every variable a declaration file named deep.d.ts declares, which
// nothing checks, with no node being checked, so an error it raises belongs to no file. It asks once walking has its
// checkers.
func deepQuestionRule(walking *checkersWalking) rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name:             "fixture/deep-question",
		NeedsTypeChecker: true,
		ProgramReads:     rule.ReadsOtherFiles,
		Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
			walking.await(ruleContext.TypeChecker)
			for _, sourceFile := range ruleContext.Program.SourceFiles() {
				if filepath.Base(sourceFile.FileName().AsString()) != "deep.d.ts" {
					continue
				}
				var visit func(node *ast.Node) bool
				visit = func(node *ast.Node) bool {
					if node.Kind == ast.KindVariableDeclaration {
						checker.CheckerGetTypeFromTypeNode(ruleContext.TypeChecker, node.Type())
					}
					return node.ForEachChild(visit)
				}
				sourceFile.AsNode().ForEachChild(visit)
			}
			return nil
		},
	}
}

// instantiationQuestionRule asks the checker to read every instantiation expression it can reach as a type: one in
// the walked file, and one in a declaration an identifier of the walked file resolves to.
func instantiationQuestionRule() rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name:             "fixture/instantiation-question",
		NeedsTypeChecker: true,
		ProgramReads:     rule.ReadsOtherFiles,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			typeChecker := ruleContext.TypeChecker
			return rule.Listeners{
				ast.KindExpressionWithTypeArguments: func(node *ast.Node) {
					checker.CheckerGetTypeFromTypeNode(typeChecker, node)
				},
				ast.KindIdentifier: func(node *ast.Node) {
					symbol := typeChecker.GetSymbolAtLocation(node)
					if symbol == nil {
						return
					}
					for _, declaration := range checker.SkipAlias(symbol, typeChecker).Declarations() {
						for _, expression := range instantiationsIn(declaration) {
							checker.CheckerGetTypeFromTypeNode(typeChecker, expression)
						}
					}
				},
			}
		},
	}
}

// askInstantiation asks the checker that owns sourceFile to read its instantiation expressions as types.
func askInstantiation(graph *program.Graph, sourceFile *ast.SourceFile) {
	fileChecker, release := graph.CheckerForFile(context.Background(), sourceFile)
	defer release()
	for _, expression := range instantiationsIn(sourceFile.AsNode()) {
		checker.CheckerGetTypeFromTypeNode(fileChecker, expression)
	}
}

// instantiationsIn is every expression with type arguments below node.
func instantiationsIn(node *ast.Node) []*ast.Node {
	var found []*ast.Node
	var visit func(child *ast.Node) bool
	visit = func(child *ast.Node) bool {
		if child.Kind == ast.KindExpressionWithTypeArguments {
			found = append(found, child)
		}
		return child.ForEachChild(visit)
	}
	node.ForEachChild(visit)
	return found
}

// fileOrder sorts the reader first and the target after it, the rest after both.
func fileOrder(sourceFile *ast.SourceFile) string {
	name := filepath.Base(sourceFile.FileName().AsString())
	switch name {
	case "reader.ts":
		return "0"
	case "target.ts":
		return "1"
	}
	return "2" + name
}

func fileNamed(test *testing.T, graph *program.Graph, name string) *ast.SourceFile {
	test.Helper()
	for _, sourceFile := range graph.ProjectFiles() {
		if filepath.Base(sourceFile.FileName().AsString()) == name {
			return sourceFile
		}
	}
	test.Fatalf("no %s in the program", name)
	return nil
}

func containsCode(diagnostics []*ast.Diagnostic, code int32) bool {
	return slices.ContainsFunc(diagnostics, func(diagnostic *ast.Diagnostic) bool { return diagnostic.Code() == code })
}
