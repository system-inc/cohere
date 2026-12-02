package build

// BuildLineExtensions are the extensions of every file other than Go whose leading `//go:build` lines go/build reads
// to decide whether a build holds it: each that fileListForExt names, in its order, but `.syso`, which matchFile lists
// by its name alone and never opens, being binary. An edit to the build line of a file of any of these kinds moves
// what go/build reads of its directory, so a reader keyed by what go/build reads holds each such file by its bytes.
// A test beside this file holds the list to fileListForExt's switch.
var BuildLineExtensions = []string{".c", ".cc", ".cpp", ".cxx", ".m", ".h", ".hh", ".hpp", ".hxx", ".f", ".F",
	".for", ".f90", ".s", ".S", ".sx", ".swig", ".swigcxx"}
