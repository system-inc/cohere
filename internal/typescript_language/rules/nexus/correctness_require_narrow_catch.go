package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// narrowCatchModule is the module nexus's bug check lives in, as every file imports it.
const narrowCatchModule = "@nexus/source/errors/Bug"

// narrowCatchModules are the modules a bug function may be declared in: the bug check's own, and the module the report
// and the record of a bug live in when nexus keeps them apart from the check. A call is judged by the function it
// resolves to, so moving the report beside the check, or away from it, changes no verdict.
var narrowCatchModules = []string{narrowCatchModule, "@nexus/source/errors/BugReport"}

// narrowCatchBugCheck is the name the module exports the bug check under: the call that rethrows a bug, an
// error that says the code is wrong rather than that the world said no, and lets any other through. Its one home,
// so a rename is this line.
const narrowCatchBugCheck = "rethrowIfBug"

// narrowCatchBugReport is the name the module exports the report of a bug under: the call that writes a bug where no
// caller could take it, a timer's callback or one subscriber of many, and answers whether it did, so a catch opens
// with it as it would with the bug check. The program is judged by the bug check alone, since the two share a
// module and a Nexus with this one has that one.
const narrowCatchBugReport = "reportIfBug"

// narrowCatchBugRecord is the name the module exports the record of a bug under: the call the report is built on,
// which hands a bug to a function the caller names and answers whether it did, opening a catch as the report does.
const narrowCatchBugRecord = "recordIfBug"

// The kinds a finding is counted under, as notes, so a census reads them without a second pass, and the count of
// findings that hand the error on, the catches a person reads first for a boundary that lacks only the check.
const (
	narrowCatchNoBinding   = "no binding"
	narrowCatchEmpty       = "empty"
	narrowCatchFallback    = "blanket fallback"
	narrowCatchDrops       = "reports and drops, with no bug check"
	narrowCatchUnreported  = "bug check, never reported"
	narrowCatchNarrowsSome = "narrows, and drops the rest"
	narrowCatchWraps       = "wraps, with no bug check"
	narrowCatchHandsOn     = "hands the error on"
)

// correctnessRequireNarrowCatchText is the rule's message, whose wording lives in
// `policy/messages/typescript/correctness-require-narrow-catch.json`.
var correctnessRequireNarrowCatchText = policy.MessageOf("nexus/correctness-require-narrow-catch", "catchTakesAll")

func correctnessRequireNarrowCatchMessage() rule.Message {
	return rule.Message{
		Id: correctnessRequireNarrowCatchText.Id,
		Description: correctnessRequireNarrowCatchText.Render(map[string]string{
			"bugCheck":  narrowCatchBugCheck,
			"bugReport": narrowCatchBugReport,
			"module":    narrowCatchModule,
		}),
	}
}

// CorrectnessRequireNarrowCatch reports a `catch` that takes every error and handles it as the one it was written
// for: a catch handles only what it names, and everything else goes on up (#nkzp2bz, Kirk's word).
//
//	invalid: try { return read(path); } catch(error) { return undefined; }
//	invalid: try { save(order); } catch(error) { log(error); }
//	invalid: try { return read(path); } catch(error) { if(error instanceof NotFound) return undefined; }
//	valid:   try { return read(path); } catch(error) { if(error instanceof NotFound) return undefined; throw error; }
//	valid:   try { save(order); } catch(error) { cleanup(); throw error; }
//	valid:   try { serve(request); } catch(error) { rethrowIfBug(error); respond(500, error); }
//	valid:   try { sweep(); } catch(error) { if(reportIfBug(error, 'the sweep')) return; log(error); }
//
// A catch that takes everything hides bugs as fallbacks: a TypeError in the code the `try` wraps is handled as
// the network failure the catch meant, and the code carries on returning a default. The rule makes that shape
// impossible to write without saying, at the catch, which errors it handles.
//
// # What a catch must do
//
// One of three things, read in the catch's own block.
//
// It narrows and rethrows the rest. Every path through the block either throws the clause's own binding, or first
// takes the edge a narrowing test of the binding takes when the test holds. The tests that narrow are `binding
// instanceof X`; a call that tests the binding, passed it and answering a type predicate on it or a boolean,
// `isNotFound(error)`, its signature resolved through the checker; a property read off the binding, through any cast,
// compared with a literal, `error.code === 'ENOENT'`; a member check on the binding for a member Error lacks,
// `'errors' in error`, and a type predicate on a property of it that the property's own type doesn't already meet,
// `Array.isArray(error.errors)`, so a guard joining them to `instanceof Error` narrows as esbuild's BuildFailure, with
// no name or code, needs (#gbea7wf); a parse of the binding compared with `undefined`,
// `const failure = failureOf(error)`, a local the block declares and never writes again, which narrows where its
// answer is defined; and a `switch` on such a property, whose `case` literals narrow into their bodies, so its default,
// or the fall into it, must rethrow. A constant the block declares stands for the
// test it holds, `const isGone = isNotFound(error)`, so a test named once and read at the branch narrows there. A test
// whose type takes every Error narrows nothing, read through the checker: `instanceof Error` or `Object`, or a
// predicate to `Record<string, unknown>`, holds for every error the catch could meet. A subclass of Error narrows even
// when it adds no member, since `instanceof` tells it apart at run time. A boolean test's answer can't be read, so one
// that holds for every error still narrows, a known limit. The paths are the block's control-flow graph
// (control_flow_graph.ExitsOf), whose edges carry each test's truth, so a test negated, `!(error instanceof X)`,
// narrows where it fails, `error.kind !== 'Timeout'` narrows on its false edge, and a test in an `&&` narrows its chain
// wherever it sits in it. An `if` on anything else narrows nothing: its branches are paths like any other.
//
// It rethrows on every path, `catch(error) { cleanup(); throw error; }`, which is the first shape with no test.
// A throw of anything else, a wrap like `throw new HttpError(error)`, isn't a rethrow: it turns every error, a bug
// among them, into the failure the wrap names. A throw of a nested catch's own binding, from inside that catch,
// counts as a rethrow: it is that catch sending on the rest of what it narrowed on, and it is judged on its own. A
// call that might throw is the callee's exception, not a path the block chose.
//
// Or it is a boundary that reports: a command's entry, a request or message handler, a loop isolating one item.
// Those take everything on purpose, so they open with the bug check,
// `rethrowIfBug(error)` from `@nexus/source/errors/Bug`, as their first statement, which sends a bug on up (an
// AssertionError, a TypeError, a ReferenceError, a SyntaxError, a RangeError, or an error marked `bug`, as a
// BugError is) and lets the failures the boundary is for through. A boundary with no caller to throw to, a timer's
// callback, one subscriber of a shared emit, a loader isolating one domain, opens instead with the report of a bug,
// `reportIfBug(error, 'where')` from the same module, whose where names a place in its own text, a string or a
// template whose literal parts hold more than whitespace, and which writes a bug loudly and answers true: alone, or
// as `if(reportIfBug(error, 'where')) return;`, with no `else` and a branch that never falls into the code below,
// each of its paths ending in a `return`, a `continue`, a `break` or a rethrow. `recordIfBug(error, record)`, which
// the report is built on and which hands a bug to record, opens a catch in the same two shapes. Either may also be
// negated, `if(!recordIfBug(error, record)) { report(error); }` with no `else`, whose branch is the failure's path.
// Any opener then hands the binding on at least once more, past the call and a bug's branch, which runs only for a
// bug: pass it, or a property read off it, to a call, return it, put it in an object or an array, interpolate it, or
// store it. `void error`, a test of it, a comparison, or a rethrow on some paths hands nothing on: the last is how a
// fallback reads that takes the rest silently. The rule can't tell a boundary from a fallback that logs, so this
// shape is what it asks of one, and a person judges the rest at review. A nexus wrapper turning a throw into an
// outcome, `return { outcome: 'Failure', error }` after the check, is this shape.
//
// An opener followed by a rethrow on every path, `rethrowIfBug(error); throw error;`, is the second shape and
// passes: the binding is thrown on every path, so the opener adds nothing there and takes nothing away.
//
// # A cleanup that must run before anything goes on up
//
// A cleanup that must run whatever was thrown, a bug among them, restoring a subscription's billing date after a
// failed rebill, can't open with the bug check: a bug would skip the restore. It is the second shape, nested inside
// the boundary, so the restore runs first and the outer catch then sorts a bug from a failure:
//
//	try {
//	    try { await rebill(subscription); }
//	    catch(error) { await restoreBillingDate(subscription); throw error; }
//	}
//	catch(error) { rethrowIfBug(error); throw new RebillError(subscription, error); }
//
// # A builtin that throws a bug's kind for a failure
//
// The platform's `fetch` says a server it couldn't reach with a `TypeError`, and `JSON.parse` says text that isn't
// JSON with a `SyntaxError`, both kinds the bug check counts as a bug. So a delivery path that opens with
// `rethrowIfBug(error)` around a bare `fetch` turns a network blip into a crash. Read them through nexus's own
// calls, `Http.requestText` from `@nexus/source/protocols/Http` and `Json.decode`, which answer them as values, so
// no catch needs to take them.
//
// Each opener is known by the declaration its callee resolves to, through any import alias or a namespace import,
// never by how the file spells it: a local function of the same name is not nexus's.
//
// # Which files
//
// Every file that isn't test material (test_material.IsTestMaterial): a test, a scenes file, or a file in a `tests`
// folder below the project root, which the run hands in as the folder rules take it. A test's catch is the test's own
// business, and collectAssertionFailures hears an assertion that fails inside its work even when code swallows it.
//
// And only in a program that has the bug check: one whose `paths` map `@nexus/source/errors/Bug` to a file in
// the program that exports `rethrowIfBug`, read through the checker, the file's module symbol and its exports,
// never from the text. Every file of any other program is declined before a listener runs: the boundary shape names
// a call that program can't make, as in a project on a Nexus older than the check, which isn't judged.
//
// That read is of another file, so the module's files, and everything they import, are the rule's program fingerprint,
// and the findings cache replays a file's verdict only while they hold.
//
// # The finding
//
// The finding sits on the `catch` keyword, counted under one note for its kind: no binding (none, or a
// destructured one), an empty block, a blanket fallback that never hands its binding on, a catch that reports and
// drops with no bug check, an opener, the bug check or the report of a bug, with nothing reported after it, a
// narrowing that lets the rest out, and a wrap with no bug check. A finding whose catch hands its error on and
// doesn't open with the bug check is counted under one more note, since it is the likeliest boundary.
//
// It offers no fix, for any kind. Opening a catch with the bug check would make one that hands its error on pass
// by machine, and whether that catch is a boundary or a fallback that logs is a person's call, made where the code
// says what the catch is for.
//
// # Not yet
//
// `promise.catch(handler)` swallows the same way, and joins the rule as its second step, its handler held to the
// same shapes. Until then it is a known gap.
var CorrectnessRequireNarrowCatch = rule.Rule[ProjectRootOptions]{
	Name: "nexus/correctness-require-narrow-catch",

	// The bug check is known by the declaration its callee resolves to, a binding by its symbol, and a type
	// predicate by the signature a call resolves to.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and whether it exports the bug
	// check is a read of that other file, so its import closure is the program fingerprint.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: narrowCatchFingerprint,
	TypeReach:          rule.TypeReachShapes,

	// Test files are declined, so is every file of a program without the bug check, and a file with no catch
	// has nothing to judge.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[ProjectRootOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil {
			return nil
		}
		if _, configured := options.Read(); !configured {
			// No root was handed in, so a `tests` folder of the project cannot be told from one above it.
			return nil
		}
		if test_material.IsTestMaterial(
			ruleContext.SourceFile.FileName().AsString(),
			ruleContext.FilePathFromRoot(),
			ruleContext.TestsRoutes(),
		) {
			return nil
		}
		judgment := &narrowCatchJudgment{
			ruleContext:  ruleContext,
			bugFunctions: newBugFunctions(ruleContext.TypeChecker, ruleContext.Program),
		}
		if !judgment.exportsBugCheck(mapped_module.Files(ruleContext.Program, judgment.bugFunctions.modulePaths)) {
			// A program with no nexus, or one whose nexus predates the bug check, has no call a boundary could
			// open with.
			return nil
		}
		return rule.Listeners{
			ast.KindCatchClause: judgment.check,
		}
	},
}

// narrowCatchFingerprint is the rule's program fingerprint: each file the module's name maps to, and everything those
// files import, the files whose exports decide whether any file is judged.
func narrowCatchFingerprint(program rule.Program, _ rule.Given[ProjectRootOptions]) [sha256.Size]byte {
	return mapped_module.FilesContentFingerprint(program, narrowCatchModules)
}

// narrowCatchModulePaths is where the program's `paths` map each of the bug functions' modules, each without an
// extension.
func narrowCatchModulePaths(program rule.Program) []string {
	modulePaths := []string{}
	for _, module := range narrowCatchModules {
		modulePaths = append(
			modulePaths,
			mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), module)...,
		)
	}
	return modulePaths
}
