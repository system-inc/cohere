package program_test

import (
	"context"
	"crypto/sha256"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// overloadedCall is a file whose call to gather takes the first overload when the file is checked from the top, and the
// second, which gives `any`, when a line inside the callback is asked about first.
const overloadedCall = `type Stored = Readonly<Record<string, unknown>> & { readonly history: string | undefined };
declare function gather<Value>(pairs: Iterable<readonly [PropertyKey, Value]>): { [key: string]: Value };
declare function gather(lists: Iterable<readonly any[]>): any;
export function byName(columns: readonly string[], rows: readonly (readonly string[])[]): ReadonlyMap<string, Stored> {
    return new Map(
        rows.map(function(row) {
            const values = gather(columns.map((column, place) => [column, row[place]]));
            const history = typeof values.history === 'string' ? values.history : undefined;
            return [String(values.id), { ...values, history }];
        }),
    );
}
`

// typeOfValues is what typeChecker says `values` is, asked from inside the callback out, as a rule's listeners ask.
func typeOfValues(typeChecker *checker.Checker, sourceFile *ast.SourceFile) string {
	said := ""
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier && node.Text() == "values" && said == "" {
			said = typeChecker.TypeToString(typeChecker.GetTypeAtLocation(node))
		}
		return node.ForEachChild(visit)
	}
	sourceFile.AsNode().ForEachChild(visit)
	return said
}

// overloadedGraph is a project of the overloaded call and a file beside it, on a number of checkers.
func overloadedGraph(test *testing.T, root string, checkers int) *program.Graph {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json", CurrentDirectory: root, Checkers: checkers,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	return graph
}

// A rule is told what the type check says of a file, whoever checked it before: in a walk that checks nothing, on a
// checker that doesn't own the file, and of another file it has read for it (#ff74s5n). The control says the answer
// moves: a checker nobody had check the file says `any`.
func TestAFileIsCheckedBeforeARuleAsksAboutIt(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration, "row.ts": overloadedCall, "beside.ts": "export const beside = 1;\n",
	})
	unasked := overloadedGraph(test, root, 1)
	row := fileNamed(test, unasked, "row.ts")
	typeChecker, release := unasked.CheckerForFile(context.Background(), row)
	alone := typeOfValues(typeChecker, row)
	release()
	if alone != "any" {
		test.Fatalf("asked about alone the value is %s, not `any`, so nothing here moves", alone)
	}
	const want = "{ [key: string]: string; }"

	for _, isForeign := range []bool{false, true} {
		graph := overloadedGraph(test, root, 2)
		graph.WalkOnForeignCheckers = isForeign
		var mutex sync.Mutex
		said := map[string]string{}
		_, _ = walkOnce(test, graph, graph.ProjectFiles(), func(ruleContext rule.Context) {
			if path.Base(ruleContext.SourceFile.FileName().AsString()) == "row.ts" {
				answer := typeOfValues(ruleContext.TypeChecker, ruleContext.SourceFile)
				mutex.Lock()
				said["its own rule"] = answer
				mutex.Unlock()
			}
		})
		if said["its own rule"] != want {
			test.Errorf("on another's checker %t, the rule was told the value is %s, want %s", isForeign,
				said["its own rule"], want)
		}
	}

	reading := overloadedGraph(test, root, 2)
	read := ""
	reads := &rule.FileReads{
		Files: []*ast.SourceFile{fileNamed(test, reading, "row.ts")},
		NewReader: func(typeChecker *checker.Checker) func(sourceFile *ast.SourceFile) {
			return func(sourceFile *ast.SourceFile) { read = typeOfValues(typeChecker, sourceFile) }
		},
	}
	// The file itself isn't walked, so only the read can have had it checked.
	_, _ = walkOnce(test, reading, []*ast.SourceFile{fileNamed(test, reading, "beside.ts")},
		func(ruleContext rule.Context) { ruleContext.ReadEachFile(reads) })
	if read != want {
		test.Errorf("a rule that read the file for another was told the value is %s, want %s", read, want)
	}
}

// Where the check a file is given first gives up on a type, it says so there and answers `any` with no word after. So
// each rule that reads types is stopped on the file, one that would never have asked about the type included. A file
// that expects the error stops none, and neither does one that asks for none of its errors to be heard, or an editor's
// save, which holds the fixes instead.
func TestACheckThatGivesUpStopsTheRulesThatWouldReadIt(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name, first, above string
		isSave             bool
		stopped            int
	}{
		{"a type nobody can work out", "", "", false, 1},
		{"one the file expects", "", "// @ts-expect-error: deeper than the checker goes\n", false, 0},
		{"one in a file nobody hears", "// @ts-nocheck\n", "", false, 0},
		{"a type nobody can work out, in a save", "", "", true, 0},
	} {
		graph := overloadedGraph(test, writeProject(test, map[string]string{
			"tsconfig.json": minimalConfiguration,
			"deep.ts":       row.first + deepType + row.above + "export type Held = Deep<5000>;\n",
		}), 1)
		graph.JudgesOnce = row.isSave
		if _, stopped := walkOnce(test, graph, graph.ProjectFiles(), func(rule.Context) {
			// It asks nothing, so only the check can have been told.
		}); stopped != row.stopped {
			test.Errorf("%s: the rule was stopped on %d files, want %d", row.name, stopped, row.stopped)
		}
	}
}

// savedTypes is what a whole check of the project at root leaves for the next run.
func savedTypes(test *testing.T, root string, key [sha256.Size]byte) *program.TypesSection {
	test.Helper()
	graph := overloadedGraph(test, root, 1)
	graph.Shapes, _ = graph.FileShapes(nil)
	reuse := program.NewTypeDiagnosticsReuse(nil, key)
	graph.RecordFull(context.Background(), reuse, graph.AllDiagnosticParts(context.Background()))
	reuse.FinishGlobals(true)
	saved := reuse.Recorded()
	if saved == nil {
		test.Fatal("nothing was saved to replay")
	}
	return saved
}

// walkOverSaved walks the project at root with its type errors replayed from saved, and returns the walk's result, what
// the run leaves of the types for the next, and whether it keeps its findings.
func walkOverSaved(
	test *testing.T,
	root string,
	key [sha256.Size]byte,
	saved *program.TypesSection,
	rules []rule.Entry,
) (result program.Result, left *program.TypesSection, keepsFindings bool) {
	test.Helper()
	graph := overloadedGraph(test, root, 1)
	graph.Shapes, _ = graph.FileShapes(nil)
	reuse := program.NewTypeDiagnosticsReuse(saved, key)
	graph.FusedCheck = program.NewFusedCheckReusing(graph, reuse)
	if !graph.FusedCheck.Reused() {
		test.Fatal("no type error was replayed, so this shows nothing")
	}
	graph.FindingsReuse = program.NewFindingsReuse(key, nil, graph.Anchor)
	files := slices.Clone(graph.ProjectFiles())
	slices.SortFunc(files, func(left, right *ast.SourceFile) int {
		return strings.Compare(right.FileName().AsString(), left.FileName().AsString())
	})
	result, walkError := graph.Walk(context.Background(), files, rules)
	if walkError != nil {
		test.Fatal(walkError)
	}
	parts := graph.FusedCheck.DiagnosticParts(context.Background(), graph)
	reuse.FinishGlobals(parts.GlobalsClean())
	return result, reuse.Recorded(), !graph.FindingsReuse.IsRefused()
}

// asksNothing is a rule that reads types and asks none.
func asksNothing() rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name:             "test/asks-nothing",
		NeedsTypeChecker: true,
		Run: func(rule.Context, rule.Given[rule.NoOptions]) rule.Listeners {
			return nil
		},
	}
}

// An error in a file whose saved types say it has none means the types are wrong. The file is named, which fails the
// run, and neither the findings nor the types are left for the next.
func TestAnErrorTheSavedTypesHideFailsTheRunAndDropsThem(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration, "wrong.ts": "export const wrong: number = 'text';\n",
		"right.ts": "export const right = 1;\n",
	})
	key := sha256.Sum256([]byte("options"))
	saved := savedTypes(test, root, key)
	rules := rule_testing.EntriesOf(test, asksNothing())

	honest, _, keepsFindings := walkOverSaved(test, root, key, saved, rules)
	if len(honest.Coverage.FilesCrashed) != 0 || !keepsFindings {
		test.Fatalf("types saved with their error were doubted: %v", honest.Coverage.FilesCrashed)
	}

	for name, entry := range saved.Entries {
		entry.Diagnostics = nil
		saved.Entries[name] = entry
	}
	result, left, keepsFindings := walkOverSaved(test, root, key, saved, rules)
	crashes := result.Coverage.FilesCrashed
	if len(crashes) != 1 || !crashes[0].IsHidden || filepath.Base(crashes[0].FileName) != "wrong.ts" ||
		!strings.Contains(crashes[0].Cause.Error(), "TS2322") {
		test.Errorf("the walk names %v, want wrong.ts with its TS2322", crashes)
	}
	if keepsFindings {
		test.Error("the findings are kept, though they rest on types that are wrong")
	}
	if left == nil || len(left.Entries) != 0 || left.Key == key {
		test.Errorf("the run leaves %v of the types, want nothing the next can replay", left)
	}
}

// A rule's question about another file can raise an error in it that no check of the project has. The file is checked
// after, for its own rules, and the error alone doesn't make its saved types wrong.
func TestAnErrorARulesQuestionRaisedDoesNotMakeSavedTypesWrong(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"field.ts":      "export function Field<T>(props: { name: T }): T {\n    return props.name;\n}\n",
		"asked.ts":      "import { Field } from './field';\nexport const bound = { Field: Field<'a'> };\n",
		"reader.ts":     "import { bound } from './asked';\nexport const read = bound;\n",
	})
	key := sha256.Sum256([]byte("options"))
	saved := savedTypes(test, root, key)
	// Walked from the last name to the first, so the reader's rule asks about the other file before its check.
	result, left, keepsFindings := walkOverSaved(test, root, key, saved,
		rule_testing.EntriesOf(test, instantiationQuestionRule()))
	if len(result.Coverage.FilesCrashed) != 0 || !keepsFindings || left == nil || len(left.Entries) != 3 {
		test.Errorf("the walk names %v, keeps its findings %t and leaves %v, want no file named and all kept",
			result.Coverage.FilesCrashed, keepsFindings, left)
	}
}
