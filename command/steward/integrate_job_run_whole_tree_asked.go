package main

// wholeTreeAskedRun is a keyed whole tree reader's run that the integrate job takes out of its own tests on the
// runner's verb road and asks root's run of steward whole-tree to judge (takenForAsk): the reader's directory, the
// import path the tests' listing holds it at, and whether it is the -race run of one of its race tokens.
type wholeTreeAskedRun struct {
	directory  string
	importPath string
	race       bool
}
