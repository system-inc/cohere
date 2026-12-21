package nexus

import (
	"crypto/sha256"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// The Enter modules an entry imports first, each by the name every entry writes it as. EnterBuildEnvironment is the
// one a Next entry imports, which the build aliases per bundle to the Enter module for that bundle's world, and which
// enters nothing unaliased; EnterCloudflareWorkerEnvironment is a Worker's; EnterWebBrowserEnvironment the browser's.
const (
	enterBuildEnvironmentModule            = "@nexus/source/environment/EnterBuildEnvironment"
	enterCloudflareWorkerEnvironmentModule = "@nexus/source/environment/EnterCloudflareWorkerEnvironment"
	enterWebBrowserEnvironmentModule       = "@nexus/source/environment/EnterWebBrowserEnvironment"
)

// The rule's messages by id, whose wording lives in
// `policy/messages/typescript/correctness-require-environment-entered-first.json`: an entry Next starts, and a Worker's
// main.
const (
	environmentEnteredFirstNextEntry  = "nextEntry"
	environmentEnteredFirstWorkerMain = "workerMain"
)

// environmentEnteredFirstTexts are the rule's messages by id.
var environmentEnteredFirstTexts = map[string]policy.MessageHandle{
	environmentEnteredFirstNextEntry: policy.MessageOf("nexus/correctness-require-environment-entered-first",
		environmentEnteredFirstNextEntry),
	environmentEnteredFirstWorkerMain: policy.MessageOf("nexus/correctness-require-environment-entered-first",
		environmentEnteredFirstWorkerMain),
}

// CorrectnessRequireEnvironmentEnteredFirst reports an entry that doesn't import its Enter module first. Nexus's
// Environment.ts finds no environment of its own: each entry enters one by importing an Enter module before any other
// module, so the environment's imports load as part of the entry, never partway through Nexus's own load (#kpfs3f6). An
// entry that forgets has every capability it asks refuse, at runtime or in `next build`'s prerendering, and that is a
// fact of the file's structure lint sees before the runtime does.
//
//	invalid: // app/layout.tsx
//	         import { RootLayout } from '@structure/source/layouts/RootLayout';
//	         fix: // Dependencies - Nexus
//	              import '@nexus/source/environment/EnterBuildEnvironment';
//	valid:   // app/layout.tsx
//	         import '@nexus/source/environment/EnterBuildEnvironment';
//	         import { RootLayout } from '@structure/source/layouts/RootLayout';
//	valid:   // app/shop/layout.tsx, below app/layout.tsx
//	         import { ShopLayout } from '@project/source/layouts/ShopLayout';
//
// # Which files
//
// The entries Next starts on its own, each told by Next's own grammar for its name and where it sits (next_js):
//
//   - a root layout: a `layout` file under an app directory, when no folder between it and its app directory holds a
//     layout, which covers a route group's, `app/(main)/layout.tsx` under an app with no `app/layout.tsx`. The folders
//     are each one module_roots.WithinRouteDirectory reads as within the app directory, and a folder holds a layout
//     when the program holds one there. A nested layout, a page, a template, `not-found`, `error` and `loading` aren't
//     judged: Next renders each inside its root layout's route module, whose import is evaluated before any render or
//     `generate*` call asks a capability;
//   - `global-error`, which replaces the root layout, a route handler, `route`, and every metadata route, `sitemap`,
//     `robots`, `manifest`, `icon`, `apple-icon`, `opengraph-image` and `twitter-image`, an image's numbered spelling
//     among them (next_js.IsOwnRouteModule), each under an app directory;
//   - `middleware` and `proxy`, Next 16's name for it, at the project root or in its `src` folder;
//   - `instrumentation-client`, the browser's entry, there too.
//
// And a Worker's main, read from its wrangler config (rule.OptionsBase.Workers), which workerd starts on its own. A
// container's main runs under Node's launcher, which enters first already, and is no Worker's main.
//
// # What it asks
//
// The file's first statement that loads a module, an import declaration, a re-export from a module or an
// `import x = require(...)`, after any directive prologue and comments, is a side-effect import, one that binds
// nothing, of the entry's Enter module. A declaration the compiler erases loads nothing, so it is never the first:
// `import type`, `export type ... from`, and one naming only bindings marked `type`, unless the program sets
// `verbatimModuleSyntax`, which keeps that last one as a load, read as nexus/correctness-no-load-time-work reads
// them (noLoadTimeWorkErases). The entry's Enter module is:
//
//   - a Next entry imports `@nexus/source/environment/EnterBuildEnvironment`. `instrumentation-client` may import
//     `@nexus/source/environment/EnterWebBrowserEnvironment` instead, the world its bundle always runs in. Middleware
//     and proxy have no exception: OpenNext runs middleware and the server in one isolate, and whichever enters first
//     is the environment both run in, so middleware takes the server's alias, which a Node build alone turns into a
//     Worker's environment for Next's Edge sandbox;
//   - a Worker's main imports `@nexus/source/environment/EnterCloudflareWorkerEnvironment`.
//
// The import is told by the name it's written with, not by the file it resolves to, since the build aliases
// EnterBuildEnvironment by that name, and a relative path to the same file is never aliased. First, rather than
// anywhere, is the one position that needs no argument and stays right as the file grows, which is what
// EnterNodeEnvironment.ts's header tells a Node entry.
//
// # The fix
//
// The import is written as the file's first, under the `// Dependencies - Nexus` header, above the first statement
// that loads a module and the comments on the lines over it, below a description a blank line sets apart. A side-effect
// import is a barrier structure/consistency-require-organized-imports keeps where it's written, so the next run's
// organizer and formatter leave it there. No fix where the file already imports the module bare further down, since
// a second copy would load nothing and moving the first is the author's, or where the file is a script, whose
// top-level names an import would make a module's.
//
// # Which programs
//
// Only one whose Nexus has the Enter module, found by the name the program's `paths` map, as
// nexus/correctness-require-instant finds Instant: EnterBuildEnvironment for the Next entries and
// EnterCloudflareWorkerEnvironment for a Worker's main, so a program on an older Nexus is never told to import a
// module its Nexus lacks.
var CorrectnessRequireEnvironmentEnteredFirst = rule.Rule[WorkersOptions]{
	Name: "nexus/correctness-require-environment-entered-first",

	// Whether the program's Nexus has each Enter module is where its `paths` map the module's name, a compiler option,
	// and whether a file sits there, and whether a layout is a root reads which folders of the program hold a layout.
	// The fingerprint holds both, and the worker mains the run's wrangler configs name.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: environmentEnteredFirstFingerprint,

	// It judges the file's statements in Run, and a file that is no entry has none it judges.
	NoListener: rule.NoListenerAnswersInRun,

	Run: func(ruleContext rule.Context, options rule.Given[WorkersOptions]) rule.Listeners {
		if ruleContext.Program == nil || ruleContext.SourceFile == nil || ruleContext.SourceFile.IsDeclarationFile {
			return nil
		}
		program := environmentEnteredFirstProgramFor(ruleContext.Program)
		entry, judged := program.entryOf(ruleContext.SourceFile.FileName().AsString(), options)
		if !judged {
			return nil
		}
		judgeEnvironmentEnteredFirst(ruleContext, program, entry)
		return nil
	},
}

// judgeEnvironmentEnteredFirst reports the entry when its first statement that loads a module is not a side-effect
// import of one of the modules it may enter through, with the fix that writes the import first where one is safe.
func judgeEnvironmentEnteredFirst(
	ruleContext rule.Context,
	program *environmentEnteredFirstProgram,
	entry environmentEnteredFirstEntry,
) {
	sourceFile := ruleContext.SourceFile
	first := firstModuleLoad(sourceFile, ruleContext.Program.Options().VerbatimModuleSyntax.IsTrue())
	if first != nil && slices.Contains(entry.accepted, bareImportModule(first)) {
		return
	}
	message := rule.Message{
		Id: entry.messageId,
		Description: environmentEnteredFirstTexts[entry.messageId].Render(map[string]string{
			"file":   strings.TrimPrefix(rule.PathFromRoot(program.projectRoot, sourceFile.FileName().AsString()), "/"),
			"module": entry.module,
		}),
	}
	reported := core.NewTextRange(0, 0)
	if first != nil {
		reported = rule.TokenRange(sourceFile, first)
	}
	fix, fixable := entryEnterFix(ruleContext, first, entry.module)
	if !fixable {
		ruleContext.ReportRange(reported, message)
		return
	}
	ruleContext.ReportRangeWithFixes(reported, message, fix)
}

// entryEnterFix writes the import of module as the file's first, under its group's header, and false where the file
// already imports it bare further down or is a script.
func entryEnterFix(ruleContext rule.Context, first *ast.Node, module string) (rule.Fix, bool) {
	sourceFile := ruleContext.SourceFile
	if slices.ContainsFunc(sourceFile.Statements.Nodes, func(statement *ast.Node) bool {
		return bareImportModule(statement) == module
	}) {
		ruleContext.Note("no fix: the file imports the module below another import")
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

// firstModuleLoad is the file's first top-level statement that loads a module, in the order a module's requests are
// evaluated: an import declaration, a re-export from a module, or an `import x = require(...)`, each but one the
// compiler erases (noLoadTimeWorkErases), verbatim being the program's `verbatimModuleSyntax`. Nil for a file that
// loads none.
func firstModuleLoad(sourceFile *ast.SourceFile, verbatim bool) *ast.Node {
	for _, statement := range sourceFile.Statements.Nodes {
		switch statement.Kind {
		case ast.KindImportDeclaration:
			if !noLoadTimeWorkErases(statement, verbatim) {
				return statement
			}
		case ast.KindExportDeclaration:
			if statement.AsExportDeclaration().ModuleSpecifier != nil && !noLoadTimeWorkErases(statement, verbatim) {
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

// bareImportModule is the module a side-effect import names, `import './x'`, as it is written, and empty for any
// other statement.
func bareImportModule(statement *ast.Node) string {
	if !noLoadTimeWorkIsBareImport(statement) {
		return ""
	}
	return importSpecifierText(statement)
}

// environmentEnteredFirstFingerprint is the rule's program fingerprint: the files each Enter module's name maps to, by
// path, the program's layouts under an app directory, by path, and the worker mains the run's wrangler configs name.
// An edit that adds or removes a layout, or maps an Enter module, moves it; an edit inside any file leaves it.
func environmentEnteredFirstFingerprint(program rule.Program, options rule.Given[WorkersOptions]) [sha256.Size]byte {
	hash := sha256.New()
	modules := mapped_module.FilesFingerprint(program,
		[]string{enterBuildEnvironmentModule, enterCloudflareWorkerEnvironmentModule})
	hash.Write(modules[:])
	for _, layout := range environmentEnteredFirstProgramFor(program).layouts {
		hash.Write([]byte(rule.FingerprintPath(program, layout)))
		hash.Write([]byte{0})
	}
	hash.Write([]byte{1})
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
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}
