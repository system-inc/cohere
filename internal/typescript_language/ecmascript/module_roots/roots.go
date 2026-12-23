// Package module_roots decides which files are alive with no importer: a framework loads them by
// filename, a test runner by glob, a computed `import()` by directory.
//
// It lives on the shared shelf because two consumers ask the same question and must not disagree.
// The unused report spares these files from "nothing references this", and
// nexus/consistency-require-constant-casing declines to tell an exported camelCase constant in one of
// them to drop its `export`. A rule package may import only leaf packages (see
// `TestRulePackagesStayLeaves`), and the report's own package is deep, so the conventions live here
// and both read them.
package module_roots

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// Reason is why a file is alive regardless of whether anything imports it.
//
// It is carried rather than reduced to a boolean because the report has to be able to say which
// convention spared a file. A reader who disagrees with the analysis needs to see the reason to
// know whether the analysis is wrong or their belief is.
type Reason string

const (
	// ReasonNextAppRoute is a file the Next.js App Router loads by filesystem convention. No import
	// statement for one of these exists anywhere in the tree, by design.
	ReasonNextAppRoute Reason = "Next.js App Router convention"

	// ReasonNextPagesRoute is the older `pages/` directory convention, loaded the same way.
	ReasonNextPagesRoute Reason = "Next.js pages/ convention"

	// ReasonNextInstrumentation is a framework hook Next.js calls by name at process start.
	ReasonNextInstrumentation Reason = "Next.js framework hook"

	// ReasonBuildConfiguration is a config file a build tool loads by name.
	ReasonBuildConfiguration Reason = "build configuration, loaded by name"

	// ReasonTest is a test file, which a runner loads by glob rather than by import.
	ReasonTest Reason = "test file"

	// ReasonDeclaration is a `.d.ts`, which declares rather than defines and is often ambient.
	ReasonDeclaration Reason = "type declaration file"

	// ReasonDynamicImportTarget is a file reachable only through a template-literal `import()`.
	//
	// This is the class that would have done the most damage. Measured on the ahra tree: 532 locale
	// files under `translations/` directories are loaded exclusively as
	// `import(`.../translations/${localeCode}`)`, so no static import to them exists and a naive
	// reference index reports every one as unused. The specifier is computed at runtime, so no
	// static analysis can resolve it, which means the honest answer is to treat the directory a
	// computed specifier points into as rooted, rather than to pretend the reference was found.
	ReasonDynamicImportTarget Reason = "reachable only through a computed import() specifier"

	// ReasonTypeScriptConfigEntry is a file the tsconfig named directly in `files`.
	ReasonTypeScriptConfigEntry Reason = "named directly by the tsconfig"
)

// nextAppRouterFiles are the App Router's reserved filenames. Next.js loads each by convention when
// it appears in a route directory, so none of them is ever imported.
//
// Measured on the ahra tree rather than taken from the framework docs, because the docs list files
// this codebase does not use and a root set carrying entries nothing matches is a root set nobody
// can check. Present here and counted: route.ts (161), page.tsx (83), layout.tsx (9),
// not-found.tsx (2), error.tsx (2). The rest are listed because their absence today is a fact about
// this tree at this moment rather than a property of the framework, and a route added tomorrow must
// not be reported as dead the day it lands.
var nextAppRouterFiles = map[string]bool{
	"page":            true,
	"layout":          true,
	"route":           true,
	"template":        true,
	"loading":         true,
	"error":           true,
	"global-error":    true,
	"not-found":       true,
	"default":         true,
	"forbidden":       true,
	"unauthorized":    true,
	"sitemap":         true,
	"robots":          true,
	"manifest":        true,
	"opengraph-image": true,
	"twitter-image":   true,
	"icon":            true,
	"apple-icon":      true,
}

// buildConfigFiles are files a build tool loads by name from a project root. Next.js's project entries, middleware,
// proxy, instrumentation and instrumentation-client, are next_js's list (next_js.IsProjectEntryName), which IsRoot
// reads beside this one, so the files Next loads by name are told one way here and in the file-name rules.
//
// The Next.js and OpenNext configuration files are the framework's. The capitalized ones are Structure's own
// convention: a Structure project keeps Project.tsx and Tailwind.ts at its root, where Structure's
// tooling and the Tailwind build read them by name rather than application code importing them. They
// are here because measuring the consumer trees found them, not because a framework document lists
// them. LintConfiguration stays because ESLint loads one by name through `--config`, and two of
// ahra's have no importer at all. Structure's own source/theme/TailwindConfiguration.ts needs no entry:
// the root Tailwind.ts imports it.
var buildConfigFiles = map[string]bool{
	"next.config":             true,
	"open-next.config":        true,
	"Project":                 true,
	"Tailwind":                true,
	"LintConfiguration":       true,
	"TypeScriptConfiguration": true,
	"next-env":                true,
}

// WithinRouteDirectory reports whether a path, read from the project root, sits under a Next.js `app` directory.
//
// It matches any `app` segment rather than only a project-root one, because this tree nests whole
// Next.js projects under `projects/` and each has its own. A single-rooted check would have covered
// the top-level app and reported every route in `projects/www-ahra-ai/app/` as dead.
//
// It is exported for nexus/correctness-require-environment-entered-first, which tells a root layout by the folders
// between it and its app directory, each one this answers true for, so the two read an app directory one way.
func WithinRouteDirectory(fileName string) bool {
	return hasPathSegment(fileName, "app") || hasPathSegment(fileName, "src")
}

// withinPagesDirectory reports whether a path sits under a `pages` directory, where every file is a
// route regardless of its name.
//
// The `_components` and similar underscore-prefixed directories are private by Next.js convention
// and are not routes, so they are excluded: a component parked in `pages/_components/` really can be
// unused, and rooting it would hide the finding.
func withinPagesDirectory(fileName string) bool {
	if !hasPathSegment(fileName, "pages") {
		return false
	}
	for _, segment := range strings.Split(fileName, "/") {
		if strings.HasPrefix(segment, "_") {
			return false
		}
	}
	return true
}

// hasPathSegment reports whether name contains segment as a whole path component, so `app` does not
// match `apple` and `pages` does not match `pagestate`.
func hasPathSegment(name string, segment string) bool {
	for _, part := range strings.Split(name, "/") {
		if part == segment {
			return true
		}
	}
	return false
}

func baseName(path string) string {
	if index := strings.LastIndex(path, "/"); index >= 0 {
		return path[index+1:]
	}
	return path
}

// stripExtension removes one trailing extension, leaving `.d` on a declaration file so the caller
// can still recognize it.
func stripExtension(base string) string {
	if index := strings.LastIndex(base, "."); index > 0 {
		return base[:index]
	}
	return base
}

// Build collects the conventions that make a file alive regardless of what imports it, for the
// project rooted at projectRoot, which every folder convention is read from.
//
// The dynamic-import directories are discovered from the program rather than configured, so a
// directory that becomes dynamically loaded is covered the day it is written.
func Build(projectRoot string, files []*ast.SourceFile) *Set {
	roots := &Set{projectRoot: projectRoot}

	seen := map[string]bool{}
	for _, file := range files {
		for _, directory := range computedImportDirectories(file) {
			if !seen[directory] {
				seen[directory] = true
				roots.dynamicImportDirectories = append(roots.dynamicImportDirectories, directory)
			}
		}
	}
	return roots
}

// computedImportDirectories finds the directories a template-literal `import()` can reach.
//
// # Why this exists, measured rather than imagined
//
// This is the class that would have done the most damage to the report's credibility. On the ahra
// tree, 532 locale files live under `translations/` directories and are loaded exclusively as
// `import(`@structure/source/.../translations/${localeCode}`)`. Not one of them has a static import
// anywhere. A reference index without this treats every one as unused, and a report whose first
// screen is 532 live translation files is a report nobody reads to the second screen.
//
// The specifier is computed at runtime, so no static analysis can resolve which file a given
// `${localeCode}` selects. The honest move is therefore to root the whole directory the literal
// prefix points into, rather than to pretend a reference was found or to resolve a specifier that
// genuinely is not knowable until the program runs.
//
// Only a file the parser marked as holding an `import()` is walked: it marks one as it reads the `import` a call is
// made of, so an unmarked file has none. Few do, and walking every node of the 5,309 files of an API took 28ms, twice a
// run.
func computedImportDirectories(file *ast.SourceFile) []string {
	if file.Flags&ast.NodeFlagsPossiblyContainsDynamicImport == 0 {
		return nil
	}
	var directories []string
	fileName := file.FileName()

	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node == nil {
			return false
		}
		if node.Kind == ast.KindCallExpression {
			call := node.AsCallExpression()
			if call.Expression != nil && call.Expression.Kind == ast.KindImportKeyword &&
				call.Arguments != nil && len(call.Arguments.Nodes) > 0 {
				argument := call.Arguments.Nodes[0]
				if argument.Kind == ast.KindTemplateExpression {
					if prefix := templateHeadText(argument); prefix != "" {
						if directory := resolveSpecifierDirectory(prefix, fileName.AsString()); directory != "" {
							directories = append(directories, directory)
						}
					}
				}
			}
		}
		node.ForEachChild(visit)
		return false
	}
	file.AsNode().ForEachChild(visit)
	return directories
}

// templateHeadText returns the literal text before the first substitution in a template.
func templateHeadText(node *ast.Node) string {
	template := node.AsTemplateExpression()
	if template == nil || template.Head == nil {
		return ""
	}
	return template.Head.Text()
}

// resolveSpecifierDirectory turns the literal prefix of a computed specifier into a directory
// suffix that a file path can be matched against.
//
// It deliberately returns a path suffix rather than a resolved absolute path. Resolving the alias
// (`@structure/...`) would mean reimplementing module resolution for a specifier that is not fully
// known, and getting that wrong fails silently in the direction that reports live files as dead.
// Matching on the trailing directory is coarser and cannot make that mistake.
func resolveSpecifierDirectory(prefix string, fileName string) string {
	trimmed := strings.TrimSuffix(prefix, "/")
	if trimmed == "" {
		return ""
	}
	index := strings.LastIndex(trimmed, "/")
	if index < 0 {
		return ""
	}
	// The last literal segment is the directory the computed part selects a file from.
	segment := trimmed[index+1:]
	if segment == "" || strings.Contains(segment, "$") {
		return ""
	}
	_ = fileName
	return "/" + segment + "/"
}
