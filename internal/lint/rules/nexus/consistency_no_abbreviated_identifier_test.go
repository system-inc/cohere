package nexus

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/lint/testing"
)

const abbreviatedFile = "/repository/source/Thing.tsx"

func TestConsistencyNoAbbreviatedIdentifierFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantIds    []string
	}{
		// Whole-word abbreviations.
		{"prop", "const prop = 1;\n", []string{"abbreviatedIdentifier"}},
		{"props", "const props = 1;\n", []string{"abbreviatedIdentifier"}},
		{"param", "const param = 1;\n", []string{"abbreviatedIdentifier"}},
		{"params", "const params = 1;\n", []string{"abbreviatedIdentifier"}},
		{"ref", "const ref = 1;\n", []string{"abbreviatedIdentifier"}},
		{"config", "const config = 1;\n", []string{"abbreviatedIdentifier"}},
		{"idx", "const idx = 0;\n", []string{"abbreviatedIdentifier"}},
		{"arg", "const arg = 1;\n", []string{"abbreviatedIdentifier"}},
		{"args", "const args = 1;\n", []string{"abbreviatedIdentifier"}},
		{"acc", "const acc = 0;\n", []string{"abbreviatedIdentifier"}},
		{"char", "const char = 'a';\n", []string{"abbreviatedIdentifier"}},
		{"fn", "const fn = () => 1;\n", []string{"abbreviatedIdentifier"}},
		{"str", "const str = 'a';\n", []string{"abbreviatedIdentifier"}},
		{"val", "const val = 1;\n", []string{"abbreviatedIdentifier"}},
		{"arr", "const arr = [];\n", []string{"abbreviatedIdentifier"}},
		{"obj", "const obj = {};\n", []string{"abbreviatedIdentifier"}},
		{"num", "const num = 1;\n", []string{"abbreviatedIdentifier"}},
		{"res", "const res = 1;\n", []string{"abbreviatedIdentifier"}},
		{"err", "const err = 1;\n", []string{"abbreviatedIdentifier"}},
		{"req", "const req = 1;\n", []string{"abbreviatedIdentifier"}},
		{"msg", "const msg = 1;\n", []string{"abbreviatedIdentifier"}},
		{"min", "const min = 1;\n", []string{"abbreviatedIdentifier"}},
		{"max", "const max = 1;\n", []string{"abbreviatedIdentifier"}},
		{"ctx", "const ctx = 1;\n", []string{"abbreviatedIdentifier"}},
		{"db", "const db = 1;\n", []string{"abbreviatedIdentifier"}},
		{"tx", "const tx = 1;\n", []string{"abbreviatedIdentifier"}},
		{"opts", "const opts = {};\n", []string{"abbreviatedIdentifier"}},
		{"cur", "const cur = 1;\n", []string{"abbreviatedIdentifier"}},
		{"pct", "const pct = 1;\n", []string{"abbreviatedIdentifier"}},
		{"prev", "const prev = 1;\n", []string{"abbreviatedIdentifier"}},
		{"vars", "const vars = 1;\n", []string{"abbreviatedIdentifier"}},

		// camelCase prefixes.
		{"ctx prefix", "const ctxValue = 1;\n", []string{"abbreviatedIdentifier"}},
		{"db prefix", "const dbCode = 1;\n", []string{"abbreviatedIdentifier"}},
		{"tx prefix", "const txHash = 1;\n", []string{"abbreviatedIdentifier"}},
		{"opts prefix", "const optsForRun = 1;\n", []string{"abbreviatedIdentifier"}},
		{"cur prefix", "const curStep = 1;\n", []string{"abbreviatedIdentifier"}},
		{"pct prefix", "const pctComplete = 1;\n", []string{"abbreviatedIdentifier"}},
		{"prev prefix", "const prevStep = 1;\n", []string{"abbreviatedIdentifier"}},
		{"idx prefix", "const idxStart = 0;\n", []string{"abbreviatedIdentifier"}},
		{"config prefix", "const configValue = 1;\n", []string{"abbreviatedIdentifier"}},
		{"prop prefix", "const propName = 1;\n", []string{"abbreviatedIdentifier"}},
		{"params prefix", "const paramsText = 1;\n", []string{"abbreviatedIdentifier"}},
		{"ref prefix", "const refCount = 1;\n", []string{"abbreviatedIdentifier"}},
		{"arg prefix", "const argCount = 1;\n", []string{"abbreviatedIdentifier"}},
		{"args prefix", "const argsList = 1;\n", []string{"abbreviatedIdentifier"}},
		{"char prefix", "const charSet = 1;\n", []string{"abbreviatedIdentifier"}},
		{"fn prefix", "const fnCache = 1;\n", []string{"abbreviatedIdentifier"}},
		{"str prefix", "const strValue = 1;\n", []string{"abbreviatedIdentifier"}},
		{"max prefix", "const maxAge = 1;\n", []string{"abbreviatedIdentifier"}},
		{"err prefix", "const errCount = 1;\n", []string{"abbreviatedIdentifier"}},
		{"vars prefix", "const varsFoo = 1;\n", []string{"abbreviatedIdentifier"}},

		// Suffixes.
		{"Prop suffix", "const rowProp = 1;\n", []string{"abbreviatedSuffix"}},
		{"Props suffix", "const rowProps = 1;\n", []string{"abbreviatedSuffix"}},
		{"Param suffix", "const queryParam = 1;\n", []string{"abbreviatedSuffix"}},
		{"Params suffix", "const searchParams = 1;\n", []string{"abbreviatedSuffix"}},
		{"Ref suffix", "const nodeRef = 1;\n", []string{"abbreviatedSuffix"}},
		{"Config suffix", "const buildConfig = 1;\n", []string{"abbreviatedSuffix"}},
		{"Idx suffix", "const rowIdx = 1;\n", []string{"abbreviatedSuffix"}},
		{"Arg suffix", "const firstArg = 1;\n", []string{"abbreviatedSuffix"}},
		{"Args suffix", "const esBuildArgs = 1;\n", []string{"abbreviatedSuffix"}},
		{"Char suffix", "const lastChar = 1;\n", []string{"abbreviatedSuffix"}},
		{"Fn suffix", "const compareFn = 1;\n", []string{"abbreviatedSuffix"}},
		{"Str suffix", "const queryStr = 1;\n", []string{"abbreviatedSuffix"}},
		{"Val suffix", "const inputVal = 1;\n", []string{"abbreviatedSuffix"}},
		{"Arr suffix", "const itemArr = 1;\n", []string{"abbreviatedSuffix"}},
		{"Obj suffix", "const targetObj = 1;\n", []string{"abbreviatedSuffix"}},
		{"Num suffix", "const pageNum = 1;\n", []string{"abbreviatedSuffix"}},
		{"Res suffix", "const fetchRes = 1;\n", []string{"abbreviatedSuffix"}},
		{"Err suffix", "const parseErr = 1;\n", []string{"abbreviatedSuffix"}},
		{"Req suffix", "const httpReq = 1;\n", []string{"abbreviatedSuffix"}},
		{"Msg suffix", "const errorMsg = 1;\n", []string{"abbreviatedSuffix"}},
		{"Min suffix", "const pageMin = 1;\n", []string{"abbreviatedSuffix"}},
		{"Max suffix", "const pageMax = 1;\n", []string{"abbreviatedSuffix"}},

		// Milliseconds, matched wherever the word sits rather than only at the end. Anchoring to
		// the end is how `maximumAgeMsHalf` sat unreported while every sibling was caught.
		{"Ms at the end", "const maximumAgeMs = 1;\n", []string{"millisecondSuffix"}},
		{"Ms in the middle", "const maximumAgeMsHalf = 1;\n", []string{"millisecondSuffix"}},

		// Word segments, matched wherever they sit. The anchored branches miss these.
		{"Cwd segment", "const originalInitCwd = 1;\n", []string{"abbreviatedWordSegment"}},
		{"Dir segment", "const outputDirPath = 1;\n", []string{"abbreviatedWordSegment"}},
		{"Env segment", "const buildEnvName = 1;\n", []string{"abbreviatedWordSegment"}},
		{"Cli segment", "const runCliCommand = 1;\n", []string{"abbreviatedWordSegment"}},
		{"Len segment", "const bufferLen = 1;\n", []string{"abbreviatedWordSegment"}},
		{"Seq segment", "const eventSeq = 1;\n", []string{"abbreviatedWordSegment"}},
		{"Db segment", "const primaryDbHost = 1;\n", []string{"abbreviatedWordSegment"}},
		{"Tx segment", "const pendingTxHash = 1;\n", []string{"abbreviatedWordSegment"}},
		{"Vars segment", "const themeVars = 1;\n", []string{"abbreviatedWordSegment"}},
		{"envVars segment", "const envVars = 1;\n", []string{"abbreviatedWordSegment"}},
		{"Var segment", "const themeVarName = 1;\n", []string{"abbreviatedWordSegment"}},
		{"Pos segment", "const resultPos = 1;\n", []string{"abbreviatedWordSegment"}},
		{"Sb segment", "const scrollSbOffset = 1;\n", []string{"abbreviatedWordSegment"}},

		// A bare `queryFn` variable fires. It lands on
		// the `Fn` suffix branch rather than the `fn` prefix one, which is the order the original
		// runs them in and the message a reader of `queryFn` needs: the repair is a role name.
		{"bare queryFn", "const queryFn = () => 1;\n", []string{"abbreviatedSuffix"}},
		{"bare mutationFn", "const mutationFn = () => 1;\n", []string{"abbreviatedSuffix"}},

		// A destructure binds a name this file owns.
		{"destructured binding", "const { props } = source;\n", []string{"abbreviatedIdentifier"}},

		// One finding per name, at its declaration: its reads, writes and type references are uses
		// of the name chosen there (#2wgkyfn).
		{
			"a declaration and its reads",
			"const idx = 0;\nuse(idx);\nuse(idx + 1);\n",
			[]string{"abbreviatedIdentifier"},
		},
		{"a declaration and a write", "let idx = 0;\nidx = 1;\n", []string{"abbreviatedIdentifier"}},
		{
			"a parameter and its read",
			"function run(ctx: number) {\n    return ctx;\n}\n",
			[]string{"abbreviatedIdentifier"},
		},
		{"a type and its reference", "type ctxShape = {};\nlet value: ctxShape;\n", []string{"abbreviatedIdentifier"}},
		{"a function and its call", "function fnCache() {}\nfnCache();\n", []string{"abbreviatedIdentifier"}},
		{"a label and its break", "idx: for (;;) {\n    break idx;\n}\n", []string{"abbreviatedIdentifier"}},
		{"a class, an enum and a namespace", "class ctxStore {}\nenum dbKind {}\nnamespace txSpace {}\n", []string{
			"abbreviatedIdentifier", "abbreviatedIdentifier", "abbreviatedIdentifier",
		}},
		{
			"a type parameter",
			"function first<ctxType>(value: ctxType) {\n    return value;\n}\n",
			[]string{"abbreviatedIdentifier"},
		},

		// `Msg` continues in lowercase, so it is not the millisecond unit. It is still the `msg`
		// prefix, which is a different branch with a different message.
		{"msgText is the msg prefix, not the Ms unit", "const msgText = 1;\n", []string{"abbreviatedIdentifier"}},

		// Every `args` is judged where it is declared, a rest as well: strict code cannot bind
		// `arguments`, so the advice names a descriptive name ending in it rather than the rule
		// exempting the conventional spelling (#2wgkyfn).
		{
			"a rest parameter",
			"function run(...args: string[]) {\n    use(args);\n}\n",
			[]string{"abbreviatedIdentifier"},
		},
		{"a rest binding element", "const { first, ...args } = source;\n", []string{"abbreviatedIdentifier"}},
		{
			"a destructured rest",
			"const [first, ...args] = source;\nuse(first, args);\n",
			[]string{"abbreviatedIdentifier"},
		},
		{
			"a spread of a rest parameter",
			"function forward(...args: unknown[]) {\n    return target(...args);\n}\n",
			[]string{"abbreviatedIdentifier"},
		},
		{
			"a plain args parameter",
			"function run(args: string[]) {\n    use(args);\n}\n",
			[]string{"abbreviatedIdentifier"},
		},
		{
			"a catch binding named args",
			"try {\n    run();\n} catch (args) {\n    use(args);\n}\n",
			[]string{"abbreviatedIdentifier"},
		},
		{
			"a rest beside a plain args",
			"function run(...args: string[]) {\n    use(args);\n}\nfunction other(args: string[]) {\n    return args;\n}\n",
			[]string{"abbreviatedIdentifier", "abbreviatedIdentifier"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoAbbreviatedIdentifier, abbreviatedFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

func TestConsistencyNoAbbreviatedIdentifierStaysSilent(test *testing.T) {
	test.Parallel()

	// The exemptions are the rule. Without them it demands renames the author cannot perform, which
	// is how a naming rule gets switched off.
	cases := []struct {
		name       string
		sourceText string
	}{
		// Already spelled out. Each of these shares a prefix or suffix with an abbreviation, which
		// is exactly what the already-spelled guards exist for.
		{"spelled out names", "const properties = 1;\nconst parameters = 2;\nconst configuration = 3;\n"},
		{"property and parameter", "const property = 1;\nconst parameter = 2;\n"},
		{"context, database, transaction", "const context = 1;\nconst database = 2;\nconst transaction = 3;\n"},
		{"current and previous", "const current = 1;\nconst previous = 2;\n"},
		{"options and percent", "const options = 1;\nconst percent = 2;\n"},
		{"index and character", "const index = 0;\nconst character = 'a';\n"},
		{
			"value, array, object, number",
			"const value = 1;\nconst array = [];\nconst object = {};\nconst number = 1;\n",
		},
		{
			"response, error, request, message",
			"const response = 1;\nconst error = 2;\nconst request = 3;\nconst message = 4;\n",
		},
		{"minimum and maximum", "const minimum = 1;\nconst maximum = 2;\n"},
		{"reference and string", "const reference = 1;\nconst string = 'a';\n"},
		{"spelled suffixes", "const rowProperty = 1;\nconst inputValue = 2;\nconst pageNumber = 3;\n"},
		{"spelled Argument suffix", "const firstArgument = 1;\nconst commandArguments = [];\n"},
		{"spelled Character suffix", "const lastCharacter = 'a';\n"},
		{"spelled Function suffix", "const compareFunction = () => 1;\n"},
		{"spelled String suffix", "const queryString = 'a';\n"},
		{"spelled milliseconds", "const durationInMilliseconds = 500;\n"},
		{"spelled word segments", "const workingDirectory = 1;\nconst environment = 2;\nconst length = 3;\n"},
		{"spelled variables", "const variables = 1;\nconst environmentVariables = 2;\n"},

		// Words that merely contain an abbreviation's letters.
		{"Direction is not Dir", "const scrollDirection = 1;\n"},
		{"Environment is not Env", "const buildEnvironment = 1;\n"},
		{"SMS is not Ms", "const sendSMS = 1;\n"},
		{"LLMs is not Ms", "const availableLLMs = 1;\n"},
		{"InnoDb is a proper noun", "const InnoDbMaximumIndexKeyBytes = 1;\n"},
		{"URLSearchParams is a Web API", "const parsed = new URLSearchParams();\n"},

		// Names somebody else chose. Renaming any of these changes what the code reaches for.
		{"a property read", "const value = thing.props;\n"},
		{"a chained property read", "const value = thing.config.idx;\n"},
		{"an import specifier", "import { config } from 'external';\n"},
		{"a namespace import", "import * as config from 'external';\n"},
		{"a default import", "import params from 'external';\n"},
		// A type property signature is not here, and it used to be. The original reports one: its
		// `reportWithTypeKeyGuard` withholds the autofix and calls `context.report` either way, on
		// the reasoning that a blind rename touches the declaration while every caller keeps the old
		// spelling through the object-literal-key skip. This port ships no fixer, so the guard has
		// nothing to withhold and collapses to a plain report.
		//
		// Measured rather than argued: `modules/pensieve/PensieveBootstrap.ts` lines 40, 41, 562,
		// 662 and 663 are `maxAgentsBytes` and `maxBootBytes` written as interface members, and a
		// full eslint run over the ahra tree reports all five as `Identifier "max" should not be
		// abbreviated`. This port reported none, which was that rule's entire parity gap.
		//
		// See `TestConsistencyNoAbbreviatedIdentifierJudgesTypeMemberKeys` for the positive case.
		{"a qualified type name member", "type Alias = Namespace.Config;\n"},
		{"a type reference", "let value: SomeConfig = load();\n"},

		// JSX. A tag is named by HTML or by the component's author, an attribute by whatever
		// component declares it. Both are plain identifiers in typescript-go and a distinct node
		// type in the TypeScript parser, so the original never needed these and this port does.
		// Their absence cost the sibling rule 3,081 false findings on the real tree.
		{"a jsx element named for a component", "export const Thing = () => <Props />;\n"},
		{"a paired jsx element", "export const Thing = () => <Config>hi</Config>;\n"},
		{"a jsx attribute name", "export const Thing = () => <div config=\"1\" idx=\"2\" />;\n"},
		{"a hyphenated jsx attribute", "export const Thing = () => <div data-config=\"1\" />;\n"},

		// A use of a name this file never declares has no declaration to be judged at.
		{"an args the file never binds", "use(args);\n"},
		{"a global read", "const value = ctx.state;\n"},

		// A destructured ref forwarded to React retains its binding exemption.
		{"a destructured ref forwarded onward", "export const Thing = ({ ref }) => <Child ref={ref} />;\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoAbbreviatedIdentifier, abbreviatedFile, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// The framework exemptions are the half that needs options, and a rule that reads options has a
// failure mode an unconfigured one does not: it can guard everything or nothing. Both directions
// belong in fixtures.
func TestConsistencyNoAbbreviatedIdentifierFrameworkExemptions(test *testing.T) {
	test.Parallel()

	options := ConsistencyNoAbbreviatedIdentifierOptions{
		FrameworkParameterFilePatterns:  []string{"/app/"},
		FrameworkConstantFilePatterns:   []string{"/middleware.ts"},
		FrameworkParameterScopeNames:    []string{"generateMetadata", "generateStaticParams"},
		FrameworkParameterScopeSuffixes: []string{"PageRoute"},
	}

	cases := []struct {
		name       string
		fileName   string
		sourceText string
		wantIds    []string
	}{
		{
			"params in a page file is mandated by the framework",
			"/repository/app/blog/page.tsx",
			"export default function Page({ params }) {\n    return params;\n}\n",
			nil,
		},
		{
			"searchParams in a page file is mandated too",
			"/repository/app/blog/page.tsx",
			"export default function Page({ searchParams }) {\n    return searchParams;\n}\n",
			nil,
		},
		{
			"the same name outside a framework file is judged on its merits",
			"/repository/source/Thing.tsx",
			"export function read({ params }) {\n    return params;\n}\n",
			[]string{"abbreviatedIdentifier"},
		},
		{
			"config in a middleware file is mandated",
			"/repository/middleware.ts",
			"export const config = { matcher: '/' };\n",
			nil,
		},
		{
			"config elsewhere still fires",
			"/repository/source/Thing.tsx",
			"export const config = { matcher: '/' };\n",
			[]string{"abbreviatedIdentifier"},
		},
		{
			"a framework scope name exempts wherever the file lives",
			"/repository/source/Thing.tsx",
			"export function generateMetadata({ params }) {\n    return params;\n}\n",
			nil,
		},
		{
			"a framework scope suffix exempts a component named for the route",
			"/repository/source/Thing.tsx",
			"export function BlogPageRoute({ params }) {\n    return params;\n}\n",
			nil,
		},
		{
			// The role suffix has to be stripped before the scope suffix can match, so this is the
			// case that separates a `PageRoute` suffix from `PageRouteProperties`. It is deliberately
			// a function parameter rather than an interface key: a key is already exempt as a
			// property signature, which is how an earlier version of this fixture passed without
			// ever reaching the stripping it claimed to test.
			"a scope suffix matches after the role suffix is stripped",
			"/repository/source/Thing.tsx",
			"export function BlogPageRouteProperties({ params }) {\n    return params;\n}\n",
			nil,
		},
		{
			"the stripping covers every role suffix our conventions append",
			"/repository/source/Thing.tsx",
			"export const BlogPageRouteOptions = ({ params }) => params;\n",
			nil,
		},
		{
			// An interface key is judged, and the framework options do not change that. A type
			// member often shapes an external surface, which is why the original withholds its
			// autofix there, but it still reports: the name is one this file declares and can
			// choose. The framework exemptions above are about a name the framework mandates,
			// which is a different question and the reason these two are stated separately.
			"an interface key is judged as a property signature",
			"/repository/source/Thing.tsx",
			"interface ThingProperties {\n    params: string;\n}\n",
			[]string{"abbreviatedIdentifier"},
		},
		{
			"a non-framework function in the same file is still judged",
			"/repository/source/Thing.tsx",
			"export function readThing({ params }) {\n    return params;\n}\n",
			[]string{"abbreviatedIdentifier"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, ConsistencyNoAbbreviatedIdentifier,
				testCase.fileName, testCase.sourceText, options)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// Without options the framework exemptions cannot apply, and the rule must still run rather than
// guard everything. `boundary-no-project-import` was enabled and inert for months because a missing
// option made it decline every file, which looks exactly like a clean run.
func TestConsistencyNoAbbreviatedIdentifierRunsWithoutOptions(test *testing.T) {
	test.Parallel()

	result := rule_testing.Run(test, ConsistencyNoAbbreviatedIdentifier,
		"/repository/app/blog/page.tsx", "export default function Page({ params }) {\n    return params;\n}\n")
	rule_testing.ExpectFindings(test, result, "abbreviatedIdentifier")
}

// The suggested name travels in the message, since there is no fix to carry it. A message naming
// the wrong replacement is worse than no message, so the text is asserted rather than just the id.
func TestConsistencyNoAbbreviatedIdentifierNamesTheReplacement(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantText   string
	}{
		{"exact expansion", "const idx = 0;\n", `Use "index"`},
		{"prefix expansion keeps the tail", "const ctxValue = 1;\n", `Use "contextValue"`},
		{"suffix expansion keeps the head", "const rowProps = 1;\n", `Use "rowProperties"`},
		{"milliseconds at the end", "const maximumAgeMs = 1;\n", `Use "maximumAgeInMilliseconds"`},
		{"milliseconds in the middle", "const maximumAgeMsHalf = 1;\n", `Use "maximumAgeInMillisecondsHalf"`},
		{"a word segment in the middle", "const buildEnvName = 1;\n", `Use "buildEnvironmentName"`},
		{"a word segment at the end", "const originalInitCwd = 1;\n", `Use "originalInitWorkingDirectory"`},
		{"the longer word wins", "const themeVarsVar = 1;\n", `abbreviates "Vars". Use "Variables" for variables`},
		// One occurrence at a time, which is what JavaScript's non-global String.replace does and
		// what the original means. Expanding every occurrence at once would hand a reader a name
		// they did not ask for in a position the rule never reported.
		{"a repeated segment expands once", "const rootCfgCacheCfg = 1;\n", `Use "rootConfigurationCacheCfg"`},
		{"a repeated millisecond unit expands once", "const ageMsHalfMs = 1;\n", `Use "ageInMillisecondsHalfMs"`},
		// Strict code cannot bind `arguments` or `package`, so a binding named for their abbreviation is
		// told to end in the word rather than to be it. A rest is told the same.
		{
			"an args binding names a legal ending",
			"const args = 1;\n",
			`Use a descriptive name ending in "Arguments", since strict code cannot bind "arguments".`,
		},
		{
			"a rest args names a legal ending",
			"export function join(...args: string[]) {\n    return args.join(',');\n}\n",
			`Use a descriptive name ending in "Arguments", since strict code cannot bind "arguments".`,
		},
		{
			"a pkg binding names a legal ending",
			"const pkg = 1;\n",
			`Use a descriptive name ending in "Package", since strict code cannot bind "package".`,
		},
		// A key is no binding, and `{ arguments: [] }` is legal, so a key keeps the vocabulary's advice.
		{
			"an args key keeps the vocabulary's advice",
			"export const run = { args: [] };\n",
			`Use "arguments", "commandArguments", "commandLineArguments", or a more descriptive name.`,
		},
		// Only the whole word stands where the bare expansion would: `argsList` becomes a legal name.
		{"an args prefix keeps the vocabulary's advice", "const argsList = 1;\n", `"commandLineArguments"`},
		{"Fn asks for a role rather than an expansion", "const compareFn = () => 1;\n", `like "Handler"`},
		// A word with two common meanings names both and lets the author say which: a census found `resultPos`
		// beside `resultNeg`, where it means positive, told to become `resultPosition`.
		{
			"a word with two meanings names both",
			"const resultPos = 1;\nconst resultNeg = -1;\n",
			`Use "resultPosition" or "resultPositive", whichever it means.`,
		},
		{
			"a whole word with two meanings names both",
			"const pos = 1;\n",
			`Use "position" or "positive", whichever it means, or a more descriptive name.`,
		},
		// An audit of the Go fix's renames found `res`, `ch` and `dir` guessed: `res` read as a response where it
		// meant a result or MakeMap's reserve, `ch` as a channel where it was a rune, `dir` as a directory where it
		// was a ChanDir. Each names every meaning.
		{
			"a whole res names all four meanings",
			"const res = 1;\n",
			`Use "result", "response", "resource" or "reserve", whichever it means, or a more descriptive name.`,
		},
		{
			"a res prefix names all four meanings",
			"const resBody = 1;\n",
			`Use "resultBody", "responseBody", "resourceBody" or "reserveBody", whichever it means.`,
		},
		{
			"a res suffix names all four meanings",
			"const fetchRes = 1;\n",
			`Use "fetchResult", "fetchResponse", "fetchResource" or "fetchReserve", whichever it means.`,
		},
		{
			"a whole ch names both meanings",
			"const ch = 1;\n",
			`Use "channel" or "character", whichever it means, or a more descriptive name.`,
		},
		{
			"a ch segment names both meanings",
			"const doneCh = 1;\n",
			`Use "doneChannel" or "doneCharacter", whichever it means.`,
		},
		{
			"a dir segment names both meanings",
			"const outputDirPath = 1;\n",
			`Use "outputDirectoryPath" or "outputDirectionPath", whichever it means.`,
		},
		// `pred` is a block's predecessor in go/ir and most often a filter's predicate elsewhere, so a message
		// naming only the predecessor would steer `items.filter(pred)` toward a wrong name.
		{
			"a whole pred names both meanings",
			"export function keep(values: number[], pred: (value: number) => boolean) {\n" +
				"    return values.filter(pred);\n}\n",
			`Use "predecessor" or "predicate", whichever it means, or a more descriptive name.`,
		},
		{
			"a preds prefix names both meanings",
			"const predsByBlock = 1;\n",
			`Use "predecessorsByBlock" or "predicatesByBlock", whichever it means.`,
		},
		// `Var` can mean JavaScript's var keyword, as in `NoVar`, which no word spells out, so it offers no name.
		{
			"a var segment asks which it means",
			"const themeVarName = 1;\n",
			`Identifier "themeVarName" abbreviates "Var". ` +
				`Use "Variable" for a variable, or a name saying it means JavaScript's var keyword.`,
		},
		{
			"a vars segment asks which it means",
			"const themeVars = 1;\n",
			`Identifier "themeVars" abbreviates "Vars". ` +
				`Use "Variables" for variables, or a name saying it means JavaScript's var keyword.`,
		},
		// The whole name and the prefix ask the same (#1ykwdb9), the prefix naming the word as the role words do.
		{
			"a whole vars asks which it means",
			"const vars = 1;\n",
			`Identifier "vars" should not be abbreviated. ` +
				`Use "Variables" for variables, or a name saying it means JavaScript's var keyword.`,
		},
		{
			"a vars prefix asks which it means",
			"const varsFoo = 1;\n",
			`Identifier "vars" should not be abbreviated. ` +
				`Use "Variables" for variables, or a name saying it means JavaScript's var keyword.`,
		},
		// `sb` fits more words than a list could hold, a scroll region's bottom among them, so it suggests none.
		{
			"sb asks what it holds",
			"const sb = 1;\n",
			`Identifier "sb" should not be abbreviated. Spell out what it holds.`,
		},
		{
			"an sb segment asks what it holds",
			"const scrollSbOffset = 1;\n",
			`Identifier "scrollSbOffset" abbreviates "Sb". Spell out what it holds.`,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoAbbreviatedIdentifier, abbreviatedFile, testCase.sourceText)
			if len(result.Diagnostics) == 0 {
				test.Fatalf("expected a finding for %q", testCase.sourceText)
			}
			description := result.Diagnostics[0].Message.Description
			if !strings.Contains(description, testCase.wantText) {
				test.Fatalf("expected the message to contain %q, got %q", testCase.wantText, description)
			}
			if len(result.Diagnostics[0].Fixes) != 0 {
				test.Fatalf("expected no fix for %q, since the message carries the name", testCase.sourceText)
			}
		})
	}
}

// The candidate gate is the speed story: it decides whether a name is worth spending the rest of the
// rule on. It must stay a superset of the branches, because a false negative here silently stops the
// rule firing and looks exactly like a clean run.
func TestConsistencyNoAbbreviatedIdentifierCandidateGateCoversEveryBranch(test *testing.T) {
	test.Parallel()

	// Every name any branch below the gate can report, one per branch family.
	reportable := []string{
		"prop", "props", "param", "params", "ref", "config", "idx", "arg", "args", "acc",
		"char", "fn", "str", "val", "arr", "obj", "num", "res", "err", "req", "msg", "min", "max",
		"prev", "cur", "pct", "opts", "ctx", "db", "tx",
		"ctxValue", "dbCode", "txHash", "optsForRun", "curStep", "pctComplete", "prevStep",
		"idxStart", "configValue", "propName", "propsList", "paramName", "paramsText", "refCount",
		"argCount", "argsList", "charSet", "fnCache", "strValue", "valInput", "arrItems",
		"objTarget", "numPages", "resBody", "errCount", "reqBody", "msgText", "minAge", "maxAge",
		"rowProp", "rowProps", "queryParam", "searchParams", "nodeRef", "buildConfig", "rowIdx",
		"firstArg", "esBuildArgs", "lastChar", "compareFn", "queryStr", "inputVal", "itemArr",
		"targetObj", "pageNum", "fetchRes", "parseErr", "httpReq", "errorMsg", "pageMin", "pageMax",
		"maximumAgeMs", "maximumAgeMsHalf",
		"originalInitCwd", "outputDirPath", "buildEnvName", "runCliCommand", "bufferLen",
		"eventSeq", "primaryDbHost", "pendingTxHash", "themeVars", "themeVarName", "vars", "varsFoo", "envVars",
	}
	for _, name := range reportable {
		if !isAbbreviationCandidate(name) {
			test.Errorf("the gate rejects %q, which a branch below would have reported", name)
		}
	}

	// The gate has to reject the ordinary name, or it buys nothing.
	for _, name := range []string{
		"renderNodeOrComponent", "identifier", "sourceFile", "handleSubmit", "useMediaQuery",
	} {
		if isAbbreviationCandidate(name) {
			test.Errorf("the gate accepts %q, which no branch would report", name)
		}
	}
}

// A finding has to land on the line the author can suppress.
//
// A node's Pos() sits before its leading trivia, so a binding preceded by a comment anchors at the
// comment rather than at the name. That is the one line an `eslint-disable-next-line` above it
// cannot cover, since the directive matches the line after itself. Measured on the real tree:
// `params` in McpApi.ts reported at line 240 while its suppression sat on 241 covering 242, so a
// correctly-suppressed identifier still produced a finding nothing could silence.
//
// The rule anchors on rule.TokenRange explicitly rather than leaning on ReportNode to do it. Both
// trim today, so this asserts the position rather than the call: the guarantee that matters is where
// the finding lands, and a fixture that tested which helper was called would go on passing if the
// helper changed underneath it.
//
// The column is asserted alongside the line because trivia swallowed within a single line moves only
// the column, and a line-only assertion cannot see it.
func TestConsistencyNoAbbreviatedIdentifierReportsAtTheIdentifier(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantLine   int
		wantColumn int
	}{
		{
			// The real-tree shape. Leading trivia spans two lines here, so an untrimmed range lands
			// on `method` two lines above the name.
			"a destructured binding under a comment",
			"function handleRequest(message: M): void {\n" +
				"    const {\n" +
				"        id,\n" +
				"        method,\n" +
				"        // eslint-disable-next-line nexus/consistency-no-abbreviated-identifier\n" +
				"        params,\n" +
				"    } = message;\n" +
				"}\n",
			6, 9,
		},
		{
			// A parameter's trivia reaches back to the open parenthesis on the signature line.
			"a parameter under a comment",
			"function handleRequest(\n    // eslint-disable-next-line\n    params: string,\n) {}\n",
			3, 5,
		},
		{
			// A class member, whose trivia reaches back past the comment to the previous member.
			"a class property under a comment",
			"class Thing {\n    id = 1;\n    // eslint-disable-next-line\n    paramsText = 2;\n}\n",
			4, 5,
		},
		{
			// Within one line the whitespace after `const` is the trivia, so only the column moves.
			"a declaration with no comment above it",
			"const params = 1;\n",
			1, 7,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(
				test,
				ConsistencyNoAbbreviatedIdentifier,
				"/repository/source/Thing.ts",
				testCase.sourceText,
			)
			if len(result.Diagnostics) == 0 {
				test.Fatalf("expected a finding, got none")
			}

			line, column := scanner.GetECMALineAndByteOffsetOfPosition(
				result.SourceFile,
				result.Diagnostics[0].Range.Pos(),
			)
			if line+1 != testCase.wantLine || column+1 != testCase.wantColumn {
				test.Fatalf("expected the finding at %d:%d, got %d:%d",
					testCase.wantLine, testCase.wantColumn, line+1, column+1)
			}
		})
	}
}

// JavaScript's var keyword is a word, not short for "variable", so a name holding one of
// policy/KeywordTerms.json's spellings for it reads clean (#hvyvfr5). A bare `Var`, a spelling run on
// into a longer word, and a keyword term next to another abbreviation or a bare `Var` are still
// reported, and `NoVar`
// is the control: the rule runs on this file and judges `Var`, so the silence on the rest is the
// keyword term's.
func TestConsistencyNoAbbreviatedIdentifierReadsAKeywordTermAsAWord(test *testing.T) {
	test.Parallel()

	sourceText := "export function isVarDeclaration(kind: string): boolean {\n    return kind === 'var';\n}\n" +
		"export class VarKeywordFix {}\n" +
		"export const TopLevelVarScopedDeclarations = 1;\n" +
		"export const NoVar = 1;\n" +
		"export const themeVar = 1;\n" +
		"export const VarScopedness = 1;\n" +
		"export const VarDeclarationSrc = 1;\n" +
		"export const themeVarBeforeVarKeyword = 1;\n" +
		"export const hoistedVarDeclarations = 1;\n"
	result := rule_testing.Run(test, ConsistencyNoAbbreviatedIdentifier, abbreviatedFile, sourceText)
	want := []string{
		`Identifier "NoVar" abbreviates "Var". Use "Variable" for a variable,`,
		`Identifier "themeVar" abbreviates "Var". Use "Variable" for a variable,`,
		`Identifier "VarScopedness" abbreviates "Var". Use "Variable" for a variable,`,
		`Identifier "VarDeclarationSrc" abbreviates "Src". Use "VarDeclarationSource".`,
		`Identifier "themeVarBeforeVarKeyword" abbreviates "Var". Use "Variable" for a variable,`,
	}
	if len(result.Diagnostics) != len(want) {
		test.Errorf("%d findings, want %d", len(result.Diagnostics), len(want))
	}
	for index, diagnostic := range result.Diagnostics {
		if index >= len(want) || !strings.HasPrefix(diagnostic.Message.Description, want[index]) {
			test.Errorf("finding %d is %q", index, diagnostic.Message.Description)
		}
	}
}

// TestConsistencyNoAbbreviatedIdentifierExemptsRefOnlyInsideAFunctionDestructuringIt pins where a
// binding named `ref` keeps React 19's spelling.
//
// The original exempts a binding only inside a function whose parameter destructures the `ref` key,
// at the top level of an object pattern. A binding element named `ref` anywhere else is judged:
// an array pattern, a renaming `{ name: ref }`, and a shorthand `{ ref }` destructured in a body or
// a loop head rather than a parameter. Every row was replayed through the original rule under
// typescript-eslint 8.73.0 against a real program: the reporting rows report once at the column
// named, and the clean rows are each a way of destructuring `ref` at a parameter, a method and an
// accessor included, since ESTree gives each a function for a value.
func TestConsistencyNoAbbreviatedIdentifierExemptsRefOnlyInsideAFunctionDestructuringIt(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name       string
		sourceText string
		wantColumn int
	}{
		{"an array pattern in a loop head",
			"export function list(rows) { for (const [what, repository, ref, words] of rows) { use(what, repository, ref, words); } }",
			60},
		{"a renaming pattern in a loop head",
			"export function list(rows) { for (const { name: ref } of rows) { use(ref); } }", 49},
		{"a shorthand pattern in a loop head",
			"export function list(rows) { for (const { ref } of rows) { use(ref); } }", 43},
		{"a shorthand pattern in a function body",
			"export function Child(properties) { const { ref } = properties; return ref; }", 45},
		{"a renaming parameter whose key is not ref",
			"export function Child({ name: ref }) { return ref; }", 31},
		{"a shorthand nested below the parameter's top level",
			"export function Child({ inner: { ref } }) { return ref; }", 34},

		{"control, a shorthand parameter",
			"export function Child({ ref }) { return ref; }", 0},
		{"control, a shorthand parameter with a default",
			"export function Child({ ref = null }) { return ref; }", 0},
		{"control, a defaulted parameter pattern",
			"export function Child({ ref } = {}) { return ref; }", 0},
		{"control, a ref local under a parameter renaming the ref key",
			"export function Child({ ref: forwarded }) { const ref = forwarded; return ref; }", 0},
		{"control, an array pattern inside a function destructuring ref",
			"export function Child({ ref }, rows) { return rows.map(([ref]) => ref).concat(ref); }", 0},
		{"control, a class method parameter",
			"export class Holder { take({ ref }) { return ref; } }", 0},
		{"control, an object literal method parameter",
			"export const holder = { take({ ref }) { return ref; } };", 0},
		{"control, a constructor parameter",
			"export class Holder { constructor({ ref }) { use(ref); } }", 0},
		{"control, a setter parameter",
			"export class Holder { set value({ ref }) { use(ref); } }", 0},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoAbbreviatedIdentifier, "/repository/source/Thing.ts",
				testCase.sourceText)
			if testCase.wantColumn == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "abbreviatedIdentifier")
			_, column := scanner.GetECMALineAndByteOffsetOfPosition(
				result.SourceFile,
				result.Diagnostics[0].Range.Pos(),
			)
			if column+1 != testCase.wantColumn {
				test.Errorf("expected the finding at column %d, got %d", testCase.wantColumn, column+1)
			}
		})
	}
}
