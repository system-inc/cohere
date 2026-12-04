// Package windows_tests holds one check, that every package of the module type-checks for Windows with its
// tests, and the check reads every package of the module to prove it, on purpose: a test anywhere that
// cannot build for Windows is what it looks for. It lives apart from cross_compile because Go's test cache
// keys a package's result on every file and directory its tests read: here, only this package reruns when
// any package's Go files change, and cross_compile, which reads only the program it judges, stays cached
// (#0zdyk51). Handed a verdict store it judges per package: each package directory go's walk reaches is keyed by
// everything in it and in every workspace directory it imports (PackageKeys), and the store replays the pass of each
// package whose key hasn't moved, so a change type-checks again only the packages it reaches (#hrk1t4h). The walk
// holds every package go list names for Windows, which its superset tests prove on the tree and on a fixture. Without
// a store it type-checks `./...` whole and opens no directory of the module itself, since the integrate job hands a
// store only to a whole-tree reader steward's list names, and refuses an unnamed test package that opens the
// repository's root. Its known-dirty control,
// TestTypeCheckOfTestsCatchesAUnixOnlyTestHelper, reads only a fixture, so it stays in cross_compile beside
// cross_compile.TypeCheck.
package windows_tests
