package nexus

import (
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/module_roots"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// noLoadTimeWorkRootReasons are the module roots a framework or a runner starts as an entry, whose top level is the
// program's own start: Next's route, layout and page files under an `app` folder, a `pages` route, and a test file
// its runner loads by name. The files Next starts from the project's root are noLoadTimeWorkIsNextProjectEntry's.
var noLoadTimeWorkRootReasons = []module_roots.Reason{
	module_roots.ReasonNextAppRoute,
	module_roots.ReasonNextPagesRoute,
	module_roots.ReasonTest,
}

// noLoadTimeWorkEntries are the files of one program nexus/correctness-no-load-time-work leaves as entries: each told
// by how it is started (CorrectnessNoLoadTimeWork's "Which files"), each script, each scenes file no module imports
// for a value, and each module whose every importer starts it from one, followed through such modules.
type noLoadTimeWorkEntries struct {
	// byPath holds each entry's path key.
	byPath map[tspath.PathKey]bool
	// names are the entries' file names, sorted, for the rule's fingerprint.
	names []string
}

// noLoadTimeWorkImport is one import of a project file by another, and how it is written.
type noLoadTimeWorkImport struct {
	importer *ast.SourceFile
	// bare is `import './x'`, which names no binding and runs the file only for its work.
	bare bool
	// dynamic is `import('./x')`, awaited or not, of a literal specifier, which runs the file when the importer
	// reaches it.
	dynamic bool
	// static is an import written in the importer's module syntax, which loads the file with the importer: a bare
	// import, one naming bindings, a re-export, or `import x = require('./x')`.
	static bool
	// typeOnly is an import the compiler erases, so it never loads the file (noLoadTimeWorkErases).
	typeOnly bool
}

// noLoadTimeWorkEntriesCache holds the entries of the run's program for the workers its options name, built the first
// time a file or the fingerprint asks.
//
// A package variable for the reason importerCache gives: the entries are a fact of the whole run, every file's verdict
// reads them, and the program does not exist at registration.
var noLoadTimeWorkEntriesCache struct {
	sync.Mutex
	program rule.ProgramIdentity
	workers string
	entries *noLoadTimeWorkEntries
}

// noLoadTimeWorkEntriesFor is the entries of program under options' workers, built once a run.
func noLoadTimeWorkEntriesFor(program rule.Program, options rule.Given[WorkersOptions]) *noLoadTimeWorkEntries {
	var workerEntries []string
	if settings, configured := options.Read(); configured {
		for _, worker := range settings.Workers {
			workerEntries = append(workerEntries, worker.Entry)
		}
	}
	slices.Sort(workerEntries)
	workers := strings.Join(workerEntries, "\x00")
	noLoadTimeWorkEntriesCache.Lock()
	defer noLoadTimeWorkEntriesCache.Unlock()
	if noLoadTimeWorkEntriesCache.entries != nil && noLoadTimeWorkEntriesCache.program == program.Identity() &&
		noLoadTimeWorkEntriesCache.workers == workers {
		return noLoadTimeWorkEntriesCache.entries
	}
	entries := buildNoLoadTimeWorkEntries(program, workerEntries)
	noLoadTimeWorkEntriesCache.program = program.Identity()
	noLoadTimeWorkEntriesCache.workers = workers
	noLoadTimeWorkEntriesCache.entries = entries
	return entries
}

// buildNoLoadTimeWorkEntries finds the program's entries: each project file started with no importer, each script,
// each scenes file no module imports for a value, then, until none is added, each project file whose importers all
// start it from an entry. A file nothing in the project imports is no entry by that last reading, and neither is a
// ring of files that only start each other.
func buildNoLoadTimeWorkEntries(program rule.Program, workerEntries []string) *noLoadTimeWorkEntries {
	var projectFiles []*ast.SourceFile
	var fileNames []string
	for _, file := range program.SourceFiles() {
		if file != nil && !file.IsDeclarationFile && !program.IsSourceFileFromExternalLibrary(file) {
			projectFiles = append(projectFiles, file)
			fileNames = append(fileNames, file.FileName().AsString())
		}
	}
	caseSensitive := program.UseCaseSensitiveFileNames()
	named := func(fileName string) string {
		if caseSensitive {
			return fileName
		}
		return strings.ToLower(fileName)
	}
	projectRoot := rule.ProjectRoot(program)
	started := map[string]bool{}
	for _, entry := range module_roots.PackageEntries(program.FileSystem(), projectRoot, fileNames) {
		started[named(entry)] = true
	}
	for _, entry := range workerEntries {
		started[named(entry)] = true
	}
	var testModulePaths [][]string
	for _, module := range testingRequireStaticRegistrationModules {
		testModulePaths = append(testModulePaths,
			mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), module))
	}
	roots := module_roots.Build(projectRoot, nil)
	importsOf := noLoadTimeWorkImportsOf(program, projectFiles)
	entries := &noLoadTimeWorkEntries{byPath: map[tspath.PathKey]bool{}}
	for _, file := range projectFiles {
		fileName := file.FileName().AsString()
		_, reason := roots.IsRoot(fileName)
		if started[named(fileName)] || slices.Contains(noLoadTimeWorkRootReasons, reason) ||
			noLoadTimeWorkIsNextProjectEntry(projectRoot, fileName) ||
			slices.ContainsFunc(testModulePaths, func(modulePaths []string) bool {
				return mapped_module.IsFile(modulePaths, caseSensitive, fileName)
			}) || noLoadTimeWorkIsScript(file, importsOf[file.PathKey()]) ||
			noLoadTimeWorkIsScenesPage(fileName, importsOf[file.PathKey()]) {
			entries.byPath[file.PathKey()] = true
		}
	}
	for added := true; added; {
		added = false
		for _, file := range projectFiles {
			imports := importsOf[file.PathKey()]
			if entries.byPath[file.PathKey()] || len(imports) == 0 {
				continue
			}
			if !slices.ContainsFunc(imports, func(each noLoadTimeWorkImport) bool {
				return !(each.bare || each.dynamic) || !entries.byPath[each.importer.PathKey()]
			}) {
				entries.byPath[file.PathKey()] = true
				added = true
			}
		}
	}
	for _, file := range projectFiles {
		if entries.byPath[file.PathKey()] {
			entries.names = append(entries.names, file.FileName().AsString())
		}
	}
	slices.Sort(entries.names)
	return entries
}

// noLoadTimeWorkImportsOf is, for each project file, every import of it by another project file: each module
// specifier a file names, static or dynamic, a re-export's and a `require`'s among them, through the compiler's own
// list (SourceFile.Imports), so a form nobody enumerated here still counts as an import that doesn't only start the
// file.
func noLoadTimeWorkImportsOf(
	program rule.Program,
	projectFiles []*ast.SourceFile,
) map[tspath.PathKey][]noLoadTimeWorkImport {
	inProject := map[tspath.PathKey]bool{}
	for _, file := range projectFiles {
		inProject[file.PathKey()] = true
	}
	importsOf := map[tspath.PathKey][]noLoadTimeWorkImport{}
	verbatim := program.Options().VerbatimModuleSyntax.IsTrue()
	for _, importer := range projectFiles {
		for _, specifier := range importer.Imports() {
			if specifier == nil || !ast.IsStringLiteralLike(specifier) {
				continue
			}
			resolved := program.ResolveModule(importer, specifier)
			if !resolved.IsResolved() {
				continue
			}
			target := program.GetSourceFileForResolvedModule(resolved.ResolvedFileName)
			if target == nil || target == importer || !inProject[target.PathKey()] {
				continue
			}
			importsOf[target.PathKey()] = append(importsOf[target.PathKey()],
				noLoadTimeWorkImportOf(importer, specifier.Parent, verbatim))
		}
	}
	return importsOf
}

// noLoadTimeWorkImportOf is how importer imports a file through the node holding its specifier: a statement, the
// `require` of an `import x = require(...)`, a call, a type's `import('./x')` or a JSDoc `@import`, which the parser
// reads as a declaration of its own kind, the last two erased always. verbatim is the program's
// `verbatimModuleSyntax`.
func noLoadTimeWorkImportOf(importer *ast.SourceFile, holder *ast.Node, verbatim bool) noLoadTimeWorkImport {
	written := noLoadTimeWorkImport{importer: importer}
	if holder == nil {
		return written
	}
	switch holder.Kind {
	case ast.KindImportDeclaration:
		written.bare = noLoadTimeWorkIsBareImport(holder)
		written.static = true
		written.typeOnly = noLoadTimeWorkErases(holder, verbatim)
	case ast.KindExportDeclaration:
		written.static = true
		written.typeOnly = noLoadTimeWorkErases(holder, verbatim)
	case ast.KindExternalModuleReference:
		written.static = true
		written.typeOnly = holder.Parent != nil && holder.Parent.IsTypeOnly()
	case ast.KindCallExpression:
		written.dynamic = holder.Expression().Kind == ast.KindImportKeyword
	case ast.KindLiteralType:
		written.typeOnly = holder.Parent != nil && holder.Parent.Kind == ast.KindImportType
	case ast.KindJSImportDeclaration:
		written.typeOnly = true
	}
	return written
}

// noLoadTimeWorkErases says whether the compiler erases an import or export declaration, as its type eraser does, so
// it never loads the file it names: one marked `type` as a whole, or one naming bindings every one of which is marked
// `type` with no default binding, unless the program sets verbatim (`verbatimModuleSyntax`), which keeps that one
// as `import {} from` and so loads the file. A bare import, `import {} from`, a namespace import or `export *`, and a
// binding not marked `type` load it.
func noLoadTimeWorkErases(declaration *ast.Node, verbatim bool) bool {
	var bindings *ast.Node
	switch declaration.Kind {
	case ast.KindImportDeclaration:
		clause := declaration.AsImportDeclaration().ImportClause
		if clause == nil {
			return false
		}
		if clause.IsTypeOnly() {
			return true
		}
		if clause.Name() != nil {
			return false
		}
		bindings = clause.AsImportClause().NamedBindings
	case ast.KindExportDeclaration:
		if declaration.IsTypeOnly() {
			return true
		}
		bindings = declaration.AsExportDeclaration().ExportClause
	default:
		return false
	}
	if verbatim || bindings == nil ||
		(bindings.Kind != ast.KindNamedImports && bindings.Kind != ast.KindNamedExports) {
		return false
	}
	elements := bindings.Elements()
	return len(elements) > 0 && !slices.ContainsFunc(elements, func(element *ast.Node) bool {
		return !element.IsTypeOnly()
	})
}

// noLoadTimeWorkIsScenesPage says whether a file is a scenes file (test_material.IsScenesFile) that no module of the
// program imports for a value, every import of it erased (noLoadTimeWorkErases) or none written. Structure's scene
// harness compiles such a file by path into the page a browser test runs, so its top level is that page's start,
// and test material is what product code may not import, so nothing outside the program loads it as a module either.
// One import that loads it, by name, bare, a re-export or `import()`, makes it a module like any other.
func noLoadTimeWorkIsScenesPage(fileName string, imports []noLoadTimeWorkImport) bool {
	return test_material.IsScenesFile(fileName) && !slices.ContainsFunc(imports, func(each noLoadTimeWorkImport) bool {
		return !each.typeOnly
	})
}

// noLoadTimeWorkIsScript says whether file is a script by its structure: it exports nothing, and no module of the
// program imports it statically, so nothing loads it as a module's dependency. It runs only because something starts
// it on purpose: a spawned main, a launcher, a preload whose `--import` is written in code, a generated script. An
// `import()` of it doesn't make it a module, since that too starts it on purpose.
func noLoadTimeWorkIsScript(file *ast.SourceFile, imports []noLoadTimeWorkImport) bool {
	return !noLoadTimeWorkExports(file) && !slices.ContainsFunc(imports, func(each noLoadTimeWorkImport) bool {
		return each.static
	})
}

// noLoadTimeWorkExports says whether file exports anything: an export declaration, `export {}` among them, an
// `export =` or `export default`, or a declaration marked `export`.
func noLoadTimeWorkExports(file *ast.SourceFile) bool {
	return slices.ContainsFunc(file.Statements.Nodes, func(statement *ast.Node) bool {
		return statement.Kind == ast.KindExportDeclaration || statement.Kind == ast.KindExportAssignment ||
			ast.HasSyntacticModifier(statement, ast.ModifierFlagsExport)
	})
}

// noLoadTimeWorkIsBareImport says whether statement is an import that names no binding, `import './x'`.
func noLoadTimeWorkIsBareImport(statement *ast.Node) bool {
	return statement != nil && statement.Kind == ast.KindImportDeclaration &&
		statement.AsImportDeclaration().ImportClause == nil
}

// isEntry says whether file is one of the program's entries.
func (entries *noLoadTimeWorkEntries) isEntry(file *ast.SourceFile) bool {
	return entries.byPath[file.PathKey()]
}

// noLoadTimeWorkIsNextProjectEntry says whether Next starts the file by its name at the project's root or in its `src`
// folder: `instrumentation`, `middleware`, `proxy` and `instrumentation-client`. module_roots keeps a file of such a
// name alive wherever it sits, and one deeper in the project is a module like any other here.
func noLoadTimeWorkIsNextProjectEntry(projectRoot string, fileName string) bool {
	folder, base := path.Split(strings.TrimPrefix(rule.PathFromRoot(projectRoot, fileName), "/"))
	var folders []string
	if folder != "" {
		folders = strings.Split(strings.TrimSuffix(folder, "/"), "/")
	}
	return next_js.ProjectEntryAt(strings.TrimSuffix(base, path.Ext(base)), folders) != next_js.NoProjectEntry
}
