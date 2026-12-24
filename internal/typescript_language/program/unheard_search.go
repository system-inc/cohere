package program

import (
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// unheardSearch is the files a walk needs told (unheardFiles.within), found once whoever asks first. The zero search
// has none.
type unheardSearch struct {
	files  *unheardFiles
	walked []*ast.SourceFile
	once   sync.Once
	// within and reachError are its answer, read once find has returned. A search that failed fails the walk.
	within     []int
	reachError error
}

// find makes the search, or waits for whoever is making it.
func (search *unheardSearch) find() {
	search.once.Do(func() {
		if search.files != nil {
			search.within, search.reachError = search.files.within(search.walked)
		}
	})
}
