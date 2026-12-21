package next_configuration

import (
	"crypto/sha256"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// Which modules only Next's server compilation holds, read from the program's import graph (#7c2y6ad).
//
// Next runs the React Compiler only where it compiles for the browser: get-babel-loader-config.js hands no plugin to
// a server compilation. In the App Router a route's files are server components, and a module joins a browser bundle
// only when a `'use client'` file, or a module such a file imports, imports it. ReactCompilerFor answers one file
// without the graph, so it reads such a module On, and a rule reporting what the compiler does there would report a
// module the compiler never sees. ServerComponentsOnly reads the graph for it.
//
// The graph is the program's: every specifier a file names that loads its module when the file runs
// (imports.SpecifierLoads, so `import type` and `export type` are no edge), resolved to a source file of the program.
// The binder's SourceFile.Imports() holds an `import()` and a `require()` as well as the static forms, so a component
// a client file loads through `next/dynamic(() => import('./Chart'))` is in the browser's reach.
// A module reached by an import whose bindings are used only as types still counts as reached, since dropping such
// an import is the bundler's choice and this doesn't read uses. That errs toward a module reading as in a browser
// bundle, so a rule may report one the compiler never sees, never stay silent on one it does.
//
// The server's roots are the App Router's files Next reads by name (next_js.IsConventionFile under `app` or
// `src/app`) that aren't `'use client'`, and the project's server entries, middleware, proxy and instrumentation
// (next_js.ProjectEntryAt). The browser's roots are every `'use client'` file, the project's browser entry,
// instrumentation-client, and the Pages Router's pages (under `pages` or `src/pages`), which Next renders in the
// browser too. The browser's reach stops at a `'use server'` file, whose actions a client bundle calls by
// reference, never holding their code. A module neither reaches, one nothing imports, isn't only the server's: it is
// in no bundle of the project's, and a rule judges it as its own file says.

// serverComponentsCache holds one reading per program, for the reason reactCompilerCache gives.
var serverComponentsCache struct {
	sync.Mutex
	program rule.ProgramIdentity
	only    map[tspath.PathKey]bool
}

// applicationFolder and pagesFolder are the folders Next reads the App Router's routes and the Pages Router's pages
// from, at the project root or in its `src` folder.
const (
	applicationFolder = "app"
	pagesFolder       = "pages"
)

// bundleRoot is which compilation, if any, starts at a file.
type bundleRoot int

const (
	noRoot bundleRoot = iota
	serverRoot
	browserRoot
)

// ServerComponentsOnly reports whether only Next's server compilation holds sourceFile: a server root reaches it
// through the program's imports, and no browser root does. A rule calling it declares ReadsCompilerOptions,
// ReadsModuleResolution and ReadsOtherFiles, and keeps ServerComponentsOnlyFingerprint in its program fingerprint. A
// nil program or file is no reading, so false.
func ServerComponentsOnly(program rule.Program, sourceFile *ast.SourceFile) bool {
	if program == nil || sourceFile == nil {
		return false
	}
	serverComponentsCache.Lock()
	defer serverComponentsCache.Unlock()
	return serverComponentsOnlyFor(program)[sourceFile.PathKey()]
}

// ServerComponentsOnlyFingerprint is the program fingerprint of a rule that reads ServerComponentsOnly: the path of
// every module only the server holds. A file's answer is whether it is one, so an edit that moves a module into a
// browser bundle or out of one moves this, and an edit that changes no reach holds it.
func ServerComponentsOnlyFingerprint(program rule.Program) [sha256.Size]byte {
	serverComponentsCache.Lock()
	only := serverComponentsOnlyFor(program)
	serverComponentsCache.Unlock()
	names := make([]string, 0, len(only))
	for filePath := range only {
		names = append(names, rule.FingerprintPath(program, string(filePath)))
	}
	slices.Sort(names)
	hash := sha256.New()
	for _, name := range names {
		hash.Write([]byte(name))
		hash.Write([]byte{0})
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}

// CompilerVerdictFingerprint is the program fingerprint of a rule judging what the React Compiler does to a file,
// through ReactCompilerFor and ServerComponentsOnly, as hir.Compilation's callers do: the configuration reader's, and,
// where next.config turns the compiler on, which modules only the server holds. A file's verdict reads those two
// beyond the file and its checker, so an edit to next.config or to what it spreads, or one that moves a module into a
// browser bundle or out of one, moves this, and any other edit replays. Where `sources` name part of the project's
// path, the root is in it too, so a copy of the project elsewhere walks again; otherwise a copy replays.
//
// location is ReactCompilerLocation(program), which the rule's own fingerprint reads and hands in, so the guards
// keying a rule's findings on where the project sits find that read in the rule's file (#5esed6j).
func CompilerVerdictFingerprint(program rule.Program, location string) [sha256.Size]byte {
	hash := sha256.New()
	configuration := ReactCompilerFingerprint(program)
	hash.Write(configuration[:])
	// With the compiler off for the project every file is declined before the graph is asked, so it isn't read.
	if ReactCompilerOf(program).State != ReactCompilerOff {
		serverComponents := ServerComponentsOnlyFingerprint(program)
		hash.Write(serverComponents[:])
		if location != "" {
			hash.Write([]byte("location\x00" + location))
		}
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}

// serverComponentsOnlyFor returns the program's reading, reading it on the first ask. The caller holds the cache's
// lock.
func serverComponentsOnlyFor(program rule.Program) map[tspath.PathKey]bool {
	if serverComponentsCache.program == program.Identity() && serverComponentsCache.only != nil {
		return serverComponentsCache.only
	}
	only := readServerComponentsOnly(program)
	serverComponentsCache.program = program.Identity()
	serverComponentsCache.only = only
	return only
}

// readServerComponentsOnly walks the import graph from each root and keeps what only the server's roots reach.
func readServerComponentsOnly(program rule.Program) map[tspath.PathKey]bool {
	projectRoot := rule.ProjectRoot(program)
	byPath := map[tspath.PathKey]*ast.SourceFile{}
	imported := map[tspath.PathKey][]tspath.PathKey{}
	var serverRoots []tspath.PathKey
	var browserRoots []tspath.PathKey
	for _, file := range program.SourceFiles() {
		// A package's file is no module of the project's, by the program's answer rather than a folder in the
		// file's name (#cqzwpnc).
		if file == nil || file.IsDeclarationFile || program.IsSourceFileFromExternalLibrary(file) {
			continue
		}
		byPath[file.PathKey()] = file
		switch rootOf(projectRoot, file) {
		case serverRoot:
			serverRoots = append(serverRoots, file.PathKey())
		case browserRoot:
			browserRoots = append(browserRoots, file.PathKey())
		}
	}
	for filePath, file := range byPath {
		for _, specifier := range file.Imports() {
			if specifier == nil || !ast.IsStringLiteralLike(specifier) || !imports.SpecifierLoads(specifier) {
				continue
			}
			resolved := program.ResolveModule(file, specifier)
			if !resolved.IsResolved() {
				continue
			}
			target := program.GetSourceFileForResolvedModule(resolved.ResolvedFileName)
			if target == nil || byPath[target.PathKey()] == nil || target.PathKey() == filePath {
				continue
			}
			imported[filePath] = append(imported[filePath], target.PathKey())
		}
	}

	serverReached := reach(serverRoots, imported, func(tspath.PathKey) bool { return true })
	browserReached := reach(browserRoots, imported, func(filePath tspath.PathKey) bool {
		return !next_js.HasFileDirective(byPath[filePath], "use server")
	})
	only := map[tspath.PathKey]bool{}
	for filePath := range serverReached {
		if !browserReached[filePath] {
			only[filePath] = true
		}
	}
	return only
}

// reach is every file the roots reach through imported, the roots included, entering a file only where enters says
// a bundle holds it.
func reach(
	roots []tspath.PathKey,
	imported map[tspath.PathKey][]tspath.PathKey,
	enters func(filePath tspath.PathKey) bool,
) map[tspath.PathKey]bool {
	reached := map[tspath.PathKey]bool{}
	pending := append([]tspath.PathKey(nil), roots...)
	for len(pending) > 0 {
		filePath := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if reached[filePath] || !enters(filePath) {
			continue
		}
		reached[filePath] = true
		pending = append(pending, imported[filePath]...)
	}
	return reached
}

// rootOf says whether a file of the project is a root of the server's graph or the browser's, by its directive and
// where it sits under the project root.
func rootOf(projectRoot string, file *ast.SourceFile) bundleRoot {
	if next_js.HasFileDirective(file, "use client") {
		return browserRoot
	}
	relative, under := strings.CutPrefix(file.FileName().AsString(), strings.TrimSuffix(projectRoot, "/")+"/")
	if !under {
		return noRoot
	}
	folders := strings.Split(path.Dir(relative), "/")
	if folders[0] == "." {
		folders = nil
	}
	stem, _, _ := strings.Cut(path.Base(relative), ".")
	routerFolder := ""
	switch {
	case len(folders) > 0 && folders[0] != "src":
		routerFolder = folders[0]
	case len(folders) > 1:
		routerFolder = folders[1]
	}
	switch next_js.ProjectEntryAt(stem, folders) {
	case next_js.ServerEntry:
		return serverRoot
	case next_js.BrowserEntry:
		return browserRoot
	}
	switch {
	case routerFolder == applicationFolder && next_js.IsConventionFile(stem):
		return serverRoot
	case routerFolder == pagesFolder:
		return browserRoot
	}
	return noRoot
}
