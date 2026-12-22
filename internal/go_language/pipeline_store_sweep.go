package go_language

import (
	"strings"

	"github.com/system-inc/cohere/internal/go_language/contract"
)

// sweepStore removes from the project's findings store what no run reads any more, other executables' entries, a
// bounded number of files a run (cache.Store.RemoveOtherIdentities), and returns what it did for the summary, nil when
// it removed nothing and left nothing. It names on stderr what it left since no store writes it, so whoever put it
// there decides. The store is the host's session's, which every build of the run shares; a run whose session has none,
// under `--no-cache` or `--timing`, or that opened none, sweeps nothing. A run whose load failed sweeps as any other:
// it opened the store, and a tree that stays broken would otherwise keep every set.
func (pipeline *pipeline) sweepStore() *contract.StoreSweep {
	if pipeline.session == nil || !pipeline.session.HasStore() {
		return nil
	}
	swept := pipeline.session.SweepOtherIdentities()
	if len(swept.Unrecognized) > 0 {
		pipeline.note("the findings cache: sweeping the store of other executables left what no store writes: %s",
			strings.Join(swept.Unrecognized, ", "))
	}
	if swept.RemovedFiles == 0 && swept.IdentitiesLeft == 0 && !swept.FlatLayoutLeft && len(swept.Unrecognized) == 0 {
		return nil
	}
	return &contract.StoreSweep{
		RemovedFiles:   swept.RemovedFiles,
		Milliseconds:   swept.Duration.Milliseconds(),
		IdentitiesLeft: swept.IdentitiesLeft,
		FlatLayoutLeft: swept.FlatLayoutLeft,
		Unrecognized:   len(swept.Unrecognized),
	}
}
