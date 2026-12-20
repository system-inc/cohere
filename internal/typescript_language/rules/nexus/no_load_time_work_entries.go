package nexus

import (
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/module_roots"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// noLoadTimeWorkRootReasons are the module roots a framework or a runner starts as an entry, whose top level is the
// program's own start: Next's route, layout and page files under an `app` folder, a `pages` route, and a test file
// its runner loads by name.
var noLoadTimeWorkRootReasons = []module_roots.Reason{
	module_roots.ReasonNextAppRoute,
	module_roots.ReasonNextPagesRoute,
	module_roots.ReasonTest,
}

// noLoadTimeWorkEntries are the files of one program nexus/correctness-no-load-time-work leaves as entries: each told
// by how it is started (CorrectnessNoLoadTimeWork's "Which files"), and each module whose every importer is a bare
// import from one, followed through such modules.
type noLoadTimeWorkEntries struct {
	// byPath holds each entry's path key.
	byPath map[tspath.PathKey]bool
	// names are the entries' file names, sorted, for the rule's fingerprint.
	names []string
}

// noLoadTimeWorkImport is one import of a project file by another: the importer, and whether it is bare, `import
// './x'`, which names no binding and runs the file only for its work.
type noLoadTimeWorkImport struct {
	importer *ast.SourceFile
	bare     bool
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

// buildNoLoadTimeWorkEntries finds the program's entries: each project file started with no importer, then, until
// none is added, each project file whose importers are all bare imports from an entry. A file nothing in the project
// imports is no entry by that second reading, and neither is a ring of files that only import each other bare.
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
	entries := &noLoadTimeWorkEntries{byPath: map[tspath.PathKey]bool{}}
	for _, file := range projectFiles {
		fileName := file.FileName().AsString()
		_, reason := roots.IsRoot(fileName)
		if started[named(fileName)] || slices.Contains(noLoadTimeWorkRootReasons, reason) ||
			slices.ContainsFunc(testModulePaths, func(modulePaths []string) bool {
				return mapped_module.IsFile(modulePaths, caseSensitive, fileName)
			}) {
			entries.byPath[file.PathKey()] = true
		}
	}
	importsOf := noLoadTimeWorkImportsOf(program, projectFiles)
	for added := true; added; {
		added = false
		for _, file := range projectFiles {
			imports := importsOf[file.PathKey()]
			if entries.byPath[file.PathKey()] || len(imports) == 0 {
				continue
			}
			if !slices.ContainsFunc(imports, func(each noLoadTimeWorkImport) bool {
				return !each.bare || !entries.byPath[each.importer.PathKey()]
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
// list (SourceFile.Imports), so a form nobody enumerated here still counts as an import that is not bare.
func noLoadTimeWorkImportsOf(
	program rule.Program,
	projectFiles []*ast.SourceFile,
) map[tspath.PathKey][]noLoadTimeWorkImport {
	inProject := map[tspath.PathKey]bool{}
	for _, file := range projectFiles {
		inProject[file.PathKey()] = true
	}
	importsOf := map[tspath.PathKey][]noLoadTimeWorkImport{}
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
			importsOf[target.PathKey()] = append(importsOf[target.PathKey()], noLoadTimeWorkImport{
				importer: importer,
				bare:     noLoadTimeWorkIsBareImport(specifier.Parent),
			})
		}
	}
	return importsOf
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
