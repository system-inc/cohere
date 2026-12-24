package rule

import (
	"sync"

	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// testsRoutesMemo holds the last program's set, so every rule and worker asking in one run reads the one set built from
// its file list, and the next run's program builds its own.
type testsRoutesMemo struct {
	mutex   sync.Mutex
	program ProgramIdentity
	routes  source_name.TestsRoutes
}

// of is program's set, which build makes for the first to ask. A build that panics keeps nothing, so the next to ask
// builds again rather than being told the program has no such folder.
func (memo *testsRoutesMemo) of(
	program ProgramIdentity,
	build func() source_name.TestsRoutes,
) source_name.TestsRoutes {
	memo.mutex.Lock()
	defer memo.mutex.Unlock()
	if memo.program == program {
		return memo.routes
	}
	routes := build()
	memo.program = program
	memo.routes = routes
	return routes
}
