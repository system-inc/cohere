package contract

// SummaryRecord closes a checking stream. The driver compares each of its fields against what the
// records before it showed.
type SummaryRecord struct {
	// Findings is the number of finding records written.
	Findings int `json:"findings"`
	// Complete is false when any file or requested phase that could have produced a finding did not run.
	Complete bool `json:"complete"`
	// ExitCode is what cohere-go will exit with.
	ExitCode int `json:"exitCode"`

	// UnguardedWorkspaceSums is additive within contract 3 (#34r3v1y), cohere-go's alone: each go.work.sum a go
	// list of the run ran beside with no side copy of its go.work, since none could answer exactly as the tree's, so go
	// may have rewritten it, sorted, and left out when there is none. A gap, never a failure: every file was checked,
	// and `complete` does not move. The driver names each.
	UnguardedWorkspaceSums []string `json:"unguardedWorkspaceSums,omitempty"`

	// GoVersionsDiffer is additive within contract 3 (#10jd42n), cohere-go's alone: the go command's version and the
	// one cohere-go was built with, when a load of the run listed its packages through go list because the two
	// differ, and left out otherwise. Neither a gap nor a failure: go list's listing is the exact one, so every
	// finding stands, and only the time moves. The driver says it in the footer.
	GoVersionsDiffer *GoVersionsDiffer `json:"goVersionsDiffer,omitempty"`

	// PlacedPackages is additive within contract 3 (#hkd0np1), cohere-go's alone: each placed package the run checked,
	// as `<module>/<package>` from the settings file's directory, sorted, and left out when there is none. It is
	// information alone: the inputs record names what each package's load read in its module, so the driver
	// records and replays such a run as any other.
	PlacedPackages []string `json:"placedPackages,omitempty"`
	// PlacedPackagesChecked is additive within contract 3, cohere-go's alone: how many of PlacedPackages this run's
	// lint phase loaded and judged, every one it judged fresh, since no cache answers for a placed package, so the
	// driver tells a run that judged them from one it replayed whole (#qabzp0w). Left out when it judged none, as
	// under `--types`, which lints nothing.
	PlacedPackagesChecked int `json:"placedPackagesChecked,omitempty"`

	// StoreSweep is additive within contract 3 (#6vbh4x0), cohere-go's alone: what the run's sweep of the project's
	// findings store did, and left out when it removed nothing and left nothing, as in a run that keeps no store.
	// Neither a gap nor a failure: it removes only what no run reads, after every finding is written.
	StoreSweep *StoreSweep `json:"storeSweep,omitempty"`
}

// GoVersionsDiffer is the go command's `GOVERSION` beside the Go release cohere-go was built with.
type GoVersionsDiffer struct {
	GoCommand string `json:"goCommand"`
	BuiltWith string `json:"builtWith"`
}

// StoreSweep is what a run's sweep of the project's findings store did to the entries of other executables, which only
// a run of the same executable reads: it removes those of all but the few used most recently, a bounded number of files
// a run, so a store that holds many sets comes down over several.
type StoreSweep struct {
	// RemovedFiles is how many files it removed, and Milliseconds how long it took, its reading of the store included.
	RemovedFiles int   `json:"removedFiles"`
	Milliseconds int64 `json:"milliseconds"`
	// IdentitiesLeft is how many executables' sets are still to remove, and FlatLayoutLeft whether the files an older
	// cohere kept in the store's own directory are, once no run uses them.
	IdentitiesLeft int  `json:"identitiesLeft"`
	FlatLayoutLeft bool `json:"flatLayoutLeft"`
	// Unrecognized is how many paths it met and left since no store writes them, each named on stderr.
	Unrecognized int `json:"unrecognized"`
}

func (SummaryRecord) kind() Kind { return KindSummary }
