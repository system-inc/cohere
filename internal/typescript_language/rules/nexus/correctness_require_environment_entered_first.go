package nexus

import (
	"crypto/sha256"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/settings/workerd"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// The modules the fix writes, each by the name a Worker's main imports it as: Nexus's Enter module for a Worker's
// world, and Base's preload, which prepares a Worker and, where it imports that Enter module first, enters for it.
const (
	enterCloudflareWorkerEnvironmentModule = "@nexus/source/environment/EnterCloudflareWorkerEnvironment"
	workerPreloadModule                    = "@base/source/foundation/startup/WorkerPreload"
)

// environmentEnteredFirstText is the rule's message, whose wording lives in
// `policy/messages/typescript/correctness-require-environment-entered-first.json`.
var environmentEnteredFirstText = policy.MessageOf("nexus/correctness-require-environment-entered-first", "workerMain")

// CorrectnessRequireEnvironmentEnteredFirst reports a Worker's main that doesn't enter its environment first. Nexus's
// Environment.ts finds no environment of its own: a program enters one by importing an Enter module before any other
// module, so the environment's imports load as part of the main, never partway through Nexus's own load (#kpfs3f6). A
// main that forgets has every capability it asks refuse at runtime, and that is a fact of the file's structure lint
// sees before the runtime does.
//
//	invalid: // workers/orders/OrdersWorkerMain.ts, a Worker's main
//	         import { OrdersRoutes } from '@project/source/orders/OrdersRoutes';
//	         fix: // Dependencies - Nexus
//	              import '@nexus/source/environment/EnterCloudflareWorkerEnvironment';
//	valid:   import '@nexus/source/environment/EnterCloudflareWorkerEnvironment';
//	         import { OrdersRoutes } from '@project/source/orders/OrdersRoutes';
//	valid:   // where WorkerPreload.ts imports that Enter module first
//	         import '@base/source/foundation/startup/WorkerPreload';
//	         import { OrdersRoutes } from '@project/source/orders/OrdersRoutes';
//
// # Which files
//
// A Worker's main, read from its wrangler config (rule.OptionsBase.Workers), which workerd starts on its own. A
// container's main runs under Node's launcher, which enters first already, and is no Worker's main. A file Next starts
// is none either: a project's build puts the import that enters first in each, so the rule says nothing of one,
// whether it writes the import itself or not.
//
// # What it asks
//
// The file's first statement that loads a module, an import declaration, a re-export from a module or an
// `import x = require(...)`, after any directive prologue and comments, is a side-effect import, one that binds
// nothing, of one of two:
//
//   - the Enter module itself, `@nexus/source/environment/EnterCloudflareWorkerEnvironment`;
//   - a module whose own first statement that loads a module is a side-effect import of the Enter module, as Base's
//     WorkerPreload is. It is told by what it does, never by its name, so a preload that doesn't enter is no way in.
//     One step and no more: a module that enters through a second one is reported, so a reader opens one file to see
//     the environment entered.
//
// A declaration the compiler erases loads nothing, so it is never the first: `import type`, `export type ... from`,
// and one naming only bindings marked `type`, unless the program sets `verbatimModuleSyntax`, which keeps that last one
// as a load, read as nexus/correctness-no-load-time-work reads them (noLoadTimeWorkErases).
//
// Each import is told by the file it loads, so a relative path enters as an alias does. First, rather than anywhere, is
// the one position that needs no argument and stays right as the file grows.
//
// # The fix
//
// The import is written as the file's first, under its group's header, above the first statement that loads a module
// and the comments on the lines over it, below a description a blank line sets apart. It is Base's WorkerPreload where
// the program has one that enters, so a main says one line, and the Enter module otherwise. A side-effect import is a
// barrier structure/consistency-require-organized-imports keeps where it's written, so the next run's organizer and
// formatter leave it there. No fix where an import further down enters already, since a second would load nothing and
// moving the first is the author's, or where the file is a script, whose top-level names an import would make a
// module's.
//
// # Which programs
//
// Only one whose Nexus has the Enter module, found by the name the program's `paths` map, as
// nexus/correctness-require-instant finds Instant, so a program on an older Nexus is never told to import a module its
// Nexus lacks.
var CorrectnessRequireEnvironmentEnteredFirst = rule.Rule[WorkersOptions]{
	Name: "nexus/correctness-require-environment-entered-first",

	// Where the program's Nexus keeps the Enter module is where its `paths` map the module's name, a compiler option,
	// and whether a file sits there. Which file a main's import loads is the main's own module resolution, whose key
	// holds the statements of each file it imports, so an edit to a preload judges the main again. Base's preload is
	// one the fix names where the main doesn't import it, so the fingerprint holds whether it enters, with the mains
	// the run's wrangler configs name.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: environmentEnteredFirstFingerprint,
	TypeReach:          rule.TypeReachShapes,

	// It judges the file's statements in Run, and a file that is no Worker's main has none it judges.
	NoListener: rule.NoListenerAnswersInRun,

	Run: func(ruleContext rule.Context, options rule.Given[WorkersOptions]) rule.Listeners {
		if ruleContext.Program == nil || ruleContext.SourceFile == nil || ruleContext.SourceFile.IsDeclarationFile ||
			!isWorkerMain(ruleContext.Program, ruleContext.SourceFile.FileName().AsString(), options) ||
			!mapped_module.ProgramHas(ruleContext.Program, enterCloudflareWorkerEnvironmentModule) {
			return nil
		}
		judgeEnvironmentEnteredFirst(ruleContext)
		return nil
	},
}

// judgeEnvironmentEnteredFirst reports the main when its first statement that loads a module doesn't enter, with the
// fix that writes an import that does where one is safe.
func judgeEnvironmentEnteredFirst(ruleContext rule.Context) {
	sourceFile := ruleContext.SourceFile
	entering := environmentEnteringOf(ruleContext.Program)
	first := entering.firstModuleLoad(sourceFile)
	if first != nil && entering.enters(sourceFile, first) {
		return
	}
	module := entering.moduleToImport()
	message := rule.Message{
		Id: environmentEnteredFirstText.Id,
		Description: environmentEnteredFirstText.Render(map[string]string{
			"file": strings.TrimPrefix(
				rule.PathFromRoot(rule.ProjectRoot(ruleContext.Program), sourceFile.FileName().AsString()), "/"),
			"module": module,
		}),
	}
	reported := core.NewTextRange(0, 0)
	if first != nil {
		reported = rule.TokenRange(sourceFile, first)
	}
	fix, fixable := entryEnterFix(ruleContext, entering, first, module)
	if !fixable {
		ruleContext.ReportRange(reported, message)
		return
	}
	ruleContext.ReportRangeWithFixes(reported, message, fix)
}

// entryEnterFix writes the import of module as the file's first, under its group's header, and false where an import
// further down enters already or the file is a script.
func entryEnterFix(
	ruleContext rule.Context,
	entering environmentEntering,
	first *ast.Node,
	module string,
) (rule.Fix, bool) {
	sourceFile := ruleContext.SourceFile
	if slices.ContainsFunc(sourceFile.Statements.Nodes, func(statement *ast.Node) bool {
		return entering.enters(sourceFile, statement)
	}) {
		ruleContext.Note("no fix: an import below another enters already")
		return rule.Fix{}, false
	}
	if !ast.IsExternalModule(sourceFile) {
		ruleContext.Note("no fix: a script, which an import would make a module")
		return rule.Fix{}, false
	}
	position := firstStatementInsertion(ruleContext)
	if first != nil {
		position = insertionAboveStatement(ruleContext, first)
	}
	header := imports.OrganizedGroupHeader(imports.PathAliasesFor(ruleContext).HeadingOf(module))
	return rule.ReplaceRange(core.NewTextRange(position, position), header+"\nimport '"+module+"';\n\n"), true
}

// isWorkerMain says whether the file is a `main` one of the run's wrangler configs names.
func isWorkerMain(program rule.Program, fileName string, options rule.Given[WorkersOptions]) bool {
	settings, configured := options.Read()
	if !configured {
		return false
	}
	return slices.ContainsFunc(settings.Workers, func(worker workerd.Worker) bool {
		return worker.Entry == fileName ||
			(!program.UseCaseSensitiveFileNames() && strings.EqualFold(worker.Entry, fileName))
	})
}

// environmentEntering tells which of a program's imports enter a Worker's environment.
type environmentEntering struct {
	program rule.Program
	// enterPaths are where the program's `paths` map the Enter module's name.
	enterPaths []string
	// verbatim is the program's `verbatimModuleSyntax`, under which fewer imports are erased.
	verbatim bool
}

// environmentEnteringOf is program's.
func environmentEnteringOf(program rule.Program) environmentEntering {
	return environmentEntering{
		program: program,
		enterPaths: mapped_module.Paths(program.Options(), program.GetCurrentDirectory(),
			enterCloudflareWorkerEnvironmentModule),
		verbatim: program.Options().VerbatimModuleSyntax.IsTrue(),
	}
}

// enters says whether statement, one of file's, is a side-effect import that enters: of the Enter module, or of a
// module that itself enters first.
func (entering environmentEntering) enters(file *ast.SourceFile, statement *ast.Node) bool {
	loaded := entering.loadedBare(file, statement)
	return loaded != nil && (entering.isEnterModule(loaded) || entering.entersFirst(loaded))
}

// entersFirst says whether the first statement of file that loads a module is a side-effect import of the Enter module
// itself.
func (entering environmentEntering) entersFirst(file *ast.SourceFile) bool {
	first := entering.firstModuleLoad(file)
	if first == nil {
		return false
	}
	loaded := entering.loadedBare(file, first)
	return loaded != nil && entering.isEnterModule(loaded)
}

// isEnterModule says whether file is one the Enter module's name maps to.
func (entering environmentEntering) isEnterModule(file *ast.SourceFile) bool {
	return mapped_module.IsFile(entering.enterPaths, entering.program.UseCaseSensitiveFileNames(),
		file.FileName().AsString())
}

// loadedBare is the program's file a side-effect import loads, `import './x'`, and nil for any other statement or one
// that resolves to no file of the program.
func (entering environmentEntering) loadedBare(file *ast.SourceFile, statement *ast.Node) *ast.SourceFile {
	if !noLoadTimeWorkIsBareImport(statement) {
		return nil
	}
	resolved := entering.program.ResolveModule(file, statement.AsImportDeclaration().ModuleSpecifier)
	if !resolved.IsResolved() {
		return nil
	}
	return entering.program.GetSourceFileForResolvedModule(resolved.ResolvedFileName)
}

// moduleToImport is the name a main is told to import: Base's preload where the program has one that enters first, and
// the Enter module otherwise.
func (entering environmentEntering) moduleToImport() string {
	preloads := mapped_module.Files(entering.program, mapped_module.Paths(entering.program.Options(),
		entering.program.GetCurrentDirectory(), workerPreloadModule))
	if len(preloads) > 0 && entering.entersFirst(preloads[0]) {
		return workerPreloadModule
	}
	return enterCloudflareWorkerEnvironmentModule
}

// firstModuleLoad is the file's first top-level statement that loads a module, in the order a module's requests are
// evaluated: an import declaration, a re-export from a module, or an `import x = require(...)`, each but one the
// compiler erases (noLoadTimeWorkErases). Nil for a file that loads none.
func (entering environmentEntering) firstModuleLoad(sourceFile *ast.SourceFile) *ast.Node {
	for _, statement := range sourceFile.Statements.Nodes {
		switch statement.Kind {
		case ast.KindImportDeclaration:
			if !noLoadTimeWorkErases(statement, entering.verbatim) {
				return statement
			}
		case ast.KindExportDeclaration:
			if statement.AsExportDeclaration().ModuleSpecifier != nil &&
				!noLoadTimeWorkErases(statement, entering.verbatim) {
				return statement
			}
		case ast.KindImportEqualsDeclaration:
			if statement.AsImportEqualsDeclaration().ModuleReference.Kind == ast.KindExternalModuleReference &&
				!statement.IsTypeOnly() {
				return statement
			}
		}
	}
	return nil
}

// environmentEnteredFirstFingerprint is the rule's program fingerprint: the files the Enter module's name maps to, by
// path, the mains the run's wrangler configs name, and the module a main is told to import, which says whether Base's
// preload enters. Any other edit inside a file leaves it.
func environmentEnteredFirstFingerprint(program rule.Program, options rule.Given[WorkersOptions]) [sha256.Size]byte {
	hash := sha256.New()
	modules := mapped_module.FilesFingerprint(program, []string{enterCloudflareWorkerEnvironmentModule})
	hash.Write(modules[:])
	if settings, configured := options.Read(); configured {
		var mains []string
		for _, worker := range settings.Workers {
			mains = append(mains, rule.FingerprintPath(program, worker.Entry))
		}
		slices.Sort(mains)
		for _, main := range mains {
			hash.Write([]byte(main))
			hash.Write([]byte{0})
		}
		hash.Write([]byte(environmentEnteringOf(program).moduleToImport()))
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}
