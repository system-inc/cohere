package main

import (
	"os"
	"os/exec"
	"path/filepath"
)

// loomStandInVariable names a command run in place of ahra for a test, called with ahra's own arguments: the
// measurement's push (`loom push --feed <sha> ...`) and gap (`loom gap --box Shackler ...`), as `cohere-dev measure`
// runs them (performance.go). Unset, the house's ahra runs.
const loomStandInVariable = "COHERE_DEV_LOOM"

// loomCommand is ahra run with arguments: the stand-in loomStandInVariable names, in the worktree, or the house's ahra
// from its own checkout.
func loomCommand(worktree string, arguments ...string) (*exec.Cmd, error) {
	if standIn := os.Getenv(loomStandInVariable); standIn != "" {
		command := exec.Command(standIn, arguments...)
		command.Dir = worktree
		return command, nil
	}
	home, homeError := poolHome()
	if homeError != nil {
		return nil, homeError
	}
	ahraDirectory := filepath.Join(home, "Projects", "ahra")
	command := exec.Command(filepath.Join(ahraDirectory, "node_modules", ".bin", "ahra"), arguments...)
	command.Dir = ahraDirectory
	return command, nil
}

// loomCombined runs ahra with arguments, as loomCommand makes it, and returns everything it printed.
func loomCombined(worktree string, arguments ...string) ([]byte, error) {
	command, loomError := loomCommand(worktree, arguments...)
	if loomError != nil {
		return nil, loomError
	}
	return command.CombinedOutput()
}
