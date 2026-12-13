package build_inputs

// Platform is a target a build is made for other than the host's: its operating system and architecture as go names
// them, `linux` and `amd64`, and whether cgo is on.
type Platform struct {
	OperatingSystem string
	Architecture    string
	CgoEnabled      bool
}

// Environment is the variables that set a go command's build to platform, each `<name>=<value>`.
func (platform Platform) Environment() []string {
	cgo := "0"
	if platform.CgoEnabled {
		cgo = "1"
	}
	return []string{"GOOS=" + platform.OperatingSystem, "GOARCH=" + platform.Architecture, "CGO_ENABLED=" + cgo}
}
