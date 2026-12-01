package front_door

import (
	"github.com/system-inc/cohere/internal/program_path"
)

// lookPath is the program name names, found on the `PATH` of the environment the run's children are given
// (program_path.InEnvironment), so the tools a run starts and keys its caches on are the ones its children see. A run
// in process is handed an environment that is not the process's, and exec.LookPath, like exec.Command given a bare
// name, would search the process's `PATH` and find another tool than the run's children see. The last `PATH` an
// environment names is the one a child is given, which is the one read here, and a nil environment is the process's.
func (invocation *cohereInvocation) lookPath(name string) (string, error) {
	return program_path.InEnvironment(invocation.childEnvironment(), name)
}
