package program

// RuleReplays is how many of some rules' findings on replayed files were taken from the cache and how many were found
// again, a rule counted once for each file.
type RuleReplays struct {
	Replayed int `json:"replayed"`
	RanAgain int `json:"ranAgain"`
}

// Plus is both counts added to other's.
func (replays RuleReplays) Plus(other RuleReplays) RuleReplays {
	return RuleReplays{Replayed: replays.Replayed + other.Replayed, RanAgain: replays.RanAgain + other.RanAgain}
}
