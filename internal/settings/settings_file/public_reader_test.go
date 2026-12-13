package settings_file

import (
	"os"
	"path"
	"testing"

	"github.com/system-inc/cohere/internal/testing/repository"
	"github.com/system-inc/cohere/internal/testing/typescript_fixtures"
	"github.com/system-inc/cohere/settings_file_reader"
)

// The public reader another program checks a project's settings with gives the loader's own answer on every Cohere.ts
// in the repository (#9hmtr5n), so a program pinning cohere reads its settings as cohere does. The settings files are
// the ones typescript_fixtures.Roots names by file, every Cohere.ts the repository holds, which guard's
// TestEveryCohereTypeScriptIsNamedInRoots holds.
func TestThePublicReaderReadsEveryCohereTypeScriptAsTheLoaderDoes(test *testing.T) {
	test.Parallel()
	var compared int
	for _, root := range typescript_fixtures.Roots {
		if path.Base(root) != FileName {
			continue
		}
		file := repository.Path(test, root)
		loaders, loaderError := Read(file)
		if loaderError != nil {
			test.Fatalf("the loader refused %s: %v", root, loaderError)
		}
		contents, readFileError := os.ReadFile(file)
		if readFileError != nil {
			test.Fatal(readFileError)
		}
		publics, publicError := settings_file_reader.Read(contents, file)
		if publicError != nil {
			test.Fatalf("the public reader refused %s: %v", root, publicError)
		}
		if string(publics) != string(loaders) {
			test.Errorf("%s: the public reader gives %s, the loader %s", root, publics, loaders)
		}
		compared++
	}
	if compared == 0 {
		test.Fatal("typescript_fixtures names no Cohere.ts, so nothing was compared")
	}
}
