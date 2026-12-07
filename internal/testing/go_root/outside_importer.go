package go_root

import (
	"go/importer"
	"go/types"
	"testing"
)

// Importer is go/importer's default importer, which reads each standard-library package's export data through
// go/build, here looking every path up from a temporary directory of test's, whatever directory the checker names.
// It serves standard-library imports only: since it looks every path up from a temporary folder, a module or
// vendored import would resolve differently through it than from the importing file's own directory.
//
// go/build resolves the directory it looks a path up from through each of its parents. go/importer looks from the
// importing file's directory, which is the working directory for a bare name like input.go, and from the working
// directory too for an Import that names none. A test runs in its package's directory, so each parent up to the
// repository's root would be stat'd into its test log, and go test would rerun the test whenever the root changed,
// as it does when a new folder appears there. A temporary directory is outside the module, and go never checks a
// path outside the module again.
//
// go/build finds the standard library through its `GOROOT`, which a test binary built with `-trimpath` holds only
// once its TestMain sets it from Find.
func Importer(test testing.TB) types.ImporterFrom {
	test.Helper()
	compilerImporter, isFrom := importer.Default().(types.ImporterFrom)
	if !isFrom {
		test.Fatal("go/importer's default importer imports from no directory")
	}
	return outsideImporter{importer: compilerImporter, directory: test.TempDir()}
}

// outsideImporter looks every path up from directory, a temporary one outside the module.
type outsideImporter struct {
	importer  types.ImporterFrom
	directory string
}

// Import is the package at path, looked up from the temporary directory.
func (outside outsideImporter) Import(path string) (*types.Package, error) {
	return outside.importer.ImportFrom(path, outside.directory, 0)
}

// ImportFrom is the package at path, looked up from the temporary directory in place of the importing file's.
func (outside outsideImporter) ImportFrom(path string, _ string, mode types.ImportMode) (*types.Package, error) {
	return outside.importer.ImportFrom(path, outside.directory, mode)
}
