package planted

import "os"

// childRole is the role a child process of the tests was started in, read at init: one named variable, which carries
// no Go configuration, so the environment rule passes it.
var childRole string

func init() {
	childRole = os.Getenv("PLANTED_CHILD_ROLE")
}
