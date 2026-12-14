package nexus

import (
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/settings/workerd"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// How a rule asks whether a file runs on workerd (#4j38rwd). A file runs there when a worker's entry, the `main` of a
// wrangler config (settings_file.FindWorkers), reaches it through the imports that load when the entry runs, whatever
// folder it sits in. wrangler bundles the entry with esbuild, which honors the tsconfig's `paths`, so an import through
// an alias reaches as a relative one does. An import written `type`, an import type and a JSDoc import name types
// alone and load nothing (imports.SpecifierLoads). A package's own files are the package's, and a
// declaration file loads nothing, so the walk stops at both.
//
// esbuild also drops an import none of whose bindings is used as a value, since in a TypeScript file such an import
// may name types alone (imports.EsbuildKeeps). It decides that from its own parse and scopes with no type checker, so
// the rule's Run and its program fingerprint read the one closure and the rule declares no read beyond the program's
// files and compiler options.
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
				valueUses = imports.ValueUsedImports(file)
			}
			return valueUses
		}
		for _, specifier := range file.Imports() {
			verbatimModuleSyntax := program.Options().VerbatimModuleSyntax.IsTrue()
			if !imports.EsbuildKeeps(file, specifier, verbatimModuleSyntax, valueUsesOfFile) {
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
