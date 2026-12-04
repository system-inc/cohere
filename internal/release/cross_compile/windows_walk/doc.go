// Package windows_walk proves that windows_tests judges every package `go list ./...` names for Windows: the
// directories it keys (windows_tests.PackageDirectories) are a superset of go list's, on the real tree and on a
// fixture of every kind of directory go's walk leaves out (#hrk1t4h). A package go list names that the walk misses
// would never be type-checked, a green that lies, so this is the check that keeps it honest.
//
// It lives apart from windows_tests so each package's tests run only when what they read moves: this one records what
// its go list reads (build_inputs.Record), as every test that starts a go command does, so Go's test cache reruns it
// when a Go file or a module file of the tree changes, or a directory gains or loses an entry.
package windows_walk
