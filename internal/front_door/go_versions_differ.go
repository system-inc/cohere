package front_door

// goVersionsDiffer is the go command's `GOVERSION` beside the Go release cohere-go was built with, as a Go run's
// summary record says them when a load of the run listed its packages through go list because the two differ
// (#10jd42n, documentation/contract/Contract.md, internal/go_language/contract.GoVersionsDiffer). cohere-go lists in
// its own process with the go/build compiled into it, and go list reads files with the toolchain's own copy, so on
// another release it leaves the listing to go list, which is exact and slower. Neither a gap nor a failure: every
// finding stands, and only the time moves.
type goVersionsDiffer struct {
	GoCommand string `json:"goCommand"`
	BuiltWith string `json:"builtWith"`
}

// segment is the footer's note, in plain words, with what to do, as `⚠ the go command is go1.27.4 and cohere was
// built with go1.27.1, so go list listed the packages, which is slower; install Go go1.27.1, or build cohere from
// source, to list in process`. Empty for a run whose versions match, or that is not Go's.
func (differ *goVersionsDiffer) segment() string {
	if differ == nil {
		return ""
	}
	return "⚠ the go command is " + differ.GoCommand + " and cohere was built with " + differ.BuiltWith +
		", so go list listed the packages, which is slower; install Go " + differ.BuiltWith +
		", or build cohere from source, to list in process"
}
