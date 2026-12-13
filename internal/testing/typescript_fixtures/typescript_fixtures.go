// Package typescript_fixtures is how a test finds the TypeScript this repository holds. Under is the walk that finds
// every TypeScript file below a root, outside dependency, build and cache directories and the compiler's checkout: the
// format proofs that the fix pass's guard's tree is the tree the formatter would parse (#dk2502g), estree's and
// native's gated tree tests, walk it from cohere's root, so their corpus is every TypeScript file of ours, adamic/'s
// port among them, whose sources and gaps/ inputs are hundreds of files written in another hand. Those proofs only
// read a file, parse it and compare two results, never writing it, and Cohere.ts keeps the formatter from rewriting
// the gaps/ inputs, whose bytes are what they record.
//
// Go's test cache keys a walk on every directory it lists, each entry's size and time among it, so a Markdown file
// beside a fixture reran those proofs (#0zdyk51, #01vve6z). They run apart, with their gates open, as whole tree
// readers steward keys by the TypeScript files alone (command/steward's whole_tree_readers.Readers), and their
// packages' other tests read none of the tree.
//
// Roots are the directories and files that hold every TypeScript fixture, which guard's
// TestEveryTypeScriptFixtureIsUnderANamedRoot holds whole, so a fixture placed anywhere else fails there by name, and
// whose settings files the public settings reader's test reads.
//
// Copy is a fixture copied into a test's own folder, for a test that builds a program from it, so the build reads none
// of the repository's directories (#zexes7a).
package typescript_fixtures

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// Roots are the directories, relative to the repository's root and slash-separated, that hold every TypeScript
// fixture in the repository, adamic/, the port's TypeScript, and schema/, the generated declaration, and the settings
// files written as TypeScript, each named alone as a root of one file, since the directory holding one holds Go and
// goldens that are no fixture.
var Roots = []string{
	"adamic",
	"internal/typescript_language/ecmascript/canonical_function_hash/testdata",
	"internal/typescript_language/ecmascript/high_level_intermediate_representation/testdata",
	"internal/typescript_language/registry/testdata/typescript-eslint-corpus",
	"internal/typescript_language/rules/adamic/testdata",
	"internal/typescript_language/rules/nexus/testdata",
	"internal/typescript_language/rules/react/conformance/testdata",
	"internal/typescript_language/rules/tailwind/collapse/testdata",
	"internal/typescript_language/rename/testdata",
	"internal/text_rules/conformance/testdata",
	"internal/typescript_language/unused_exports/testdata",
	// The declaration a project's Cohere.ts satisfies, generated from the settings loader's types
	// (internal/settings/schema), which the format check reads as any TypeScript file at cohere's root.
	"schema",
	// Settings files, Cohere.ts, which cohere formats as any TypeScript file (#znqn563).
	"Cohere.ts",
	"internal/go_language/testdata/configured/Cohere.ts",
	"internal/go_language/testdata/generated-rules-withheld/Cohere.ts",
	"internal/go_language/testdata/ignore-patterns/Cohere.ts",
	"internal/go_language/testdata/ignore-patterns-package/Cohere.ts",
	"internal/go_language/testdata/option-unknown/Cohere.ts",
	"internal/go_language/testdata/options/Cohere.ts",
	"internal/go_language/testdata/placed-packages/Cohere.ts",
	"internal/settings/testdata/project/Cohere.ts",
}

// Under is every file under root, or root itself where it is a file, whose extension, lowercased, is one of
// extensions, outside dependency, build and cache directories and the compiler's checkout at typescript_submodule.Path
// below root, never following a symbolic link. It reads whatever root holds, so a test that calls it on the
// repository's root is keyed on every file there.
func Under(root string, extensions ...string) []string {
	wanted := map[string]bool{}
	for _, extension := range extensions {
		wanted[extension] = true
	}
	skipped := map[string]bool{
		"node_modules": true,
		".git":         true,
		".cache":       true,
		".next":        true,
		"dist":         true,
	}
	compiler := filepath.Join(root, filepath.FromSlash(typescript_submodule.Path))
	var files []string
	// Ignored: the walk skips every path it cannot read and returns only nil or SkipDir, so WalkDir has no error
	// left to report. A root that is missing holds no files, which a caller's count of what it found catches.
	filepath.WalkDir(root, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return nil
		}
		if entry.IsDir() {
			if path != root && (skipped[entry.Name()] || path == compiler) {
				return filepath.SkipDir
			}
			return nil
		}
		if wanted[strings.ToLower(filepath.Ext(path))] && entry.Type()&fs.ModeSymlink == 0 {
			files = append(files, path)
		}
		return nil
	})
	return files
}

// Copy copies directory, a fixture's folder relative to the test's package, the way a test names its testdata, into a
// folder of the test's own, and returns the copy's absolute path for a program to be built from.
//
// A program built inside the repository reads the repository's parents: the compiler resolves each source file's
// real path, which looks at every directory above it, the module's root among them, and the package scope lookup
// asks for a package.json in each. Go's test cache keys a directory it saw looked at on its size and modification
// time, so a new file at the module's root reran every package that built a fixture in place (#zexes7a). Go rechecks
// nothing outside the module, so a program built from the copy is keyed on the fixture's own files alone.
//
// The fixture is read by its relative name, never resolved to an absolute path, since resolving one looks at every
// directory above it too.
func Copy(test testing.TB, directory string) string {
	test.Helper()
	if filepath.IsAbs(directory) {
		test.Fatalf("typescript_fixtures.Copy takes a fixture relative to the package, and %s is absolute", directory)
	}
	destination := filepath.Join(test.TempDir(), filepath.Base(directory))
	if copyError := os.CopyFS(destination, os.DirFS(directory)); copyError != nil {
		test.Fatalf("copying the fixture %s: %v", directory, copyError)
	}
	return destination
}
