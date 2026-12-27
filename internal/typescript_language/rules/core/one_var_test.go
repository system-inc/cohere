package core

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// oneDeclarationFile is where the fixtures pretend to live.
//
// A `.ts` name, because that is what cohere lints and because the oracle replayed every case
// under the TypeScript parser with `sourceType: module` before any of this was written. Nothing
// in the corpus is JSX.
const oneDeclarationFile = "/repository/source/OneVar.ts"

// oneDeclarationCase is one row of upstream's corpus.
type oneDeclarationCase struct {
	// name is the corpus list and index the row came from, so a failure names a case findable
	// in upstream's own file rather than a number local to this table.
	name string

	// source is upstream's `code`, byte for byte.
	source string

	// options is the raw JSON of upstream's single option value, routed through the rule's own
	// exported decoder rather than built as a struct. That is what puts the union decoding, the
	// absent-versus-set distinction and the default under test; a struct built by hand reaches
	// the rule having skipped every line that could be wrong.
	options string

	// ids are the message ids upstream produced, in order.
	ids []string

	// messages are the rendered message texts upstream produced, in order.
	//
	// Six of the seven messages interpolate `{{type}}`, and a message id cannot see a rendering.
	// A rule that reports the right id having computed "var" where upstream computed "await
	// using" passes every id assertion, so the text is asserted alongside.
	messages []string
}

// oneDeclarationFixCase is one of upstream's `output` fixtures.
type oneDeclarationFixCase struct {
	name    string
	source  string
	options string
	wanted  string
}

// decodedOneDeclaration routes a row's raw option JSON through the rule's own decoder.
//
// An empty string means the config carried no options at all, which is what a bare `"error"`
// delivers, and the decoder answers with upstream's `defaultOptions: ["always"]`.
func decodedOneDeclaration(test *testing.T, raw string) OneDeclarationSettings {
	test.Helper()
	decoded, decodeOneDeclarationOptionsError := DecodeOneDeclarationOptions([]byte(raw))
	if decodeOneDeclarationOptionsError != nil {
		test.Fatalf("decoding one-var options %q: %v", raw, decodeOneDeclarationOptionsError)
	}
	return decoded
}

// oneDeclarationFiresCases are four of upstream's reporting rows, one for each message id the tests
// further on do not assert.
//
// ESLint's 296 cases for this rule are vendored whole in internal/typescript_language/registry's ESLint corpus, and
// TestCohereAgreesWithEsLintsCoreCorpus replays them with place, message id and fixed source. These
// four keep the initialized and uninitialized ids asserted in this file, and their rendered text.
var oneDeclarationFiresCases = []oneDeclarationCase{
	{
		name:     "invalid-159",
		source:   "function foo() { var foo = true, bar = false; }",
		options:  "{\"initialized\": \"never\"}",
		ids:      []string{"splitInitialized"},
		messages: []string{"Split initialized 'var' declarations into multiple statements."},
	},
	{name: "invalid-160", source: "function foo() { var foo, bar; }", options: "{\"uninitialized\": \"never\"}",
		ids:      []string{"splitUninitialized"},
		messages: []string{"Split uninitialized 'var' declarations into multiple statements."}},
	{
		name:     "invalid-161",
		source:   "function foo() { var bar, baz; var a = true; var b = false; var c, d;}",
		options:  "{\"uninitialized\": \"always\", \"initialized\": \"never\"}",
		ids:      []string{"combineUninitialized"},
		messages: []string{"Combine this with the previous 'var' statement with uninitialized variables."},
	},
	{
		name:     "invalid-162",
		source:   "function foo() { var bar = true, baz = false; var a; var b; var c = true, d = false; }",
		options:  "{\"uninitialized\": \"never\", \"initialized\": \"always\"}",
		ids:      []string{"combineInitialized"},
		messages: []string{"Combine this with the previous 'var' statement with initialized variables."},
	},
}

func TestOneDeclarationFires(test *testing.T) {
	test.Parallel()
	for _, testCase := range oneDeclarationFiresCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, OneDeclaration, oneDeclarationFile, testCase.source,
				decodedOneDeclaration(test, testCase.options))
			rule_testing.ExpectFindings(test, result, testCase.ids...)
		})
	}
}

// TestOneDeclarationRendersTheTypeUpstreamRenders asserts the message text, not only the id.
//
// Six of the seven messages interpolate `{{type}}`, whose value is the declaration spelling --
// and `await using` is the one most likely to be computed wrongly, because the flag named for it
// is a composite that is also true for every plain `const`. A rule that classified every `const`
// as `await using` would report the right id with the wrong word and pass TestOneDeclarationFires
// completely.
//
// The comparison is on the rendered prefix rather than the whole Description, because this tree's
// messages carry an explanation upstream does not have. That is a weaker predicate than the whole
// string, so the prefix asserted is the entire sentence upstream renders, up to and including its
// terminating period.
func TestOneDeclarationRendersTheTypeUpstreamRenders(test *testing.T) {
	test.Parallel()
	for _, testCase := range oneDeclarationFiresCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, OneDeclaration, oneDeclarationFile, testCase.source,
				decodedOneDeclaration(test, testCase.options))
			if len(result.Diagnostics) != len(testCase.messages) {
				test.Fatalf("got %d findings, want %d", len(result.Diagnostics), len(testCase.messages))
			}
			for index, diagnostic := range result.Diagnostics {
				wanted := testCase.messages[index]
				if !strings.HasPrefix(diagnostic.Message.Description, wanted) {
					test.Errorf("finding %d rendered:\n  %q\nwant it to begin with upstream's:\n  %q",
						index, diagnostic.Message.Description, wanted)
				}
			}
		})
	}
}

// oneDeclarationRepairCases are the rows whose `output` upstream pins to a rewritten string.
//
// `output` is the specification for the repair, and it is the only coverage a fixer has: a fixer
// that reports in the right place and rewrites wrongly is indistinguishable, at the message-id
// layer, from a correct one.
//
// The corpus compares upstream's `output` for every other row. These seven are the exported splits
// under "never", which it lists as known `span` gaps because cohere's span includes `export`, and a
// span verdict stops before the fix is compared, so their repair is asserted here.
//
// These assert a single fix pass, which is what upstream's RuleTester records.
var oneDeclarationRepairCases = []oneDeclarationFixCase{
	{name: "invalid-256", source: "export const foo=1, bar=2;", options: "\"never\"",
		wanted: "export const foo=1; export const bar=2;"},
	{name: "invalid-258", source: "export const foo=1,\n bar=2;", options: "\"never\"",
		wanted: "export const foo=1;\n export const bar=2;"},
	{name: "invalid-259", source: "export const foo=1\n, bar=2;", options: "\"never\"",
		wanted: "export const foo=1\n; export const bar=2;"},
	{name: "invalid-260", source: "export const foo= a, bar=2;", options: "\"never\"",
		wanted: "export const foo= a; export const bar=2;"},
	{name: "invalid-261", source: "export const foo=() => a, bar=2;", options: "\"never\"",
		wanted: "export const foo=() => a; export const bar=2;"},
	{name: "invalid-262", source: "export const foo= a, bar=2, bar2=2;", options: "\"never\"",
		wanted: "export const foo= a; export const bar=2; export const bar2=2;"},
	{name: "invalid-263", source: "export const foo = 1,bar = 2;", options: "\"never\"",
		wanted: "export const foo = 1; export const bar = 2;"},
}

func TestOneDeclarationRepairsWhatUpstreamRepairs(test *testing.T) {
	test.Parallel()
	for _, testCase := range oneDeclarationRepairCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, OneDeclaration, oneDeclarationFile, testCase.source,
				decodedOneDeclaration(test, testCase.options))
			rule_testing.ExpectFixedSource(test, result, testCase.wanted)
		})
	}
}

// oneDeclarationTypeScriptGapCases are shapes upstream's corpus cannot contain, measured against the
// installed rule rather than reasoned about.
//
// Upstream's corpus is JavaScript of an era before class methods were common, and it writes zero
// class methods, constructors, getters or setters -- every "method-like" case in it is a static
// block. ESTree wraps a method body in a FunctionExpression, so upstream's single listener covers
// all of them; our parser has no wrapper, so each member kind is a function scope only because
// this rule names it. Deleting those four names is a mutation the whole 296-case corpus does not
// notice, which is what these rows exist to fix.
//
// The namespace rows are the other half of the same gap and fall the other way: two sibling
// namespaces are not separate `var` scopes upstream, because a namespace body is not a function
// scope. So `ModuleBlock` is a statement list here and deliberately not a function scope.
//
// Every verdict below was produced by driving ESLint 10.10.0's own one-var over the source with
// the TypeScript parser, alongside controls that fire and controls that stay clean.
var oneDeclarationTypeScriptGapCases = []oneDeclarationCase{
	// Each member kind is its own `var` scope, so the second declaration is not a duplicate.
	{name: "gap-method-pair", source: "class C { a() { var x; } b() { var y; } }", options: "\"always\""},
	{name: "gap-ctor-pair", source: "class C { constructor() { var x; } m() { var y; } }", options: "\"always\""},
	{
		name:    "gap-getter-pair",
		source:  "class C { get a() { var x; return 1; } get b() { var y; return 2; } }",
		options: "\"always\"",
	},
	{name: "gap-setter-pair", source: "class C { set a(v) { var x; } set b(v) { var y; } }", options: "\"always\""},
	{name: "gap-object-method-pair", source: "var o = { a() { var x; }, b() { var y; } };", options: "\"always\""},
	{name: "gap-method-let-pair", source: "class C { a() { let x; } b() { let y; } }", options: "\"always\""},
}

// oneDeclarationTypeScriptGapFiringCases are the same gap from the reporting side.
//
// A clean row alone cannot tell a working scope from a rule that reports nothing at all, so each
// shape above has a partner here that must fire.
var oneDeclarationTypeScriptGapFiringCases = []oneDeclarationCase{
	{name: "gap-method-inner", source: "class C { a() { var x; var y; } }", options: "\"always\"",
		ids:      []string{"combine"},
		messages: []string{"Combine this with the previous 'var' statement."}},
	{name: "gap-method-inner-let", source: "class C { a() { let x; let y; } }", options: "\"always\"",
		ids:      []string{"combine"},
		messages: []string{"Combine this with the previous 'let' statement."}},
	{name: "gap-method-consecutive", source: "class C { a() { var x; var y; } }", options: "\"consecutive\"",
		ids:      []string{"combine"},
		messages: []string{"Combine this with the previous 'var' statement."}},
	{name: "gap-method-never", source: "class C { a() { var x, y; } }", options: "\"never\"",
		ids:      []string{"split"},
		messages: []string{"Split 'var' declarations into multiple statements."}},
	// A namespace body is a statement list but not a function scope, so these do report.
	{name: "gap-namespace-pair", source: "namespace N { const a = 1; } namespace M { const b = 2; }",
		options: "\"always\"", ids: []string{"combine"},
		messages: []string{"Combine this with the previous 'const' statement."}},
	{name: "gap-namespace-inner", source: "namespace N { const a = 1; const b = 2; }",
		options: "\"always\"", ids: []string{"combine"},
		messages: []string{"Combine this with the previous 'const' statement."}},
}

func TestOneDeclarationStaysSilentOnTypeScriptShapesUpstreamCannotWrite(test *testing.T) {
	test.Parallel()
	for _, testCase := range oneDeclarationTypeScriptGapCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, OneDeclaration, oneDeclarationFile, testCase.source,
				decodedOneDeclaration(test, testCase.options))
			rule_testing.ExpectClean(test, result)
		})
	}
}

func TestOneDeclarationFiresOnTypeScriptShapesUpstreamCannotWrite(test *testing.T) {
	test.Parallel()
	for _, testCase := range oneDeclarationTypeScriptGapFiringCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, OneDeclaration, oneDeclarationFile, testCase.source,
				decodedOneDeclaration(test, testCase.options))
			rule_testing.ExpectFindings(test, result, testCase.ids...)
			if len(result.Diagnostics) == len(testCase.messages) {
				for index, diagnostic := range result.Diagnostics {
					if !strings.HasPrefix(diagnostic.Message.Description, testCase.messages[index]) {
						test.Errorf("finding %d rendered:\n  %q\nwant it to begin with:\n  %q",
							index, diagnostic.Message.Description, testCase.messages[index])
					}
				}
			}
		})
	}
}

// TestOneDeclarationSkipsDeclarationKindsTheConfigurationDidNotName pins the unconfigured-kind contract.
//
// Upstream's `if (!options[key]) return;` is what makes `{ "var": "never" }` govern `var` alone
// and leave `let` and `const` untouched. That guard is redundant in this port today, because every
// read of a group goes through `modeIs` and nil answers false there -- so a mutation removing the
// guard survives the whole 296-case corpus.
//
// The behaviour is still a contract, and this test asserts it where the guard cannot be seen: a
// change to `modeIs` that made nil compare equal would break these rows immediately, which is
// exactly the failure the guard exists to prevent.
func TestOneDeclarationSkipsDeclarationKindsTheConfigurationDidNotName(test *testing.T) {
	test.Parallel()
	cases := []oneDeclarationCase{
		// `never` on var alone: the let list has two declarators and must stay clean.
		{name: "var-never-leaves-let", source: "let foo = true, bar = false;", options: "{\"var\":\"never\"}"},
		// `never` on const alone: same shape, different unnamed kind.
		{name: "const-never-leaves-let", source: "let foo = true, bar = false;", options: "{\"const\":\"never\"}"},
		// `always` on var alone: two separate const statements must stay clean.
		{name: "var-always-leaves-const", source: "const a = 1; const b = 2;", options: "{\"var\":\"always\"}"},
		// And the using pair, which upstream added last and which no other test here reaches.
		{name: "var-never-leaves-using", source: "using a = f(), b = g();", options: "{\"var\":\"never\"}"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, OneDeclaration, oneDeclarationFile, testCase.source,
				decodedOneDeclaration(test, testCase.options))
			rule_testing.ExpectClean(test, result)
		})
	}

	// A control, so the four clean rows above cannot pass by the rule being silent everywhere.
	test.Run("control-the-named-kind-does-report", func(test *testing.T) {
		test.Parallel()
		result := rule_testing.RunWithOptions(test, OneDeclaration, oneDeclarationFile,
			"var foo = true, bar = false;", decodedOneDeclaration(test, "{\"var\":\"never\"}"))
		rule_testing.ExpectFindings(test, result, "split")
	})
}

// oneDeclarationExportCase is one exported-declaration row.
type oneDeclarationExportCase struct {
	name     string
	source   string
	options  string
	findings int
	// fixes is how many repairs upstream proposes. Zero means upstream reports and declines,
	// which for these rows is the whole point.
	fixes int
}

// TestOneDeclarationDeclinesToRepairExportedDeclarations pins a divergence the corpus cannot reach.
//
// Upstream reaches an exported declaration's siblings through `declaration.parent.parent.body`,
// and for an export `declaration.parent` is the ExportNamedDeclaration, which carries no `body`
// array. So the consecutive check sees index 0 and the join fixer sees an empty list: upstream
// neither reports a consecutive finding on an exported declaration nor repairs a combine on one,
// and an exported previous sibling fails `previousNode.kind === type` because a wrapper node has
// no `kind`.
//
// Our parser has no wrapper. The exported statement sits directly in the enclosing statement list
// with real siblings and a real index, so without the collapse this rule reported where upstream
// is silent and repaired where upstream declines. Measured before the fix, the repair produced
//
//	export const a = 1; export const b = 2;   ->   export const a = 1; export,  b = 2;
//
// which is not valid syntax, and
//
//	export const a = 1; const b = 2;          ->   export const a = 1,  b = 2;
//
// which parses and moves a binding into the module's public surface.
//
// Every expectation below was produced by driving ESLint 10.10.0's own one-var, applying its
// fixes in a single pass exactly as RuleTester records `output`. The corpus is blind to all of it:
// all seven of its exported cases are under "never", which reaches the split fixer and never the
// join.
func TestOneDeclarationDeclinesToRepairExportedDeclarations(test *testing.T) {
	test.Parallel()
	cases := []oneDeclarationExportCase{
		{name: "export-join", source: "export const a = 1; export const b = 2;",
			options: "\"always\"", findings: 1, fixes: 0},
		{name: "export-join-consecutive", source: "export const a = 1; export const b = 2;",
			options: "\"consecutive\"", findings: 0, fixes: 0},
		{name: "export-then-plain", source: "export const a = 1; const b = 2;",
			options: "\"always\"", findings: 1, fixes: 0},
		{name: "plain-then-export", source: "const a = 1; export const b = 2;",
			options: "\"always\"", findings: 1, fixes: 0},
		// Controls, so the zero-fix rows above cannot pass by the fixer being dead everywhere.
		{name: "control-plain-join-repairs", source: "const a = 1; const b = 2;",
			options: "\"always\"", findings: 1, fixes: 2},
		{name: "control-different-kind-repairs", source: "let a = 1; const b = 2; const c = 3;",
			options: "\"always\"", findings: 1, fixes: 2},
		// A non-declaration previous sibling also declines, which is the same mechanism reached
		// through `previousNode.type !== "VariableDeclaration"` rather than through the wrapper.
		{name: "previous-not-a-declaration", source: "const a = 1; foo(); const b = 2;",
			options: "\"always\"", findings: 1, fixes: 0},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, OneDeclaration, oneDeclarationFile, testCase.source,
				decodedOneDeclaration(test, testCase.options))
			if len(result.Diagnostics) != testCase.findings {
				test.Fatalf("got %d findings, want %d", len(result.Diagnostics), testCase.findings)
			}
			proposed := 0
			for _, diagnostic := range result.Diagnostics {
				proposed += len(diagnostic.Fixes)
			}
			if proposed != testCase.fixes {
				test.Errorf("proposed %d fix(es), want %d", proposed, testCase.fixes)
			}
		})
	}
}

// TestOneDeclarationSplitStillRepairsExports is the other half, and it is why the collapse above is scoped
// to the join rather than applied to exports generally.
//
// Upstream's split fixer reads `declaration.parent.type === "ExportNamedDeclaration"` to decide
// whether to write an `export ` prefix, so it very much does repair an exported declaration under
// "never". Seven corpus cases pin it. A collapse that turned off every repair for exports would
// pass every join test above and break all seven.
func TestOneDeclarationSplitStillRepairsExports(test *testing.T) {
	test.Parallel()
	result := rule_testing.RunWithOptions(test, OneDeclaration, oneDeclarationFile,
		"export const foo=1, bar=2;", decodedOneDeclaration(test, "\"never\""))
	rule_testing.ExpectFindings(test, result, "split")
	rule_testing.ExpectFixedSource(test, result, "export const foo=1; export const bar=2;")
}

// TestOneDeclarationCarriesDeclareThroughTheSplit pins the `declare` modifier on every statement a split
// creates.
//
// Both rows were broken, and both the same way upstream's installed build is broken: the split
// repeated `export` and dropped `declare`, so `declare let a: number, b: number;` became
// `declare let a: number; let b: number;`, a binding that now exists at runtime, and the exported
// const form became `export const b: number;`, which does not compile. The third row is the
// control that the plain split is untouched.
func TestOneDeclarationCarriesDeclareThroughTheSplit(test *testing.T) {
	test.Parallel()
	for _, testCase := range []oneDeclarationFixCase{
		{name: "declare", source: "declare let a: number, b: number;",
			options: "\"never\"", wanted: "declare let a: number; declare let b: number;"},
		{name: "export-declare", source: "export declare const a: number, b: number;",
			options: "\"never\"", wanted: "export declare const a: number; export declare const b: number;"},
		{name: "control-plain", source: "let a: number, b: number;",
			options: "\"never\"", wanted: "let a: number; let b: number;"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, OneDeclaration, oneDeclarationFile, testCase.source,
				decodedOneDeclaration(test, testCase.options))
			rule_testing.ExpectFindings(test, result, "split")
			rule_testing.ExpectFixedSource(test, result, testCase.wanted)
		})
	}
}

// TestOneDeclarationDeclinesToJoinAmbientDeclarations pins the join's decline on `declare`.
//
// The join turned `declare let a: number; declare let b: number;` into `declare let a: number;
// declare,  b: number;`, because the token before the second keyword is that statement's own
// `declare`, not the first statement's semicolon. It is still reported; it is no longer repaired.
// A mixed pair declines too, since joining an ambient binding into a real one changes whether it
// exists at runtime. The control shows the join is otherwise alive.
func TestOneDeclarationDeclinesToJoinAmbientDeclarations(test *testing.T) {
	test.Parallel()
	cases := []oneDeclarationExportCase{
		{name: "both-ambient", source: "declare let a: number;\ndeclare let b: number;",
			options: "\"always\"", findings: 1, fixes: 0},
		{name: "ambient-then-plain", source: "declare let a: number;\nlet b: number;",
			options: "\"always\"", findings: 1, fixes: 0},
		{name: "plain-then-ambient", source: "let a: number;\ndeclare let b: number;",
			options: "\"always\"", findings: 1, fixes: 0},
		{name: "control-plain-join-repairs", source: "let a: number;\nlet b: number;",
			options: "\"always\"", findings: 1, fixes: 2},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, OneDeclaration, oneDeclarationFile, testCase.source,
				decodedOneDeclaration(test, testCase.options))
			if len(result.Diagnostics) != testCase.findings {
				test.Fatalf("got %d findings, want %d", len(result.Diagnostics), testCase.findings)
			}
			proposed := 0
			for _, diagnostic := range result.Diagnostics {
				proposed += len(diagnostic.Fixes)
			}
			if proposed != testCase.fixes {
				test.Errorf("proposed %d fix(es), want %d", proposed, testCase.fixes)
			}
		})
	}
}

// TestOneDeclarationJoinDeclinesAgainstADifferentKindPredecessor pins the fixer's own same-kind check.
//
// The check appears twice in upstream: once in the consecutive arm, which tests
// `previousNode.kind === type` before reporting, and once inside `joinDeclarationsFixer`, which
// tests it again before yielding anything. The second looks redundant beside the first and is not,
// because the `always` arm calls the same fixer without any such test -- it reports on what the
// enclosing scope has accumulated, which need not be the immediately preceding statement.
//
// The isolating shape is a reporting statement whose predecessor is a different declaration kind:
//
//	function f() { var a = 1; let b = 2; var c = 3; }
//
// The third statement reports a combine, because the function scope already holds a `var`. Its
// immediate predecessor is a `let`, so upstream's fixer declines and records `output: null`.
// Measured against ESLint 10.10.0 alongside three controls that do repair.
//
// A mutation dropping the fixer's own check survives the entire 296-case corpus, because no corpus
// case puts a different-kind statement between two same-kind ones under `always`.
func TestOneDeclarationJoinDeclinesAgainstADifferentKindPredecessor(test *testing.T) {
	test.Parallel()

	test.Run("declines", func(test *testing.T) {
		test.Parallel()
		result := rule_testing.RunWithOptions(test, OneDeclaration, oneDeclarationFile,
			"function f() { var a = 1; let b = 2; var c = 3; }", decodedOneDeclaration(test, "\"always\""))
		rule_testing.ExpectFindings(test, result, "combine")
		for _, diagnostic := range result.Diagnostics {
			if len(diagnostic.Fixes) != 0 {
				test.Errorf("proposed %d fix(es); upstream declines when the predecessor is another kind",
					len(diagnostic.Fixes))
			}
		}
	})

	// Controls, so the decline above cannot pass by the join fixer being dead. Each has a
	// same-kind predecessor and must repair.
	for _, control := range []oneDeclarationFixCase{
		{name: "control-let-then-var", source: "function f() { let a = 1; var b = 2; var c = 3; }",
			options: "\"always\"", wanted: "function f() { let a = 1; var b = 2,  c = 3; }"},
		{name: "control-const-then-let", source: "function f() { const a = 1; let b; let c; }",
			options: "\"always\"", wanted: "function f() { const a = 1; let b,  c; }"},
		{name: "control-same-kind", source: "function f() { var a = 1; var b = 2; }",
			options: "\"always\"", wanted: "function f() { var a = 1,  b = 2; }"},
	} {
		test.Run(control.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, OneDeclaration, oneDeclarationFile, control.source,
				decodedOneDeclaration(test, control.options))
			rule_testing.ExpectFixedSource(test, result, control.wanted)
		})
	}
}

// TestOneDeclarationRequireIsASpellingNotAResolution pins what `isRequire` actually asks.
//
// Upstream reads `decl.init.callee.name === "require"`, which is a name test on the callee rather
// than a resolution. Two consequences follow, and no corpus case can see either, because all ten
// of its `separateRequires` cases call `require` and nothing else:
//
//   - any other call is not a require, so a mixed list containing one is ordinary;
//   - a locally declared function named `require` still counts, because nothing resolves it.
//
// The callee-kind guard is the other half. `callee.name` is `undefined` for a member access, and
// `undefined === "require"` is false, so `a.require('foo')` is not a require either. Reproducing
// that without dereferencing something that has no name is why the port tests the callee's kind
// before its text.
//
// A mutation making `isRequire` answer true for every call survives the whole corpus. These rows
// are what kill it.
func TestOneDeclarationRequireIsASpellingNotAResolution(test *testing.T) {
	test.Parallel()
	separateRequires := "{\"separateRequires\":true,\"var\":\"always\"}"
	cases := []oneDeclarationCase{
		{name: "require-mixed", source: "var foo = require('foo'), bar;",
			options: separateRequires, ids: []string{"splitRequires"}},
		{name: "other-call-mixed", source: "var foo = notRequire('foo'), bar;",
			options: separateRequires, ids: nil},
		{name: "member-call-mixed", source: "var foo = a.require('foo'), bar;",
			options: separateRequires, ids: nil},
		{name: "local-require-still-counts",
			source:  "function require(x) { return x; } var foo = require('foo'), bar;",
			options: separateRequires, ids: []string{"splitRequires"}},
		{name: "both-requires", source: "var foo = require('foo'), bar = require('bar');",
			options: separateRequires, ids: nil},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, OneDeclaration, oneDeclarationFile, testCase.source,
				decodedOneDeclaration(test, testCase.options))
			if len(testCase.ids) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.ids...)
		})
	}
}

// TestOneDeclarationConsecutiveNeedsUpstreamsParentBody pins where the sibling index exists.
//
// Upstream's consecutive arm reads `(parent.body && parent.body.length > 0 &&
// parent.body.indexOf(node)) || 0`, so it fires only where the container has a `body` array. An
// ESTree SwitchCase keeps its statements in `.consequent`, so `parent.body` is undefined and the
// consecutive arm never fires inside a switch clause -- while `always` and `never`, which read the
// scope stack rather than the index, still do.
//
// Our parser calls a switch clause a statement list, because it is one, so this rule reported
// `combine` there until the divergence was measured. The corpus writes three switch cases and none
// under `consecutive`, so nothing in it could see the false positive.
//
// A TypeScript namespace body falls the other way: upstream's TSModuleBlock does carry `body`, so
// the consecutive arm does fire there. Both directions are pinned, because a fix that turned the
// arm off for every unusual container would pass the switch rows and break the namespace ones.
//
// Every expectation measured against ESLint 10.10.0.
func TestOneDeclarationConsecutiveNeedsUpstreamsParentBody(test *testing.T) {
	test.Parallel()
	silent := []oneDeclarationCase{
		{name: "case-consecutive", source: "switch (x) { case 1: let a = 1; let b = 2; }",
			options: "\"consecutive\""},
		{name: "default-consecutive", source: "switch (x) { default: let a = 1; let b = 2; }",
			options: "\"consecutive\""},
		{name: "case-nonconsecutive", source: "switch (x) { case 1: let a = 1; foo(); let b = 2; }",
			options: "\"consecutive\""},
		{name: "namespace-nonconsecutive", source: "namespace N { const a = 1; foo(); const b = 2; }",
			options: "\"consecutive\""},
	}
	for _, testCase := range silent {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, OneDeclaration, oneDeclarationFile, testCase.source,
				decodedOneDeclaration(test, testCase.options))
			rule_testing.ExpectClean(test, result)
		})
	}

	firing := []oneDeclarationCase{
		// A namespace body does carry `body` upstream, so consecutive fires there.
		{name: "namespace-consecutive", source: "namespace N { const a = 1; const b = 2; }",
			options: "\"consecutive\"", ids: []string{"combine"}},
		// The same switch clause still reports under the two arms that do not read the index,
		// which is what separates "this container has no sibling list" from "the rule went quiet".
		{name: "case-always", source: "switch (x) { case 1: let a = 1; let b = 2; }",
			options: "\"always\"", ids: []string{"combine"}},
		{name: "case-never", source: "switch (x) { case 1: let a = 1, b = 2; }",
			options: "\"never\"", ids: []string{"split"}},
		// And the block control, so the silent rows cannot pass by consecutive being dead.
		{name: "control-block-consecutive", source: "function f() { let a = 1; let b = 2; }",
			options: "\"consecutive\"", ids: []string{"combine"}},
	}
	for _, testCase := range firing {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, OneDeclaration, oneDeclarationFile, testCase.source,
				decodedOneDeclaration(test, testCase.options))
			rule_testing.ExpectFindings(test, result, testCase.ids...)
		})
	}
}
