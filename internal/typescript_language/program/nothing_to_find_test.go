package program_test

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A rule the findings cache keeps nothing of is handed, of the files whose other rules replay, only those it may find
// something in (rule.Rule.FindsNothingIn, #t6fjv4v). The run says what a plain walk says all the same: the findings,
// how many files each rule was offered and listened in, and the nodes covered.
func TestAReplayedFileIsNotHandedToARuleThatFindsNothingInIt(test *testing.T) {
	test.Parallel()
	const mark = "marked"
	var lock sync.Mutex
	var handed []string
	findsNothingIn := func(sourceFile *ast.SourceFile) bool { return !strings.Contains(sourceFile.Text(), mark) }
	marked := rule.Rule[rule.NoOptions]{
		Name:             "test-marked",
		NeedsTypeChecker: true,
		ProgramReads:     rule.ReadsOtherFiles,
		FindsNothingIn:   findsNothingIn,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			lock.Lock()
			handed = append(handed, filepath.Base(ruleContext.SourceFile.FileName().AsString()))
			lock.Unlock()
			if findsNothingIn(ruleContext.SourceFile) {
				return nil
			}
			return rule.Listeners{ast.KindVariableDeclaration: func(node *ast.Node) {
				ruleContext.ReportNode(node, rule.Message{Id: "marked", Description: "Marked."})
			}}
		},
	}
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"plain.ts":      "export const plain = 1;\n",
		"marked.ts":     "export const marked = 1;\n",
		// Its directive is read on every run, so the file is dispatched though no rule is left to walk it.
		"silenced.ts": "export function f(x: number): boolean {\n" +
			"  // cohere-disable-next-line no-self-compare -- Kept as the fixture's one directive.\n  return x === x;\n}\n",
	})
	rules := append(findingsReuseRules(test), rule_testing.EntriesOf(test, marked)...)
	rules = slices.DeleteFunc(rules, func(subject rule.Entry) bool {
		return subject.ProgramReads&rule.ReadsOtherFiles != 0 && subject.Name != marked.Name
	})
	plain := plainWalk(test, root, rules)
	_, recorded := walkAndRecord(test, root, rules, nil)
	handed = nil
	replayed, _ := walkAndRecord(test, root, rules, recorded)
	if replayed.FilesReplayed != 3 {
		test.Fatalf("%d of 3 files replayed, so this proves nothing", replayed.FilesReplayed)
	}
	if !slices.Equal(handed, []string{"marked.ts"}) {
		test.Errorf("of the replayed files the rule was handed %v, want marked.ts alone", handed)
	}
	want, found := diagnosticKeys(plain.Diagnostics), diagnosticKeys(replayed.Diagnostics)
	if !slices.ContainsFunc(want, func(key string) bool { return strings.Contains(key, marked.Name) }) {
		test.Fatalf("the plain walk finds nothing of the rule's, so this proves nothing: %v", want)
	}
	if !reflect.DeepEqual(want, found) {
		test.Errorf("a plain walk finds %v and a replaying one %v", want, found)
	}
	if !reflect.DeepEqual(foldedCoverage(plain.Coverage), foldedCoverage(replayed.Coverage)) {
		test.Errorf("coverage differs:\n plain    %+v\n replayed %+v", plain.Coverage, replayed.Coverage)
	}
}
