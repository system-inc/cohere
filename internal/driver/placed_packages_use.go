package driver

// placedPackagesUse is how a Go run with placed packages (#hkd0np1) answered for them: Checked is the ones its child
// loaded and judged fresh this run, and Cached the ones a replay of the whole run took from the run cache (#qabzp0w).
// The run's file counts are the host's files alone, so without these a placed package judged fresh after an edit
// read like the cached files beside it.
type placedPackagesUse struct {
	Checked int `json:"checked"`
	Cached  int `json:"cached"`
}

// joined is placed with other's counts added, for a footer that sums several projects' summaries: nil while neither
// is a run with placed packages, so a root with none says nothing.
func (placed *placedPackagesUse) joined(other *placedPackagesUse) *placedPackagesUse {
	if other == nil {
		return placed
	}
	if placed == nil {
		return &placedPackagesUse{Checked: other.Checked, Cached: other.Cached}
	}
	return &placedPackagesUse{Checked: placed.Checked + other.Checked, Cached: placed.Cached + other.Cached}
}

// segments are the footer's counts of placed packages, each left out at zero as the file counts are, so a run with
// none, or one that judged none, says nothing:
//
//	1 placed package checked
//	2 placed packages cached
func (placed *placedPackagesUse) segments() []string {
	if placed == nil {
		return nil
	}
	var segments []string
	if placed.Checked > 0 {
		segments = append(segments, counted(placed.Checked, "placed package", "placed packages")+" checked")
	}
	if placed.Cached > 0 {
		segments = append(segments, counted(placed.Cached, "placed package", "placed packages")+" cached")
	}
	return segments
}
