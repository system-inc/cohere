package load

import "github.com/system-inc/cohere/internal/go_language/timing"

// listInProcess is list without go list: the same listing, in the same order, with the same fields, read in this
// process (see inProcessLister), each file held holds read from its held bytes, every other read through shared when
// it is set, and each pattern's walk through walks, nil walking each again, adding its CPU to collector. It returns
// why it could not answer when it could not, and then the listing is nil and go list answers instead.
func listInProcess(
	goEnvironment *GoEnvironment,
	patterns []string,
	held Held,
	shared *SharedReads,
	walks *PackageWalks,
	collector *timing.Collector,
) (*listing, string) {
	lister, doubt := newInProcessLister(goEnvironment, held, shared, collector)
	if doubt != "" {
		return nil, doubt
	}
	lister.walks = walks
	return lister.list(patterns)
}
