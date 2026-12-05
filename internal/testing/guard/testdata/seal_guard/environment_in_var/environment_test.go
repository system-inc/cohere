package planted

import "os"

// fixtureEnvironment copies the process's environment at the package's init, before TestMain seals it: the
// environment rule refuses it.
var fixtureEnvironment = os.Environ()
