// Package program_path finds the program a bare name stands for, on the `PATH` of the environment a child is to be
// given, as exec.LookPath finds one on the process's.
package program_path

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// InEnvironment is the program name stands for on the `PATH` (and, on Windows, `PATHEXT`) that environment names, each
// `NAME=value`, as Find answers. A nil environment is the process's own, so this answers as exec.LookPath does. A
// variable an environment names more than once is read as its last entry, as exec.Cmd gives it to a child. A child
// started by a bare name is looked up on the process's `PATH`, whatever environment it is given, so a run whose
// environment is not the process's finds the program here and starts it by the path found.
func InEnvironment(environment []string, name string) (string, error) {
	if environment == nil {
		return exec.LookPath(name)
	}
	return Find(
		runtime.GOOS,
		lastValue(runtime.GOOS, environment, "PATH"),
		lastValue(runtime.GOOS, environment, "PATHEXT"),
		name,
	)
}

// lastValue is the value of the variable name in environment, empty when it holds none, taken from its last entry as
// exec.Cmd does (dedupEnvCase). Windows reads names in any case. An entry exec.Cmd does not read as a variable names
// none here either: one holding a NUL, which it refuses to start a child with, and one with no `=`, which it leaves
// as it is beside the variables and never reads as a value.
func lastValue(goos string, environment []string, name string) string {
	value := ""
	for _, variable := range environment {
		if strings.IndexByte(variable, 0) != -1 {
			continue
		}
		variableName, entryValue, isVariable := strings.Cut(variable, "=")
		if !isVariable {
			continue
		}
		if variableName == name || (goos == "windows" && strings.EqualFold(variableName, name)) {
			value = entryValue
		}
	}
	return value
}

// Find is exec.LookPath's answer on the system goos names, for a `PATH` of searchPath and, on Windows, a
// `PATHEXT` of extensions: a name holding a separator is taken as it is, and otherwise each directory of searchPath is
// tried in order, an empty one standing for the current directory. A name found through a relative directory is
// refused with exec.ErrDot, and one found nowhere with exec.ErrNotFound, each in an *exec.Error naming it, as Go does.
// On Windows a name with no extension of extensions is tried with each, the default list when extensions is empty.
// Go on Windows also tries the current directory before `PATH` and refuses what it finds there with exec.ErrDot, which
// a run never wants, since the process's directory is not the run's: this leaves it out, so the one difference is a
// tool found both there and on `PATH` as one file, which Go refuses and this answers from `PATH`.
func Find(goos string, searchPath string, extensions string, name string) (string, error) {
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
