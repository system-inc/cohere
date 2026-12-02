// Package differences holds the cases where the port and the original could plausibly disagree, and records no
// difference, since there is none: both read the same intermediate representation, and each question the port asks
// in place of the original's, of the standard library's version, the package and the file, is a port proven beside
// the one it replaces. They could disagree where those answers are least plain: a file tagged older or newer than its
// module, a package initializer, a generic function, and a literal in a test file whose enclosing function is not. It
// is a module at Go 1.22, since from Go 1.23 the check finds nothing, so a fixture at a newer version would compare two
// silences.
package differences

import "time"

// Found by both: a user's init function has a position, and returns.
func init() {
	<-time.Tick(time.Second)
}

// Found by both: a generic function that returns, judged once, as written.
func generic[Value any](value Value) Value {
	<-time.Tick(time.Second)
	return value
}

// Found by both: a package variable's initializer calls a literal that returns.
var first = func() time.Time {
	return <-time.Tick(time.Second)
}()
