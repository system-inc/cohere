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
		graph.Shapes, _ = graph.Signatures(backgroundContext, program.RecordedRealSignatures(graph))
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
	if !containsCode(afterRules.AllDiagnosticParts(backgroundContext).All(), 2749) {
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
	recorded := reuse.Recorded()
	reuse.FinishGlobals(true)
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
