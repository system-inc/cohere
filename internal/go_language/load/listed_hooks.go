package load

import "sync"

// listedHooks are, by workspace, what a test calls as each listing of packages there is made, by either lister, before
// anything more is read. Empty but in a test, as commandWatches are.
type listedHooks struct {
	lock        sync.Mutex
	byWorkspace map[string]func()
}

// packagesListedHooks are the run's listedHooks.
var packagesListedHooks = listedHooks{byWorkspace: map[string]func(){}}

// onPackagesListed calls hook as each listing of packages in workspace, absolute, is made, until stop is called, for a
// test that saves a file at the moment a listing can no longer see it (#ybe1md5).
func onPackagesListed(workspace string, hook func()) (stop func()) {
	packagesListedHooks.lock.Lock()
	defer packagesListedHooks.lock.Unlock()
	packagesListedHooks.byWorkspace[workspace] = hook
	return func() {
		packagesListedHooks.lock.Lock()
		defer packagesListedHooks.lock.Unlock()
		delete(packagesListedHooks.byWorkspace, workspace)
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
