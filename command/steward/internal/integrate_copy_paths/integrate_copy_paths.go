// Package integrate_copy_paths is the list of paths an integrate job's runner copies for steward to build and start,
// generated from steward's build (Generated), and the facts file's copy of it (Facts), which its test holds to cover
// the generated one. It sits apart from steward's own package so that test, the one reader of the facts file, runs in
// a test binary of its own: Go's test cache keys a package's whole run on every file any of its tests opened, so in
// steward's an edit to the facts file reran every steward test. A name its comments give that it doesn't declare,
// printCopyPaths among them, is steward's own, in command/steward.
//
// An integrate job's tests never read the tree Loom's runner copies: they run in a kept tree the job makes from the
// history (integrate_job_run_kept_tree.go). The runner's tree is read by the build of steward alone, and by verify's
// start, which reads `.gitmodules` there (copiedTypeScriptObjects). So the runner may copy only what those read, a
// body's copyPaths (loom-node job_wrapper/lay.go, #yphepn2), and the copy's seconds go with the files it leaves out.
//
// The list is generated, never written by hand: go names steward's import closure and the workspace's modules, and a
// path is added for each. Every directory of a package steward builds is copied whole, so a file added to a package
// already built needs no new line; a package newly imported from outside them does, and the list moves with it.
//
// The list lives in the facts file, `.loom/workflows/Integrate.jsonc`'s copyPaths, which Loom reads at the base an
// integration judges against (loom source/IntegrateLayOnly.ts), so a pull request never widens its own copy. So a test
// holds the file to cover the generated list, never to equal it: a pull request that makes steward import a package
// outside the list can't pass its own integration, since its runner copies the base's list and steward's build fails.
// The road is two pull requests. The first adds the package's directory to the file, which covers the list still and
// lands; the second adds the import, on a base whose list copies it. The list never shrinks under steward's build, and
// a path the file holds that nothing generates now is said by `steward copy-paths` and by the test's log, to be trimmed
// on purpose once no open pull request needs it.
package integrate_copy_paths

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// Built is what the list is generated for: the package the integrate row builds before it runs verify.
const Built = "./command/steward"

// Platform is one platform an integrate job's runner builds steward on, as go names it.
type Platform struct {
	System       string
	Architecture string
}

// Platforms are the platforms an integrate job's runner builds steward on: darwin/arm64 (Shackler and the Macs) and
// linux/amd64 (the Linux boxes). go names a package's imports for one platform, so a package steward imports only from
// a file of another platform's build would be missing from a list generated on this one. The list is their union, each
// listed with cgo off and on, since whether a runner's build uses cgo is the runner's own. The guard that no parallel
// test reaches the package-wide streams types steward's tests under each of them too (packageCallGraph).
var Platforms = []Platform{{"darwin", "arm64"}, {"linux", "amd64"}}

// cgoSettings are the two settings of `CGO_ENABLED` each platform is listed under.
var cgoSettings = []string{"0", "1"}

// rootFiles are the files at the tree's top that steward's build and verify's start read: go's workspace and the root
// module's files, and `.gitmodules`, where verify reads the compiler's path (typescript_submodule.InDirectory, which
// reads a default path when the file is missing, so an uncopied one would pass unseen).
var rootFiles = []string{".gitmodules", "go.mod", "go.sum", "go.work", "go.work.sum"}

// The runner's grammar for a copyPaths path (loom-node job_wrapper/lay.go): relative, one to pathPartsMost parts of
// letters, digits, `.`, `_` and `-`, never `.` or `..`, each at most pathPartBytesMost bytes, the path at most
// pathBytesMost, at most pathsMost paths, none twice. The list is held to it here, so a path the runner would refuse
// is refused where it is generated, not at every integrate's admission.
const (
	pathsMost         = 512
	pathPartsMost     = 12
	pathPartBytesMost = 64
	pathBytesMost     = 128
)

// pathPart is one part of a copyPaths path.
var pathPart = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// errorOutside is a directory outside the tree.
var errorOutside = errors.New("outside the tree")

// GoListed runs `go` with arguments in directory under environment and returns what it printed. It is handed in, so a
// test can stand in for go.
type GoListed func(directory string, environment []string, arguments ...string) ([]byte, error)

// RunGoListed runs the real go.
//
// go is told directory with -C rather than started in it, because starting a process in a directory stats that
// directory in this process, and Go's test cache keys that stat on the directory's size and time: the tree's top would
// rerun a test for any new entry there. `PWD` names directory, so go names every directory below it in directory's own
// form, which relativeInside compares as text.
func RunGoListed(directory string, environment []string, arguments ...string) ([]byte, error) {
	// -C must be go's first argument, before the subcommand.
	command := exec.Command("go", append([]string{"-C", directory}, arguments...)...)
	command.Env = environment
	// Environ is environment, or this process's where it is nil. A variable named twice is read at its last.
	command.Env = append(command.Environ(), "PWD="+directory)
	var standardError bytes.Buffer
	command.Stderr = &standardError
	output, runError := command.Output()
	if runError != nil {
		return nil, fmt.Errorf("go %s: %w: %s", strings.Join(arguments, " "), runError,
			strings.TrimSpace(standardError.String()))
	}
	return output, nil
}

// Generated is the list for the tree at root: rootFiles, each workspace module's go.mod and the go.sum beside it where
// the tree holds one, and the directory of every package of steward's import closure inside root, on any of
// Platforms. A directory inside another listed one, and a file inside a listed directory, are left out, since the
// directory is copied whole. The list is sorted, and held to the runner's grammar.
func Generated(root string, environment []string, listed GoListed) ([]string, error) {
	// Never resolved: resolving a path stats every directory from `/` down to it, and a stat of the top keys a test on
	// the top's every entry. go names the directories below the top in this same form (RunGoListed).
	top, absoluteError := filepath.Abs(root)
	if absoluteError != nil {
		return nil, absoluteError
	}
	paths := slices.Clone(rootFiles)
	// -m in a workspace lists its modules: every `use` of go.work, the root's among them.
	modules, modulesError := listed(top, environment, "list", "-m", "-f", "{{.Dir}}")
	if modulesError != nil {
		return nil, modulesError
	}
	for _, directory := range strings.Fields(string(modules)) {
		inside, insideError := relativeInside(top, directory)
		if insideError != nil {
			return nil, fmt.Errorf("the workspace's module %s: %w", directory, insideError)
		}
		for _, name := range []string{"go.mod", "go.sum"} {
			file := filepath.Join(top, filepath.FromSlash(inside), name)
			if information, statError := os.Lstat(file); statError == nil && information.Mode().IsRegular() {
				paths = append(paths, joined(inside, name))
			} else if name == "go.mod" {
				return nil, fmt.Errorf("the workspace's module %s holds no go.mod as a regular file", directory)
			}
		}
	}
	// Every package the build compiles but the standard library's, on every platform a runner builds it on; a package
	// whose directory is outside the tree, in the module cache, is the installed modules' and not the runner's to copy.
	for _, platform := range Platforms {
		for _, cgo := range cgoSettings {
			// Clipped, so each listing appends to a copy and never to the caller's backing array. The last value of
			// a variable named twice is the one a child reads.
			platformEnvironment := append(slices.Clip(environment), "GOOS="+platform.System,
				"GOARCH="+platform.Architecture, "CGO_ENABLED="+cgo)
			packages, packagesError := listed(top, platformEnvironment, "list", "-deps", "-f",
				"{{if not .Standard}}{{.Dir}}{{end}}", Built)
			if packagesError != nil {
				return nil, fmt.Errorf("listing steward's packages for %s/%s with cgo %s: %w", platform.System,
					platform.Architecture, cgo, packagesError)
			}
			for _, directory := range strings.Fields(string(packages)) {
				inside, insideError := relativeInside(top, directory)
				if errors.Is(insideError, errorOutside) {
					continue
				}
				if insideError != nil {
					return nil, fmt.Errorf("steward's package in %s: %w", directory, insideError)
				}
				paths = append(paths, inside)
			}
		}
	}
	paths = collapsed(paths)
	if refusal := grammarRefusal(paths); refusal != nil {
		return nil, refusal
	}
	return paths, nil
}

// relativeInside is directory relative to top, slash separated, or errorOutside. The tree's top itself is refused: a
// package or module at the top would copy the whole tree, which a body says by leaving copyPaths out.
//
// directory is compared to top as text first, since go names every directory below the top in the top's own form
// (RunGoListed). Only one that misses, a folder of the module cache, is resolved, in case it is named through a link
// whose target is below the top; resolving it stats its own parents, never the top, so no entry the top gains keys a
// test. go names only directories that exist, so one that doesn't resolve is compared as it was named.
func relativeInside(top string, directory string) (string, error) {
	relative, relativeError := filepath.Rel(top, directory)
	if outside(relative, relativeError) {
		if resolved, resolveError := filepath.EvalSymlinks(directory); resolveError == nil {
			relative, relativeError = filepath.Rel(top, resolved)
		}
	}
	if outside(relative, relativeError) {
		return "", errorOutside
	}
	if relative == "." {
		return "", nil
	}
	return filepath.ToSlash(relative), nil
}

// outside is whether relative, filepath.Rel's answer with its error, leaves the top.
func outside(relative string, relativeError error) bool {
	return relativeError != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

// joined joins a directory relative to the top, "" for the top itself, and a name.
func joined(directory string, name string) string {
	if directory == "" {
		return name
	}
	return directory + "/" + name
}

// collapsed is paths sorted, without repeats, and without any path inside another path of the list, since the runner
// copies a named directory whole. The top itself, "", copies everything, so it is kept for grammarRefusal to refuse.
func collapsed(paths []string) []string {
	sorted := slices.Clone(paths)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)
	kept := make([]string, 0, len(sorted))
	for _, path := range sorted {
		covered := false
		for _, other := range sorted {
			if other != path && other != "" && strings.HasPrefix(path, other+"/") {
				covered = true
				break
			}
		}
		if !covered {
			kept = append(kept, path)
		}
	}
	return kept
}

// grammarRefusal says why paths isn't a list the runner takes, or is nil.
func grammarRefusal(paths []string) error {
	if len(paths) == 0 || len(paths) > pathsMost {
		return fmt.Errorf("the list holds %d paths, and the runner takes one to %d", len(paths), pathsMost)
	}
	for _, path := range paths {
		if path == "" {
			return fmt.Errorf(
				"the list names the tree's top, which copies it whole: a package or module of steward's " +
					"build is at the top",
			)
		}
		parts := strings.Split(path, "/")
		if len(path) > pathBytesMost || len(parts) > pathPartsMost {
			return fmt.Errorf("%s is past the runner's %d bytes or %d parts", path, pathBytesMost, pathPartsMost)
		}
		for _, part := range parts {
			if part == "." || part == ".." || len(part) > pathPartBytesMost || !pathPart.MatchString(part) {
				return fmt.Errorf("%s has the part %q, and the runner takes parts of letters, digits, `.`, `_` "+
					"and `-`, never `.` or `..`, at most %d bytes", path, part, pathPartBytesMost)
			}
		}
	}
	return nil
}

// FactsPath is the facts file Loom reads an integrate job's facts from, copyPaths among them.
const FactsPath = ".loom/workflows/Integrate.jsonc"

// Facts is the copyPaths of the facts file in the tree at root, nil where the file names none.
func Facts(root string) ([]string, error) {
	contents, readError := settings_file.Read(filepath.Join(root, filepath.FromSlash(FactsPath)))
	if readError != nil {
		return nil, readError
	}
	var facts struct {
		CopyPaths []string `json:"copyPaths"`
	}
	if decodeError := json.Unmarshal(contents, &facts); decodeError != nil {
		return nil, fmt.Errorf("reading %s: %w", FactsPath, decodeError)
	}
	return facts.CopyPaths, nil
}

// covers is whether copied, a path the runner copies whole, copies needed: the same path, or a directory holding it.
func covers(copied string, needed string) bool {
	return copied == needed || strings.HasPrefix(needed, copied+"/")
}

// Uncovered is every path of needed that no path of copied copies: what a runner copying copied would leave out of
// steward's build.
func Uncovered(copied []string, needed []string) []string {
	var uncovered []string
	for _, path := range needed {
		if !slices.ContainsFunc(copied, func(copiedPath string) bool { return covers(copiedPath, path) }) {
			uncovered = append(uncovered, path)
		}
	}
	return uncovered
}

// Unneeded is every path of copied that copies no path of needed: what a runner copies that steward's build no longer
// reads, nor anything inside it.
func Unneeded(copied []string, needed []string) []string {
	var unneeded []string
	for _, path := range copied {
		if !slices.ContainsFunc(needed, func(neededPath string) bool { return covers(path, neededPath) }) {
			unneeded = append(unneeded, path)
		}
	}
	return unneeded
}
