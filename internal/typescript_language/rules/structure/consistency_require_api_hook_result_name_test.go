package structure

import (
	"maps"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// apiHookSubject is the file each case judges.
const apiHookSubject = "source/Panel.tsx"

// apiHookMessageId is the rule's one message.
const apiHookMessageId = "requireFunctionName"

// apiHookProject is what every case's file imports: Nexus's function classes, the hooks that take them, and a
// library's Apis. The classes have a member each of their own, so the checker tells them apart.
var apiHookProject = map[string]string{
	"tsconfig.json": `{
	"compilerOptions": {
		"strict": true, "target": "ES2022", "lib": ["ES2022"], "module": "esnext", "moduleResolution": "bundler",
		"jsx": "preserve", "types": [], "noEmit": true, "allowJs": true
	},
	"include": ["**/*.ts", "**/*.tsx", "**/*.js"]
}`,
	"source/Elements.d.ts": "declare namespace JSX {\n    interface Element {}\n" +
		"    interface IntrinsicElements { [name: string]: object }\n}\n",
	"source/Functions.ts": `
export interface ApiReadFunctionDeclarationInterface { readonly output: unknown }
export class ApiReadFunction<const Declaration extends ApiReadFunctionDeclarationInterface> {
    readonly isRead = true;
    constructor(readonly declaration: Declaration) {}
}
export class ApiWriteFunction<const Declaration extends ApiReadFunctionDeclarationInterface> {
    readonly isWrite = true;
    constructor(readonly declaration: Declaration) {}
}
export class ApiReadStreamFunction { readonly isReadStream = true; }
export class ApiWriteStreamFunction { readonly isWriteStream = true; }
export class PlainFunction { readonly isPlain = true; }
export class CachedFunction extends ApiReadFunction<{ readonly output: string }> { readonly isCached = true; }
export type AnyReadFunctionType = ApiReadFunction<ApiReadFunctionDeclarationInterface>;
export type PagedType = { readonly isPaged: true };
`,
	"source/Hooks.ts": `
import type { AnyReadFunctionType, ApiReadFunction, ApiReadFunctionDeclarationInterface, ApiWriteFunction, PagedType }
    from './Functions';
export interface ReadResultInterface { readonly value: string; readonly again: () => void }
export interface WriteResultInterface { readonly run: () => void }
const readResult: ReadResultInterface = { value: '', again: () => undefined };
const writeResult: WriteResultInterface = { run: () => undefined };
export function useApiRead<Declaration extends ApiReadFunctionDeclarationInterface>(
    apiFunction: ApiReadFunction<Declaration>, input?: object,
): ReadResultInterface { void apiFunction; void input; return readResult; }
export function useApiReads(apiFunction: AnyReadFunctionType): ReadResultInterface { return useApiRead(apiFunction); }
export function useApiPage<Declaration extends ApiReadFunctionDeclarationInterface>(
    apiFunction: ApiReadFunction<Declaration>,
): ReadResultInterface;
export function useApiPage(apiFunction: AnyReadFunctionType): ReadResultInterface { return useApiRead(apiFunction); }
export const useApiInfiniteScroll = (apiFunction: AnyReadFunctionType & PagedType) => useApiRead(apiFunction);
export function useSuspenseApiRead(apiFunction: AnyReadFunctionType) { return useApiRead(apiFunction); }
export function useApiWrite<Declaration extends ApiReadFunctionDeclarationInterface>(
    apiFunction: ApiWriteFunction<Declaration>,
): WriteResultInterface { void apiFunction; return writeResult; }
export function useShelfApiWrite<Declaration extends ApiReadFunctionDeclarationInterface>(
    apiFunction: ApiWriteFunction<Declaration>,
): WriteResultInterface { return useApiWrite(apiFunction); }
export default function useApiCount(apiFunction: AnyReadFunctionType) { return useApiRead(apiFunction); }
export function loadApiRead(apiFunction: AnyReadFunctionType) { return useApiRead(apiFunction); }
export function userApiRead(apiFunction: AnyReadFunctionType) { return useApiRead(apiFunction); }
export function useApiary(apiFunction: AnyReadFunctionType) { return useApiRead(apiFunction); }
export function useApi(apiFunction: AnyReadFunctionType) { return useApiRead(apiFunction); }
export function useShelf(apiFunction: AnyReadFunctionType) { return useApiRead(apiFunction); }
export function useApiText(text: unknown): ReadResultInterface { void text; return readResult; }
`,
	"source/Barrel.ts": "export { useApiRead as useShelfThing } from './Hooks';\n",
	"source/Apis.ts": `
import { ApiReadFunction, ApiReadStreamFunction, ApiWriteFunction, ApiWriteStreamFunction, CachedFunction,
	PlainFunction,
    type PagedType } from './Functions';
const read = new ApiReadFunction({ output: '' });
const write = new ApiWriteFunction({ output: '' });
const paged = Object.assign(new ApiReadFunction({ output: '' }), { isPaged: true } as const satisfies PagedType);
const loose: any = read;
export const ShelfApi = {
    Read: read, Newest: read, Print: write, Paged: paged, Cached: new CachedFunction({ output: '' }),
    Labels: { Read: read, Paged: { Read: paged }, Print: write }, Plain: new PlainFunction(), Name: 'shelf',
	Loose: loose,
    Follow: new ApiReadStreamFunction(), Upload: new ApiWriteStreamFunction(),
    Either: read as typeof read | CachedFunction, Mixed: read as typeof read | string,
    Half: read as typeof read | PlainFunction, Both: read as typeof read | typeof write, Log: { Read: write },
};
export const SMSApi = { Read: read, URLs: { Read: read } };
export const SMSTextApi = { Read: read };
export const PlanApi = { A: { B: { Read: read } } };
export const Api = { Read: read };
export const shelves = { ShelfApi, Read: read };
export const ShelfApiReadFunction = read;
export const NewestApi = read;
`,
}

// apiHookImports opens every case's file, so a case is what follows.
const apiHookImports = "import useCounted, { loadApiRead, useApi, useApiary, useApiInfiniteScroll, useApiPage, " +
	"useApiRead, useApiReads, useApiRead as useIt, useApiText, useApiWrite, userApiRead, useShelf, " +
	"useShelfApiWrite, useSuspenseApiRead } from './Hooks';\n" +
	"import * as hooks from './Hooks';\nimport { useShelfThing } from './Barrel';\n" +
	"import { Api, NewestApi, PlanApi, ShelfApi, ShelfApiReadFunction, shelves, SMSApi, SMSTextApi } from './Apis';\n" +
	"export const used = [useCounted, loadApiRead, useApi, useApiary, useApiInfiniteScroll, useApiPage, useApiRead, " +
	"useApiReads, useIt, useApiText, useApiWrite, userApiRead, useShelf, useShelfApiWrite, useSuspenseApiRead, " +
	"hooks, " +
	"useShelfThing, Api, NewestApi, PlanApi, ShelfApi, ShelfApiReadFunction, shelves, SMSApi, SMSTextApi];\n"

// apiHookFiles is the project with source as fileName, below the imports.
func apiHookFiles(fileName string, source string) map[string]string {
	files := maps.Clone(apiHookProject)
	files[fileName] = apiHookImports + source
	return files
}

// apiHookBody is a component whose body is statements.
func apiHookBody(statements string) string {
	return "export function Panel() {\n    " + statements + "\n    return null;\n}\n"
}

// expectCompiles fails unless the compiler has nothing to say of a project.
func expectCompiles(test *testing.T, files map[string]string, what string) {
	test.Helper()
	if errors := rule_testing.TypeErrors(test, files); len(errors) != 0 {
		test.Fatalf("%s doesn't compile, so it shows nothing: %v", what, errors)
	}
}

// Every way to be given a function and hold the result, each with the name the variable should have. The same call is
// quiet under that name, and under it with more before.
func TestConsistencyRequireApiHookResultNameAsksForTheFunctionsName(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct{ call, expected, function, hook string }{
		"a read": {"useApiRead(ShelfApi.Read)", "shelfApiRead", "ShelfApi.Read", "useApiRead"},
		"a read's other key is kept": {"useApiRead(ShelfApi.Newest)", "shelfNewestApiRead", "ShelfApi.Newest",
			"useApiRead"},
		"a nested read": {"useApiRead(ShelfApi.Labels.Read)", "shelfLabelsApiRead",
			"ShelfApi.Labels.Read", "useApiRead"},
		"many reads": {"useApiReads(ShelfApi.Read)", "shelfApiReads", "ShelfApi.Read", "useApiReads"},
		"an overloaded hook": {"useApiPage(ShelfApi.Labels.Read)", "shelfLabelsApiPage",
			"ShelfApi.Labels.Read", "useApiPage"},
		"an arrow, an intersection": {"useApiInfiniteScroll(ShelfApi.Labels.Paged.Read)",
			"shelfLabelsPagedApiInfiniteScroll", "ShelfApi.Labels.Paged.Read", "useApiInfiniteScroll"},
		"suspense stays": {"useSuspenseApiRead(ShelfApi.Read)", "shelfSuspenseApiRead",
			"ShelfApi.Read", "useSuspenseApiRead"},
		"a write": {"useApiWrite(ShelfApi.Print)", "shelfPrintApiWrite", "ShelfApi.Print",
			"useApiWrite"},
		"a hook with more to it": {"useShelfApiWrite(ShelfApi.Labels.Print)", "shelfLabelsPrintApiWrite",
			"ShelfApi.Labels.Print", "useShelfApiWrite"},
		"a write under Read keeps it": {"useApiWrite(ShelfApi.Log.Read)", "shelfLogReadApiWrite",
			"ShelfApi.Log.Read", "useApiWrite"},
		"a renamed import":    {"useIt(ShelfApi.Read)", "shelfApiRead", "ShelfApi.Read", "useApiRead"},
		"a renamed re-export": {"useShelfThing(ShelfApi.Read)", "shelfApiRead", "ShelfApi.Read", "useApiRead"},
		"a default export":    {"useCounted(ShelfApi.Read)", "shelfApiCount", "ShelfApi.Read", "useApiCount"},
		"a hook of a namespace": {"hooks.useApiRead(ShelfApi.Read)", "shelfApiRead", "ShelfApi.Read",
			"useApiRead"},
		"a class that extends one": {"useApiRead(ShelfApi.Cached)", "shelfCachedApiRead", "ShelfApi.Cached",
			"useApiRead"},
		"a union of one kind": {"useApiRead(ShelfApi.Either)", "shelfEitherApiRead", "ShelfApi.Either",
			"useApiRead"},
		"parentheses and satisfies": {"((useApiRead((ShelfApi.Read satisfies object))))!", "shelfApiRead",
			"ShelfApi.Read", "useApiRead"},
		"an initialism": {"useApiRead(SMSApi.Read)", "smsApiRead", "SMSApi.Read", "useApiRead"},
		"an initialism before a word": {"useApiRead(SMSTextApi.Read)", "smsTextApiRead", "SMSTextApi.Read",
			"useApiRead"},
		"an initialism in the path": {"useApiRead(SMSApi.URLs.Read)", "smsUrlsApiRead", "SMSApi.URLs.Read",
			"useApiRead"},
		"names of one letter": {"useApiRead(PlanApi.A.B.Read)", "planAbApiRead", "PlanApi.A.B.Read",
			"useApiRead"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			for _, fileName := range []string{apiHookSubject, "source/usePanel.ts"} {
				run := func(variable string) rule_testing.Result {
					files := apiHookFiles(fileName, apiHookBody("const "+variable+" = "+row.call+";\n    void "+
						""+variable+";"))
					expectCompiles(test, files, "the row")
					return rule_testing.RunTypedFiles(test, ConsistencyRequireApiHookResultName, files, fileName)
				}
				wrong := run("wrong")
				rule_testing.ExpectFindings(test, wrong, apiHookMessageId)
				description := wrong.Diagnostics[0].Message.Description
				longer := "first" + strings.ToUpper(row.expected[:1]) + row.expected[1:]
				for _, said := range []string{"wrong", row.expected, row.function, row.hook, longer} {
					if !strings.Contains(description, "`"+said+"`") {
						test.Errorf("the message doesn't say `%s`: %s", said, description)
					}
				}
				rule_testing.ExpectClean(test, run(row.expected))
				rule_testing.ExpectClean(test, run(longer))
			}
		})
	}
}

// A name that is near the right one and isn't it.
func TestConsistencyRequireApiHookResultNameRefusesANearName(test *testing.T) {
	test.Parallel()
	for name, statement := range map[string]string{
		"Read said twice":              "const shelfReadApiRead = useApiRead(ShelfApi.Read);",
		"the hook's whole name":        "const shelfApiWrite = useShelfApiWrite(ShelfApi.Print);",
		"no suspense":                  "const shelfApiRead = useSuspenseApiRead(ShelfApi.Read);",
		"more behind it":               "const shelfApiReadNewest = useApiRead(ShelfApi.Read);",
		"more before, no capital":      "const parentshelfApiRead = useApiRead(ShelfApi.Read);",
		"a capital and nothing before": "const ShelfApiRead = useApiRead(ShelfApi.Read);",
		"half the path":                "const newestApiRead = useApiRead(ShelfApi.Newest);",
		"an initialism's first letter": "const sMSApiRead = useApiRead(SMSApi.Read);",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.RunTypedFiles(test, ConsistencyRequireApiHookResultName,
				apiHookFiles(apiHookSubject, apiHookBody(statement)), apiHookSubject), apiHookMessageId)
		})
	}
}

// What the rule lets by, each beside a call it judges, so a row that stopped being read would show.
func TestConsistencyRequireApiHookResultNameLetsBy(test *testing.T) {
	test.Parallel()
	for name, statement := range map[string]string{
		"a destructured result":            "const { value } = useApiRead(ShelfApi.Read); void value;",
		"a call whose result goes on":      "const text = useApiRead(ShelfApi.Read).value; void text;",
		"a result nothing holds":           "useApiRead(ShelfApi.Read);",
		"a result in an object":            "const both = { read: useApiRead(ShelfApi.Read) }; void both;",
		"a result assigned later":          "let later; later = useApiRead(ShelfApi.Read); void later;",
		"a single name":                    "const single = useApiRead(ShelfApiReadFunction); void single;",
		"a single name that ends in Api":   "const newest = useApiRead(NewestApi); void newest;",
		"a union of one and another class": "const half = useApiText(ShelfApi.Half); void half;",
		"a union of a read and a write":    "const both = useApiText(ShelfApi.Both); void both;",
		"a call":                           "const called = useApiRead((() => ShelfApi.Read)()); void called;",
		"a computed key":                   "const keyed = useApiRead(ShelfApi['Read']); void keyed;",
		"a property that isn't an Api's":   "const property = useApiRead(shelves.Read); void property;",
		"a path through a property":        "const through = useApiRead(shelves.ShelfApi.Read); void through;",
		"Api alone":                        "const alone = useApiRead(Api.Read); void alone;",
		"a function that isn't a hook":     "const loaded = loadApiRead(ShelfApi.Read); void loaded;",
		"a hook's letters in another word": "const user = userApiRead(ShelfApi.Read); void user;",
		"Api's letters in another word":    "const bees = useApiary(ShelfApi.Read); void bees;",
		"a hook with nothing after Api":    "const bare = useApi(ShelfApi.Read); void bare;",
		"a hook with no Api":               "const shelf = useShelf(ShelfApi.Read); void shelf;",
		"a hook under a new name": "const useApiOther = useShelf; const other = useOf(useApiOther); " +
			"void other;",
		"an Api hook's name, given text":      "const text = useApiText(ShelfApi.Name); void text;",
		"an Api hook's name, given a class":   "const plain = useApiText(ShelfApi.Plain); void plain;",
		"an Api hook's name, given any":       "const loose = useApiRead(ShelfApi.Loose); void loose;",
		"a union that is only partly one":     "const mixed = useApiText(ShelfApi.Mixed); void mixed;",
		"a read that streams":                 "const follow = useApiText(ShelfApi.Follow); void follow;",
		"a write that streams":                "const upload = useApiText(ShelfApi.Upload); void upload;",
		"a hook given nothing it can be told": "const nothing = useApiText(undefined); void nothing;",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := "const useOf = <Value,>(value: Value) => value;\nexport { useOf };\n" +
				"export function Other(properties: { readonly read: typeof ShelfApi.Read }) {\n" +
				"    const given = useApiRead(properties.read);\n    return given;\n}\n" +
				apiHookBody(statement+"\n    const wrong = useApiRead(ShelfApi.Read);\n    void wrong;")
			files := apiHookFiles(apiHookSubject, source)
			expectCompiles(test, files, "the row")
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireApiHookResultName, files, apiHookSubject)
			rule_testing.ExpectFindings(test, result, apiHookMessageId)
			if !strings.HasPrefix(result.Diagnostics[0].Message.Description, "`wrong` holds") {
				test.Fatalf("the finding isn't the control's: %s", result.Diagnostics[0].Message.Description)
			}
		})
	}
}

// A class of Nexus's name that the judged file declares itself is a look-alike, and so is an interface of the name,
// wherever it is declared.
func TestConsistencyRequireApiHookResultNameLetsALookAlikeBy(test *testing.T) {
	test.Parallel()
	const class = "export class ApiReadFunction { readonly isMine = true; }\nexport const mine = new " +
		"ApiReadFunction();\n"
	const contract = "export interface ApiReadFunction { readonly isMine: true }\n" +
		"export const mine: ApiReadFunction = { isMine: true };\n"
	const imported = "import { mine } from './Mine';\n"
	for name, row := range map[string]struct{ elsewhere, here string }{
		"a class of the file's own":    {"export {};\n", class},
		"an interface of another file": {contract, imported},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := apiHookFiles(apiHookSubject, row.here+"const MineApi = { Read: mine };\n"+
				apiHookBody("const wrong = useApiText(MineApi.Read);\n    void wrong;"))
			files["source/Mine.ts"] = row.elsewhere
			expectCompiles(test, files, "the row")
			rule_testing.ExpectClean(test,
				rule_testing.RunTypedFiles(test, ConsistencyRequireApiHookResultName, files, apiHookSubject))
		})
	}
}

// The rule is TypeScript's: the same source in a JavaScript file is let by.
func TestConsistencyRequireApiHookResultNameLeavesJavaScriptAlone(test *testing.T) {
	test.Parallel()
	const script = "source/Panel.js"
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, ConsistencyRequireApiHookResultName,
		apiHookFiles(script, apiHookBody("const wrong = useApiRead(ShelfApi.Read);\n    void wrong;")), script))
}

// One function read in two components is no clash: neither variable can be named where the other is.
func TestApiHookResultsInTwoComponentsAreBothRenamed(test *testing.T) {
	test.Parallel()
	of := func(first string, second string) string {
		return "export function First() {\n    const " + first + " = useApiRead(ShelfApi.Read);\n    return " + first +
			";\n}\nexport const Second = () => {\n    const " + second + " = useApiRead(ShelfApi.Read);\n    return " +
			second + ";\n};\n"
	}
	expectApiHookRename(test, of("wrong", "wrong"), of("shelfApiRead", "shelfApiRead"))
	expectApiHookRename(test, of("shelfApiRead", "wrong"), of("shelfApiRead", "shelfApiRead"))
}

// expectApiHookRename runs the rule on before, below the imports, and holds what its fixes write to after.
func expectApiHookRename(test *testing.T, before string, after string) {
	test.Helper()
	expectCompiles(test, apiHookFiles(apiHookSubject, before), "the source")
	result := rule_testing.RunTypedFiles(test, ConsistencyRequireApiHookResultName,
		apiHookFiles(apiHookSubject, before), apiHookSubject)
	rule_testing.ExpectFixedSource(test, result, apiHookImports+after)
	expectCompiles(test, apiHookFiles(apiHookSubject, after), "what the fix writes")
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, ConsistencyRequireApiHookResultName,
		apiHookFiles(apiHookSubject, after), apiHookSubject))
}
