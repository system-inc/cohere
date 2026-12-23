package driver

import "strings"

// typeHold is why a file's fixes were held.
type typeHold struct {
	// leaves is the first new error, and more how many beside it.
	leaves string
	more   int
	// in is the file the error is in, when it is another one than the fixed file.
	in string
	// together is whether several files' fixes were held for the one error, since no one file's could be shown to be
	// the cause.
	together bool
	// rules is the rules whose fixes the file held, in the order they landed.
	rules []string
}

// reason is what a finding says of its held repair. A file several rules fixed names them all, since which one wrote
// the error isn't known: an error often sits on code no fix wrote.
func (hold typeHold) reason() string {
	leaves := strings.TrimSuffix(hold.leaves, ".")
	if hold.more > 0 {
		leaves += " and " + counted(hold.more, "more type error", "more type errors")
	}
	if hold.in != "" {
		leaves += ", in " + hold.in
	}
	switch {
	case hold.together:
		return "this run's fixes together leave " + leaves
	case len(hold.rules) > 1:
		return "this file's fixes (" + strings.Join(hold.rules, ", ") + ") together leave " + leaves
	}
	return "the rewrite leaves " + leaves
}
