// Package typescript_fixtures is every TypeScript fixture this repository holds, read by the directories that
// hold them, for a test whose corpus is our TypeScript: the format proofs that the fix pass's guard's tree is
// the tree the formatter would parse (#dk2502g). Those proofs only read a file, parse it and compare two
// results, never writing it, so the corpus takes adamic/ whole too: cohere's port into Adamic, whose sources
// and gaps/ inputs add hundreds of TypeScript files written in another hand. Cohere.ts keeps the formatter
// from rewriting the gaps/ inputs, whose bytes are what they record; reading them changes nothing.
//
// Those proofs once walked the whole module for .ts files, so Go's test cache keyed them on every directory in
// it, and their packages reran on every landing for a change to any file (#0zdyk51). Reading the fixture
// directories by name keys them on exactly the files they judge. guard's
// TestEveryTypeScriptFixtureIsUnderANamedRoot walks the module, as a whole-tree check does, so a fixture placed
// anywhere else fails there by name rather than leaving the corpus without it.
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

	"github.com/system-inc/cohere/internal/testing/repository"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// Roots are the directories, relative to the repository's root and slash-separated, that hold every TypeScript
// fixture in the repository, adamic/, the port's TypeScript, and schema/, the generated declaration, and the settings
// files written as TypeScript, each named alone as a root of one file: the directory holding one holds Go and goldens
// too, and naming it would key the proofs on every file there.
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

// Files is every file under Roots whose extension, lowercased, is one of extensions. A root that is missing
// fails the test, since a corpus that lost a root would still compare and pass on the rest.
func Files(test testing.TB, extensions ...string) []string {
	test.Helper()
	var files []string
	for _, root := range Roots {
		files = append(files, Under(repository.Path(test, root), extensions...)...)
	}
	return files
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
	// left to report. A root that is missing holds no files, which Files catches before it gets here.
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
