package structure

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// Each rename is held to three things: the text it writes, a compiler with nothing to say of it, and the rule quiet on
// it. The source compiles before it too, or the second would show nothing.
func TestApiHookResultIsRenamedEverywhere(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct{ before, after string }{
		"uses, a closure, a call and an attribute": {
			"const wrong = useApiRead(ShelfApi.Read);\n    const run = () => wrong.again();\n    run();\n" +
				"    return <div title={wrong.value} {...wrong}>{wrong.value}</div>;",
			"const shelfApiRead = useApiRead(ShelfApi.Read);\n    const run = () => shelfApiRead.again();\n    " +
				"run();\n" +
				"    return <div title={shelfApiRead.value} {...shelfApiRead}>{shelfApiRead.value}</div>;",
		},
		"a use before the declaration": {
			"const run = () => wrong.again();\n    const wrong = useApiRead(ShelfApi.Read);\n    return run;",
			"const run = () => shelfApiRead.again();\n    const shelfApiRead = useApiRead(ShelfApi.Read);\n    " +
				"return run;",
		},
		"typeof": {
			"const wrong = useApiRead(ShelfApi.Read);\n    type Kind = typeof wrong;\n" +
				"    type Text = typeof wrong.value;\n    return wrong satisfies Kind as Kind | Text;",
			"const shelfApiRead = useApiRead(ShelfApi.Read);\n    type Kind = typeof shelfApiRead;\n" +
				"    type Text = typeof shelfApiRead.value;\n    return shelfApiRead satisfies Kind as Kind | Text;",
		},
		"a shorthand property keeps its key": {
			"const wrong = useApiRead(ShelfApi.Read);\n    const held = { wrong, other: wrong };\n    return " +
				"held.wrong;",
			"const shelfApiRead = useApiRead(ShelfApi.Read);\n" +
				"    const held = { wrong: shelfApiRead, other: shelfApiRead };\n    return held.wrong;",
		},
		"an assignment pattern": {
			"let wrong = useApiRead(ShelfApi.Read);\n    const from = { wrong };\n    ({ wrong } = from);\n" +
				"    ({ wrong = wrong } = from as { wrong?: typeof wrong });\n    ({ wrong: wrong } = from);\n" +
				"    [wrong] = [wrong];\n    return wrong;",
			"let shelfApiRead = useApiRead(ShelfApi.Read);\n    const from = { wrong: shelfApiRead };\n" +
				"    ({ wrong: shelfApiRead } = from);\n" +
				"    ({ wrong: shelfApiRead = shelfApiRead } = from as { wrong?: typeof shelfApiRead });\n" +
				"    ({ wrong: shelfApiRead } = from);\n    [shelfApiRead] = [shelfApiRead];\n    return shelfApiRead;",
		},
		"members and other variables of the old name stay": {
			"const wrong = useApiRead(ShelfApi.Read);\n    const inner = (wrong: string) => ({ wrong }).wrong;\n" +
				"    const page = { wrong: inner(wrong.value) };\n    const { wrong: text } = page;\n" +
				"    wrong: for (;;) break wrong;\n    return <p wrong={wrong} title={page.wrong + text} />;",
			"const shelfApiRead = useApiRead(ShelfApi.Read);\n    const inner = (wrong: string) => ({ wrong " +
				"}).wrong;\n" +
				"    const page = { wrong: inner(shelfApiRead.value) };\n    const { wrong: text } = page;\n" +
				"    wrong: for (;;) break wrong;\n    return <p wrong={shelfApiRead} title={page.wrong + text} />;",
		},
		"a member of the new name takes nothing": {
			"const wrong = useApiRead(ShelfApi.Read);\n    const page = { shelfApiRead: wrong };\n" +
				"    class Held { shelfApiRead = wrong; }\n    const { shelfApiRead: text } = page;\n" +
				"    return <p shelfApiRead={page.shelfApiRead} title={[text, new Held()]} />;",
			"const shelfApiRead = useApiRead(ShelfApi.Read);\n    const page = { shelfApiRead: shelfApiRead };\n" +
				"    class Held { shelfApiRead = shelfApiRead; }\n    const { shelfApiRead: text } = page;\n" +
				"    return <p shelfApiRead={page.shelfApiRead} title={[text, new Held()]} />;",
		},
		"comments in the declaration stay": {
			"const /* the shelf */ wrong /* read */ = // now\n        useApiRead(ShelfApi.Read);\n    return " +
				"wrong /* it */;",
			"const /* the shelf */ shelfApiRead /* read */ = // now\n        useApiRead(ShelfApi.Read);\n" +
				"    return shelfApiRead /* it */;",
		},
		"a tag that is a member of it": {
			"const wrong = { ...useApiRead(ShelfApi.Read) };\n    const Wrong = useApiRead(ShelfApi.Read) as " +
				"unknown as " +
				"{ Show: () => JSX.Element };\n    return <Wrong.Show>{...[wrong]}</Wrong.Show>;",
			"const wrong = { ...useApiRead(ShelfApi.Read) };\n    const shelfApiRead = useApiRead(ShelfApi.Read) " +
				"as unknown as " +
				"{ Show: () => JSX.Element };\n    return <shelfApiRead.Show>{...[wrong]}</shelfApiRead.Show>;",
		},
		"a var": {
			"var wrong = useApiRead(ShelfApi.Read);\n    return wrong;",
			"var shelfApiRead = useApiRead(ShelfApi.Read);\n    return shelfApiRead;",
		},
		"two of different functions": {
			"const first = useApiRead(ShelfApi.Read);\n    const second = useApiWrite(ShelfApi.Print);\n" +
				"    return <p>{first}{first.value}</p>;\n    void second;",
			"const shelfApiRead = useApiRead(ShelfApi.Read);\n    const shelfPrintApiWrite = " +
				"useApiWrite(ShelfApi.Print);\n" +
				"    return <p>{shelfApiRead}{shelfApiRead.value}</p>;\n    void shelfPrintApiWrite;",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			wrap := func(body string) string { return "export function Panel() {\n    " + body + "\n}\n" }
			expectApiHookRename(test, wrap(row.before), wrap(row.after))
		})
	}
}

// Where the rename could change what the program means, the finding stays and nothing is written. findings is how many
// there are, 1 unless said.
func TestApiHookResultIsNotRenamed(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source   string
		findings int
		broken   bool
	}{
		"the new name declared beside it": {
			source: apiHookBody("const wrong = useApiRead(ShelfApi.Read);\n    const shelfApiRead = 1;\n    void " +
				"[wrong, shelfApiRead];"),
		},
		"the new name declared in a scope that reads it": {
			source: apiHookBody("const wrong = useApiRead(ShelfApi.Read);\n    {\n        const shelfApiRead = 1;\n" +
				"        void [wrong, shelfApiRead];\n    }"),
		},
		"a closure whose parameter has the new name": {
			source: apiHookBody("const wrong = useApiRead(ShelfApi.Read);\n" +
				"    const run = (shelfApiRead: string) => wrong.value + shelfApiRead;\n    run('');"),
		},
		"the component's own parameter has the new name": {
			source: "export function Panel(shelfApiRead: string) {\n    const wrong = useApiRead(ShelfApi.Read);\n" +
				"    return wrong.value + shelfApiRead;\n}\n",
		},
		"the new name read from the file's top": {
			source: "const shelfApiRead = 1;\n" + apiHookBody("const wrong = useApiRead(ShelfApi.Read);\n    void "+
				"[wrong, shelfApiRead];"),
		},
		"the new name in the file's top, read elsewhere": {
			source: "export const shelfApiRead = 1;\n" + apiHookBody("const wrong = useApiRead(ShelfApi.Read);\n  "+
				"  void wrong;"),
		},
		"a type of the new name outside": {
			source: "export type shelfApiRead = string;\n" + apiHookBody("const wrong = "+
				"useApiRead(ShelfApi.Read);\n    void wrong;"),
		},
		"a type of the new name beside it": {
			source: apiHookBody("type shelfApiRead = string;\n    const wrong = useApiRead(ShelfApi.Read);\n    " +
				"void (wrong.value as shelfApiRead);"),
		},
		"a type of its own name": {
			source: apiHookBody("type wrong = string;\n    const wrong = useApiRead(ShelfApi.Read);\n    void " +
				"(wrong.value as wrong);"),
		},
		"a global of the new name": {
			source: "declare global {\n    var shelfApiRead: string;\n}\n" +
				apiHookBody("const wrong = useApiRead(ShelfApi.Read);\n    void wrong;"),
		},
		"a second var of it": {
			source: apiHookBody("var wrong = useApiRead(ShelfApi.Read);\n    var wrong = " +
				"useApiRead(ShelfApi.Read);\n    void wrong;"),
			findings: 2,
		},
		"the new name in a block beside the var's, which reads it": {
			source: apiHookBody("{\n        var wrong = useApiRead(ShelfApi.Read);\n    }\n    {\n" +
				"        const shelfApiRead = 1;\n        void [wrong, shelfApiRead];\n    }"),
		},
		"two that would get one name": {
			source: apiHookBody("const rated = useApiRead(ShelfApi.Newest);\n" +
				"    const unrated = useApiRead(ShelfApi.Newest);\n    void [rated, unrated];"),
			findings: 2,
		},
		"one inside the other's scope": {
			source: apiHookBody("const outer = useApiRead(ShelfApi.Read);\n    const useInner = () => {\n" +
				"        const inner = useApiRead(ShelfApi.Read);\n        return [inner, outer];\n    };\n    " +
				"useInner();"),
			findings: 2,
		},
		"two whose names are each other's": {
			source: apiHookBody("const shelfNewestApiRead = useApiRead(ShelfApi.Read);\n" +
				"    const shelfApiRead = useApiRead(ShelfApi.Newest);\n    void [shelfApiRead, shelfNewestApiRead];"),
			findings: 2,
		},
		"an exported variable": {source: "export const wrong = useApiRead(ShelfApi.Read);\n"},
		"one exported in a list": {
			source: "const wrong = useApiRead(ShelfApi.Read);\nexport { wrong };\n",
		},
		"one exported under another name": {
			source: "const wrong = useApiRead(ShelfApi.Read);\nexport { wrong as shelf };\n",
		},
		"the default export": {source: "const wrong = useApiRead(ShelfApi.Read);\nexport default wrong;\n"},
		"one a namespace exports": {
			source: "export namespace Shelf {\n    export const wrong = useApiRead(ShelfApi.Read);\n}\n",
		},
		"a component the file renders": {
			source: apiHookBody("const Wrong = useApiRead(ShelfApi.Read) as unknown as () => JSX.Element;\n    " +
				"void <Wrong />;"),
		},
		"a component with something in it": {
			source: apiHookBody("const Wrong = useApiRead(ShelfApi.Read) as unknown as " +
				"(properties: { children?: unknown }) => JSX.Element;\n    void <Wrong>text</Wrong>;"),
		},
		"a file that doesn't parse": {
			source: apiHookBody("const wrong = useApiRead(ShelfApi.Read);\n    void wrong;") + "const = ;\n",
			broken: true,
		},
		"a use the checker can't place": {
			source: apiHookBody("{\n        const wrong = useApiRead(ShelfApi.Read);\n        void wrong;\n" +
				"        type Text = wrong;\n    }"),
			broken: true,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := apiHookFiles(apiHookSubject, row.source)
			if !row.broken {
				expectCompiles(test, files, "the row")
			}
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireApiHookResultName, files, apiHookSubject)
			want := []string{apiHookMessageId}
			if row.findings == 2 {
				want = append(want, apiHookMessageId)
			}
			rule_testing.ExpectFindings(test, result, want...)
			for _, diagnostic := range result.Diagnostics {
				if len(diagnostic.Fixes) != 0 {
					test.Errorf("a fix was made where it could change the program: %v", diagnostic.Fixes)
				}
			}
		})
	}
}

// A namespace, a module and an enum can have parts in other files, and what one part exports the others name bare. Each
// row has a part elsewhere that exports the new name, so the rename would hand a use to it and still compile.
func TestApiHookResultIsNotRenamedInsideADeclarationOfParts(test *testing.T) {
	test.Parallel()
	const atTop = "const wrong = useApiRead(ShelfApi.Read);\n"
	const taken = "const shelfApiRead: { value: string }; "
	for name, row := range map[string]struct{ source, elsewhere string }{
		"declared in a namespace": {
			"export namespace Store {\n    const wrong = useApiRead(ShelfApi.Read);\n    export const text = " +
				"wrong.value;\n}\n",
			"declare module './Panel' { namespace Store { " + taken + "} }\nexport {};\n",
		},
		"declared in a namespace, named in one inside it": {
			"export namespace Store {\n    const wrong = useApiRead(ShelfApi.Read);\n" +
				"    export namespace Inner { export const text = wrong.value; }\n}\n",
			"declare module './Panel' { namespace Store.Inner { " + taken + "} }\nexport {};\n",
		},
		"named in a namespace": {
			atTop + "export namespace Store { export const text = wrong.value; }\n",
			"declare module './Panel' { namespace Store { " + taken + "} }\nexport {};\n",
		},
		"named in a namespace inside another": {
			atTop + "export namespace Store { export namespace Inner { export const text = wrong.value; } }\n",
			"declare module './Panel' { namespace Store.Inner { " + taken + "} }\nexport {};\n",
		},
		"named in a function of a namespace, by its shorthand": {
			atTop + "export namespace Store { export const hold = () => ({ wrong }); }\n",
			"declare module './Panel' { namespace Store { " + taken + "} }\nexport {};\n",
		},
		"named in another module": {
			atTop + "declare module './Box' { interface BoxInterface { one: typeof wrong } }\n",
			"export const shelfApiRead = 12;\nexport interface BoxInterface { two?: string }\n",
		},
		"named in the global scope's part": {
			atTop + "declare global { interface BoxInterface { one: typeof wrong } }\n",
			"export {};\n",
		},
		"named in an enum": {
			atTop + "export enum Size { Double = wrong.value.length * 2 }\n",
			"declare module './Panel' { enum Size { shelfApiRead = 100 } }\nexport {};\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := apiHookFiles(apiHookSubject, row.source)
			files["source/Box.ts"] = row.elsewhere
			expectCompiles(test, files, "the row")
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireApiHookResultName, files, apiHookSubject)
			rule_testing.ExpectFindings(test, result, apiHookMessageId)
			if !strings.Contains(result.Diagnostics[0].Message.Description, "`shelfApiRead`") {
				test.Errorf("the finding doesn't say the name: %s", result.Diagnostics[0].Message.Description)
			}
			if fixes := result.Diagnostics[0].Fixes; len(fixes) != 0 {
				test.Errorf("a fix was made where another file may have the name: %v", fixes)
			}
		})
	}
}

// A namespace and an enum in the variable's reach that only have a member of its old name hold nothing.
func TestApiHookResultIsRenamedBesideADeclarationOfParts(test *testing.T) {
	test.Parallel()
	of := func(name string) string {
		return "const " + name + " = useApiRead(ShelfApi.Read);\n" +
			"export namespace Store { export const page = { wrong: 1 }; }\nexport enum Size { wrong = 1 }\n" +
			"export function Panel() { return " + name + ".value + Store.page.wrong + Size.wrong; }\n"
	}
	expectApiHookRename(test, of("wrong"), of("shelfApiRead"))
}

// Two of one function in one scope tell themselves apart by what comes before the name, and are quiet.
func TestTwoOfOneFunctionThatBeginWithMoreAreQuiet(test *testing.T) {
	test.Parallel()
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, ConsistencyRequireApiHookResultName,
		apiHookFiles(apiHookSubject, apiHookBody("const ratedShelfNewestApiRead = useApiRead(ShelfApi.Newest);\n"+
			"    const unratedShelfNewestApiRead = useApiRead(ShelfApi.Newest);\n"+
			"    void [ratedShelfNewestApiRead, unratedShelfNewestApiRead];")), apiHookSubject))
}

// A script's top-level variable is every file's to name, so it isn't renamed. The same source as a module is.
func TestAScriptsApiHookResultIsNotRenamed(test *testing.T) {
	test.Parallel()
	const source = "const hooks = null as unknown as typeof import('./Hooks');\n" +
		"const ShelfApi = (null as unknown as typeof import('./Apis')).ShelfApi;\n" +
		"const wrong = hooks.useApiRead(ShelfApi.Read);\n"
	for name, row := range map[string]struct {
		ending string
		fixes  int
	}{"a script": {"", 0}, "a module": {"export {};\n", 1}} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := apiHookFiles(apiHookSubject, "")
			files[apiHookSubject] = source + row.ending
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireApiHookResultName, files, apiHookSubject)
			rule_testing.ExpectFindings(test, result, apiHookMessageId)
			if got := len(result.Diagnostics[0].Fixes); got != row.fixes {
				test.Errorf("%d fixes, want %d", got, row.fixes)
			}
		})
	}
}
