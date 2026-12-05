package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// An integrate job's tests never read the tree Loom's runner lays: they run in a kept tree the job lays from the
// history (integrate_job_run_kept_tree.go). The runner's tree is read by the build of steward alone, and by verify's
// start, which reads `.gitmodules` there (laidTypeScriptObjects). So the runner may lay only what those read, a body's
// layOnly (loom-node job_wrapper/lay.go, #yphepn2), and the lay's seconds go with the files it leaves out.
//
// The list is generated, never written by hand: go names steward's import closure and the workspace's modules, and a
// path is added for each. Every directory of a package steward builds is laid whole, so a file added to a package
// already built needs no new line; a package newly imported from outside them does, and the list moves with it.
//
// The list lives in the facts file, `.loom/workflows/Integrate.jsonc`'s layOnly, which Loom reads at the base an
// integration judges against (loom source/IntegrateLayOnly.ts), so a pull request never widens its own lay. A test
// holds the file's list equal to the one generated here, so a change to what steward imports moves the file with it.

// layOnlyVerb prints the paths an integrate job's runner lays for steward to build and start, as a JSON list.
const layOnlyVerb = "lay-only"

// layOnlyBuilt is what the list is generated for: the package the integrate row builds before it runs verify.
const layOnlyBuilt = "./command/steward"

// layOnlyPlatform is one platform an integrate job's runner builds steward on, as go names it.
type layOnlyPlatform struct {
	system       string
	architecture string
}

// layOnlyPlatforms are the platforms an integrate job's runner builds steward on: darwin/arm64 (Shackler and the Macs)
// and linux/amd64 (the Linux boxes). go names a package's imports for one platform, so a package steward imports only
// from a file of another platform's build would be missing from a list generated on this one. The list is their union,
// each listed with cgo off and on, since whether a runner's build uses cgo is the runner's own.
var layOnlyPlatforms = []layOnlyPlatform{{"darwin", "arm64"}, {"linux", "amd64"}}

// layOnlyCgo are the two settings of `CGO_ENABLED` each platform is listed under.
var layOnlyCgo = []string{"0", "1"}

// layOnlyRootFiles are the files at the tree's top that steward's build and verify's start read: go's workspace and
// the root module's files, and `.gitmodules`, where verify reads the compiler's path (typescript_submodule.InDirectory,
// which reads a default path when the file is missing, so an unlaid one would pass unseen).
var layOnlyRootFiles = []string{".gitmodules", "go.mod", "go.sum", "go.work", "go.work.sum"}

// The runner's grammar for a layOnly path (loom-node job_wrapper/lay.go layOnlyRead): relative, one to
// layOnlyPartsMost parts of letters, digits, `.`, `_` and `-`, never `.` or `..`, each at most layOnlyPartBytesMost
// bytes, the path at most layOnlyPathBytesMost, at most layOnlyPathsMost paths, none twice. The list is held to it
// here, so a path the runner would refuse is refused where it is generated, not at every integrate's admission.
const (
	layOnlyPathsMost     = 512
	layOnlyPartsMost     = 12
	layOnlyPartBytesMost = 64
	layOnlyPathBytesMost = 128
)

// layOnlyPart is one part of a layOnly path.
var layOnlyPart = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// errorLayOnlyOutside is a directory outside the tree.
var errorLayOnlyOutside = errors.New("outside the tree")

// goListed runs `go` with arguments in directory under environment and returns what it printed. It is handed in, so a
// test can stand in for go.
type goListed func(directory string, environment []string, arguments ...string) ([]byte, error)

// runGoListed runs the real go.
func runGoListed(directory string, environment []string, arguments ...string) ([]byte, error) {
	command := exec.Command("go", arguments...)
	command.Dir, command.Env = directory, environment
	var standardError bytes.Buffer
	command.Stderr = &standardError
	output, runError := command.Output()
	if runError != nil {
		return nil, fmt.Errorf("go %s: %w: %s", strings.Join(arguments, " "), runError,
			strings.TrimSpace(standardError.String()))
	}
	return output, nil
}

// layOnlyPaths is the list for the tree at root: layOnlyRootFiles, each workspace module's go.mod and the go.sum beside
// it where the tree holds one, and the directory of every package of steward's import closure inside root, on any of
// layOnlyPlatforms. A directory
// inside another listed one, and a file inside a listed directory, are left out, since the directory is laid whole.
// The list is sorted, and held to the runner's grammar.
func layOnlyPaths(root string, environment []string, listed goListed) ([]string, error) {
	top, absoluteError := filepath.Abs(root)
	if absoluteError != nil {
		return nil, absoluteError
	}
	top = resolvedPath(top)
	paths := slices.Clone(layOnlyRootFiles)
	// -m in a workspace lists its modules: every `use` of go.work, the root's among them.
	modules, modulesError := listed(top, environment, "list", "-m", "-f", "{{.Dir}}")
	if modulesError != nil {
		return nil, modulesError
	}
	for _, directory := range strings.Fields(string(modules)) {
		inside, insideError := layOnlyInside(top, directory)
		if insideError != nil {
			return nil, fmt.Errorf("the workspace's module %s: %w", directory, insideError)
		}
		for _, name := range []string{"go.mod", "go.sum"} {
			file := filepath.Join(top, filepath.FromSlash(inside), name)
			if information, statError := os.Lstat(file); statError == nil && information.Mode().IsRegular() {
				paths = append(paths, pathJoined(inside, name))
			} else if name == "go.mod" {
				return nil, fmt.Errorf("the workspace's module %s holds no go.mod as a regular file", directory)
			}
		}
	}
	// Every package the build compiles but the standard library's, on every platform a runner builds it on; a package
	// whose directory is outside the tree, in the module cache, is the laid module set's and not the runner's to lay.
	for _, platform := range layOnlyPlatforms {
		for _, cgo := range layOnlyCgo {
			// Clipped, so each listing appends to a copy and never to the caller's backing array. The last value of
			// a variable named twice is the one a child reads.
			platformEnvironment := append(slices.Clip(environment), "GOOS="+platform.system,
				"GOARCH="+platform.architecture, "CGO_ENABLED="+cgo)
			packages, packagesError := listed(top, platformEnvironment, "list", "-deps", "-f",
				"{{if not .Standard}}{{.Dir}}{{end}}", layOnlyBuilt)
			if packagesError != nil {
				return nil, fmt.Errorf("listing steward's packages for %s/%s with cgo %s: %w", platform.system,
					platform.architecture, cgo, packagesError)
			}
			for _, directory := range strings.Fields(string(packages)) {
				inside, insideError := layOnlyInside(top, directory)
				if errors.Is(insideError, errorLayOnlyOutside) {
					continue
				}
				if insideError != nil {
					return nil, fmt.Errorf("steward's package in %s: %w", directory, insideError)
				}
				paths = append(paths, inside)
			}
		}
	}
	paths = layOnlyCollapsed(paths)
	if refusal := layOnlyRefusal(paths); refusal != nil {
		return nil, refusal
	}
	return paths, nil
}

// layOnlyInside is directory relative to top, slash separated, or errLayOnlyOutside. The tree's top itself is refused:
// a package or module at the top would lay the whole tree, which a body says by leaving layOnly out.
func layOnlyInside(top string, directory string) (string, error) {
	relative, relativeError := filepath.Rel(top, resolvedPath(directory))
	if relativeError != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errorLayOnlyOutside
	}
	if relative == "." {
		return "", nil
	}
	return filepath.ToSlash(relative), nil
}

// pathJoined joins a directory relative to the top, "" for the top itself, and a name.
func pathJoined(directory string, name string) string {
	if directory == "" {
		return name
	}
	return directory + "/" + name
}

// layOnlyCollapsed is paths sorted, without repeats, and without any path inside another path of the list, since the
// runner lays a named directory whole. The top itself, "", lays everything, so it is kept for layOnlyRefusal to refuse.
func layOnlyCollapsed(paths []string) []string {
	sorted := slices.Clone(paths)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)
	collapsed := make([]string, 0, len(sorted))
	for _, path := range sorted {
		covered := false
		for _, other := range sorted {
			if other != path && other != "" && strings.HasPrefix(path, other+"/") {
				covered = true
				break
			}
		}
		if !covered {
			collapsed = append(collapsed, path)
		}
	}
	return collapsed
}

// layOnlyRefusal says why paths isn't a list the runner takes, or is nil.
func layOnlyRefusal(paths []string) error {
	if len(paths) == 0 || len(paths) > layOnlyPathsMost {
		return fmt.Errorf("the list holds %d paths, and the runner takes one to %d", len(paths), layOnlyPathsMost)
	}
	for _, path := range paths {
		if path == "" {
			return fmt.Errorf("the list names the tree's top, which lays it whole: a package or module of steward's " +
				"build is at the top")
		}
		parts := strings.Split(path, "/")
		if len(path) > layOnlyPathBytesMost || len(parts) > layOnlyPartsMost {
			return fmt.Errorf("%s is past the runner's %d bytes or %d parts", path, layOnlyPathBytesMost,
				layOnlyPartsMost)
		}
		for _, part := range parts {
			if part == "." || part == ".." || len(part) > layOnlyPartBytesMost || !layOnlyPart.MatchString(part) {
				return fmt.Errorf("%s has the part %q, and the runner takes parts of letters, digits, `.`, `_` "+
					"and `-`, never `.` or `..`, at most %d bytes", path, part, layOnlyPartBytesMost)
			}
		}
	}
	return nil
}

// printLayOnly is the verb: the list for the working directory's tree, as a JSON list on output, one path a line.
func printLayOnly(arguments []string, output io.Writer) int {
	if len(arguments) != 0 {
		fmt.Fprintf(streams.Errors, "usage: steward %s   the paths an integrate job's runner lays for steward to "+
			"build and start\n", layOnlyVerb)
		return 2
	}
	paths, pathsError := layOnlyPaths(".", os.Environ(), runGoListed)
	if pathsError != nil {
		fmt.Fprintf(streams.Errors, "steward: %s: %v\n", layOnlyVerb, pathsError)
		return 1
	}
	encoded, encodeError := json.MarshalIndent(paths, "", "    ")
	if encodeError != nil {
		fmt.Fprintf(streams.Errors, "steward: %s: %v\n", layOnlyVerb, encodeError)
		return 1
	}
	if _, writeError := fmt.Fprintln(output, string(encoded)); writeError != nil {
		fmt.Fprintf(streams.Errors, "steward: %s: %v\n", layOnlyVerb, writeError)
		return 1
	}
	return 0
}

// layOnlyUnlaidVariable names the runner's record of what its lay left out (loom-node job_wrapper/README.md, #yphepn2),
// one line of JSON whose `layOnly` is the body's list. It is set only for a job whose body named layOnly.
const layOnlyUnlaidVariable = "LOOM_JOB_UNLAID"

// verifyLaidReads are the paths of the runner's tree that verify reads at its start, beside the build of steward,
// which layOnlyPaths lists: `.gitmodules`, read for the compiler's path.
var verifyLaidReads = []string{".gitmodules"}

// unlaidReadRefusal is nil for a job whose runner laid its whole tree, record empty, and for one whose record's list
// names every path of verifyLaidReads, itself or a directory holding it. Otherwise it is the `UnlaidRead` refusal
// naming the path and the list, so a lay that left out what verify reads ends the job in words, never on a default
// read in the file's place.
func unlaidReadRefusal(record string) error {
	if record == "" {
		return nil
	}
	contents, readError := os.ReadFile(record)
	if readError != nil {
		return fmt.Errorf("reading the runner's record of its lay, %s=%s: %w", layOnlyUnlaidVariable, record,
			readError)
	}
	var unlaid struct {
		LayOnly []string `json:"layOnly"`
	}
	if decodeError := json.Unmarshal(contents, &unlaid); decodeError != nil || len(unlaid.LayOnly) == 0 {
		return fmt.Errorf("the runner's record of its lay, %s, names no layOnly list", record)
	}
	for _, read := range verifyLaidReads {
		laid := slices.ContainsFunc(unlaid.LayOnly, func(path string) bool {
			return path == read || strings.HasPrefix(read, path+"/")
		})
		if !laid {
			return fmt.Errorf("UnlaidRead %s: verify reads it in the runner's tree, and the runner's lay of only %s "+
				"left it out (%s)", read, strings.Join(unlaid.LayOnly, ", "), record)
		}
	}
	return nil
}
