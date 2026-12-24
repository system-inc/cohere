package global_rename

import (
	"fmt"
	"go/token"
	"go/types"

	"github.com/system-inc/cohere/internal/go_language/rename/workspace"
)

// readMethodLookups finds what can look a method up by its name in the workspace and in what it imports, once.
func (renaming *renaming) readMethodLookups() *methodLookups {
	if renaming.lookups != nil {
		return renaming.lookups
	}
	lookups := &methodLookups{
		renaming: renaming, fileSet: token.NewFileSet(), declared: map[string]*types.Package{},
		named: map[string]string{},
	}
	dependencies, listError := workspace.Dependencies(renaming.workspace)
	if listError != nil {
		lookups.any = fmt.Sprintf("something this workspace imports, which cohere could not list (%v), may look a "+
			"method up by its name", listError)
	} else {
		lookups.dependencies = dependencies
		lookups.find()
	}
	renaming.lookups = lookups
	return lookups
}
