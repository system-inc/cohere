package guard

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/repository"
	"github.com/system-inc/cohere/internal/testing/typescript_fixtures"
)

// typeScriptExtensions are the kinds of file TestEveryTypeScriptFixtureIsUnderANamedRoot holds under a named root.
var typeScriptExtensions = []string{".ts", ".tsx", ".mts", ".cts"}

// typescript_fixtures.Roots is a map of every place the repository holds TypeScript: the public settings reader's
// test compares each Cohere.ts it names by file, and the format proofs need no map, since they walk from cohere's
// root (estree's and native's tree tests, #01vve6z). This holds the map whole: it walks the whole module, as the
// other checks here do, and every TypeScript file must be under a named root, so a TypeScript file added anywhere
// else fails here by name.
func TestEveryTypeScriptFixtureIsUnderANamedRoot(test *testing.T) {
	test.Parallel()
	root, rootError := repository.Root()
	if rootError != nil {
		test.Fatal(rootError)
	}
	named := make([]string, len(typescript_fixtures.Roots))
	for index, relative := range typescript_fixtures.Roots {
		named[index] = filepath.Join(root, filepath.FromSlash(relative))
	}
	files := typescript_fixtures.Under(root, typeScriptExtensions...)
	if len(files) < 50 {
		test.Fatalf("the module holds %d TypeScript files, too few for this walk to have read it", len(files))
	}
	for _, file := range files {
		covered := false
		for _, prefix := range named {
			// A root names a directory, or a single file.
			if file == prefix || strings.HasPrefix(file, prefix+string(filepath.Separator)) {
				covered = true
				break
			}
		}
		if !covered {
			relative, relativePathError := filepath.Rel(root, file)
			if relativePathError != nil {
				relative = file
			}
			test.Errorf(
				"%s is a TypeScript file under no root typescript_fixtures.Roots names: add the testdata "+
					"directory that holds it to Roots, or the file alone if it is a Cohere.ts, which the public "+
					"settings reader's test compares only when Roots names it by file",
				filepath.ToSlash(relative),
			)
		}
	}
}
