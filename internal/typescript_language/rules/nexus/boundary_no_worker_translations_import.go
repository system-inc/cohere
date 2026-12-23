package nexus

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/settings/workerd"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// boundaryNoWorkerTranslationsImportMessage is the rule's one message, whose wording lives in
// `policy/messages/typescript/boundary-no-worker-translations-import.json`.
var boundaryNoWorkerTranslationsImportMessage = policy.MessageOf(
	"nexus/boundary-no-worker-translations-import",
	"workerImportsTranslations",
)

// BoundaryNoWorkerTranslationsImport reports an import that loads a translations file into a Cloudflare Worker's
// bundle. A worker answers with identifiers and parameters, and the client that shows the answer renders the words,
// so the words stay in the client's bundle.
//
//	invalid: import { OrderTranslations } from './translations/en';      (in a file a worker's main loads)
//	invalid: export { OrderTranslations } from '../translations/en';     (the same, re-exported)
//	valid:   import type { OrderTranslationsType } from './translations/en';
//	valid:   import { OrderTranslations } from './translations/en';      (in a file no worker loads, a client's)
//	valid:   import { OrderTranslations } from './translations/en';      (in a worker that loads @react-email/render)
//
// # Which files
//
// A file a worker runs, as a program fact: the worker's entry, the `main` of a wrangler config, and every file that
// entry loads, transitively, whatever folder it sits in (workerdMembership). The folder isn't the fact, since a
// module's folder can hold a worker's files and a client's side by side; the closure is. A file no worker loads, a
// client bundle's, may import translations.
//
// # Which imports
//
// One that loads its file on workerd, as wrangler's esbuild keeps it (workerdLoads): a value import, a side-effect
// import, a re-export not written `type`, and `import()`. An `import type`, an `export type`, and an import whose
// bindings are used only as types are erased from the bundle and load no words.
//
// The import is reported when the file it loads is a translations file: one in a `translations` or `_translations`
// folder, a whole path segment, as nexus/localization-no-untranslated-value reads a translation set
// (isTranslationsDirectory). A translations file that imports another, an index gathering its locales, is not
// reported itself: the import that brought the first into the worker is, and moving it moves both.
//
// # A worker that renders an email
//
// An email is a document rendered for a person who has no client, so the worker that sends it is where its words
// render. The program fact is `@react-email/render`: a worker whose closure holds a file that loads it renders
// documents itself, and every translations load in that worker is left. The unit is the worker, as Cloudflare deploys
// it, and not the render-loading file's own reach, since an email's templates commonly reach the renderer through a
// constructor's argument, which no import walk follows.
//
// The cost: a worker that renders an email and also answers a client is left whole, so the words its answers load
// are left with its emails'. Today no worker of the projects cohere checks does both; narrowing the admission to the
// files a rendering reaches would start from the row that pins this. A file that several workers run is still
// reported while any of them renders no email, and its finding names the first such worker.
//
// The render load is read as the closure reads a load: an import esbuild keeps (workerdKept), so a type-only import of
// the package renders nothing. The package is the module the compiler resolves the specifier to, one under
// node_modules/@react-email/render, never the specifier's text, so a local module named render, or one a `paths` alias
// spells `@react-email/render`, renders nothing.
//
// # Which programs
//
// Only a program the run found workers in, the wrangler configs settings_file.FindWorkers reads. A project with no
// wrangler config gets no listener on any file. The rule's program fingerprint holds what its verdict reads beyond
// the file: each file of the closure that loads a translations file, with the translations files it loads and each
// worker that runs it, with that worker's render-loading files. A file that joins a worker's reach and loads no words
// moves nothing.
//
// # No fix
//
// What the worker answers instead, an identifier or a key and its parameters, is a choice of the author's.
var BoundaryNoWorkerTranslationsImport = rule.Rule[WorkersOptions]{
	Name: "nexus/boundary-no-worker-translations-import",

	// Not for types: the binder's scopes, which come with the checked program, say which imports are used as values.
	NeedsTypeChecker: true,

	// Whether the file runs on a worker is where the entries' imports resolve and how each importer uses its
	// bindings, read from other files' trees, with verbatimModuleSyntax a compiler option; this file's own imports
	// resolve to the files it loads; and the fingerprint names files from the run's directory.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: boundaryNoWorkerTranslationsImportFingerprint,
	TypeReach:          rule.TypeReachShapes,

	// A program with no workers, a file no worker loads, a translations file, a file loading none and a file only
	// rendering workers run are declined.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[WorkersOptions]) rule.Listeners {
		settings, configured := options.Read()
		if !configured || len(settings.Workers) == 0 || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		member, runsOnWorkerd := workerdMembership(ruleContext.Program, settings.Workers, ruleContext.SourceFile)
		if !runsOnWorkerd {
			return nil
		}
		if !ruleContext.SourceFile.IsBound() {
			// Unbound, every import would read as used as a value, and a type-only import would be reported.
			ruleContext.Skip("the file is not bound, so which imports are used as values is unknown")
			return nil
		}
		loads := workerTranslationsLoads(ruleContext.Program, ruleContext.SourceFile)
		if len(loads) == 0 {
			return nil
		}
		worker, answers := workerAnswering(ruleContext.Program, settings.Workers, member)
		if !answers {
			// Every worker that runs the file renders emails, where its words render.
			return nil
		}
		return rule.Listeners{
			ast.KindSourceFile: func(*ast.Node) {
				for _, load := range loads {
					ruleContext.ReportNode(load.specifier, rule.Message{
						Id: boundaryNoWorkerTranslationsImportMessage.Id,
						Description: boundaryNoWorkerTranslationsImportMessage.Render(map[string]string{
							"file":          workerdRelative(settings.ProjectRoot, load.target.FileName().AsString()),
							"entry":         workerdRelative(settings.ProjectRoot, worker.Entry),
							"configuration": workerdRelative(settings.ProjectRoot, worker.Configuration),
						}),
					})
				}
			},
		}
	},
}

// workerTranslationsLoads are the imports of file that load a translations file on workerd (workerdLoads), none
// when file is a translations file itself.
func workerTranslationsLoads(program rule.Program, file *ast.SourceFile) []workerdLoad {
	projectRoot := rule.ProjectRoot(program)
	if isTranslationsFile(projectRoot, file) {
		return nil
	}
	var loads []workerdLoad
	for _, load := range workerdLoads(program, file) {
		if isTranslationsFile(projectRoot, load.target) {
			loads = append(loads, load)
		}
	}
	return loads
}

// isTranslationsFile says whether a file sits in a translation set's folder (isTranslationsDirectory), read from the
// project root, so a checkout under a folder named translations makes none of the project's files one (#cqzwpnc).
func isTranslationsFile(projectRoot string, file *ast.SourceFile) bool {
	fromRoot := rule.PathFromRoot(projectRoot, imports.NormalizedFileName(file))
	return fromRoot != "" && isTranslationsDirectory(tspath.GetDirectoryPath(fromRoot))
}

// reactEmailRenderPackage is the package that renders an email's document.
const reactEmailRenderPackage = "@react-email/render"

// loadsReactEmailRender says whether file loads `@react-email/render` on workerd: an import wrangler's esbuild keeps
// (workerdKept) whose specifier the compiler resolves into that installed package, by the resolution's own word, its
// package's name, so pnpm's store is the same package and a checkout's folders are never read (#cqzwpnc). The
// specifier's text isn't read, so a local module that names itself render loads no package.
func loadsReactEmailRender(program rule.Program, file *ast.SourceFile) bool {
	for _, specifier := range workerdKept(program, file) {
		resolved := program.ResolveModule(file, specifier)
		if resolved.IsResolved() && resolved.IsExternalLibraryImport &&
			resolved.PackageName == reactEmailRenderPackage {
			return true
		}
	}
	return false
}

// workerAnswering is the worker a finding on member names: the first, in the order the run lists them, that runs
// member and renders no email, its closure holding no file that loads `@react-email/render` (workerRenderersFor).
// False when every worker that runs member renders one.
func workerAnswering(program rule.Program, workers []workerd.Worker, member workerdMember) (workerd.Worker, bool) {
	renderersByEntry := workerRenderersOf(program, workers)
	for _, worker := range member.reachedBy {
		if len(renderersByEntry[worker.Entry]) == 0 {
			return worker, true
		}
	}
	return workerd.Worker{}, false
}

// workerRenderersOf is workerRenderersFor for a caller that doesn't hold the cache's lock. Nothing writes to what it
// returns, so it is read without the lock, which is let go even when building it panics: a walk recovers a rule's panic
// and goes on, and the next rule to ask would wait for good.
func workerRenderersOf(program rule.Program, workers []workerd.Worker) map[string][]*ast.SourceFile {
	workerdClosureCache.Lock()
	defer workerdClosureCache.Unlock()
	return workerRenderersFor(program, workers)
}

// workerRenderersFor returns workerdClosureCache's renderersByEntry for the program's closure under workers, building
// it on the first ask: for each worker's entry, the members its walk holds that load `@react-email/render`
// (loadsReactEmailRender), in path order. The caller holds workerdClosureCache's lock.
func workerRenderersFor(program rule.Program, workers []workerd.Worker) map[string][]*ast.SourceFile {
	closure := workerdClosureFor(program, workers)
	if workerdClosureCache.renderersByEntry != nil {
		return workerdClosureCache.renderersByEntry
	}
	// Sorted before they are handed out, so each worker's list is in path order as it is built.
	var renderers []workerdMember
	for _, member := range closure.members {
		if loadsReactEmailRender(program, member.file) {
			renderers = append(renderers, member)
		}
	}
	slices.SortFunc(renderers, func(left workerdMember, right workerdMember) int {
		return strings.Compare(left.file.FileName().AsString(), right.file.FileName().AsString())
	})
	renderersByEntry := map[string][]*ast.SourceFile{}
	for _, renderer := range renderers {
		for _, worker := range renderer.reachedBy {
			// A config that runs its entry in two modes lists the entry twice.
			if !slices.Contains(renderersByEntry[worker.Entry], renderer.file) {
				renderersByEntry[worker.Entry] = append(renderersByEntry[worker.Entry], renderer.file)
			}
		}
	}
	workerdClosureCache.renderersByEntry = renderersByEntry
	return renderersByEntry
}

// boundaryNoWorkerTranslationsImportFingerprint is the rule's program fingerprint: each file of the closure that
// loads a translations file, with each translations file it loads and each worker that runs it, in the run's order,
// by entry and config and with the files of its closure that load `@react-email/render` (workerRenderersFor). A
// file's own imports are in its own bytes; whether it runs on a worker, which worker it names, and whether that
// worker renders an email are not.
func boundaryNoWorkerTranslationsImportFingerprint(
	program rule.Program,
	options rule.Given[WorkersOptions],
) [sha256.Size]byte {
	hash := sha256.New()
	settings, configured := options.Read()
	if configured && len(settings.Workers) > 0 {
		closure := workerdClosureOf(program, settings.Workers)
		renderersByEntry := workerRenderersOf(program, settings.Workers)
		var members []string
		for _, member := range closure.members {
			loads := workerTranslationsLoads(program, member.file)
			if len(loads) == 0 {
				continue
			}
			targets := make([]string, 0, len(loads))
			for _, load := range loads {
				targets = append(targets, rule.FingerprintPath(program, load.target.FileName().AsString()))
			}
			workers := make([]string, 0, len(member.reachedBy))
			for _, worker := range member.reachedBy {
				renderers := make([]string, 0, len(renderersByEntry[worker.Entry]))
				for _, renderer := range renderersByEntry[worker.Entry] {
					renderers = append(renderers, rule.FingerprintPath(program, renderer.FileName().AsString()))
				}
				workers = append(workers, fmt.Sprintf("%s\x02%s\x02%s",
					rule.FingerprintPath(program, worker.Entry),
					rule.FingerprintPath(program, worker.Configuration),
					strings.Join(renderers, "\x03")))
			}
			members = append(members, fmt.Sprintf("%s\x00%s\x00%s",
				rule.FingerprintPath(program, member.file.FileName().AsString()),
				strings.Join(targets, "\x01"),
				strings.Join(workers, "\x01")))
		}
		slices.Sort(members)
		for _, member := range members {
			hash.Write([]byte("member\x00" + member + "\x00"))
		}
	}
	var combined [sha256.Size]byte
	copy(combined[:], hash.Sum(nil))
	return combined
}
