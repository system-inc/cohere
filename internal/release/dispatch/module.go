package dispatch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SourceVariable names the cohere checkout a development cohere builds its parts from, when its binary isn't inside
// one. steward hands it to the cohere its self-check builds outside the tree, so the run builds from the tree it
// judges.
const SourceVariable = "COHERE_SOURCE"

// FindModuleDirectory is FindDevelopmentModuleDirectory for this process: its own executable and its SourceVariable.
// cohere-dispatch is a development tool, so it asks as one.
func FindModuleDirectory() (string, error) {
	// Ignored: an executable that cannot be read is no candidate, which FindDevelopmentModuleDirectory says.
	executable, _ := os.Executable()
	return FindDevelopmentModuleDirectory(executable, os.Getenv(SourceVariable), true)
}

// FindDevelopmentModuleDirectory finds the cohere checkout a development cohere builds parts of itself from, such as
// cohere-swift: the directory source names, else the checkout holding the executable. It refuses a released cohere,
// which ships every part it runs and builds nothing from source.
//
// It never looks in the directory cohere runs in, or above it (#9hhrwed). That directory may be anyone's: a pull
// request's checkout, a downloaded project. A tree whose go.mod claims cohere's module would be taken for cohere's own
// sources, and building cohere-swift runs its `Package.swift` and then the binary built from it, so running cohere
// there would run that tree's code. A checkout is trusted only when it holds the binary, as cohere-dispatch's
// `.build/` and a `go build -o` into the checkout do, or when a person names it in SourceVariable, as a `go run` or
// `go install` cohere needs.
//
// It returns an error naming what it looked for rather than guessing. A resolver that gives up and returns a bare
// command name is exactly the bug this tool was built to stop shipping.
func FindDevelopmentModuleDirectory(executable string, source string, development bool) (string, error) {
	if !development {
		return "", errors.New("a released cohere builds nothing from source: it runs only what its package ships")
	}
	if source != "" {
		if !filepath.IsAbs(source) {
			return "", fmt.Errorf("%s names %s, which isn't an absolute path, so the checkout it means can't be told "+
				"from the directory cohere runs in", SourceVariable, source)
		}
		contents, readError := os.ReadFile(filepath.Join(source, "go.mod"))
		if readError != nil || !isCohereModule(contents) {
			return "", fmt.Errorf("%s names %s, which holds no go.mod declaring github.com/system-inc/cohere",
				SourceVariable, source)
		}
		return filepath.Clean(source), nil
	}
	if executable != "" {
		resolved := executable
		if linked, resolveSymlinksError := filepath.EvalSymlinks(executable); resolveSymlinksError == nil {
			resolved = linked
		}
		if directory, found := walkUpForModule(filepath.Dir(resolved)); found {
			return directory, nil
		}
	}
	return "", fmt.Errorf("finding the cohere module: no cohere checkout holds this cohere (%s), and %s names none. A "+
		"development cohere builds its parts only from its own checkout, never from the directory it runs in, which "+
		"may be anyone's; set %s to your cohere checkout", executable, SourceVariable, SourceVariable)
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
