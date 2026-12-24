package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/module_roots"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// environmentModule is the module Nexus's entering function lives in, as every Enter module imports it.
const environmentModule = "@nexus/source/environment/Environment"

// enteringFunctionName is the function Environment.ts exports that enters an environment as the program's.
const enteringFunctionName = "enterEnvironment"

// enterBuildEnvironmentModule is the module a project's build has each file Next starts import first, by that name. It
// enters nothing itself: each bundle aliases the name to the Enter module for the bundle's world.
const enterBuildEnvironmentModule = "@nexus/source/environment/EnterBuildEnvironment"

// enterModuleOutsideEntryText is the rule's message, whose wording lives in
// `policy/messages/typescript/correctness-no-enter-module-outside-entry.json`.
var enterModuleOutsideEntryText = policy.MessageOf("nexus/correctness-no-enter-module-outside-entry",
	"enterOutsideEntry")

// CorrectnessNoEnterModuleOutsideEntry reports an import of an Enter module from a file that is no entry.
// Entering is order-dependent work, the kind nexus/correctness-no-load-time-work exists to refuse: an Enter module
// imported from product code would make which environment the program enters depend on which module happened to load
// first, which is how a build's environment once ended up inside Nexus's Environment.ts (#kpfs3f6).
//
//	invalid: // source/orders/Orders.ts
//	         import '@nexus/source/environment/EnterNodeEnvironment';
//	valid:   // workers/orders/OrdersWorkerMain.ts, a Worker's main
//	         import '@nexus/source/environment/EnterCloudflareWorkerEnvironment';
//	valid:   // source/environment/EnterProjectNodeEnvironment.ts, itself an Enter module
//	         import '@nexus/source/environment/EnterNodeEnvironment';
//
// # Which modules enter
//
// An Enter module is told by what it does, never by its name: a module whose top level calls Nexus's entering function,
// `enterEnvironment` from `@nexus/source/environment/Environment`, known by the symbol the checker resolves the call
// to, anywhere the module's load runs it, inside a top-level `if` among them, and not in a function it defines. That
// covers Nexus's own, EnterNodeEnvironment, EnterCloudflareWorkerEnvironment, EnterWebBrowserEnvironment and
// EnterTestEnvironment, and Structure's EnterProject modules alike.
//
// One more is an Enter module by its mapped identity: `@nexus/source/environment/EnterBuildEnvironment`, the module a
// project's build has each file Next starts import, found by the name the program's `paths` map. It enters nothing on
// its own, and every bundle aliases it to an Enter module for the bundle's world, so a module importing it enters that
// world as it loads.
//
// # Who may import one
//
// Every import that loads an Enter module is judged, since each evaluates it as the importer loads: a side-effect
// import, `import '...'`, one that binds a name, a value re-export, `import x = require(...)` and `import()` of a
// literal specifier, through the compiler's own list of a file's imports. Only what the compiler erases loads
// nothing and is skipped, read as nexus/correctness-no-load-time-work reads it (noLoadTimeWorkErases): an
// `import type`, an `export type ... from`, and an import naming only bindings marked `type`, unless the program
// sets `verbatimModuleSyntax`. Such an import is left alone in:
//
//   - an entry, as nexus/correctness-no-load-time-work tells one by how it is started (noLoadTimeWorkEntries): Next's
//     route, layout and page files, a test file, a Worker's main, a file a package.json starts or preloads, a test
//     preload and Nexus's Test module among them, a script, and a module only an entry imports bare;
//   - any other file module_roots knows a framework or a tool loads by name with no importer (module_roots.Set.IsRoot):
//     Next's middleware, proxy, instrumentation and instrumentation-client, and a build configuration such as the
//     LintConfiguration.ts ESLint loads by `--config`. module_roots spares those by name wherever they sit, which errs
//     toward a file being an entry, so toward a missed finding;
//   - test material (test_material.IsTestMaterial): a test, a scenes file, or any file in a `tests` folder,
//     fixtures and helpers alike, which take a test's allowances (Kirk, Dec 18), as a fixture handed to a
//     bundler by path stands in for an entry;
//   - another Enter module, as Structure's EnterProject modules build on Nexus's environments.
//
// A program's main that is also imported for its functions, `if (Process.isEntryPoint(import.meta.url))` beside its
// exports, is no entry by any of these, and is reported: whatever imports it for a function enters an environment.
//
// # A known gap
//
// module_roots spares `middleware.ts`, `proxy.ts` and the other project entries by name wherever they sit, so a module
// deep in the tree named like one may import an Enter module unreported. Telling them by where they sit, as
// next_js.ProjectEntryAt does, would close it, at the cost of a second reading of which files module_roots knows.
//
// # Which programs
//
// Only one whose Nexus has the entering function: its `paths` map `@nexus/source/environment/Environment` to a file
// that exports `enterEnvironment`, read through the checker by name. The file's text is in the fingerprint, with the
// entries.
var CorrectnessNoEnterModuleOutsideEntry = rule.Rule[WorkersOptions]{
	Name: "nexus/correctness-no-enter-module-outside-entry",

	// The entering function is known by the symbol a call resolves to.
	NeedsTypeChecker: true,

	// Which files are entries reads what nexus/correctness-no-load-time-work reads for them, the program's `paths`,
	// every file's imports and the package.json files among them, and whether Environment.ts exports the entering
	// function is a read of that file. Where each of the file's own imports resolves is the file's module resolution,
	// and whether the file it names enters is read through the checker, in the file's import closure.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: enterModuleOutsideEntryFingerprint,
	TypeReach:          rule.TypeReachShapes,

	// It judges the file's top-level imports in Run.
	NoListener: rule.NoListenerAnswersInRun,

	Run: func(ruleContext rule.Context, options rule.Given[WorkersOptions]) rule.Listeners {
		if ruleContext.Program == nil || ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil ||
			ruleContext.SourceFile.IsDeclarationFile {
			return nil
		}
		program := ruleContext.Program
		sourceFile := ruleContext.SourceFile
		verbatim := program.Options().VerbatimModuleSyntax.IsTrue()
		var loads []*ast.Node
		for _, specifier := range sourceFile.Imports() {
			if specifier == nil || !ast.IsStringLiteralLike(specifier) {
				continue
			}
			written := noLoadTimeWorkImportOf(sourceFile, specifier.Parent, verbatim)
			if (written.static || written.dynamic) && !written.typeOnly {
				loads = append(loads, specifier)
			}
		}
		if len(loads) == 0 {
			return nil
		}
		entering := mapped_module.Export(program, ruleContext.TypeChecker, environmentModule, enteringFunctionName,
			ast.SymbolFlagsValue)
		if entering == nil {
			return nil
		}
		var entered []*ast.Node
		for _, specifier := range loads {
			resolved := program.ResolveModule(sourceFile, specifier)
			if !resolved.IsResolved() {
				continue
			}
			target := program.GetSourceFileForResolvedModule(resolved.ResolvedFileName)
			if target != nil && target != sourceFile &&
				(enters(ruleContext.TypeChecker, entering, target) || isBuildEnterModule(program, target)) {
				entered = append(entered, specifier)
			}
		}
		if len(entered) == 0 || enterModuleOutsideEntryMayEnter(ruleContext, options, entering) {
			return nil
		}
		for _, specifier := range entered {
			ruleContext.ReportNode(enterModuleOutsideEntryReported(specifier), rule.Message{
				Id: enterModuleOutsideEntryText.Id,
				Description: enterModuleOutsideEntryText.Render(map[string]string{
					"module": specifier.Text(),
				}),
			})
		}
		return nil
	},
}

// enterModuleOutsideEntryReported is the node a finding is reported on for the specifier of an import that loads an
// Enter module: the statement that holds it, an `import x = require(...)` for its `require`, or the `import()` call.
func enterModuleOutsideEntryReported(specifier *ast.Node) *ast.Node {
	holder := specifier.Parent
	if holder.Kind == ast.KindExternalModuleReference && holder.Parent != nil {
		return holder.Parent
	}
	return holder
}

// enterModuleOutsideEntryMayEnter says whether the rule's file may import an Enter module: an entry, test material,
// a file module_roots knows is loaded by name, or an Enter module itself.
func enterModuleOutsideEntryMayEnter(
	ruleContext rule.Context,
	options rule.Given[WorkersOptions],
	entering *ast.Symbol,
) bool {
	sourceFile := ruleContext.SourceFile
	if noLoadTimeWorkEntriesFor(ruleContext.Program, options).isEntry(sourceFile) {
		return true
	}
	if test_material.IsTestMaterial(sourceFile.FileName().AsString(), ruleContext.FilePathFromRoot(),
		ruleContext.TestsRoutes()) {
		return true
	}
	if root, _ := module_roots.Build(ruleContext.ProjectRoot(), nil).IsRoot(sourceFile.FileName().AsString()); root {
		return true
	}
	return enters(ruleContext.TypeChecker, entering, sourceFile) || isBuildEnterModule(ruleContext.Program, sourceFile)
}

// isBuildEnterModule says whether a file is one the program's `paths` map EnterBuildEnvironment's name to, the module
// every bundle aliases to an Enter module.
func isBuildEnterModule(program rule.Program, file *ast.SourceFile) bool {
	modulePaths := mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), enterBuildEnvironmentModule)
	return mapped_module.IsFile(modulePaths, program.UseCaseSensitiveFileNames(), file.FileName().AsString())
}

// enters says whether a module's load calls the entering function: a call at its top level, in any statement or
// declaration its load evaluates, but not in a function or class body it defines, whose callee the checker resolves,
// through any import alias, to entering itself.
func enters(typeChecker *checker.Checker, entering *ast.Symbol, file *ast.SourceFile) bool {
	found := false
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if found || node == nil {
			return found
		}
		if ast.IsFunctionLike(node) || ast.IsClassLike(node) {
			return false
		}
		if node.Kind == ast.KindCallExpression {
			callee := typeChecker.GetSymbolAtLocation(ast.SkipParentheses(node.Expression()))
			if callee != nil && callee.Flags()&ast.SymbolFlagsAlias != 0 {
				callee = checker.SkipAlias(callee, typeChecker)
			}
			if callee == entering {
				found = true
				return true
			}
		}
		return node.ForEachChild(visit)
	}
	for _, statement := range file.Statements.Nodes {
		if visit(statement) {
			return true
		}
	}
	return found
}

// enterModuleOutsideEntryFingerprint is the rule's program fingerprint: the program's entries, as
// nexus/correctness-no-load-time-work's fingerprint holds them, and each file the Environment module's name maps to,
// and everything those files import, whose exports say whether the program is judged.
func enterModuleOutsideEntryFingerprint(program rule.Program, options rule.Given[WorkersOptions]) [sha256.Size]byte {
	hash := sha256.New()
	entries := noLoadTimeWorkFingerprint(program, options)
	hash.Write(entries[:])
	environment := mapped_module.FilesContentFingerprint(program, []string{environmentModule})
	hash.Write(environment[:])
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}
