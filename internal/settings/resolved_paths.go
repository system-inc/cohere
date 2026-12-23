package settings

import "sync"

// resolvedPaths is a configuration's resolutions by path. The findings key, the walk, the types phase and the report
// each ask about every file of a run, and resolving one matches it against every ignore and override of each repository
// that holds it, so a run asked one core the same question of every file three times (#t6fjv4v).
//
// Nothing a resolution depends on changes once a configuration is loaded, but for the nested repositories attached to
// it, which drop what is kept here (Configuration.AttachNested).
type resolvedPaths struct {
	mutex  sync.RWMutex
	byPath map[string]Resolved
}

func newResolvedPaths() *resolvedPaths {
	return &resolvedPaths{byPath: map[string]Resolved{}}
}

// of is the resolution kept for path, and whether one is.
func (paths *resolvedPaths) of(path string) (Resolved, bool) {
	paths.mutex.RLock()
	defer paths.mutex.RUnlock()
	resolved, asked := paths.byPath[path]
	return resolved, asked
}

// keep records path's resolution. Two goroutines that resolve one path at once keep the same answer.
func (paths *resolvedPaths) keep(path string, resolved Resolved) {
	paths.mutex.Lock()
	defer paths.mutex.Unlock()
	paths.byPath[path] = resolved
}
