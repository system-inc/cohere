package project

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/go_language/go_directories"
)

// The reasons an assembly file is left out that a Go file never is.
const (
	unreadableConstraint = "go cannot read its build constraint, so no build compiles it"
	noGoFileBeside       = "go assembles it only beside a Go file, and no build compiles one beside it"
)

// AssemblyLeftOut is why the build leaves out an assembly file holding contents, empty when it compiles it. goFiles are
// the Go files of its directory by path, the project's own or not, since go compiles both (Census.GoFilesBeside).
func (target Build) AssemblyLeftOut(file string, contents []byte, goFiles map[string][]byte) string {
	read := source{file: file, contents: contents, beside: besideOf(goFiles)}
	matched, matchError := target.context(read).MatchFile(filepath.Dir(file), filepath.Base(file))
	platform := target.OperatingSystem + "/" + target.Architecture
	switch {
	case matchError != nil:
		return unreadableConstraint
	case !matched:
		// load's words for a Go file (exclusionReason), so one reason reads the same for both.
		return "excluded by build constraints on " + platform
	case !compilesAnyOf(target, read.beside):
		return "go assembles it only beside a Go file, and none beside it is compiled on " + platform
	}
	return ""
}

// isAssembly is whether go's assembler reads file, by its name.
func isAssembly(file string) bool {
	return go_directories.ReadsAssembly(filepath.Base(file))
}

// besideOf is goFiles as sources, less those of the directory's external test package, which go compiles without the
// directory's assembly.
func besideOf(goFiles map[string][]byte) []source {
	beside := make([]source, 0, len(goFiles))
	for file, contents := range goFiles {
		if strings.HasSuffix(file, "_test.go") && strings.HasSuffix(packageClauseOf(file, contents), "_test") {
			continue
		}
		beside = append(beside, source{file: file, contents: contents, importsC: importsC(file, contents)})
	}
	return beside
}

// compilesAnyOf is whether target compiles any of files. One it cannot judge is not compiled: the run is refused for it
// where it is ours, and go lists no package with it where it is not.
func compilesAnyOf(target Build, files []source) bool {
	return slices.ContainsFunc(files, func(each source) bool {
		compiled, compileError := compiles(target, each)
		return compileError == nil && compiled
	})
}
