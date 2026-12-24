package program

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/microsoft/TypeScript/tsc/shim/tsoptions"
)

// errorOtherFiles is why a program built again can't judge for the first: its files aren't the first one's.
var errorOtherFiles = errors.New("the program built again holds other files")

// onOneChecker is built, a program of configuration's, over the same trees with one checker of its own and nothing
// worked out.
//
// The compiler makes a program from another by replacing one file. Replaced by itself, a file changes nothing, and
// everything else is shared, so no file is read, parsed or resolved again. A file is passed over where replacing it
// means more than itself, such as one of a package installed twice. Where the compiler replaces none, as in a program
// whose module resolution failed, the program is built again (builtAgain).
func onOneChecker(
	callerContext context.Context,
	built *compiler.Program,
	configuration *tsoptions.ParsedCommandLine,
) (*compiler.Program, error) {
	for _, sourceFile := range built.GetSourceFiles() {
		if sourceFile.ContentMapper() != "" {
			continue
		}
		single, _, isReused := built.ReuseProgram(sourceFile.PathKey(), newHeldFilesHost(built), oneChecker, nil)
		if isReused {
			return single, nil
		}
	}
	return builtAgain(callerContext, built, configuration)
}

// builtAgain is onOneChecker for a program the compiler won't make another from: its imports are resolved again, and
// each file it loads is the one built holds. It refuses a program that comes to other files, since a rule asked there
// would be judging another project.
func builtAgain(
	callerContext context.Context,
	built *compiler.Program,
	configuration *tsoptions.ParsedCommandLine,
) (*compiler.Program, error) {
	single, buildError := compiler.NewProgram(callerContext, compiler.ProgramOptions{
		Config: configuration, Host: newHeldFilesHost(built), CreateCheckerPool: oneChecker,
	})
	if buildError != nil {
		return nil, fmt.Errorf("building the program again: %w", buildError)
	}
	if !slices.Equal(single.GetSourceFiles(), built.GetSourceFiles()) {
		return nil, errorOtherFiles
	}
	return single, nil
}

// oneChecker is a program's checkers where it is to have one.
func oneChecker(single *compiler.Program) compiler.CheckerPool {
	return &singleCheckerPool{program: single}
}
