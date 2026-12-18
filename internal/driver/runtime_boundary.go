package driver

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/next_configuration"
)

// Next compiles an app route handler in its server layer, where an import of a module opening with `'use client'`
// becomes a reference to it: the module's body, and what only it imports, never runs there. Pages are rendered by SSR
// in the same server process, which does run such a module. So a server runtime runs a `'use client'` file whenever
// Next's server renders a page that reaches it. A runtime that has a route handler root in a Next project does not
// answer for the files that only route handlers reach through a `'use client'` file: its program still holds them,
// since the handler type-checks against their exports, but the project's own program reports and lints them (#zbed9xx).
//
// That holds only while no page is left out. A runtime that runs Next's server (a Worker whose entry is OpenNext's
// build, say) renders every page of the app directory whether or not a root names it, and a page no root names may
// import the `'use client'` file. Cohere can't tell which pages the runtime serves, so one page, layout, template,
// error or not-found file (IsRenderedFile), or one file of the Pages Router (IsPagesRouterPage), that the runtime does
// not root means the stop is not proven, and nothing goes behind the boundary.

// runtimeReaches is what runtime, whose roots are roots and whose program is built from programRoots, answers for in
// graph, a program that holds them under the runtime's resolution: behind, the files it holds that lie only behind a
// `'use client'` file reached through route handler roots, which it neither type-checks for the run nor lints; and
// reach, what it loads at run time, less those. With no route handler root, outside a Next project, or with a rendered
// file of the app or pages directory that no root names, behind is empty and reach is graph.RunTimeReach(roots). Where
// a file is reached both ways it is not behind, so a doubt keeps it.
func runtimeReaches(
	graph *program.Graph,
	runtime projectRuntime,
	roots []string,
	programRoots []string,
) (behind map[string]bool, reach program.RunTimeReach, reachError error) {
	routeRoots, otherRoots, unrootedPage := routeHandlerRoots(graph, runtime, roots)
	if len(routeRoots) == 0 || unrootedPage {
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
	// A program root is never behind: a declaration file (a project's own `.d.ts`, an ambient declaration) is the
	// runtime's to type-check, as it is without a boundary. What only such a root reaches does go behind. A
	// declaration holds types and runs nothing, so it makes no module's body run, and a `'use client'` file it names
	// by `import('./Widget')` in a type position is no more run than one a route handler imports by `import type`.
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

// routeHandlerRoots splits roots into the route handlers of a Next project and the others, and says whether the
// project's app directory holds a rendered file (next_js.IsRenderedFile) that is none of roots. Every root is "other"
// outside a Next project, a project with no next.config at the directory of runtime's settings. The page extensions
// are those next.config sets (next_configuration.PageExtensionsOf). A next.config that wraps its object in a call, as
// `withMdx({...})` does, or spreads a value into it is not read, and then every root is "other", since its pages
// may use extensions the defaults don't name.
func routeHandlerRoots(
	graph *program.Graph,
	runtime projectRuntime,
	roots []string,
) (routes []string, others []string, unrootedPage bool) {
	projectDirectory := filepath.ToSlash(runtime.configuration.Root)
	fileSystem := graph.Program.Host().FS()
	if !next_configuration.Present(func(path string) bool { return fileSystem.FileExists(tspath.RootedFilePath(path)) },
		projectDirectory) {
		return nil, roots, false
	}
	appDirectory := next_js.AppDirectoryOf(projectDirectory, func(directory string) bool {
		return slices.ContainsFunc(graph.ProjectFiles(), func(sourceFile *ast.SourceFile) bool {
			return strings.HasPrefix(sourceFile.FileName().AsString(), directory)
		})
	})
	pageExtensions, unread := next_configuration.PageExtensionsOf(func(path string) (string, bool) {
		return fileSystem.ReadFile(tspath.RootedFilePath(path))
	}, projectDirectory)
	// A next.config whose page extensions can't be read may name ones the defaults don't, whose pages would go
	// unseen, so no root is read as a route handler and nothing goes behind the boundary.
	if unread != "" {
		return nil, roots, false
	}
	for _, root := range roots {
		if next_js.IsRouteHandlerFile(appDirectory, filepath.ToSlash(root), pageExtensions) {
			routes = append(routes, root)
		} else {
			others = append(others, root)
		}
	}
	// With no route handler root nothing can go behind the boundary, so the app and pages directories aren't listed: a
	// browser runtime's run would otherwise read them and miss its replay on every page added.
	if len(routes) == 0 {
		return routes, others, false
	}
	rooted := map[string]bool{}
	for _, root := range roots {
		rooted[filepath.ToSlash(root)] = true
	}
	pagesDirectory := next_js.PagesDirectoryOf(projectDirectory, func(directory string) bool {
		return fileSystem.DirectoryExists(tspath.RootedDirectoryPath(directory))
	})
	isAppPage := func(filePath string) bool { return next_js.IsRenderedFile(appDirectory, filePath, pageExtensions) }
	isPagesFile := func(filePath string) bool {
		return next_js.IsPagesRouterPage(pagesDirectory, filePath, pageExtensions)
	}
	unrootedPage = hasUnrootedFile(fileSystem, appDirectory, rooted, true, map[string]bool{}, isAppPage) ||
		hasUnrootedFile(fileSystem, pagesDirectory, rooted, false, map[string]bool{}, isPagesFile)
	return routes, others, unrootedPage
}

// hasUnrootedFile reports whether a file below directory is one isRendered says Next's server renders and not in
// rooted, listing the directories through fileSystem so a run's cache sees a page added or removed. node_modules is not
// entered, and a folder opening with `_` only when skipPrivate is false: the App Router routes no private folder, and
// the Pages Router has none. visited holds each directory's real path, so a symbolic link that leads back up the tree
// is listed once and the walk ends.
//
// Mutates: visited each directory listed is noted, so the walk never lists it twice
func hasUnrootedFile(
	fileSystem vfs.FS,
	directory string,
	rooted map[string]bool,
	skipPrivate bool,
	visited map[string]bool,
	isRendered func(filePath string) bool,
) bool {
	realDirectory := string(fileSystem.Realpath(tspath.RootedPath(directory)))
	if visited[realDirectory] {
		return false
	}
	visited[realDirectory] = true
	entries := fileSystem.GetAccessibleEntries(tspath.RootedDirectoryPath(directory))
	for _, name := range entries.Files {
		if filePath := directory + "/" + name; isRendered(filePath) && !rooted[filePath] {
			return true
		}
	}
	for _, name := range entries.Directories {
		if (!skipPrivate || !strings.HasPrefix(name, "_")) && name != "node_modules" &&
			hasUnrootedFile(fileSystem, directory+"/"+name, rooted, skipPrivate, visited, isRendered) {
			return true
		}
	}
	return false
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
