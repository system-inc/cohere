package driver

import "strings"

// typeHold is why some rules' fixes in a file were held.
type typeHold struct {
	// leaves is the new error they leave, and more how many went with it.
	leaves string
	more   int
	// in is the file the error is in, when it is another one than the fixed file.
	in string
	// with is the other files whose fixes it takes as well: neither these fixes nor those leave the error alone.
	with []string
	// together is whether several files' fixes were held for the one error, since no one file's could be shown to be
	// the cause.
	together bool
	// rules is the rules whose fixes in the file were held for it, in the order they landed.
	rules []string
}

// reason is what a finding says of its held repair. It names the rules when there are several, since it took each, or,
// where no trial could say, since it could be any.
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
	case len(hold.with) > 0:
		return "the rewrite and the fixes in " + strings.Join(hold.with, ", ") + " together leave " + leaves
	case len(hold.rules) > 1:
		return "this file's fixes (" + strings.Join(hold.rules, ", ") + ") together leave " + leaves
	}
	return "the rewrite leaves " + leaves
}
