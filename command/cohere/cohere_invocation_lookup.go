package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// lookPath is the program name names, found on the run's own `PATH` as exec.LookPath finds one on the process's
// (lookPathIn), so the tools a run starts and keys its caches on are the ones its environment names. A run in process
// is handed an environment that is not the process's, and exec.LookPath, like exec.Command given a bare name, would
// search the process's `PATH` and find another tool than the run's children see.
func (invocation *cohereInvocation) lookPath(name string) (string, error) {
	searchPath, _ := invocation.lookupEnvironment("PATH")
	extensions, _ := invocation.lookupEnvironment("PATHEXT")
	return lookPathIn(runtime.GOOS, searchPath, extensions, name)
}

// lookPathIn is exec.LookPath's answer on the system goos names, for a `PATH` of searchPath and, on Windows, a
// `PATHEXT` of extensions: a name holding a separator is taken as it is, and otherwise each directory of searchPath is
// tried in order, an empty one standing for the current directory. A name found through a relative directory is
// refused with exec.ErrDot, and one found nowhere with exec.ErrNotFound, each in an *exec.Error naming it, as Go does.
// On Windows a name with no extension of extensions is tried with each, the default list when extensions is empty.
// Go on Windows also tries the current directory before `PATH` and refuses what it finds there with exec.ErrDot, which
// a run never wants, since the process's directory is not the run's: this leaves it out, so the one difference is a
// tool found both there and on `PATH` as one file, which Go refuses and this answers from `PATH`.
func lookPathIn(goos string, searchPath string, extensions string, name string) (string, error) {
	candidates := []string{""}
	if goos == "windows" {
		candidates = windowsExtensionsFor(name, extensions)
	}
	separators := "/"
	if goos == "windows" {
		separators = `/\:`
	}
	if strings.ContainsAny(name, separators) {
		if found, isFound := executableWith(goos, name, candidates); isFound {
			return found, nil
		}
		return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
	}
	for _, directory := range filepath.SplitList(searchPath) {
		if directory == "" {
			directory = "."
		}
		found, isFound := executableWith(goos, filepath.Join(directory, name), candidates)
		if !isFound {
			continue
		}
		if !filepath.IsAbs(found) {
			return found, &exec.Error{Name: name, Err: exec.ErrDot}
		}
		return found, nil
	}
	return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
}

// windowsExtensionsFor are the endings Windows tries on name: none when name already ends in one of extensions, a
// `PATHEXT`, and otherwise each of them, Go's default list when extensions names none.
func windowsExtensionsFor(name string, extensions string) []string {
	var listed []string
	for extension := range strings.SplitSeq(strings.ToLower(extensions), ";") {
		if extension == "" {
			continue
		}
		if !strings.HasPrefix(extension, ".") {
			extension = "." + extension
		}
		listed = append(listed, extension)
	}
	if len(listed) == 0 {
		listed = []string{".com", ".exe", ".bat", ".cmd"}
	}
	for _, extension := range listed {
		if strings.HasSuffix(strings.ToLower(name), extension) {
			return []string{""}
		}
	}
	return listed
}

// executableWith is path with the first of endings that names an executable file on the system goos names, and
// whether one does: on Windows any file that is no directory, and elsewhere a file with an execute bit set.
func executableWith(goos string, path string, endings []string) (string, bool) {
	for _, ending := range endings {
		information, statError := os.Stat(path + ending)
		if statError != nil || information.IsDir() {
			continue
		}
		if goos == "windows" || information.Mode()&fs.ModePerm&0o111 != 0 {
			return path + ending, true
		}
	}
	return "", false
}
