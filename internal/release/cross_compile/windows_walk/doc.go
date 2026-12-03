// Package windows_walk proves that windows_tests judges every package `go list ./...` names for Windows: the
// directories it keys (windows_tests.PackageDirectories) are a superset of go list's, on the real tree and on a
// fixture of every kind of directory go's walk leaves out (#hrk1t4h). A package go list names that the walk misses
// would never be type-checked, a green that lies, so this is the check that keeps it honest.
//
// It lives apart from windows_tests because Go's test cache keys a package's result on what its tests read. This one
// reads directory listings, go.work and go.mod in process, and runs go list in a child the cache can't see, so it
// reruns only when an entry is added, removed or renamed, or a module file changes, and stays cached across the edits
// to a file's contents that rerun windows_tests. That is sound because whether a directory is in the superset turns
// only on its entries: go list names a package only in a directory holding a Go file, and a file's contents can only
// leave a directory out of go list's answer, never add one.
package windows_walk
