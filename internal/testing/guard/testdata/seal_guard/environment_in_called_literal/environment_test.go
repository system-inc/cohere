package planted

import "os"

// fixtureEnvironment is a function literal called as it's built, so its copy is made at the package's init, before
// TestMain seals the process: the environment rule refuses it.
var fixtureEnvironment = func() []string {
	return os.Environ()
}()
