package load

import "sync"

// listedHooks are, by workspace, what a test calls at one moment of each listing of packages there, by either lister.
// Empty but in a test, as commandWatches are.
type listedHooks struct {
	lock        sync.Mutex
	byWorkspace map[string]func()
}

// packagesListedHooks are called as each listing is made, and packagesReadAheadHooks as what one is kept under has been
// read and nothing is listed yet (readAhead).
var (
	packagesListedHooks    = listedHooks{byWorkspace: map[string]func(){}}
	packagesReadAheadHooks = listedHooks{byWorkspace: map[string]func(){}}
)

// on calls hook at the hooks' moment of each listing in workspace, absolute, until stop is called, for a test that
// saves a file there (#ybe1md5).
func (hooks *listedHooks) on(workspace string, hook func()) (stop func()) {
	hooks.lock.Lock()
	defer hooks.lock.Unlock()
	hooks.byWorkspace[workspace] = hook
	return func() {
		hooks.lock.Lock()
		defer hooks.lock.Unlock()
		delete(hooks.byWorkspace, workspace)
	}
}

// called calls the hook of workspace, if a test set one.
func (hooks *listedHooks) called(workspace string) {
	hooks.lock.Lock()
	hook := hooks.byWorkspace[workspace]
	hooks.lock.Unlock()
	if hook != nil {
		hook()
	}
}
