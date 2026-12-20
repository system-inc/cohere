// Package tailwind_entry_point finds where a project's Tailwind stylesheet and installed tailwindcss are, and reads
// the settings that name them. It imports no rule, so zero config's detection
// (internal/typescript_language/detected_sets) and the driver can ask where the stylesheet is without linking the
// Tailwind rules, which read the same answer to build the design system.
package tailwind_entry_point

import "path/filepath"

// entryPointCandidates are the paths a project's root stylesheet is looked for at,
// in order.
//
// A fixed list rather than a search, and that is the decision rather than a shortcut. A glob for
// `**/*.css` on a repository this size walks `node_modules` and every build output, which costs
// more than the design system it is trying to find and can pick a stylesheet nobody imports. The first two
// are where a Structure project keeps its theme, source/theme/styles/theme.css once it has moved it there and
// app/_theme/styles/theme.css until then, in the order cohere:system-inc/structure names them (#e9cv52v); the
// rest are the conventional Tailwind 4 locations.
//
// A project that puts its stylesheet somewhere else gets ErrNoTailwindEntryPoint, which is a rule
// declining loudly rather than a rule reporting a clean tree. That is the right failure: adding a
// path here is a one-line change, and a wrong-stylesheet guess is a whole run of wrong answers.
var entryPointCandidates = []string{
	filepath.Join("source", "theme", "styles", "theme.css"),
	filepath.Join("app", "_theme", "styles", "theme.css"),
	filepath.Join("app", "globals.css"),
	filepath.Join("src", "app", "globals.css"),
	filepath.Join("styles", "globals.css"),
	filepath.Join("src", "styles", "globals.css"),
	filepath.Join("app", "theme.css"),
}

// FindEntryPoint returns the project's root stylesheet, or empty when there is none.
//
// fileExists answers for files only, never directories. The design system asks the program's
// filesystem, so the run cache records each probe. Zero config's detection of cohere:tailwind
// (internal/typescript_language/detected_sets) calls it too, and must find the same stylesheet the rules then read, so
// there is one search rather than two that could disagree.
func FindEntryPoint(projectRoot string, fileExists func(path string) bool) string {
	for _, candidate := range entryPointCandidates {
		path := filepath.Join(projectRoot, candidate)
		if fileExists(path) {
			return path
		}
	}
	return ""
}

// FindPackageRoot walks up from a directory looking for an installed `tailwindcss`.
//
// Upward from the stylesheet rather than from the project root, because that is how Node resolves
// and because a monorepo hoists: this repository's stylesheet is several directories below the
// `node_modules` that holds its Tailwind. The walk stops at the filesystem root.
func FindPackageRoot(start string, fileExists func(path string) bool) string {
	directory := start
	for {
		candidate := filepath.Join(directory, "node_modules", "tailwindcss")
		if fileExists(filepath.Join(candidate, "index.css")) {
			return candidate
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return ""
		}
		directory = parent
	}
}
