package typescript

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/lint/checking"
	"github.com/system-inc/cohere/internal/lint/rule"
	"github.com/system-inc/cohere/internal/lint/testing"
)

// noFloatingPromisesFile is the fixture name every case in these tests runs under.
//
// A TypeScript extension rather than `.js`, because the corpus is full of `declare`, type
// annotations, generics and `import type`, all of which would be parse errors under a JavaScript
// name rather than rule inputs.
const noFloatingPromisesFile = "noFloatingPromises.ts"

// runNoFloatingPromises routes every case through the typed harness, and through the options path
// even when the case configures nothing.
//
// A case with no options passes the zero Given rather than a zero struct, which is what a rule
// configured as bare `"error"` is actually handed in production. That is the shape the standing
// warning names: `options.Read()` on it yields the zero value, and this rule's zero value is three nil
// pointers that the body would dereference. The `!ok` arm plus the three nil-defaulting
// assignments are what keep that from panicking, and routing the sixty-one unconfigured invalid
// cases through here is what puts that arm under test rather than leaving it to a mutation sweep.
//
// # Why the filename is a parameter of this rule rather than a constant
//
// A `TypeOrValueSpecifier` with `From: file` and a `Path` matches by comparing the declaring
// file's absolute name against that path resolved from the program's current directory, in
// `typecheck`'s `typeDeclaredInFile`. Upstream's own runner writes every fixture as `file.ts` under
// `tests/fixtures`, so a `Path: "file.ts"` case is only clean because of what upstream named the
// file, and one upstream case relies on exactly that while three others rely on the same
// comparison failing for `tests/fixtures/file.ts`.
//
// Dropped in under one constant filename, upstream valid case 57 reports, and it would have sat
// in the clean list asserting the opposite of upstream while looking like a rule defect. Measured
// on the one input, holding source and options fixed and varying only the name:
//
//	noFloatingPromises.ts     REPORTS floatingVoid    the path does not match
//	file.ts                   SILENT                  the path matches
//	tests/fixtures/file.ts    REPORTS floatingVoid    the path does not match
//
// The last row is the control, and it is the same verdict upstream's invalid cases 83 through 85
// assert with that exact path, which is why this is a harness-naming artifact rather than a
// divergence. Cases naming a path therefore run under it.
func runNoFloatingPromises(
	test *testing.T,
	sourceText string,
	options rule.Given[NoFloatingPromisesOptions],
) rule_testing.Result {
	test.Helper()
	fileName := noFloatingPromisesFile
	if settings, configured := options.Read(); configured {
		for _, specifier := range settings.AllowForKnownSafeCalls {
			if specifier.Path != "" {
				fileName = specifier.Path
			}
		}
	}
	return rule_testing.RunTypedGiven(test, NoFloatingPromises, fileName, sourceText, options)
}

// TestNoFloatingPromisesMeasuredParentheses pins the paren axis, which the imported corpus writes
// nowhere and which falls three different ways in this one rule.
//
// The listener runs `ast.SkipParentheses` over the statement's expression, so parens around the
// whole expression are transparent. They are not skipped again once the descent has started, so a
// parenthesized callee is opaque: `ast.IsAccessExpression(callee)` declines and the `.catch` /
// `.then` / `.finally` handling never runs. Measured, holding everything else fixed:
//
//	(p.catch(() => {}));       SILENT    parens around the statement expression, skipped
//	(p).catch(() => {});       SILENT    parens around the RECEIVER, the checker sees through
//	(p.catch)(() => {});       REPORTS   parens around the CALLEE, the access test declines
//
// The first of those is the case that separates the skip from its absence. Dropping the skip leaves
// `(p.catch(() => {}))` reporting, and every one of the 169 imported cases stays green, because
// none of them writes a parenthesis. It was measured against both references before being written
// here: `@typescript-eslint` is silent on it too, so this is shared behavior rather than a choice.
//
// The third row is a real divergence and it is recorded in the rule's doc comment: `@typescript-
// eslint` is silent on `(p.catch)(() => {})` because ESTree has no parenthesized-expression node,
// and tsgolint reports because typescript-go keeps one. tsgolint wins, so the report is deliberate.
func TestNoFloatingPromisesMeasuredParentheses(test *testing.T) {
	test.Parallel()

	prelude := "declare const p: Promise<number>;\n"
	cases := []struct {
		name    string
		body    string
		wantIds []string
	}{
		{"parens around a handled call are transparent", "(p.catch(() => {}));", nil},
		{"parens around a handled two-argument then are transparent", "(p.then(() => {}, () => {}));", nil},
		{"doubled parens around a handled call are transparent", "((p.catch(() => {})));", nil},
		{"parens around the receiver stay handled", "(p).catch(() => {});", nil},
		{"parens around a bare promise still report", "(p);", []string{"floatingVoid"}},
		{"parens around the callee make the handler invisible", "(p.catch)(() => {});", []string{"floatingVoid"}},
		{
			"parens around a then callee make the handler invisible",
			"(p.then)(() => {}, () => {});",
			[]string{"floatingVoid"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runNoFloatingPromises(test, prelude+"async function wrapper() {\n  "+testCase.body+"\n}\n",
				rule.Given[NoFloatingPromisesOptions]{})
			if testCase.wantIds == nil {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// TestNoFloatingPromisesReportsOncePerStatement pins that an array of floating promises is one
// finding against the whole statement rather than one per element.
//
// The anchor is `KindExpressionStatement`, so per-element reporting is not a close call the corpus
// happens not to cover, it is structurally impossible. The corpus's array cases are all single
// statements, so nothing in it separates "reports once because it groups" from "reports once
// because there is one statement". A triple does, and every position is read rather than the count
// alone.
func TestNoFloatingPromisesReportsOncePerStatement(test *testing.T) {
	test.Parallel()

	triple := "declare const a: Promise<number>;\ndeclare const b: Promise<number>;\ndeclare const c: Promise<number>;\n"

	grouped := runNoFloatingPromises(test, triple+"[a, b, c];\n", rule.Given[NoFloatingPromisesOptions]{})
	rule_testing.ExpectFindings(test, grouped, "floatingPromiseArrayVoid")
	if got := len(grouped.Diagnostics[0].Suggestions); got != 0 {
		test.Errorf("the promise-array finding offers %d suggestions, want none", got)
	}
	if got := sourceOf(test, triple+"[a, b, c];\n", grouped, 0); got != "[a, b, c];" {
		test.Errorf("the promise-array finding points at %q, want the whole statement", got)
	}

	separate := runNoFloatingPromises(test, triple+"a;\nb;\nc;\n", rule.Given[NoFloatingPromisesOptions]{})
	rule_testing.ExpectFindings(test, separate, "floatingVoid", "floatingVoid", "floatingVoid")
	for index, want := range []string{"a;", "b;", "c;"} {
		if got := sourceOf(test, triple+"a;\nb;\nc;\n", separate, index); got != want {
			test.Errorf("finding %d points at %q, want %q", index, got, want)
		}
	}

	// Promise.all of a triple is one floating call, not a promise array: the argument is handled by
	// Promise.all and the call's own result is what floats.
	aggregated := runNoFloatingPromises(
		test,
		"Promise.all([Promise.resolve(1), Promise.resolve(2), Promise.resolve(3)]);\n",
		rule.Given[NoFloatingPromisesOptions]{},
	)
	rule_testing.ExpectFindings(test, aggregated, "floatingVoid")
}

// sourceOf slices the trimmed source with a finding's own range, which is the only assertion that
// can see where a finding points.
func sourceOf(test *testing.T, sourceText string, result rule_testing.Result, index int) string {
	test.Helper()
	trimmed := strings.TrimSpace(sourceText)
	diagnostic := result.Diagnostics[index]
	start, end := diagnostic.Range.Pos(), diagnostic.Range.End()
	if start < 0 || end > len(trimmed) || start > end {
		test.Fatalf("finding %d has range [%d,%d) over %d bytes", index, start, end, len(trimmed))
	}
	return trimmed[start:end]
}

// TestNoFloatingPromisesMessagesReadAsUpstreamWrote asserts the rendered text of all eight
// messages against literals typed here rather than against the rule's own constants.
//
// Comparing a finding to the constant it was built from is equality that moves under mutation:
// both sides change together and the assertion stays green. These strings are typed from
// upstream's source instead, so a reworded message fails.
func TestNoFloatingPromisesMessagesReadAsUpstreamWrote(test *testing.T) {
	test.Parallel()

	wantById := map[string]string{
		"floating":                            "Promises must be awaited, end with a call to .catch, or end with a call to .then with a rejection handler.",
		"floatingVoid":                        "Promises must be awaited, end with a call to .catch, end with a call to .then with a rejection handler or be explicitly marked as ignored with the `void` operator.",
		"floatingUselessRejectionHandler":     "Promises must be awaited, end with a call to .catch, or end with a call to .then with a rejection handler. A rejection handler that is not a function will be ignored.",
		"floatingUselessRejectionHandlerVoid": "Promises must be awaited, end with a call to .catch, end with a call to .then with a rejection handler or be explicitly marked as ignored with the `void` operator. A rejection handler that is not a function will be ignored.",
		"floatingPromiseArray":                "An array of Promises may be unintentional. Consider handling the promises' fulfillment or rejection with Promise.all or similar.",
		"floatingPromiseArrayVoid":            "An array of Promises may be unintentional. Consider handling the promises' fulfillment or rejection with Promise.all or similar, or explicitly marking the expression as ignored with the `void` operator.",
		"floatingFixAwait":                    "Add await operator.",
		"floatingFixVoid":                     "Add void operator to ignore.",
	}
	got := []rule.Message{
		buildFloatingMessage(),
		buildFloatingVoidMessage(),
		buildFloatingUselessRejectionHandlerMessage(),
		buildFloatingUselessRejectionHandlerVoidMessage(),
		buildFloatingPromiseArrayMessage(),
		buildFloatingPromiseArrayVoidMessage(),
		buildFloatingFixAwaitMessage(),
		buildFloatingFixVoidMessage(),
	}
	if len(got) != len(wantById) {
		test.Fatalf("the rule builds %d messages, want %d", len(got), len(wantById))
	}
	for _, message := range got {
		want, ok := wantById[message.Id]
		if !ok {
			test.Errorf("the rule reports an id upstream does not have: %q", message.Id)
			continue
		}
		if message.Description != want {
			test.Errorf("message %q reads\n%q\nwant\n%q", message.Id, message.Description, want)
		}
	}
}

// TestNoFloatingPromisesRequiresTheTypedHarness pins the checker declaration and the nil guard
// together, so a later revert fails loudly rather than going green.
//
// This rule is the silent kind rather than the panicking kind. Every type question it asks routes
// through `ctx.TypeChecker`, and on this shim `GetTypeAtLocation` returns nil rather than crashing,
// so a rule whose guard was dropped would not blow up: `isPromiseLike` would answer false for
// everything and the whole corpus would go quiet. Ninety-seven reporting fixtures would fail in a
// way that reads like a rule defect, and seventy-two clean ones would pass vacuously. The count
// below is what makes the difference visible.
//
// The guard could not be written while this rule lived behind the tsgolint adapter, because the
// adapter set NeedsTypeChecker on everything it wrapped and the listener was upstream's. Absorbing
// the rule made the nil case reachable and made the listener ours, so the guard is written here.
func TestNoFloatingPromisesRequiresTheTypedHarness(test *testing.T) {
	test.Parallel()

	if !NoFloatingPromises.NeedsTypeChecker {
		test.Fatal(
			"the rule stopped declaring NeedsTypeChecker, so every typed fixture would run against a nil checker",
		)
	}
	if NoFloatingPromises.ProgramReads&rule.ReadsDefaultLibrary == 0 {
		test.Fatal(
			"the rule stopped declaring ReadsDefaultLibrary, and IsPromiseLike asks whether a declaration is the default library's",
		)
	}

	source := "declare const p: Promise<number>;\np;\n"
	typed := runNoFloatingPromises(test, source, rule.Given[NoFloatingPromisesOptions]{})
	rule_testing.ExpectFindings(test, typed, "floatingVoid")

	untyped := rule_testing.Run(test, NoFloatingPromises, noFloatingPromisesFile, source)
	rule_testing.ExpectClean(test, untyped)
}

// TestNoFloatingPromisesThenableNeedsTwoFunctionParameters pins upstream's deliberate narrowing of
// the thenable test, which the imported corpus does not separate from a plain "has a then".
//
// Upstream's own comment says it: this is `tsutils.isThenable()` modified "to only consider
// thenables which can be rejected/caught via a second parameter". A `then` taking one function is
// not something this rule can tell you to handle, because there is nowhere to put the rejection
// handler, so it is left alone. Both parameters must be callable; a second parameter that is not a
// function does not count either.
//
// Loosening the requirement to one parameter leaves every one of the 169 imported cases green,
// because the corpus's `checkThenables` cases all declare a two-function `then`. Each row below was
// measured against `@typescript-eslint` before being written here, and both references agree on
// all five.
func TestNoFloatingPromisesThenableNeedsTwoFunctionParameters(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantIds    []string
	}{
		{"one function parameter is not rejectable", "declare const t: { then(onOk: () => void): void };\nt;\n", nil},
		{"no parameters at all", "declare const t: { then(): void };\nt;\n", nil},
		{
			"a second parameter that is not a function",
			"declare const t: { then(onOk: () => void, onErr: number): void };\nt;\n",
			nil,
		},
		{
			"a first parameter that is not a function",
			"declare const t: { then(onOk: number, onErr: () => void): void };\nt;\n",
			nil,
		},
		{
			"two function parameters",
			"declare const t: { then(onOk: () => void, onErr: () => void): void };\nt;\n",
			[]string{"floatingVoid"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runNoFloatingPromises(test, testCase.sourceText,
				rule.Configured(NoFloatingPromisesOptions{CheckThenables: type_checking.Reference(true)}))
			if testCase.wantIds == nil {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// TestNoFloatingPromisesResolvesAStaticMemberName pins the one place this rule genuinely diverges
// from `@typescript-eslint`, and pins that the resolution reaches across files.
//
// tsgolint uses `checker.Checker_getAccessedPropertyName`, which resolves a computed member key
// through the type checker. `@typescript-eslint` uses `getStaticMemberAccessValue`, which reads
// only literal and simple-constant keys. Upstream's source marks the difference with a
// `TODO(port)` calling its own version "an enhancement" and noting it lacks tests, so this is a
// known, deliberate divergence rather than an accident of the port. Measured on one input:
//
//	enum Methods { Catch = 'catch' }
//	p[Methods.Catch](() => {});          tsgolint SILENT    @typescript-eslint REPORTS
//
// tsgolint wins, because oxlint runs tsgolint and the differential harness compares against
// oxlint, so reproducing the plugin's answer would be a difference the harness could see.
//
// The cross-file case is why this rule's findings are keyed on the type fingerprint rather than the
// linted file alone. `type_checking.IsPromiseLike` asks about the default library on the core path of
// every promise test, and enum resolution reaches the declaring module.
func TestNoFloatingPromisesResolvesAStaticMemberName(test *testing.T) {
	test.Parallel()

	sameFile := "enum Methods {\n  Catch = 'catch',\n}\ndeclare const p: Promise<number>;\np[Methods.Catch](() => {});\n"
	rule_testing.ExpectClean(test, runNoFloatingPromises(test, sameFile, rule.Given[NoFloatingPromisesOptions]{}))

	crossFile := rule_testing.RunTypedFiles(test, NoFloatingPromises, map[string]string{
		"methods.ts":           "export enum Methods {\n  Catch = 'catch',\n}\n",
		noFloatingPromisesFile: "import { Methods } from './methods';\ndeclare const p: Promise<number>;\np[Methods.Catch](() => {});\n",
	}, noFloatingPromisesFile)
	rule_testing.ExpectClean(test, crossFile)

	// The control: the same shape with a key that resolves to something else still reports, so the
	// two clean verdicts above are resolution rather than a blanket exemption for computed keys.
	other := "enum Methods {\n  Finally = 'finally',\n}\ndeclare const p: Promise<number>;\np[Methods.Finally](() => {});\n"
	rule_testing.ExpectFindings(test,
		runNoFloatingPromises(test, other, rule.Given[NoFloatingPromisesOptions]{}), "floatingVoid")
}

// TestDecodeNoFloatingPromisesOptions routes configuration through the rule's own exported decoder,
// which is where the two translations with no upstream counterpart live.
//
// The brief's standing warning applies squarely here: handing `RunWithOptions` a struct built in Go
// would leave both translations untested. The heterogeneous allowlist splitting into two typed
// fields, and `from` moving from a string to an integer enum whose zero value is `file`, are both
// invisible from a struct literal.
//
// The `ignoreVoid` rows are the ones that matter most. Its default is true, so a decoder binding it
// to a plain bool would turn every unconfigured run into an explicit `ignoreVoid: false`, inverting
// almost the whole corpus. It stays a pointer end to end so that absent and false stay different.
func TestDecodeNoFloatingPromisesOptions(test *testing.T) {
	test.Parallel()

	decode := func(test *testing.T, raw string) NoFloatingPromisesOptions {
		test.Helper()
		decoded, decodeNoFloatingPromisesOptionsError := DecodeNoFloatingPromisesOptions([]byte(raw))
		if decodeNoFloatingPromisesOptionsError != nil {
			test.Fatalf("decoding %s: %v", raw, decodeNoFloatingPromisesOptionsError)
		}
		return decoded
	}

	test.Run("an empty object leaves every pointer nil so the rule's own defaults apply", func(test *testing.T) {
		test.Parallel()
		options := decode(test, `{}`)
		if options.IgnoreVoid != nil || options.IgnoreIife != nil || options.CheckThenables != nil {
			test.Errorf("an empty object should leave the three booleans nil, got %v %v %v",
				options.IgnoreVoid, options.IgnoreIife, options.CheckThenables)
		}
	})

	test.Run("an explicit false is not the same as absent", func(test *testing.T) {
		test.Parallel()
		options := decode(test, `{"ignoreVoid": false}`)
		if options.IgnoreVoid == nil {
			test.Fatal("an explicit ignoreVoid should decode to a non-nil pointer")
		}
		if *options.IgnoreVoid {
			test.Error("ignoreVoid decoded to true, want false")
		}
	})

	test.Run("a bare string specifier lands in the inline list", func(test *testing.T) {
		test.Parallel()
		options := decode(test, `{"allowForKnownSafePromises": ["SafePromise"]}`)
		if len(options.AllowForKnownSafePromises) != 0 {
			test.Errorf(
				"a bare string should not become a structured specifier, got %v",
				options.AllowForKnownSafePromises,
			)
		}
		if len(options.AllowForKnownSafePromisesInline) != 1 ||
			options.AllowForKnownSafePromisesInline[0] != "SafePromise" {
			test.Errorf("the inline list reads %v, want [SafePromise]", options.AllowForKnownSafePromisesInline)
		}
	})

	test.Run("from is translated from its string spelling to the enum", func(test *testing.T) {
		test.Parallel()
		options := decode(test, `{"allowForKnownSafePromises":[{"from":"lib","name":"PromiseLike"}]}`)
		if len(options.AllowForKnownSafePromises) != 1 {
			test.Fatalf("want one specifier, got %d", len(options.AllowForKnownSafePromises))
		}
		specifier := options.AllowForKnownSafePromises[0]
		if specifier.From != type_checking.TypeOrValueSpecifierFromLib {
			test.Errorf("from decoded to %v, want the lib enum", specifier.From)
		}
		// A bare string name widens to a one-element slice rather than erroring.
		if len(specifier.Name) != 1 || specifier.Name[0] != "PromiseLike" {
			test.Errorf("name decoded to %v, want [PromiseLike]", specifier.Name)
		}
	})

	test.Run("an unrecognized from is dropped rather than silently meaning file", func(test *testing.T) {
		test.Parallel()
		// `file` is the zero value of the enum, so a decoder that merely failed to set From would
		// turn a typo into a file specifier. This asserts the specifier is skipped instead.
		options := decode(test, `{"allowForKnownSafeCalls":[{"from":"module","name":"it"}]}`)
		if len(options.AllowForKnownSafeCalls) != 0 {
			test.Errorf("an unrecognized from should be dropped, got %v", options.AllowForKnownSafeCalls)
		}
	})

	test.Run("both wire forms coexist in one array", func(test *testing.T) {
		test.Parallel()
		options := decode(
			test,
			`{"allowForKnownSafeCalls":["it",{"from":"package","name":["it","test"],"package":"node:test"}]}`,
		)
		if len(options.AllowForKnownSafeCallsInline) != 1 || options.AllowForKnownSafeCallsInline[0] != "it" {
			test.Errorf("the inline list reads %v, want [it]", options.AllowForKnownSafeCallsInline)
		}
		if len(options.AllowForKnownSafeCalls) != 1 {
			test.Fatalf("want one structured specifier, got %d", len(options.AllowForKnownSafeCalls))
		}
		specifier := options.AllowForKnownSafeCalls[0]
		if specifier.From != type_checking.TypeOrValueSpecifierFromPackage || specifier.Package != "node:test" {
			test.Errorf("the structured specifier reads %+v, want a node:test package specifier", specifier)
		}
		if len(specifier.Name) != 2 {
			test.Errorf("name decoded to %v, want two entries", specifier.Name)
		}
	})

	test.Run("a decoded allowlist actually reaches the rule", func(test *testing.T) {
		test.Parallel()
		// The decoder can be right and the wiring still wrong, so one end-to-end row runs a real
		// input through the decoded options rather than through a struct built here.
		source := "type SafePromise = Promise<number> & { __linterBrands?: string };\ndeclare const p: SafePromise;\np;\n"
		rule_testing.ExpectFindings(test,
			runNoFloatingPromises(test, source, rule.Given[NoFloatingPromisesOptions]{}), "floatingVoid")

		decoded, decodeNoFloatingPromisesOptionsError := DecodeNoFloatingPromisesOptions(
			[]byte(`{"allowForKnownSafePromises":[{"from":"file","name":"SafePromise"}]}`),
		)
		if decodeNoFloatingPromisesOptionsError != nil {
			test.Fatalf("decoding: %v", decodeNoFloatingPromisesOptionsError)
		}
		rule_testing.ExpectClean(test, runNoFloatingPromises(test, source, rule.Configured(decoded)))
	})
}

// TestNoFloatingPromisesResolvesThroughANamespaceImport pins that an allowlisted call is recognised
// when it arrives through a namespace import rather than a named one.
//
// `import * as Runner from './runner'` then `Runner.describe(...)` is the same function as
// `import { describe }` then `describe(...)`, and upstream exempts both. Written after an
// `allowForKnownSafeCalls` experiment on the ahra tree cleared 144 of this rule's 150 findings
// against ESLint's 150, which made namespace imports look like the boundary. They are not: this
// test passes, and the six survivors are all `describe` reached through either import form. The
// test is kept because the property is worth holding and nothing else held it.
//
// Written against the multi-file harness deliberately. A single-file `declare module` does not
// resolve its own imports here, so both forms report nothing at all and every assertion passes
// without testing anything. That is measured, not assumed: a local object with a promise-returning
// method reports `floatingVoid`, and the same call through a declared module reports nothing in
// either import form.
func TestNoFloatingPromisesResolvesThroughANamespaceImport(test *testing.T) {
	test.Parallel()

	const runnerModule = "export function describe(name: string, action: () => void): Promise<void> {\n" +
		"  return Promise.resolve();\n" +
		"}\n" +
		"export function teardown(): Promise<void> {\n" +
		"  return Promise.resolve();\n" +
		"}\n"

	options := NoFloatingPromisesOptions{
		AllowForKnownSafeCalls: []type_checking.TypeOrValueSpecifier{
			{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"describe"}, Path: "runner.ts"},
		},
	}

	runWith := func(test *testing.T, entry string) rule_testing.Result {
		test.Helper()
		return rule_testing.RunTypedFilesWithOptions(test, NoFloatingPromises, map[string]string{
			"runner.ts":            runnerModule,
			noFloatingPromisesFile: entry,
		}, noFloatingPromisesFile, options)
	}

	// The control comes first, because it is what proves the other two mean anything: same module,
	// same namespace, a name the allowlist does not carry.
	rule_testing.ExpectFindings(test,
		runWith(test, "import * as Runner from './runner';\nRunner.teardown();\n"), "floatingVoid")

	rule_testing.ExpectClean(test,
		runWith(test, "import { describe } from './runner';\ndescribe('...', () => {});\n"))

	rule_testing.ExpectClean(test,
		runWith(test, "import * as Runner from './runner';\nRunner.describe('...', () => {});\n"))
}
