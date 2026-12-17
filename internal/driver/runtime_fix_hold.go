package driver

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// runtimeFixHold is what the fix phase holds for the runtimes (applyProposedFixes), each set by the base program's
// cleaned file names: linted, the files the runtimes will lint, where an unused-disable repair is the runtimes' to
// judge; and held, the files their programs will type-check, linted among them, where a repair from a rule that reads
// the program lands only when every runtime that type-checks the file agrees and its type check still passes
// (askRuntimes), since the project's program alone proposed it. checkedBy is, for each file in held, the runtimes
// that type-check it, as indexes into runtimes, and the rest is what askRuntimes builds their programs from.
type runtimeFixHold struct {
	linted    map[string]bool
	held      map[string]bool
	checkedBy map[string][]int
	runtimes  []heldRuntime

	invocation    *cohereInvocation
	location      projectLocation
	graph         *program.Graph
	configuration *settings.Configuration
}

// heldRuntime is a runtime the fix phase may ask about a repair, with the roots its program is built from.
type heldRuntime struct {
	runtime projectRuntime
	roots   []string
}

// runtimeFixHoldBeforeFix is what the fix phase holds for the runtimes, read before it (#zbed9xx): for each runtime,
// the files its program will hold, from its roots along every import, and the files it will lint, its run-time reach
// among the files its settings govern and no ignore keeps from lint, as lintRuntime reads it. The runtimes are built
// after the fix phase, from the bytes it leaves, so both are read before it, from the same bytes:
//
//   - from graph, the base program, when the runtime resolves every import as the base does
//     (program.SameModuleResolution), its type directives name only libraries (program.TypesBeyondLibraries), and
//     no file the base reaches from its roots carries a `/// <reference>`, since both reaches are then the same, and
//     that costs nothing;
//   - otherwise from the runtime's own program, built here for them alone, on one checker, and dropped: a runtime
//     whose `paths`, conditions, resolution, allowJs or type roots are its own, or whose files a reference directive
//     adds to, holds files the base's reach can't say.
//
// Empty for a run that neither type-checks nor lints, and when no runtime roots a file. A fix that changes a file's
// imports can leave a file in it that no runtime lints or holds after the fix, whose repairs then wait a run.
func runtimeFixHoldBeforeFix(
	invocation *cohereInvocation,
	location projectLocation,
	graph *program.Graph,
	configuration *settings.Configuration,
	runtimesRun bool,
) (runtimeFixHold, error) {
	if !runtimesRun || graph == nil || configuration == nil {
		return runtimeFixHold{}, nil
	}
	linted := map[tspath.PathKey]bool{}
	// held is, for each file some runtime type-checks, the runtimes that do, as indexes into runtimes.
	held := map[tspath.PathKey][]int{}
	var runtimes []heldRuntime
	for _, runtime := range projectRuntimesOf(configuration, location.Root) {
		roots := runtimeRoots(graph, configuration, runtime)
		if len(roots) == 0 {
			continue
		}
		index := len(runtimes)
		runtimes = append(runtimes, heldRuntime{runtime: runtime, roots: roots})
		holds := func(sourceFile *ast.SourceFile) {
			if !slices.Contains(held[sourceFile.PathKey()], index) {
				held[sourceFile.PathKey()] = append(held[sourceFile.PathKey()], index)
			}
		}
		reachGraph := graph
		runtimeConfiguration, readError := program.ReadProjectConfiguration(runtime.runtime.Configuration)
		if readError != nil {
			return runtimeFixHold{}, fmt.Errorf("reading the %s runtime's tsconfig: %w", runtime.label(), readError)
		}
		// The base's reach is the runtime's only when it resolves every import alike, holds no project file through
		// its own type directives, and reaches no reference directive, which ImportReach does not follow.
		var reached map[string]bool
		if program.SameModuleResolution(graph.Program.Options(), runtimeConfiguration.CompilerOptions) &&
			!program.TypesBeyondLibraries(runtimeConfiguration.CompilerOptions) {
			importReach, reachError := graph.ImportReach(roots)
			if reachError != nil {
				return runtimeFixHold{}, fmt.Errorf("reading what the %s runtime holds: %w", runtime.label(),
					reachError)
			}
			if !graph.CarriesReferenceDirectives(importReach) {
				reached = importReach
			}
		}
		if reached == nil {
			built, buildError := program.Build(program.Options{
				ConfigurationFileName: runtime.runtime.Configuration,
				FallbackModules:       cohereFallbackModules(),
				CurrentDirectory:      location.Root,
				SingleThreaded:        true,
				Roots:                 roots,
				ProjectFileNames:      projectFileNamesOf(graph),
				ContentPack:           openContentPack(invocation, location.Root),
			})
			if buildError != nil {
				return runtimeFixHold{}, fmt.Errorf("building the %s runtime's type graph: %w", runtime.label(),
					buildError)
			}
			reachGraph = built
			for _, sourceFile := range built.ProjectFiles() {
				holds(sourceFile)
			}
		} else {
			for _, sourceFile := range graph.ProjectFiles() {
				if reached[sourceFile.FileName().AsString()] {
					holds(sourceFile)
				}
			}
		}
		reach, reachError := reachGraph.RunTimeReach(roots)
		if reachError != nil {
			return runtimeFixHold{}, fmt.Errorf("reading what the %s runtime loads: %w", runtime.label(), reachError)
		}
		for _, sourceFile := range runtimeLintable(reachGraph, reach, configuration, runtime) {
			linted[sourceFile.PathKey()] = true
			holds(sourceFile)
		}
	}
	hold := runtimeFixHold{
		linted:        map[string]bool{},
		held:          map[string]bool{},
		checkedBy:     map[string][]int{},
		runtimes:      runtimes,
		invocation:    invocation,
		location:      location,
		graph:         graph,
		configuration: configuration,
	}
	for _, sourceFile := range graph.ProjectFiles() {
		fileName := filepath.Clean(sourceFile.FileName().AsString())
		hold.linted[fileName] = linted[sourceFile.PathKey()]
		if checkers := held[sourceFile.PathKey()]; len(checkers) > 0 {
			hold.held[fileName] = true
			hold.checkedBy[fileName] = checkers
		}
	}
	return hold, nil
}
