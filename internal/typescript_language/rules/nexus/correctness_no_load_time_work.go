package nexus

import (
	"crypto/sha256"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages by id, whose wording lives in
// `policy/messages/typescript/correctness-no-load-time-work.json`, each naming the shape it refuses.
const (
	noLoadTimeWorkLoop             = "loop"
	noLoadTimeWorkBranch           = "branch"
	noLoadTimeWorkTry              = "try"
	noLoadTimeWorkStatement        = "statement"
	noLoadTimeWorkExpression       = "expression"
	noLoadTimeWorkWrite            = "write"
	noLoadTimeWorkAwait            = "await"
	noLoadTimeWorkStaticBlock      = "staticBlock"
	noLoadTimeWorkSideEffectImport = "sideEffectImport"
)

// noLoadTimeWorkTexts are the rule's messages by id.
var noLoadTimeWorkTexts = func() map[string]policy.MessageHandle {
	texts := map[string]policy.MessageHandle{}
	for _, id := range []string{
		noLoadTimeWorkLoop, noLoadTimeWorkBranch, noLoadTimeWorkTry, noLoadTimeWorkStatement,
		noLoadTimeWorkExpression, noLoadTimeWorkWrite, noLoadTimeWorkAwait, noLoadTimeWorkStaticBlock,
		noLoadTimeWorkSideEffectImport,
	} {
		texts[id] = policy.MessageOf("nexus/correctness-no-load-time-work", id)
	}
	return texts
}()

// CorrectnessNoLoadTimeWork reports a statement that does work at a Nexus or Structure module's top level. A module
// declares, so importing one for a single function starts nothing else: no table filled, no global written, no other
// module run for its effects (Kirk, #kxbck69).
//
//	invalid: for (const code of codes) { table.set(code, describe(code)); }
//	invalid: realm.hold = programHold;
//	invalid: registerOrders();
//	invalid: export const Holds = (globalThis[holdKey] ??= new Set());
//	invalid: import './registerOrders';
//	valid:   export const ButtonClassNames = mergeClassNames('a', 'b');
//	valid:   export const count = () => { calls += 1; };
//	valid:   import './orders.css';
//
// # What it refuses
//
// At a module's top level, and in a namespace's body, which runs with it, each with a message naming its shape and
// no fix, since where the work goes is the author's choice:
//
//   - an expression statement (expression): a call, an immediately called function, `void f()`, `map.set(...)`; but
//     an assignment, a compound assignment, `++`, `--` and `delete`, a member write such as `realm[key] = x` among
//     them, are named as a write (write), and an `await` as itself (await);
//   - a loop (loop), an `if` but the entry's guard below or a `switch` (branch), a `try` (try), and any other
//     statement that runs, a bare block, a labeled statement, a `throw` (statement);
//   - a top-level `await`, wherever it is written outside a function (await);
//   - a class's static block, in a class declared at the top level or one a declaration's value defines
//     (staticBlock), but one that only binds functions, below;
//   - a write anywhere a declaration evaluates when the module loads (write): a variable's initializer and its
//     destructuring defaults, an enum member's value, a class's `extends`, decorators, computed names and static
//     fields, and `export default`'s value. So `const x = (globalThis[key] ??= new Set())` is refused. A function the
//     value defines runs only when called, so a write in its body passes: `const f = () => { count += 1; }`;
//   - an import that names no binding, `import './x'`, whose only purpose is the other module's work at load
//     (sideEffectImport). A stylesheet's, `import './styles.css'`, is the page's styles, and passes.
//
// # What it admits
//
// Every declaration: an import naming bindings, an export, a function, a class with no static block, an interface, a
// type, an enum, and a `const`, `let` or `var` with any initializer, a call included, so long as it writes nothing.
// What a call does is its own module's to answer for. A directive, `'use client'`, and anything ambient run nothing.
//
// A static block that only binds functions is admitted: every statement in it, and it holds at least one, is
// `name = function (...) {...}` or `name = (...) => ...`, parentheses allowed, where name resolves by symbol to a
// module-scope `let` this file declares with no initializer and writes nowhere else. Running it calls nothing, and
// it is the one place a module can reach a private constructor to hand out the maker that checks its fields:
//
//	let durationOf: (fields: Fields) => Duration;
//	export class Duration {
//	    private constructor(readonly fields: Fields) {}
//	    static {
//	        durationOf = (fields) => new Duration(fields);
//	    }
//	}
//
// A call in the block, a write to anything else, a `let` with an initializer or written a second time, a `const`'s
// property, or a variable declared in a function is a static block like any other.
//
// One statement that runs is admitted, its block unjudged: `if (import.meta.main) { ... }` with no `else`, since node
// runs the block only when the module is the process's entry, so a module imported for its declarations runs nothing
// there. A condition that reads anything more, `import.meta.main && ready`, or an `else` is a branch like any other.
//
// # Which files
//
// Every module but an entry, whose top level is its program's start rather than a module's work. Each entry is told
// by how it is started, never by its name (noLoadTimeWorkEntries):
//
//   - Next's route, layout and page files and a `pages` route, and a test file its runner loads by name, each read
//     from module_roots, the shared knowledge of which files a framework or a runner loads with no importer;
//   - the files Next starts from the project's root or its `src` folder, `instrumentation`, `middleware`, `proxy` and
//     `instrumentation-client` (next_js.ProjectEntryAt);
//   - a worker's `main`, read from its wrangler config (rule.OptionsBase.Workers);
//   - a file a package.json of the project names as its `bin`, `main` or `exports`, a script's direct target, in any
//     script, `postinstall` among them, or a module a script preloads with node's `--import` or `--require`, on its
//     command line or in `NODE_OPTIONS` (module_roots.PackageEntries);
//   - Nexus's Test module, the entry of every test file, whose tripwires must be in place before a test file's own
//     top level runs: that one file, by the name the program's `paths` give it, as
//     nexus/testing-require-static-registration finds it, and not its folder;
//   - a script, by its structure: a file that exports nothing, no export declaration, `export =`, `export default` or
//     exported declaration, and that no module imports statically, by name, bare, by a re-export or by `import x =
//     require(...)`. Nothing loads it as a dependency, so it runs only because something starts it on purpose: a
//     spawned main, a launcher, a preload whose `--import` is written in code, a generated script;
//   - a scenes file (test_material.IsScenesFile) that no module imports for a value: Structure's scene harness
//     compiles it by path into the page a browser test runs, so its top level is that page's start, and its test
//     reads it with `import type`, which emits nothing. An `import type`, an `export type`, a type's `import('./x')`
//     and an import or re-export whose every binding is marked `type` emit nothing, the last but under
//     `verbatimModuleSyntax`, which keeps it as `import {} from`. Any other import of it, by name, bare, a re-export
//     or an `import()`, loads it as a module, and it is judged;
//   - a module every importer of which starts it from an entry, by a bare import or by `import(...)` of a literal
//     specifier, awaited or not, followed through such modules: its top level is the work the entry starts it for, as
//     Test.ts and StewardPreload start EnterTestEnvironment. One imported for a binding anywhere is a module like any
//     other.
//
// A declaration file emits nothing, so it runs nothing.
//
// # Which programs
//
// On at error in the sets that judge Nexus, Phi's nexus-project and Structure from their own roots
// (library_sets.Ons), and in no consumer set.
var CorrectnessNoLoadTimeWork = rule.Rule[WorkersOptions]{
	Name: "nexus/correctness-no-load-time-work",

	// Which files are entries reads the program's `paths` for the Test module, the project root for module_roots and
	// the package.json files, every file's imports and where each resolves, and the package.json files themselves,
	// read through the program's file system. The fingerprint holds the entries that reading finds.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: noLoadTimeWorkFingerprint,
	TypeReach:          rule.TypeReachShapes,

	// A static block that only binds functions is admitted by the symbol each name it writes resolves to, and every
	// other write in the file is counted by symbol too, so a namespace's `let` or a parameter of the same name is never
	// taken for the module's.
	NeedsTypeChecker: true,

	// It judges the file's top-level statements in Run, and an entry or a declaration file has none it judges.
	NoListener: rule.NoListenerAnswersInRun,

	Run: func(ruleContext rule.Context, options rule.Given[WorkersOptions]) rule.Listeners {
		if ruleContext.Program == nil || ruleContext.SourceFile == nil || ruleContext.SourceFile.IsDeclarationFile {
			return nil
		}
		if noLoadTimeWorkEntriesFor(ruleContext.Program, options).isEntry(ruleContext.SourceFile) {
			return nil
		}
		judgment := noLoadTimeWorkJudgment{ruleContext: ruleContext}
		judgment.judgeStatements(ruleContext.SourceFile.Statements.Nodes)
		return nil
	},
}

// noLoadTimeWorkFingerprint is the rule's program fingerprint: every entry of the program, by path, the one fact a
// file's verdict reads beyond the file. An edit that adds an importer, changes a package.json's scripts or moves a
// worker's `main` moves it only when the entries change.
func noLoadTimeWorkFingerprint(program rule.Program, options rule.Given[WorkersOptions]) [sha256.Size]byte {
	hash := sha256.New()
	for _, entry := range noLoadTimeWorkEntriesFor(program, options).names {
		hash.Write([]byte(rule.FingerprintPath(program, entry)))
		hash.Write([]byte{0})
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}
