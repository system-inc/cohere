// Package load_analyzed exists only for its tests, which hand a load to an analyzer through the checker: what each
// load gives the analyzers, a module, a language version, a cgo translation or a dependency's withheld declarations,
// is held to what an analyzer reads of it. They live apart from load so that load's test binary links nothing of the
// checker's closure, and load, whose tests the integrate job keys by its test binary among what it reads, reruns only
// when what load reads moves, never on an edit to the checker, the intermediate representation or a rule (#w6qcnfz).
// The fixtures they share with load's own tests have their one home in load_testing.
package load_analyzed
