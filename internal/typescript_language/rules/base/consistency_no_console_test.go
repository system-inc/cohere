package base

import (
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const consistencyNoConsoleFile = "/repository/source/Thing.ts"

func consistencyNoConsoleCaseName(index int) string {
	return "case" + strconv.Itoa(index)
}

type consistencyNoConsoleFinding struct {
	wantSpan    string
	wantMessage string
}

// TestNoConsoleStaysSilent covers every clean shape, each measured against the real rule.
//
// There is no upstream corpus for a base rule, so these are written here rather than imported, which
// is the risk this whole file is built against: a fixture I invent encodes the same belief as the
// port. The mitigation is that no verdict below is mine. Each was produced by driving the real
// `ConsistencyNoConsoleRule` from `api-phi-health` over the eslint interface and recording what it answered.
//
// The destructuring row is worth reading twice. `const { log } = console` is a genuine hole in the
// rule, since it is exactly the aliasing the member-access anchor exists to catch, and it is
// reproduced rather than closed because the rule is the specification.
func TestNoConsoleStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
	}{
		{
			// The receiver of the outer access is window.console rather than the identifier console, so it is silent.
			// Upstream reads a name rather than resolving a binding.
			sourceText: "window.console.log(\"x\");",
		},
		{
			// Same shape through globalThis.
			sourceText: "globalThis.console.log(\"x\");",
		},
		{
			// A different identifier entirely.
			sourceText: "myConsole.log(\"x\");",
		},
		{
			// No member access at all, so no anchor fires.
			sourceText: "console;",
		},
		{
			// Aliasing the whole object is silent; only member access is anchored.
			sourceText: "const c = console;",
		},
		{
			// Destructuring is not a member access, so it is silent. That is a real hole in the rule and it is
			// upstreams, reproduced rather than closed.
			sourceText: "const { log } = console;",
		},
	}
	for index, testCase := range cases {
		test.Run(consistencyNoConsoleCaseName(index), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(
				test,
				rule_testing.Run(test, ConsistencyNoConsole, consistencyNoConsoleFile, testCase.sourceText),
			)
		})
	}
}

// TestNoConsoleFires covers every reporting shape, with spans and rendered messages.
//
// The message is asserted in full because it interpolates the accessed member, and the two computed
// rows are the ones that matter: upstream renders `console.log` for `console['error']`, because its
// ternary only reads an Identifier property and falls back to the literal word. A port that
// helpfully read the string literal would diverge on a message nobody would think to check.
func TestNoConsoleFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText   string
		wantFindings []consistencyNoConsoleFinding
	}{
		{
			// The ordinary case.
			sourceText: "console.log(\"x\");",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console.log",
					wantMessage: "Do not call 'console.log'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			// Every method reports, not just log.
			sourceText: "console.error(\"x\");",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console.error",
					wantMessage: "Do not call 'console.error'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			sourceText: "console.warn(\"x\");",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console.warn",
					wantMessage: "Do not call 'console.warn'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			sourceText: "console.debug(\"x\");",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console.debug",
					wantMessage: "Do not call 'console.debug'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			sourceText: "console.table(rows);",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console.table",
					wantMessage: "Do not call 'console.table'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			sourceText: "console.trace();",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console.trace",
					wantMessage: "Do not call 'console.trace'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			// An alias. This is why the anchor is a member access rather than a call: a call-shaped check misses this
			// while reporting itself clean.
			sourceText: "const log = console.log;",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console.log",
					wantMessage: "Do not call 'console.log'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			// The same escape as a callback argument.
			sourceText: "foo(console.error);",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console.error",
					wantMessage: "Do not call 'console.error'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			// And exported, where it would outlive the file.
			sourceText: "export const w = console.warn;",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console.warn",
					wantMessage: "Do not call 'console.warn'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			// A computed key. The message renders the fallback word log rather than the key.
			sourceText: "console[\"log\"](\"x\");",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console[\"log\"]",
					wantMessage: "Do not call 'console.log'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			// The fallback again, and this is the row that shows it: upstream renders console.log here even though the
			// key is error, because its ternary only reads an Identifier property.
			sourceText: "console[\"error\"](\"x\");",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console[\"error\"]",
					wantMessage: "Do not call 'console.log'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			// A non-literal computed key, same fallback.
			sourceText: "console[key](\"x\");",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console[key]",
					wantMessage: "Do not call 'console.key'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			// Two findings in one statement pair.
			sourceText: "console.log(\"a\"); console.warn(\"b\");",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console.log",
					wantMessage: "Do not call 'console.log'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
				{
					wantSpan:    "console.warn",
					wantMessage: "Do not call 'console.warn'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			// Inside a class method.
			sourceText: "class A { m() { console.log(\"x\"); } }",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console.log",
					wantMessage: "Do not call 'console.log'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			// Inside a branch without a block.
			sourceText: "if(x) console.log(\"x\");",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console.log",
					wantMessage: "Do not call 'console.log'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			// An optional chain still reports.
			sourceText: "console?.log(\"x\");",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console?.log",
					wantMessage: "Do not call 'console.log'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			// An optional call over a plain access reports, and the span is the access.
			sourceText: "console.log?.(\"x\");",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console.log",
					wantMessage: "Do not call 'console.log'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			// A parenthesized receiver. estree folds the parenthesis so upstream sees the identifier and reports; our
			// parser keeps the node, so the rule unwraps it. This was the one disagreement in twenty five probed inputs
			// before the unwrap was added.
			sourceText: "(console).log(\"x\");",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "(console).log",
					wantMessage: "Do not call 'console.log'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
		{
			// Nested access reports once, on the inner console.a, because that is the only access whose receiver is the
			// identifier.
			sourceText: "console.a.b(\"x\");",
			wantFindings: []consistencyNoConsoleFinding{
				{
					wantSpan:    "console.a",
					wantMessage: "Do not call 'console.a'. Reach the tier that owns this failure and call '.log.error(identifier, data, error)' or '.log.warning(...)' for a row, or '.log.debug(message)' for a line that never becomes one.",
				},
			},
		},
	}
	for index, testCase := range cases {
		test.Run(consistencyNoConsoleCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoConsole, consistencyNoConsoleFile, testCase.sourceText)

			wantIds := make([]string, len(testCase.wantFindings))
			for position := range wantIds {
				wantIds[position] = "consistencyNoConsole"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)

			for position, want := range testCase.wantFindings {
				diagnostic := result.Diagnostics[position]
				gotSpan := testCase.sourceText[diagnostic.Range.Pos():diagnostic.Range.End()]
				if gotSpan != want.wantSpan {
					test.Fatalf("finding %d span: expected %q, got %q", position, want.wantSpan, gotSpan)
				}
				if diagnostic.Message.Description != want.wantMessage {
					test.Fatalf(
						"finding %d message: expected %q, got %q",
						position,
						want.wantMessage,
						diagnostic.Message.Description,
					)
				}

				// No repair. Upstream ships none and says why: replacing a console call means
				// naming what failed, which is the judgment the rule cannot make.
				if len(diagnostic.Fixes) != 0 || len(diagnostic.Suggestions) != 0 {
					test.Fatalf("finding %d: expected no repair, got %d fixes and %d suggestions",
						position, len(diagnostic.Fixes), len(diagnostic.Suggestions))
				}
			}
		})
	}
}

// TestNoConsoleReportsAnyBindingNamedConsole pins the name-shaped behaviour.
//
// The rule tests a name rather than resolving a binding, which is what keeps it free of the type
// checker. The consequence is that a local, an import or a parameter called `console` reports even
// though it shadows the global and is not the global at all:
//
//	const console = { log(){} }; console.log('x')      REPORTS
//	import { console } from './shim'; console.log('x') REPORTS
//	function f(console: {...}) { console.log('x') }    REPORTS
//	const o = { console: {...} }; o.console.log('x')   clean, the receiver is o.console
//	class A { console = {...}; this.console.log('x') } clean, the receiver is this
//
// All five measured against the real rule, which agrees on all five. So this is fidelity rather than
// a defect, and it is pinned here because it looks exactly like a defect: a reader meeting the first
// three rows will reasonably want to "fix" them by resolving the binding, which would change what
// the rule is and make it need a checker. It is a property of every base rule that keys on an
// identifier's spelling.
func TestNoConsoleReportsAnyBindingNamedConsole(test *testing.T) {
	test.Parallel()

	reporting := []string{
		"function f() { const console = { log(){} }; console.log('x'); }",
		"import { console } from './shim'; console.log('x');",
		"function f(console: { log(x: string): void }) { console.log('x'); }",
	}
	for index, sourceText := range reporting {
		test.Run("reports"+strconv.Itoa(index), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(
				test,
				rule_testing.Run(test, ConsistencyNoConsole, consistencyNoConsoleFile, sourceText),
				"consistencyNoConsole",
			)
		})
	}

	// The controls, which is what makes the rows above a measurement of the name test rather than of
	// the rule reporting everything. In both of these the receiver of the member access is not the
	// bare identifier, so the rule declines.
	clean := []string{
		"const o = { console: { log(){} } }; o.console.log('x');",
		"class A { console = { log(){} }; m() { this.console.log('x'); } }",
	}
	for index, sourceText := range clean {
		test.Run("clean"+strconv.Itoa(index), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(
				test,
				rule_testing.Run(test, ConsistencyNoConsole, consistencyNoConsoleFile, sourceText),
			)
		})
	}
}

// TestNoConsoleExemptsATestFile pins call 6 (Kirk, 2026-11-06, #4b337jk): a console call in a test file
// is clean, a test file being `test_material.IsTestFile`'s `.test` name before a script extension or
// Adamic's `.test.a`. Every extension's own row is in source_name's test; here is one of each kind. The
// reporting rows are the near misses, each a name that resembles a test and is not one by the house's
// notion, so the silent rows measure the exemption rather than a rule that went quiet everywhere.
func TestNoConsoleExemptsATestFile(test *testing.T) {
	test.Parallel()

	const sourceText = "console.log('x');"
	silent := []string{
		"/repository/source/Thing.Test.ts",
		"/repository/Tests/AnnounceTests/announce.Test.ts",
		"/repository/source/Dog.Test.a",
		"/repository/source/Thing.Test.tsx",
		"/repository/source/Thing.Test.js",
	}
	for index, fileName := range silent {
		test.Run("silent"+strconv.Itoa(index), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.Run(test, ConsistencyNoConsole, fileName, sourceText))
		})
	}

	reporting := []string{
		"/repository/source/Thing.spec.ts",
		"/repository/source/test/Thing.ts",
		"/repository/source/Thing.test.helpers.ts",
		"/repository/source/ThingTest.ts",
		"/repository/source/Dog.a",
		"/repository/source/Thing.spec.tsx",
		"/repository/source/Thing.test.helpers.tsx",
		"/repository/source/Thing.tsx",
	}
	for index, fileName := range reporting {
		test.Run("reports"+strconv.Itoa(index), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(
				test,
				rule_testing.Run(test, ConsistencyNoConsole, fileName, sourceText),
				"consistencyNoConsole",
			)
		})
	}
}

// Every file of test material is exempt (Kirk, Dec 18): a fixture or a helper in a `tests` folder, at any depth, and a
// web browser test's scenes file, whichever spelling of its role. The same fixture beside the product, or in a folder
// only resembling `tests`, reports.
func TestNoConsoleExemptsTestMaterial(test *testing.T) {
	test.Parallel()

	const sourceText = "console.log('x');"
	for _, fileName := range []string{
		"/repository/source/tests/Fixture.ts",
		"/repository/source/tests/helpers/Seed.ts",
		"/repository/source/tests/Page.WebBrowser.Scenes.tsx",
		"/repository/source/tests/Page.Scene.tsx",
	} {
		rule_testing.ExpectClean(test, rule_testing.Run(test, ConsistencyNoConsole, fileName, sourceText))
	}
	for _, fileName := range []string{
		"/repository/source/Fixture.ts",
		"/repository/source/helpers/Seed.ts",
		"/repository/source/contests/Fixture.ts",
		"/repository/source/__tests__/Fixture.ts",
		"/repository/source/Tests/Fixture.ts",
	} {
		rule_testing.ExpectFindings(test, rule_testing.Run(test, ConsistencyNoConsole, fileName, sourceText),
			"consistencyNoConsole")
	}
}

// A `tests` folder Next serves as a route is product: www-connected-app's `app/(main-layout)/tests/`, holding a
// `page.tsx`, holds a page component whose console call reports, and so does the page. The same component in a
// `tests` folder holding no page is test material, silent, as is one in a tests folder inside a route folder and one
// in a tests folder under a private folder, whatever it holds.
func TestNoConsoleJudgesATestsFolderNextServesAsARoute(test *testing.T) {
	test.Parallel()

	const logs = "export function TestsPage(): string { console.log('shown'); return 'tests'; }\n"
	route := map[string]string{
		"app/(main-layout)/tests/page.tsx":                     "export default function Page(): string { console.log('page'); return 'tests'; }\n",
		"app/(main-layout)/tests/TestsPage.tsx":                logs,
		"app/(main-layout)/checkout/page.tsx":                  "export default function Page(): string { return 'checkout'; }\n",
		"app/(main-layout)/checkout/tests/CheckoutFixture.tsx": logs,
		"app/(app-layout)/chat/tests/ChatFixture.tsx":          logs,
		"app/_components/media/tests/page.tsx":                 logs,
	}
	for _, reported := range []string{"app/(main-layout)/tests/TestsPage.tsx", "app/(main-layout)/tests/page.tsx"} {
		rule_testing.ExpectFindings(test, rule_testing.RunTypedFiles(test, ConsistencyNoConsole, route, reported),
			"consistencyNoConsole")
	}
	for _, silent := range []string{
		"app/(main-layout)/checkout/tests/CheckoutFixture.tsx",
		"app/(app-layout)/chat/tests/ChatFixture.tsx",
		"app/_components/media/tests/page.tsx",
	} {
		rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, ConsistencyNoConsole, route, silent))
	}

	delete(route, "app/(main-layout)/tests/page.tsx")
	rule_testing.ExpectClean(test,
		rule_testing.RunTypedFiles(test, ConsistencyNoConsole, route, "app/(main-layout)/tests/TestsPage.tsx"))
}

// A `tests` folder is read from the project root (#cqzwpnc): a project whose root sits under a folder named `tests`
// reports a console call in its product, and leaves the one in its own `tests` folder.
func TestNoConsoleReadsTheTestsFolderFromTheRoot(test *testing.T) {
	test.Parallel()

	const sourceText = "console.log('x');"
	for _, projectRoot := range []string{rule_testing.PlainProjectRoot, "/work/tests/project"} {
		rule_testing.ExpectFindings(test, rule_testing.RunUnderRoot(test, ConsistencyNoConsole, projectRoot,
			projectRoot+"/source/Fixture.ts", sourceText, rule.Given[rule.NoOptions]{}), "consistencyNoConsole")
		rule_testing.ExpectClean(test, rule_testing.RunUnderRoot(test, ConsistencyNoConsole, projectRoot,
			projectRoot+"/source/tests/Fixture.ts", sourceText, rule.Given[rule.NoOptions]{}))
	}
}

// consoleCapability stands in for nexus's capabilities/Capability.ts: the definition type `defineCapability`
// answers, whose argument says which interface is a capability's adapter interface.
const consoleCapability = `
export interface CapabilityDefinitionInterface<AdapterInterface> {
    readonly currentAdapter: () => AdapterInterface;
}
export function defineCapability<AdapterInterface>(
    name: string,
    select: () => AdapterInterface,
): CapabilityDefinitionInterface<AdapterInterface> {
    void name;
    return { currentAdapter: select };
}
`

// consoleNexusLog stands in for nexus's Log module, where LogAdapterInterface is declared and defined as the Log
// capability's adapter interface.
const consoleNexusLog = `
import { defineCapability } from '../capabilities/Capability';
export type LogLevelType = 'Error' | 'Warning' | 'Information' | 'Debug';
export interface LogAdapterInterface {
    readonly say: (level: LogLevelType, values: readonly unknown[]) => void;
}
declare const logInEnvironment: LogAdapterInterface;
const logs = defineCapability<LogAdapterInterface>('Log', () => logInEnvironment);
export function currentLogAdapter(): LogAdapterInterface {
    return logs.currentAdapter();
}
`

// consoleNexusClock stands in for nexus's Clock module, where ClockAdapterInterface is declared and defined as the
// Clock capability's adapter interface, beside ClockDriftAdapterInterface, named like one and defined by no capability.
const consoleNexusClock = `
import { defineCapability } from '../capabilities/Capability';
export interface ClockAdapterInterface {
    readonly nowInMilliseconds: () => number;
}
export interface ClockDriftAdapterInterface {
    readonly driftInMilliseconds: () => number;
}
declare const clockInEnvironment: ClockAdapterInterface;
const clocks = defineCapability<ClockAdapterInterface>('Clock', () => clockInEnvironment);
export function currentClockAdapter(): ClockAdapterInterface {
    return clocks.currentAdapter();
}
`

// consoleElsewhere declares an interface named like an adapter interface outside nexus, so it is no capability of
// nexus's.
const consoleElsewhere = `
export interface LogAdapterInterface {
    readonly say: (level: string, values: readonly unknown[]) => void;
}
`

// consoleLogConsoleAdapter is nexus's real LogConsoleAdapter's shape: a value typed as LogAdapterInterface that hands
// each level to the console.
const consoleLogConsoleAdapter = `
import type { LogAdapterInterface } from './Log';
export const LogConsoleAdapter: LogAdapterInterface = {
    say: function(level, values) {
        console.log(level, ...values);
    },
};
`

// consoleTsconfig is the adapter cases' project, which imports nexus by its alias, so the program's `paths` say which
// files are nexus's.
const consoleTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022", "DOM"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts"]
}`

// consoleAdapterFiles is the program each adapter case runs in: nexus's Log and Clock, an interface named like an
// adapter interface outside nexus, and the subject.
func consoleAdapterFiles(subject string, source string) map[string]string {
	return map[string]string{
		"tsconfig.json": consoleTsconfig,
		"libraries/nexus/source/capabilities/Capability.ts": consoleCapability,
		"libraries/nexus/source/log/Log.ts":                 consoleNexusLog,
		"libraries/nexus/source/time/Clock.ts":              consoleNexusClock,
		"source/elsewhere/Elsewhere.ts":                     consoleElsewhere,
		subject:                                             source,
	}
}

// consoleAdapterCase is one file of the adapter cases, and any files beside the program's it needs.
type consoleAdapterCase struct {
	name    string
	subject string
	source  string
	others  map[string]string
}

// TestNoConsoleExemptsANexusAdapter pins that a nexus adapter, `adapter_interface.IsNexusAdapterFile`, writes to the
// console clean, told by what the file exports rather than by its name: nexus's real LogConsoleAdapter's shape, a
// class implementing a capability's adapter interface in a file its name doesn't announce, a value that satisfies
// one, a class that inherits one, an adapter exported under another name, and a factory, an exported function declared
// as returning an adapter interface declared in another file, its body read for nothing.
func TestNoConsoleExemptsANexusAdapter(test *testing.T) {
	test.Parallel()

	silent := []consoleAdapterCase{
		{"nexus's LogConsoleAdapter", "libraries/nexus/source/log/LogConsoleAdapter.ts", consoleLogConsoleAdapter, nil},
		{"a class in a file its name doesn't announce", "libraries/nexus/source/time/ClockNative.ts",
			"import type { ClockAdapterInterface } from './Clock';\n" +
				"export class ClockNativeAdapter implements ClockAdapterInterface {\n" +
				"    readonly nowInMilliseconds = (): number => {\n        console.log('now');\n        return 0;\n    };\n}\n",
			nil},
		{"a value that satisfies the interface", "libraries/nexus/source/time/ClockLoggingAdapter.ts",
			"import type { ClockAdapterInterface } from './Clock';\n" +
				"export const ClockLoggingAdapter = {\n" +
				"    nowInMilliseconds: (): number => {\n        console.log('now');\n        return 0;\n    },\n" +
				"} satisfies ClockAdapterInterface;\n",
			nil},
		{"a class inheriting the interface", "libraries/nexus/source/time/ClockLoudAdapter.ts",
			"import type { ClockAdapterInterface } from './Clock';\n" +
				"abstract class ClockBase implements ClockAdapterInterface {\n" +
				"    abstract readonly nowInMilliseconds: () => number;\n}\n" +
				"export class ClockLoudAdapter extends ClockBase {\n" +
				"    readonly nowInMilliseconds = (): number => {\n        console.log('now');\n        return 0;\n    };\n}\n",
			nil},
		{"an adapter exported under another name", "libraries/nexus/source/log/LogQuiet.ts",
			"import type { LogAdapterInterface } from './Log';\n" +
				"const logQuietAdapter: LogAdapterInterface = {\n" +
				"    say: function(level) {\n        console.debug(level);\n    },\n};\n" +
				"export { logQuietAdapter as LogQuietAdapter };\n",
			nil},
		{"a factory", "libraries/nexus/source/log/LogLoudAdapter.ts",
			"import type { LogAdapterInterface } from './Log';\n" +
				"export function logLoudAdapter(): LogAdapterInterface {\n" +
				"    return { say: (level) => console.log(level) };\n}\n",
			nil},
	}
	for _, silentCase := range silent {
		test.Run(silentCase.name, func(test *testing.T) {
			test.Parallel()
			files := consoleAdapterFiles(silentCase.subject, silentCase.source)
			for name, contents := range silentCase.others {
				files[name] = contents
			}
			result := rule_testing.RunTypedFiles(test, ConsistencyNoConsole, files, silentCase.subject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestNoConsoleJudgesAFileThatIsNoNexusAdapter is the other direction: a file whose name says adapter and whose exports
// fill no adapter interface of nexus's reports, wherever it is and whatever it is named. A nexus file named
// `FooAdapter.ts` that implements nothing, a nexus file implementing an interface named like an adapter interface but
// declared outside nexus, a nexus interface named like an adapter interface that no capability defines,
// LogConsoleAdapter's shape outside nexus, one that doesn't export its adapter, one that
// re-exports another file's, an exported function returning some other type, and a capability module's accessor,
// which returns the adapter interface declared beside it and so is no factory, LogConsoleAdapter in a folder named
// libraries/nexus that the program's `paths` don't name as nexus, and a factory returning an interface its own file
// declares, which by the program makes that file the interface's own module.
func TestNoConsoleJudgesAFileThatIsNoNexusAdapter(test *testing.T) {
	test.Parallel()

	reporting := []consoleAdapterCase{
		{"a nexus file named FooAdapter that implements nothing", "libraries/nexus/source/log/FooAdapter.ts",
			"export function shout(): void {\n    console.log('x');\n}\n", nil},
		{"an interface named like an adapter interface outside nexus",
			"libraries/nexus/source/log/LogElsewhereAdapter.ts",
			"import type { LogAdapterInterface } from '../../../../source/elsewhere/Elsewhere';\n" +
				"export const LogElsewhereAdapter: LogAdapterInterface = {\n" +
				"    say: function(level) {\n        console.log(level);\n    },\n};\n",
			nil},
		{"LogConsoleAdapter's shape outside nexus", "source/log/LogConsoleAdapter.ts",
			strings.Replace(consoleLogConsoleAdapter, "'./Log'", "'../../libraries/nexus/source/log/Log'", 1), nil},
		{"an adapter the file doesn't export", "libraries/nexus/source/log/LogConsoleAdapter.ts",
			strings.Replace(consoleLogConsoleAdapter, "export const", "const", 1) +
				"export const said = LogConsoleAdapter;\n",
			nil},
		{"a re-export of another file's adapter", "libraries/nexus/source/log/Logs.ts",
			"export { LogConsoleAdapter } from './LogConsoleAdapter';\nconsole.log('x');\n",
			map[string]string{"libraries/nexus/source/log/LogConsoleAdapter.ts": "import type { " +
				"LogAdapterInterface } from './Log';\n" +
				"export const LogConsoleAdapter: LogAdapterInterface = { say: () => undefined };\n"}},
		{"an interface named like an adapter interface that no capability defines",
			"libraries/nexus/source/time/ClockDriftAdapter.ts",
			"import type { ClockDriftAdapterInterface } from './Clock';\n" +
				"export const ClockDriftAdapter: ClockDriftAdapterInterface = {\n" +
				"    driftInMilliseconds: () => {\n        console.log('drift');\n        return 0;\n    },\n};\n",
			nil},
		{"an exported function returning another type", "libraries/nexus/source/log/LogLoudAdapter.ts",
			"import type { LogLevelType } from './Log';\n" +
				"export function loudestLevel(): LogLevelType {\n    console.log('x');\n    return 'Error';\n}\n",
			nil},
		{"a capability module's accessor", "libraries/nexus/source/log/Log.ts",
			consoleNexusLog + "declare const logInEffect: LogAdapterInterface;\n" +
				"export function currentLog(): LogAdapterInterface {\n    console.log('x');\n    return logInEffect;\n}\n",
			nil},
		{"nexus's LogConsoleAdapter where no alias names nexus", "libraries/nexus/source/log/LogConsoleAdapter.ts",
			consoleLogConsoleAdapter, map[string]string{"tsconfig.json": strings.Replace(consoleTsconfig, `"@nexus/*"`,
				`"@project/*"`, 1)}},
		{"a factory returning an interface its own file declares", "libraries/nexus/source/log/LogFaultyAdapter.ts",
			"import type { LogAdapterInterface } from './Log';\n" +
				"export interface LogFaultyAdapterInterface extends LogAdapterInterface {\n" +
				"    readonly fail: () => void;\n}\n" +
				"export function logFaultyAdapter(): LogFaultyAdapterInterface {\n" +
				"    return { say: (level) => console.log(level), fail: () => undefined };\n}\n",
			nil},
	}
	for _, reportingCase := range reporting {
		test.Run(reportingCase.name, func(test *testing.T) {
			test.Parallel()
			files := consoleAdapterFiles(reportingCase.subject, reportingCase.source)
			for name, contents := range reportingCase.others {
				files[name] = contents
			}
			result := rule_testing.RunTypedFiles(test, ConsistencyNoConsole, files, reportingCase.subject)
			rule_testing.ExpectFindings(test, result, "consistencyNoConsole")
		})
	}
}

// The whole-repository comparison, recorded once.
//
// This is the check a base rule gets instead of an imported corpus, and it is stronger than one: the
// port was run over all 1,814 TypeScript files of `api-phi-health/libraries/base` and compared
// per-file against the real rule driven over the same tree.
//
// The port found 567 where the real rule found 560, and the entire difference is the suppression
// layer rather than any disagreement about the rule. Seven sites carry
// `eslint-disable-next-line base/consistency-no-console`, and they fall exactly 2, 2 and 3 across
// `WriteUnhandledErrorEnvelope.ts`, `IsolateErrorHandlers.ts` and `BaseLog.ts`, which accounts for
// all seven. `rule_testing.Run` never consults `internal/suppression`, so a rule test cannot
// reproduce a case that is clean only because of a disable comment.
//
// On every one of the other 1,811 files the two agree exactly, including all 87 files the real rule
// reports on. That is the measurement this test records; it is not re-run here because it needs the
// source repository on disk, and a test that silently skips when a path is missing would be worse
// than a note. So it is kept as this note, not as a test: a test whose body only logs cannot fail, and would read as
// coverage it does not give.
