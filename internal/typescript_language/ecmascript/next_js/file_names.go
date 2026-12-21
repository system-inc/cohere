package next_js

import (
	"strings"
)

// conventionFileBaseNames are the base names Next.js reads from the filesystem by name.
//
// This is the framework's grammar, not an allowance. Next resolves a route segment by finding a file
// literally called `page` or `layout`, so the file's name is fixed before anyone writes the component
// in it, and there is no rename that would satisfy a naming rule without breaking the route. The
// component name in these files is free to carry what the path cannot, and it does: measured on the
// ahra tree on 2026-10-01, 77 of 80 `page.tsx` files default-export a `<Route>PageRoute` and every
// layout a `<Segment>Layout`. That is a naming convention of its own, and enforcing it would be a
// separate rule rather than a reading of structure/consistency-require-matching-file-name, which
// leaves these files alone, as nexus's file-name rules do.
//
// The list is Next 16.3.1's own, read from the installed build rather than from memory:
// `FILE_TYPES` and `HTTP_ACCESS_FALLBACKS` in `next/dist/build/webpack/loaders/next-app-loader`
// (layout, template, error, loading, global-error, global-not-found, not-found, forbidden,
// unauthorized), plus page, route and default, plus `mdx-components`, which Next resolves at the
// project root. The metadata image conventions are below, because they take a numeric suffix.
//
// It is wider than `FileContext.IsSpecialNextJsFile`, which names six of these plus route. Widening
// that one would move every rule reading it, `react-component-require-named-export` among them, and
// whether `template.tsx` should be exempt from those is their question rather than this list's.
//
// The base name alone decides, as it does in `FileContextFor`, so a `page.tsx` outside an app
// directory is exempt too. Measured, there is none in the ahra tree, and such a file's name is
// lowercase, which no component name can match anyway.
var conventionFileBaseNames = map[string]bool{
	"page":             true,
	"layout":           true,
	"template":         true,
	"loading":          true,
	"error":            true,
	"global-error":     true,
	"not-found":        true,
	"global-not-found": true,
	"forbidden":        true,
	"unauthorized":     true,
	"default":          true,
	"route":            true,
	"mdx-components":   true,

	// The metadata routes that are plain functions rather than images. They are `.ts` in practice
	// and listed for the `.tsx` spelling Next also accepts.
	"sitemap":  true,
	"robots":   true,
	"manifest": true,
}

// metadataImageBaseNames are the generated-image conventions, which Next also matches with a
// single trailing digit: `icon1.tsx` and `opengraph-image2.tsx` are routes. The pattern is
// `<name>\d?` in `next/dist/lib/metadata/is-metadata-route.js`.
var metadataImageBaseNames = []string{"icon", "apple-icon", "opengraph-image", "twitter-image"}

// writtenFileNames are the files Next.js writes into the project itself, under the name it chooses: `next-env.d.ts`,
// which `next dev` and `next build` rewrite at the project root on every run, so a rename is undone by the next one.
var writtenFileNames = map[string]bool{
	"next-env.d.ts": true,
}

// ProjectEntry is which of Next.js's compilations a project entry starts: the server's or the browser's.
type ProjectEntry int

const (
	// NoProjectEntry is a file Next.js doesn't read as a project entry.
	NoProjectEntry ProjectEntry = iota

	// ServerEntry is a project entry Next.js runs on the server, before a request reaches a route or as the
	// server starts.
	ServerEntry

	// BrowserEntry is a project entry Next.js bundles for the browser, which runs it before the page hydrates.
	BrowserEntry
)

// projectEntryBaseNames are the files Next.js reads by name at the project's root, or in its `src` folder, rather than
// in a route, each with the compilation it starts: `middleware.ts` and `proxy.ts`, run before a request reaches a
// route (`proxy` is Next 16's name for middleware, and Next reads either), `instrumentation.ts`, whose `register` Next
// calls once as the server starts, and `instrumentation-client.ts`, which Next bundles for the browser and runs before
// the page hydrates. The names are Next 16.5.1's own, read from the installed build: `MIDDLEWARE_FILENAME`,
// `PROXY_FILENAME` and `INSTRUMENTATION_HOOK_FILENAME` in `next/dist/lib/constants`, and the
// `private-next-instrumentation-client-user` alias in `next/dist/build/create-compiler-aliases`, each resolved at the
// root or in `src`. The folder and file casing census on 2026-12-06 (#c3rekvk) found middleware in two apps and
// instrumentation in two, and www-phi-health keeps an `instrumentation-client.ts` (#kpfs3f6).
//
// They are not conventionFileBaseNames, which every rule reading IsConventionFile takes for a route file wherever it
// sits, and a `middleware.ts` deep in a module is no route and no entry, so it is the project's own name.
var projectEntryBaseNames = map[string]ProjectEntry{
	"middleware":             ServerEntry,
	"proxy":                  ServerEntry,
	"instrumentation":        ServerEntry,
	"instrumentation-client": BrowserEntry,
}

// sourceFolder is the one folder Next.js looks in for its project entries besides the project root.
const sourceFolder = "src"

// ProjectEntryAt is the compilation a file starts when Next.js reads it by name where it sits, and NoProjectEntry for
// any other file. The file is told by its base name, its name without its folder or its extension, and by its
// folders, the ones between the project root and the file, outermost first: an entry sits at the project root,
// folders empty, or in the root's `src` folder, folders holding `src` alone.
func ProjectEntryAt(fileBaseName string, folders []string) ProjectEntry {
	if len(folders) == 0 || (len(folders) == 1 && folders[0] == sourceFolder) {
		return projectEntryBaseNames[fileBaseName]
	}
	return NoProjectEntry
}

// IsProjectEntryName reports a base name Next.js reads as a project entry, wherever the file sits. A reader that
// can't tell where the project's root is, or that errs toward a file being alive, asks this rather than
// ProjectEntryAt.
func IsProjectEntryName(fileBaseName string) bool {
	return projectEntryBaseNames[fileBaseName] != NoProjectEntry
}

// requestEntryBaseNames are the project entries Next.js runs before a request reaches a route: `middleware` and
// `proxy`, Next 16's name for it.
var requestEntryBaseNames = map[string]bool{
	"middleware": true,
	"proxy":      true,
}

// IsRequestEntryName reports a base name of a project entry Next.js runs before a request reaches a route, middleware
// or proxy. Where it sits is ProjectEntryAt's question.
func IsRequestEntryName(fileBaseName string) bool {
	return requestEntryBaseNames[fileBaseName]
}

// LayoutBaseName is the base name of a layout, which Next.js renders every route under its folder inside.
const LayoutBaseName = "layout"

// ownRouteBaseNames are the convention files Next.js builds into a route module of their own, which renders under no
// layout: `route`, a route handler, `global-error`, which replaces the root layout when that fails, and the metadata
// routes that are plain functions. The metadata images are metadataImageBaseNames.
var ownRouteBaseNames = map[string]bool{
	"route":        true,
	"global-error": true,
	"sitemap":      true,
	"robots":       true,
	"manifest":     true,
}

// IsOwnRouteModule reports a base name Next.js builds into a route module of its own, which renders under no layout:
// a route handler, `global-error`, or a metadata route, an image's numbered spelling among them. A page, a nested
// layout, a template and the rest render inside their root layout's route module, so they aren't.
func IsOwnRouteModule(fileBaseName string) bool {
	return ownRouteBaseNames[fileBaseName] || isMetadataImageName(fileBaseName)
}

// IsConventionFile reports a base name, the file's name without its folder or its extension, that Next.js reads by
// name.
func IsConventionFile(fileBaseName string) bool {
	return conventionFileBaseNames[fileBaseName] || isMetadataImageName(fileBaseName)
}

// isMetadataImageName reports a base name of a generated-image convention, plain or with its one trailing digit.
func isMetadataImageName(fileBaseName string) bool {
	for _, imageBaseName := range metadataImageBaseNames {
		if fileBaseName == imageBaseName {
			return true
		}
		// One digit and only one, matching Next's `\d?`. `icon12.tsx` is not a route.
		if len(fileBaseName) == len(imageBaseName)+1 && strings.HasPrefix(fileBaseName, imageBaseName) {
			last := fileBaseName[len(fileBaseName)-1]
			if last >= '0' && last <= '9' {
				return true
			}
		}
	}
	return false
}

// IsWrittenByNext reports a file name, without its folder, that Next.js writes into the project under a name of its
// own choosing.
func IsWrittenByNext(fileName string) bool {
	return writtenFileNames[fileName]
}
