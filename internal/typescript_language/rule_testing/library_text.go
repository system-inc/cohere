package rule_testing

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/testing/library_names"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// libraryComplaints is a sentence for each module of Nexus or Structure a finding of written names that the fixture's
// project can't import (library_names). Asked here, the question covers every fixture of every rule.
//
// A fixture whose project has the library would hide a rule that never asks whether it does. So where a finding names
// one, run is asked for the fixture again, its project the same but for the library, and its findings are held too.
func libraryComplaints(
	test *testing.T,
	written fixtureRun,
	files map[string]string,
	setup func(directory string),
	run func(files map[string]string, setup func(directory string)) fixtureRun,
) []string {
	test.Helper()
	complaints := written.librariesOutOfReach()
	if !slices.ContainsFunc(written.result.Diagnostics, func(diagnostic rule.Diagnostic) bool {
		return len(library_names.Named(diagnostic)) > 0
	}) {
		return complaints
	}
	withoutFiles, withoutSetup, hadLibrary := withoutEitherLibrary(test, files, setup)
	if !hadLibrary {
		return complaints
	}
	return append(complaints, run(withoutFiles, withoutSetup).librariesOutOfReach()...)
}

// librariesOutOfReach is library_names.OutOfReach of the run's findings in its program.
func (run fixtureRun) librariesOutOfReach() []string {
	program := rule.ViewProgram(run.graph.Program, run.result.SourceFile, rule.Traits{
		Name:         "the libraries a finding names",
		ProgramReads: rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	})
	return library_names.OutOfReach(program, run.result.SourceFile, run.result.Diagnostics)
}

// withoutEitherLibrary is a fixture's files and setup hook with neither library's alias in the `paths` of its tsconfig,
// so its project can import neither, and whether a tsconfig among the files or written by the hook could have had one.
func withoutEitherLibrary(
	test *testing.T,
	files map[string]string,
	setup func(directory string),
) (map[string]string, func(directory string), bool) {
	without := maps.Clone(files)
	configuration, isWritten := files["tsconfig.json"]
	if isWritten {
		without["tsconfig.json"] = library_names.WithoutEither(configuration)
	}
	if setup == nil {
		return without, nil, isWritten
	}
	return without, func(directory string) {
		test.Helper()
		setup(directory)
		path := filepath.Join(directory, "tsconfig.json")
		written, readError := os.ReadFile(path)
		if errors.Is(readError, fs.ErrNotExist) {
			return
		}
		if readError != nil {
			test.Fatalf("reading the tsconfig the fixture's hook wrote: %v", readError)
		}
		without := []byte(library_names.WithoutEither(string(written)))
		if writeError := os.WriteFile(path, without, 0o644); writeError != nil {
			test.Fatalf("writing the tsconfig with neither library: %v", writeError)
		}
	}, true
}
