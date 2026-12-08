// Package fixture_copy gives a test a copy of a fixture folder outside the repository, made once per process, so that
// loading the fixture keeps Go's test cache from rechecking the repository's root.
//
// Go's test cache replays a package's result while every path its tests logged reads as it did. It rechecks only the
// paths inside the module's root, or Go's own roots: `computeTestInputsID` in cmd/go/internal/test/test.go, lines 2051
// to 2061 in Go 1.27.4, skips the rest (`Do not recheck files outside the module, GOPATH, or GOROOT root`).
// build_inputs.OutsideModule rests on the same claim. cohere-go's in-process lister resolves a fixture's links through
// go/build's `hasSubdir` fallback (internal/go_language/load/shared_reads.go, filepath.EvalSymlinks), which stats
// every parent of the fixture, the repository's root among them. A fixture loaded where it sits in the repository
// therefore made every new file at the root rerun every test that loads one. Loaded from a copy under the temporary
// folder, the walk stats only the temporary folder's parents, which the cache never rechecks.
//
// The copy keeps the source's layout and its every entry: the folder is copied whole under its own name, so relative
// paths inside it, a `replace => ./x` or `../x`, a go.work's `use`, a golden beside its file, all hold. A symbolic link
// with a relative target inside the folder stays a link with the same target, every file keeps its mode but for the
// write bits, empty folders stay, and files a `.gitignore` names are copied as any other. An entry a copy can't keep,
// a link whose target is absolute or leaves the folder, a device, a socket or a named pipe, fails the copy, named,
// rather than being skipped. So every link a copy holds points inside the copy, never into the tree a whole-tree
// reader's proof judges, which is why steward's link guard lets this package make links. Every read of the source goes
// through package os, which logs it, so the source's files stay the test's inputs and a fixture edited still reruns
// its tests.
//
// A copy is shared by every test in the process, so it is write-protected once made: a test that writes into it fails
// there rather than changing what the next test reads. A test that means to write a fixture, a golden under
// `-update`, writes the source, which SourceOf names. Every test package's TestMain calls Remove once its tests have
// run, as the guard in internal/testing/guard holds.
package fixture_copy

// processCopies is every copy this process made, under one temporary folder of the process's own.
var processCopies = &copies{}

// Of is an absolute copy of the folder source, made on the first call for source and returned again on every later
// one, with the error the first call met, if any.
func Of(source string) (string, error) {
	return processCopies.of(source)
}

// Remove removes every copy this process made, giving each its write bits back first, so that a later Of makes a
// fresh one. The folder the copies go under is made by the first Of, so removing when no copy was made makes, stats and
// reads nothing, which every test package's TestMain, calling it whether its tests copy or not, counts on.
func Remove() error {
	return processCopies.remove()
}

// SourceOf is the path in a source folder that path, inside a copy this process made, stands for, and false when path
// is inside none of them.
func SourceOf(path string) (string, bool) {
	return processCopies.sourceOf(path)
}
