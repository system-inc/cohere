package dispatch

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// SourceVariable names the cohere checkout a development cohere builds its parts from, when its binary isn't inside
// one. steward hands it to the cohere its self-check builds outside the tree, so the run builds from the tree it
// judges.
const SourceVariable = "COHERE_SOURCE"

// FindModuleDirectory walks up from this executable and from the working directory looking for the
// cohere module.
//
// It returns an error naming what it looked for rather than guessing. A resolver that gives up and
// returns a bare command name is exactly the bug this tool was built to stop shipping.
//
// Shared by the launcher, which builds cohere from this module, and by cohere itself, which builds
// cohere-swift from the `swift_language/` directory beside it. Both ask the same question and must get the
// same answer, so there is one walk.
func FindModuleDirectory() (string, error) {
	// Ignored: an executable or a working directory that cannot be read is no candidate, which the walk skips.
	executable, _ := os.Executable()
	workingDirectory, _ := os.Getwd() // Ignored: as the executable's, above.
	return FindModuleDirectoryFrom(executable, workingDirectory)
}

// FindModuleDirectoryFrom is FindModuleDirectory from an executable and a working directory the caller names, as a
// cohere run hands its own rather than the process's (#5e6zvke). An empty one is no candidate.
func FindModuleDirectoryFrom(executable string, workingDirectory string) (string, error) {
	candidates := []string{}

	if executable != "" {
		resolved := executable
		if linked, resolveSymlinksError := filepath.EvalSymlinks(executable); resolveSymlinksError == nil {
			resolved = linked
		}
		candidates = append(candidates, filepath.Dir(resolved))
	}
	if workingDirectory != "" {
		candidates = append(candidates, workingDirectory)
	}

	for _, candidate := range candidates {
		if directory, found := walkUpForModule(candidate); found {
			return directory, nil
		}
	}

	return "", errors.New(
		"finding the cohere module: no go.mod declaring github.com/system-inc/cohere in any parent of this binary or the working directory",
	)
}

// walkUpForModule climbs toward the filesystem root looking for the cohere module's go.mod.
func walkUpForModule(start string) (string, bool) {
	directory := start
	for {
		contents, readError := os.ReadFile(filepath.Join(directory, "go.mod"))
		if readError == nil && isCohereModule(contents) {
			return directory, true
		}

		parent := filepath.Dir(directory)
		if parent == directory {
			return "", false
		}
		directory = parent
	}
}

// isCohereModule reports whether a go.mod declares this module.
//
// The module path is matched rather than just the presence of a go.mod, so that a shim sitting
// inside some other Go project does not mistake that project for its own module.
func isCohereModule(contents []byte) bool {
	for line := range strings.SplitSeq(string(contents), "\n") {
		if strings.TrimSpace(line) == "module github.com/system-inc/cohere" {
			return true
		}
	}
	return false
}
