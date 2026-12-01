package dispatch

import (
	"os"

	"github.com/system-inc/cohere/internal/release/packaging"
)

// Run is what a run that resolves cohere-swift hands dispatch (#5e6zvke): where the resolution's progress is said,
// and the environment every child the resolution starts is given, git, `swift build` and the built binary's proof.
// cohere-dispatch hands Report and no environment, so those children inherit the process's, as they always did. A
// cohere run hands its own progress and its environment copy, which carries the Swift resolution the run published
// and none a shell left behind, so its children see what the run sees.
type Run struct {
	// Progress is where the resolution says what it is doing.
	Progress *Progress
	// Environment is what each child is given, each `NAME=value`; nil gives a child the process's own.
	Environment []string
}

// baseEnvironment is the environment a child's own variables are added to: the run's when it handed one, and
// otherwise the process's. Run.Environment of nil means the process's own.
func baseEnvironment(runEnvironment []string) []string {
	if runEnvironment == nil {
		return os.Environ()
	}
	return runEnvironment
}

// environmentIn is environment with `PWD` naming directory, for a child started in directory: Go names `PWD` itself
// only when it builds the child's environment from the process's (os/exec sets it to Dir while Env is nil), and a
// child given an Env of its own would otherwise keep whatever `PWD` that environment held, as placeChild does for a
// run's.
func environmentIn(directory string, environment []string) []string {
	return append(release.WithoutVariable(environment, "PWD"), "PWD="+directory)
}
