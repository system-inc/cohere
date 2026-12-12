package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// The integrate job's tests are listed before they run (integrate_job_run.go): `go list` of the module's patterns at
// the copied tree, in the job's environment, so the tests' script is handed its packages as import paths in place of
// the patterns, each race token is held to a package the listing names, and the run's report can be held to exactly the
// packages it was given.

// gateListing is what the gate tests, as `go list` read it here: every package of the module's patterns, by import
// path in the listing's order, and the import path of each race token's directory, by the directory as the token
// writes it, `./<directory>`, for a run that hands go import paths in place of directories (testsPlan).
type gateListing struct {
	packages        []string
	raceImportPaths map[string]string
}

// listGatePackages lists what the gate tests, `go list` of patterns in worktree in the gate's environment testing, and
// holds each race token to a listed package by its directory. A token naming no listed package is an error: the -race
// run it asks for would be one no run's coverage could vouch for.
func listGatePackages(worktree string, patterns []string, races []string, testing []string) (gateListing, error) {
	// -e, so a package that can't build is listed all the same, and its go test reports it failed.
	command := exec.Command("go", append([]string{"list", "-e", "-f", "{{.ImportPath}} {{.Dir}}"}, patterns...)...)
	command.Dir, command.Env = worktree, testing
	var standardError bytes.Buffer
	command.Stderr = &standardError
	output, listError := command.Output()
	if listError != nil {
		return gateListing{}, fmt.Errorf("go list: %w: %s", listError, strings.TrimSpace(standardError.String()))
	}
	listing := gateListing{raceImportPaths: map[string]string{}}
	byDirectory := map[string]string{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(output)), "\n") {
		importPath, directory, found := strings.Cut(strings.TrimSpace(line), " ")
		if !found || importPath == "" || slices.Contains(listing.packages, importPath) {
			continue
		}
		listing.packages = append(listing.packages, importPath)
		byDirectory[resolvedPath(directory)] = importPath
	}
	root := resolvedPath(worktree)
	for _, token := range races {
		directory, _, _ := strings.Cut(token, raceRunSeparator)
		importPath, listed := byDirectory[filepath.Join(root, filepath.FromSlash(directory))]
		if !listed {
			return gateListing{}, fmt.Errorf("the race token %s names no package the gate lists", token)
		}
		listing.raceImportPaths[directory] = importPath
	}
	return listing, nil
}

// resolvedPath is path with its links resolved, so a directory go list names and one reached through a link, /var for
// /private/var, compare as one. A path that doesn't exist is resolved as far up as it does, so a temporary root
// removed after a run still reads as below the link's target; a path with no part that resolves is itself, cleaned.
func resolvedPath(path string) string {
	clean := filepath.Clean(path)
	if resolved, resolveError := filepath.EvalSymlinks(clean); resolveError == nil {
		return resolved
	}
	parent := filepath.Dir(clean)
	if parent == clean {
		return clean
	}
	return filepath.Join(resolvedPath(parent), filepath.Base(clean))
}
