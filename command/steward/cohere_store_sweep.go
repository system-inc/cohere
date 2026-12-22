package main

import (
	"fmt"
	"strconv"
	"time"
)

// cohereStoreSweep is a Go summary's `storeSweep`: the files of other executables' entries the run removed from the
// project's findings store and how long that took, how many executables' sets are still there to remove and whether an
// older cohere's layout is, and how many paths it left since no store writes them.
type cohereStoreSweep struct {
	RemovedFiles   int   `json:"removedFiles"`
	Milliseconds   int64 `json:"milliseconds"`
	IdentitiesLeft int   `json:"identitiesLeft"`
	FlatLayoutLeft bool  `json:"flatLayoutLeft"`
	Unrecognized   int   `json:"unrecognized"`
}

// account is the sweep as the self-check's line says it, `, swept 26,800 files of other executables in 1.4s, 12 sets
// left`, and empty for a run that says none.
func (sweep *cohereStoreSweep) account() string {
	if sweep == nil {
		return ""
	}
	account := fmt.Sprintf(", swept %s files of other executables in %.1fs", groupedThousands(sweep.RemovedFiles),
		(time.Duration(sweep.Milliseconds) * time.Millisecond).Seconds())
	if sweep.IdentitiesLeft > 0 {
		account += fmt.Sprintf(", %s sets left", groupedThousands(sweep.IdentitiesLeft))
	}
	if sweep.FlatLayoutLeft {
		account += ", an older cohere's files left"
	}
	if sweep.Unrecognized > 0 {
		account += fmt.Sprintf(", %s paths no store writes left", groupedThousands(sweep.Unrecognized))
	}
	return account
}

// groupedThousands is count, never negative, with its thousands grouped, as 26,800.
func groupedThousands(count int) string {
	if count < 1000 {
		return strconv.Itoa(count)
	}
	return fmt.Sprintf("%s,%03d", groupedThousands(count/1000), count%1000)
}
