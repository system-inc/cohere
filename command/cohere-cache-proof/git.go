package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// shortCommitLength is how many characters of a commit the command prints.
const shortCommitLength = 12

// shortCommit is commit as the command prints it.
func shortCommit(commit string) string {
	return commit[:min(len(commit), shortCommitLength)]
}

// withoutGitVariables is environment without git's own variables. Git sets `GIT_DIR` and its kin for a hook, and under
// them a git started in the walk's own copy works on the repository the hook is for.
func withoutGitVariables(environment []string) []string {
	return slices.DeleteFunc(slices.Clone(environment), func(variable string) bool {
		return strings.HasPrefix(variable, "GIT_")
	})
}

// gitOutput runs git in directory and returns what it printed, trimmed, carrying git's stderr into the error. The git
// is kept from the machine's configuration, whose hooks and filters are no part of the repository being laid.
func gitOutput(directory string, arguments ...string) (string, error) {
	command := exec.Command("git", append([]string{"-C", directory}, arguments...)...)
	command.Env = append(withoutGitVariables(os.Environ()), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0", "GIT_LFS_SKIP_SMUDGE=1")
	var standardError bytes.Buffer
	command.Stderr = &standardError
	output, runError := command.Output()
	if runError != nil {
		return "", fmt.Errorf("git %s in %s: %w: %s", strings.Join(arguments, " "), directory, runError,
			strings.TrimSpace(standardError.String()))
	}
	return strings.TrimSpace(string(output)), nil
}
