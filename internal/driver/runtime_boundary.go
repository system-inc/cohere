package driver

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/next_configuration"
)

// Next compiles an app route handler in its server layer, where an import of a module opening with `'use client'`
// becomes a reference to it: the module's body, and what only it imports, never runs there. Pages are rendered by SSR
// in the same server process, which does run such a module. So a server runtime runs a `'use client'` file only when a
// root that is no route handler reaches it. A runtime that has a route handler root in a Next project does not answer
// for the files that only route handlers reach through a `'use client'` file: its program still holds them, since the
// handler type-checks against their exports, but the project's own program reports and lints them (#zbed9xx).

// runtimeReaches is what runtime, whose roots are roots and whose program is built from programRoots, answers for in
// graph, a program that holds them under the runtime's resolution: behind, the files it holds that lie only behind a
// `'use client'` file reached through route handler roots, which it neither type-checks for the run nor lints; and
// reach, what it loads at run time, less those. With no route handler root, or outside a Next project, behind is empty
// and reach is graph.RunTimeReach(roots). Where a file is reached both ways it is not behind, so a doubt keeps it.
func runtimeReaches(
	graph *program.Graph,
	runtime projectRuntime,
	roots []string,
	programRoots []string,
) (behind map[string]bool, reach program.RunTimeReach, reachError error) {
	routeRoots, otherRoots := routeHandlerRoots(graph, runtime, roots)
	if len(routeRoots) == 0 {
		reach, reachError = graph.RunTimeReach(roots)
		return nil, reach, reachError
	}
	isClient := func(sourceFile *ast.SourceFile) bool { return next_js.HasFileDirective(sourceFile, "use client") }
	held, reachError := graph.ImportReach(programRoots)
	if reachError != nil {
		return nil, program.RunTimeReach{}, reachError
	}
	routeHeld, reachError := graph.ImportReachStopping(routeRoots, isClient)
	if reachError != nil {
		return nil, program.RunTimeReach{}, reachError
	}
	otherHeld := map[string]bool{}
	if len(otherRoots) > 0 {
		if otherHeld, reachError = graph.ImportReach(otherRoots); reachError != nil {
			return nil, program.RunTimeReach{}, reachError
		}
	}
	// A declaration file taken as a root carries no run time, and stays the runtime's, as it is without a boundary.
	behind = map[string]bool{}
	for fileName := range held {
		if routeHeld[fileName] || otherHeld[fileName] || slices.Contains(programRoots, fileName) {
			continue
		}
		behind[fileName] = true
	}
	routeReach, reachError := graph.RunTimeReachStopping(routeRoots, isClient)
	if reachError != nil {
		return nil, program.RunTimeReach{}, reachError
	}
	reach = routeReach
	if len(otherRoots) > 0 {
		otherReach, otherError := graph.RunTimeReach(otherRoots)
		if otherError != nil {
			return nil, program.RunTimeReach{}, otherError
		}
		reach = mergedReach(routeReach, otherReach)
	}
	return behind, reach, nil
}

// routeHandlerRoots splits roots into the route handlers of a Next project and the others. Every root is "other"
// outside a Next project, a project with no next.config at the directory of runtime's settings.
func routeHandlerRoots(
	graph *program.Graph,
	runtime projectRuntime,
	roots []string,
) (routes []string, others []string) {
	projectDirectory := filepath.ToSlash(runtime.configuration.Root)
	fileSystem := graph.Program.Host().FS()
	if !next_configuration.Present(func(path string) bool { return fileSystem.FileExists(tspath.RootedFilePath(path)) },
		projectDirectory) {
		return nil, roots
	}
	appDirectory := next_js.AppDirectoryOf(projectDirectory, func(directory string) bool {
		return slices.ContainsFunc(graph.ProjectFiles(), func(sourceFile *ast.SourceFile) bool {
			return strings.HasPrefix(sourceFile.FileName().AsString(), directory)
		})
	})
	for _, root := range roots {
		if next_js.IsRouteHandlerFile(appDirectory, filepath.ToSlash(root)) {
			routes = append(routes, root)
		} else {
			others = append(others, root)
		}
	}
	return routes, others
}

// mergedReach is the union of two run-time reaches, a dynamic import both read named once.
func mergedReach(first program.RunTimeReach, second program.RunTimeReach) program.RunTimeReach {
	merged := program.RunTimeReach{Files: map[string]bool{}}
	for _, reach := range []program.RunTimeReach{first, second} {
		for fileName := range reach.Files {
			merged.Files[fileName] = true
		}
		for _, unread := range reach.UnresolvedDynamicImports {
			if !slices.Contains(merged.UnresolvedDynamicImports, unread) {
				merged.UnresolvedDynamicImports = append(merged.UnresolvedDynamicImports, unread)
			}
		}
	}
	return merged
}
