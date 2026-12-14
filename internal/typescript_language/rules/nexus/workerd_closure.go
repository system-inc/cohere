package nexus

import (
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/settings/workerd"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// How a rule asks whether a file runs on workerd (#4j38rwd). A file runs there when a worker's entry, the `main` of a
// wrangler config (settings_file.FindWorkers), reaches it through the imports that load when the entry runs, whatever
// folder it sits in. wrangler bundles the entry with esbuild, which honors the tsconfig's `paths`, so an import through
// an alias reaches as a relative one does. An import written `type`, an import type and a JSDoc import name types
// alone and load nothing (nextConfigurationSpecifierLoads). A package's own files are the package's, and a
// declaration file loads nothing, so the walk stops at both.
//
// esbuild also drops an import none of whose bindings is used as a value, since in a TypeScript file such an import
// may name types alone (workerdImportLoads). It decides that from its own parse and scopes, one file at a time, and
// runs no type checker, so this decides it the same way: from the importer's syntax tree and the binder's scopes, a
// value-position reference to a binding that no inner value declaration shadows. That is closer to what bundles than
// the checker's referenced-alias answer, and it needs no checker, so the rule's Run and its program fingerprint read
// the one closure and the rule declares no read beyond the program's files and compiler options.
//
// A file one worker reaches and another doesn't runs on both runtimes that reach it, and on workerd it runs under
// every worker that reaches it. So workerd defines Node's globals for it only when every worker that reaches it has
// them: one worker without them is a worker the file breaks in.

// workerdMember is what a file of the closure runs under.
type workerdMember struct {
	// file is the member itself.
	file *ast.SourceFile

	// nodeGlobals is whether every worker that reaches the file has Node's globals.
	nodeGlobals bool

	// worker is the one a finding names: the first, by entry, that reaches the file without Node's globals, or the
	// first that reaches it when every one has them.
	worker workerd.Worker

	// reachedBy is every worker that reaches the file, in the order the run lists them, so a reference wrangler's
	// bundle replaces is known to be replaced in each (workerdReplaced).
	reachedBy []workerd.Worker
}

// workerdClosure is one program's files that run on workerd, by path, for one list of workers.
type workerdClosure struct {
	members map[tspath.PathKey]workerdMember
}

// workerdClosureCache holds one closure, for the reason nextConfigurationClosureCache gives: the closure is a fact
// about the whole run, built once per program. It is keyed on the workers too, since they come from the run's
// options and not from the program.
var workerdClosureCache struct {
	sync.Mutex
	program rule.ProgramIdentity
	workers []workerd.Worker
	closure *workerdClosure
}

// workerdMembership says whether a file runs on workerd, and under what. A nil program, one that could not be
// built, has no closure.
func workerdMembership(
	program rule.Program,
	workers []workerd.Worker,
	sourceFile *ast.SourceFile,
) (workerdMember, bool) {
	if program == nil || sourceFile == nil {
		return workerdMember{}, false
	}
	workerdClosureCache.Lock()
	defer workerdClosureCache.Unlock()
	member, found := workerdClosureFor(program, workers).members[sourceFile.PathKey()]
	return member, found
}

// workerdClosureFor returns the program's closure for workers, building it on the first ask. The caller holds the
// cache's lock.
func workerdClosureFor(program rule.Program, workers []workerd.Worker) *workerdClosure {
	if workerdClosureCache.program == program.Identity() && workerdClosureCache.closure != nil &&
		slices.EqualFunc(workerdClosureCache.workers, workers, workerd.Worker.Equal) {
		return workerdClosureCache.closure
	}
	closure := &workerdClosure{members: map[tspath.PathKey]workerdMember{}}
	// One walk per entry, shared by the entry's two modes when a config runs it in both.
	reachedByEntry := map[string][]*ast.SourceFile{}
	for _, worker := range workers {
		reached, walked := reachedByEntry[worker.Entry]
		if !walked {
			reached = workerdReached(program, worker.Entry)
			reachedByEntry[worker.Entry] = reached
		}
		for _, file := range reached {
			member, seen := closure.members[file.PathKey()]
			if !seen {
				closure.members[file.PathKey()] = workerdMember{
					file:        file,
					nodeGlobals: worker.NodeGlobals,
					worker:      worker,
					reachedBy:   []workerd.Worker{worker},
				}
				continue
			}
			if member.nodeGlobals && !worker.NodeGlobals {
				member.worker = worker
			}
			member.nodeGlobals = member.nodeGlobals && worker.NodeGlobals
			member.reachedBy = append(member.reachedBy, worker)
			closure.members[file.PathKey()] = member
		}
	}
	workerdClosureCache.program = program.Identity()
	workerdClosureCache.workers = slices.Clone(workers)
	workerdClosureCache.closure = closure
	return closure
}

// workerdReached is the entry and every project file it loads, transitively, through any specifier that resolves to
// one: relative or through `paths`. Nothing when the program doesn't hold the entry.
func workerdReached(program rule.Program, entry string) []*ast.SourceFile {
	start := program.GetSourceFile(entry)
	if start == nil || start.IsDeclarationFile {
		return nil
	}
	reached := []*ast.SourceFile{start}
	seen := map[tspath.PathKey]bool{start.PathKey(): true}
	for index := 0; index < len(reached); index++ {
		file := reached[index]
		// The names file uses as values, read on the first import that asks, so a file walks its tree once.
		var valueUses map[string]bool
		valueUsesOfFile := func() map[string]bool {
			if valueUses == nil {
				valueUses = workerdValueUsedImports(file)
			}
			return valueUses
		}
		for _, specifier := range file.Imports() {
			if !workerdImportLoads(program, file, specifier, valueUsesOfFile) {
				continue
			}
			target := nextConfigurationLoadedFile(program, nextConfigurationLoadedName(program, file, specifier))
			if target == nil || seen[target.PathKey()] ||
				strings.Contains(target.FileName().AsString(), "/node_modules/") {
				continue
			}
			seen[target.PathKey()] = true
			reached = append(reached, target)
		}
	}
	return reached
}

// workerdImportLoads says whether esbuild keeps an import of file in a worker's bundle, by its rule for a TypeScript
// file (js_parser.go's scan of imports and exports, and config.TSConfig.UnusedImportFlags): a static import
// declaration that has bindings loads only when one of them is used as a value (workerdValueUsedImports), so `import
// {} from` and `import { type A } from` load nothing; one with none, `import './setup'`, always loads; and under the
// tsconfig's verbatimModuleSyntax every import not written `import type` loads. Every other specifier, a re-export,
// an `import x = require(...)`, a dynamic `import()` or `require()`, loads as nextConfigurationSpecifierLoads says:
// esbuild keeps an `export { x } from` whatever x is, since one file alone can't say whether x is a type, and never
// drops an import-equals that calls `require`.
//
// esbuild keeps an unused import too under `preserveValueImports`, or under `importsNotUsedAsValues` set to
// `preserve` or `error`. tsgo's compiler options carry neither, and the tsconfig's raw text is not read for them, so
// in a project that sets one a file reached only through such an import goes unjudged: a gap that can leave a finding
// unsaid, never one that reports wrongly. A file the binder has not bound has no scopes to read, so every import of it
// loads.
//
// valueUsesOfFile answers the names file uses as values.
func workerdImportLoads(
	program rule.Program,
	file *ast.SourceFile,
	specifier *ast.Node,
	valueUsesOfFile func() map[string]bool,
) bool {
	declaration := specifier.Parent
	if declaration == nil || declaration.Kind != ast.KindImportDeclaration {
		return true
	}
	if declaration.AsImportDeclaration().ImportClause == nil || program.Options().VerbatimModuleSyntax.IsTrue() ||
		!file.IsBound() {
		return true
	}
	valueUses := valueUsesOfFile()
	bindings := imports.BindingsOf(declaration)
	names := []*ast.Node{bindings.Default}
	if bindings.Namespace != nil {
		names = append(names, bindings.Namespace.Name())
	}
	// A named import written `type` binds nothing esbuild keeps: it drops the specifier as it parses.
	for _, named := range bindings.Named {
		if !named.AsImportSpecifier().IsTypeOnly {
			names = append(names, named.Name())
		}
	}
	for _, name := range names {
		if name != nil && valueUses[name.Text()] {
			return true
		}
	}
	return false
}

// workerdValueUsedImports are the names file imports that some reference uses as a value: an identifier naming an
// import of the file's scope, in a value position (workerdReadsAsValue), that no value declaration of an enclosing
// scope shadows. Like esbuild's count, a use inside code that never runs counts.
func workerdValueUsedImports(file *ast.SourceFile) map[string]bool {
	fileScope := file.AsNode().Locals()
	used := map[string]bool{}
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier {
			symbol := fileScope.Get(node.Text())
			if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 && !used[node.Text()] &&
				workerdReadsAsValue(node) && !workerdShadowed(node) {
				used[node.Text()] = true
			}
			return false
		}
		node.ForEachChild(visit)
		return false
	}
	file.AsNode().ForEachChild(visit)
	return used
}

// workerdReadsAsValue says whether an identifier is a use esbuild counts, which is every one its parse keeps as an
// expression, since it skips type syntax whole. A value reference (reference.IsValueReference) outside every position
// that names types alone (ast.IsValidTypeOnlyAliasUseSite: an annotation, a generic argument, a `typeof x` type query,
// `x.Member` in a type, `implements`, a `declare`) counts, and so do a shorthand property `{ x }`, a decorator, a JSX
// tag that names a component and `ns.member` read in an expression. So do three names TypeScript lets a type-only
// binding stand in: a local `export { x }`, whose name esbuild resolves and counts a use (its SExportClause visit),
// since one file alone can't say x is a type; `export default x` and `export = x`, whose value esbuild visits as an
// expression; and the root of `import y = x.z`, whose use esbuild keeps counted even when it drops the declaration.
func workerdReadsAsValue(node *ast.Node) bool {
	parent := node.Parent
	if parent == nil {
		return false
	}
	switch parent.Kind {
	case ast.KindExportSpecifier:
		specifier := parent.AsExportSpecifier()
		declaration := ast.FindAncestorKind(parent, ast.KindExportDeclaration)
		return declaration != nil && declaration.AsExportDeclaration().ModuleSpecifier == nil &&
			!declaration.AsExportDeclaration().IsTypeOnly && !specifier.IsTypeOnly &&
			(specifier.PropertyName == nil || specifier.PropertyName == node)
	case ast.KindExportAssignment:
		return parent.Expression() == node
	case ast.KindJsxOpeningElement, ast.KindJsxSelfClosingElement, ast.KindJsxClosingElement:
		return reference.IsValueReference(node)
	}
	entity := node
	for entity.Parent != nil && ast.IsQualifiedName(entity.Parent) && entity.Parent.AsQualifiedName().Left == entity {
		entity = entity.Parent
	}
	if importEquals := entity.Parent; importEquals != nil && ast.IsImportEqualsDeclaration(importEquals) &&
		importEquals.AsImportEqualsDeclaration().ModuleReference == entity {
		return !importEquals.AsImportEqualsDeclaration().IsTypeOnly
	}
	return reference.IsValueReference(node) && !ast.IsValidTypeOnlyAliasUseSite(node)
}

// workerdShadowed says whether a value declaration of a scope between an identifier and its file binds its name, by
// the binder's tables: a local, a parameter, a function or a class of that name is what the identifier reads, not
// the file's import. A declaration that names a type alone, an interface or a type parameter, shadows no value.
func workerdShadowed(node *ast.Node) bool {
	for scope := node.Parent; scope != nil && scope.Kind != ast.KindSourceFile; scope = scope.Parent {
		if symbol := scope.Locals().Get(node.Text()); symbol != nil && symbol.Flags()&ast.SymbolFlagsValue != 0 {
			return true
		}
	}
	return false
}
