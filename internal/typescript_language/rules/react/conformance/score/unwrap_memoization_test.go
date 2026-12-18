package react_conformance_score

// hir.UnwrapPreservesMemoization against upstream's own unwrap, memo by memo, over the corpus.
//
// For every useMemo and useCallback in a function babel-plugin-react-compiler 1.0.0 compiles, the oracle compiled
// the fixture again with that one call unwrapped, `useMemo(() => value, deps)` as `value` and `useCallback(fn,
// deps)` as `fn`, and compared the compiled function: the same text is Identical, the same cache checks with other
// code is SameChecks, and anything else Different. A block-bodied factory was stood in by a function called in
// place, which the compiler inlines before any scope exists. Upstream ran in its harness's `all` mode, with each
// fixture's pragmas, as compiler_verdicts.tsv was.
//
// Every cell of upstream's verdict against the port's is pinned exactly. The cells that matter most are the port
// calling a memo Identical where upstream's unwrap changes something: a fixer trusting that verdict would change
// what the compiler memoizes. They may only fall, and the agreement only rise.

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	hir "github.com/system-inc/cohere/internal/typescript_language/ecmascript/high_level_intermediate_representation"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// unwrapVerdictsPath is upstream's unwrap verdict on each memo call in a function it compiles, one call to a line:
// the fixture, the call's line from one and column from zero as Babel counts them, `useMemo` or `useCallback`,
// and `Identical`, `SameChecks` or `Different`.
const unwrapVerdictsPath = "testdata/unwrap_verdicts.tsv"

// unwrapAgreement is each pair of upstream's verdict and the port's, as `<upstream> <port>`, and how many calls
// have it. A pair absent here is pinned at zero, so no call reads Identical or SameChecks where upstream's
// unwrap changes the memoization. The corpus is untyped JavaScript, so most of the port's Undecided are memo values
// neither the checker nor the graph can type, which real code with React's types mostly is not.
var unwrapAgreement = map[string]int{
	"Identical Identical":   12,
	"Identical Undecided":   30,
	"Identical Different":   4,
	"SameChecks SameChecks": 1,
	"SameChecks Undecided":  9,
	"SameChecks Different":  1,
	"Different Different":   8,
	"Different Undecided":   4,
}

// upstreamUnwrap is one line of unwrapVerdictsPath.
type upstreamUnwrap struct {
	fixture string
	line    int
	column  int
	kind    string
	verdict string
}

// readUnwrapVerdicts reads unwrapVerdictsPath.
func readUnwrapVerdicts(test *testing.T) []upstreamUnwrap {
	test.Helper()
	contents, readError := os.ReadFile(unwrapVerdictsPath)
	if readError != nil {
		test.Fatal(readError)
	}
	var verdicts []upstreamUnwrap
	for _, line := range strings.Split(strings.TrimSuffix(string(contents), "\n"), "\n") {
		columns := strings.Split(line, "\t")
		if len(columns) != 5 {
			test.Fatalf("an unwrap line has %d columns, want 5: %q", len(columns), line)
		}
		callLine, lineError := strconv.Atoi(columns[1])
		callColumn, columnError := strconv.Atoi(columns[2])
		if lineError != nil || columnError != nil {
			test.Fatalf("an unwrap line has no position: %q", line)
		}
		verdicts = append(verdicts, upstreamUnwrap{
			fixture: columns[0],
			line:    callLine,
			column:  callColumn,
			kind:    columns[3],
			verdict: columns[4],
		})
	}
	return verdicts
}

// unwrapVerdictHarness is the rule the verdicts are asked under, declaring the reads hir.Compilation makes.
var unwrapVerdictHarness = rule.Traits{
	Name:         "unwrap-verdict-agreement",
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
}

func TestUnwrapVerdictsAgainstUpstream(test *testing.T) {
	test.Parallel()
	if testing.Short() {
		test.Skip("builds a TypeScript program per fixture")
	}
	fixtures := loadFixturesByName(test)
	verdicts := readUnwrapVerdicts(test)
	if len(verdicts) != 69 {
		test.Fatalf("read %d upstream unwrap verdicts, want the 69 vendored", len(verdicts))
	}

	agreement := map[string]int{}
	byFixture := map[string][]upstreamUnwrap{}
	var order []string
	for _, verdict := range verdicts {
		if _, seen := byFixture[verdict.fixture]; !seen {
			order = append(order, verdict.fixture)
		}
		byFixture[verdict.fixture] = append(byFixture[verdict.fixture], verdict)
	}
	for _, name := range order {
		fixture, found := fixtures[name]
		if !found {
			test.Errorf("the unwrap verdicts name %s, which the corpus does not hold", name)
			continue
		}
		graph, sourceFile := buildFixture(test, fixture)
		if sourceFile == nil {
			continue
		}
		fileChecker, release := graph.CheckerForFile(context.Background(), sourceFile)
		ruleContext := rule.Context{
			SourceFile:  sourceFile,
			Program:     rule.ViewProgram(graph.Program, sourceFile, unwrapVerdictHarness),
			TypeChecker: fileChecker,
			FileCache:   rule.NewFileCache(),
		}
		firstLine, _, _ := strings.Cut(fixture.Source, "\n")
		inferMode := strings.Contains(firstLine, `@compilationMode:"infer"`) ||
			strings.Contains(firstLine, "@compilationMode(infer)")
		for _, upstream := range byFixture[name] {
			call := callAt(sourceFile, upstream.line, upstream.column)
			if call == nil {
				test.Errorf("%s: no call at %d:%d", name, upstream.line, upstream.column)
				continue
			}
			root := outermostFunctionOf(call)
			compilation := hir.CompilationOfRoot(ruleContext, ruleContext.Program, root)
			compilation.ChosenByInferMode = inferMode
			port := hir.UnwrapPreservesMemoization(ruleContext, compilation, call)
			agreement[upstream.verdict+" "+string(port.State)]++
			if upstream.verdict != string(port.State) {
				test.Logf("upstream %s, port %s: %s:%d %s: %s", upstream.verdict, port.State, name, upstream.line,
					upstream.kind, port.Reason)
			}
		}
		release()
	}

	test.Logf("agreement: %v", agreement)
	for pair := range mergedKeys(agreement, unwrapAgreement) {
		if agreement[pair] != unwrapAgreement[pair] {
			test.Errorf("upstream and port %s: %d calls, pinned %d", pair, agreement[pair], unwrapAgreement[pair])
		}
	}
}

// callAt is the call expression whose first token sits at line, from one, and column, from zero.
func callAt(sourceFile *ast.SourceFile, line int, column int) *ast.Node {
	var found *ast.Node
	var visit func(node *ast.Node)
	visit = func(node *ast.Node) {
		if found != nil {
			return
		}
		if node.Kind == ast.KindCallExpression {
			firstToken := scanner.GetTokenPosOfNode(node, sourceFile, false)
			startLine, startColumn := scanner.GetECMALineAndByteOffsetOfPosition(sourceFile, firstToken)
			if startLine+1 == line && int(startColumn) == column {
				found = node
				return
			}
		}
		node.ForEachChild(func(child *ast.Node) bool {
			visit(child)
			return found != nil
		})
	}
	visit(sourceFile.AsNode())
	return found
}

// outermostFunctionOf is the outermost function holding node, the one upstream's `all` mode compiles.
func outermostFunctionOf(node *ast.Node) *ast.Node {
	var outermost *ast.Node
	for current := node.Parent; current != nil; current = current.Parent {
		if ast.IsFunctionLike(current) {
			outermost = current
		}
	}
	return outermost
}
