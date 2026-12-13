package global_update

import "slices"

// state is what the updater keeps between ticks: the versions that failed to install or read back here, so a broken
// release is tried once and not every ten minutes. A newer release is tried as usual.
type state struct {
	Failed []string `json:"failed"`
}

// holdsFailed reports whether version failed here before.
func (kept state) holdsFailed(version string) bool {
	return slices.Contains(kept.Failed, version)
}
