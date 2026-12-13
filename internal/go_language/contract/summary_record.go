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
}

// GoVersionsDiffer is the go command's `GOVERSION` beside the Go release cohere-go was built with.
type GoVersionsDiffer struct {
	GoCommand string `json:"goCommand"`
	BuiltWith string `json:"builtWith"`
}

func (SummaryRecord) kind() Kind { return KindSummary }
