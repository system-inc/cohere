package driver

import (
	"fmt"
	"time"
)

// storeSweep is what a Go run's sweep of its project's findings store did, as its summary record says it (#6vbh4x0,
// documentation/contract/Contract.md, internal/go_language/contract.StoreSweep): the files of other executables it
// removed, a bounded number a run, how long it took, the executables' sets and the older layout still to remove, and
// how many paths it left since no store writes them. Neither a gap nor a failure: it removes only what no run reads.
type storeSweep struct {
	RemovedFiles   int   `json:"removedFiles"`
	Milliseconds   int64 `json:"milliseconds"`
	IdentitiesLeft int   `json:"identitiesLeft"`
	FlatLayoutLeft bool  `json:"flatLayoutLeft"`
	Unrecognized   int   `json:"unrecognized"`
}

// segment is the footer's note of what the sweep left since no store writes it, as `⚠ the findings cache holds 2 paths
// no store writes`, which stderr names: only whoever put them there can say whether they may go, and the sweep meets
// them again every run. Empty for a run that left none, or that swept nothing. What the sweep removed is the account's
// alone (account), since a reader has nothing to do about it.
func (sweep *storeSweep) segment() string {
	if sweep == nil || sweep.Unrecognized == 0 {
		return ""
	}
	return "⚠ the findings cache holds " + counted(sweep.Unrecognized, "path", "paths") + " no store writes"
}

// account is the sweep as `--verbose` says it, as `removed 26,800 files of other executables in 1.4s, 12 sets left`.
func (sweep *storeSweep) account() string {
	line := fmt.Sprintf("removed %s of other executables in %s", counted(sweep.RemovedFiles, "file", "files"),
		footerSeconds(time.Duration(sweep.Milliseconds)*time.Millisecond))
	if sweep.IdentitiesLeft > 0 {
		line += ", " + counted(sweep.IdentitiesLeft, "set", "sets") + " left"
	}
	if sweep.FlatLayoutLeft {
		line += ", an older cohere's files left"
	}
	if sweep.Unrecognized > 0 {
		line += ", " + counted(sweep.Unrecognized, "path", "paths") + " no store writes left"
	}
	return line
}
