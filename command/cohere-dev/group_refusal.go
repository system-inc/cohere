package main

import "fmt"

// groupRefusal says why a process group must not be signalled, and is nil for one that may be. A group is signalled
// by its negative id, so a group of 1 is `kill(-1)`, which signals every process this account owns: a group of 1
// ended every session on the machine twice, on Nov 12 and Nov 21. A group of 0 is the signaller's own group, and
// one below 0 names a single process, not a group. cohere-dev's own group would stop cohere-dev and whatever
// started it beside the run it bounds.
func groupRefusal(group int) error {
	if group <= 1 {
		return fmt.Errorf("process group %d is not one to signal: a group of 1 or less is every process this "+
			"account owns, cohere-dev's own group, or no group at all", group)
	}
	if group == ownProcessGroup() {
		return fmt.Errorf("process group %d is cohere-dev's own group, which a signal would stop with it", group)
	}
	return nil
}
