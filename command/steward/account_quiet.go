package main

import (
	"fmt"
	"time"
)

// accountProcess is one process of this account: its id, its command's name, and when it started.
type accountProcess struct {
	id      int
	name    string
	started time.Time
}

// accountQuietSince says whether no process of this account started before start, the job's start: what Loom vouches
// for when it lets a job's stamp waive its recency refusal (keptStampWaiverFor), since then every process of the
// account is the job's own. It returns false naming one process that started before, or why the account's processes
// couldn't be read (accountProcesses).
func accountQuietSince(start time.Time) (bool, string) {
	processes, listError := accountProcesses()
	if listError != nil {
		return false, fmt.Sprintf("the account's processes couldn't be read: %v", listError)
	}
	return accountQuietAmong(processes, start)
}

// accountQuietAmong is accountQuietSince's decision over processes: false, naming the first that started before start,
// or true.
func accountQuietAmong(processes []accountProcess, start time.Time) (bool, string) {
	for _, process := range processes {
		if process.started.Before(start) {
			return false, fmt.Sprintf("process %d (%s) of the account started at %s, before the job's %s", process.id,
				process.name, process.started.Format(time.RFC3339Nano), start.Format(time.RFC3339Nano))
		}
	}
	return true, ""
}
