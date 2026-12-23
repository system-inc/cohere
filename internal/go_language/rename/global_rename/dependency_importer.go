package global_rename

import (
	"errors"
	"go/types"

	"golang.org/x/tools/go/packages"
)

// dependencyImporter gives a dependency being type-checked what it imports, by the path its source writes, which a
// vendored import's package may not have.
type dependencyImporter struct {
	lookups  *methodLookups
	importer *packages.Package
}

// Import is the declarations of the package path names.
func (importer dependencyImporter) Import(path string) (*types.Package, error) {
	imported := importer.importer.Imports[path]
	if imported == nil {
		return nil, errors.New("no package for " + path)
	}
	return importer.lookups.declarationsOf(imported)
}
