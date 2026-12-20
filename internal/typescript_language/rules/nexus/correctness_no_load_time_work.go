package nexus

import (
	"crypto/sha256"
	"slices"

	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/module_roots"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages by id, whose wording lives in `policy/messages/correctness-no-load-time-work.json`, each naming
// the shape it refuses.
const (
	noLoadTimeWorkLoop              = "loop"
	noLoadTimeWorkBranch            = "branch"
	noLoadTimeWorkTry               = "try"
	noLoadTimeWorkStatement         = "statement"
	noLoadTimeWorkExpression        = "expression"
	noLoadTimeWorkAssignment        = "assignment"
	noLoadTimeWorkGlobalWrite       = "globalWrite"
	noLoadTimeWorkAwait             = "await"
	noLoadTimeWorkStaticBlock       = "staticBlock"
	noLoadTimeWorkStaticField       = "staticField"
	noLoadTimeWorkDecorator         = "decorator"
	noLoadTimeWorkComputedKey       = "computedKey"
	noLoadTimeWorkExportDefaultCall = "exportDefaultCall"
	noLoadTimeWorkSideEffectImport  = "sideEffectImport"
	noLoadTimeWorkFilledCollection  = "filledCollection"
	noLoadTimeWorkCall              = "call"
)

// noLoadTimeWorkTexts are the rule's messages by id.
var noLoadTimeWorkTexts = func() map[string]policy.MessageHandle {
	texts := map[string]policy.MessageHandle{}
	for _, id := range []string{
		noLoadTimeWorkLoop, noLoadTimeWorkBranch, noLoadTimeWorkTry, noLoadTimeWorkStatement,
		noLoadTimeWorkExpression, noLoadTimeWorkAssignment, noLoadTimeWorkGlobalWrite, noLoadTimeWorkAwait,
		noLoadTimeWorkStaticBlock, noLoadTimeWorkStaticField, noLoadTimeWorkDecorator, noLoadTimeWorkComputedKey,
		noLoadTimeWorkExportDefaultCall, noLoadTimeWorkSideEffectImport, noLoadTimeWorkFilledCollection,
		noLoadTimeWorkCall,
	} {
		texts[id] = policy.MessageOf("nexus/correctness-no-load-time-work", id)
	}
	return texts
}()

// noLoadTimeWorkEntryReasons are the module roots a framework or a runner loads as an entry, whose top level is the
// program's own start: Next's route, layout and page files under an `app` folder, a `pages` route, and a test file
// its runner loads by name.
var noLoadTimeWorkEntryReasons = []module_roots.Reason{
	module_roots.ReasonNextAppRoute,
	module_roots.ReasonNextPagesRoute,
	module_roots.ReasonTest,
}

// CorrectnessNoLoadTimeWork reports work a Nexus or Structure module does when it loads. Its top level only declares,
// so importing a module costs nothing and runs nothing: a bundle that never reads a value drops it, and a program
// that imports a module for one function pays for that function alone (Kirk, #kxbck69).
//
//	invalid: for (const code of codes) { table.set(code, describe(code)); }
//	invalid: realm.hold = programHold;
//	invalid: export const ButtonClassNames = mergeClassNames('a', 'b');
//	invalid: export const Extensions = new Set(Object.keys(MimeTypes));
//	invalid: @Injectable() export class Service {}
//	valid:   export const AccountInputSchema = Schema.input({ name: Schema.string().optional() });
//	valid:   export const Extensions = new Set(['png', 'jpeg']);
//	valid:   export const Button = React.memo(function Button() { return null; });
//
// # What it admits
//
// Declarations: a function, a class with no decorator, a type, an interface, an enum, an import that names bindings,
// an export of declarations or names, and anything ambient. A directive, `'use client'`, is the module's declaration of
// how it is read. Every expression a declaration evaluates at load, a variable's initializer and destructuring
// defaults, an enum member's value, the expression a class extends, a static field's initializer, a computed name,
// `export default`'s value, is walked, and admitted when it runs no call: literals, names, member reads, spreads,
// operators, and an arrow or a function expression, whose body runs only when called. Inside one, these calls only
// declare, each known by the declaration the checker resolves it to, never by its name:
//
//   - The four Api function constructors, `new ApiReadFunction(...)`, `new ApiWriteFunction(...)`,
//     `new ApiReadStreamFunction(...)` and `new ApiWriteStreamFunction(...)`: the class the `new` names, through any
//     alias, is the class of that name its own module of Nexus's api folder declares.
//   - React's `memo`, `forwardRef` and `createContext`, and Next's `dynamic`, which declares a component its loader
//     fills on first render, each resolved to its declaration in the package's installed types.
//   - A call whose resolved signature declares, in a return type written on its declaration and never one inferred,
//     a declaration: a class carrying the declaration marker, `implements DeclarationInterface`, on its own list or up
//     its `extends` chain, `this` among them, an interface extending the marker, or the marker itself, read through
//     the identity nexus/consistency-require-constant-casing reads it by (type_checking.DeclarationMarker); a union
//     whose every member is one, `AccessType`; or an intersection with a member that is one,
//     `GraphQlDocumentFunctionType & DeclarationInterface`. This is the one way a builder is admitted: Nexus's Schema
//     builders and their chained `.optional()` and `.merge(...)` pass as their schema classes carry the marker
//     through BaseSchema, and `.parse(value)`, answering a value, does the schema's work. So `Api.route(...)`, a kind
//     builder or `defineCapability(...)` is admitted once its return type says it makes a declaration.
//   - A `new Map`, `new Set`, `new WeakMap` or `new WeakSet` of the default library given nothing, or one array
//     literal of entries.
//   - The default library's `Symbol('...')` and `Symbol.for('...')` given one string literal, which make an
//     identity, and `Object.freeze(...)` of an object or array literal, which touches nothing but the fresh value.
//   - A helper whose own body only answers its parameter or undefined, proven from that body read through the checker:
//     its parameters plain names with no default, and its body one `return` of a parameter, `undefined` or `void 0`,
//     or nothing. A body answering a function proven the same way counts, so the function that call answers is a
//     no-op too: `objectKeyList<T>()([...])`. Today these are Nexus's sameAsEnglish, untranslated, typeOnly and
//     objectKeyList; a helper that logs, copies or reads anything first is refused.
//
// The arguments of an admitted call are walked like any initializer, so `Schema.object({ at: parse(text) })` is
// refused at `parse`.
//
// # What it refuses
//
// Each with a message naming its shape, and none with a fix, since where the work goes is the author's choice:
//
//   - a loop, an `if` or `switch`, a `try`, and any other statement that runs, a block, a `throw` (statement);
//   - an expression statement (expression), but an assignment or `++`, `--` and `delete` (assignment), a write
//     through the global object, `globalThis`, `window`, `self` or `global` as the platforms' types declare them
//     (globalWrite), and an `await` (await), each named for itself;
//   - an assignment, a write to the global object or an `await` inside an initializer;
//   - a class's static block (staticBlock), and a static field whose initializer runs a call it doesn't admit
//     (staticField);
//   - a decorator on a class, a member or a parameter, since each runs when its class is defined (decorator);
//   - a computed key whose expression runs a call (computedKey);
//   - `export default` of a call, a `new` or a tagged template it doesn't admit (exportDefaultCall);
//   - an import that names no binding, `import './x'`, whose only purpose is the other module's work at load
//     (sideEffectImport). A stylesheet's, `import './styles.css'`, is admitted;
//   - a Map, Set, WeakMap or WeakSet filled from anything but an array literal of entries (filledCollection);
//   - any other call, `new`, tagged template, dynamic `import()` or JSX element, wherever it runs at load (call).
//
// One finding per refused statement, and one per outermost refused call in a declaration's expressions, so a call
// nested in another's arguments is the outer one's work.
//
// # Which files
//
// Every module but an entry, whose top level is its program's start rather than a module's: Next's route, layout and
// page files and a `pages` route, and a test file its runner loads by name, each read from module_roots, the shared
// knowledge of which files a framework or a runner loads with no importer; a worker's `main`, read from its wrangler
// config (rule.OptionsBase.Workers); and Nexus's Test module, the entry of every test file, whose tripwires must be
// installed before a test file's own top level runs, that one file by the name the program's `paths` give it, as
// nexus/testing-require-static-registration finds it, and not its folder. A declaration file emits nothing.
//
// # Which programs
//
// It is registered and named in no set until Nexus and Structure read 0, #jhcxsc3: their waves take the libraries to
// zero with the rule, and then it is turned on at error in the sets that judge Nexus, Phi's nexus-project and
// Structure from their own roots (library_sets.Ons), and in no consumer set.
var CorrectnessNoLoadTimeWork = rule.Rule[WorkersOptions]{
	Name: "nexus/correctness-no-load-time-work",

	// Each admitted call is known by the declaration the checker resolves it to, and each helper by its body read
	// through the checker.
	NeedsTypeChecker: true,

	// The Api modules and the Test module are where the program's `paths` map their names, and an entry file is
	// measured from the project root, both compiler options; React's and Next's declarations are files the compiler
	// found in node_modules; and the collections, Symbol and Object are the default library's. The workers' entries
	// come from the run, so the fingerprint holds them.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	ProgramFingerprint: noLoadTimeWorkFingerprint,

	// It judges the file's top-level statements in Run, and an entry or a declaration file has none it judges.
	NoListener: rule.NoListenerAnswersInRun,

	Run: func(ruleContext rule.Context, options rule.Given[WorkersOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil ||
			ruleContext.SourceFile.IsDeclarationFile || noLoadTimeWorkIsEntry(ruleContext, options) ||
			noLoadTimeWorkIsTestModule(ruleContext, ruleContext.Program) {
			return nil
		}
		judgment := newNoLoadTimeWorkJudgment(ruleContext, ruleContext.Program)
		judgment.judgeStatements(ruleContext.SourceFile.Statements.Nodes)
		return nil
	},
}

// noLoadTimeWorkIsEntry says whether the context's file is an entry: a worker's `main`, or a module root module_roots
// names a framework's route or a runner's test.
func noLoadTimeWorkIsEntry(ruleContext rule.Context, options rule.Given[WorkersOptions]) bool {
	fileName := ruleContext.SourceFile.FileName().AsString()
	if settings, configured := options.Read(); configured {
		for _, worker := range settings.Workers {
			if worker.Entry == fileName {
				return true
			}
		}
	}
	_, reason := module_roots.Build(ruleContext.ProjectRoot(), nil).IsRoot(fileName)
	return slices.Contains(noLoadTimeWorkEntryReasons, reason)
}

// noLoadTimeWorkIsTestModule says whether the context's file is Nexus's Test module, the one file each of its modules'
// names maps to, as nexus/testing-require-static-registration finds it (testingRequireStaticRegistrationModules).
func noLoadTimeWorkIsTestModule(ruleContext rule.Context, program rule.Program) bool {
	fileName := ruleContext.SourceFile.FileName().AsString()
	return slices.ContainsFunc(testingRequireStaticRegistrationModules, func(module string) bool {
		modulePaths := mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), module)
		return mapped_module.IsFile(modulePaths, program.UseCaseSensitiveFileNames(), fileName)
	})
}

// noLoadTimeWorkFingerprint is the rule's program fingerprint: the path of each worker's entry the run found, the one
// fact its verdict reads beyond the file, its types and the compiler options.
func noLoadTimeWorkFingerprint(program rule.Program, options rule.Given[WorkersOptions]) [sha256.Size]byte {
	entries := []string{}
	if settings, configured := options.Read(); configured {
		for _, worker := range settings.Workers {
			entries = append(entries, rule.FingerprintPath(program, worker.Entry))
		}
	}
	slices.Sort(entries)
	hash := sha256.New()
	for _, entry := range entries {
		hash.Write([]byte(entry))
		hash.Write([]byte{0})
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}
