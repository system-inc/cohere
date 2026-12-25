package rule_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// languageLibraryProbe reports each call and each `new` in the subject file, by the name it calls, and says whether
// IsLanguageLibraryComputation knows that name.
var languageLibraryProbe = rule.Rule[rule.NoOptions]{
	Name:             "test/language-library",
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		judge := func(node *ast.Node) {
			callee := node.Expression()
			name := callee
			if callee.Kind == ast.KindPropertyAccessExpression {
				name = callee.AsPropertyAccessExpression().Name()
			}
			answer := "other"
			called := ruleContext.TypeChecker.GetSymbolAtLocation(name)
			if rule.IsLanguageLibraryComputation(ruleContext.Program, called) {
				answer = "computes"
			}
			ruleContext.ReportNode(node, rule.Message{Id: answer + " " + languageLibraryCalleeName(callee)})
		}
		return rule.Listeners{ast.KindCallExpression: judge, ast.KindNewExpression: judge}
	},
}

// languageLibraryCalleeName spells a called name as the fixture writes it: `Math.max`.
func languageLibraryCalleeName(callee *ast.Node) string {
	if callee.Kind == ast.KindPropertyAccessExpression {
		access := callee.AsPropertyAccessExpression()
		return languageLibraryCalleeName(access.Expression) + "." + access.Name().Text()
	}
	if callee.Kind == ast.KindIdentifier {
		return callee.Text()
	}
	return "?"
}

const languageLibraryConfiguration = `{
	"compilerOptions": {
		"strict": true, "target": "ESNext", "lib": ["ESNext", "DOM"], "moduleDetection": "force", "types": []
	},
	"include": ["**/*.ts"]
}`

// Each row is one call: whether it only computes, and the line that makes it. The names of the language's compute,
// and each of the others is there for its own reason: a host declares it, the program does, wholly or in part, it's a
// property or a parameter that holds a function, or it runs code of someone else's.
func TestIsLanguageLibraryComputationTellsTheLanguagesNamesFromTheRest(test *testing.T) {
	test.Parallel()
	rows := []struct{ want, line string }{
		{"computes rows.push", "rows.push('a');"},
		{"computes rows.sort", "rows.sort(compare);"},
		{"computes names.get", "names.get('a');"},
		{"computes Math.max", "Math.max(1, 2);"},
		{"computes JSON.stringify", "JSON.stringify(rows);"},
		{"computes parseInt", "parseInt('1', 10);"},
		{"computes String", "String(1);"},
		{"computes Date", "new Date();"},
		{"computes Intl.DateTimeFormat", "new Intl.DateTimeFormat('en');"},
		{"computes format.format", "format.format(0);"},
		{"computes saved.then", "saved.then(() => 1);"},
		{"computes Promise", "new Promise<void>((settle) => {});"},

		{"other console.log", "console.log('a');"},
		{"other globalThis.console.log", "globalThis.console.log('b');"},
		{"other fetch", "fetch('/');"},
		{"other setTimeout", "setTimeout(() => {}, 1);"},
		{"other structuredClone", "structuredClone(rows);"},

		{"other print", "print('a');"},
		{"other shout", "shout('a');"},
		{"other rows.save", "rows.save();"},
		{"other names.set", "names.set('a', 1);"},

		{"other resolve", "new Promise<void>((resolve) => { resolve(); });"},
		{"other waiter.resolve", "waiter.resolve();"},
		{"other run", "run();"},

		{"other run.call", "run.call(null);"},
		{"other Reflect.apply", "Reflect.apply(run, null, []);"},
		{"other steps.next", "steps.next();"},
		{"other later.then", "later.then(() => 1);"},
		{"other eval", "eval('1');"},
		{"other Function", "new Function('a');"},
		{"other Proxy", "new Proxy(rows, {});"},
		{"other Atomics.store", "Atomics.store(shared, 0, 1);"},
		{"other pulled.toArray", "pulled.toArray();"},
		{"other stack.dispose", "stack.dispose();"},
		{"other property.get", "property.get?.();"},
	}
	source := []string{
		"declare global {",
		"    interface Array<T> { save(): void }",
		"    interface Map<K, V> { set(key: K, value: V, loud: boolean): this }",
		"}",
		"declare function print(text: string): void;",
		"declare function compare(first: string, second: string): number;",
		"declare const rows: string[];",
		"declare const names: Map<string, number>;",
		"declare const format: Intl.DateTimeFormat;",
		"declare const saved: Promise<number>;",
		"declare const run: () => void;",
		"declare const waiter: PromiseWithResolvers<void>;",
		"declare const steps: Iterator<number>;",
		"declare const later: PromiseLike<number>;",
		"declare const shared: Int32Array;",
		"declare const pulled: IteratorObject<number>;",
		"declare const stack: DisposableStack;",
		"declare const property: PropertyDescriptor;",
	}
	var want []string
	for _, row := range rows {
		source = append(source, row.line)
		want = append(want, row.want)
	}
	// The `new Promise` around `resolve` is a call too.
	want = append(want, "computes Promise")
	result := rule_testing.RunTypedFiles(test, languageLibraryProbe, map[string]string{
		"tsconfig.json": languageLibraryConfiguration,
		// A file of the program's that goes by the name of a library's is still the program's.
		"lib.es2099.d.ts": "declare function shout(text: string): void;\n",
		"Case.ts":         strings.Join(source, "\n") + "\n",
	}, "Case.ts")
	got := result.MessageIds()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		test.Errorf("the names answer\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A symbol with nothing to show for itself is nobody's: nil, one with no declaration, and one whose declaration has
// no file.
func TestIsLanguageLibraryComputationKnowsNothingOfAnEmptySymbol(test *testing.T) {
	test.Parallel()
	_, _, _, global := declarationsProbe(test)
	library := global.Declarations()[0]
	program := metadataLibraryProgram{library: ast.GetSourceFileOfNode(library).PathKey()}
	if !rule.IsLanguageLibraryComputation(program, global) {
		test.Fatal("parseInt isn't the language's here, so the rows below prove nothing")
	}
	for name, symbol := range map[string]*ast.Symbol{
		"nil":            nil,
		"no declaration": symbolDeclaring(),
		"no file":        symbolDeclaring(nil),
		"a library's declaration beside one with no file": symbolDeclaring(library, nil),
	} {
		if rule.IsLanguageLibraryComputation(program, symbol) {
			test.Errorf("%s: taken for the language's", name)
		}
	}
}
