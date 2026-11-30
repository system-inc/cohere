package main

import (
	"runtime"

	"github.com/system-inc/cohere/internal/program_path"
)

// lookPath is the program name names, found on the run's own `PATH` as exec.LookPath finds one on the process's
// (program_path.Find), so the tools a run starts and keys its caches on are the ones its environment names. A run in
// process is handed an environment that is not the process's, and exec.LookPath, like exec.Command given a bare name,
// would search the process's `PATH` and find another tool than the run's children see.
func (invocation *cohereInvocation) lookPath(name string) (string, error) {
	searchPath, _ := invocation.lookupEnvironment("PATH")
	extensions, _ := invocation.lookupEnvironment("PATHEXT")
	return program_path.Find(runtime.GOOS, searchPath, extensions, name)
}
