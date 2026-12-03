package front_door

import "fmt"

// ignoredGoModule is a Go module discovery skipped, every Go file of it left out by its ignorePatterns: its directory,
// relative to the discovery root and slash separated, and how many Go files it holds.
type ignoredGoModule struct {
	Directory string `json:"directory"`
	Files     int    `json:"files"`
}

// line is the module as every human view says it, on a line of its own: never a gap, since the project declared its
// Go not its own, and never left to `--verbose`, since a project discovery found and does not run is one a reader
// expects named (#en9z6vh).
func (module ignoredGoModule) line() string {
	return fmt.Sprintf("%s not checked: excluded by ignorePatterns, every Go file (%s)", module.Directory,
		counted(module.Files, "file", "files"))
}
