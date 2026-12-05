package planted

// fixtureEnvironment is the helper's copy, made at the package's init, before TestMain seals the process, through a
// function of the package's own two calls deep: the environment rule refuses it.
var fixtureEnvironment = fixtureBuild()

// fixtureBuild is the environment a fixture builds under.
func fixtureBuild() []string {
	return buildEnvironment()
}
