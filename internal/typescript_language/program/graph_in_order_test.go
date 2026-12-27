package program

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// ownToAGraphInOrder is each field of a Graph that one made to judge in order starts without, or sets for itself, by
// why. Every other is handed over, by overOneChecker with the program or by judgeAs at each walk.
var ownToAGraphInOrder = map[string]string{
	"Program": "it has one of its own", "isInOrder": "it is one",
	"FindingsReuse": "it keeps nothing for the next run", "keptParts": "it keeps nothing for the next run",
	"askedLast":     "only the findings cache asks about a file before its walk",
	"typeGraphOnce": "made on first ask", "typeGraphParts": "made on first ask",
	"shapeFingerprintsOnce": "made on first ask", "shapeFingerprints": "made on first ask",
	"shapeComponents": "made on first ask", "textComponentsOnce": "made on first ask",
	"textComponents": "made on first ask",
	"typesPlan":      "it replays no types", "typesReplayed": "it replays no types",
	"WalkOnForeignCheckers": "it has one checker", "FusedCheck": "it checks for itself",
	"ruleSettings": "RuleSettingsFrom answers", "JudgesOnce": "it is the second judgment",
	"ReportsTypes": "asked of the graph it judges for",
	"inOrder":      "it is one", "isTriedInOrder": "it is one", "orderedFor": "it is one",
	"typesRanOut": "its own walks'", "retired": "the graph it judges for is asked", "walked": "its own walks'",
	"raisedMutex": "of its own checker", "raised": "of its own checker", "expected": "of its own checker",
	"unheard":      "of its own checker",
	"checkedMutex": "only the findings cache asks what was checked", "isAllChecked": "as checkedMutex",
	"checkedFiles":            "as checkedMutex",
	"programFingerprintsOnce": "only the findings cache asks for a program fingerprint",
	"programFingerprintMemo":  "as programFingerprintsOnce", "fingerprintsBegun": "as programFingerprintsOnce",
}

// orderedGraph is a small project's graph, and the one that judges it in order.
func orderedGraph(test *testing.T) (graph *Graph, ordered *Graph) {
	test.Helper()
	root := test.TempDir()
	for name, text := range map[string]string{
		"tsconfig.json": `{ "compilerOptions": { "noEmit": true, "strict": true, "types": [] }, "include": ["*.ts"] }`,
		"a.ts":          "import { b } from './b';\nexport const a: number = b;\n",
		"b.ts":          "export const b = 1;\n",
	} {
		if writeError := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); writeError != nil {
			test.Fatal(writeError)
		}
	}
	graph, buildError := Build(Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: root, Checkers: 2})
	if buildError != nil {
		test.Fatal(buildError)
	}
	if orderError := graph.checkInOrder(context.Background()); orderError != nil {
		test.Fatal(orderError)
	}
	if graph.inOrder == nil {
		test.Fatal("no graph was made to judge in order")
	}
	return graph, graph.inOrder
}

// The program that judges in order holds the very trees of the one it was made from, on one checker of its own, and
// that checker has checked them all.
func TestAProgramOnOneCheckerSharesEveryTree(test *testing.T) {
	test.Parallel()
	graph, ordered := orderedGraph(test)
	if !slices.Equal(ordered.Program.GetSourceFiles(), graph.Program.GetSourceFiles()) {
		test.Error("a file was loaded again")
	}
	checkers := map[*checker.Checker]bool{}
	for _, sourceFile := range ordered.Program.GetSourceFiles() {
		single, release := ordered.CheckerForFile(context.Background(), sourceFile)
		release()
		own, releaseOwn := graph.CheckerForFile(context.Background(), sourceFile)
		releaseOwn()
		if single == own {
			test.Error("the graph's own checker judges in order")
		}
		checkers[single] = true
	}
	if len(checkers) != 1 || ordered.Workers() != 1 {
		test.Errorf("%d checkers and %d workers judge in order, want one of each", len(checkers), ordered.Workers())
	}
	if checked := ordered.FusedCheck.Checked(); checked != len(ordered.Program.GetSourceFiles()) {
		test.Errorf("%d files were checked before any rule asks", checked)
	}
}

// Where the compiler makes no program from another, one built again holds the same trees, each on its one checker. One
// that comes to other files is refused, and the walk then says so in place of an answer.
func TestAProgramBuiltAgainSharesEveryTreeOrIsRefused(test *testing.T) {
	test.Parallel()
	graph, _ := orderedGraph(test)
	single, buildError := builtAgain(context.Background(), graph.Program, graph.Configuration)
	if buildError != nil {
		test.Fatal(buildError)
	}
	checkers := map[*checker.Checker]bool{}
	for index, sourceFile := range single.GetSourceFiles() {
		if sourceFile != graph.Program.GetSourceFiles()[index] {
			test.Errorf("%s was loaded again", sourceFile.FileName())
		}
		typeChecker, release := single.GetTypeCheckerForFile(context.Background(), sourceFile)
		release()
		checkers[typeChecker] = true
	}
	if len(checkers) != 1 {
		test.Errorf("the program has %d checkers, want one", len(checkers))
	}
	other, _ := orderedGraph(test)
	if _, otherError := builtAgain(
		context.Background(), graph.Program, other.Configuration,
	); !errors.Is(otherError, errorOtherFiles) {
		test.Errorf("a program of other files was taken: %v", otherError)
	}
}

// Every field of a Graph is either handed to the one that judges in order or said here to be its own, so a setting
// added to Graph is never lost to a rule that is asked again.
func TestAGraphInOrderIsHandedEverySetting(test *testing.T) {
	test.Parallel()
	graph := &Graph{}
	source := reflect.ValueOf(graph).Elem()
	for index := range source.NumField() {
		if field := source.Field(index); ownToAGraphInOrder[source.Type().Field(index).Name] == "" {
			fill(test, reflect.NewAt(field.Type(), field.Addr().UnsafePointer()).Elem())
		}
	}
	ordered := graph.overOneChecker(nil)
	ordered.judgeAs(graph)
	target := reflect.ValueOf(ordered).Elem()
	for index := range target.NumField() {
		name := target.Type().Field(index).Name
		if ownToAGraphInOrder[name] == "" && target.Field(index).IsZero() {
			test.Errorf("%s is not handed to the graph that judges in order: hand it over in overOneChecker or "+
				"judgeAs, or say in ownToAGraphInOrder why not", name)
		}
	}
}

// fill gives value, a field of a Graph, something other than its zero.
func fill(test *testing.T, value reflect.Value) {
	test.Helper()
	switch value.Kind() {
	case reflect.Bool:
		value.SetBool(true)
	case reflect.String:
		value.SetString("something")
	case reflect.Int:
		value.SetInt(1)
	case reflect.Pointer:
		value.Set(reflect.New(value.Type().Elem()))
	case reflect.Map:
		value.Set(reflect.MakeMap(value.Type()))
	case reflect.Slice:
		value.Set(reflect.MakeSlice(value.Type(), 1, 1))
	case reflect.Func:
		value.Set(reflect.MakeFunc(value.Type(), func([]reflect.Value) []reflect.Value { return nil }))
	case reflect.Struct:
		first := value.Field(0)
		fill(test, reflect.NewAt(first.Type(), first.Addr().UnsafePointer()).Elem())
	default:
		test.Fatalf("a Graph has a field of kind %s, which this test can't fill", value.Kind())
	}
}
