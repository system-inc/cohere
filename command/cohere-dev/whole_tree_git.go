package main

import (
	"bufio"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// A whole tree reader that starts git (#tbhxvrw): project.ReadWorkspace at a go.work root lists the worktree's
// submodules with `git ls-files --stage -z` (project.GitlinksOf), so a test that reads a workspace starts git. Its key
// and its proof take in that one child the way they take in go (whole_tree_go.go): the build of the readers says the
// git its `PATH` finds (boxWholeTreeGitMarker), and the wrapper's `PATH` names a directory of the job's own holding one
// script, git, that runs that git with its system and user configuration sealed (wholeTreeGitScript). git's own
// directory never goes on a `PATH`: on a Mac it is the Command Line Tools' bin, cc, clang and python3 beside it. On a
// Mac the git a `PATH` finds is usually /usr/bin/git, xcrun's stand-in, which picks a real git by `DEVELOPER_DIR` or
// xcode-select, so there the key holds the real git xcrun names and the script runs it with that `DEVELOPER_DIR`.

// boxWholeTreeGitMarker opens each line a build of the whole tree readers says of the git its `PATH` finds: `path`
// followed by where `command -v git` found it, `version` by what that git's `--version` answers, `system` by `go env
// GOHOSTOS`, and on darwin `developer` by `xcode-select -p`, `xcrun` by `xcrun --find git`, the real git behind
// macOS's stand-in, and `xcrun-version` by that git's `--version` (wholeTreeGitBlock). A build whose `PATH` holds no
// git says no path.
const boxWholeTreeGitMarker = "cohere-dev-gate: whole tree git "

// wholeTreeGit is the git a reader's test starts, as the build of the readers found it: path, the real file its
// `PATH` names, or on darwin the one xcrun names when that is xcrun's stand-in; version, its `git --version`; and
// script, the one file of the directory the wrapper's `PATH` adds for it, which runs that path.
type wholeTreeGit struct {
	path    string
	version string
	script  string
}

// wholeTreeGitSealed is what the git script sets before it runs git: no system configuration and no user one, so the
// child reads the repository's own `.git` alone, which a laid tree that is its `HEAD` alone holds as the key names.
var wholeTreeGitSealed = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}

// readWholeTreeGit is the git the build of the readers said (boxWholeTreeGitMarker), its path resolved through every
// link, or why output says none: a build that says no path, no version or no system names no git a key could hold,
// and neither does a darwin build that says no developer directory. On darwin a git that resolves into standIns, the
// directory of macOS's xcrun stand-ins, is read as the real git xcrun named, and one that still resolves there is
// refused, since the git it runs is chosen past what the key holds.
func readWholeTreeGit(output []byte, standIns string) (*wholeTreeGit, error) {
	said, sayError := wholeTreeSaid(output, boxWholeTreeGitMarker)
	if sayError != nil {
		return nil, sayError
	}
	found, version := said["path"], said["version"]
	variables := slices.Clone(wholeTreeGitSealed)
	switch system := strings.TrimSpace(said["system"]); system {
	case "":
		return nil, fmt.Errorf("the build said no system of its git %s", found)
	case "darwin":
		developer := strings.TrimSpace(said["developer"])
		if developer == "" {
			return nil, fmt.Errorf("the build said no developer directory for its git %s", found)
		}
		if resolved, resolveError := filepath.EvalSymlinks(found); resolveError == nil &&
			filepath.Dir(resolved) == standIns {
			found, version = said["xcrun"], said["xcrun-version"]
		}
		// The stand-in's own choice, and that of any tool the real git runs, follows `DEVELOPER_DIR`, held at the
		// developer directory the build saw.
		variables = append(variables, "DEVELOPER_DIR="+developer)
	}
	resolved, resolveError := wholeTreeRealTool(found, standIns, said["system"])
	if resolveError != nil {
		return nil, fmt.Errorf("its git: %w", resolveError)
	}
	if strings.TrimSpace(version) == "" {
		return nil, fmt.Errorf("the build said no version of the git at %s", resolved)
	}
	script, scriptError := wholeTreeToolScript(resolved, variables)
	if scriptError != nil {
		return nil, scriptError
	}
	return &wholeTreeGit{path: resolved, version: strings.TrimSpace(version), script: script}, nil
}

// wholeTreeRealTool is found, a tool's path the build said, resolved through every link, or why it names no tool a key
// could hold: a path that isn't whole or doesn't resolve, or on system darwin one that resolves into standIns, the
// directory of macOS's xcrun stand-ins, which choose the real tool past what a key holds.
func wholeTreeRealTool(found string, standIns string, system string) (string, error) {
	if !filepath.IsAbs(found) {
		return "", fmt.Errorf("the build said no whole path, only %q", found)
	}
	resolved, resolveError := filepath.EvalSymlinks(found)
	if resolveError != nil {
		return "", fmt.Errorf("%s doesn't resolve: %w", found, resolveError)
	}
	if strings.TrimSpace(system) == "darwin" && filepath.Dir(resolved) == standIns {
		return "", fmt.Errorf("%s is xcrun's stand-in, not the tool it runs", resolved)
	}
	return resolved, nil
}

// wholeTreeToolScript is the one file a directory of the job's own holds for a tool a reader's test or its go child
// starts: a script, never a link, since a link would read wherever it points, that sets each of variables, a
// `NAME=value`, and runs the tool's real path with every argument it was handed. A path or a value holding a single
// quote is refused rather than quoted, so the script's bytes are the path's and the values'.
func wholeTreeToolScript(path string, variables []string) (string, error) {
	set := ""
	for _, variable := range variables {
		name, value, _ := strings.Cut(variable, "=")
		if strings.ContainsRune(value, '\'') {
			return "", fmt.Errorf("%s=%s holds a single quote, which its script won't quote", name, value)
		}
		set += name + "='" + value + "' "
	}
	if strings.ContainsRune(path, '\'') {
		return "", fmt.Errorf("the tool at %s holds a single quote, which its script won't quote", path)
	}
	return "#!/bin/sh\n" + set + "exec '" + path + "' \"$@\"\n", nil
}

// wholeTreeSaid is each kind a build of the whole tree readers said on a line opened by marker, by kind, the rest of
// the line its value; a kind said twice keeps the last.
func wholeTreeSaid(output []byte, marker string) (map[string]string, error) {
	said := map[string]string{}
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	scanner.Buffer(make([]byte, 0, 1<<16), 1<<24)
	for scanner.Scan() {
		line, isSaid := strings.CutPrefix(scanner.Text(), marker)
		if !isSaid {
			continue
		}
		kind, rest, _ := strings.Cut(line, " ")
		said[kind] = rest
	}
	return said, scanner.Err()
}
