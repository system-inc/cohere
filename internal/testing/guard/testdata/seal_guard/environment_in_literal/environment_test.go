package planted

import "os"

// fixtureEnvironment is built at init but copies the environment only when a test calls it, once TestMain has sealed
// the process: the environment rule passes it.
var fixtureEnvironment = func() []string {
	return os.Environ()
}
