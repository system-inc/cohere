// Package library_entry holds the test that the public cohere package, the one a program embeds to run cohere in
// its own process, does what the binary does.
//
// It is a package of its own, and has no test at the module's root, because a test of the root package runs with the
// repository's root as its directory: the whole-tree list check would refuse it as an unlisted walker, and Go's test
// cache would rerun a test that builds the binary on every edit at the root.
package library_entry
