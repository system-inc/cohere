package load_testing

import (
	"embed"
	"os"
	"testing"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/txtar"
)

// archives are the language version tests' fixtures, embedded so each test binary that reads one holds it through
// its own build and nothing reads above its package's directory: no_module.txtar, a `GOPATH` tree and a module that
// reaches the standard library, and no_go_line.txtar, a go.work whose module's go.mod has no go line.
//
//go:embed no_module.txtar no_go_line.txtar
var archives embed.FS

// ExtractedArchive is the embedded txtar archive name extracted into a temporary directory of test's own, which it
// returns.
func ExtractedArchive(test *testing.T, name string) string {
	test.Helper()
	contents, readError := archives.ReadFile(name)
	if readError != nil {
		test.Fatal(readError)
	}
	files, filesError := txtar.FS(txtar.Parse(contents))
	if filesError != nil {
		test.Fatal(filesError)
	}
	directory := test.TempDir()
	if copyError := os.CopyFS(directory, files); copyError != nil {
		test.Fatal(copyError)
	}
	return directory
}

// RequireFileVersions fails test unless every file of loaded's syntax is recorded at want.
func RequireFileVersions(test *testing.T, loaded *packages.Package, want string) {
	test.Helper()
	if len(loaded.Syntax) == 0 {
		test.Fatalf("%s has no syntax to read the versions of", loaded.ID)
	}
	for _, file := range loaded.Syntax {
		if found := loaded.TypesInfo.FileVersions[file]; found != want {
			test.Errorf("want %s's %s at %q, got %q", loaded.ID, loaded.Fset.File(file.Pos()).Name(), want, found)
		}
	}
}
