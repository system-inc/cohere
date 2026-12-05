package planted

import "os"

// fixtureEnvironment is the process's environment, copied by init, before TestMain seals the process: the
// environment rule refuses it.
var fixtureEnvironment []string

func init() {
	fixtureEnvironment = os.Environ()
}
