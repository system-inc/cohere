package nexus

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// boundaryNoWorkerTranslationsImportMessage is the rule's one message, whose wording lives in
// `policy/messages/boundary-no-worker-translations-import.json`.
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
// # Which programs
//
// Only a program the run found workers in, the wrangler configs settings_file.FindWorkers reads. A project with no
// wrangler config gets no listener on any file. The rule's program fingerprint holds what its verdict reads beyond
// the file: each file of the closure that loads a translations file, with the worker its finding names and the
// translations files it loads. A file that joins a worker's reach and loads no words moves nothing.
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

	// A program with no workers, a file no worker loads, a translations file and a file loading none are declined.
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
		// The first worker, in the order the run lists them, that reaches the file.
		worker := member.reachedBy[0]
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
	if isTranslationsFile(file) {
		return nil
	}
	var loads []workerdLoad
	for _, load := range workerdLoads(program, file) {
		if isTranslationsFile(load.target) {
			loads = append(loads, load)
		}
	}
	return loads
}

// isTranslationsFile says whether a file sits in a translation set's folder (isTranslationsDirectory).
func isTranslationsFile(file *ast.SourceFile) bool {
	fileName := imports.NormalizedFileName(file)
	lastSlash := strings.LastIndex(fileName, "/")
	return lastSlash >= 0 && isTranslationsDirectory(fileName[:lastSlash])
}

// boundaryNoWorkerTranslationsImportFingerprint is the rule's program fingerprint: each file of the closure that
// loads a translations file, with the entry and config of the worker its finding names and each translations file it
// loads. A file's own imports are in its own bytes; whether it runs on a worker, and which worker it names, are not.
func boundaryNoWorkerTranslationsImportFingerprint(
	program rule.Program,
	options rule.Given[WorkersOptions],
) [sha256.Size]byte {
	hash := sha256.New()
	settings, configured := options.Read()
	if configured && len(settings.Workers) > 0 {
		workerdClosureCache.Lock()
		closure := workerdClosureFor(program, settings.Workers)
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
			members = append(members, fmt.Sprintf("%s\x00%s\x00%s\x00%s",
				rule.FingerprintPath(program, member.file.FileName().AsString()),
				rule.FingerprintPath(program, member.reachedBy[0].Entry),
				rule.FingerprintPath(program, member.reachedBy[0].Configuration),
				strings.Join(targets, "\x01")))
		}
		workerdClosureCache.Unlock()
		slices.Sort(members)
		for _, member := range members {
			hash.Write([]byte("member\x00" + member + "\x00"))
		}
	}
	var combined [sha256.Size]byte
	copy(combined[:], hash.Sum(nil))
	return combined
}
