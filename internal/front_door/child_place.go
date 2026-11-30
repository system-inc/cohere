package front_door

import "os/exec"

// placeChild hands command the environment and the directory a child of a run starts with, the one place every child
// is placed: directory to run in, and environment, the run's own and whatever the child is given beside it, with PWD
// naming directory. Go names PWD so itself only when it builds a child's environment from the process's (os/exec sets
// it to Dir while Env is nil), and a run hands every child an Env of its own, so without this a child would run in
// directory while PWD still named wherever the run's environment pointed. A child given no directory keeps the PWD
// its environment holds, as Go leaves it.
//
// Mutates: command the caller's child is what starts, so its Env and Dir are set here before it does
func placeChild(command *exec.Cmd, environment []string, directory string) {
	command.Dir = directory
	command.Env = environment
	if directory != "" {
		command.Env = append(withoutVariable(environment, "PWD"), "PWD="+directory)
	}
}
