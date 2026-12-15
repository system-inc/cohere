package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// commandLineToolsGit is where the Command Line Tools keep the real git on a Mac, and shimGit macOS's /usr/bin/git,
// which runs xcrun to find the developer tools and caches its answer under the account's temporary directory, which a
// sandboxed job account can't write (Loom job J-0bgcqrx on Shackler, Nov 25, #5wj23dd).
const (
	commandLineToolsGit = "/Library/Developer/CommandLineTools/usr/bin/git"
	shimGit             = "/usr/bin/git"
)

// integrateJobGit is the git the integrate job runs: the one integrateJobGitVariable names, or the real one realGit
// finds here. Its directory goes on a path, so it is refused when it holds the path's separator.
func integrateJobGit() (string, error) {
	git := strings.TrimSpace(os.Getenv(integrateJobGitVariable))
	if git != "" && !filepath.IsAbs(git) {
		return "", fmt.Errorf("%s=%q is no git's whole path", integrateJobGitVariable, git)
	}
	if git == "" {
		found, realGitError := realGit(runtime.GOOS, "/", xcodeDeveloperDirectory, exec.LookPath)
		if realGitError != nil {
			return "", realGitError
		}
		git = found
	}
	if strings.ContainsRune(filepath.Dir(git), os.PathListSeparator) {
		return "", fmt.Errorf("the git at %s is in a directory whose name holds %q, so no path can name it", git,
			os.PathListSeparator)
	}
	return git, nil
}

// integrateJobGitFirst is integrateJobGit with its directory put first on this process's path, so every git the
// process starts, its own, its packages' and its children's, is that one, and the path is otherwise as it was.
func integrateJobGitFirst() (string, error) {
	git, gitError := integrateJobGit()
	if gitError != nil {
		return "", gitError
	}
	path := filepath.Dir(git) + string(os.PathListSeparator) + os.Getenv("PATH")
	if setError := os.Setenv("PATH", path); setError != nil {
		return "", fmt.Errorf("putting %s first on the integrate job's path: %w", filepath.Dir(git), setError)
	}
	return git, nil
}

// realGit is the real git on operatingSystem: on darwin the git in the developer directory developerDirectory names
// (`xcode-select -p`, the system's own answer), and when that names none or holds no real git, the Command Line
// Tools' (commandLineToolsGit), each under root, `/` but for a test, and never shimGit; anywhere else the git lookPath
// finds on the path. The developer directory's comes first because the tests' path starts with git's directory
// (integrateJobTestsPath): the Command Line Tools' holds their clang and cc too, which with `xcode-select -p` at Xcode
// find no SDK's headers, so on a Mac that has both, cgo failed to build (J-584etj0 on Sun2, #h95x8rs). A Mac with
// neither refuses, naming both, since the shim would run xcrun.
func realGit(
	operatingSystem string,
	root string,
	developerDirectory func() (string, error),
	lookPath func(string) (string, error),
) (string, error) {
	if operatingSystem != "darwin" {
		return lookPath("git")
	}
	shim := filepath.Join(root, shimGit)
	commandLineTools := filepath.Join(root, commandLineToolsGit)
	developer, developerError := developerDirectory()
	if developerError == nil {
		xcode := filepath.Join(root, developer, "usr", "bin", "git")
		if isRealGit(xcode, shim) {
			return xcode, nil
		}
		if isRealGit(commandLineTools, shim) {
			return commandLineTools, nil
		}
		return "", fmt.Errorf("no git of the developer tools is at %s or %s, so verify refuses rather than run %s, "+
			"whose xcrun can't write its cache in a job's sandbox", xcode, commandLineTools, shimGit)
	}
	if isRealGit(commandLineTools, shim) {
		return commandLineTools, nil
	}
	return "", fmt.Errorf("`xcode-select -p` named no developer directory (%w), and no git of the developer tools is "+
		"at %s, so verify refuses rather than run %s, whose xcrun can't write its cache in a job's sandbox",
		developerError, commandLineTools, shimGit)
}

// isRealGit says whether candidate is an executable file other than shim, either reached through a link.
func isRealGit(candidate string, shim string) bool {
	information, statError := os.Stat(candidate)
	if statError != nil || !information.Mode().IsRegular() || information.Mode().Perm()&0o111 == 0 {
		return false
	}
	resolved, resolveError := filepath.EvalSymlinks(candidate)
	if resolveError != nil {
		return false
	}
	// Ignored: a root with no shim resolves it to nothing, which no candidate that exists resolves to.
	shimResolved, _ := filepath.EvalSymlinks(shim)
	return resolved != shimResolved
}

// xcodeDeveloperDirectory is the developer directory `xcode-select -p` names, Xcode's or the Command Line Tools'. It
// is no xcrun shim, so it runs anywhere the integrate job does.
func xcodeDeveloperDirectory() (string, error) {
	output, outputError := exec.Command("xcode-select", "-p").Output()
	if outputError != nil {
		return "", outputError
	}
	developer := strings.TrimSpace(string(output))
	if !filepath.IsAbs(developer) {
		return "", fmt.Errorf("it said %q, no directory's whole path", developer)
	}
	return developer, nil
}
