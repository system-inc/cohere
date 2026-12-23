package contract

// FindingsAccount is what became of every finding cohere-go's rules made in the lint phase (#p34jyy2), additive within
// contract 3 and cohere-go's alone. Each side is counted on its own, Made and Taken as the rules report, Printed and
// Dropped where each finding goes, so one a step loses without saying so is in Unaccounted rather than nowhere. Made
// and Taken together are always Printed, every count of Dropped and every Count of Unaccounted.
type FindingsAccount struct {
	// Made counts the findings the rules made, every build's and placed package's, and Taken those a build beside the
	// host's took from the host's run rather than make, so a finding two builds show is made once and taken once. How
	// many of each moves with what the findings cache held, and what was printed never does.
	Made  int `json:"made"`
	Taken int `json:"taken"`
	// Printed counts the finding records the phase wrote, but for other builds' type errors: the lint record's
	// Findings.
	Printed int `json:"printed"`
	// Dropped counts, by reason, the findings the phase did not write (internal/go_language/findings_account's Reason),
	// each build's apart, so they run past the lint record's withheld counts. Never nil.
	Dropped map[string]int `json:"dropped"`
	// Unaccounted is each rule and file whose findings don't add up, sorted by file, then rule. A run with any is never
	// complete. Absent when there are none.
	Unaccounted []UnaccountedFindings `json:"unaccounted,omitempty"`
}

// UnaccountedFindings is one rule in one file: how many of its findings were made and never written nor dropped for a
// reason, or, below 0, how many were written or dropped that were never made, a finding counted twice.
type UnaccountedFindings struct {
	Rule  string `json:"rule"`
	File  string `json:"file"`
	Count int    `json:"count"`
}
