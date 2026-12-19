package base

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/adapter_interface"
	"github.com/system-inc/cohere/policy"
)

// ConsistencyNoConsole flags every `console.*` access in source outside a test file or a nexus adapter.
//
//	valid:   myConsole.log('x');
//	valid:   window.console.log('x');
//	valid:   console;
//	invalid: console.log('x');
//	invalid: const log = console.log;
//	invalid: foo(console.error);
//	invalid: console['log']('x');
//
// This is one of Kirk's own base rules rather than an upstream port, so the source in
// `api-phi-health/libraries/base/code-quality/lint/rules/ConsistencyNoConsoleRule.ts` is the specification and
// there is no imported corpus. Its reasoning is worth carrying rather than restating: a log line is
// an ingested artifact, competing for the 256 KB trace budget per invocation on exactly the request
// that failed, and walked by the consumer in every batch. The narrow version of this rule rots on
// contact, because "use the logger for errors, console.log is fine for debugging" collapses the
// first time somebody debugs an error.
//
// # The anchor is a member access, not a call, and that is the whole design
//
// Upstream registers a `MemberExpression` visitor rather than a `CallExpression` one, with a comment
// saying why: the aliasing routes are the point. `const log = console.log` and passing
// `console.error` as a callback both escape a call-shaped check while reporting themselves clean,
// which is worse than not having the rule.
//
// So this anchors on property and element access rather than on the call, and the corresponding
// spellings all report:
//
//	console.log('x')       reports, method log
//	const log = console.log   reports, method log
//	foo(console.error)     reports, method error
//	console['log']('x')    reports, method log (a literal key takes the fallback)
//
// Measured against the real rule driven over the eslint interface, not inferred from the source.
//
// # What is deliberately silent
//
// The receiver must be the bare identifier `console`. `window.console.log('x')` is silent, because
// the object of the outer access is `window.console` rather than `console`, and `myConsole.log` is
// silent for the obvious reason. A bare `console;` with no member access is silent too, since there
// is no member expression at all. All three measured.
//
// That receiver test is upstream's `node.object.type !== 'Identifier' || node.object.name !==
// 'console'`, reproduced exactly. It means a shadowed local named `console` still reports, which is
// upstream's behaviour: the rule reads a name rather than resolving a binding, so the receiver needs no
// type checker and cannot be defeated by a local that happens to be called console.
//
// # The method name, and the fallback that is easy to miss
//
// The message interpolates the accessed member. Upstream reads it as
// `node.property.type === 'Identifier' ? node.property.name : 'log'`, and the subtlety is that
// estree's `property` is whatever expression sits in the brackets rather than a marker of
// computedness. So the fallback fires on the key's kind, not on the access being computed:
//
//	console.error       renders console.error
//	console[key]        renders console.key       an Identifier property
//	console['error']    renders console.log       a Literal property, so the fallback
//
// That middle row is the one that reads wrong from the source and is right in fact. It was written
// the other way here first, and only the fixture measured against the real rule caught it. A port
// that helpfully read the string literal would diverge on a message nobody would think to check.
//
// # Test material is exempt
//
// Console calls are exempt in tests, in every language (Kirk, 2026-11-06, #4b337jk): a test's output
// is read by the person running it and never ingested, so none of the trace budget above is spent. Test
// material is the house's notion, `test_material.IsTestMaterial`: a `.Test` name before any TypeScript or
// JavaScript script extension (`Thing.Test.ts`, `Thing.Test.tsx`, `Thing.Test.js`) or Adamic's
// `Thing.Test.a`, a scenes file, and any file in a `tests` folder below the project root, fixtures and
// helpers alike (Kirk, Dec 18), the same one `base/consistency-no-bare-throw` exempts by. Go's twin
// exempts a `_test.go` file and Swift's a SwiftPM test target, each its own language's notion. A test
// helper kept outside a `tests` folder still reports, as it does in Go.
//
// # A nexus adapter is exempt
//
// The one place a primitive is called on purpose is the adapter that wraps it, as nexus's capability rules already
// decide: nexus's LogConsoleAdapter, LogCloudflareWorkerAdapter, StandardOutputConsoleAdapter and
// StandardErrorConsoleAdapter exist to write to the console, so every other file can write through them instead. An
// adapter is `adapter_interface.IsNexusAdapterFile`, the same notion those rules exempt by: a file of nexus's source
// that exports a class implementing a capability's adapter interface, one nexus defines a capability with, a value
// typed as one or that satisfies one, or a factory, a function whose declared return type is one declared in another
// file, read through the checker. The name decides nothing. A nexus file named `FooAdapter.ts` that fills no adapter
// interface reports, `ClockNative.ts` exporting `class ClockNativeAdapter implements ClockAdapterInterface` is exempt,
// a file outside nexus reports whatever it implements, and so does a nexus file implementing an interface named like
// an adapter interface but declared outside nexus or defined as no capability's. A capability module's accessor,
// `currentLog(): LogAdapterInterface` beside the interface it returns, is no factory, so the module reports.
//
// # No repair
//
// Upstream ships no fixer and says why: replacing a console call means naming what failed, which is
// the judgment the whole design is asking for and the one thing a rule cannot do.
//
// # Cost
//
// A name test per file, then two common anchors, both exiting on a single identifier comparison. The checker is
// asked only about a nexus file with a console access in it, once for the file, and the answer is shared with the
// capability rules that ask the same question. The rule declares NeedsTypeChecker for that one question, and reads
// imported files only for the names and files of the interfaces a declaration fills, which their shapes hold.
var ConsistencyNoConsole = rule.Rule[rule.NoOptions]{
	Name: "base/consistency-no-console",

	// Whether a nexus file is an adapter is what its exports fill, read through the checker.
	NeedsTypeChecker: true,
	// adapter_interface.IsNexusAdapterFile tells nexus's files, and test_material.IsTestMaterial a `tests` folder, by
	// their path from the project root, which reads where the tsconfig sits.
	ProgramReads: rule.ReadsCompilerOptions,

	// Reads other files only for the name and the file of the interface a declaration fills, which a shape holds.
	TypeReach: rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		// No listeners for test material, so it costs its path test and nothing more.
		if ruleContext.SourceFile == nil || test_material.IsTestMaterial(
			ruleContext.SourceFile.FileName().AsString(),
			ruleContext.FilePathFromRoot(),
			ruleContext.TestsRoutes(),
		) {
			return nil
		}

		report := func(node *ast.Node, receiver *ast.Node, methodName string) {
			// Parentheses are stepped through before the receiver is read, and this line was
			// missing on the first writing.
			//
			// estree has no parenthesized-expression node, so upstream's `node.object` for
			// `(console).log('x')` is the identifier and it reports. Our parser keeps
			// `KindParenthesizedExpression`, so a receiver test without this unwrap goes silent on
			// that shape. Measured against the real rule driven over the eslint interface; it was
			// the one disagreement in twenty-five probed inputs.
			//
			// Written as a loop with its own nil check rather than `ast.SkipParentheses`, which
			// dereferences its argument, and because `((console))` nests.
			unwrapped := receiver
			for unwrapped != nil && unwrapped.Kind == ast.KindParenthesizedExpression {
				inner := unwrapped.AsParenthesizedExpression().Expression
				if inner == nil {
					break
				}
				unwrapped = inner
			}

			// The receiver must be the bare identifier `console`. A name comparison rather than a
			// resolved binding, matching upstream, so the receiver never asks the checker.
			if unwrapped == nil || unwrapped.Kind != ast.KindIdentifier || unwrapped.Text() != "console" {
				return
			}
			// Asked only here, on a console access, so a file with none never asks the checker.
			if adapter_interface.IsNexusAdapterFile(ruleContext) {
				return
			}
			ruleContext.ReportNode(node, buildNoConsoleMessage(methodName))
		}

		return rule.Listeners{
			ast.KindPropertyAccessExpression: func(node *ast.Node) {
				access := node.AsPropertyAccessExpression()
				name := access.Name()
				if name == nil {
					return
				}
				// A private name (`console.#x`) is not an Identifier, so it takes upstream's
				// fallback rather than its own text.
				methodName := "log"
				if name.Kind == ast.KindIdentifier {
					methodName = name.Text()
				}
				report(node, access.Expression, methodName)
			},

			ast.KindElementAccessExpression: func(node *ast.Node) {
				access := node.AsElementAccessExpression()

				// The rendered member name for a computed access is not always the fallback, and
				// reading upstream's ternary got this backwards on the first writing.
				//
				// estree keeps `property` as whatever expression sits in the brackets, so
				// `console[key]` has an Identifier property named `key` and renders `console.key`,
				// while `console['error']` has a Literal property and takes the fallback, rendering
				// `console.log`. Both measured against the real rule:
				//
				//	console[key]        renders console.key
				//	console['error']    renders console.log
				//	console['log']      renders console.log
				//
				// So the test is on the key's kind rather than on the access being computed.
				methodName := "log"
				if key := access.ArgumentExpression; key != nil && key.Kind == ast.KindIdentifier {
					methodName = key.Text()
				}
				report(node, access.Expression, methodName)
			},
		}
	},
}

// consistencyNoConsoleText is the rule's message, whose wording lives in
// `policy/messages/consistency-no-console.json`.
var consistencyNoConsoleText = policy.MessageOf("base/consistency-no-console", "consistencyNoConsole")

func buildNoConsoleMessage(methodName string) rule.Message {
	return rule.Message{
		Id:          consistencyNoConsoleText.Id,
		Description: consistencyNoConsoleText.Render(map[string]string{"methodName": methodName}),
	}
}
