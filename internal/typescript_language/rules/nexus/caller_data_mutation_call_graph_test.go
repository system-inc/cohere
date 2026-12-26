package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// callerDataMutationGraphProbe reports what a call graph holds of the subject file, a finding for each call, `outer
// calls inner`, where `the module` is the top level, and one for each function handed on, run by a method or exported.
func callerDataMutationGraphProbe(
	graphOf func(ruleContext rule.Context, program rule.Program) *callerDataMutationCallGraph,
) rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name:             "test/caller-data-mutation-graph",
		NeedsTypeChecker: true,
		ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindSourceFile: func(node *ast.Node) {
					graph := graphOf(ruleContext, ruleContext.Program)
					for call, callee := range graph.callee {
						caller := "the module"
						if graph.caller[call] != nil {
							caller = callerDataMutationNameOf(graph.caller[call]).Text()
						}
						ruleContext.ReportNode(call, rule.Message{
							Id: caller + " calls " + callerDataMutationNameOf(callee).Text(),
						})
					}
					for function := range graph.escapes {
						ruleContext.ReportNode(function, rule.Message{
							Id: "handed on " + callerDataMutationNameOf(function).Text(),
						})
					}
					for function := range graph.runs {
						ruleContext.ReportNode(function, rule.Message{
							Id: "run by a method " + callerDataMutationNameOf(function).Text(),
						})
					}
					for function := range graph.exported {
						ruleContext.ReportNode(function, rule.Message{
							Id: "exported " + callerDataMutationNameOf(function).Text(),
						})
					}
				},
			}
		},
	}
}

// Each row is one file and what each graph holds of it: the first, that an accumulator is read from, only function and
// method declarations, and the second every function a helper is written as.
func TestTheCallGraphsHoldTheFunctionsTheyAreAskedFor(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name     string
		lines    []string
		declared []string
		helpers  []string
	}{
		{"an arrow and a function expression in a `const`, in parentheses or not", []string{
			"const strip = (entry: EntryInterface): void => { use(entry); };",
			"const clean = (function (entry: EntryInterface): void { strip(entry); });",
			"function tidy(entry: EntryInterface): void { clean(entry); (strip)(entry); }",
		}, nil, []string{"clean calls strip", "tidy calls clean", "tidy calls strip"}},
		{"an arrow in a `let` or a property, which another may take the place of", []string{
			"function strip(entry: EntryInterface): void { use(entry); }",
			"let clean = (entry: EntryInterface): void => { strip(entry); };",
			"class Shelf { tidy = (entry: EntryInterface): void => { strip(entry); }; }",
			"function run(entry: EntryInterface, shelf: Shelf): void { clean(entry); shelf.tidy(entry); }",
		}, []string{"the module calls strip", "the module calls strip"},
			[]string{"the module calls strip", "the module calls strip"}},
		{"an arrow in a `const` inside a function, which takes the calls written in it", []string{
			"function strip(entry: EntryInterface): void { use(entry); }",
			"function tidy(entries: EntryInterface[]): void {",
			"    const next = (entry: EntryInterface): void => strip(entry);",
			"    entries.forEach((entry) => next(entry));",
			"}",
		}, []string{"tidy calls strip"}, []string{"next calls strip", "tidy calls next"}},
		{"an arrow that calls itself", []string{
			"const walk = (entry: EntryInterface): void => { if(entry.child) walk(entry.child); };",
		}, nil, []string{"walk calls walk"}},
		{"a function handed on, by its name to a method, in an object, through a method of its own", []string{
			"const first = (entry: EntryInterface): void => { use(entry); };",
			"const second = (entry: EntryInterface): void => { use(entry); };",
			"function third(entry: EntryInterface): void { use(entry); }",
			"function run(entries: EntryInterface[]): void {",
			"    entries.forEach(first);",
			"    use({ second });",
			"    third.call(null, entries[0]!);",
			"}",
		}, []string{"handed on third"}, []string{"handed on second", "handed on third", "run by a method first"}},
		{"a function exported by a statement of its own, which hands it to nobody here", []string{
			"const first = (entry: EntryInterface): void => { use(entry); };",
			"function second(entry: EntryInterface): void { use(entry); }",
			"function third(entry: EntryInterface): void { use(entry); }",
			"export { first, second as last };",
			"export default third;",
		}, []string{"exported second", "exported third"},
			[]string{"exported first", "exported second", "exported third"}},
		{"a class's constructor, which a `new` calls and nothing else", []string{
			"class Shelf { static count = 0; constructor(entry: EntryInterface) { use(entry); Shelf.count += 1; } }",
			"class Row { constructor(entry: EntryInterface) { use(entry); } }",
			"class Left extends Row {}",
			"function run(entry: EntryInterface): boolean { const made: unknown = new Shelf(entry); return made instanceof Shelf; }",
			"use(Left);",
		}, nil, []string{"handed on Row", "run calls Shelf"}},
		{"a function and a method with overloads, whose signatures hand them to nobody", []string{
			"function strip(entry: EntryInterface): void;",
			"function strip(entry: EntryInterface, at: number): void;",
			"function strip(entry: EntryInterface, at = 0): void { entry.position = at; }",
			"class Shelf {",
			"    tidy(entry: EntryInterface): void;",
			"    tidy(entry: EntryInterface, at: number): void;",
			"    tidy(entry: EntryInterface, at = 0): void { strip(entry, at); }",
			"    clear(entry: EntryInterface): void { this.tidy(entry); }",
			"}",
		}, []string{"clear calls tidy", "tidy calls strip"}, []string{"clear calls tidy", "tidy calls strip"}},
		{"a class and a function in a `const`, each with a name of its own inside itself", []string{
			"const Shelf = class Inner { constructor(entry: EntryInterface) { if(entry.child) new Inner(entry.child); } };",
			"const walk = function visit(entry: EntryInterface): void { if(entry.child) visit(entry.child); };",
			"function run(entry: EntryInterface): void { new Shelf(entry); walk(entry); }",
		}, nil, []string{"Shelf calls Shelf", "run calls Shelf", "run calls walk", "walk calls walk"}},
		{"two functions of one name, each called where it's in sight", []string{
			"const strip = (entry: EntryInterface): void => { use(entry); };",
			"function tidy(entry: EntryInterface): void { strip(entry); }",
			"function other(entry: EntryInterface, strip: (entry: EntryInterface) => void): void { strip(entry); }",
		}, nil, []string{"tidy calls strip"}},
	} {
		for graphName, asked := range map[string]struct {
			graphOf func(ruleContext rule.Context, program rule.Program) *callerDataMutationCallGraph
			want    []string
		}{
			"declarations": {callerDataMutationCallGraphOf, testCase.declared},
			"helpers":      {callerDataMutationHelperGraphOf, testCase.helpers},
		} {
			test.Run(testCase.name+", "+graphName, func(test *testing.T) {
				test.Parallel()
				probe := callerDataMutationGraphProbe(asked.graphOf)
				result := rule_testing.RunTypedFiles(test, probe, map[string]string{
					correctnessNoCallerDataMutationFile: correctnessNoCallerDataMutationHelperSource(
						testCase.lines...,
					),
					correctnessNoCallerDataMutationHostFile: correctnessNoCallerDataMutationHost,
				}, correctnessNoCallerDataMutationFile)
				got := result.MessageIds()
				slices.Sort(got)
				if !slices.Equal(got, asked.want) {
					test.Errorf("the graph holds\n%s\nwant\n%s",
						strings.Join(got, "\n"), strings.Join(asked.want, "\n"))
				}
			})
		}
	}
}
