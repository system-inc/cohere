package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// narrowCatchModule is the module nexus's defect check lives in, as every file imports it.
const narrowCatchModule = "@nexus/source/errors/Assert"

// narrowCatchDefectCheck is the name the module exports the defect check under: the call that rethrows an error
// that is a bug, an AssertionError among them, and lets any other through. Its one home, so a rename is this line.
const narrowCatchDefectCheck = "rethrowAssertionError"

// The kinds a finding is counted under, as notes, so a census reads them without a second pass, and the count of
// findings that carry the fix.
const (
	narrowCatchNoBinding   = "no binding"
	narrowCatchEmpty       = "empty"
	narrowCatchFallback    = "blanket fallback"
	narrowCatchDrops       = "reports and drops, with no defect check"
	narrowCatchUnreported  = "defect check, never reported"
	narrowCatchNarrowsSome = "narrows, and drops the rest"
	narrowCatchWraps       = "wraps, with no defect check"
	narrowCatchFixed       = "fixed by the defect check"
)

// correctnessRequireNarrowCatchText is the rule's message, whose wording lives in
// `policy/messages/correctness-require-narrow-catch.json`.
var correctnessRequireNarrowCatchText = policy.MessageOf("nexus/correctness-require-narrow-catch", "catchTakesAll")

func correctnessRequireNarrowCatchMessage() rule.Message {
	return rule.Message{
		Id: correctnessRequireNarrowCatchText.Id,
		Description: correctnessRequireNarrowCatchText.Render(map[string]string{
			"defectCheck": narrowCatchDefectCheck,
			"module":      narrowCatchModule,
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
//	valid:   try { serve(request); } catch(error) { rethrowAssertionError(error); respond(500, error); }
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
// compared with a literal, `error.code === 'ENOENT'`; and a `switch` on such a property, whose `case` literals narrow
// into their bodies, so its default, or the fall into it, must rethrow. A constant the block declares stands for the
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
// Or it is a boundary that reports: a command's entry, a request or message handler, a loop isolating one item,
// a cleanup that must not mask the first error. Those take everything on purpose, so they open with the defect
// check, `rethrowAssertionError(error)` from `@nexus/source/errors/Assert`, as their first statement, and hand the
// binding on at least once more: pass it, or a property read off it, to a call, return it, put it in an object or
// an array, interpolate it, or store it. `void error`, a test of it, a comparison, or a rethrow on some paths hands
// nothing on: the last is how a fallback reads that takes the rest silently.
// The rule can't tell a boundary from a fallback that logs, so this shape is what it asks of one, and a person
// judges the rest at review. A nexus wrapper turning a throw into an outcome, `return { outcome: 'Failure', error
// }` after the check, is this shape.
//
// The defect check is known by the declaration its callee resolves to, through any import alias or a namespace
// import, never by how the file spells it: a local function of the same name is not nexus's.
//
// # Which files
//
// Every file that isn't test code, read by the shared helpers: a test's name, or a `tests` folder below the
// project root, which the run hands in as the folder rules take it. A test's catch is the test's own business,
// and collectAssertionFailures hears an assertion that fails inside its work even when code swallows it.
//
// And only in a program that has the defect check: one whose `paths` map `@nexus/source/errors/Assert` to a file in
// the program that exports `rethrowAssertionError`, read through the checker, the file's module symbol and its
// exports, never from the text. Every file of any other program is declined before a listener runs: the boundary
// shape names a call that program can't make, and its fix would import a name that isn't there.
//
// That read is of another file, so the module's files, each by its path and its text, are the rule's program
// fingerprint, and the findings cache replays a file's verdict only while they hold.
//
// # The finding and its fix
//
// The finding sits on the `catch` keyword, counted under one note for its kind: no binding (none, or a
// destructured one), an empty block, a blanket fallback that never hands its binding on, a catch that reports and
// drops with no defect check, a defect check that reports nothing after it, a narrowing that lets the rest out, and
// a wrap with no defect check.
//
// A fix is offered only where one edit makes the catch pass for certain: a catch that hands its binding on and
// doesn't open with the defect check, the log-and-drop and the wrap, becomes a boundary when the check opens it.
// The fix writes `rethrowAssertionError(<binding>);` as the block's first statement, on a line of its own,
// indented like the block's statements, and adds the import, into an existing value import from the module at the
// place nexus/consistency-require-sorted-named-imports sorts it to, or as a declaration where
// structure/consistency-require-organized-imports renders it. Every catch's fix carries the import while the file
// lacks it, so no catch's import rests on another catch's fix landing. A catch that already opens with an
// unresolved call to the check's name, a fix whose import another fix crowded out, gets the import alone. Every
// other kind gets no fix: what a catch should narrow on, or whether it is a boundary, is a person's call. Those
// with a fix are counted under a note of their own too.
//
// The fix is declined where it can't be written safely: the check's name already bound to something else at the
// catch, or a file that isn't a module, which an import would turn into one.
//
// # Not yet
//
// `promise.catch(handler)` swallows the same way, and joins the rule as its second step, its handler held to the
// same shapes. Until then it is a known gap.
var CorrectnessRequireNarrowCatch = rule.Rule[ProjectRootOptions]{
	Name: "nexus/correctness-require-narrow-catch",

	// The defect check is known by the declaration its callee resolves to, a binding by its symbol, and a type
	// predicate by the signature a call resolves to.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and whether it exports the
	// defect check is a read of that other file, so its text is the program fingerprint.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: narrowCatchFingerprint,

	// Test files are declined, so is every file of a program without the defect check, and a file with no catch
	// has nothing to judge.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[ProjectRootOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil {
			return nil
		}
		settings, configured := options.Read()
		if !configured {
			// No root was handed in, so a `tests` folder of the project cannot be told from one above it.
			return nil
		}
		fileName := ruleContext.SourceFile.FileName().AsString()
		if isTestFileName(fileName) || isInTestsFolder(settings.ProjectRoot, tspath.GetDirectoryPath(fileName)) {
			return nil
		}
		judgment := &narrowCatchJudgment{
			ruleContext: ruleContext,
			modulePaths: mappedModulePaths(
				ruleContext.Program.Options(),
				ruleContext.Program.GetCurrentDirectory(),
				narrowCatchModule,
			),
			caseSensitive: ruleContext.Program.UseCaseSensitiveFileNames(),
		}
		if !judgment.exportsDefectCheck(mappedModuleFiles(ruleContext.Program, judgment.modulePaths)) {
			// A program with no nexus, or one whose nexus predates the defect check, has no call a boundary could
			// open with.
			return nil
		}
		return rule.Listeners{
			ast.KindCatchClause: judgment.check,
		}
	},
}

// narrowCatchFingerprint is the rule's program fingerprint: the path and text of each file the module's name maps
// to, the files whose exports decide whether any file is judged. The paths that map it are compiler options, which
// the findings key already holds.
func narrowCatchFingerprint(program rule.Program, _ rule.Given[ProjectRootOptions]) [sha256.Size]byte {
	hash := sha256.New()
	modulePaths := mappedModulePaths(program.Options(), program.GetCurrentDirectory(), narrowCatchModule)
	for _, moduleFile := range mappedModuleFiles(program, modulePaths) {
		hash.Write([]byte(rule.FingerprintPath(program, moduleFile.FileName().AsString())))
		hash.Write([]byte{0})
		text := sha256.Sum256([]byte(moduleFile.Text()))
		hash.Write(text[:])
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}
