package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// correctnessRequireAssertionRethrowText is the rule's message, whose wording lives in
// `policy/messages/correctness-require-assertion-rethrow.json`.
var correctnessRequireAssertionRethrowText = policy.MessageOf(
	"nexus/correctness-require-assertion-rethrow",
	"assertionNotRethrown",
)

func correctnessRequireAssertionRethrowMessage() rule.Message {
	return rule.Message{
		Id:          correctnessRequireAssertionRethrowText.Id,
		Description: correctnessRequireAssertionRethrowText.Render(nil),
	}
}

// assertionRethrowModule is the module nexus's helper lives in, as every file imports it.
const assertionRethrowModule = "@nexus/source/errors/Assert"

// assertionRethrowHelper is the name the module exports the helper under.
const assertionRethrowHelper = "rethrowAssertionError"

// assertionRethrowErrorClass is the name the module exports the error every failed assertion throws under.
const assertionRethrowErrorClass = "AssertionError"

// assertionRethrowBindingNames are the names a fix gives a `catch` that binds nothing, the first one free.
var assertionRethrowBindingNames = []string{"error", "caughtError", "thrownError"}

// The kinds a finding is counted under, as notes, so a census reads them without a second pass.
const (
	assertionRethrowNeverThrows    = "never throws"
	assertionRethrowWraps          = "throws something else"
	assertionRethrowThrowsOnSome   = "rethrows on some paths"
	assertionRethrowFixDeclinedKey = "no fix"
)

// CorrectnessRequireAssertionRethrow reports a `catch` that can swallow an AssertionError, and its fix opens the
// block with nexus's `rethrowAssertionError` (#5b9m20j, Kirk's ruling from #ygzy8yy step 6).
//
//	invalid: try { save(order); } catch(error) { log(error); }
//	invalid: try { save(order); } catch(error) { throw new HttpError(error); }
//	valid:   try { save(order); } catch(error) { rethrowAssertionError(error); log(error); }
//	valid:   try { save(order); } catch(error) { cleanup(); throw error; }
//
// Every failed assertion in nexus's `Assert` throws an AssertionError, so a catch can tell a broken claim from
// the failure it was written for. A catch that doesn't rethrow one turns a bug into an expected failure: the
// claim broke, and the code carried on as if the network had dropped.
//
// # What a catch must do
//
// One of these. Its first statement is a call to `rethrowAssertionError`, the helper exported from
// `@nexus/source/errors/Assert`, passed the clause's own binding. The call is known by the declaration its callee
// resolves to, through any import alias or a namespace import, never by how the file spells it: a local function
// of the same name is not nexus's, and reports. The helper's module is the file the program maps
// `@nexus/source/errors/Assert` to through its `paths`, which is how every file reaches nexus.
//
// Or every path through its block ends in `throw <its own binding>`, read from the block's control-flow graph
// (control_flow_graph.ExitsOf): control can't run off the end, no `return`, `break`, `continue` or `yield`
// leaves, and every `throw` whose exception leaves the block throws the binding itself. That rethrows an
// AssertionError already. A throw of anything else, a wrap like `throw new HttpError(error)`, doesn't count:
// wrapping turns a broken claim into an expected failure, which is the bug. A call that might throw is the
// callee's exception, not a path the block chose, so `cleanup(); throw error;` rethrows on every path.
//
// A third needs no helper: a catch whose block names the module's AssertionError, by a value reference that
// resolves to the class, an instanceof test or a property read off it, outside any nested function. It handles a
// broken claim on purpose, as Assert.throws does when it marks the failure it caught judged. The reference is
// resolved, so the class imported under another name counts and a local class of the same name doesn't. One
// inside a nested function doesn't count, since the function may never run on the catch's path.
//
// There is no exemption for a `try` that can't reach an assertion. Whether it can depends on every call into
// every other module, so any reading is a guess, and a guess that says "can't" hides a bug. The helper costs
// one call.
//
// # Which files
//
// Every file that isn't test code, read by the shared helpers: a test's name, or a `tests` folder below the
// project root, which the run hands in as the folder rules take it. A test needs
// no helper, since collectAssertionFailures hears an assertion that fails inside a test's work even when code
// swallows it.
//
// And only in a program that has the helper: one whose `paths` map `@nexus/source/errors/Assert` to a file in the
// program that exports `rethrowAssertionError`, the declaration a call is known by. The export is read through the
// checker, the file's module symbol and its exports, never from the text. Every file of any other program is
// declined before a listener runs. With no such module there is no nexus AssertionError for a catch to swallow,
// as in a project that doesn't use nexus, and with a module that doesn't export the helper, a nexus older than
// it, the house's answer can't be written: the fix would import a name that isn't there.
//
// That read is of another file, so the module's files, each by its path and its text, are the rule's program
// fingerprint, and the findings cache replays a file's verdict only while they hold: the run after nexus gains
// the helper judges every file. The text decides the answer because the helper is known only by a declaration
// in the module's own file.
//
// # The finding and its fix
//
// The finding sits on the `catch` keyword, and it is counted under one of three notes: the block never throws,
// it throws something other than its binding, or it rethrows its binding on some paths only.
//
// The fix writes `rethrowAssertionError(<binding>);` as the block's first statement, on a line of its own,
// indented like the block's statements. A block whose first statement shares the brace's line, `catch(error) {
// log(error); }`, becomes `catch(error) {`, the call, and `log(error); }` on lines of their own; the formatter
// moves the closing brace. An empty block becomes three lines. A `catch {}` with no binding gets one,
// `catch(error)`, or the first free name when `error` is already a name in scope or a name the block reads.
//
// It adds the import too. Into an existing value import from the module, at the place
// nexus/consistency-require-sorted-named-imports sorts it to; or as a new declaration where
// structure/consistency-require-organized-imports renders it: among the file's Nexus imports by module path,
// or under a `// Dependencies - Nexus` header above the first group that renders below Nexus, or at the top
// of a file with no imports. Every catch's fix carries the import while the file lacks it, so no catch's import
// rests on another catch's fix landing, as a catch a disable comment covers never does. The imports are one
// insertion at one place, so the fix pass keeps one and refuses the rest, in the same pass as the calls. A catch
// that already opens with an unresolved call to the helper's name, a fix whose import another fix crowded out,
// gets the import alone, so a second run adds no second call.
//
// The fix is declined, and the finding reported without it, where it can't be written safely: a destructured
// binding, the helper's name already bound to something
// else at the catch, or a file that isn't a module, which an import would turn into one.
//
// # Not yet
//
// `promise.catch(handler)` swallows the same way, and joins the rule as its second step, its handler held to
// the same first statement. Until then it is a known gap.
var CorrectnessRequireAssertionRethrow = rule.Rule[ProjectRootOptions]{
	Name: "nexus/correctness-require-assertion-rethrow",

	// The helper is known by the declaration its callee resolves to, and a binding by its symbol.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and whether it exports the
	// helper is a read of that other file, so its text is the program fingerprint.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: assertionRethrowFingerprint,

	// Test files are declined, so is every file of a program without the helper, and a file with no catch has
	// nothing to judge.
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
		judgment := &assertionRethrowJudgment{
			ruleContext: ruleContext,
			modulePaths: mappedModulePaths(
				ruleContext.Program.Options(),
				ruleContext.Program.GetCurrentDirectory(),
				assertionRethrowModule,
			),
			caseSensitive: ruleContext.Program.UseCaseSensitiveFileNames(),
		}
		if !judgment.exportsHelper(mappedModuleFiles(ruleContext.Program, judgment.modulePaths)) {
			// A program with no nexus has no AssertionError to swallow, and one whose nexus predates the helper
			// has no call a catch could open with.
			return nil
		}
		return rule.Listeners{
			ast.KindCatchClause: judgment.check,
		}
	},
}

// assertionRethrowFingerprint is the rule's program fingerprint: the path and text of each file the module's name
// maps to, the files whose exports decide whether any file is judged. The paths that map it are compiler options,
// which the findings key already holds.
func assertionRethrowFingerprint(program rule.Program, _ rule.Given[ProjectRootOptions]) [sha256.Size]byte {
	hash := sha256.New()
	modulePaths := mappedModulePaths(program.Options(), program.GetCurrentDirectory(), assertionRethrowModule)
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
