package generated_project

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// WriteRepository makes folder a git repository holding commits, installed packages included. The same commits give the
// same commit ids on every machine, since each names one author and a time counted from the first.
func WriteRepository(folder string, commits []Commit) error {
	if initError := runGit(folder, 0, "init", "--quiet", "--initial-branch=main", folder); initError != nil {
		return initError
	}
	for number, commit := range commits {
		if writeError := Write(folder, commit.Files); writeError != nil {
			return writeError
		}
		for _, path := range commit.Removed {
			if removeError := os.Remove(filepath.Join(folder, filepath.FromSlash(path))); removeError != nil {
				return removeError
			}
		}
		for _, arguments := range [][]string{
			{"-C", folder, "add", "--all", "--force"},
			{"-C", folder, "commit", "--quiet", "--message", commit.Message},
		} {
			if gitError := runGit(folder, number, arguments...); gitError != nil {
				return gitError
			}
		}
	}
	return nil
}

// runGit runs git with none of the machine's settings or of a calling hook's variables, as the author every commit has,
// at a time number minutes after the first commit's. It starts no upkeep of its own, which would go on writing to the
// repository after the commit that started it.
func runGit(folder string, number int, arguments ...string) error {
	command := exec.Command("git", append([]string{"-c", "gc.auto=0", "-c", "maintenance.auto=false"}, arguments...)...)
	date := fmt.Sprintf("2026-01-01T%02d:%02d:00Z", number/60%24, number%60)
	command.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + folder, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_AUTHOR_NAME=generated", "GIT_AUTHOR_EMAIL=generated@example.invalid",
		"GIT_COMMITTER_NAME=generated", "GIT_COMMITTER_EMAIL=generated@example.invalid",
		"GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date}
	if output, runError := command.CombinedOutput(); runError != nil {
		return fmt.Errorf("git %s: %w: %s", strings.Join(arguments, " "), runError, strings.TrimSpace(string(output)))
	}
	return nil
}
